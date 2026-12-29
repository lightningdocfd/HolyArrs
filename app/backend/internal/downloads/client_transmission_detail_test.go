package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const transmissionDetailHash = "abcdefabcdefabcdefabcdefabcdefabcdefabcd"

// detailItem is one torrent as Transmission reports it: snake_case names from
// 4.1 on, the older mixed ones before.
func detailItem(modern bool, next int64) map[string]any {
	k := func(now, old string) string {
		if modern {
			return now
		}
		return old
	}
	tracker := func(tier int, announce string, state int, asked, ok, late bool, said string, next int64, seeds, leeches int) map[string]any {
		return map[string]any{"tier": tier, "announce": announce, k("announce_state", "announceState"): state, k("has_announced", "hasAnnounced"): asked,
			k("last_announce_succeeded", "lastAnnounceSucceeded"): ok, k("last_announce_timed_out", "lastAnnounceTimedOut"): late, k("last_announce_result", "lastAnnounceResult"): said,
			k("next_announce_time", "nextAnnounceTime"): next, k("seeder_count", "seederCount"): seeds, k("leecher_count", "leecherCount"): leeches}
	}
	return map[string]any{
		k("hash_string", "hashString"): transmissionDetailHash, "name": "Show.S01", "labels": []string{"holyarrs"},
		"files": []any{
			map[string]any{"name": "Show.S01/a.mkv", "length": 200, k("bytes_completed", "bytesCompleted"): 50},
			map[string]any{"name": "Show.S01/b.mkv", "length": 100, k("bytes_completed", "bytesCompleted"): 100},
			map[string]any{"name": "Show.S01/c.mkv", "length": 100, k("bytes_completed", "bytesCompleted"): 0},
			map[string]any{"name": "Show.S01/empty.txt", "length": 0, k("bytes_completed", "bytesCompleted"): 0},
		},
		k("file_stats", "fileStats"): []any{
			map[string]any{"wanted": true, "priority": 0},
			map[string]any{"wanted": true, "priority": 1},
			map[string]any{"wanted": false, "priority": 1},
			map[string]any{"wanted": true, "priority": -1},
		},
		"peers": []any{
			map[string]any{"address": "192.0.2.9", "port": 51413, k("client_name", "clientName"): "qBittorrent 5.1", "progress": 1, k("rate_to_client", "rateToClient"): 2048, k("rate_to_peer", "rateToPeer"): 0},
			map[string]any{"address": "2001:db8::1", "port": 6881, k("client_name", "clientName"): "", "progress": 0.5, k("rate_to_client", "rateToClient"): 0, k("rate_to_peer", "rateToPeer"): 512},
		},
		k("tracker_stats", "trackerStats"): []any{
			tracker(0, "https://one.example/announce?passkey=s3cretkey", 1, true, true, false, "Success", next, 12, 3),
			tracker(1, "udp://two.example:1337/announce", 1, true, false, true, "", next, -1, -1),
			tracker(2, "https://three.example/s3cretkey/announce", 1, true, false, false, "Unregistered torrent https://three.example/s3cretkey/announce", next, -1, -1),
			tracker(3, "udp://four.example:80/announce", 0, false, false, false, "", 0, -1, -1),
		},
	}
}

func TestTransmissionReadsFilesPeersAndTrackers(t *testing.T) {
	for name, modern := range map[string]bool{"legacy": false, "modern": true} {
		t.Run(name, func(t *testing.T) {
			c, f := newTransmissionHarness(t, modern)
			f.items[transmissionDetailHash] = detailItem(modern, time.Now().Add(10*time.Minute).Unix())
			e, ok := c.engine.(TorrentReader)
			if !ok {
				t.Fatal("Transmission does not offer its files, peers and trackers")
			}
			ctx := context.Background()

			files, err := e.TorrentFiles(ctx, strings.ToUpper(transmissionDetailHash))
			if err != nil {
				t.Fatal(err)
			}
			wantFiles := []TorrentFile{
				{Index: 0, Name: "Show.S01/a.mkv", Size: 200, Progress: 0.25, Priority: 1},
				{Index: 1, Name: "Show.S01/b.mkv", Size: 100, Progress: 1, Priority: 6},
				{Index: 2, Name: "Show.S01/c.mkv", Size: 100, Progress: 0, Priority: 0},
				{Index: 3, Name: "Show.S01/empty.txt", Size: 0, Progress: 1, Priority: -1},
			}
			if !reflect.DeepEqual(files, wantFiles) {
				t.Errorf("files %+v", files)
			}

			peers, err := e.Peers(ctx, transmissionDetailHash)
			if err != nil {
				t.Fatal(err)
			}
			wantPeers := []Peer{
				{Address: "192.0.2.9:51413", Client: "qBittorrent 5.1", Progress: 1, Speed: 2048},
				{Address: "[2001:db8::1]:6881", Progress: 0.5, UpSpeed: 512},
			}
			if !reflect.DeepEqual(peers, wantPeers) {
				t.Errorf("peers %+v", peers)
			}

			trackers, err := e.Trackers(ctx, transmissionDetailHash)
			if err != nil || len(trackers) != 4 {
				t.Fatalf("trackers %+v %v", trackers, err)
			}
			for i, w := range []struct{ url, status string }{
				{"https://one.example", "working"}, {"udp://two.example:1337", "unreachable"},
				{"https://three.example", "not_working"}, {"udp://four.example:80", "not_contacted"},
			} {
				got := trackers[i]
				if got.URL != w.url || got.Status != w.status || got.Tier != i {
					t.Errorf("tracker %d %+v", i, got)
				}
				if waits := got.NextCheck > 590 && got.NextCheck <= 600; waits != (i != 3) {
					t.Errorf("tracker %d asks again in %d seconds", i, got.NextCheck)
				}
			}
			if trackers[0].Seeds != 12 || trackers[0].Peers != 3 || trackers[0].Message != "" || trackers[1].Seeds != -1 || trackers[1].Peers != -1 {
				t.Errorf("counts %+v", trackers[:2])
			}
			if !strings.HasPrefix(trackers[2].Message, "Unregistered torrent") {
				t.Errorf("the tracker's own words are gone: %q", trackers[2].Message)
			}
			if b, _ := json.Marshal(trackers); strings.Contains(string(b), "s3cretkey") {
				t.Errorf("a passkey is shown: %s", b)
			}

			for _, id := range []string{strings.Repeat("0", 40), "all"} {
				if _, err := e.TorrentFiles(ctx, id); err == nil {
					t.Errorf("files of %q were read", id)
				}
			}
			if _, err := e.Peers(ctx, strings.Repeat("0", 40)); !errors.Is(err, ErrNotFound) {
				t.Errorf("an unknown torrent: %v", err)
			}
		})
	}
}

