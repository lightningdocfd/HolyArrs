package cards

import (
	_ "embed"
	"testing"
)

// bundle is a sample signed-list payload for the tests.
//
//go:embed testdata/list.json
var bundle []byte

func TestListChecks(t *testing.T) {
	raw := []byte(`{"format":1,"cards":[{"format":99,"id":"newer","later":true},{"format":1,"id":"broken"},` + good + `]}`)
	got, err := open(raw)
	if err != nil || len(got) != 1 || got["demo"] == nil {
		t.Fatalf("got %v, %v", got, err)
	}
}

// shipped is the cards of the sample list.
func shipped(t *testing.T) map[string]*Card {
	t.Helper()
	got, err := open(bundle)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
