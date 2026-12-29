package importer

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A movie File, imported by itself or by hand, keeps the indexer flags of the
// Release it was grabbed as; one from a plain folder has none.
func TestImportKeepsIndexerFlags(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		src := &domain.Source{Name: "S", Protocol: "torrent", Format: "torznab", URL: "http://s", Kinds: []string{"movie"}, Categories: map[string][]int{}, State: "enabled", Extra: map[string]string{}}
		if _, err := database.Insert(tx, "sources", src, domain.System); err != nil {
			return err
		}
		rel := &domain.Release{SourceID: src.ID, Name: relName, Protocol: "torrent", FoundBy: "feed", State: "chosen", MatchedSlotIDs: []int64{w.slotID},
			Parsed: map[string]any{mediafiles.SourceFlagsKey: []string{"freeleech", "internal"}}, Verdict: map[string]any{}}
		if _, err := database.Insert(tx, "releases", rel, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE downloads SET release_id = ? WHERE id = ?", rel.ID, w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{"freeleech", "internal"}
	if got := mediafiles.SourceFlags(byHandInfo(ctx, w.s.Read(), releasename.Result{}, w.dlID)); !slices.Equal(got, want) {
		t.Errorf("by hand from the download: %v", got)
	}
	if got := mediafiles.SourceFlags(byHandInfo(ctx, w.s.Read(), releasename.Result{}, 0)); got != nil {
		t.Errorf("by hand from a folder: %v", got)
	}
	if _, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	files, _ := database.Select[mediafiles.File](ctx, w.s.Read(), "files", "")
	if len(files) != 1 || !slices.Equal(mediafiles.SourceFlags(files[0].MediaInfo), want) {
		t.Fatalf("files %+v", files)
	}
}

func TestShowImportKeepsIndexerFlags(t *testing.T) {
	w := releaseWorld(t, "Copper.Valley.S01E01.1080p.WEB-DL.H264-GRP", []int{1}, "Copper.Valley.S01E01.1080p.WEB-DL.H264-GRP.mkv")
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE releases SET parsed = json_set(parsed, '$.source_flags', json('["internal"]')) WHERE id = ?`, w.relID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	runImport(t, w)
	if got := mediafiles.SourceFlags(importedFile(t, w, 1).MediaInfo); !slices.Equal(got, []string{"internal"}) {
		t.Fatalf("flags %v", got)
	}
}
