package importer

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Episode is one known episode of a show.
type Episode struct {
	Ref    mediafiles.EpisodeRef
	Name   string
	SlotID int64
	Wanted bool
	// asked says the download was grabbed for it, placed already or not.
	asked bool
}

// ShowTarget describes the show a download is placed into.
type ShowTarget struct {
	// spares lists, by file, the episodes its name lists that the download was
	// not grabbed for. They can take the file too once it is placed.
	spares      map[string][]int64
	LibraryPath string
	FolderName  string
	Show        mediafiles.TitleRef
	IDs         map[string]string
	Order       string
	Episodes    []Episode
	ReleaseName string
	Protocol    string // the Downloader's protocol, stored on the File
	Naming      *mediafiles.NamingSettings
	// OriginalLanguage is the show's original language (see Target).
	OriginalLanguage string
	// ByOrder names files by the show's chosen episode order.
	ByOrder bool
	// oneVideo says the download holds a single video (episodeName).
	oneVideo bool
	// seen is every file the Downloader lists, those still to come included.
	seen []Candidate
	// numbering is how its files count episodes after a season's name.
	numbering mediafiles.Numbering
	// placed is the files of the download that an import before placed.
	placed []string
	// videosComing counts the videos of the download that are not here yet.
	videosComing int
	// Others are the library's other shows (see Target.Others).
	Others []mediafiles.TitleRef
}

// names are the show's own names and its episodes'.
func (t ShowTarget) names() []string {
	out := t.Show.Names()
	for _, e := range t.Episodes {
		out = append(out, e.Name)
	}
	return out
}

func (t ShowTarget) episodePath(p releasename.Result, source string, eps []Episode) string {
	ns := mediafiles.NamingDefaults()
	if t.Naming != nil {
		ns = *t.Naming
	}
	ns = ns.For(mediafiles.PartShows)
	base, ext := libraryExt(source)
	release, p := t.episodeName(source, p)
	if t.ByOrder {
		eps = NamedEpisodes(eps)
	}
	f := EpisodeFactsFor(t.Show.Name, t.Show.Year, t.IDs, t.Order, p, release, ext, eps)
	f.Torrent = t.ReleaseName
	if ns.RenameOnImport && f.FrenchVersion == "" && (mediafiles.UsesWord(ns.EpisodePattern, "french_version") ||
		mediafiles.UsesWord(ns.DailyPattern, "french_version") || mediafiles.UsesWord(ns.AnimePattern, "french_version")) {
		f.AddFrenchVersion(FrenchVersionOf(source))
	}
	if ns.RenameOnImport && f.NeedsMedia(ns.EpisodePattern, ns.DailyPattern, ns.AnimePattern) {
		f.AddMedia(InspectFacts(source, t.OriginalLanguage)) // as Rename files does later, so both agree
	}
	season := ExistingSeasonFolder(filepath.Join(t.LibraryPath, filepath.FromSlash(t.FolderName)), f.Season, mediafiles.SeasonFolder(ns, f.NameFacts, f.Season))
	if !ns.RenameOnImport {
		return path.Join(t.FolderName, season, mediafiles.CleanWith(ns, base)+strings.ToLower(ext))
	}
	return path.Join(t.FolderName, season, mediafiles.EpisodeFile(ns, f))
}

var seasonDirRe = regexp.MustCompile(`(?i)^season[ ._-]*0*(\d+)$`)

// titledSeasonRe is what follows the show's name in a season folder such
// as "Breaking Bad Season 01".
var titledSeasonRe = regexp.MustCompile(`(?i)^[ ._-]+season[ ._-]*0*(\d+)$`)

var showTagRe = regexp.MustCompile(` *[(\[{].*$`)

