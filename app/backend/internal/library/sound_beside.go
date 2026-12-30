package library

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"golang.org/x/text/language"
)

// soundOnly are sound files that are never a music track (importer.IsAudio).
var soundOnly = map[string]bool{".ac3": true, ".eac3": true, ".ec3": true, ".dts": true, ".dtshd": true, ".thd": true, ".truehd": true, ".mp2": true}

// isSoundFile says a file of this name can hold a video's sound.
func isSoundFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return importer.IsAudio(ext) || soundOnly[ext]
}

// soundNamedFor says name is a sound file named like the video called stem
// (its file name without the extension).
func soundNamedFor(stem, name string) bool {
	rest := strings.TrimSuffix(name, filepath.Ext(name))
	if !isSoundFile(name) || len(rest) < len(stem) || !strings.EqualFold(rest[:len(stem)], stem) {
		return false
	}
	rest = rest[len(stem):]
	return rest == "" || strings.ContainsRune(". -_[(", rune(rest[0]))
}

// soundBeside says a sound file named like the video lies next to it
// ("Movie.mka" or "Movie.ger.ac3" with "Movie.mkv"), and which languages such
// files name. Sound in a folder of its own beside the video also counts, by no
// name: a rename doesn't reach in there. Loose in the Library folder root, such
// a folder says nothing about one video.
func soundBeside(root, video string) (bool, []string, error) {
	rel, err := filepath.Rel(root, filepath.Dir(video))
	if err != nil || !filepath.IsLocal(rel) {
		return false, nil, errors.New("the video is outside its Library folder")
	}
	dir := filepath.Join(root, rel)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, nil, err
	}
	stem := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	has, languages := false, []string{}
	for _, e := range entries {
		switch {
		case e.IsDir():
			named, ok := soundFolder(e.Name())
			if !ok || dir == filepath.Clean(root) {
				continue
			}
			found, err := holdsSound(filepath.Join(dir, e.Name()))
			if err != nil {
				return false, nil, err
			}
			if found {
				has = true
				languages = append(languages, named...)
			}
		case soundNamedFor(stem, e.Name()):
			has = true
			languages = append(languages, soundLanguages(stem, e.Name())...)
		}
	}
	slices.Sort(languages)
	return has, slices.Compact(languages), nil
}

// soundFolder says a folder's name means it holds only sound, such as "Audio"
// or "Rus Sound", and not "Soundtrack" or a film called "Sound of Metal", and
// which languages it names.
func soundFolder(name string) (languages []string, sound bool) {
	for _, w := range soundWords(name) {
		switch strings.ToLower(w) {
		case "audio", "sound", "sounds", "dub", "dubs":
			sound = true
		default:
			l := importer.Language(w)
			if l == "" {
				return nil, false
			}
			languages = append(languages, l)
		}
	}
	return trackLanguages(languages), sound
}

func holdsSound(dir string) (found bool, err error) {
	err = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && isSoundFile(d.Name()) {
			found = true
			return filepath.SkipAll
		}
		return err
	})
	return found, err
}

// trackWords are the words besides a language that say which sound a file is.
// Those that are false hold only a part of the speech, or none of it.
var trackWords = map[string]bool{"forced": false, "foreign": false, "commentary": false, "sdh": true, "cc": true, "dub": true, "dubbed": true,
	"dts": true, "ac3": true, "eac3": true, "aac": true, "flac": true, "truehd": true, "atmos": true, "opus": true, "dts-hd": true, "ma": true}

// channelLayout is a word such as 5.1 or DDP5.1 in what follows a video's name.
var channelLayout = regexp.MustCompile(`(?i)([ ._\[(])(ddp?|e?ac3|aac|dts|flac|truehd|opus)?(1\.0|2\.[01]|[567]\.1)([ ._\])]|$)`)

// scripts are what a language code may name after its hyphen besides a region.
var scripts = map[string]bool{"hans": true, "hant": true, "latn": true, "cyrl": true, "arab": true}

// regionOrScript says s can follow the hyphen of a language code, as in pt-BR,
// es-419 or zh-Hans.
func regionOrScript(s string) bool {
	if scripts[strings.ToLower(s)] || s == "419" {
		return true
	}
	r, err := language.ParseRegion(s)
	return len(s) == 2 && err == nil && r.IsCountry()
}

// sequelNumber says w reads as a roman numeral: "VI" is the sixth film, not
// Vietnamese, which a file name writes "vi".
func sequelNumber(w string) bool {
	return w != strings.ToLower(w) && strings.Trim(strings.ToLower(w), "ivxlcdm") == ""
}

// ownSoundName says name is the video's name, or that name and an ending that
// can only describe a sound track: at most one language, and track words. It
// is stricter than soundNamedFor, as moving another film's file is worse than
// leaving one behind: "Up 2.mka" may belong to a film once called "Up 2".
func ownSoundName(stem, name string) bool {
	if !soundNamedFor(stem, name) {
		return false
	}
	rest := strings.TrimSuffix(name, filepath.Ext(name))[len(stem):]
	if rest == "" {
		return true
	}
	if !slices.ContainsFunc([]string{".", "[", "(", " [", " (", " - "}, func(p string) bool { return strings.HasPrefix(rest, p) }) {
		return false
	}
	if at := channelLayout.FindStringSubmatchIndex(rest); at != nil && at[4] < 0 && strings.Trim(rest[:at[0]], " -") == "" {
		return false // "Robot.2.0.German.mka" may belong to a film called "Robot 2.0"
	}
	languages, _, known := soundEnding(rest)
	return known && len(languages) <= 1
}

