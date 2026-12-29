package sources

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A UNIT3D Source is any tracker that runs UNIT3D: the person gives its
// address and API token, and one reader serves them all.
const siteUnit3D = "unit3d"

type unit3dAnswer struct {
	Data []struct {
		Attributes unit3dAttrs `json:"attributes"`
	} `json:"data"`
}

type unit3dAttrs struct {
	Name         string     `json:"name"`
	MediaInfo    string     `json:"media_info"`
	BDInfo       string     `json:"bd_info"`
	Size         looseValue `json:"size"`
	NumFile      looseValue `json:"num_file"`
	Freeleech    looseValue `json:"freeleech"`
	DoubleUpload looseValue `json:"double_upload"`
	Internal     looseValue `json:"internal"`
	Seeders      looseValue `json:"seeders"`
	Leechers     looseValue `json:"leechers"`
	TMDb         looseValue `json:"tmdb_id"`
	IMDb         looseValue `json:"imdb_id"`
	TVDB         looseValue `json:"tvdb_id"`
	CreatedAt    string     `json:"created_at"`
	DownloadLink string     `json:"download_link"`
	MagnetLink   looseValue `json:"magnet_link"`
	DetailsLink  string     `json:"details_link"`
}

// looseValue is one field as any UNIT3D version writes it: a number, a
// numeric string ("12", "tt0123", "100%"), a bool or null. Older versions
// send ids as strings and freeleech as true or false; a strict type would
// lose the whole answer over one field.
type looseValue struct{ raw string }

func (v *looseValue) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		v.raw = strings.TrimSpace(s)
	} else if string(b) != "null" {
		v.raw = strings.TrimSpace(string(b))
	}
	return nil
}

// num reads the digits it holds, after a tt prefix or before a % sign; 0 for none.
func (v looseValue) num() int64 {
	s := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(v.raw), "tt"), "%")
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 0 {
		return int64(f)
	}
	return 0
}

// discount is the flag for how much of the download is free: "100%", 100, or
// true and 1 from versions that only had on and off, make it freeleech. ""
// for none, or for a part no flag names.
func (v looseValue) discount() string {
	n := v.num()
	if !strings.HasSuffix(v.raw, "%") && n <= 1 && v.yes() {
		n = 100
	}
	switch {
	case n >= 100:
		return mediafiles.FlagFreeleech
	case n == 75:
		return mediafiles.FlagFreeleech75
	case n == 50:
		return mediafiles.FlagHalfleech
	case n == 25:
		return mediafiles.FlagFreeleech25
	}
	return ""
}

func (v looseValue) yes() bool { return v.raw == "true" || v.num() > 0 }

func (v looseValue) count() *int {
	if _, err := strconv.ParseFloat(v.raw, 64); err != nil {
		return nil
	}
	return intPtr(int(v.num()))
}

// unit3dSearch asks by one id first, since the site's filters all have to
// match and a release may lack any of them, then by name when that finds
// nothing.
func (c *Client) unit3dSearch(ctx context.Context, base string, q Query) ([]Item, error) {
	if c.cfg.APIKey == "" {
		return nil, &Error{Kind: KindLoginRefused, Msg: "UNIT3D needs your API token"}
	}
	if q.feed {
		return c.unit3dFilter(ctx, base, url.Values{"sortField": {"created_at"}, "sortDirection": {"desc"}})
	}
	if v := unit3dByID(q); v != nil {
		items, err := c.unit3dFilter(ctx, base, v)
		if err != nil || len(items) > 0 {
			return items, err
		}
		if err := c.wait(ctx); err != nil {
			return nil, err
		}
	}
	name := siteText(q)
	if name == "" {
		return nil, ErrNothingToSearch
	}
	return c.unit3dFilter(ctx, base, url.Values{"name": {name}})
}

// unit3dByID is the id search for q, or nil when q has no id the site takes or
// asks for an episode by words or by date.
func unit3dByID(q Query) url.Values {
	if q.Music || q.Words != "" || strings.Contains(q.Episode, "/") {
		return nil
	}
	v := url.Values{}
	imdb := strings.TrimLeft(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(q.IMDb)), "tt"), "0")
	switch {
	case q.TMDb > 0:
		v.Set("tmdbId", strconv.Itoa(q.TMDb))
	case q.TV && q.TVDB > 0:
		v.Set("tvdbId", strconv.Itoa(q.TVDB))
	case imdb != "":
		v.Set("imdbId", imdb)
	default:
		return nil
	}
	if q.TV && (q.Season > 0 || q.Episode != "") {
		v.Set("seasonNumber", strconv.Itoa(q.Season))
		if n, err := strconv.Atoi(q.Episode); err == nil {
			v.Set("episodeNumber", strconv.Itoa(n))
		}
	}
	return v
}

