package importer

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Side files: subtitle files that came with a download are brought into the
// Library beside their video on import, when that is turned on (off by
// default, srt only). A file already in the Library is never replaced.

// SideFiles is the side files setting.
type SideFiles struct {
	On    bool     `json:"on"`
	Types []string `json:"types"`
}

const sideGroup, sideOnKey, sideTypesKey = "where_files_go", "side_files", "side_file_types"

// ErrSideFileTypes is returned for a bad list of side file types.
var ErrSideFileTypes = errors.New("list 1 to 10 file types, such as srt or ass, each 1 to 8 letters or digits")

// languageOf turns a language word or code into its code ("" when unknown).
// The subtitles module hands its own over at startup with UseLanguages.
var languageOf = func(string) string { return "" }

// UseLanguages sets how side file names are read for their language.
func UseLanguages(f func(string) string) {
	if f != nil {
		languageOf = f
	}
}

// Language is the language a word in a file name stands for, or "".
func Language(word string) string { return languageOf(word) }

// ReadSideFiles loads the side files setting; off with srt when never saved.
func ReadSideFiles(ctx context.Context, db database.Lister) SideFiles {
	out := SideFiles{Types: []string{"srt"}}
	_ = database.EachSetting(ctx, db, sideGroup, func(k, v string) {
		switch k {
		case sideOnKey:
			out.On = v == "true"
		case sideTypesKey:
			if ts, err := cleanSideTypes(strings.Split(v, ",")); err == nil {
				out.Types = ts
			}
		}
	})
	return out
}

// SaveSideFiles checks and stores the side files setting.
func SaveSideFiles(ctx context.Context, s *database.Store, in SideFiles, by domain.Actor) (SideFiles, error) {
	ts, err := cleanSideTypes(in.Types)
	if err != nil {
		return SideFiles{}, err
	}
	in.Types = ts
	err = s.Write(ctx, func(tx *sql.Tx) error {
		now := time.Now()
		if err := database.PutSetting(tx, sideGroup, sideOnKey, strconv.FormatBool(in.On), by, now); err != nil {
			return err
		}
		return database.PutSetting(tx, sideGroup, sideTypesKey, strings.Join(ts, ","), by, now)
	})
	return in, err
}

func cleanSideTypes(in []string) ([]string, error) {
	var out []string
	for _, t := range in {
		t = strings.ToLower(strings.TrimLeft(strings.TrimSpace(t), "."))
		if t == "" {
			continue
		}
		if len(t) > 8 || strings.ContainsFunc(t, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }) || IsVideo("."+t) {
			return nil, ErrSideFileTypes
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 || len(out) > 10 {
		return nil, ErrSideFileTypes
	}
	return out, nil
}

// sideFile is one side file and where it goes.
type sideFile struct{ src, target string }

// sideFilesFor picks the side files of video among candidates and names each
// beside target. A side file is the video's when (1) its name starts with the
// video's name, or it sits in a folder named after the video; (2) for a show,
// its name has the same episode numbers; or (3) onlyVideo: the download has a
// single real video. So a pack whose subtitles are named only by language
// gets none. Each name is the video's new name, the language code and tags
// read from the side file, then a copy number when two would collide.
func sideFilesFor(video, target string, candidates []string, onlyVideo, show bool, types []string) []sideFile {
	stem := nameStem(filepath.Base(video))
	tstem := strings.TrimSuffix(target, filepath.Ext(target))
	short := releaseStem(filepath.Base(video))
	var eps string
	if show {
		eps = episodeKey(filepath.Base(video))
	}
	cands := slices.Clone(candidates)
	slices.Sort(cands)
	used := map[string]bool{}
	var out []sideFile
	for _, c := range cands {
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(c), "."))
		if !slices.Contains(types, ext) {
			continue
		}
		cstem := strings.TrimSuffix(filepath.Base(c), filepath.Ext(c))
		var tags string
		switch {
		case strings.EqualFold(cstem, stem):
		case len(cstem) > len(stem) && strings.EqualFold(cstem[:len(stem)+1], stem+"."):
			tags = withoutTitleWords(cstem[len(stem)+1:], stem, "") // an episode's title can follow: "Show.S01E05.As.You.Were.en"
		case short != stem && len(cstem) > len(short) && strings.EqualFold(cstem[:len(short)+1], short+"."):
			// "x.en.srt" beside "x.mkv.ts" (#1615).
			tags = withoutTitleWords(cstem[len(short)+1:], short, "")
		case filepath.Dir(c) != filepath.Dir(video) && strings.EqualFold(filepath.Base(filepath.Dir(c)), stem):
			tags = withoutTitleWords(cstem, "", stem)
		case eps != "" && episodeKey(filepath.Base(c)) == eps:
			tags = withoutTitleWords(cstem, "", stem)
		case onlyVideo:
			tags = withoutTitleWords(cstem, "", stem)
		default:
			continue
		}
		suffix := sideSuffix(tags)
		name := tstem + suffix + "." + ext
		for n := 1; used[strings.ToLower(name)]; n++ {
			name = tstem + suffix + "." + strconv.Itoa(n) + "." + ext
		}
		used[strings.ToLower(name)] = true
		out = append(out, sideFile{src: c, target: name})
	}
	return out
}

