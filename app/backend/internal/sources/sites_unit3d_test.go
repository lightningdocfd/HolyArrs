package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

const unit3dReport = "General\r\nComplete name : x.mkv\r\nFormat : Matroska\r\n\r\n" +
	"Video\r\nLanguage : English\r\n\r\n" +
	"Audio #1\r\nFormat : AC-3\r\nTitle : Дубляж\r\nLanguage : Ukrainian\r\n\r\n" +
	"Audio #2\r\nFormat : DTS\r\nLanguage : English (US)\r\n\r\n" +
	"Audio #3\r\nTitle : Director commentary\r\nLanguage : French\r\n\r\n" +
	"Text #1\r\nLanguage : German\r\n"

const unit3dList = `{"data":[{"type":"torrent","id":"123","attributes":{
"name":"The Odyssey 2026 WEBRip 1080p-SPiLNO","media_info":` + "%REPORT%" + `,"size":4294967296,"num_file":1,
"freeleech":"100%","double_upload":true,"seeders":7,"leechers":2,"tmdb_id":1368337,"imdb_id":33764258,"tvdb_id":null,
"created_at":"2026-12-01T10:00:00.000000Z",
"download_link":"https://tracker.example/torrent/download/123.0123456789abcdef0123456789abcdef",
"magnet_link":null,"details_link":"https://tracker.example/torrents/123"}}],"links":{},"meta":{}}`

func unit3dServer(t *testing.T, answer func(r *http.Request) string) (*Client, *[]string) {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, `{"message":"Unauthenticated."}`, http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/torrents/123" {
			_, _ = w.Write([]byte(`{"type":"torrent","id":"123","attributes":{"name":"x","download_link":"https://tracker.example/torrent/download/123.fresh-rsskey"}}`))
			return
		}
		if r.URL.Path != "/api/torrents/filter" {
			t.Errorf("path %s", r.URL.Path)
		}
		asked = append(asked, r.URL.RawQuery)
		_, _ = w.Write([]byte(answer(r)))
	}))
	t.Cleanup(srv.Close)
	return New(Config{URL: srv.URL, APIKey: "tok", Protocol: "torrent", Format: "site", Site: siteUnit3D, AllowLocal: true}), &asked
}

func unit3dFull() string {
	report := strings.NewReplacer("\r", `\r`, "\n", `\n`).Replace(unit3dReport)
	return strings.Replace(unit3dList, "%REPORT%", `"`+report+`"`, 1)
}

func TestUnit3DReadsTheTracker(t *testing.T) {
	c, asked := unit3dServer(t, func(*http.Request) string { return unit3dFull() })
	items, err := c.Search(context.Background(), Query{Title: "The Odyssey", Year: 2026, TMDb: 1368337, IMDb: "tt33764258"})
	if err != nil || len(items) != 1 {
		t.Fatalf("items %v, err %v", items, err)
	}
	if want := "perPage=100&tmdbId=1368337"; len(*asked) != 1 || (*asked)[0] != want {
		t.Fatalf("asked %v, want %s", *asked, want)
	}
	it := items[0]
	if !slices.Equal(it.Languages, []string{"uk", "en"}) {
		t.Errorf("languages %v", it.Languages)
	}
	if !it.Freeleech || !it.DoubleUpload || it.Size != 4<<30 || it.Seeders == nil || *it.Seeders != 7 || *it.Peers != 9 {
		t.Errorf("item %+v", it)
	}
	if it.TMDb != 1368337 || it.IMDb != "33764258" || it.Published.IsZero() || it.InfoURL != "https://tracker.example/torrents/123" {
		t.Errorf("item %+v", it)
	}
	if it.Link != "https://tracker.example/torrent/download/123" {
		t.Errorf("stored link %q still holds the rsskey", it.Link)
	}
}

func TestUnit3DAsksByNameWhenTheIDFindsNothing(t *testing.T) {
	c, asked := unit3dServer(t, func(r *http.Request) string {
		if r.URL.Query().Has("name") {
			return unit3dFull()
		}
		return `{"data":[]}`
	})
	items, err := c.Search(context.Background(), Query{Title: "Some Show", TV: true, Season: 2, Episode: "5", TVDB: 42})
	if err != nil || len(items) != 1 {
		t.Fatalf("items %v, err %v", items, err)
	}
	want := []string{"episodeNumber=5&perPage=100&seasonNumber=2&tvdbId=42", "name=Some+Show+S02E05&perPage=100"}
	if !slices.Equal(*asked, want) {
		t.Fatalf("asked %v, want %v", *asked, want)
	}
}

