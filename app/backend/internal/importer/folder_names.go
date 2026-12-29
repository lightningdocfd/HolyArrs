package importer

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer/tags"
)

// numberWord is what a ripper writes for a track it has no title for, such as
// "Track" in "03 - Track 03".
var numberWord = regexp.MustCompile(`(?i)^(?:(?:unknown|audio|cd)[\s_]*)*(?:track|title|titel|titre|t[ií]tulo|piste|pista|traccia|spur|faixa|unknown|untitled|audio)?[\s\d._#()\[\]-]*$`)

var (
	// guestTail and remasterTail are what may follow a title that is still
	// exactly the track's. Unlike songTail they leave a radio edit, a mono mix
	// or a clean version apart: those are other recordings of the song.
	guestTail    = regexp.MustCompile(`(?i)\s*(?:[(\[]\s*(?:feat\.?|ft\.?|featuring)\s[^()\[\]]*[)\]]|\s(?:feat\.?|ft\.?|featuring)\s[^()\[\]]*)$`)
	remasterTail = regexp.MustCompile(`(?i)\s*(?:[(\[]\s*` + remastered + `\s*[)\]]|\s-\s` + remastered + `)$`)
	otherVersion = regexp.MustCompile(`(?i)\b(?:live|acoustic|demo|instrumental|karaoke|(?:re)?mix(?:es)?|unplugged|session|edit|version|mono|stereo|clean|explicit)\b`)
)

const remastered = `(?:(?:19|20)\d{2}\s+)?(?:digital(?:ly)?\s+)?remaster(?:ed)?(?:\s+(?:version|(?:19|20)\d{2}))?`

// songKey is what two writings of exactly the same title have in common.
func songKey(title string) string {
	for range 3 {
		title = remasterTail.ReplaceAllString(title, "")
		if !otherVersion.MatchString(guestTail.FindString(title)) {
			title = guestTail.ReplaceAllString(title, "")
		}
	}
	return foldAnd(title)
}

type readTags func(path string) (tags.Tags, error)

// namedFile is an audio file of a folder with what its name says.
type namedFile struct {
	path      string
	disc, num int
	text      string    // what follows the number, or the title tag when the name has no title
	tags      tags.Tags // once tagged is set
	tagged    bool
}

// titles are the readings of what follows the number: all of it, what follows
// each " - " in it, and all but its first or last part.
func (f *namedFile) titles() []string {
	out, rest := []string{f.text}, f.text
	for {
		_, after, ok := strings.Cut(rest, " - ")
		if !ok {
			break
		}
		rest = after
		out = append(out, rest)
	}
	for _, w := range titleAndRest(f.text) {
		out = append(out, w[0])
	}
	return out
}

// titleAndRest cuts the first part and the last part off a name, each a title
// with the part cut off: "Lab Band - Dawn", "Dawn - Lab Band", "lab_band-dawn".
func titleAndRest(text string) [][2]string {
	sep := " - "
	if !strings.Contains(text, " ") {
		sep = "-"
	}
	i, j := strings.Index(text, sep), strings.LastIndex(text, sep)
	if i < 0 {
		return nil
	}
	return [][2]string{{text[i+len(sep):], text[:i]}, {text[:j], text[j+len(sep):]}}
}

// otherTitle says the file has a title, and that title is not name, also not a
// cut or longer writing of it. A misspelled title is for resembles, and only
// the files beside it can tell a translated title from another song.
func (f *namedFile) otherTitle(name string) bool {
	n, a := fold(name), foldAnd(name)
	if n == "" || strings.Contains(fold(f.text), n) || strings.Contains(foldAnd(f.text), a) {
		return false
	}
	for _, t := range f.titles() {
		if numberWord.MatchString(t) || sameSong(t, name) || strings.HasPrefix(n, fold(t)) || strings.HasPrefix(a, foldAnd(t)) {
			return false
		}
	}
	return true
}

// resembles says a title of the file may be a misspelled or shortened writing
// of one of names (see titleCore), such as "Harbor" of "Harbour" or "Pt. 2" of
// "Part 2".
func (f *namedFile) resembles(names ...[]rune) bool {
	return slices.ContainsFunc(f.titles(), func(t string) bool {
		core := titleCore(t)
		return slices.ContainsFunc(names, func(n []rune) bool { return alike(core, n) })
	})
}

// titleCore is a title without the tails and the brackets behind it.
func titleCore(title string) []rune {
	title = songName(title)
	if i := strings.IndexAny(title, "(["); i > 0 {
		title = title[:i]
	}
	return []rune(foldAnd(title))
}

