package library

import (
	"context"
	"database/sql"
	"path"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func (w *showWorld) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
		t.Fatal(err)
	}
}

// With a naming language, a show with a copied TMDB id keeps its stored name
// in the rename preview and in the rename, also when its folder already has
// the other show's name. A show with its real id gets the translated name.
func TestRenameShowFolderCopiedID(t *testing.T) {
	old := mediafiles.TitleNamer
	t.Cleanup(func() { mediafiles.TitleNamer = old })
	mediafiles.TitleNamer = func(string, string, string) string { return "Fremd" }
	for _, c := range []struct {
		name, ids, folder, want string
	}{
		{"tvdb copy", `{"tmdb":"7","tvdb":"7"}`, "dark.old", "Dark (2017)"},
		{"tvmaze copy", `{"tmdb":"7","tvmaze":"7"}`, "dark.old", "Dark (2017)"},
		{"already wrong", `{"tmdb":"7","tvdb":"7"}`, "Fremd (2017)", "Dark (2017)"},
		{"real id", `{"tmdb":"7","tvdb":"8"}`, "dark.old", "Fremd (2017)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newShowWorld(t)
			sh := w.addShow(t, "Dark", 2017, c.folder, 1)
			w.exec(t, "UPDATE titles SET source_ids = ? WHERE id = ?", c.ids, sh.id)
			setShowNaming(t, w.s, func(ns *mediafiles.NamingSettings) { ns.TitleLanguage = "de" })
			plan, _ := planShows(t, w, true, sh.id)
			if len(plan) != 1 || plan[0].FolderTo != c.want {
				t.Fatalf("preview: %+v", plan)
			}
			name := strings.TrimSuffix(c.want, " (2017)")
			if !strings.HasPrefix(path.Base(plan[0].To), name+" - S01E01") {
				t.Fatalf("preview file: %q", plan[0].To)
			}
			if n, err := w.svc.ApplyRename(context.Background(), plan, 0, domain.System); err != nil || n != 1 {
				t.Fatalf("renamed %d %v", n, err)
			}
			if got := w.folderOf(t, sh.version); got != c.want {
				t.Fatalf("folder %q, want %q", got, c.want)
			}
			if p := w.pathOf(t, sh.files[0].ID); p != plan[0].To || !w.exists(p) {
				t.Fatalf("file at %q, preview said %q", p, plan[0].To)
			}
		})
	}
}

// The Calendar gives no TMDB id for a show whose id is copied: episode names
// are asked for by it.
func TestCalendarEpisodesLeaveOutCopiedShowID(t *testing.T) {
	w := newShowWorld(t)
	sh := w.addShow(t, "Dark", 2017, "Dark", 1)
	w.exec(t, "UPDATE items SET air_day = ?, air_timed = 0 WHERE title_id = ?", now.Format("2006-01-02"), sh.id)
	for ids, want := range map[string]string{
		`{"tmdb":"7","tvdb":"7"}`: "", `{"tmdb":"7","tvmaze":"7"}`: "", `{"tmdb":"7","tvdb":"8"}`: "7",
	} {
		w.exec(t, "UPDATE titles SET source_ids = ? WHERE id = ?", ids, sh.id)
		es, err := CalendarEpisodes(context.Background(), w.s.Read(), now.AddDate(0, 0, -1), now.AddDate(0, 0, 1))
		if err != nil || len(es) != 1 {
			t.Fatalf("%s: %d entries, %v", ids, len(es), err)
		}
		if es[0].TMDB != want || es[0].Name != "Dark" {
			t.Errorf("%s: tmdb %q name %q", ids, es[0].TMDB, es[0].Name)
		}
	}
}