func TestUnit3DRefusals(t *testing.T) {
	c, _ := unit3dServer(t, func(*http.Request) string { return "<html>sign in</html>" })
	_, err := c.Search(context.Background(), Query{Title: "x"})
	var se *Error
	if !errors.As(err, &se) || se.Kind != KindBroken {
		t.Errorf("a web page: %v", err)
	}
	c.cfg.APIKey = "wrong"
	_, err = c.Search(context.Background(), Query{Title: "x"})
	if !errors.As(err, &se) || se.Kind != KindLoginRefused {
		t.Errorf("a wrong token: %v", err)
	}
}

// Some trackers send a refused or expired token to their sign-in page, when
// searching and when asked for a download link.
func TestUnit3DSignInPageIsARefusedToken(t *testing.T) {
	page := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/login" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(page))
	}))
	t.Cleanup(srv.Close)
	c := New(Config{URL: srv.URL, APIKey: "old", Protocol: "torrent", Format: "site", Site: siteUnit3D, AllowLocal: true})
	for body, kind := range map[string]string{
		`<html><form><input id="password" type="password" name="password"></form></html>`: KindLoginRefused,
		`<HTML><INPUT NAME=pw TYPE=password></HTML>`:                                      KindLoginRefused,
		`<html>Down for maintenance. Your password is safe.</html>`:                       KindBroken,
		`<html><input type="text" name="password_hint"></html>`:                           KindBroken,
		``: KindBroken,
	} {
		page = body
		_, search := c.Search(context.Background(), Query{Title: "x"})
		_, grab := c.unit3dGrabLink(context.Background(), srv.URL+"/torrent/download/123")
		for _, err := range []error{search, grab} {
			var se *Error
			if !errors.As(err, &se) || se.Kind != kind {
				t.Errorf("%s: %v, want %s", body, err, kind)
			}
		}
	}
}

func TestUnit3DSourceNeedsItsAddress(t *testing.T) {
	_, err := Add(context.Background(), nil, nil, Input{Name: "UTP", Format: "site", Site: siteUnit3D, APIKey: "tok"}, domain.Actor{})
	if !errors.Is(err, ErrURL) {
		t.Fatalf("err %v, want ErrURL", err)
	}
}

// An older UNIT3D writes ids as strings, freeleech as true and leaves fields
// null; one odd field must not lose the answer.
func TestUnit3DOlderVersionsAndDiscs(t *testing.T) {
	old := `{"data":[{"attributes":{"name":"Film 2001 1080p BluRay REMUX","size":"53687091200","num_file":"3",
"freeleech":true,"double_upload":0,"seeders":"4","leechers":null,"tmdb_id":"550","imdb_id":"tt0137523","tvdb_id":null,
"media_info":null,"bd_info":"Disc Title: FILM\nAudio: Ukrainian / DTS-HD Master Audio / 5.1 / 48 kHz\nAudio: English / Dolby Digital Audio / 5.1\nAudio: English / Dolby Digital Audio / 2.0 / Commentary\nSubtitle: French / 30 kbps",
"download_link":"https://t.example/torrent/download/9.key","details_link":"https://t.example/torrents/9"}},
{"attributes":{"name":"Other 2002","freeleech":"50%","size":10,"download_link":"https://t.example/torrent/download/10.key",
"bd_info":"AUDIO:\n\nCodec                           Language        Bitrate         Description\n-----                           --------        -------         -----------\nDTS-HD Master Audio             German          4012 kbps       5.1 / 48 kHz\nDolby Digital Audio             English         640 kbps        5.1\n\nSUBTITLES:\n\nPresentation Graphics           Italian         30 kbps"}}]}`
	items, err := parseUnit3D([]byte(old))
	if err != nil || len(items) != 2 {
		t.Fatalf("items %v, err %v", items, err)
	}
	a, b := items[0], items[1]
	if !a.Freeleech || a.DoubleUpload || a.Size != 50<<30 || a.Files != 3 || a.TMDb != 550 || a.IMDb != "137523" || *a.Seeders != 4 || a.Peers != nil {
		t.Errorf("old answer %+v", a)
	}
	if !slices.Equal(a.Languages, []string{"uk", "en"}) {
		t.Errorf("quick summary languages %v", a.Languages)
	}
	if b.Freeleech || !slices.Equal(b.Languages, []string{"de", "en"}) || b.Seeders != nil {
		t.Errorf("table answer %+v", b)
	}
}

