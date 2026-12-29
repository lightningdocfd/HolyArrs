package sources

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestSiteTextMusic(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ artist, album, want string }{
		{"AC/DC", "Back in Black", "AC DC Back in Black"},
		{"Jay-Z", "The Blueprint", "Jay Z The Blueprint"},
		{"R.E.M.", "Monster", "R E M Monster"},
		{"P!nk", "Funhouse", "P nk Funhouse"},
		{"Sinéad O'Connor", "I Do Not Want What I Haven’t Got", "Sinéad OConnor I Do Not Want What I Havent Got"},
		{"Simon & Garfunkel", "Bridge over Troubled Water", "Simon Garfunkel Bridge over Troubled Water"},
		{"Hall and Oates", "H2O", "Hall and Oates H2O"},
		{"Gorillaz feat. De La Soul", "Feel Good Inc.", "Gorillaz feat De La Soul Feel Good Inc"},
		// Accented letters and other scripts stay as written, also an accent
		// stored apart from its letter.
		{"Sigur Rós", "( )", "Sigur Rós"},
		{"Sigur Ro\u0301s", "( )", "Sigur Ro\u0301s"},
		{"坂本龍一", "千のナイフ", "坂本龍一 千のナイフ"},
		// Vowel signs and tone marks are part of their word.
		{"บอดี้สแลม", "ดัมมะชาติ", "บอดี้สแลม ดัมมะชาติ"},
		{"लता मंगेशकर", "श्रद्धांजलि", "लता मंगेशकर श्रद्धांजलि"},
		// A name of marks alone goes as written, never as an empty search.
		{"!!!", "!!!", "!!! !!!"},
		{"+/-", "+/-", "+/- +/-"},
		// The Test button sends an artist alone.
		{"!!!", "", "!!!"},
		{"❤️", "", "❤️"},
		// Beside real words, the marks are dropped.
		{"!!!", "Louden Up Now", "Louden Up Now"},
		{"Ed Sheeran", "+", "Ed Sheeran"},
		{"❤️", "Monster", "Monster"},
		// The emoji's selector does not stick to the word after it.
		{"I\u2764\ufe0fNY", "Monster", "I NY Monster"},
	} {
		q := Query{Music: true, Artist: c.artist, Album: c.album}
		if got := siteText(q); got != c.want {
			t.Errorf("siteText(%q, %q) = %q, want %q", c.artist, c.album, got, c.want)
		}
	}
}

// askedOf searches a built-in site at a stand-in and gives the requests made.
func askedOf(t *testing.T, site string, q Query) (string, error) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		query, err := url.QueryUnescape(r.URL.RawQuery)
		if err != nil {
			query = r.URL.RawQuery
		}
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.URL.Path+" "+query+" "+string(body))
	}))
	key := "uid=1; pass=abc"
	if c := siteCard(site); c != nil && c.SignIn.User != "" {
		key = "barekey" // a cookie line is refused there
	}
	client := New(Config{URL: srv.URL, Format: "site", Site: site, Protocol: "torrent", AllowLocal: true, APIKey: key, SiteUser: "5"})
	// The stand-in's empty answer is not a result list, so only the request matters.
	_, err := client.Search(context.Background(), q)
	srv.Close()
	return strings.Join(asked, "\n"), err
}

func albumOf(artist, album string) Query {
	return albumQuery(mediafiles.Title{Name: artist}, mediafiles.Part{Name: album})
}

// Internet Archive and BigFANGroup search by the title; every other site by
// the cleaned artist and album.
var titleSites = []string{"internetarchive", "bigfangroup"}

// Every built-in site, however it builds its address, is asked for an album
// with cleaned text, and a name of marks alone never reads the newest list.
// Internet Archive cannot be asked for such a name, so it is not asked at all.
func TestBuiltInSitesMusicSearchText(t *testing.T) {
	t.Parallel()
	// UNIT3D lists no music of its own but takes a music search when asked.
	ids := []string{siteUnit3D}
	for _, s := range Sites() {
		if slices.Contains(s.Kinds, "music") {
			ids = append(ids, s.ID)
		}
	}
	for _, id := range ids {
		byTitle := slices.Contains(titleSites, id)
		for _, c := range []struct {
			q           Query
			want, title string // title: what a site searched by title gets instead
		}{
			{albumOf("AC/DC", "Back in Black"), "AC DC Back in Black", ""},
			{albumOf("R.E.M.", "Monster"), "R E M Monster", "REM Monster"},
			{albumOf("M.I.A.", "Kala"), "M I A Kala", "MIA Kala"},
			{albumOf("Beyoncé", "Lemonade"), "Beyoncé Lemonade", "Beyonce Lemonade"},
			{albumOf("Sigur Rós", "Ágætis byrjun"), "Sigur Rós Ágætis byrjun", "Sigur Ros Agaetis byrjun"},
			{albumOf("P!nk", "Funhouse"), "P nk Funhouse", ""},
			{albumOf("!!!", "!!!"), "!!! !!!", ""},
			// The Test button: an artist alone and no title.
			{Query{Music: true, Artist: "AC/DC"}, "AC DC", ""},
			{Query{Music: true, Artist: "!!!"}, "!!!", ""},
		} {
			all, err := askedOf(t, id, c.q)
			if slices.Contains(titleSites, id) && musicText(c.q.Artist+" "+c.q.Album) == "" {
				if all != "" || err != nil && !errors.Is(err, ErrNothingToSearch) {
					t.Errorf("%s, %q %q: asked %q (err %v), want nothing", id, c.q.Artist, c.q.Album, all, err)
				}
				continue
			}
			want := c.want
			if byTitle && c.title != "" {
				want = c.title
			}
			if !strings.Contains(all, want) {
				t.Errorf("%s, %q %q: asked %q (err %v), want %q", id, c.q.Artist, c.q.Album, all, err, want)
			}
		}
	}
}

