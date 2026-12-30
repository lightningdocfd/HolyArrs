package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// twoShows is the show searched and another of the same name whose season 1
// has the episode names given, all searched for by hand.
func twoShows(t *testing.T, ours, theirs [3]string) (showFix, *Searcher, showSet) {
	t.Helper()
	f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
	addNamesake(t, f, "Copper Valley", 2001)
	const other = "(SELECT id FROM titles WHERE name = 'Copper Valley' AND year = 2001)"
	for i := range 3 {
		n := string(rune('1' + i))
		if theirs[i] != "" {
			exec(t, f.fixture, `INSERT INTO items (title_id, kind, numbers, name, source_ids, created_at, created_by, updated_at, updated_by)
				SELECT `+other+`, 'episode', numbers, ?, '{}', created_at, created_by, updated_at, updated_by FROM items WHERE id = ?`, theirs[i], f.items["S01E0"+n])
		}
		exec(t, f.fixture, "UPDATE items SET name = ? WHERE id = ?", ours[i], f.items["S01E0"+n])
	}
	sr := &Searcher{Store: f.s}
	set, err := sr.loadShow(context.Background(), mustTitle(t, f), mustVersion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range f.slots {
		set.target[id] = true
	}
	return f, sr, set
}

// doubtOf judges one release and gives the reason it may be another show's.
func doubtOf(t *testing.T, sr *Searcher, set showSet, it found) string {
	t.Helper()
	it.item.Size, it.item.Protocol, it.item.Seeders = 1200<<20, "torrent", ptr(50)
	_, vs, err := sr.judgeShow(context.Background(), set, []found{it}, true, false, sr.showRules(context.Background()))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range vs[0].Reasons {
		if r.Effect == "fail" && (r.Rule == "namesake" || r.Rule == unreadRule || r.Rule == sourceIDRule) {
			return r.Detail
		}
	}
	return ""
}

// The episode's name tells two shows of one name apart, also against the
// Source's id; where it can't be sure the release waits.
func TestEpisodeNameTellsNamesakesApart(t *testing.T) {
	ours := [3]string{"The Handsome Swordsman of Legend", "Hope for Tomorrow Morning", "For the Title of Strongest: A New Conflict"}
	theirs := [3]string{"Prologue to a Long Road", "On the East Sea Road", "Something Else Entirely"}
	const s, end = "Copper.Valley.", ".1080p.WEB-DL.H.264-JOD"
	for _, c := range []struct {
		name   string
		theirs [3]string
		tvdb   int
		want   string // "" when it is taken
	}{
		{"S01E02.Hope.for.Tomorrow.Morning", theirs, 0, ""},
		{"S01E02.Hope.for.Tomorrow.Morning", theirs, 777, ""}, // name and number against a wrong id
		{"S01E02.On.the.East.Sea.Road", theirs, 0, "its episode name is that of S01E02 of Copper Valley (2001)"},
		{"S01E02.On.the.East.Sea.Road", theirs, 4242, "its episode name"}, // the id is wrong
		{"S01E02.For.the.Title.of.Strongest", theirs, 0, ""},              // numbered one lower
		{"S01E02.For.the.Title.of.Strongest", theirs, 777, "the Source's id for it is that of Copper Valley (2001)"},
		{"S01E02.For.the.Title.of.Strongest", [3]string{theirs[0], "", theirs[2]}, 0, "2 shows are called"},       // the other's list may be old
		{"S01E02.For.the.Title.of.Strongest", [3]string{theirs[0], "TBA", theirs[2]}, 0, "2 shows are called"},    // nor known yet
		{"S01E02.Hope.for.Tomorrow.Morning", [3]string{theirs[0], "アナ×デ×ワナ", theirs[2]}, 0, "2 shows are called"}, // can't be compared
		{"S01E02.Hope.for.Tomorrow.Morning", [3]string{theirs[0], ours[1], theirs[2]}, 0, "2 shows are called"},   // a remake
		{"S01E02.Hope.for.Tomorrow.Morning", [3]string{theirs[0], theirs[1], ours[1]}, 0, "2 shows are called"},   // the same name at another number
		{"S01E02.Hope.for.Tomorrow.Morning", [3]string{theirs[0], ours[1], theirs[2]}, 4242, ""},                  // the id settles it
		{"S01E02.Words.of.No.Episode", theirs, 0, "2 shows are called"},
		{"S01E02.v2", theirs, 0, "2 shows are called"},
		{"S01E02", theirs, 777, "the Source's id for it is that of Copper Valley (2001)"},
		{"S01", theirs, 0, "2 shows are called"},
	} {
		f, sr, set := twoShows(t, ours, c.theirs)
		exec(t, f.fixture, "UPDATE titles SET status = 'running' WHERE year = 2001") // its list may be old
		got := doubtOf(t, sr, set, found{item: Item{Title: s + c.name + end, TVDB: c.tvdb}})
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s with %q, id %d: %q, want %q", c.name, c.theirs[1], c.tvdb, got, c.want)
		}
	}
}

