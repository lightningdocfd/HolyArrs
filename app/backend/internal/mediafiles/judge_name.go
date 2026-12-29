package mediafiles

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

var inspectedRes = regexp.MustCompile(`^\d{3,4}p$`)

// JudgeName is the name a File's quality is judged by: its release name,
// plus the quality the old app recorded for it when the name gives no
// source, plus the HDR, the audio codec of a video file and the resolution
// the file inspection read when the name gives none. Files moved over from
// the old apps are often named without quality ("Show - S01E02 - Title");
// without this they always looked below good enough and a better copy was
// sought for each.
func JudgeName(name string, mediaInfo map[string]any) string {
	if tn, _ := mediaInfo["torrent_name"].(string); tn != "" {
		name = RemuxName(name, tn)
	}
	p := releasename.Parse(name, releasename.Hints{})
	if rec, _ := mediaInfo[RecordedQualityKey].(string); rec != "" && p.Source.Value == "" {
		name += " " + rec
		p = releasename.Parse(name, releasename.Hints{})
	}
	if fv, _ := mediaInfo["french_version"].(string); fv != "" && releasename.FrenchVersion(name) == "" {
		// Read from the .nfo or the audio tracks after download.
		name += " " + fv
		p = releasename.Parse(name, releasename.Hints{})
	}
	if h, _ := mediaInfo["hdr"].(string); h != "" && len(p.HDR.Value) == 0 {
		// Read from the video track ("HDR10", "HLG", "DV", "DV+HDR10"):
		// a file renamed without "HDR" is still HDR, not 4K SDR.
		name += " " + strings.ReplaceAll(h, "+", " ")
	}
	if r, _ := mediaInfo["resolution"].(string); inspectedRes.MatchString(r) && p.Resolution.Value == 0 {
		name += " " + r
	}
	// Last, so a name that gave no quality at all has the resolution in it:
	// the parser only reads a codec or audio word after one.
	return withInspectedAudio(withInspectedFacts(name, mediaInfo), mediaInfo)
}

// withInspectedAudio is name with the audio codec of a video file's main
// track, when the name gives none, so it still counts as TrueHD or DTS for
// the audio traits. The word is added only when the parser reads it back as
// the audio and still finds the same group.
func withInspectedAudio(name string, mediaInfo map[string]any) string {
	ac, _ := mediaInfo["audio_codec"].(string)
	if ac == "" || !isVideoInfo(mediaInfo) {
		return name
	}
	p := releasename.Parse(name, releasename.Hints{})
	if p.Audio.Format != "" {
		return name
	}
	q := name + " " + AudioLabel(ac)
	if qp := releasename.Parse(q, releasename.Hints{}); qp.Audio.Format == "" || qp.Group.Value != p.Group.Value {
		return name
	}
	return q
}

// inspectedCodecWord is the name word for each video codec the inspection
// stores, and the codec the name reader reads it back as.
var inspectedCodecWord = map[string][2]string{"h264": {"x264", "h264"}, "hevc": {"x265", "h265"},
	"av1": {"AV1", "av1"}, "vp9": {"VP9", "vp9"}, "mpeg2": {"MPEG2", "mpeg2"}, "xvid": {"XviD", "xvid"}, "vc1": {"VC1", "vc1"}}

// The words of a name that give its codec and resolution. Each match
// keeps the separator before it (group 1) and after it (group 3).
var (
	nameCodec = regexp.MustCompile(`(?i)(^|[ ._\[(/,-])([hx]\.? ?26[45]|hevc|avc|av1|vp9|xvid|divx|vc-?1|mpeg-?2|ma10p|hi10p?)([ ._\])/,-]|$)`)
	nameRes   = regexp.MustCompile(`(?i)(^|[ ._\[(/,-])(\d{3,4}[pi])([ ._\])/,-]|$)`)
)

// withInspectedFacts is name with the video codec and resolution the file
// inspection read in place of the ones the name gives (#1814): a file
// transcoded after download, by Tdarr for example, keeps its old name, and
// the file is what is judged. A fact the inspection did not read is left to
// the name. HDR and the audio codec stay gap fillers: the reader cannot see
// HDR10+ (it is in the frames) or Dolby Vision in an MKV muxed without its
// setup block, and an empty HDR read cannot tell SDR from a header it did
// not understand; the name gives an audio codec more finely (DTS-HD MA) than
// the header, and a copy judged below its own name would be sought again.
// Each swap is kept only when the parser reads the new word back and the
// source and group stay as they were.
func withInspectedFacts(name string, mediaInfo map[string]any) string {
	vc, _ := mediaInfo["video_codec"].(string)
	if w := inspectedCodecWord[strings.ToLower(vc)]; w[0] != "" {
		name = swapWords(name, nameCodec, w[0], func(p releasename.Result) bool { return p.Codec.Value == w[1] })
	}
	if r, _ := mediaInfo["resolution"].(string); inspectedRes.MatchString(r) {
		want, _ := strconv.Atoi(strings.TrimSuffix(r, "p"))
		name = swapWords(name, nameRes, r, func(p releasename.Result) bool { return p.Resolution.Value == want })
	}
	return name
}