func soundWords(s string) []string {
	return slices.DeleteFunc(strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" ._[]()", r) }), func(w string) bool { return w == "-" })
}

// soundEnding reads what follows the video's name in a sound file's. known says
// every word of it is a language or a track word, whole that the file holds all
// of the speech.
func soundEnding(rest string) (languages []string, whole, known bool) {
	words := soundWords(channelLayout.ReplaceAllString(rest, "$1$4"))
	whole = true
	for _, w := range words {
		if speech, ok := trackWords[strings.ToLower(w)]; ok {
			whole = whole && speech
			continue
		}
		code, after, hyphen := strings.Cut(w, "-")
		l := importer.Language(w)
		if sequelNumber(code) || (hyphen && !regionOrScript(after)) || l == "" {
			return nil, false, false
		}
		languages = append(languages, l)
	}
	return languages, whole, len(words) > 0
}

// soundLanguages are the languages a sound file beside the video called stem
// names. A name with any other word in it, or of a commentary, names none.
func soundLanguages(stem, name string) []string {
	languages, whole, known := soundEnding(strings.TrimSuffix(name, filepath.Ext(name))[len(stem):])
	if !known || !whole {
		return nil
	}
	return trackLanguages(languages)
}

// trackLanguages are languages as the audio tracks of a video are stored.
func trackLanguages(languages []string) (out []string) {
	for _, l := range languages {
		if code, ok := mediafiles.NormalizeLanguage(l); ok {
			out = append(out, code)
		}
	}
	return out
}

// besideSound lists the sound files among ents that move with the video
// called stem. Only plain files move, and one named after another video with
// a longer name, a link included, is that video's. In a folder no other title
// uses (own), every file that counts as its sound moves, whatever its ending.
func besideSound(stem string, ents []os.DirEntry, own bool) []string {
	var longer, out []string
	for _, e := range ents {
		n := e.Name()
		if s := strings.TrimSuffix(n, filepath.Ext(n)); !e.IsDir() && importer.IsVideo(filepath.Ext(n)) && len(s) > len(stem) && strings.EqualFold(s[:len(stem)], stem) {
			longer = append(longer, s)
		}
	}
	for _, e := range ents {
		n := e.Name()
		if e.Type().IsRegular() && (own && soundNamedFor(stem, n) || ownSoundName(stem, n)) && !slices.ContainsFunc(longer, func(s string) bool { return soundNamedFor(s, n) }) {
			out = append(out, n)
		}
	}
	return out
}

// noSoundOfItsOwn says a video has no audio track, so its sound can come and
// go without the video changing.
func noSoundOfItsOwn(info map[string]any) bool {
	return info[mediafiles.SoundBeside] == true || mediafiles.NoAudioTrack(info)
}

// withSoundBeside returns the facts of a video in the Library with
// mediafiles.SoundBeside as it is on disk now, and whether that changed them.
// A folder that cannot be read changes nothing. A new video with sound of its
// own loses what was noted for the one before it.
func withSoundBeside(root, video string, info map[string]any) (map[string]any, bool) {
	if !noSoundOfItsOwn(info) {
		return info, false
	}
	if info[mediafiles.SoundBeside] == true {
		if bare := noteBeside(info, false, nil); !mediafiles.NoAudioTrack(bare) {
			return bare, true
		}
	}
	has, languages, err := soundBeside(root, video)
	if err != nil || has == (info[mediafiles.SoundBeside] == true) && slices.Equal(languages, mediafiles.SoundLanguages(info)) {
		return info, false
	}
	return noteBeside(info, has, languages), true
}

func noteBeside(info map[string]any, has bool, languages []string) map[string]any {
	info = maps.Clone(info)
	delete(info, mediafiles.SoundBeside)
	delete(info, mediafiles.SoundBesideLanguages)
	if has {
		info[mediafiles.SoundBeside] = true
	}
	if len(languages) > 0 {
		info[mediafiles.SoundBesideLanguages] = languages
	}
	return info
}

// noteSoundBeside looks for the sound beside every video stored without any,
// before those are judged. One that cannot be looked at now gets the benefit
// of the doubt until a rescan sees it.
func (s *Service) noteSoundBeside(ctx context.Context, by domain.Actor) error {
	files, err := database.Select[mediafiles.File](ctx, s.Store.Read(), "files", "state = 'present' AND json_valid(media_info) AND json_extract(media_info, '$.audio_tracks') = 0")
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := s.noteSoundBesideFile(ctx, f.ID, by); err != nil && !errors.Is(err, database.ErrNotFound) {
			return err
		}
	}
	return nil
}

func (s *Service) noteSoundBesideFile(ctx context.Context, id int64, by domain.Actor) error {
	unlock, err := s.Store.LockFilesCtx(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	db := s.Store.Read()
	var f mediafiles.File
	var v mediafiles.Version
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, db, "files", id, &f); err != nil {
		return err
	}
	if err := database.Get(ctx, db, "versions", f.VersionID, &v); err != nil {
		return err
	}
	if err := database.Get(ctx, db, "library_folders", v.LibraryFolderID, &lf); err != nil {
		return err
	}
	if f.State != "present" || !mediafiles.NoAudioTrack(f.MediaInfo) {
		return nil
	}
	full, fi := libraryFile(lf.Path, f.RelativePath)
	var languages []string
	if fi != nil {
		has, named, err := soundBeside(lf.Path, full)
		if err == nil && !has {
			return nil
		}
		languages = named
	}
	return s.updateFileInspection(ctx, f.ID, noteBeside(f.MediaInfo, true, languages), by)
}
