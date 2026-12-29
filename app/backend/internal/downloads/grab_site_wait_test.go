package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// A Release of a site whose card isn't here keeps waiting: its page or file is
// not fetched, the Release is not turned down and no try is used up. After a
// day it goes back to wanted. A magnet needs no card.
func TestGrabWaitsForItsSitesCard(t *testing.T) {
	w, m := setup(t)
	ctx := context.Background()
	var calls atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte("<html>sign in</html>"))
	}))
	t.Cleanup(site.Close)
	w.exec(t, "UPDATE releases SET info_hash = NULL, link_ref = ?", site.URL+"/torrent/1/x/")
	w.exec(t, `UPDATE sources SET allow_local_network = 1, format = 'site', url = ?, extra = '{"site":"not-listed"}'`, site.URL)
	m.Link = func(ctx context.Context, rel domain.Release) (string, error) {
		return sources.GrabLink(ctx, w.s, nil, rel)
	}
	m.SourceHeader = sources.FileHeaders(nil)
	run := grabRun(w, 5)
	run.Job.CreatedAt = time.Now()
	if err := m.HandleGrab(ctx, run); err != nil {
		t.Fatalf("a try was used up: %v", err)
	}
	state := func() string {
		var s string
		if err := w.s.Read().QueryRow("SELECT state FROM releases WHERE id = ?", w.relID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := w.slot(t); s.State != mediafiles.SlotChosen || state() == "turned_down" || calls.Load() != 0 || len(w.fake.added) != 0 {
		t.Fatalf("slot %s, release %s, %d calls, added %v", s.State, state(), calls.Load(), w.fake.added)
	}
	// The title and Downloads say why it waits.
	why, _ := run.Result()["site_wait"].(string)
	w.exec(t, `INSERT INTO jobs(kind, state, subject, params, run_after, asked_by, result, created_at, created_by, updated_at, updated_by)
		VALUES ('grab', 'queued', json_object('type', 'slot', 'id', ?), json_object('release_id', ?), 't', '{}', json_object('site_wait', ?), 't', '{}', 't', '{}')`, w.slotID, w.relID, why)
	if got := sources.StuckReason(ctx, w.s.Read(), w.slot(t)); !strings.Contains(got, "newest site list yet") || got != why {
		t.Fatalf("reason %q", got)
	}
	if ws := m.spaceWaits(ctx); len(ws) != 1 || ws[0].Why != why || ws[0].Name == "" {
		t.Fatalf("waits %+v", ws)
	}
	// The list came, but a later try failed for another reason: the note is old.
	w.exec(t, `UPDATE jobs SET error = '{"code":"error","message":"the Downloader is away"}'`)
	if got := sources.StuckReason(ctx, w.s.Read(), w.slot(t)); got != sources.StuckChoiceReason || len(m.spaceWaits(ctx)) != 0 {
		t.Fatalf("an old reason still shows: %q", got)
	}
	w.exec(t, "DELETE FROM jobs")
	if got := sources.StuckReason(ctx, w.s.Read(), w.slot(t)); got != sources.StuckChoiceReason {
		t.Fatalf("reason %q", got)
	}
	// Waiting for a list takes up to a day; a site a fresh list lacks, an hour.
	link := m.Link
	m.Link = func(context.Context, domain.Release) (string, error) {
		return "", &sources.Error{Kind: sources.KindBlocked, Detail: sources.BlockSiteGone}
	}
	for age, waits := range map[time.Duration]bool{siteGoneMost / 2: true, siteGoneMost + time.Minute: false} {
		run := grabRun(w, 1)
		run.Job.CreatedAt = time.Now().Add(-age)
		if err := m.HandleGrab(ctx, run); (err == nil) != waits {
			t.Fatalf("site gone, %v old: %v", age, err)
		}
	}
	m.Link = link
	run = grabRun(w, 5)
	run.Job.CreatedAt = time.Now().Add(-siteWaitMost - time.Hour)
	if err := m.HandleGrab(ctx, run); err == nil {
		t.Fatal("it still waits after a day")
	}
	if s := w.slot(t); s.State != mediafiles.SlotWanted || state() == "turned_down" || calls.Load() != 0 {
		t.Fatalf("after a day: slot %s, release %s", s.State, state())
	}
}

func TestMagnetNeedsNoCard(t *testing.T) {
	w, m := setup(t)
	w.exec(t, "UPDATE releases SET link_ref = ?", "magnet:?xt=urn:btih:"+hash)
	w.exec(t, `UPDATE sources SET format = 'site', extra = '{"site":"not-listed"}'`)
	m.Link = func(ctx context.Context, rel domain.Release) (string, error) {
		return sources.GrabLink(ctx, w.s, nil, rel)
	}
	m.SourceHeader = sources.FileHeaders(nil)
	if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); err != nil || len(w.fake.added) != 1 {
		t.Fatalf("%v, added %v", err, w.fake.added)
	}
}