// alike says at least half of the longer title is the same in both, by the
// letters to change, add or leave out.
func alike(a, b []rune) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(a) == 0 || 2*(len(b)-len(a)) > len(b) {
		return false
	}
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i, x := range a {
		corner := row[0]
		row[0] = i + 1
		for j, y := range b {
			change := corner
			if x != y {
				change++
			}
			corner = row[j+1]
			row[j+1] = min(change, corner+1, row[j]+1)
		}
	}
	return 2*row[len(b)] <= len(b)
}

// folderFiles are the numbered audio files of one folder.
type folderFiles struct {
	byNum map[[2]int][]*namedFile // by disc and number
	// byTitle has each file under its title, with what else its name holds,
	// folded: only the artist's name may stand there.
	byTitle map[string]map[*namedFile]string
	mixed   bool // one number on two titles: more than one album, or no order at all
}

// folderNames reads folders, each once however many albums ask for it.
type folderNames struct {
	list func(dir string) []string
	tags readTags                // nil: tags are not used
	dirs map[string]*folderFiles // by folder, with "/" behind it for an album of several discs
}

func newFolderNames(list func(dir string) []string, read readTags) *folderNames {
	return &folderNames{list: list, tags: read, dirs: map[string]*folderFiles{}}
}

// plannedFiles reads the files of one plan.
func plannedFiles(cands []Candidate, read readTags) *folderNames {
	var byDir map[string][]string
	return newFolderNames(func(dir string) []string {
		if byDir == nil {
			byDir = map[string][]string{}
			for _, c := range cands {
				d := filepath.Dir(c.Path)
				byDir[d] = append(byDir[d], c.Path)
			}
		}
		return byDir[dir]
	}, read)
}

// filesOnDisk reads the files of folders on disk.
func filesOnDisk(useTags bool) *folderNames {
	var read readTags
	if useTags {
		read = tags.ReadFile
	}
	return newFolderNames(func(dir string) []string {
		es, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		out := make([]string, 0, len(es))
		for _, e := range es {
			if !e.IsDir() {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
		return out
	}, read)
}

// tagsOf are the file's tags, empty when it has none or tags are not used.
func (n *folderNames) tagsOf(f *namedFile) tags.Tags {
	if !f.tagged && n.tags != nil {
		f.tags, _ = n.tags(f.path)
	}
	f.tagged = true
	return f.tags
}

func (n *folderNames) titleTag(f *namedFile) string { return n.tagsOf(f).Title }

func (n *folderNames) folder(dir string, discs int) *folderFiles {
	key := dir
	if discs > 1 {
		key += "/"
	}
	if ff := n.dirs[key]; ff != nil {
		return ff
	}
	ff := &folderFiles{byNum: map[[2]int][]*namedFile{}, byTitle: map[string]map[*namedFile]string{}}
	n.dirs[key] = ff
	var files []*namedFile
	for _, p := range n.list(dir) {
		if !IsAudio(filepath.Ext(p)) || IsAppleDouble(filepath.Base(p)) {
			continue
		}
		f := fileNamed(p, discs)
		if f.disc == 0 || f.num == 0 {
			continue // its name gives no place on the album
		}
		at := [2]int{f.disc, f.num}
		for _, o := range ff.byNum[at] {
			if songKey(f.text) != songKey(o.text) && !numberWord.MatchString(f.text) && !numberWord.MatchString(o.text) {
				ff.mixed = true
				return ff
			}
		}
		files, ff.byNum[at] = append(files, f), append(ff.byNum[at], f)
	}
	for _, f := range files {
		if numberWord.MatchString(f.text) {
			f.text = n.titleTag(f)
		}
		ff.addTitle(f, f.text, "")
		for _, w := range titleAndRest(f.text) {
			ff.addTitle(f, w[0], fold(w[1]))
		}
	}
	return ff
}

func (ff *folderFiles) addTitle(f *namedFile, title, rest string) {
	k := songKey(title)
	if k == "" {
		return
	}
	if ff.byTitle[k] == nil {
		ff.byTitle[k] = map[*namedFile]string{}
	}
	if _, ok := ff.byTitle[k][f]; !ok {
		ff.byTitle[k][f] = rest
	}
}

// fileNamed reads the disc, number and title out of a file name.
func fileNamed(p string, discs int) *namedFile {
	base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	f := &namedFile{path: p}
	f.disc, f.num = numberOf(base, discs)
	if f.disc == 0 {
		f.disc = discOf(p)
	}
	if f.disc == 0 && discs == 1 {
		f.disc = 1
	}
	if m := leadNum.FindStringIndex(base); m != nil {
		base = base[m[1]:]
	} else if m := midNum.FindStringIndex(base); m != nil {
		base = base[m[1]:]
	}
	f.text = strings.TrimSpace(strings.TrimLeft(base, " \t-_.)]"))
	return f
}