// titleWords are the language codes and names that film titles and release
// names are full of ("How to Be Single", "Lo-Fi", "So Long", "[TG]"), each
// with what may follow it when it does name a language ("ha-NG", "ht_HT").
var titleWords = map[string]string{
	"as": "in", "be": "by", "eo": "", "gd": "gb", "ha": "ng ne gh", "hat": "", "hau": "", "hausa": "", "haitian": "creole", "ht": "ht",
	"ibo": "", "ig": "ng", "igbo": "", "jav": "", "kir": "", "ky": "kg", "lao": "", "lo": "la", "mg": "mg",
	"mo": "md", "mol": "", "moldavian": "", "moldovan": "", "mt": "mt", "or": "in", "ori": "",
	"sd": "pk in", "so": "so et ke dj", "som": "", "somali": "", "su": "id", "sun": "", "tg": "tj", "xhosa": "", "yo": "ng bj", "yor": "", "yoruba": "",
}

// releaseWords of them are also a quality or a group, which stand after a number too.
var releaseWords = []string{"gd", "ht", "mg", "sd"}

// withoutTitleWords blanks the title and the titleWords that don't name the
// subtitle's language. before is the part of the name that was cut off already.
func withoutTitleWords(side, before, video string) string {
	words, cut, title := sideWords(side), sideWords(before), sideWords(video)
	own := titleLen(words, title)
	var out []string
	for i, w := range words {
		code, _, _ := strings.Cut(w, "-")
		if _, ok := titleWords[code]; ok && !namesLanguage(words, i, cut, title) || !ok && i < own {
			w = "-" // keeps its place, so its neighbours don't look like "pt_BR"
		}
		out = append(out, w)
	}
	return strings.Join(out, ".")
}

// titleLen is how many words at the start of a side file's name are the title:
// all before the year or episode number, or the title the video's name has.
func titleLen(words, video []string) int {
	ends := func(in []string) int {
		return max(0, slices.IndexFunc(in, func(w string) bool { return in[0] != w && (year.MatchString(w) || episodeNo.MatchString(w)) }))
	}
	if n := ends(words); n > 0 {
		return n
	}
	n := ends(video)
	if n == 0 || len(words) < n || !slices.Equal(words[:n], video[:n]) {
		return 0
	}
	if n == 1 && !slices.ContainsFunc(words[1:], func(w string) bool { return languageOf(w) != "" }) {
		return 0 // "it.srt" beside "It.2017" is Italian
	}
	return n
}

