package importer

import (
	"path/filepath"
	"slices"
	"strings"
)

// movedUp finds the files that are not the track of their number. The
// recording id in a file's tags says so by itself. Without one, exactly the
// title of another track does, in a folder that speaks the album's titles:
// "04 - Night Train" is track 3 when "03 - Hidden Tune" stands in its place.
type movedUp struct {
	tracks []Track
	artist string // folded
	names  *folderNames
	discs  int
	at     map[[2]int]int            // the place in tracks of a disc and number
	keys   []string                  // by place in tracks, its songKey
	cores  [][]rune                  // by place in tracks, its titleCore
	recs   map[string]int            // by recording id, the place in tracks; noTrack when two have it
	twins  map[writtenOn]int         // how many tracks of a disc have one title
	dirs   map[string]map[string]int // by folder and path, what of answers
	byID   map[string]bool           // by path, placed by recording id
}

type writtenOn struct {
	disc int
	key  string
}

func newMovedUp(tracks []Track, artist string, names *folderNames) *movedUp {
	m := &movedUp{tracks: tracks, artist: fold(artist), names: names, discs: 1, at: map[[2]int]int{}, twins: map[writtenOn]int{}, recs: map[string]int{}, byID: map[string]bool{}, dirs: map[string]map[string]int{}}
	for i, tr := range tracks {
		m.discs = max(m.discs, tr.Disc)
		if _, ok := m.at[[2]int{tr.Disc, tr.Number}]; !ok {
			m.at[[2]int{tr.Disc, tr.Number}] = i
		}
		key := songKey(tr.Name)
		m.keys = append(m.keys, key)
		m.cores = append(m.cores, titleCore(tr.Name))
		m.twins[writtenOn{tr.Disc, key}]++
		if id := strings.ToLower(tr.RecordingID); id != "" {
			if _, two := m.recs[id]; two {
				i = noTrack
			}
			m.recs[id] = i
		}
	}
	return m
}

// noTrack marks a song that stands in the place of a moved file's track.
const noTrack = -1

// of is for a file whose number is that of no track, or of one with another
// title: the place in tracks of the track it really is, or noTrack when it is
// none. ok is false when the folder proves nothing and the usual rules hold.
func (m *movedUp) of(p string) (place int, ok bool) {
	dir := filepath.Dir(p)
	known, done := m.dirs[dir]
	if !done {
		known = m.read(m.names.folder(dir, m.discs))
		m.dirs[dir] = known
	}
	if place, ok = known[p]; !ok {
		place = noTrack
	}
	return place, ok
}

// why is what put a file on a track other than by its number.
func (m *movedUp) why(p string) string {
	if m.byID[p] {
		return "the recording id in the file's tags is that of this track"
	}
	return "its title is exactly that of this track, which counts for more than its number"
}

func (m *movedUp) read(ff *folderFiles) map[string]int {
	if ff.mixed {
		return nil
	}
	out := m.recorded(ff)
	titled, exact := map[int][]*namedFile{}, map[*namedFile]bool{}
	for _, i := range m.at {
		if fs := m.titled(ff, i); len(fs) > 0 {
			titled[i] = fs
			for _, f := range fs {
				exact[f] = true
			}
		}
	}
	strange, speaks := m.strangers(ff)
	if len(titled) == 0 || !speaks {
		return out
	}
	for i, fs := range titled {
		tr := m.tracks[i]
		holders := ff.byNum[[2]int{tr.Disc, tr.Number}]
		// A song that is no track gives way when such songs explain how far the
		// number moved up. Else it may be the track in another language.
		before := 0
		for at := range strange {
			if at[0] == tr.Disc && at[1] < fs[0].num {
				before++
			}
		}
		stays := func(f *namedFile) bool {
			to, placed := out[f.path]
			return !m.givesWay(f, i, exact[f]) || !exact[f] && !(placed && to != noTrack) && (fs[0].num < tr.Number || before < fs[0].num-tr.Number)
		}
		elsewhere := func(f *namedFile) bool { to, ok := out[f.path]; return ok && to != noTrack && to != i }
		if slices.ContainsFunc(holders, stays) || slices.ContainsFunc(fs, elsewhere) {
			continue
		}
		for _, f := range holders {
			if _, ok := out[f.path]; !ok {
				out[f.path] = noTrack
			}
		}
		for _, f := range fs {
			if to, ok := out[f.path]; !ok || to == noTrack {
				out[f.path] = i
			}
		}
	}
	return out
}