func TestUnit3DNoAudioLanguageMeansNone(t *testing.T) {
	for _, r := range []string{"", "General\nFormat : Matroska\n\nAudio\nFormat : AAC\n", "Audio #1\nLanguage : Klingon-ish\n"} {
		if got := mediaInfoLanguages(r); len(got) != 0 {
			t.Errorf("%q gave %v", r, got)
		}
	}
}

// The judge reads the tracker's languages, not the name, which shows none.
func TestUnit3DLanguagesReachTheJudge(t *testing.T) {
	items, err := parseUnit3D([]byte(unit3dFull()))
	if err != nil {
		t.Fatal(err)
	}
	p := parseItem(items[0], releasename.Hints{Size: items[0].Size})
	if !slices.Equal(p.Languages, []string{"uk", "en"}) || !p.Has("multi_known") && p.Has("multi") {
		t.Fatalf("parsed languages %v", p.Languages)
	}
}

// The rsskey is never stored: the grab asks the tracker for the link again.
func TestUnit3DGrabAsksForTheLink(t *testing.T) {
	c, _ := unit3dServer(t, func(*http.Request) string { return unit3dFull() })
	got, err := c.unit3dGrabLink(context.Background(), "https://tracker.example/torrent/download/123")
	if err != nil || got != "https://tracker.example/torrent/download/123.fresh-rsskey" {
		t.Fatalf("link %q, err %v", got, err)
	}
	if got, _ := c.unit3dGrabLink(context.Background(), "magnet:?xt=urn:btih:abc"); got != "magnet:?xt=urn:btih:abc" {
		t.Errorf("a magnet changed: %q", got)
	}
	if k := unit3dKeyless("https://t.example/dl/odd-shape"); k != "https://t.example/dl/odd-shape" {
		t.Errorf("odd link changed: %q", k)
	}
}

func TestUnit3DFreeleechSpellings(t *testing.T) {
	for raw, want := range map[string]string{`"100%"`: "freeleech", `100`: "freeleech", `true`: "freeleech", `1`: "freeleech", `"75%"`: "freeleech_75", `"50%"`: "halfleech", `50`: "halfleech",
		`"25%"`: "freeleech_25", `"30%"`: "", `"1%"`: "", `0`: "", `false`: "", `null`: "", `"0%"`: ""} {
		var v looseValue
		_ = v.UnmarshalJSON([]byte(raw))
		if v.discount() != want {
			t.Errorf("%s: discount %q, want %q", raw, v.discount(), want)
		}
	}
	if got := bdInfoLanguages("AUDIO:\n\nCodec  Language  Bitrate\nDolby Digital Audio  French  192 kbps  2.0 / Commentary\n"); len(got) != 0 {
		t.Errorf("commentary row read: %v", got)
	}
}

const unit3dDDPReport = "General\r\nFormat : Matroska\r\n\r\n" +
	"Audio #1\r\nTitle : Director commentary\r\nFormat : AAC\r\nChannel(s) : 2 channels\r\n\r\n" +
	"Audio #2\r\nFormat : E-AC-3\r\nCommercial name : Dolby Digital Plus\r\nChannel(s) : 6 channels\r\nLanguage : English\r\n"

func TestMediaInfoAudioFillsWhatTheNameLeavesOut(t *testing.T) {
	a := mediaInfoAudio(unit3dDDPReport)
	if a.Format != "eac3" || a.Channels != "5.1" || a.Atmos {
		t.Fatalf("audio = %+v", a)
	}
	// The name says nothing about audio: the report fills it, so ddp_audio scores.
	p := parseItem(Item{Title: "Movie 2024 2160p WEB-DL HEVC-GRP", Audio: a}, releasename.Hints{})
	if p.Audio.Format != "eac3" || p.SourceAudio == nil {
		t.Fatalf("parse = %+v", p.Audio)
	}
	// A name that states its audio keeps it.
	p = parseItem(Item{Title: "Movie 2024 2160p WEB-DL DTS-HD.MA.5.1 HEVC-GRP", Audio: a}, releasename.Hints{})
	if p.Audio.Format == "eac3" {
		t.Fatalf("the name's audio lost: %+v", p.Audio)
	}
	if got := mediaInfoAudio("Audio\r\nFormat : E-AC-3\r\nCommercial name : Dolby Digital Plus with Dolby Atmos\r\nChannel(s) : 8 channels\r\n"); !got.Atmos || got.Channels != "7.1" {
		t.Fatalf("atmos = %+v", got)
	}
	// Stored Releases give it back.
	var it Item
	it.readStored(map[string]any{"source_audio": map[string]any{"format": "eac3", "channels": "5.1"}}, domain.Source{})
	if it.Audio.Format != "eac3" {
		t.Fatalf("stored = %+v", it.Audio)
	}
}

