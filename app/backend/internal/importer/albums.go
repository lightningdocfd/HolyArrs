package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer/tags"
)

// Track is one audio file of an album with its tag facts.
type Track struct {
	ItemID int64
	Disc   int
	Number int
	Name   string
	SlotID int64
	Wanted bool
	// RecordingID is the song's MusicBrainz recording, "" when not known.
	RecordingID string
}

// AlbumTarget describes the album a download is placed into.
type AlbumTarget struct {
	LibraryPath  string
	ArtistFolder string
	Album        string
	Year         int
	Tracks       []Track
	Artist       string
	AlbumType    string
	Edition      string
	DiscFormats  []string // see mediafiles.TrackFacts
	Naming       *mediafiles.NamingSettings
	KeepNames    bool
	Tags         func(path string) (tags.Tags, error)
	moved        *movedUp // nil: the files planned are all there are
}

var audioExt = map[string]bool{".flac": true, ".mp3": true, ".m4a": true, ".aac": true, ".ogg": true, ".opus": true, ".wav": true,
	".wv": true, ".ape": true, ".aiff": true, ".aif": true, ".alac": true, ".dsf": true, ".dff": true, ".wma": true, ".mka": true, ".tak": true}

// IsAudio reports whether ext is a known audio extension.
// IsAppleDouble reports whether a file name is a macOS "._" companion file,
// which holds only Mac metadata and is never media.
func IsAppleDouble(name string) bool { return strings.HasPrefix(name, "._") }

func IsAudio(ext string) bool { return audioExt[strings.ToLower(ext)] }

var (
	discDir = regexp.MustCompile(`(?i)^(?:cd|disc|disk)\s*[-_.]?\s*(\d{1,2})\b`)
	leadNum = regexp.MustCompile(`^\s*(?:(\d{1,2})[-.](\d{1,3})|(\d{1,3}))(?:[\s._)\]-]|$)`)
	midNum  = regexp.MustCompile(`\s-\s(\d{1,3})\s*[-.]\s`)
	// sideNum is the number in front of a title that numberOf does not read,
	// such as the vinyl side and track in "B05 Pimpf".
	sideNum = regexp.MustCompile(`^[A-Za-z]?\d{1,3}\s*[-._]?\s*`)
	// andSign reads "&" and "+" as "and": MusicBrainz writes "The Sun and the
	// Rainfall" where the file says "The Sun & The Rainfall", or the other way.
	andSign = strings.NewReplacer("&", " and ", "+", " and ")
)

func fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func foldAnd(s string) string { return fold(andSign.Replace(s)) }

// firstPart is a track name up to its first " / ", ": " or " (", such as
// "Pimpf" in "Pimpf / Interlude #1: Mission Impossible".
func firstPart(name string) string {
	for _, sep := range []string{" / ", ": ", " ("} {
		if i := strings.Index(name, sep); i >= 0 {
			name = name[:i]
		}
	}
	return name
}

func (t AlbumTarget) trackFile(tr Track, ext string, discs int, src string) string {
	ns := mediafiles.NamingDefaults()
	if t.Naming != nil {
		ns = *t.Naming
	}
	ns = ns.For(mediafiles.PartMusic)
	f := mediafiles.TrackFacts{Artist: t.Artist, Album: t.Album, AlbumType: t.AlbumType, Edition: t.Edition, Year: t.Year,
		Disc: tr.Disc, Discs: discs, Track: tr.Number, Title: tr.Name, Ext: ext, DiscFormats: t.DiscFormats}
	if t.KeepNames && src != "" {
		base := filepath.Base(src)
		own := cutName(mediafiles.CleanWith(ns, strings.TrimSuffix(base, filepath.Ext(base))), maxNameBytes-len(ext))
		if own != "" {
			return path.Join(t.ArtistFolder, mediafiles.AlbumFolder(ns, f), mediafiles.DiscFolder(ns, f), own+strings.ToLower(ext))
		}
	}
	return mediafiles.TrackPath(ns, t.ArtistFolder, f)
}

// maxNameBytes keeps a file name under the 255 byte limit of common filesystems, with room for a suffix.
const maxNameBytes = 240

func cutName(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return strings.TrimRight(s[:n], ". ")
}

func discOf(p string) int {
	dirs := strings.Split(filepath.ToSlash(filepath.Dir(p)), "/")
	for i := len(dirs) - 1; i >= 0; i-- {
		if m := discDir.FindStringSubmatch(dirs[i]); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n
		}
	}
	return 0
}

