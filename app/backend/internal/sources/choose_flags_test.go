package sources

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A music Release picked by hand keeps the indexer flags it was judged with:
// one that beats a track's copy here only on a flag takes that track too, for
// the track alone and the whole album, and counts as better for an album its
// name does not give.
func TestChoose_MusicReleaseWinsOnIndexerFlag(t *testing.T) {
	const odd = "Velvet Cartography Low Tide Atlas DE 2019 FLAC"
	for _, c := range []struct {
		why, name string
		one       bool
	}{
		{"one track", flac, true},
		{"the album", flac, false},
		{"an album the name does not give", odd, false},
	} {
		for _, internal := range []bool{true, false} {
			ms := &musicServer{answer: func(url.Values) []string { return []string{c.name} }}
			f := seedArtist(t, ms.start(t))
			sr := &Searcher{Store: f.s}
			f.albumJob(t, sr, lta, map[string]any{"choose": false, "by_hand": true})
			r := relByName(t, f.fixture, c.name)
			internalRules(t, f.fixture, 500)
			exec(t, f.fixture, `UPDATE pick_rules SET body = json_set(body, '$.good_enough_points', 500)`)
			if internal {
				exec(t, f.fixture, `UPDATE releases SET parsed = json_set(parsed, '$.source_flags', json('["internal"]')) WHERE id = ?`, r.ID)
			}
			if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
				for _, l := range ltaTracks[:1] {
					name := "Velvet Cartography - Low Tide Atlas (2019) [FLAC]-OLDGRP"
					fl := &mediafiles.File{SlotIDs: []int64{f.slots[l]}, VersionID: f.verID, RelativePath: l + ".flac", Size: 1, AddedAt: time.Now(),
						Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &name, Origin: "imported", PlacedBy: "copy", Role: "main", State: "present"}
					if _, err := database.Insert(tx, "files", fl, domain.System); err != nil {
						return err
					}
					if _, err := tx.Exec("UPDATE slots SET state = 'better_wanted', file_id = ? WHERE id = ?", fl.ID, f.slots[l]); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			slot, want := int64(0), len(ltaTracks)
			if c.one {
				slot, want = f.slots[ltaTracks[0]], 1
			}
			ch, err := sr.Choose(context.Background(), r.ID, slot, false, domain.System)
			if c.one && err == nil {
				ch.SlotIDs = []int64{ch.SlotID}
			}
			took := err == nil && len(ch.SlotIDs) == want
			if c.name == odd {
				// It needs force either way, but says a track has a copy as good only when one does.
				took = err != nil && strings.Contains(err.Error(), "its name did not match")
			}
			if took != internal {
				t.Errorf("%s, internal %v: %+v %v", c.why, internal, ch, err)
			}
		}
	}
}