// Two trackers of one site in one tier are told apart, and the log keeps a
// line only when one of them says something new.
func TestTransmissionTrackersOfOneSite(t *testing.T) {
	c, f := newTransmissionHarness(t, true)
	stat := func(announce, said string) map[string]any {
		return map[string]any{"tier": 0, "announce": announce, "announce_state": 1, "has_announced": true, "last_announce_result": said, "seeder_count": -1, "leecher_count": -1}
	}
	first := stat("https://one.example/s3cretkey/announce", "Not registered")
	second := stat("https://one.example/other/announce", "Too many requests")
	f.items[transmissionDetailHash] = map[string]any{"hash_string": transmissionDetailHash, "labels": []string{"holyarrs"}, "tracker_stats": []any{first, second}}
	read := func() []Tracker {
		t.Helper()
		ts, err := c.engine.(TorrentReader).Trackers(context.Background(), transmissionDetailHash)
		if err != nil || len(ts) != 2 {
			t.Fatalf("trackers %+v %v", ts, err)
		}
		return ts
	}
	ts := read()
	if ts[0].Ref == "" || ts[0].Ref == ts[1].Ref || strings.Contains(ts[0].Ref, "s3cretkey") {
		t.Errorf("the two trackers cannot be told apart: %+v", ts)
	}
	_, seen := trackerLines(nil, ts)
	lines, seen := trackerLines(seen, read())
	if len(lines) != 0 {
		t.Errorf("nothing changed, but the log got %+v", lines)
	}
	second["last_announce_result"] = "Banned"
	if lines, _ = trackerLines(seen, read()); len(lines) != 1 || lines[0].Summary != "one.example: Banned" {
		t.Errorf("one tracker changed, but the log got %+v", lines)
	}
}

// The three tabs only read. Choosing files, as a season pack does, and
// steering a torrent are still not offered for Transmission.
func TestTransmissionOffersNoTorrentControls(t *testing.T) {
	var e Engine = &Transmission{}
	if _, ok := e.(TorrentController); ok {
		t.Error("Transmission offers torrent controls")
	}
	if _, ok := e.(TorrentInspector); ok {
		t.Error("Transmission offers to set file priorities")
	}
}

// route: GET /api/v1/downloads/{id}/files
// route: GET /api/v1/downloads/{id}/swarm
// route: GET /api/v1/downloaders/{id}/items/{hash}/files
// route: GET /api/v1/downloaders/{id}/items/{hash}/swarm
func TestTransmissionDetailTabs(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	f := &fakeTransmission{token: "<owned-session>", modern: true, items: map[string]map[string]any{transmissionDetailHash: detailItem(true, 0)}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.SetBasicAuth("task", "<transmission-test-password>") // the rig has no vault to keep a password in
		f.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	exec41(t, x.s, "UPDATE downloaders SET adapter = 'transmission', url = ?", srv.URL)
	exec41(t, x.s, "UPDATE downloads SET external_id = ?", transmissionDetailHash)
	var dlr int64
	if err := x.s.Read().QueryRow("SELECT id FROM downloaders").Scan(&dlr); err != nil {
		t.Fatal(err)
	}

	for _, base := range []string{"/api/v1/downloads/" + itoa(x.dlID), "/api/v1/downloaders/" + itoa(dlr) + "/items/" + transmissionDetailHash} {
		var files struct {
			Files []TorrentFile `json:"files"`
		}
		_ = json.Unmarshal(do(t, "GET", x.srv.URL+base+"/files", "", 200), &files)
		if len(files.Files) != 4 {
			t.Errorf("%s files %+v", base, files)
		}
		var swarm struct {
			Trackers []Tracker `json:"trackers"`
			Peers    []Peer    `json:"peers"`
		}
		_ = json.Unmarshal(do(t, "GET", x.srv.URL+base+"/swarm", "", 200), &swarm)
		if len(swarm.Trackers) != 4 || len(swarm.Peers) != 2 {
			t.Errorf("%s swarm %+v", base, swarm)
		}
		do(t, "PUT", x.srv.URL+base+"/files", `{"indexes":[0],"priority":0}`, 409)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if slices.Contains(f.requestedFields, "labels") {
		t.Error("a tab read more than it shows")
	}
}