func (c *Client) unit3dFilter(ctx context.Context, base string, v url.Values) ([]Item, error) {
	v.Set("perPage", "100")
	// The token goes in a header so no address ever holds it.
	head := http.Header{"Authorization": {"Bearer " + c.cfg.APIKey}, "Accept": {"application/json"}}
	body, err := c.send(ctx, http.MethodGet, base+"/api/torrents/filter?"+v.Encode(), nil, head)
	if err != nil {
		return nil, err
	}
	return parseUnit3D(body)
}

var passwordField = regexp.MustCompile(`(?i)<input[^>]*\btype\s*=\s*["']?password\b`)

// unit3dUnread is the error for an answer that is not the tracker's JSON. A
// sign-in page means it refused the token, which may have expired.
func unit3dUnread(body []byte, msg string) error {
	if passwordField.Match(body) {
		return &Error{Kind: KindLoginRefused, Msg: "the tracker sent its sign-in page; the API token may be wrong or expired"}
	}
	return &Error{Kind: KindBroken, Msg: msg}
}

func parseUnit3D(body []byte) ([]Item, error) {
	var a unit3dAnswer
	if err := json.Unmarshal(body, &a); err != nil || a.Data == nil {
		return nil, unit3dUnread(body, "the answer is not a UNIT3D torrent list")
	}
	out := make([]Item, 0, len(a.Data))
	for _, d := range a.Data {
		x := d.Attributes
		it := Item{
			Title: strings.TrimSpace(x.Name), Link: unit3dKeyless(x.DownloadLink), InfoURL: webLink(x.DetailsLink), GUID: x.DetailsLink,
			Protocol: "torrent", Size: x.Size.num(), Files: int(x.NumFile.num()), Seeders: x.Seeders.count(),
			TMDb: int(x.TMDb.num()), TVDB: int(x.TVDB.num()),
			Languages: mediaInfoLanguages(x.MediaInfo),
		}
		if flag := x.Freeleech.discount(); flag != "" {
			it.addFlag(flag)
		}
		if x.DoubleUpload.yes() {
			it.addFlag(mediafiles.FlagDoubleUpload)
		}
		if x.Internal.yes() {
			it.addFlag(mediafiles.FlagInternal)
		}
		if len(it.Languages) == 0 {
			it.Languages = bdInfoLanguages(x.BDInfo)
		}
		it.AudioListed = len(it.Languages) > 0
		it.Audio = mediaInfoAudio(x.MediaInfo)
		if it.Audio.Format == "" {
			it.Audio = bdInfoAudio(x.BDInfo)
		}
		if n := x.IMDb.num(); n > 0 {
			it.IMDb = strconv.FormatInt(n, 10)
		}
		if l := x.Leechers.count(); it.Seeders != nil && l != nil {
			it.Peers = intPtr(*it.Seeders + *l)
		}
		if t, err := time.Parse(time.RFC3339Nano, x.CreatedAt); err == nil {
			it.Published = t.UTC()
		}
		// Sites with magnet links on give the hash there; the .torrent link is still the one to fetch.
		it.InfoHash = MagnetHash(x.MagnetLink.raw)
		if it.Title == "" || it.Link == "" {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

// mediaInfoLanguages reads the audio tracks' languages from a MediaInfo text
// report. A commentary track says nothing about the film's languages.
func mediaInfoLanguages(report string) []string {
	var langs []string
	audio, commentary, language := false, false, ""
	end := func() {
		if audio && !commentary {
			langs = addLanguages(langs, language)
		}
		audio, commentary, language = false, false, ""
	}
	for _, line := range strings.Split(report, "\n") {
		line = strings.TrimSpace(line)
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			// A section name ("Audio", "Audio #2", "Text #1") or a blank line.
			if line != "" {
				end()
				audio = line == "Audio" || strings.HasPrefix(line, "Audio #")
			}
			continue
		}
		switch strings.TrimSpace(key) {
		case "Language":
			language = strings.TrimSpace(value)
		case "Title":
			commentary = strings.Contains(strings.ToLower(value), "commentary")
		}
	}
	end()
	return langs
}

// mediaInfoAudio reads the main audio track (the first one that is not a
// commentary) from a MediaInfo text report: its format, channels and Atmos.
// A report that names no known format gives the zero value.
func mediaInfoAudio(report string) releasename.Audio {
	var out releasename.Audio
	var format, commercial, channels, title string
	audio, done := false, false
	end := func() {
		if audio && !done && !strings.Contains(strings.ToLower(title), "commentary") {
			if f := mediaInfoAudioFormat(format, commercial); f != "" {
				out.Format, out.Channels = f, mediaInfoChannels(channels)
				// JOC (E-AC-3) and 16-ch (TrueHD) are how MediaInfo marks Atmos without a commercial name.
				f := strings.ToLower(format)
				out.Atmos = strings.Contains(strings.ToLower(commercial), "atmos") || strings.Contains(f, "joc") || strings.Contains(f, "16-ch")
				done = true
			}
		}
		audio, format, commercial, channels, title = false, "", "", "", ""
	}
	for _, line := range strings.Split(report, "\n") {
		line = strings.TrimSpace(line)
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			if line != "" {
				end()
				audio = line == "Audio" || strings.HasPrefix(line, "Audio #")
			}
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "Format":
			format = value
		case "Commercial name":
			commercial = value
		case "Channel(s)":
			channels = value
		case "Title":
			title = value
		}
	}
	end()
	return out
}

// mediaInfoAudioFormat maps MediaInfo's format (and its commercial name) to
// the reader's audio format; "" for one it does not know.
func mediaInfoAudioFormat(format, commercial string) string {
	f, c := strings.ToLower(format), strings.ToLower(commercial)
	switch {
	case strings.HasPrefix(f, "e-ac-3"), strings.Contains(c, "dolby digital plus"):
		return "eac3"
	case strings.HasPrefix(f, "ac-3"), c == "dolby digital":
		return "ac3"
	case strings.HasPrefix(f, "mlp fba"), strings.Contains(c, "truehd"):
		return "truehd"
	case strings.HasPrefix(f, "dts"):
		switch {
		case strings.Contains(c, "dts:x"), strings.Contains(c, "dts-x"):
			return "dts_x"
		case strings.Contains(c, "master audio"), strings.Contains(f, "xll"):
			return "dts_hd_ma"
		}
		return "dts"
	case strings.HasPrefix(f, "aac"):
		return "aac"
	case f == "flac":
		return "flac"
	case f == "opus":
		return "opus"
	case strings.HasPrefix(f, "mpeg audio"):
		return "mp3"
	case f == "pcm":
		return "lpcm"
	}
	return ""
}

// mediaInfoChannels turns "6 channels" into "5.1"; "" for a count it does not know.
func mediaInfoChannels(v string) string {
	n, _ := strconv.Atoi(strings.Fields(v + " 0")[0])
	switch n {
	case 1:
		return "1.0"
	case 2:
		return "2.0"
	case 6:
		return "5.1"
	case 8:
		return "7.1"
	}
	return ""
}

// bdInfoLanguages reads the audio languages of a disc's BDInfo report: the
// quick summary's "Audio: English / DTS-HD Master Audio / ..." lines, or the
// full report's AUDIO table, whose second column is the language.
func bdInfoLanguages(report string) []string {
	var langs []string
	table := false
	for _, line := range strings.Split(report, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "Audio:"); ok {
			if lang, _, _ := strings.Cut(rest, "/"); !strings.Contains(strings.ToLower(rest), "commentary") {
				langs = addLanguages(langs, strings.TrimSpace(lang))
			}
			continue
		}
		if strings.HasSuffix(line, ":") && line == strings.ToUpper(line) {
			// A section heading: AUDIO:, SUBTITLES:, FILES: ...
			table = line == "AUDIO:"
			continue
		}
		if cols := bdColumns.Split(line, -1); table && len(cols) >= 2 && !strings.Contains(strings.ToLower(line), "commentary") && cols[0] != "Codec" && !strings.HasPrefix(cols[0], "---") {
			langs = addLanguages(langs, cols[1])
		}
	}
	return langs
}

