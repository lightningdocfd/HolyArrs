package main

import (
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A show whose TMDB id is copied from its TVDB or TVmaze id stays in the list
// without it: the number is another show's on TMDB.
func TestTitlesOwnedLeavesCopiedTMDBOut(t *testing.T) {
	srv, st, _ := lbSetup(t)
	lbDo(t, "POST", srv.URL+"/api/v1/titles", `{"id":"tmdb:693134"}`, 201)
	for _, c := range []struct{ kind, ids, tmdb string }{
		{"show", `{"tmdb":"501","tvdb":"501"}`, ""},
		{"show", `{"tmdb":"502","tvmaze":"502"}`, ""},
		{"show", `{"tmdb":"503","tvdb":"9503"}`, "503"},
		{"show", `{"tmdb":"504"}`, "504"},
		{"movie", `{"tmdb":"505","tvdb":"505"}`, "505"},
	} {
		if err := st.Write(t.Context(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE titles SET kind = ?, source_ids = ?", c.kind, c.ids)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		var got struct {
			Items []mediafiles.OwnedItem `json:"items"`
		}
		if err := json.Unmarshal(lbDo(t, "GET", srv.URL+"/api/v1/titles/owned", "", 200), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Items) != 1 || got.Items[0].Kind != c.kind || got.Items[0].TMDB != c.tmdb || got.Items[0].ID == 0 {
			t.Errorf("%s %s: owned %+v, want tmdb %q", c.kind, c.ids, got.Items, c.tmdb)
		}
	}
}
