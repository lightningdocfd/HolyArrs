package mediaservers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

const demoMovieSession = `<Video type="movie" ratingKey="18" sessionKey="1" title="The Matrix" duration="60000" viewOffset="6000">
	<User id="1" title="Alex"/><Player title="TV" state="playing"/><Session id="s1"/>
	<Guid id="tmdb://603"/><Media><Part decision="directplay"/></Media>
</Video>`

const demoEpisodeSession = `<Video type="episode" ratingKey="19" sessionKey="2" title="The Signal" grandparentTitle="Deep Space" duration="54000">
	<User id="2" title="Alex"/><Player title="Tablet" state="playing"/><Session id="s2"/>
	<TranscodeSession videoDecision="transcode"/>
</Video>`

func readPlaybackForTest(t *testing.T, w *world, m domain.MediaServer, filter playbackFilter, now time.Time) playbackPage {
	t.Helper()
	view, err := readPlayback(t.Context(), w.s.Read(), m, filter, now)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestPlaybackPollsOnlyOptedInServers(t *testing.T) {
	w := newWorld(t)
	movie, _ := watchTitles(t, w)
	var requests atomic.Int32
	var unavailable atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("X-Plex-Token") != tok || r.Method != "GET" || r.URL.Path != "/status/sessions" {
			http.Error(rw, "wrong request", http.StatusUnauthorized)
			return
		}
		if unavailable.Load() {
			http.Error(rw, "Plex offline", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(rw, `<MediaContainer size="2">`+demoMovieSession+demoEpisodeSession+`</MediaContainer>`)
	}))
	defer srv.Close()
	input := Input{Name: "Plex", Kind: "plex", URL: srv.URL, Token: tok}
	ctx := t.Context()
	m, err := Add(ctx, w.s, w.v, input, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v}
	if err := l.PollPlayback(ctx); err != nil || requests.Load() != 0 {
		t.Fatalf("off made %d requests, err %v", requests.Load(), err)
	}
	on := true
	input.MonitorPlayback, input.Token = &on, ""
	m, err = Change(ctx, w.s, w.v, m.ID, input, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.PollPlayback(ctx); err != nil || requests.Load() != 1 {
		t.Fatalf("on made %d requests, err %v", requests.Load(), err)
	}
	view := readPlaybackForTest(t, w, m, playbackFilter{}, time.Now())
	if len(view.Active) != 2 || view.Plays != 0 || view.Stale || view.LastSeenAt == nil {
		t.Fatalf("wrong live view: %+v", view)
	}
	for _, play := range view.Active {
		switch play.Title {
		case "The Matrix":
			if play.TitleID == nil || *play.TitleID != movie || play.Method != "direct_play" || play.PositionMS != 6000 {
				t.Fatalf("movie did not map: %+v", play)
			}
		case "Deep Space · The Signal":
			if play.TitleID != nil || play.Method != "transcode" {
				t.Fatalf("unmatched episode: %+v", play)
			}
		default:
			t.Fatalf("unexpected play: %+v", play)
		}
	}
	unavailable.Store(true)
	if err := l.PollPlayback(ctx); err != nil {
		t.Fatal(err)
	}
	view = readPlaybackForTest(t, w, m, playbackFilter{}, time.Now())
	if !view.Stale || len(view.Active) != 2 || view.Plays != 0 {
		t.Fatalf("failed snapshot changed live streams: %+v", view)
	}
}

func TestPlaybackHistorySurvivesResumeAndRestart(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	on := true
	input := Input{Name: "Plex", Kind: "plex", URL: "http://localhost:32400", Token: tok, MonitorPlayback: &on}
	m, err := Add(ctx, w.s, w.v, input, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	state, err := playbackStateFor(ctx, w.s.Read(), m.ID)
	if err != nil {
		t.Fatal(err)
	}

	started := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	snapshot := func(n int, status string, seenBefore bool) {
		t.Helper()
		xml := `<MediaContainer size="0"/>`
		if status != "" {
			xml = `<MediaContainer size="1">` + strings.Replace(demoMovieSession, `state="playing"`, `state="`+status+`"`, 1) + `</MediaContainer>`
		}
		samples, err := parsePlayback([]byte(xml))
		if err != nil {
			t.Fatal(err)
		}
		at := started.Add(time.Duration(n) * time.Second)
		applied, err := savePlaybackSnapshot(ctx, w.s, m.ID, state.generation, samples, at, seenBefore)
		if err != nil || !applied {
			t.Fatalf("save snapshot: applied=%t err=%v", applied, err)
		}
	}
	snapshot(0, "playing", false)
	snapshot(5, "playing", true)
	snapshot(10, "paused", true)
	snapshot(15, "paused", true)
	snapshot(20, "playing", true)
	snapshot(25, "playing", true)
	snapshot(30, "playing", false)
	snapshot(35, "playing", true)
	snapshot(40, "", true)

	view := readPlaybackForTest(t, w, m, playbackFilter{account: "1", title: "matrix"}, started.Add(40*time.Second))
	if view.Plays != 1 || view.WatchMS != 15000 || len(view.History) != 1 || len(view.Active) != 0 || !view.History[0].Incomplete {
		t.Fatalf("resume or restart inflated or split the play: %+v", view)
	}
	if view.Viewers != 1 || len(view.Methods) != 1 || view.Methods[0] != (playbackMethod{Method: "direct_play", Plays: 1}) {
		t.Fatalf("wrong filtered history stats: %+v", view)
	}
	if got := readPlaybackForTest(t, w, m, playbackFilter{account: "2"}, started.Add(40*time.Second)); got.Plays != 0 {
		t.Fatalf("a different account got the play: %+v", got)
	}

	off := false
	input.MonitorPlayback, input.Token = &off, ""
	m, err = Change(ctx, w.s, w.v, m.ID, input, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	late := map[playbackKey]playbackSample{{Session: "late"}: {}}
	if applied, err := savePlaybackSnapshot(ctx, w.s, m.ID, state.generation, late, time.Now(), true); err != nil || applied {
		t.Fatalf("disabled source wrote an in-flight snapshot: applied=%t err=%v", applied, err)
	}
	view = readPlaybackForTest(t, w, m, playbackFilter{}, time.Now())
	if view.Enabled || view.Plays != 1 {
		t.Fatalf("turning off did not preserve history: %+v", view)
	}
	input.MonitorPlayback = &on
	m, err = Change(ctx, w.s, w.v, m.ID, input, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	sources, err := playbackServers(ctx, w.s.Read())
	if err != nil || len(sources) != 1 {
		t.Fatalf("monitored sources = %v, err = %v", sources, err)
	}

	mux := http.NewServeMux()
	(&Handlers{Store: w.s, Vault: w.v}).Routes(mux)
	owner := webserver.ContextWith(ctx, webserver.Caller{Role: webserver.RoleOwner, Via: "session"})
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequestWithContext(owner, "DELETE", fmt.Sprintf("/api/v1/media-servers/%d/playback", m.ID), nil))
	if res.Code != http.StatusNoContent {
		t.Fatalf("clear history = %d %s", res.Code, res.Body)
	}
	if applied, err := savePlaybackSnapshot(ctx, w.s, m.ID, sources[0].Generation, late, time.Now(), true); err != nil || applied {
		t.Fatalf("clear allowed an in-flight snapshot: applied=%t err=%v", applied, err)
	}
	view = readPlaybackForTest(t, w, m, playbackFilter{}, time.Now())
	if !view.Enabled || view.Plays != 0 || len(view.Active) != 0 || len(view.People) != 0 {
		t.Fatalf("clear did not erase playback data: %+v", view)
	}
}

func TestPlaybackRequiresOwnerSession(t *testing.T) {
	w := newWorld(t)
	h := Handlers{Store: w.s, Vault: w.v}
	m, err := Add(t.Context(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: "http://localhost:32400", Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	h.Routes(mux)
	path := "/api/v1/media-servers/" + strconv.FormatInt(m.ID, 10)
	for _, attempt := range []struct {
		method string
		suffix string
		body   string
	}{
		{"PUT", "/playback", `{"enabled":true}`},
		{"DELETE", "/playback", ""},
		{"PUT", "", `{"name":"Plex","monitor_playback":true}`},
	} {
		for _, caller := range []webserver.Caller{
			{Role: webserver.RoleMember, Via: "session"},
			{Role: webserver.RoleAdmin, Via: "session"},
			{Role: webserver.RoleOwner, Via: "api_key", Scopes: []string{webserver.ScopeAdmin}},
		} {
			ctx := webserver.ContextWith(context.Background(), caller)
			r := httptest.NewRequestWithContext(ctx, attempt.method, path+attempt.suffix, strings.NewReader(attempt.body))
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, r)
			if res.Code != http.StatusForbidden {
				t.Fatalf("%s as %s via %s got %d", attempt.method, caller.Role, caller.Via, res.Code)
			}
		}
	}
}

// Admins may read playback and the sources list; members and keys may not.
func TestPlaybackReadsAreForOwnerAndAdmin(t *testing.T) {
	w := newWorld(t)
	h := Handlers{Store: w.s, Vault: w.v}
	on := true
	m, err := Add(t.Context(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: "http://localhost:32400", Token: tok, MonitorPlayback: &on}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	h.Routes(mux)
	path := "/api/v1/media-servers/" + strconv.FormatInt(m.ID, 10) + "/playback"
	for _, p := range []string{path, "/api/v1/media-servers/playback-sources"} {
		for caller, want := range map[string]int{"member": 403, "admin": 200, "owner": 200, "key": 403} {
			c := webserver.Caller{Role: caller, Via: "session"}
			if caller == "key" {
				c = webserver.Caller{Role: webserver.RoleOwner, Via: "api_key", Scopes: []string{webserver.ScopeAdmin}}
			}
			ctx := webserver.ContextWith(context.Background(), c)
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, httptest.NewRequestWithContext(ctx, "GET", p, nil))
			if p == path && want == 200 && res.Code == 403 || p != path && res.Code != want {
				t.Fatalf("GET %s as %s got %d, want %d", p, caller, res.Code, want)
			}
			if p != path && want == 200 && (strings.Contains(res.Body.String(), "url") || !strings.Contains(res.Body.String(), `"name":"Plex"`)) {
				t.Fatalf("sources as %s should list the server by id, name and kind only: %s", caller, res.Body)
			}
		}
	}
}

// A session Plex does not identify is left out; the others still show.
func TestPlaybackSkipsAnUnidentifiedSession(t *testing.T) {
	plays, err := parsePlayback([]byte(`<MediaContainer size="2">
		<Video type="movie" ratingKey="1" title="A"><Player state="playing"/></Video>
		<Video type="movie" ratingKey="2" sessionKey="7" title="B"><User id="1"/><Player state="playing"/></Video>
	</MediaContainer>`))
	if err != nil || len(plays) != 1 {
		t.Fatalf("plays = %v, %v; want only the identified one", plays, err)
	}
}

// A session names the show only by its plex:// id; the show's own ids are
// read once from Plex, so the episode links to the Library show.
func TestPlaybackEpisodeLinksToItsLibraryShow(t *testing.T) {
	w := newWorld(t)
	_, show := watchTitles(t, w)
	var lookups atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/status/sessions":
			fmt.Fprint(rw, `<MediaContainer size="1"><Video type="episode" ratingKey="19" grandparentRatingKey="50" grandparentGuid="plex://show/abc" title="Good News" grandparentTitle="Severance">
				<User id="2" title="Alex"/><Player title="Tablet" state="playing"/><Session id="s2"/></Video></MediaContainer>`)
		case "/library/metadata/50":
			lookups.Add(1)
			fmt.Fprint(rw, `<MediaContainer size="1"><Directory type="show" ratingKey="50"><Guid id="tvdb://100"/></Directory></MediaContainer>`)
		default:
			http.NotFound(rw, r)
		}
	}))
	defer srv.Close()
	on := true
	m, err := Add(t.Context(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: srv.URL, Token: tok, AllowLocal: &on, MonitorPlayback: &on}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v}
	for range 2 {
		if err := l.PollPlayback(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	view := readPlaybackForTest(t, w, m, playbackFilter{}, time.Now())
	if len(view.Active) != 1 || view.Active[0].TitleID == nil || *view.Active[0].TitleID != show {
		t.Fatalf("episode did not link to its show: %+v", view.Active)
	}
	if lookups.Load() != 1 {
		t.Fatalf("show ids read %d times, want once", lookups.Load())
	}
}

// Stopping and picking the same movie up again soon, from where it stopped,
// is one play; starting it again from the top a day later is a new one.
func TestPlaybackResumeAfterStopIsOnePlay(t *testing.T) {
	w := newWorld(t)
	on := true
	m, err := Add(t.Context(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: "http://localhost:32400", Token: tok, MonitorPlayback: &on}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	state, err := playbackStateFor(t.Context(), w.s.Read(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	save := func(at time.Time, session, offset string) {
		t.Helper()
		xml := `<MediaContainer size="0"/>`
		if session != "" {
			xml = `<MediaContainer size="1">` + strings.NewReplacer(`<Session id="s1"/>`, `<Session id="`+session+`"/>`, `viewOffset="6000"`, `viewOffset="`+offset+`"`).Replace(demoMovieSession) + `</MediaContainer>`
		}
		samples, err := parsePlayback([]byte(xml))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := savePlaybackSnapshot(t.Context(), w.s, m.ID, state.generation, samples, at, true); err != nil {
			t.Fatal(err)
		}
	}
	save(start, "a", "6000")
	save(start.Add(5*time.Second), "a", "11000")
	save(start.Add(10*time.Second), "", "")
	save(start.Add(10*time.Minute), "b", "11000")
	save(start.Add(10*time.Minute+5*time.Second), "b", "16000")
	save(start.Add(10*time.Minute+10*time.Second), "", "")
	if v := readPlaybackForTest(t, w, m, playbackFilter{}, start.Add(11*time.Minute)); v.Plays != 1 || v.WatchMS != 10000 {
		t.Fatalf("resume split the play: plays=%d watch=%d", v.Plays, v.WatchMS)
	}
	save(start.Add(24*time.Hour), "c", "0")
	save(start.Add(24*time.Hour+5*time.Second), "", "")
	if v := readPlaybackForTest(t, w, m, playbackFilter{}, start.Add(25*time.Hour)); v.Plays != 2 {
		t.Fatalf("a new watch a day later joined the old play: plays=%d", v.Plays)
	}
}

// Plex names the library of each play; the page counts plays per library and
// can narrow the history to one. Servers that don't name it add nothing.
func TestPlaybackCountsPlaysPerLibrary(t *testing.T) {
	w := newWorld(t)
	on := true
	m, err := Add(t.Context(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: "http://localhost:32400", Token: tok, MonitorPlayback: &on}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	state, err := playbackStateFor(t.Context(), w.s.Read(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	save := func(at time.Time, xml string) {
		t.Helper()
		samples, err := parsePlayback([]byte(`<MediaContainer size="` + strconv.Itoa(strings.Count(xml, "<Video")) + `">` + xml + `</MediaContainer>`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := savePlaybackSnapshot(t.Context(), w.s, m.ID, state.generation, samples, at, true); err != nil {
			t.Fatal(err)
		}
	}
	movie := strings.Replace(demoMovieSession, `title="The Matrix"`, `title="The Matrix" librarySectionTitle="Movies"`, 1)
	episode := strings.Replace(demoEpisodeSession, `title="The Signal"`, `title="The Signal" librarySectionTitle="TV Shows"`, 1)
	save(start, movie+episode)
	save(start.Add(5*time.Second), movie+episode)
	save(start.Add(10*time.Second), "")
	save(start.Add(time.Hour), demoMovieSession) // no library named: counted nowhere
	save(start.Add(time.Hour+5*time.Second), "")
	view := readPlaybackForTest(t, w, m, playbackFilter{}, start.Add(2*time.Hour))
	names := map[string]int{}
	for _, l := range view.TopLibraries {
		names[l.Name] = l.Plays
	}
	if len(names) != 2 || names["Movies"] != 1 || names["TV Shows"] != 1 {
		t.Fatalf("libraries = %+v", view.TopLibraries)
	}
	if len(view.Libraries) != 2 || view.Libraries[0].Name != "Movies" || view.Libraries[1].Name != "TV Shows" {
		t.Fatalf("filter libraries = %+v", view.Libraries)
	}
	if view.Plays != 3 {
		t.Fatalf("plays = %d, want 3", view.Plays)
	}
	if one := readPlaybackForTest(t, w, m, playbackFilter{library: "Movies"}, start.Add(2*time.Hour)); one.Plays != 1 || len(one.History) != 1 || one.History[0].Library != "Movies" {
		t.Fatalf("library filter: plays=%d history=%+v", one.Plays, one.History)
	}
}

// The headline method agrees with the decisions details shows: a repackaged file
// whose tracks are both copied is a direct stream, from the TranscodeSession or,
// without one, from the streams.
func TestPlexPlaybackMethod(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		{name: "both tracks copied", want: "direct_stream", body: `<TranscodeSession videoDecision="copy" audioDecision="copy"/><Media><Part decision="transcode"/></Media>`},
		{name: "video re-encoded", want: "transcode", body: `<TranscodeSession videoDecision="transcode" audioDecision="copy"/><Media><Part decision="transcode"/></Media>`},
		{name: "audio re-encoded", want: "transcode", body: `<TranscodeSession videoDecision="Copy" audioDecision="Transcode"/><Media><Part decision="transcode"/></Media>`},
		{name: "streams copied, no TranscodeSession", want: "direct_stream", body: `<Media><Part decision="transcode"><Stream streamType="1" selected="1" decision="copy"/><Stream streamType="2" selected="1" decision="copy"/></Part></Media>`},
		{name: "video copied, no audio track", want: "direct_stream", body: `<TranscodeSession videoDecision="copy"/><Media><Part decision="transcode"/></Media>`},
		{name: "tracks marked directstream", want: "direct_stream", body: `<TranscodeSession videoDecision="directstream" audioDecision="directstream"/><Media><Part decision="transcode"/></Media>`},
		{name: "streams marked directplay", want: "direct_stream", body: `<Media><Part decision="transcode"><Stream streamType="1" selected="1" decision="directplay"/><Stream streamType="2" selected="1" decision="directplay"/></Part></Media>`},
		{name: "video copied, audio stream not selected", want: "transcode", body: `<Media><Part decision="transcode"><Stream streamType="1" selected="1" decision="copy"/><Stream streamType="2" decision="transcode"/></Part></Media>`},
		{name: "tracks copied, subtitles converted", want: "direct_stream", body: `<TranscodeSession videoDecision="copy" audioDecision="copy" subtitleDecision="transcode"/><Media><Part decision="transcode"/></Media>`},
		{name: "audio copied, video stream not selected", want: "transcode", body: `<Media><Part decision="transcode"><Stream streamType="1" decision="transcode"/><Stream streamType="2" selected="1" decision="copy"/></Part></Media>`},
		{name: "subtitles burned in", want: "transcode", body: `<TranscodeSession videoDecision="transcode" audioDecision="copy" subtitleDecision="burn"/><Media><Part decision="transcode"/></Media>`},
		{name: "no decisions", want: "transcode", body: `<Media><Part decision="transcode"/></Media>`},
		{name: "direct play", want: "direct_play", body: `<Media><Part decision="directplay"/></Media>`},
		{name: "streams direct played, no part decision", want: "direct_play", body: `<Media><Part><Stream streamType="1" selected="1" decision="directplay"/><Stream streamType="2" selected="1" decision="directplay"/></Part></Media>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			xml := `<MediaContainer size="1"><Video type="movie" ratingKey="18" sessionKey="1" title="The Matrix" duration="60000">` +
				`<User id="1" title="Alex"/><Player title="TV" state="playing"/><Session id="s1"/>` + tc.body + `</Video></MediaContainer>`
			got, err := parsePlayback([]byte(xml))
			if err != nil || len(got) != 1 {
				t.Fatalf("parsePlayback = %d sessions, %v", len(got), err)
			}
			for _, s := range got {
				if s.method != tc.want {
					t.Fatalf("method = %q, want %q (details %+v)", s.method, tc.want, s.details)
				}
			}
		})
	}
}