func TestOtherShowsID(t *testing.T) {
	names := [3]string{"One Morning in Copper Valley", "Two Mornings in Copper Valley", "Three Mornings in Copper Valley"}
	f, sr, set := twoShows(t, names, names)
	item := Item{Title: "Copper.Valley.S01E02.1080p.WEB-DL.H.264-JOD", TVDB: 777}
	why := doubtOf(t, sr, set, found{item: item})
	if !strings.Contains(why, "is that of Copper Valley (2001)") {
		t.Fatalf("the other show's id: %q", why)
	}
	// Judged again after a failed download it has no id; the reason was kept.
	rel := domain.Release{Name: item.Title, Verdict: map[string]any{"reasons": []any{map[string]any{"rule": sourceIDRule, "effect": "fail", "detail": why}}}}
	again := foundAgain(rel, domain.Source{})
	if got := doubtOf(t, sr, set, again); got != why {
		t.Errorf("judged again: %q", got)
	}
	// A show with no id of that kind may well be the one the id is of.
	set.ti.SourceIDs = map[string]string{}
	if got := doubtOf(t, sr, set, found{item: item}); !strings.Contains(got, "2 shows are called") {
		t.Errorf("no id of its own: %q", got)
	}

	// Only the id says this show, and the name is another show's own.
	addNamesake(t, f, "Copper Valley Reflection", 2001)
	refl := found{item: Item{Title: "Copper.Valley.Reflection.S01E01.1080p.AAC.2.0", TVDB: 4242}}
	set.ti.SourceIDs = map[string]string{"tvdb": "4242"}
	if got := doubtOf(t, sr, set, refl); !strings.Contains(got, "its name is that of Copper Valley Reflection (2001)") {
		t.Errorf("a wrong id over another show's name: %q", got)
	}
	refl.item.Title = "Kupfertal.S01E01.1080p.AAC.2.0"
	if got := doubtOf(t, sr, set, refl); got != "" {
		t.Errorf("a name of no show in the Library: %q", got)
	}
}

// With both shows wanted, a feed tells them apart by the Source's id.
func TestFeedTellsNamesakesByID(t *testing.T) {
	refs := []mediafiles.TitleRef{
		{ID: 1, Name: "Copper Valley", Year: 2015, Kind: "show", SourceIDs: map[string]string{"tvdb": "4242", "imdb": "tt0123"}},
		{ID: 2, Name: "Copper Valley", Year: 2001, Kind: "show", SourceIDs: map[string]string{"tvdb": "777"}},
		{ID: 3, Name: "Other Hills", Year: 2001, Kind: "show", SourceIDs: map[string]string{"tvdb": "888"}},
		{ID: 4, Name: "Twin Hills", Year: 2010, Kind: "show", SourceIDs: map[string]string{"tvdb": "998"}},
		{ID: 5, Name: "Twin Hills", Year: 2010, Kind: "show", SourceIDs: map[string]string{"tvdb": "999"}},
	}
	for _, c := range []struct {
		it   Item
		want int64
	}{
		{Item{Title: "Copper.Valley.S01E02.1080p.WEB-JOD"}, 0},
		{Item{Title: "Copper.Valley.S01E02.1080p.WEB-JOD", TVDB: 777}, 2},
		{Item{Title: "Copper.Valley.S01E02.1080p.WEB-JOD", IMDb: "123"}, 1},
		{Item{Title: "Copper.Valley.S01E02.1080p.WEB-JOD", TVDB: 888}, 0},
		{Item{Title: "Copper.Valley.2001.S01E02.1080p.WEB-JOD", TVDB: 4242}, 2},
		{Item{Title: "Twin.Hills.2010.S01E02.1080p.WEB-JOD", TVDB: 999}, 5},
		{Item{Title: "Twin.Hills.2010.S01E02.1080p.WEB-JOD"}, 0},
		{Item{Title: "Something.Else.S01E02.1080p.WEB-JOD", TVDB: 777}, 0},
	} {
		got := int64(0)
		if m := matchFeedItem(c.it, slices.Clone(refs), true, false); m.Title != nil {
			got = m.Title.ID
		}
		if got != c.want {
			t.Errorf("%s with ids %d %q: show %d, want %d", c.it.Title, c.it.TVDB, c.it.IMDb, got, c.want)
		}
	}
}