func TestBDInfoAudioReadsTheDiscTrack(t *testing.T) {
	summary := "Disc Title: X\r\nAudio: English / Dolby Digital Audio / 2.0 / 48 kHz / 224 kbps / Commentary\r\n" +
		"Audio: English / Dolby TrueHD/Atmos Audio / 7.1 / 48 kHz / 4000 kbps / 24-bit\r\n"
	if a := bdInfoAudio(summary); a.Format != "truehd" || !a.Atmos || a.Channels != "7.1" {
		t.Fatalf("summary = %+v", a)
	}
	table := "AUDIO:\r\n\r\nCodec                           Language        Bitrate         Description\r\n" +
		"-----                           --------        -------         -----------\r\n" +
		"DTS-HD Master Audio             English         3500 kbps       5.1 / 48 kHz / 3500 kbps / 24-bit\r\n"
	if a := bdInfoAudio(table); a.Format != "dts_hd_ma" || a.Channels != "5.1" {
		t.Fatalf("table = %+v", a)
	}
	if a := bdInfoAudio(""); a.Format != "" {
		t.Fatalf("empty = %+v", a)
	}
}

func TestSourceAudioFillsChannelsAndStaysOutOfTheName(t *testing.T) {
	a := releasename.Audio{Format: "eac3", Channels: "5.1", Atmos: true}
	// "DDP" with no channels: the report's matching track adds them and Atmos.
	p := withSourceAudio(releasename.Parse("Movie 2024 1080p WEB-DL DDP H264-GRP", releasename.Hints{}), Item{Audio: a})
	if p.Audio.Format != "eac3" || p.Audio.Channels != "5.1" || !p.Audio.Atmos {
		t.Fatalf("ddp = %+v", p.Audio)
	}
	// Another format in the name: nothing from the report is mixed in.
	p = withSourceAudio(releasename.Parse("Movie 2024 1080p BluRay AC3 x264-GRP", releasename.Hints{}), Item{Audio: a})
	if p.Audio.Format != "ac3" || p.Audio.Atmos {
		t.Fatalf("ac3 = %+v", p.Audio)
	}
	// No report: the parse is untouched.
	if p := withSourceAudio(releasename.Parse("Movie 2024 1080p WEB-DL H264-GRP", releasename.Hints{}), Item{}); p.SourceAudio != nil || p.Audio.Format != "" {
		t.Fatalf("none = %+v", p)
	}
	// A stored Release's map gives it back for the pack check.
	if got := storedAudio(map[string]any{"source_audio": map[string]any{"format": "truehd", "atmos": true}}); got.Format != "truehd" || !got.Atmos {
		t.Fatalf("stored = %+v", got)
	}
}

func TestMediaInfoAudioReadsBareFormatMarks(t *testing.T) {
	for report, want := range map[string]releasename.Audio{
		"Audio\r\nFormat : E-AC-3 JOC\r\nChannel(s) : 6 channels\r\n":    {Format: "eac3", Channels: "5.1", Atmos: true},
		"Audio\r\nFormat : MLP FBA 16-ch\r\nChannel(s) : 8 channels\r\n": {Format: "truehd", Channels: "7.1", Atmos: true},
		"Audio\r\nFormat : DTS XLL\r\nChannel(s) : 6 channels\r\n":       {Format: "dts_hd_ma", Channels: "5.1"},
		"Audio\r\nFormat : PCM\r\nChannel(s) : 2 channels\r\n":           {Format: "lpcm", Channels: "2.0"},
	} {
		if got := mediaInfoAudio(report); got != want {
			t.Errorf("%q = %+v, want %+v", report, got, want)
		}
	}
}