// recording is the place in tracks of the track whose recording id is in the
// file's tags.
func (m *movedUp) recording(f *namedFile) (int, bool) {
	if len(m.recs) == 0 {
		return noTrack, false
	}
	i, ok := m.recs[strings.ToLower(m.names.tagsOf(f).RecordingID)]
	return i, ok && i != noTrack
}

// recorded places the files whose name is not that of the track of their
// number by the recording id in their tags. The other files keep their tags
// unread. An id on files of two numbers is wrong on one of them, and one of a
// track that has its own file adds nothing: both count for nothing.
func (m *movedUp) recorded(ff *folderFiles) map[string]int {
	out := map[string]int{}
	if len(m.recs) == 0 {
		return out
	}
	byTrack := map[int][]*namedFile{}
	for at, fs := range ff.byNum {
		own, numbered := m.at[at]
		for _, f := range fs {
			if numbered && !f.otherTitle(m.tracks[own].Name) {
				continue
			}
			if i, ok := m.recording(f); ok {
				byTrack[i] = append(byTrack[i], f)
			}
		}
	}
	for i, fs := range byTrack {
		holders := ff.byNum[[2]int{m.tracks[i].Disc, m.tracks[i].Number}]
		if slices.ContainsFunc(fs, func(f *namedFile) bool { return f.disc != fs[0].disc || f.num != fs[0].num }) ||
			slices.ContainsFunc(holders, func(f *namedFile) bool { return !slices.Contains(fs, f) && !m.givesWay(f, i, false) }) {
			continue
		}
		for _, f := range holders {
			if _, ok := out[f.path]; !ok {
				out[f.path] = noTrack
			}
		}
		for _, f := range fs {
			out[f.path], m.byID[f.path] = i, true
		}
	}
	return out
}

// titled are the files with exactly the title of a track. They count only when
// all have one number, not the track's, and nothing says they are something
// else.
func (m *movedUp) titled(ff *folderFiles, i int) []*namedFile {
	tr, key := m.tracks[i], m.keys[i]
	if m.twins[writtenOn{tr.Disc, key}] > 1 {
		return nil
	}
	var out []*namedFile
	for f, rest := range ff.byTitle[key] {
		if f.disc != tr.Disc || rest != "" && rest != m.artist {
			continue
		}
		if f.num == tr.Number || len(out) > 0 && out[0].num != f.num {
			return nil
		}
		// "Love Song" is not "Love", the track of its number, when it is a track itself.
		if own, ok := m.at[[2]int{f.disc, f.num}]; ok && !f.otherTitle(m.tracks[own].Name) && (m.keys[own] == "" || !strings.Contains(key, m.keys[own])) {
			return nil
		}
		if tag := m.names.titleTag(f); tag != "" && songKey(tag) != key {
			return nil
		}
		out = append(out, f)
	}
	return out
}

// givesWay says neither the name nor the title tag of a file speaks for the
// track whose number it has. When the name is only close to the track's, the
// number decides: "04 - Harbor" is track 4, "Harbour", also beside
// "05 - Harbour". A file with exactly the title of another track is that one,
// however close the two are ("Part 1", "Part 2").
func (m *movedUp) givesWay(f *namedFile, i int, exact bool) bool {
	name := m.tracks[i].Name
	own, known := m.recording(f)
	if fold(f.text) == m.artist || known && own == i {
		return false
	}
	if exact || known {
		return true
	}
	if !f.otherTitle(name) || f.resembles(m.cores[i]) {
		return false
	}
	tag := &namedFile{text: m.names.titleTag(f)}
	return tag.text == "" || tag.otherTitle(name) && !tag.resembles(m.cores[i])
}

// strangers are the numbers of files with the title of no track. speaks says
// the titles in the folder are those of this album: at least as many files
// have the title of a track as have one of none. In a translated album the
// number decides, also beside the original song as a bonus. A title that is
// only close to that of its number, or none at all, says nothing.
func (m *movedUp) strangers(ff *folderFiles) (at map[[2]int]bool, speaks bool) {
	at = map[[2]int]bool{}
	known, unknown := 0, 0
	for num, fs := range ff.byNum {
		own, numbered := m.at[num]
		for _, f := range fs {
			if numbered && !f.otherTitle(m.tracks[own].Name) && !numberWord.MatchString(f.text) ||
				slices.ContainsFunc(m.keys, func(k string) bool { _, ok := ff.byTitle[k][f]; return ok }) {
				known++
				continue
			}
			if fold(f.text) != m.artist && !slices.ContainsFunc(f.titles(), numberWord.MatchString) && (!numbered || !f.resembles(m.cores[own])) {
				at[num] = true
				unknown++
			}
		}
	}
	return at, known >= unknown
}