// The quick look before a feed check reads the id too, or the check never runs.
func TestFeedProbeTellsNamesakesByID(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(tvCaps))
			return
		}
		fmt.Fprintf(w, `<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel><item><title>Copper.Valley.S01E02.1080p.WEB-DL.H.264-JOD</title><guid>g1</guid><pubDate>%s</pubDate>
			<enclosure url="http://x.invalid/1" length="1258291200" type="application/x-bittorrent"/><torznab:attr name="tvdbid" value="4242"/><torznab:attr name="seeders" value="50"/></item></channel></rss>`, time.Now().Format(time.RFC1123Z))
	})
	f := seedShow(t, srv.URL+"/api", nil)
	addNamesake(t, f, "Copper Valley", 2001)
	const other = "(SELECT id FROM titles WHERE name = 'Copper Valley' AND year = 2001)"
	exec(t, f.fixture, "UPDATE titles SET keep_up_to_date = 1 WHERE id = "+other)
	exec(t, f.fixture, `INSERT INTO versions (title_id, label, pick_rules_id, library_folder_id, folder_name, keep_up_to_date, is_main, created_at, created_by, updated_at, updated_by)
		SELECT `+other+`, label, pick_rules_id, library_folder_id, 'CV2001', 1, 1, created_at, created_by, updated_at, updated_by FROM versions WHERE id = ?`, f.verID)
	exec(t, f.fixture, `INSERT INTO items (title_id, kind, numbers, name, source_ids, keep_up_to_date, created_at, created_by, updated_at, updated_by)
		SELECT `+other+`, 'episode', numbers, 'Another Name', '{}', 1, created_at, created_by, updated_at, updated_by FROM items WHERE id = ?`, f.items["S01E02"])
	exec(t, f.fixture, `INSERT INTO slots (item_id, version_id, state, created_at, created_by, updated_at, updated_by)
		SELECT i.id, v.id, 'wanted', i.created_at, i.created_by, i.updated_at, i.updated_by FROM items i JOIN versions v ON v.title_id = i.title_id WHERE i.title_id = `+other)
	sr := &Searcher{Store: f.s}
	if refs, _, err := sr.wantedTitleRefs(context.Background()); err != nil || len(refs) < 2 {
		t.Fatalf("both shows are not wanted: %d %v", len(refs), err)
	}
	if work, _, err := sr.ProbeFeed(context.Background(), time.Now()); err != nil || !work {
		t.Errorf("the probe saw no work: %v", err)
	}
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	if st := f.state(t, "S01E02"); st != mediafiles.SlotChosen {
		t.Errorf("the check left the episode %s", st)
	}
}

