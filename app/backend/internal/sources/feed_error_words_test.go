package sources

import (
	"errors"
	"strings"
	"testing"
)

// A site that sends its error without a code still gets the wrong-key message.
func TestFeedErrorWithoutCode(t *testing.T) {
	for body, want := range map[string]string{
		`<error description="Invalid API key"/>`:                     KindLoginRefused,
		`<error description="Your apikey is not valid"/>`:            KindLoginRefused,
		`<error code="100" description="Incorrect credentials"/>`:    KindLoginRefused,
		`<error description="No such function"/>`:                    KindBroken,
		`<error description="Invalid search"/>`:                      KindBroken,
		`<error code="201" description="Bad parameter: api key x"/>`: KindBroken,
		`<error/>`: KindBroken,
	} {
		var se *Error
		if err := feedError([]byte(body)); !errors.As(err, &se) || se.Kind != want {
			t.Errorf("%s: %v, want %s", body, err, want)
		} else if refused := strings.Contains(Explain(err), "Key or password refused"); refused != (want == KindLoginRefused) {
			t.Errorf("%s says %q", body, Explain(err))
		}
	}
}

// leechers alone gives the peers; a peers count from the site wins.
func TestParseItemsReadsLeechers(t *testing.T) {
	for attrs, want := range map[string]int{
		`<attr name="seeders" value="12"/><attr name="leechers" value="3"/>`:                                15,
		`<attr name="leechers" value="3"/><attr name="seeders" value="12"/>`:                                15,
		`<attr name="seeders" value="12"/><attr name="leechers" value="0"/>`:                                12,
		`<attr name="seeders" value="12"/><attr name="leechers" value="3"/><attr name="peers" value="20"/>`: 20,
		`<attr name="leechers" value="3"/>`:                                                                 -1,
		`<attr name="seeders" value="12"/><attr name="leechers" value="x"/>`:                                -1,
		`<attr name="seeders" value="12"/><attr name="leechers" value="-4"/>`:                               -1,
	} {
		items, err := parseItems([]byte(`<rss><channel><item><title>Made Up</title><link>https://x.test/1</link>`+attrs+`</item></channel></rss>`), "torrent")
		if err != nil || len(items) != 1 {
			t.Fatal(items, err)
		}
		got := -1
		if items[0].Peers != nil {
			got = *items[0].Peers
		}
		if got != want {
			t.Errorf("%s: %d, want %d", attrs, got, want)
		}
	}
}