// namesLanguage says whether the title word at i names a language: at the end
// of the name, alone or after the title, and not one the video's name has too.
func namesLanguage(words []string, i int, cut, title []string) bool {
	code, region, _ := strings.Cut(words[i], "-")
	regions := strings.Fields(titleWords[code])
	if region != "" && !slices.Contains(regions, region) {
		return false // "lo-fi", "yo-yo"
	}
	if !lastWord(words, i) && (!slices.Contains(regions, words[i+1]) || !lastWord(words, i+1)) {
		return false
	}
	if i == 1 && strings.Trim(words[0], "0123456789") == "" {
		return true // a track: "2_eo"
	}
	other := region != "" && region != code // "be-BY" is no title word, "so-so" can be one
	if i > 0 && !other && (slices.Contains(releaseWords, code) || !titleIsOver(slices.Concat(cut, words[:i]), title)) {
		return false
	}
	times := func(in []string) int {
		return len(slices.DeleteFunc(slices.Clone(in), func(w string) bool { return w != words[i] }))
	}
	return times(words) > times(title)
}

// lastWord says whether only tags or a copy number ("so.1") follow the word at i.
func lastWord(words []string, i int) bool {
	return !slices.ContainsFunc(words[i+1:], func(w string) bool {
		_, err := strconv.Atoi(w)
		return !slices.Contains([]string{"forced", "foreign", "default", "full", "signs", "hi", "cc", "sdh"}, w) && (err != nil || len(w) > 2)
	})
}

var (
	afterTitle = regexp.MustCompile(`^((19|20)\d\d|\d{3,4}[pi]|[xh]26[45]|(blu-?ray|web(-?(dl|rip))?|(bd|br|dvd|hd)rip|hdtv)(-.+)?)$`)
	year       = regexp.MustCompile(`^(19|20)\d\d$`)
	episodeNo  = regexp.MustCompile(`^(s\d+)?e\d+|^\d+x\d+$`)
)

// titleIsOver says whether the title has ended before the next word: after a
// number or "sub", when all words are the video's own ("Movie.Name.be"), or
// behind the year, quality or source ("Movie.2016.YTS.be"). An episode's own title
// can follow its number ("S01E05.Born.to.Be").
func titleIsOver(before, title []string) bool {
	last := before[len(before)-1]
	if strings.ContainsAny(last, "0123456789") || slices.Contains([]string{"sub", "subs", "subtitle", "subtitles"}, last) {
		return true
	}
	for i, w := range slices.Backward(before) {
		if episodeNo.MatchString(w) {
			return false
		}
		if afterTitle.MatchString(w) && (i > 0 || w[0] > '9') { // "1917" can be the title
			return true
		}
	}
	return !slices.ContainsFunc(before, func(w string) bool { return !slices.Contains(title, w) })
}

// sideWords is a file name in lower case, split into words.
func sideWords(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return r == '.' || r == '_' || r == ' ' || r == '[' || r == ']' || r == '(' || r == ')'
	})
}

// episodeKey is the season and episode numbers a name carries, or "".
func episodeKey(name string) string {
	p := releasename.Parse(name, releasename.Hints{})
	if p.Show == nil || len(p.Show.Episodes) == 0 {
		return ""
	}
	parts := []string{}
	for _, s := range p.Show.Seasons {
		parts = append(parts, "s"+strconv.Itoa(s))
	}
	for _, e := range p.Show.Episodes {
		parts = append(parts, "e"+strconv.Itoa(e))
	}
	return strings.Join(parts, "")
}

// sideSuffix reads a language and the forced or hearing impaired tags from
// the words of a side file name: ".en", ".en.forced", ".en.hi" or "". The
// language stands behind the title, so a later one counts ("No.Way.eng"), but
// not right after another ("pt_BR", "Spanish Latin"), and two letters only at
// the end and over two letters ("English.YTS.LT").
func sideSuffix(tags string) string {
	lang, forced, hi := "", false, false
	at, short := -1, false // where lang was read, and whether from two letters
	words := sideWords(tags)
	for i, w := range words {
		switch w {
		case "forced", "foreign":
			forced = true
			continue
		case "hi", "cc", "sdh":
			hi = true
			continue
		}
		l := languageOf(w)
		if l == "" {
			continue
		}
		if lang == "" || at < i-1 && (len(w) > 2 || short && lastWord(words, i)) {
			lang, short = l, len(w) == 2
		}
		at = i
	}
	if lang == "" {
		return ""
	}
	s := "." + lang
	if hi {
		s += ".hi"
	}
	if forced {
		s += ".forced"
	}
	return s
}