// "Copper.Valley.Rising.01" is as much the show "Copper Valley Rising" as the
// spellings with spaces are.
func TestNamesakeDottedSeasonName(t *testing.T) {
	f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
	addNamesake(t, f, "Copper Valley Rising", 2001)
	exec(t, f.fixture, "UPDATE parts SET name = 'Rising' WHERE id = ?", f.parts[2])
	sr := &Searcher{Store: f.s}
	set, err := sr.loadShow(context.Background(), mustTitle(t, f), mustVersion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range f.slots {
		set.target[id] = true
	}
	for _, name := range []string{"Copper.Valley.Rising.01", "Copper.Valley.Rising.-.01", "Copper Valley Rising - 01", "Copper.Valley.Rising.E01", "Copper.Valley.Rising.S02E01", "Copper.Valley.Rising"} {
		if got := doubtOf(t, sr, set, found{item: Item{Title: name + ".1080p.WEB-DL.H.264-JOD", TVDB: 777}}); got == "" {
			t.Errorf("%s: taken", name)
		}
	}
}

// What one release says about the other shows does not depend on the ones
// before it.
func TestNamesakesInAnyOrder(t *testing.T) {
	f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
	addNamesake(t, f, "Copper Valley (2001)", 2001)
	exec(t, f.fixture, "UPDATE titles SET year = NULL WHERE id = ?", f.titleID)
	sr := &Searcher{Store: f.s}
	set, err := sr.loadShow(context.Background(), mustTitle(t, f), mustVersion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	why := sr.namesakes(context.Background(), set.ref())
	for _, name := range []string{"Copper.Valley.2015.S01E02.1080p.WEB-JOD", "Copper.Valley.S01E02.1080p.WEB-JOD"} {
		got := why(found{item: Item{Title: name}}, releasename.Parse(name, releasename.Hints{Show: true}), false)
		if yearless := !strings.Contains(name, "2015"); (got.why != "") != yearless {
			t.Errorf("%s: %q", name, got.why)
		}
	}
}

// A show that is over can't have the later episodes; one still running may.
func TestNamesakeThatIsOver(t *testing.T) {
	names := [3]string{"One Morning in Copper Valley", "Two Mornings in Copper Valley", "Three Mornings in Copper Valley"}
	for status, waits := range map[string]bool{"ended": false, "running": true} {
		f, sr, set := twoShows(t, names, [3]string{"A Day Out", "", ""})
		exec(t, f.fixture, "UPDATE titles SET status = ? WHERE year = 2001", status)
		for name, want := range map[string]bool{"S01E01": true, "S01E03": waits, "S02E01": waits, "S01": true} {
			got := doubtOf(t, sr, set, found{item: Item{Title: "Copper.Valley." + name + ".1080p.WEB-DL.H.264-JOD"}})
			if (got != "") != want {
				t.Errorf("the other show %s, %s: %q", status, name, got)
			}
		}
	}
}

// A finished show with shorter seasons still has the episode of that number,
// however late that comes in the show searched.
func TestNamesakeWithShorterSeasons(t *testing.T) {
	names := [3]string{"One Morning in Copper Valley", "Two Mornings in Copper Valley", "Three Mornings in Copper Valley"}
	f, sr, set := twoShows(t, names, [3]string{"A Day Out", "", ""})
	exec(t, f.fixture, `INSERT INTO items (title_id, kind, numbers, name, source_ids, created_at, created_by, updated_at, updated_by)
		SELECT (SELECT id FROM titles WHERE year = 2001), 'episode', numbers, 'Another Day Out', '{}', created_at, created_by, updated_at, updated_by FROM items WHERE id = ?`, f.items["S02E01"])
	for name, waits := range map[string]bool{"S02E01": true, "S02": true, "S01E03": false} {
		if got := doubtOf(t, sr, set, found{item: Item{Title: "Copper.Valley." + name + ".1080p.WEB-DL.H.264-JOD"}}); (got != "") != waits {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// Two shows of one name and one year: the year settles nothing, the id and the
// episode's name do.
func TestNamesakeOfTheSameYear(t *testing.T) {
	ours := [3]string{"One Morning in Copper Valley", "Two Mornings in Copper Valley", "Three Mornings in Copper Valley"}
	f, sr, set := twoShows(t, ours, [3]string{"A Long Day Out", "Another Day Out Walking", "The Last Day Out"})
	exec(t, f.fixture, "UPDATE titles SET year = 2015 WHERE year = 2001")
	for name, waits := range map[string]bool{"Another.Day.Out.Walking": true, "Two.Mornings.in.Copper.Valley": false, "1080p": true} {
		if got := doubtOf(t, sr, set, found{item: Item{Title: "Copper.Valley.2015.S01E02." + name + ".WEB-DL.H.264-JOD"}}); (got != "") != waits {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := doubtOf(t, sr, set, found{item: Item{Title: "Copper.Valley.2015.S01E02.1080p.WEB-DL.H.264-JOD", TVDB: 777}}); got == "" {
		t.Error("the other show's id was not seen")
	}
}

// A finished show released with its double episodes split may go past its own
// count: the name that fits no episode of the show searched makes it wait.
func TestNamesakeWithSplitEpisodes(t *testing.T) {
	names := [3]string{"One Morning in Copper Valley", "Two Mornings in Copper Valley", "Three Mornings in Copper Valley"}
	_, sr, set := twoShows(t, names, [3]string{"A Long Day Out / Another Day", "The Lost Dog Returns / Copper Snow", ""})
	for name, waits := range map[string]bool{"The.Lost.Dog.Returns.1080p": true, "Three.Mornings.in.Copper.Valley.1080p": false, "1080p": false} {
		if got := doubtOf(t, sr, set, found{item: Item{Title: "Copper.Valley.S01E03." + name + ".WEB-DL.H.264-JOD"}}); (got != "") != waits {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// The other show's id counts too when the release goes by a name only the
// show searched has.
func TestOtherShowsIDUnderOwnName(t *testing.T) {
	f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
	addNamesake(t, f, "Copper Valley", 2001)
	exec(t, f.fixture, "UPDATE parts SET name = 'Rising' WHERE id = ?", f.parts[2])
	exec(t, f.fixture, `UPDATE titles SET aliases = '["Kupfertal"]' WHERE id = ?`, f.titleID)
	sr := &Searcher{Store: f.s}
	set, err := sr.loadShow(context.Background(), mustTitle(t, f), mustVersion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range f.slots {
		set.target[id] = true
	}
	for _, name := range []string{"[G] Copper Valley Rising - 01 [1080p]", "Kupfertal.S01E02.1080p.WEB-DL.H.264-JOD"} {
		for id, taken := range map[int]bool{777: false, 4242: true, 0: true, 999: true} {
			if got := doubtOf(t, sr, set, found{item: Item{Title: name, TVDB: id}}); (got == "") != taken {
				t.Errorf("%s with id %d: %q", name, id, got)
			}
		}
	}
}