var bdColumns = regexp.MustCompile(`\s{2,}`)

// bdInfoAudio reads the main audio track of a disc's BDInfo report: the
// first non-commentary line of the quick summary ("Audio: English / Dolby
// TrueHD/Atmos Audio / 7.1 / ...") or of the full report's AUDIO table.
func bdInfoAudio(report string) releasename.Audio {
	table := false
	for _, line := range strings.Split(report, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(strings.ToLower(line), "commentary") {
			continue
		}
		var codec, rest string
		if r, ok := strings.CutPrefix(line, "Audio:"); ok {
			// Fields are split by " / ": a codec name holds a bare "/" ("Dolby TrueHD/Atmos Audio").
			parts := strings.Split(r, " / ")
			if len(parts) < 2 {
				continue
			}
			codec, rest = parts[1], strings.Join(parts[2:], " / ")
		} else if strings.HasSuffix(line, ":") && line == strings.ToUpper(line) {
			table = line == "AUDIO:"
			continue
		} else if cols := bdColumns.Split(line, -1); table && len(cols) >= 4 && cols[0] != "Codec" && !strings.HasPrefix(cols[0], "---") {
			codec, rest = cols[0], cols[3]
		} else {
			continue
		}
		if a := bdCodecAudio(codec, rest); a.Format != "" {
			return a
		}
	}
	return releasename.Audio{}
}