// sideCandidates lists the files beside a video and in Subs folders under its
// folder, and how many real and sample videos that folder holds. A video
// of plan is a real one whatever its name, unless it was refused as a sample.
func sideCandidates(dir string, plan []mediafiles.PlanStep) (files []string, real, all int) {
	kept := map[string]bool{}
	for _, s := range plan {
		kept[filepath.Clean(s.SourceFile)] = !slices.ContainsFunc(s.Why, func(w string) bool { return strings.HasPrefix(w, "a sample,") })
	}
	var walk func(d string, depth int, inSubs bool)
	walk = func(d string, depth int, inSubs bool) {
		ents, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range ents {
			p := filepath.Join(d, e.Name())
			switch {
			case e.IsDir():
				low := strings.ToLower(e.Name())
				if depth < 2 && (inSubs || low == "subs" || low == "subtitles") {
					walk(p, depth+1, true)
				}
			case e.Type().IsRegular():
				if IsVideo(candidateExt(p)) {
					all++
					if kept[p] || !isSample(p, releasename.Parse(e.Name(), releasename.Hints{})) {
						real++
					}
					continue
				}
				files = append(files, p)
			}
		}
	}
	walk(dir, 0, false)
	return files, real, all
}

// placeSideFiles brings the side files of each placed video along, linked
// or copied as the video was. from is what the import read: only a folder
// download may take every side file for its single video. It never replaces
// a file already in the Library and never fails the import. ready, when set,
// says which files are complete; the others are left for later, and so is
// the single-video rule: the other videos may not be on disk yet.
func (im *Importer) placeSideFiles(ctx context.Context, from string, plan []mediafiles.PlanStep, res []mediafiles.PlaceResult, show bool, ready func(string) bool) {
	cfg := ReadSideFiles(ctx, im.Store.Read())
	if !cfg.On {
		return
	}
	ops := im.Ops
	if ops.Link == nil {
		ops.Link = os.Link
	}
	if ops.Copy == nil {
		ops.Copy = copyFile
	}
	ops.Move = nil
	for i, s := range plan {
		if i >= len(res) || res[i].Outcome != "placed" || s.TargetPath == "" {
			continue
		}
		for _, sf := range sidesOf(from, s, plan, show, cfg.Types, ready) {
			placeSideFile(sf, ops)
		}
	}
}

// sidesOf lists the side files that go with s, one video of plan. ready is as
// for placeSideFiles.
func sidesOf(from string, s mediafiles.PlanStep, plan []mediafiles.PlanStep, show bool, types []string, ready func(string) bool) []sideFile {
	fi, err := os.Stat(from)
	folder := err == nil && fi.IsDir()
	cands, real, all := sideCandidates(filepath.Dir(s.SourceFile), plan)
	if ready != nil {
		cands = slices.DeleteFunc(cands, func(p string) bool { return !ready(p) })
	}
	return sideFilesFor(s.SourceFile, s.TargetPath, cands, folder && ready == nil && real == 1 && all <= 2, show, types)
}

// placeSideFile places one side file, keeping any file already at its target.
func placeSideFile(sf sideFile, ops Ops) {
	if _, err := os.Lstat(sf.target); err == nil {
		if sameFileSize(sf.src, sf.target) {
			return // brought in before
		}
		log.Printf("importer: kept %s already in the Library; the side file %s was not brought in", sf.target, sf.src)
		return
	}
	r := place(mediafiles.PlanStep{SourceFile: sf.src, TargetPath: sf.target, Method: "hardlink"}, ops, time.Time{})
	if r.Outcome != "placed" {
		log.Printf("importer: side file %s not brought in: %s", sf.src, r.Error)
	}
}
