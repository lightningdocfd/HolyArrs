package main

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
)

// Library stats and watch history are for people who manage the Library;
// the watch history switch is the owner's and starts off.
// route: GET /api/v1/library/stats
// route: GET /api/v1/library/stats/watched
// route: GET /api/v1/library/stats/watched/{server}/{account}/picture
// route: POST /api/v1/library/stats/check
// route: GET /api/v1/settings/watch-history
// route: PUT /api/v1/settings/watch-history
func TestLibraryStatsAndWatchHistoryOverHTTP(t *testing.T) {
	t.Parallel()
	r := newAskRig(t)
	var st mediafiles.LibraryStats
	if err := json.Unmarshal(r.owner.call("GET", "/api/v1/library/stats", "", 200), &st); err != nil || len(st.Kinds) == 0 {
		t.Fatalf("stats %+v %v", st, err)
	}
	const fileList = "/api/v1/library/stats?kind=movies&fact=resolution&bucket=unchecked"
	if b := r.owner.call("GET", fileList, "", 200); string(b) != `{"files":[]}`+"\n" {
		t.Fatalf("empty file list %s", b)
	}
	r.owner.call("GET", fileList+"&after=-1", "", 400)
	r.owner.call("GET", "/api/v1/library/stats?kind=music&fact=audio_channels&bucket=1.0", "", 200)
	r.owner.call("GET", "/api/v1/library/stats?kind=music&fact=audio_codec&bucket=No%20Such", "", 400)
	r.ana.call("GET", fileList, "", 403)
	const check = "/api/v1/library/stats/check"
	if b := r.owner.call("POST", check, `{"file_ids":[99999]}`, 200); string(b) != `{"files":[]}`+"\n" {
		t.Fatalf("check %s", b)
	}
	r.owner.call("POST", check, `{"file_ids":[]}`, 400)
	r.ana.call("POST", check, `{"file_ids":[1]}`, 403)
	r.ana.call("GET", "/api/v1/library/stats", "", 403)
	r.ana.call("GET", "/api/v1/library/stats/watched", "", 403)
	r.ana.call("GET", "/api/v1/library/stats/watched/1/1/picture", "", 403)
	r.owner.call("GET", "/api/v1/library/stats/watched/1/1/picture", "", 404)
	r.ana.call("GET", "/api/v1/settings/watch-history", "", 403)
	r.ana.call("PUT", "/api/v1/settings/watch-history", `{"enabled":true}`, 403)

	if b := r.owner.call("GET", "/api/v1/settings/watch-history", "", 200); string(b) != `{"enabled":false}`+"\n" {
		t.Fatalf("default %s", b)
	}
	r.owner.call("PUT", "/api/v1/settings/watch-history", `{}`, 400)
	r.owner.call("PUT", "/api/v1/settings/watch-history", `{"enabled":true}`, 200)
	var sum mediaservers.WatchedSummary
	if err := json.Unmarshal(r.owner.call("GET", "/api/v1/library/stats/watched", "", 200), &sum); err != nil || !sum.Enabled || sum.People == nil {
		t.Fatalf("watched %+v %v", sum, err)
	}
	r.owner.call("PUT", "/api/v1/settings/watch-history", `{"enabled":false}`, 200)
}

// Library Stats carries an ETag, so a revisit with an unchanged reply is a 304.
func TestLibraryStatsRevisitIsNotModified(t *testing.T) {
	t.Parallel()
	r := newAskRig(t)
	get := func(tag string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest("GET", r.owner.base+"/api/v1/library/stats", nil)
		if tag != "" {
			req.Header.Set("If-None-Match", tag)
		}
		resp, err := r.owner.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	first := get("")
	tag := first.Header.Get("ETag")
	if first.StatusCode != http.StatusOK || tag == "" {
		t.Fatalf("first read: %d, ETag %q", first.StatusCode, tag)
	}
	if again := get(tag); again.StatusCode != http.StatusNotModified {
		t.Fatalf("revisit: %d, want 304", again.StatusCode)
	}
}