// bdCodecAudio maps a BDInfo codec name and the text after it (channels
// first, as in "7.1 / 48 kHz") to an audio track.
func bdCodecAudio(codec, rest string) releasename.Audio {
	c := strings.ToLower(codec)
	var a releasename.Audio
	switch {
	case strings.Contains(c, "truehd"):
		a.Format = "truehd"
	case strings.Contains(c, "dts:x"), strings.Contains(c, "dts-x"):
		a.Format = "dts_x"
	case strings.Contains(c, "dts-hd master"):
		a.Format = "dts_hd_ma"
	case strings.Contains(c, "dts"):
		a.Format = "dts"
	case strings.Contains(c, "digital plus"):
		a.Format = "eac3"
	case strings.Contains(c, "dolby digital"):
		a.Format = "ac3"
	case strings.Contains(c, "lpcm"):
		a.Format = "lpcm"
	default:
		return a
	}
	a.Atmos = strings.Contains(c, "atmos")
	if ch := strings.TrimSpace(strings.Split(rest, " / ")[0]); slices.Contains([]string{"1.0", "2.0", "5.1", "7.1"}, ch) {
		a.Channels = ch
	}
	return a
}

// unit3dDownload is a download link: /torrent/download/<id>.<rsskey>.
var unit3dDownload = regexp.MustCompile(`^(.*/torrent/download/)(\d+)\.[^/?#]+$`)

// unit3dKeyless takes the person's rsskey out of a download link, so a stored
// Release never holds it; unit3dGrabLink asks the tracker for it again at
// grab time, which also keeps working after the person resets it. A link of
// another shape is kept as it is.
func unit3dKeyless(link string) string {
	if m := unit3dDownload.FindStringSubmatch(link); m != nil {
		return m[1] + m[2]
	}
	return link
}

var unit3dKeylessLink = regexp.MustCompile(`/torrent/download/(\d+)$`)

// unit3dGrabLink turns a stored keyless link back into the tracker's own
// download link, read from its API with the person's token.
func (c *Client) unit3dGrabLink(ctx context.Context, link string) (string, error) {
	m := unit3dKeylessLink.FindStringSubmatch(link)
	if m == nil {
		return link, nil
	}
	if c.cfg.APIKey == "" {
		return "", &Error{Kind: KindLoginRefused, Msg: "UNIT3D needs your API token"}
	}
	head := http.Header{"Authorization": {"Bearer " + c.cfg.APIKey}, "Accept": {"application/json"}}
	body, err := c.send(ctx, http.MethodGet, strings.TrimRight(c.cfg.URL, "/")+"/api/torrents/"+m[1], nil, head)
	if err != nil {
		return "", err
	}
	// The single-torrent answer is not wrapped in "data" on current versions; older ones wrap it.
	var one struct {
		Attributes unit3dAttrs `json:"attributes"`
		Data       struct {
			Attributes unit3dAttrs `json:"attributes"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &one) != nil {
		return "", unit3dUnread(body, "the tracker's answer for the torrent could not be read")
	}
	got := cmp.Or(one.Attributes.DownloadLink, one.Data.Attributes.DownloadLink)
	if got == "" {
		return "", &Error{Kind: KindBroken, Msg: "the tracker gave no download link for the torrent; it may have been removed"}
	}
	return got, nil
}