// swapWords puts word in place of the first of name's words re matches and
// drops the others (or adds it at the end when none match), when the name
// does not already read as ok. It returns name unchanged unless the result
// reads as ok with the same source and group.
func swapWords(name string, re *regexp.Regexp, word string, ok func(releasename.Result) bool) string {
	p := releasename.Parse(name, releasename.Hints{})
	if ok(p) {
		return name
	}
	q := name + " " + word
	if loc := re.FindStringSubmatchIndex(name); loc != nil {
		rest := name[loc[1]:]
		for { // matches share separators, so strip until none is left
			r := re.ReplaceAllString(rest, "$1$3")
			if r == rest {
				break
			}
			rest = r
		}
		q = name[:loc[4]] + word + name[loc[6]:loc[1]] + rest
	}
	qp := releasename.Parse(q, releasename.Hints{})
	if !ok(qp) || qp.Source.Value != p.Source.Value || qp.Group.Value != p.Group.Value {
		return name
	}
	return q
}

// isVideoInfo says the inspection read a video track. A music file's media
// info has an audio codec and no video, and its name is judged as an album,
// where an added codec word would change the step.
func isVideoInfo(mediaInfo map[string]any) bool {
	vc, _ := mediaInfo["video_codec"].(string)
	r, _ := mediaInfo["resolution"].(string)
	return vc != "" || inspectedRes.MatchString(r)
}

// OwnedQuality is the quality a File's release name and inspected facts give:
// the name judged with the inspection's resolution, read for resolution,
// source, codec and HDR.
func OwnedQuality(name string, mediaInfo map[string]any) Quality {
	return QualityOf(releasename.Parse(JudgeName(name, mediaInfo), releasename.Hints{}), mediaInfo)
}

// DiscImageKey is the media info key that marks a file as a disc image (.iso).
const DiscImageKey = "disc_image"

// QualityOf is the quality of a File whose name reads as p. A disc image is
// one whatever its name says; only a DVD keeps that, the finer word.
func QualityOf(p releasename.Result, mediaInfo map[string]any) Quality {
	q := Quality{Resolution: p.Resolution.Value, Source: p.Source.Value, Codec: p.Codec.Value, HDR: p.HDR.Value}
	if image, _ := mediaInfo[DiscImageKey].(bool); image && q.Source != "dvd" {
		q.Source = "disc_image"
	}
	return q
}

// RecordedQualityKey is the media info key of the quality the old app
// recorded for a moved-over file ("WEBDL-1080p").
const RecordedQualityKey = "recorded_quality"

// OwnedReachesGoodEnough is ReachesGoodEnough for a file already in the
// Library. It reads the name with the inspected resolution (JudgeName). A
// file whose name says nothing about its source (web, Blu-ray, TV), as the
// old apps name episodes, gets the benefit of the doubt: it counts as good
// enough when its resolution reaches the good-enough step's, so moving a
// Library over never asks for a better copy of every file.
func OwnedReachesGoodEnough(name string, mediaInfo map[string]any, rules PickRulesBody) bool {
	return OwnedReachesGoodEnoughFor(name, mediaInfo, Title{}, rules)
}

// OwnedReachesGoodEnoughFor is OwnedReachesGoodEnough for a file of Title
// t: language and year tests read t's original language and year.
func OwnedReachesGoodEnoughFor(name string, mediaInfo map[string]any, t Title, rules PickRulesBody) bool {
	return ownedReachesGoodEnough(name, File{MediaInfo: mediaInfo}, Version{}, t, rules)
}

// ownedReachesGoodEnough is OwnedReachesGoodEnoughFor for File f in Version
// v. A file without the audio it is wanted for never is good enough
// (meetsLanguage).
func ownedReachesGoodEnough(name string, f File, v Version, t Title, rules PickRulesBody) bool {
	mediaInfo := f.MediaInfo
	judge := JudgeName(name, mediaInfo)
	if !fileMeetsLanguage(judge, mediaInfo, v, t, rules) {
		return false
	}
	if fileReaches(judge, name, f, v, t, rules) {
		return true
	}
	p := releasename.Parse(judge, hintsFor(rules))
	if image, _ := mediaInfo[DiscImageKey].(bool); image && p.Source.Value == "" && p.Resolution.Value == 0 {
		return true // a whole disc nothing is known of is not taken for a bad copy
	}
	if p.Music != nil || p.Source.Value != "" || p.Resolution.Value == 0 {
		return false
	}
	need := stepResolution(rules.GoodEnoughAt)
	return need > 0 && p.Resolution.Value >= need
}

// stepResolution is the resolution a video ladder step stands for
// ("1080p_web" is 1080; the SD steps are 480), 0 when it has none.
func stepResolution(step string) int {
	switch {
	case strings.HasPrefix(step, "2160p"):
		return 2160
	case strings.HasPrefix(step, "1080p"):
		return 1080
	case strings.HasPrefix(step, "720p"):
		return 720
	case strings.HasPrefix(step, "sd_"):
		return 480
	}
	return 0
}

// RemuxName is name with REMUX added when it reads as a Blu-ray and the
// release it came in reads as a remux of the same resolution. Files inside a
// remux release are often named BluRay alone; the release is the only place
// that says remux, as Sonarr and Radarr take each part of the quality from
// whichever name is sure of it.
func RemuxName(name, release string) string {
	if release == "" {
		return name
	}
	p, r := releasename.Parse(name, releasename.Hints{}), releasename.Parse(release, releasename.Hints{})
	if p.Source.Value != "bluray" || r.Source.Value != "remux" || r.Source.Conf != releasename.Sure {
		return name
	}
	if p.Resolution.Value > 0 && r.Resolution.Value > 0 && p.Resolution.Value != r.Resolution.Value {
		return name
	}
	return name + " REMUX"
}

// FailedOn is a name in SlotSet.TurnedDown that counts for one protocol only:
// a Usenet post with missing parts says nothing about the torrent of the same
// name, and the other way round.
func FailedOn(protocol, name string) string { return protocol + "\x00" + name }