// ExistingSeasonFolder returns the folder already in showDir that holds this
// season ("Season 1", "Season 01", "season 001", with or without an id tag,
// "Specials" for 0, or the configured name in any case), so an import never
// splits one season into two folders. With none found, or season folders off, it returns named.
func ExistingSeasonFolder(showDir string, season int, named string) string {
	if named == "" || showDir == "" {
		return named
	}
	ents, err := os.ReadDir(showDir)
	if err != nil {
		return named
	}
	var match string
	// The show folder keeps its name when the show is renamed or the
	// pattern changes, so a season folder starting with it is still found.
	show := showTagRe.ReplaceAllString(filepath.Base(showDir), "")
	// With an id tag in named, one with another tag can be another show's.
	untagged := releasename.CutIDTags(named) == named
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		n := e.Name()
		if n == named {
			return named
		}
		plain := n
		if untagged {
			plain = releasename.CutIDTags(n)
		}
		if match != "" {
			continue
		}
		if strings.EqualFold(n, named) || (season == 0 && strings.EqualFold(n, "specials")) {
			match = n
		} else if m := seasonDirRe.FindStringSubmatch(strings.TrimSpace(plain)); m != nil && m[1] == strconv.Itoa(season) {
			match = n
		} else if show != "" && len(n) > len(show) && strings.EqualFold(n[:len(show)], show) {
			if m := titledSeasonRe.FindStringSubmatch(n[len(show):]); m != nil && m[1] == strconv.Itoa(season) {
				match = n
			}
		}
	}
	if match != "" {
		return match
	}
	return named
}

// EpisodeFactsFor builds the naming facts for one episode file.
func EpisodeFactsFor(show string, year int, ids map[string]string, order string, p releasename.Result, release, ext string, eps []Episode) mediafiles.EpisodeFacts {
	f := mediafiles.EpisodeFacts{NameFacts: mediafiles.FactsFrom(show, year, ids, p, release, ext), Order: order}
	for i, e := range eps {
		if i == 0 {
			f.Season, f.AirDate = e.Ref.Season, e.Ref.AirDay
		}
		f.Episodes = append(f.Episodes, e.Ref.Episode)
		f.Absolute = append(f.Absolute, e.Ref.Absolute)
		f.Titles = append(f.Titles, e.Name)
	}
	return f
}

// NamedEpisodes copies eps with each episode on its release-name numbers,
// for naming files by a chosen episode order.
func NamedEpisodes(eps []Episode) []Episode {
	out := make([]Episode, len(eps))
	for i, e := range eps {
		e.Ref.Season, e.Ref.Episode = e.Ref.Named()
		e.Ref.AltSeason, e.Ref.AltEpisode = 0, 0
		out[i] = e
	}
	return out
}

// orderClash names an episode of eps the chosen order leaves out whose
// TMDB numbers another episode has in the order, or "" when none does.
func (t ShowTarget) orderClash(eps []Episode) string {
	if !t.ByOrder {
		return ""
	}
	for _, e := range eps {
		if e.Ref.AltSeason > 0 {
			continue
		}
		for _, o := range t.Episodes {
			if o.Ref.AltSeason == e.Ref.Season && o.Ref.AltEpisode == e.Ref.Episode {
				return e.Ref.Label()
			}
		}
	}
	return ""
}

func labels(eps []Episode) string {
	out := make([]string, len(eps))
	for i, e := range eps {
		out[i] = e.Ref.Label()
	}
	return strings.Join(out, ", ")
}

// grabbed gives the episodes this download was grabbed for when the file
// carries the same episode numbers as the grabbed release, or the air day of
// the episodes that release was picked for (numberedDay): search matched
// that release to them, so the file holds them too, whatever numbers its
// name uses. A release may hold more episodes than were picked (a double
// release picked for one); it gives nothing when more were picked than it holds.
func (t ShowTarget) grabbed(p releasename.Result, refs []mediafiles.EpisodeRef) []Episode {
	if t.ReleaseName == "" || p.Show == nil {
		return nil
	}
	same := func(rel releasename.Result) bool {
		return rel.Show != nil && rel.Kind.Value == p.Kind.Value && !mediafiles.IsPack(rel) && slices.Equal(rel.Show.Seasons, p.Show.Seasons) &&
			slices.Equal(rel.Show.Episodes, p.Show.Episodes) && slices.Equal(rel.Show.Absolute, p.Show.Absolute) && rel.Show.AirDate == p.Show.AirDate &&
			// A file that names another episode of that day is not the picked one.
			(releasename.PlainTitle(rel.Show.Name) == releasename.PlainTitle(p.Show.Name) || !mediafiles.NamesOneOfDay(p, refs))
	}
	// The file may leave the season's name out ("Show - 05"), so the release's
	// numbers count as they stand too.
	rel := releasename.Parse(t.ReleaseName, releasename.Hints{Show: true})
	differs := !same(rel) && !same(t.parse(t.ReleaseName, 0, refs))
	var want []Episode
	held := 0
	for _, e := range t.Episodes {
		if e.Wanted {
			want = append(want, e)
		}
		if e.Wanted || e.asked {
			held++ // one placed already counts: the file may be its own, not the one still wanted
		}
	}
	if differs {
		if !t.numberedDay(rel, p, want, refs) {
			return nil
		}
		return want
	}
	if len(want) == 0 || held > max(len(p.Show.Episodes), len(p.Show.Absolute), 1) {
		return nil
	}
	return want
}