// Torznab and Newznab get the same text, so vowel signs and an accent stored
// apart from its letter stay on their letters there too.
func TestIndexerMusicSearchKeepsMarks(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ artist, album, want string }{
		{"บอดี้สแลม", "ดัมมะชาติ", "บอดี้สแลม ดัมมะชาติ"},
		{"लता मंगेशकर", "श्रद्धांजलि", "लता मंगेशकर श्रद्धांजलि"},
		{"Sigur Ro\u0301s", "Takk...", "Sigur Ro\u0301s Takk"},
	} {
		for _, caps := range []Caps{{Search: true}, {MusicSearch: true}} {
			v, _, err := searchValues(albumOf(c.artist, c.album), caps, true)
			if err != nil || v.Get("q") != c.want {
				t.Errorf("%q %q, caps %+v: q = %q (err %v), want %q", c.artist, c.album, caps, v.Get("q"), err, c.want)
			}
		}
	}
}

// A Various Artists album is asked for by its name alone, on built-in
// sites and on Torznab and Newznab. A very short name keeps the artist.
func TestVariousArtistsSearchText(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ artist, album, want string }{
		{"Various Artists", "Low Tide", "Low Tide"},
		{"various artists", "Now 47", "Now 47"},
		{"Various Artists", "1", "Various Artists 1"},
		{"Various Artists", "V.2.", "Various Artists V 2"},
		{"Various Artists", "!!!", "Various Artists"},
		{"Various Artists", "千のナイフ", "千のナイフ"},
		{"The Various Artists Band", "Low Tide", "The Various Artists Band Low Tide"},
	} {
		q := albumOf(c.artist, c.album)
		if got := siteText(q); got != c.want {
			t.Errorf("siteText(%q, %q) = %q, want %q", c.artist, c.album, got, c.want)
		}
		v, _, err := searchValues(q, Caps{Search: true}, true)
		if err != nil || v.Get("q") != c.want {
			t.Errorf("%q %q by words: q = %q (err %v), want %q", c.artist, c.album, v.Get("q"), err, c.want)
		}
	}

	// Every built-in site, the ones that search by the title too.
	for _, s := range Sites() {
		if !slices.Contains(s.Kinds, "music") {
			continue
		}
		all, err := askedOf(t, s.ID, albumOf("Various Artists", "Low Tide"))
		if !strings.Contains(all, "Low Tide") || strings.Contains(all, "Various") {
			t.Errorf("%s: asked %q (err %v), want Low Tide without the artist", s.ID, all, err)
		}
	}

	// Torznab and Newznab with fields of their own.
	for _, c := range []struct {
		fields []string
		album  string
		want   url.Values
	}{
		{[]string{"q", "artist", "album"}, "Low Tide", url.Values{"t": {"music"}, "album": {"Low Tide"}}},
		{[]string{"q", "artist"}, "Low Tide", url.Values{"t": {"music"}, "q": {"Low Tide"}}},
		{[]string{"q"}, "Low Tide", url.Values{"t": {"music"}, "q": {"Low Tide"}}},
		{[]string{"q", "artist", "album"}, "1", url.Values{"t": {"music"}, "artist": {"Various Artists"}, "album": {"1"}}},
	} {
		caps := Caps{Search: true, MusicSearch: true, Params: map[string][]string{"music": c.fields}}
		v, _, err := searchValues(albumOf("Various Artists", c.album), caps, true)
		if err != nil || v.Encode() != c.want.Encode() {
			t.Errorf("%v, %q: asked %q (err %v), want %q", c.fields, c.album, v.Encode(), err, c.want.Encode())
		}
	}
}
