package importer

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// NameWithEdition adds the edition to a name the naming pattern made, unless
// the pattern places it itself ({Edition Tags} in any form), as Radarr does.
func NameWithEdition(ns mediafiles.NamingSettings, name, edition string) string {
	if mediafiles.UsesWord(ns.FilePattern, "edition") {
		return name
	}
	return EditionFileName(name, mediafiles.CleanWith(ns, edition))
}

// EditionFileName adds the edition to the end of a file name, unless the
// name already holds it.
func EditionFileName(name, edition string) string {
	if edition == "" {
		return name
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	bare, tags := releasename.CutEditionTags(base)
	if slices.Equal(tags, []string{edition}) {
		return base + strings.ToLower(ext)
	}
	return strings.TrimSpace(bare) + " {edition-" + edition + "}" + strings.ToLower(ext)
}

// IsDiscImage says a file is a disc image by its name.
func IsDiscImage(name string) bool { return strings.EqualFold(filepath.Ext(name), ".iso") }

// InspectFacts reads the media facts of a file. A disc image is not opened:
// it is only marked as one.
func InspectFacts(file, original string) map[string]any {
	image := IsDiscImage(file)
	i, err := mediafiles.Info{Status: "unsupported"}, error(nil)
	if !image {
		i, err = mediafiles.Inspect(file)
	}
	if err != nil {
		i = mediafiles.Info{Status: "error", AudioUnknown: true}
	}
	if i.AudioTracks == 0 {
		i.AudioUnknown = true
	}
	if i.AudioUntagged != "" {
		// A track with no language tag: the container default (eng for
		// Matroska) counts, unless the name says another language (ITA,
		// GERMAN...); then the track stays unknown and the name is used.
		if names := NameLanguages(file); len(names) == 0 || slices.Contains(names, i.AudioUntagged) {
			i.AudioLanguages = slices.Compact(slices.Sorted(slices.Values(append(i.AudioLanguages, i.AudioUntagged))))
		} else {
			i.AudioUnknown = true
			if i.Status == "complete" {
				i.Status = "partial"
			}
		}
	}
	if i.AudioLanguages == nil {
		i.AudioLanguages = []string{}
	}
	facts := factsOf(i)
	if image {
		facts[mediafiles.DiscImageKey] = true
	}
	mediafiles.SetMainAudio(facts, original)
	if len(i.AudioLanguages) == 0 || i.AudioUnknown {
		// Untagged audio (all or some tracks): the name's language (ITA,
		// GERMAN...) is the best guess, as the old apps read it.
		// Audio proof stays unchanged.
		facts["name_languages"] = NameLanguages(file)
	}
	if fi, err := os.Stat(file); err == nil {
		facts["inspection_size"] = fi.Size()
		facts["inspection_modified"] = strconv.FormatInt(fi.ModTime().UnixNano(), 10)
	}
	return facts
}

// FactsVersion is bumped when the stored fact keys change or the reader
// learns a new container (4: AVI and MPEG-TS/M2TS; 5: untagged Matroska
// tracks read as eng; 6: a cover stored as a video track is skipped; 7: the Dolby
// Vision profile; 8: the audio track list, and the codec and channels of the main track;
// 9: a commentary gives a video no language, French version or main track), so
// old facts get read again.
const FactsVersion = 9

// HeaderFactKeys lists the fact keys a read of the file may leave out; a new
// read clears the old ones.
var HeaderFactKeys = []string{"resolution", "width", "height", "display_width", "runtime_seconds", "audio_channels", "audio_codec",
	"hdr", "dv_profile", "bit_depth", "frame_rate", "bitrate", "audio_track_list",
	"first_audio_language", "french_version", "name_languages"}

func factsOf(i mediafiles.Info) map[string]any {
	facts := map[string]any{"inspection_status": i.Status, "container": i.Container, "video_codec": i.VideoCodec,
		"audio_languages": i.AudioLanguages, "audio_tracks": i.AudioTracks, "audio_unknown": i.AudioUnknown,
		"facts_version": FactsVersion}
	if r := i.Resolution(); r > 0 {
		facts["resolution"] = strconv.Itoa(r) + "p"
		facts["width"], facts["height"] = i.Width, i.Height
		if i.DisplayWidth > 0 {
			facts["display_width"] = i.DisplayWidth
		}
	}
	if i.Duration > 0 {
		facts["runtime_seconds"] = int(i.Duration.Round(time.Second) / time.Second)
	}
	if len(i.AudioChannels) > 0 && i.AudioChannels[0] > 0 {
		facts["audio_channels"] = channelWords(i.AudioChannels[0])
	}
	if len(i.AudioCodecs) > 0 {
		facts["audio_codec"] = i.AudioCodecs[0]
	}
	subs := []string{}
	seen := map[string]bool{}
	for _, t := range i.SubtitleTracks {
		if t.Language != "" && !seen[t.Language] {
			seen[t.Language] = true
			subs = append(subs, t.Language)
		}
	}
	facts["subtitle_languages"] = subs
	videos := 0
	for _, t := range i.Tracks {
		if t.Kind == "video" {
			videos++
		}
	}
	if len(i.Tracks) > 0 {
		facts["video_tracks"] = videos
	}
	if list := audioTrackList(i.Tracks); list != nil {
		facts["audio_track_list"] = list
	}
	var fv []string
	for n, t := range mediafiles.FilmAudio(i.Tracks) {
		// The first track is what players start with; an untagged one names no language.
		if l, ok := mediafiles.NormalizeLanguage(t.Language); ok && n == 0 && !t.Untagged {
			facts["first_audio_language"] = l
		}
		fv = append(fv, releasename.FrenchVersionOfTrack(t.Language, t.Name))
	}
	if v := releasename.FrenchVersionOfTracks(fv...); v != "" {
		facts["french_version"] = v
	}
	if i.HDR != "" {
		facts["hdr"] = i.HDR
	}
	if i.DVProfile > 0 {
		facts["dv_profile"] = i.DVProfile
	}
	if i.BitDepth > 0 {
		facts["bit_depth"] = i.BitDepth
	}
	if i.FrameRate > 0 {
		facts["frame_rate"] = math.Round(i.FrameRate*1000) / 1000
	}
	if i.Bitrate > 0 {
		facts["bitrate"] = i.Bitrate
	}
	return facts
}

// audioTrackList is each audio track's codec, channels and language, in file
// order, and whether it is extra (a commentary or a description), so the
// main track can be picked when another one comes first (SetMainAudio). A language the
// file does not name, or names only by the container's default, is "".
func audioTrackList(tracks []mediafiles.Track) []map[string]any {
	var list []map[string]any
	for _, t := range tracks {
		if t.Kind != "audio" {
			continue
		}
		channels, language := "", ""
		if t.Channels > 0 {
			channels = channelWords(t.Channels)
		}
		if l, ok := mediafiles.NormalizeLanguage(t.Language); ok && !t.Untagged {
			language = l
		}
		list = append(list, map[string]any{"codec": t.Format, "channels": channels, "language": language, "extra": mediafiles.ExtraAudio(t)})
	}
	return list
}

func channelWords(n int) string {
	switch n {
	case 6:
		return "5.1"
	case 7:
		return "6.1"
	case 8:
		return "7.1"
	}
	return strconv.Itoa(n) + ".0"
}

func factInt(facts map[string]any, key string) int {
	switch n := facts[key].(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		v, _ := n.Int64()
		return int(v)
	}
	return 0
}

// NeedsFacts reports whether facts are missing or out of date.
func NeedsFacts(facts map[string]any) bool {
	return factInt(facts, "facts_version") < FactsVersion
}

// FileEdition returns the edition a Library file's path gives: its edition
// tag, else the edition words in its name, else its folder's tag.
func FileEdition(relative string) string {
	relative = filepath.ToSlash(relative)
	if e := mediafiles.EditionOf(relative, nil); e != "" {
		return e
	}
	return ParsedEdition(path.Base(relative))
}

// ParsedEdition returns the edition found in a release name.
func ParsedEdition(name string) string {
	editions := releasename.Parse(name, releasename.Hints{}).Edition
	if len(editions) != 1 {
		return ""
	}
	return editions[0]
}

// AudioMeets reports whether the audio facts satisfy the wanted languages.
func AudioMeets(facts map[string]any, wanted []string) bool {
	if len(wanted) == 0 {
		return true
	}
	actual := map[string]bool{}
	switch langs := facts["audio_languages"].(type) {
	case []string:
		for _, l := range langs {
			actual[l] = true
		}
	case []any:
		for _, l := range langs {
			if s, ok := l.(string); ok {
				actual[s] = true
			}
		}
	}
	for _, l := range mediafiles.SoundLanguages(facts) {
		actual[l] = true
	}
	for _, l := range wanted {
		if !actual[l] {
			return false
		}
	}
	return facts["inspection_status"] != "error" && facts["inspection_status"] != "unsupported"
}

const audioMissingWhy = "inspected audio does not establish every language required by this Version; choose a suitable copy or review the requirement"

// audioForSure reports whether every audio track of the file names its own
// language. Only then does a missing language prove the file is not the one
// asked for; anything unread or untagged stays for a person, and so does a
// track in a wanted language that only its name makes a commentary.
func audioForSure(file string, wanted []string) bool {
	i, err := mediafiles.Inspect(file)
	if err != nil || i.Status != "complete" || i.AudioUnknown || i.AudioUntagged != "" {
		return false
	}
	tracks := 0
	for _, t := range i.Tracks {
		if t.Kind != "audio" {
			continue
		}
		l, ok := mediafiles.NormalizeLanguage(t.Language)
		if !ok || t.Untagged || !t.Commentary && slices.Contains(wanted, l) && !slices.Contains(i.AudioLanguages, l) {
			return false
		}
		tracks++
	}
	return tracks > 0
}

// provenWrongAudio reports whether this refusal turns the Release down: the
// setting is on and the file itself shows the language is missing.
// It returns the reason History shows, naming the languages found and missing,
// or "" when the file stays for a person.
func (fr fakeRules) wrongAudioWhy(why, file string, facts map[string]any, wanted []string) string {
	silent := why == noAudioWhy
	if why != audioMissingWhy && !silent || !fr.wrongAudio || !silent && !audioForSure(file, wanted) {
		return ""
	}
	have := stringList(facts["audio_languages"])
	if silent {
		have = []string{"no audio track"}
	}
	var missing []string
	for _, l := range wanted {
		if !slices.Contains(have, l) {
			missing = append(missing, l)
		}
	}
	return wrongAudioLead + strings.Join(have, ", ") + "; this Version asks for " + strings.Join(missing, ", ")
}

// wrongAudioLead starts the reason a Release was turned down for its audio.
const wrongAudioLead = "wrong audio language: the file has "

// sparingHandPicks leaves a Release a person chose to that person: its wrong
// audio goes to Review, never turned down on its own.
func (fr fakeRules) sparingHandPicks(ctx context.Context, s *database.Store, releaseID *int64, by domain.Actor) fakeRules {
	// A person running the import again from Review decides for themselves.
	if by.Kind == "user" {
		fr.wrongAudio = false
	}
	if !fr.wrongAudio || releaseID == nil {
		return fr
	}
	byHand, err := s.HasEventFor(ctx, "release_chosen_by_hand", *releaseID)
	fr.wrongAudio = err == nil && !byHand
	return fr
}

func copyRefusal(v mediafiles.Version, fileName, releaseName, confirmed string, facts map[string]any) string {
	fileEditions := releasename.Parse(fileName, releasename.Hints{}).Edition
	releaseEditions := releasename.Parse(releaseName, releasename.Hints{}).Edition
	edition, releaseEdition := "", ""
	if len(fileEditions) == 1 {
		edition = fileEditions[0]
	}
	if len(releaseEditions) == 1 {
		releaseEdition = releaseEditions[0]
	}
	if confirmed != "" {
		edition = confirmed
	} else if v.Edition != "" && (len(fileEditions) > 1 || len(releaseEditions) > 1) {
		return "edition is ambiguous; confirm it explicitly"
	} else if releasename.KnownEdition(edition) == "" {
		edition = cmp.Or(releaseEdition, edition) // a tag such as "4K" doesn't hide the Release's
	}
	if v.Edition != "" {
		if edition == "" {
			return "edition is unknown; confirm the edition or choose an unconstrained Version"
		}
		if !releasename.IsEdition(edition, v.Edition) {
			return "edition does not match the selected Version"
		}
		if confirmed == "" && releaseEdition != "" && !releasename.IsEdition(edition, releaseEdition) && !releasename.IsEdition(releaseEdition, edition) {
			return "file and release name disagree about the edition; confirm it explicitly"
		}
	}
	if !AudioMeets(facts, v.AudioLanguages) {
		if mediafiles.NoAudioTrack(facts) {
			return noAudioWhy
		}
		return audioMissingWhy
	}
	facts["edition"] = edition
	facts["edition_source"] = mediafiles.EditionRead
	if confirmed != "" {
		facts["edition_source"] = "confirmed"
	}
	if edition == "" && len(fileEditions)+len(releaseEditions) > 0 {
		facts["edition_source"] = "unknown"
	}
	return ""
}

// NameLanguages reads the languages in a file's name, else its folder's.
func NameLanguages(file string) []string {
	base := filepath.Base(file)
	langs := releasename.Parse(strings.TrimSuffix(base, filepath.Ext(base)), releasename.Hints{}).Languages
	if len(langs) == 0 {
		langs = releasename.Parse(filepath.Base(filepath.Dir(file)), releasename.Hints{}).Languages
	}
	if langs == nil {
		return []string{}
	}
	return langs
}

// InspectedLanguages lists the audio languages found in the facts, plus
// the languages in the name when a track had no language. Tagged tracks
// come first; a name language already tagged is not repeated.
func InspectedLanguages(facts map[string]any) []string {
	out := stringList(facts["audio_languages"])
	for _, l := range stringList(facts["name_languages"]) {
		if !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

func stringList(value any) []string {
	out := []string{}
	switch langs := value.(type) {
	case []string:
		out = append(out, langs...)
	case []any:
		for _, value := range langs {
			if lang, ok := value.(string); ok {
				out = append(out, lang)
			}
		}
	}
	return out
}