// numberedDay says the download's one video, named by its air day alone, is
// the wanted episodes: they all aired that day, and the release holds that
// many ("S02E02", a running number). A file that names another episode of
// that day is not.
func (t ShowTarget) numberedDay(rel, p releasename.Result, want []Episode, refs []mediafiles.EpisodeRef) bool {
	holds := 1
	if rel.Show != nil {
		holds = max(1, len(rel.Show.Episodes), len(rel.Show.Absolute))
	}
	return t.oneVideo && p.Kind.Value == releasename.KindDaily && !mediafiles.IsPack(rel) &&
		len(want) > 0 && len(want) <= holds && !mediafiles.NamesOneOfDay(p, refs) &&
		!slices.ContainsFunc(want, func(e Episode) bool { return e.Ref.AirDay != p.Show.AirDate })
}

// othersDay says a file named by its air day is of a day whose episodes this
// download was not grabbed for: whichever it holds, nobody has to place it.
func (t ShowTarget) othersDay(p releasename.Result, refs []mediafiles.EpisodeRef, byItem map[int64]Episode) bool {
	if p.Kind.Value != releasename.KindDaily {
		return false
	}
	day := mediafiles.EpisodesOn(p.Show.AirDate, refs)
	return len(day) > 0 && !slices.ContainsFunc(day, func(r mediafiles.EpisodeRef) bool { return byItem[r.ItemID].Wanted || byItem[r.ItemID].asked })
}

// parse reads a file or release name of the download, seasons named by their
// name included, as search reads them.
func (t ShowTarget) parse(name string, size int64, refs []mediafiles.EpisodeRef) releasename.Result {
	return mediafiles.ParseForShow(name, releasename.Hints{Size: size}, t.Show, t.Others, t.Order, refs, t.numbering)
}