func numberOf(base string, discs int) (disc, num int) {
	if m := leadNum.FindStringSubmatch(base); m != nil {
		if m[1] != "" {
			disc, _ = strconv.Atoi(m[1])
			num, _ = strconv.Atoi(m[2])
			return disc, num
		}
		num, _ = strconv.Atoi(m[3])
		if discs > 1 && num >= 101 && len(m[3]) == 3 {
			return num / 100, num % 100
		}
		return 0, num
	}
	if m := midNum.FindStringSubmatch(base); m != nil {
		num, _ = strconv.Atoi(m[1])
	}
	return 0, num
}

// PlanTracks turns candidate files into copy steps for an album.
func PlanTracks(cands []Candidate, t AlbumTarget) []mediafiles.PlanStep {
	discs := 1
	for _, tr := range t.Tracks {
		discs = max(discs, tr.Disc)
	}
	find := func(disc, num int) *Track {
		for i := range t.Tracks {
			if t.Tracks[i].Number == num && (t.Tracks[i].Disc == disc || disc == 0 && discs == 1) {
				return &t.Tracks[i]
			}
		}
		return nil
	}
	byName := func(base string, disc int) (*Track, []*Track) {
		var hit *Track
		var same []*Track
		fb, ab := fold(base), foldAnd(base)
		for i := range t.Tracks {
			n := fold(t.Tracks[i].Name)
			// The plain fold still counts, so a file that dropped the "&" matches as before.
			in := strings.Contains(fb, n) || strings.Contains(ab, foldAnd(t.Tracks[i].Name))
			if len(n) < 3 || !in || disc != 0 && t.Tracks[i].Disc != disc {
				continue
			}
			k := foldAnd(t.Tracks[i].Name)
			if hit != nil && foldAnd(hit.Name) == k {
				same = append(same, &t.Tracks[i])
				continue
			}
			if hit != nil && len(foldAnd(hit.Name)) >= len(k) {
				continue
			}
			hit, same = &t.Tracks[i], []*Track{&t.Tracks[i]}
		}
		if len(same) > 1 {
			return nil, same
		}
		return hit, nil
	}
	// byTitle is byName the other way round, for a file whose title is shorter
	// than the track name. Only an equal first part counts, not any start of the
	// name: "Love" starts "Lovesong" too, and a wrong match puts the file on the
	// wrong track. Two tracks with that first part match neither.
	byTitle := func(base string, disc int) (*Track, []*Track) {
		title := foldAnd(sideNum.ReplaceAllString(base, ""))
		if len(title) < 4 {
			return nil, nil
		}
		var hits []*Track
		for i := range t.Tracks {
			if (disc == 0 || t.Tracks[i].Disc == disc) && foldAnd(firstPart(t.Tracks[i].Name)) == title {
				hits = append(hits, &t.Tracks[i])
			}
		}
		if len(hits) == 1 {
			return hits[0], nil
		}
		return nil, hits
	}
	numbers := t.moved
	if numbers == nil {
		numbers = newMovedUp(t.Tracks, t.Artist, plannedFiles(cands, t.Tags))
	}
	var steps []mediafiles.PlanStep
	numberOnly := map[int]bool{} // steps whose file is matched by bareNumber
	for _, c := range cands {
		ext := strings.ToLower(filepath.Ext(c.Path))
		base := strings.TrimSuffix(filepath.Base(c.Path), filepath.Ext(c.Path))
		s := mediafiles.PlanStep{SourceFile: c.Path, TargetSlotIDs: []int64{}, Why: []string{}}
		switch {
		case programExt[ext]:
			s.Method, s.Why = "refuse", []string{"a program file, not music"}
		case !audioExt[ext]:
			s.Method, s.Why = "skip", []string{"not an audio file (" + ext + "); left alone"}
		default:
			disc, num := numberOf(base, discs)
			if d := discOf(c.Path); d > 0 && disc == 0 {
				disc = d
			}
			// bareNumber says only a number matches the file to tr, with no track
			// name to back it: with a folder per side it may be another track.
			bareNumber := func(tr Track) bool { return num > 0 && !strings.Contains(fold(base), fold(tr.Name)) }
			var tr *Track
			why := ""
			if num > 0 {
				tr = find(disc, num)
				i, moved := noTrack, false
				longer, _ := byName(base, disc) // "Love Song" also holds "Love"
				if tr == nil || fold(tr.Name) != "" && (longer != nil && longer != tr || !strings.Contains(fold(base), fold(tr.Name))) {
					i, moved = numbers.of(c.Path)
				}
				switch {
				case i != noTrack:
					tr, why = &t.Tracks[i], numbers.why(c.Path)
				case moved:
					tr, why = nil, "not the track of its number; another file in the folder is that track"
				case tr != nil:
					why = "track number " + strconv.Itoa(num)
					if disc > 0 {
						why = "disc " + strconv.Itoa(disc) + ", " + why
					}
					if n := fold(tr.Name); n != "" && !strings.Contains(fold(base), n) {
						if other, _ := byName(base, disc); other != nil && other != tr {
							tr, why = nil, "the number says one track and the name another"
						}
					}
				}
			}
			var same []*Track
			if tr == nil && why == "" {
				if tr, same = byName(base, disc); tr != nil {
					why = "the track name is in the file name"
				} else if num == 0 && len(same) == 0 {
					// Only with no number: a number the pressing lacks points to a
					// bonus track, and a shorter title is too weak to overrule it.
					if tr, same = byTitle(base, disc); tr != nil {
						why = "the track name is in the file name"
					}
				}
			}
			if tr == nil && t.Tags != nil {
				if hit, how := t.byTags(c.Path, base, disc, discs, same, find, why == "" && num == 0 && len(same) == 0); hit != nil {
					tr, same, why = hit, nil, how
				}
			}
			switch {
			case len(same) > 1:
				labels := []string{}
				for _, o := range same {
					labels = append(labels, trackLabel(o.Disc, o.Number, discs))
					if o.Wanted {
						s.TargetSlotIDs = append(s.TargetSlotIDs, o.SlotID)
					}
				}
				s.Method, s.Why = "skip", []string{"more than one track has this name (" + strings.Join(labels, ", ") + "); which one it is needs a decision"}
			case tr == nil && why != "":
				s.Method, s.Why, s.Unread = "skip", []string{why + "; left alone"}, true
			case tr == nil && num > 0:
				s.Method, s.Why, s.Unread = "skip", []string{"no such track on the chosen pressing (a bonus track?); left alone"}, true
			case tr == nil:
				s.Method, s.Why, s.Unread = "skip", []string{"the file name gives no track number or track name; left alone"}, true
			case !tr.Wanted:
				s.Method, s.Why = "skip", []string{trackLabel(tr.Disc, tr.Number, discs) + notFilledWhy}
				s.Unread = bareNumber(*tr)
			default:
				s.Method, s.Confidence = "hardlink", 1
				numberOnly[len(steps)] = bareNumber(*tr)
				s.TargetSlotIDs = []int64{tr.SlotID}
				s.TargetPath = filepath.Join(t.LibraryPath, filepath.FromSlash(t.trackFile(*tr, ext, discs, c.Path)))
				s.Why = []string{why, "holds " + trackLabel(tr.Disc, tr.Number, discs)}
			}
		}
		steps = append(steps, s)
	}
	order := []int{}
	for i := range steps {
		if steps[i].Method == "hardlink" {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool {
		return sizeOf(cands, steps[order[a]].SourceFile) > sizeOf(cands, steps[order[b]].SourceFile)
	})
	taken := map[int64]int{}
	for _, i := range order {
		id := steps[i].TargetSlotIDs[0]
		if first, ok := taken[id]; ok {
			steps[i].Method, steps[i].TargetPath = "skip", ""
			steps[i].Why = append(steps[i].Why, biggerTrackWhy)
			// Two files numbered alike may be two tracks.
			steps[i].Unread = numberOnly[i] || numberOnly[first]
			continue
		}
		taken[id] = i
	}
	return steps
}

func (t AlbumTarget) byTags(p, base string, disc, discs int, same []*Track, find func(int, int) *Track, bare bool) (*Track, string) {
	tg, err := t.Tags(p)
	if err != nil || tg.Track == 0 {
		return nil, ""
	}
	d := tg.Disc
	if d == 0 {
		d = disc
	}
	hit := find(d, tg.Track)
	if hit == nil && d == 0 {
		for i := range t.Tracks {
			if t.Tracks[i].Number == tg.Track {
				if hit != nil {
					return nil, ""
				}
				hit = &t.Tracks[i]
			}
		}
	}
	if hit == nil {
		return nil, ""
	}
	n := fold(hit.Name)
	ok := false
	switch {
	case tg.Title != "":
		ok = fold(tg.Title) == n
	default:
		ok = slices.Contains(same, hit) || bare || n != "" && strings.Contains(fold(base), n)
	}
	if !ok {
		return nil, ""
	}
	return hit, "the file's tags give " + trackLabel(hit.Disc, hit.Number, discs)
}

func trackLabel(disc, num, discs int) string {
	if discs > 1 {
		return fmt.Sprintf("disc %d track %02d", disc, num)
	}
	return fmt.Sprintf("track %02d", num)
}

func wholeAlbumSpace(plan []mediafiles.PlanStep, low *SpaceError) {
	if low == nil {
		return
	}
	for i := range plan {
		if plan[i].Method == "hardlink" {
			plan[i].Method, plan[i].TargetPath = "refuse", ""
			plan[i].Why = append([]string{"not enough free space for the whole album"}, plan[i].Why...)
		}
	}
}

// AlbumFacts loads the naming facts and track count for one album part.
func AlbumFacts(ctx context.Context, db database.Querier, artist string, partID int64) (mediafiles.TrackFacts, int, error) {
	f := mediafiles.TrackFacts{Artist: artist}
	var p mediafiles.Part
	if err := database.Get(ctx, db, "parts", partID, &p); err != nil {
		return f, 1, err
	}
	f.Album = p.Name
	if p.ReleaseDate != nil {
		f.Year = p.ReleaseDate.Year()
	}
	if p.ReleaseType != nil {
		f.AlbumType = *p.ReleaseType
	}
	var dis, formats string
	_ = db.QueryRowContext(ctx, "SELECT disambiguation, formats FROM pressings WHERE part_id = ? AND chosen = 1 LIMIT 1", partID).Scan(&dis, &formats)
	_ = json.Unmarshal([]byte(formats), &f.DiscFormats)
	f.Edition = dis
	if f.Edition == "" && p.Disambiguation != nil {
		f.Edition = *p.Disambiguation
	}
	var discs sql.NullInt64
	_ = db.QueryRowContext(ctx, `SELECT max(json_extract(numbers, '$.disc')) FROM items WHERE part_id = ? AND kind = 'track' AND dropped_at IS NULL`, partID).Scan(&discs)
	return f, max(1, int(discs.Int64)), nil
}

func albumTarget(ctx context.Context, db database.Querier, lf mediafiles.LibraryFolder, ver mediafiles.Version, ti mediafiles.Title, items []mediafiles.Item,
	slotOf map[int64]int64, slots map[int64]*showSlot, dryRun bool, ns mediafiles.NamingSettings) (AlbumTarget, error) {
	at := AlbumTarget{LibraryPath: lf.Path, ArtistFolder: safeName(ver.FolderName), Artist: ti.Name, Naming: &ns, KeepNames: !ns.For(mediafiles.PartMusic).RenameOnImport}
	if at.ArtistFolder == "" || at.ArtistFolder == "." || at.ArtistFolder == ".." {
		at.ArtistFolder = mediafiles.ArtistFolder(ns, mediafiles.TrackFacts{Artist: ti.Name})
	}
	if ns.MusicReadTags {
		at.Tags = tags.ReadFile
	}
	if len(items) > 0 && items[0].PartID != nil {
		f, _, err := AlbumFacts(ctx, db, ti.Name, *items[0].PartID)
		if err != nil {
			return at, err
		}
		at.Album, at.Year, at.AlbumType, at.Edition, at.DiscFormats = f.Album, f.Year, f.AlbumType, f.Edition, f.DiscFormats
	}
	for _, it := range items {
		tr := Track{ItemID: it.ID, Disc: 1, SlotID: slotOf[it.ID]}
		if it.Numbers.Disc != nil && *it.Numbers.Disc > 0 {
			tr.Disc = *it.Numbers.Disc
		}
		if it.Numbers.Track != nil {
			tr.Number = *it.Numbers.Track
		}
		if it.Name != nil {
			tr.Name = *it.Name
		}
		if it.RecordingID != nil {
			tr.RecordingID = *it.RecordingID
		}
		if ss := slots[tr.SlotID]; ss != nil && (ss.live || dryRun) {
			tr.Wanted = true
		}
		at.Tracks = append(at.Tracks, tr)
	}
	return at, nil
}
