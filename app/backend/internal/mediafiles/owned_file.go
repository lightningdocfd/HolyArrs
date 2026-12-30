package mediafiles

import (
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// The functions here score a File already in the Library the way their
// Title-only forms do, and also read the release group stored on the File
// when its name names none. name is the name the File is judged by: its
// release name, or its file name when it has none. A file the old app
// renamed can name no group the parser reads, but the group the old app
// recorded for it is kept on the File at import.
// v is the Version the File is in, which may ask for audio languages of its own.

// CurrentOfOwnedFile is CurrentOfTitleFile for File f (JudgeName of name,
// its size, import time, audio tracks and stored group).
func CurrentOfOwnedFile(f File, name string, v Version, t Title, rules PickRulesBody) Current {
	return currentOfJudged(JudgeName(name, f.MediaInfo), f, name, v, t, rules)
}

// currentOfJudged is CurrentOfOwnedFile with the name's JudgeName worked out.
func currentOfJudged(judge string, f File, name string, v Version, t Title, rules PickRulesBody) Current {
	cur := currentOfTitleFile(judge, f.ReleaseGroup(), SourceFlags(f.MediaInfo), f.Size, f.AddedAt, FileLanguages(f.MediaInfo, v.AudioLanguages), t, rules)
	withAudio(cur.parse, f.MediaInfo, v)
	cur.Download, _ = f.MediaInfo["torrent_name"].(string)
	cur.Release = name
	cur.Protocol, _ = f.MediaInfo["protocol"].(string)
	cur.Edition = CopyCut(f.RelativePath, f.MediaInfo)
	return cur
}

// CurrentOfTrackFile is CurrentOf for a music File whose name gives no
// format; name is its name with the format read from the file.
func CurrentOfTrackFile(f File, name string, rules PickRulesBody) Current {
	cur := currentOfTitleFile(name, "", SourceFlags(f.MediaInfo), f.Size, f.AddedAt, nil, Title{}, rules)
	cur.Protocol, _ = f.MediaInfo["protocol"].(string)
	return cur
}

// EditionRead is the edition_source of a file whose edition is settled, also
// when it has none: a tag in its name may be HolyArrs' own and isn't read.
const EditionRead = "read"

// EditionOf is the edition of a Library file: the one a person confirmed or
// that was read before, else the text of the "{edition-…}" tag in its name,
// else the stored one, else its movie folder's tag, as Plex reads them. Files
// added before 1.4.18 were stored without their tag (#3007).
func EditionOf(relative string, info map[string]any) string {
	stored, _ := info["edition"].(string)
	name := path.Base(relative)
	_, tags := releasename.CutEditionTags(name)
	if info["edition_source"] == "confirmed" || info["edition_source"] == EditionRead || len(tags) > 1 || len(tags) == 0 && stored != "" {
		return stored
	}
	if len(tags) == 1 {
		p := releasename.Parse(name, releasename.Hints{})
		// A naming pattern may put the quality in the tag: a known edition stays.
		if known := releasename.KnownEdition(stored); known != "" && releasename.Parse("M 2000 "+tags[0], releasename.Hints{}).Resolution.Value != 0 ||
			releasename.NamesCut(known) && !releasename.NamesCut(releasename.KnownEdition(p.Edition[0])) {
			return stored
		}
		return p.Edition[0]
	}
	folder := path.Base(path.Dir(relative))
	if _, tags = releasename.CutEditionTags(folder); len(tags) != 1 {
		return ""
	}
	p := releasename.Parse(name, releasename.Hints{})
	// Only a movie's file, which has the folder's year, takes its tag.
	if p.Show != nil || len(p.Edition) > 0 || p.Year.Value == 0 || p.Year.Value != releasename.Parse(folder, releasename.Hints{}).Year.Value {
		return ""
	}
	return tags[0]
}

// WithEdition returns a file's facts with its edition (see EditionOf) marked
// as read, unless a person confirmed it.
func WithEdition(relative string, info map[string]any) map[string]any {
	out := maps.Clone(info)
	if out == nil {
		out = map[string]any{}
	}
	if out["edition_source"] != "confirmed" {
		out["edition"], out["edition_source"] = EditionOf(relative, info), EditionRead
	}
	return out
}

// CopyCut is the edition the upgrade checks go by: the one a person confirmed,
// else the known ones in it. A copy tagged "4K" or "Remastered" keeps getting
// better files.
func CopyCut(relative string, info map[string]any) string {
	edition := EditionOf(relative, info)
	if info["edition_source"] == "confirmed" {
		return edition
	}
	known := releasename.KnownEditions(edition)
	if !slices.ContainsFunc(known, releasename.NamesCut) {
		return ""
	}
	return strings.Join(known, " ")
}

// ScoreOwnedFile is ScoreTitleFile for File f.
func ScoreOwnedFile(f File, name string, v Version, t Title, rules PickRulesBody) FilePoints {
	return filePoints(CurrentOfOwnedFile(f, name, v, t, rules), rules)
}

// OwnedFileReachesGoodEnough is OwnedReachesGoodEnoughFor for File f.
func OwnedFileReachesGoodEnough(f File, name string, v Version, t Title, rules PickRulesBody) bool {
	return ownedReachesGoodEnough(name, f, v, t, rules)
}

// fileReaches says whether File f reaches good enough by its name and indexer
// flags, or by the step and points shown for it (CurrentOfOwnedFile), which
// also count its audio tracks and size. Those only ever add: by the shown
// points alone, every dub a "not original" trait takes points from would be
// searched again.
// judge is the JudgeName of name.
func fileReaches(judge, name string, f File, v Version, t Title, rules PickRulesBody) bool {
	return reachesGoodEnough(judge, f.ReleaseGroup(), SourceFlags(f.MediaInfo), t, rules) ||
		currentReaches(currentOfJudged(judge, f, name, v, t, rules), rules)
}

// ImportedFile judges a file just placed: whether it is good enough, and
// whether it holds the audio it is wanted for. As on every later look, f is
// the File as it is stored, and its tracks say the latter, not the languages
// name claims.
func ImportedFile(f File, name string, v Version, t Title, rules PickRulesBody) (goodEnough, holdsAudio bool) {
	judge := JudgeName(name, f.MediaInfo)
	holdsAudio = fileMeetsLanguage(judge, f.MediaInfo, v, t, rules)
	return holdsAudio && fileReaches(judge, name, f, v, t, rules), holdsAudio
}

// PlacedFile is ImportedFile for a movie or a file placed by hand. It is also
// good enough by the name as recorded, which the facts read from the file don't
// rewrite, so its tracks and size never take that away.
func PlacedFile(f File, name string, v Version, t Title, rules PickRulesBody) (goodEnough, holdsAudio bool) {
	goodEnough, holdsAudio = ImportedFile(f, name, v, t, rules)
	return goodEnough || holdsAudio && reachesGoodEnough(RecordedName(name, f.MediaInfo), f.ReleaseGroup(), SourceFlags(f.MediaInfo), t, rules), holdsAudio
}

// fileMeetsLanguage is meetsLanguage for a file with this name and inspected
// facts (mediaInfo).
func fileMeetsLanguage(name string, mediaInfo map[string]any, v Version, t Title, rules PickRulesBody) bool {
	if len(v.AudioLanguages) == 0 && !rules.Language.AsksLanguage() {
		return true
	}
	p := releasename.Parse(name, hintsFor(rules))
	withTitle(&p, t)
	withAudio(&p, mediaInfo, v)
	return meetsLanguage(p, rules)
}

// withAudio gives a file's parse the languages of its audio tracks (mediaInfo)
// and those its Version asks for. A Matroska track without a language is stored
// as English, the format's default. When the name or the title says another
// language, that track may just as well be in it, so it counts as unlabelled.
func withAudio(p *releasename.Result, mediaInfo map[string]any, v Version) {
	p.AudioLanguages = nil
	said := languagesOf(*p)
	p.AudioLanguages, p.VersionLanguages = FileLanguages(mediaInfo, v.AudioLanguages), v.AudioLanguages
	p.AudioUnlabelled, _ = mediaInfo["audio_unknown"].(bool)
	p.NoAudio = NoAudioTrack(mediaInfo)
	if mediaInfo["first_audio_language"] == nil && slices.Contains(p.AudioLanguages, "en") {
		p.AudioUnlabelled = p.AudioUnlabelled || slices.ContainsFunc(said, func(l string) bool { return l != "en" })
	}
}

// SoundBeside is the stored fact that a video in the Library without any audio
// track has its sound in a file of its own beside it.
const SoundBeside = "sound_beside"

// SoundBesideLanguages are the languages the names of those files give.
const SoundBesideLanguages = "sound_beside_languages"

// SoundLanguages are the stored SoundBesideLanguages.
func SoundLanguages(mediaInfo map[string]any) []string {
	return FileLanguages(map[string]any{"audio_languages": mediaInfo[SoundBesideLanguages]}, nil)
}

// NoAudioTrack reports that the stored facts show a file without any audio
// track. Only a complete read of Matroska or MP4 says so: the AVI and TS
// readers can miss a track and still call the read complete. A video in the
// Library with its sound beside it is not without sound.
func NoAudioTrack(mediaInfo map[string]any) bool {
	switch mediaInfo["container"] {
	case "matroska", "webm", "mp4":
	default:
		return false
	}
	// An int fresh from the read, a float64 back from the database.
	n := mediaInfo["audio_tracks"]
	return mediaInfo["inspection_status"] == "complete" && (n == 0 || n == float64(0)) && mediaInfo[SoundBeside] != true
}

// ReleaseGroup is the release group stored on f ("" when none). What versions
// before 1.4.18 took for one, the rest of an ID tag ("78}") or the end of a
// title ("Man" of "Spider-Man"), gives way to the group f's release name has.
func (f File) ReleaseGroup() string {
	if f.Group == nil {
		return ""
	}
	name := ""
	if f.ReleaseName != nil {
		name = *f.ReleaseName
	}
	if !releasename.IsIDTagGroup(*f.Group) && !releasename.IsTitleEnd(name, *f.Group) {
		return *f.Group
	}
	return releasename.Parse(name, releasename.Hints{}).Group.Value
}

// withGroup gives a file's parse the group stored on its File when the
// name names none. A group the name does name is kept.
func withGroup(p *releasename.Result, group string) {
	if p.Group.Value == "" && group != "" {
		p.Group = releasename.Field[string]{Value: group, Conf: releasename.Sure}
	}
}
