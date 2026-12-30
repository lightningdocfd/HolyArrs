package discover

import (
	"context"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// A show whose TMDB id is copied from its TVDB or TVmaze id gets no episode
// names, card pictures or translated seed name by it: they are another show's.
func TestCopiedShowIDIsNotLookedUp(t *testing.T) {
	s := homeStore(t)
	f := homeFixture{t, s}
	var ids []int64
	for name, sources := range map[string]string{
		"Tvdb copy":   `{"tmdb":"501","tvdb":"501"}`,
		"Tvmaze copy": `{"tmdb":"502","tvmaze":"502"}`,
		"Real ids":    `{"tmdb":"503","tvdb":"9503"}`,
	} {
		x, _ := f.title("show", name)
		f.exec(`UPDATE titles SET source_ids = ? WHERE id = ?`, sources, x.ID)
		ids = append(ids, x.ID)
	}
	ctx := context.Background()

	got := mediafiles.ShowTMDBIDs(ctx, s.Read(), ids)
	if len(got) != 1 {
		t.Errorf("episode name ids: %v", got)
	}

	h := testHandlers(s, &batchSpanishText{spanishText: spanishText{metadata.Lab()}})
	var asked [][2]string
	h.ReadCardArt = func(_ context.Context, keys [][2]string, _ string) map[string]CardArtRow {
		asked = keys
		return nil
	}
	var rows []calendarRow
	for _, id := range ids {
		rows = append(rows, calendarRow{CalendarEntry: library.CalendarEntry{TitleID: id, Kind: "episode"}})
	}
	r := httptest.NewRequest("GET", "/api/v1/calendar", nil)
	h.calendarArt(r, rows)
	if !slices.Equal(asked, [][2]string{{"show", "503"}}) {
		t.Errorf("card pictures asked for %v", asked)
	}

	r.Header.Set("X-HolyArrs-Language", "es")
	names := h.seedNames(r, []engine.Row{{Seed: "show:501", SeedName: "A"}, {Seed: "show:502", SeedName: "B"}, {Seed: "show:503", SeedName: "C"}})
	if len(names) != 1 || names["show:503"] == "" {
		t.Errorf("seed names %v", names)
	}

	a := testSignin(t)
	a.Store = s
	var looked []string
	a.Images = func(_ context.Context, _, id string) (metadata.CardImages, error) {
		looked = append(looked, id)
		return metadata.CardImages{}, nil
	}
	a.librarySigninShots(ctx)
	if !slices.Equal(looked, []string{"503"}) {
		t.Errorf("sign-in art looked up %v", looked)
	}
}
