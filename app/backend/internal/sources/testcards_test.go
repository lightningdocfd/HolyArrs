package sources

import (
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// No card ships with HolyArrs, so the tests put the sample cards in use.
func init() {
	all := map[string]*cards.Card{}
	files, _ := filepath.Glob("testdata/cards/*.json")
	for _, f := range files {
		c, err := cards.Load(f)
		if err != nil {
			panic(f + ": " + err.Error())
		}
		all[c.ID] = c
	}
	cards.UseForTest(all)
}

// testCard is one of the sample cards.
func testCard(t *testing.T, id string) *cards.Card {
	t.Helper()
	c, err := cards.Load("testdata/cards/" + id + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// readPage reads an answer as the card of a site does.
func readPage(t *testing.T, id, base, raw string) ([]Item, error) {
	t.Helper()
	return parseCard(testCard(t, id), base, []byte(raw))
}
