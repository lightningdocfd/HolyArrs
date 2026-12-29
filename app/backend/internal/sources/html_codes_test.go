package sources

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// HTML codes in a feed's names, written any way a site writes them, match the
// title and never hide the other releases of the answer.
func TestHTMLCodesInFeedNames(t *testing.T) {
	lib := []mediafiles.TitleRef{
		{ID: 1, Kind: "movie", Name: "Tom at the Farm", Aliases: []string{"Tom à la ferme"}, Year: 2013},
		{ID: 2, Kind: "show", Name: "Angèle", Year: 2019},
		{ID: 3, Kind: "artist", Name: "Angèle"},
	}
	for _, c := range []struct {
		title string
		h     releasename.Hints
		want  int64
	}{
		{"Tom &agrave; la ferme 2013 1080p WEB-DL H264-GRP", releasename.Hints{}, 1},
		{"Tom &amp;agrave; la ferme 2013 1080p WEB-DL H264-GRP", releasename.Hints{}, 1},
		{"Tom &amp;#224; la ferme 2013 1080p WEB-DL H264-GRP", releasename.Hints{}, 1},
		{"<![CDATA[Tom &agrave; la ferme 2013 1080p WEB-DL H264-GRP]]>", releasename.Hints{}, 1},
		{"Tom&nbsp;&agrave;&nbsp;la&nbsp;ferme&nbsp;2013&nbsp;1080p&nbsp;WEB-DL&nbsp;H264-GRP", releasename.Hints{}, 1},
		{"Tom&amp;nbsp;&amp;agrave;&amp;nbsp;la&amp;nbsp;ferme&amp;nbsp;2013&amp;nbsp;1080p&amp;nbsp;WEB-DL", releasename.Hints{}, 1},
		{"Ang&egrave;le S01E02 1080p WEB H264-GRP", releasename.Hints{Show: true}, 2},
		{"Ang&egrave;le - Brol (2018) [FLAC]", releasename.Hints{Music: true}, 3},
		{"Ang&egrave;le&nbsp;-&nbsp;Brol&nbsp;(2018)&nbsp;[FLAC]", releasename.Hints{Music: true}, 3},
	} {
		items, err := parseItems([]byte(strings.Replace(tvRSS("CODED", "Dune.Part.Two.2024.1080p.WEB.H264-GRP"), "CODED", c.title, 1)), "torrent")
		if err != nil || len(items) != 2 {
			t.Errorf("%s: %d releases, %v", c.title, len(items), err)
			continue
		}
		if m := mediafiles.MatchRelease(parseItem(items[0], c.h, lib...), lib); m.Title == nil || m.Title.ID != c.want || m.Conf != releasename.Sure {
			t.Errorf("%s: read as %q, %+v", c.title, items[0].Title, m)
		}
	}
}

// A "&" that starts no code is plain text, in names and links alike.
func TestPlainAmpersandsInFeeds(t *testing.T) {
	for in, want := range map[string]string{
		"Fast & Furious 2009":                   "Fast & Furious 2009",
		"Tom &#1f; 2013":                        "Tom &#1f; 2013",
		"Fast &amp; Furious 2009":               "Fast & Furious 2009",
		"<![CDATA[Fast & Furious &amp; 2009]]>": "Fast & Furious &amp; 2009",
		"Tom &nosuchcode; 2013":                 "Tom &nosuchcode; 2013",
		"R&B; AT&T &#38; &lt;b&gt;":             "R&B; AT&T & <b>",
	} {
		items, err := parseItems([]byte(`<rss><channel><item><title>`+in+`</title><enclosure url="http://x/get?id=1&copy=2&amp;key=3" length="5"/></item></channel></rss>`), "torrent")
		if err != nil || len(items) != 1 || items[0].Title != want || items[0].Link != "http://x/get?id=1&copy=2&key=3" {
			t.Errorf("%s: %+v, %v", in, items, err)
		}
	}
	// A feed cut short is still a broken answer.
	if _, err := parseItems([]byte(`<rss><channel><item><title>Fast & Furious</title>`), "torrent"); err == nil {
		t.Error("half a feed was accepted")
	}
}

// A web page in place of a feed is never read as "no results", so a refused
// sign-in is still told.
func TestWebPageIsNoFeed(t *testing.T) {
	page := []byte(`<html><body><form action="login.php"><input name="password"/>Sign&nbsp;in</form></body></html>`)
	if items, err := parseItems(page, "torrent"); err == nil {
		t.Errorf("read as a feed with %d releases", len(items))
	}
}

func TestHTMLCodesInSolverPages(t *testing.T) {
	feed := `<rss><channel><item><title>Tom &agrave; la ferme</title></item></channel></rss>`
	if got := string(unwrapPre([]byte("<html><body><pre>" + strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(feed) + "</pre></body></html>"))); got != feed {
		t.Errorf("solver page: %s", got)
	}
}