// extraName reports a file named as a bonus video (featurette, trailer,
// extras), which a hidden-name fallback must not take for the episode.
func extraName(path string) bool {
	words := strings.FieldsFunc(strings.ToLower(filepath.Base(path)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, w := range words {
		switch w {
		case "featurette", "featurettes", "extras", "extra", "trailer", "bonus", "interview", "deleted", "behindthescenes":
			return true
		}
	}
	return false
}

// releaseLabel names the episode numbers a release name gives: S02E06,
// S02E06E07 or a running number.
func releaseLabel(p releasename.Result) string {
	sh := p.Show
	switch {
	case len(sh.Seasons) > 0 && len(sh.Episodes) > 0:
		out := fmt.Sprintf("S%02d", sh.Seasons[0])
		for _, n := range sh.Episodes {
			out += fmt.Sprintf("E%02d", n)
		}
		return out
	case len(sh.Absolute) > 0:
		parts := make([]string, len(sh.Absolute))
		for i, n := range sh.Absolute {
			parts[i] = strconv.Itoa(n)
		}
		return strings.Join(parts, ", ")
	}
	return sh.AirDate
}

// PlanEpisodes turns candidate files into copy steps for a show.
func PlanEpisodes(cands []Candidate, t ShowTarget) []mediafiles.PlanStep {
	t.Show.Kind = "show"
	lib := []mediafiles.TitleRef{t.Show}
	refs := make([]mediafiles.EpisodeRef, len(t.Episodes))
	byItem := map[int64]Episode{}
	for i, e := range t.Episodes {
		refs[i] = e.Ref
		byItem[e.Ref.ItemID] = e
	}
	names := t.names()
	videos := videoFiles(cands, names...) + t.videosComing
	t.oneVideo = videos == 1
	t.numbering = mediafiles.NumberingOf(EpisodeFileNames(slices.Concat(t.seen, cands), names...), t.Show, t.Others, t.Order, refs, func(id int64) bool { return byItem[id].Wanted || byItem[id].asked })
	var steps []mediafiles.PlanStep
	aliased := map[int]bool{}       // steps whose episode only an older app's number names
	byOldNumber := map[int64]bool{} // episodes an import before filled by such a number
	for _, f := range t.placed {
		p := t.parse(filepath.Base(f), 0, refs)
		if found, _, _ := mediafiles.MatchRun(p, t.Order, refs); mediafiles.ByAlias(p, found) {
			for _, e := range found {
				byOldNumber[e.ItemID] = true
			}
		}
	}
	for _, c := range cands {
		ext := candidateExt(c.Path)
		s := mediafiles.PlanStep{SourceFile: c.Path, TargetSlotIDs: []int64{}, Why: []string{}}
		named := filepath.Base(c.Path)
		p := t.parse(named, c.Size, refs)
		sample := isSample(c.Path, p, names...)
		if videos == 1 && videoExt[ext] && !p.IsShow() && !sample && !extraName(c.Path) {
			// Usenet posts often hide the file name; the job folder or the
			// grabbed release still names the episode, so read it from there.
			for _, alt := range []string{t.ReleaseName, filepath.Base(filepath.Dir(c.Path))} {
				if ap := t.parse(alt, c.Size, refs); alt != "" && ap.IsShow() && !mediafiles.IsPack(ap) {
					p, named, sample = ap, alt, isSample(alt+ext, ap, names...)
					break
				}
			}
		}
		switch {
		case programExt[ext] || p.Has("executable") || p.Has("double_extension"):
			s.Method, s.Why = "refuse", []string{"a program file, not a video"}
		case !videoExt[ext]:
			s.Method, s.Why = "skip", []string{"not a video file (" + ext + ")"}
		case sample:
			s.Method, s.Why = "refuse", []string{"a sample, not the full video"}
		case !p.IsShow():
			s.Method, s.Why = "skip", []string{"the file name gives no episode numbers; left alone"}
		case mediafiles.IsPack(p):
			s.Method, s.Why = "skip", []string{"the file name names whole seasons, not episodes; left alone"}
		default:
			m := mediafiles.MatchTitle(p, lib)
			if m.Title == nil && strings.TrimSpace(p.Title.Value) == "" {
				for _, alt := range []string{filepath.Base(filepath.Dir(c.Path)), t.ReleaseName} {
					if alt == "" {
						continue
					}
					if fm := mediafiles.MatchTitle(releasename.Parse(alt, releasename.Hints{Show: true}), lib); fm.Title != nil {
						m = fm
						break
					}
				}
			}
			if m.Title == nil {
				if gp, gm, ok := withoutLeadGroup(filepath.Base(c.Path), releasename.Hints{Size: c.Size, Show: true}, lib); ok && gp.IsShow() && !mediafiles.IsPack(gp) {
					p, m = gp, gm
				}
			}
			if m.Title == nil && t.ReleaseName != "" && !namesOther(c.Path, p, t.Show, t.Others) && (shortNameOf(p.Title.Value, t) ||
				bracketedName(c.Path, p.Title.Value, append([]string{t.Show.Name}, t.Show.Aliases...))) {
				// Grabbed for this show, and the group shortens its name on
				// the files ("[Judas] Beerus - S01E05"): take the show
				// from the grab and only the episode from the file, as Sonarr
				// does. So is a local name with the show's own in brackets. A
				// file naming another show is still refused.
				m = mediafiles.Match{Title: &lib[0], Conf: releasename.Likely, Detail: "the show the download was grabbed for"}
			}
			if m.Title == nil {
				s.Method, s.Why = "refuse", []string{"does not match the show: " + m.Detail}
				break
			}
			found, _, why := mediafiles.MatchRun(p, t.Order, refs)
			aliased[len(steps)] = mediafiles.ByAlias(p, found)
			var eps, want []Episode
			for _, f := range found {
				e := byItem[f.ItemID]
				eps = append(eps, e)
				if e.Wanted {
					want = append(want, e)
				}
			}
			grabbedAs := ""
			// A file whose own name says another episode is not the one grabbed.
			if len(want) == 0 && !t.namesAnother(p, found) {
				if g := t.grabbed(p, refs); len(g) > 0 {
					// Search took this release for these episodes (scene or
					// running numbers); the import keeps that choice.
					grabbedAs = releaseLabel(p)
					eps, want = g, g
				}
			}
			if len(found) == 0 && grabbedAs == "" {
				s.Method, s.Why, s.Unmatched = "skip", []string{why + "; left alone"}, !t.othersDay(p, refs, byItem)
				break
			}
			if len(want) == 0 {
				s.Method, s.Why = "skip", []string{labels(eps) + notFilledWhy}
				// Our number and the older app's may mean two episodes, so a
				// file beside one placed by the other number may be the only
				// copy: a person decides, unless this very file was placed.
				s.Unmatched = !slices.Contains(t.placed, c.Path) && (aliased[len(steps)] ||
					slices.ContainsFunc(eps, func(e Episode) bool { return byOldNumber[e.Ref.ItemID] }))
				break
			}
			if c := t.orderClash(eps); c != "" {
				s.Method, s.Why = "refuse", []string{c + " is not in the chosen episode order, and its TMDB number names another episode in that order"}
				break
			}
			s.Method = "hardlink"
			for _, e := range want {
				s.TargetSlotIDs = append(s.TargetSlotIDs, e.SlotID)
			}
			if t.spares != nil && ListsEpisodes(named, p) {
				for _, e := range eps {
					if !e.Wanted && e.SlotID > 0 {
						t.spares[c.Path] = append(t.spares[c.Path], e.SlotID)
					}
				}
			}
			s.TargetPath = filepath.Join(t.LibraryPath, filepath.FromSlash(t.episodePath(p, c.Path, eps)))
			s.Confidence = confidence(m.Conf)
			s.Why = []string{m.Detail, "holds " + labels(eps)}
			if grabbedAs != "" {
				s.Why[1] += " (grabbed as " + grabbedAs + ")"
			}
			if s.Confidence < MinConfidence {
				s.Method = "refuse"
				s.Why = append(s.Why, "too unsure to import without you")
			}
		}
		steps = append(steps, s)
	}
	order := make([]int, 0, len(steps))
	for i := range steps {
		if steps[i].Method == "hardlink" {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool {
		return sizeOf(cands, steps[order[a]].SourceFile) > sizeOf(cands, steps[order[b]].SourceFile)
	})
	taken := map[int64]int{} // the step that fills each Slot
	for _, i := range order {
		clash := false
		for _, id := range steps[i].TargetSlotIDs {
			by, ok := taken[id]
			clash = clash || ok
			// Our number and the older app's may mean two episodes: neither
			// file is a mere second copy.
			steps[i].Unmatched = steps[i].Unmatched || ok && aliased[i] != aliased[by]
		}
		if clash {
			steps[i].Method, steps[i].TargetPath = "skip", ""
			steps[i].Why = append(steps[i].Why, biggerEpisodeWhy)
			continue
		}
		for _, id := range steps[i].TargetSlotIDs {
			taken[id] = i
		}
	}
	return steps
}

func heldFrom(recorded []string, rel string) string {
	want := "/" + strings.TrimPrefix(filepath.ToSlash(rel), "/")
	for _, r := range recorded {
		s := filepath.ToSlash(r)
		if i := strings.LastIndex(s, "."); i > 0 && strings.HasSuffix(s[:i], want) {
			if _, err := strconv.Atoi(s[i+1:]); err == nil {
				s = s[:i]
			}
		}
		if strings.HasSuffix(s, want) {
			if _, err := os.Lstat(r); err == nil {
				return r
			}
		}
	}
	return ""
}

type showSlot struct {
	sl      mediafiles.Slot
	it      mediafiles.Item
	live    bool
	step    int
	lie     string
	outcome string
	to      mediafiles.SlotState
	reason  string
}

var showImportEntered func(id int64)
