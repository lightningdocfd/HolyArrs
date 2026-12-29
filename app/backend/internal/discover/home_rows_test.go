package discover

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// homeFixture adds Library titles for the Home row tests, one write each.
type homeFixture struct {
	t *testing.T
	s *database.Store
}

func (f homeFixture) write(fn func(ins func(table string, v any))) {
	f.t.Helper()
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		var failed error
		fn(func(table string, v any) {
			if failed == nil {
				_, failed = database.Insert(tx, table, v, domain.System)
			}
		})
		return failed
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

// title adds a title and its main version.
func (f homeFixture) title(kind, name string) (mediafiles.Title, mediafiles.Version) {
	src := map[string]string{"movie": "tmdb", "show": "tvmaze", "artist": "musicbrainz"}[kind]
	t := mediafiles.Title{Kind: kind, Name: name, SortName: name, MetadataSource: src, WhyAdded: "by_hand", State: "active", NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Status: "released"}
	var v mediafiles.Version
	f.write(func(ins func(string, any)) {
		ins("titles", &t)
		v = mediafiles.Version{TitleID: t.ID, Label: "Main", IsMain: true, LibraryFolderID: 1, PickRulesID: 1, FolderName: name}
		ins("versions", &v)
	})
	// Made long ago, so a show is not "New show".
	f.exec(`UPDATE titles SET created_at = ? WHERE id = ?`, database.FormatTime(time.Now().AddDate(-1, 0, 0)), t.ID)
	return t, v
}

func (f homeFixture) part(t mediafiles.Title, kind string, n *int, name string) int64 {
	p := mediafiles.Part{TitleID: t.ID, Kind: kind, Number: n, Name: name, KeepUpToDate: true, Included: true}
	f.write(func(ins func(string, any)) { ins("parts", &p) })
	return p.ID
}

// item adds one item with its main-copy slot; added set gives it a file that came in then.
func (f homeFixture) item(it mediafiles.Item, v mediafiles.Version, added *time.Time, state string) mediafiles.Slot {
	var slot mediafiles.Slot
	f.write(func(ins func(string, any)) {
		ins("items", &it)
		slot = mediafiles.Slot{ItemID: it.ID, VersionID: v.ID, State: mediafiles.SlotState(state)}
		if added != nil {
			file := mediafiles.File{VersionID: v.ID, RelativePath: fmt.Sprintf("f%d.mkv", it.ID), AddedAt: *added, Origin: "imported", PlacedBy: "move", Role: "main", State: "present"}
			ins("files", &file)
			slot.FileID = &file.ID
		}
		ins("slots", &slot)
	})
	return slot
}

// exec runs one change, outside any other write.
func (f homeFixture) exec(q string, args ...any) {
	f.t.Helper()
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
		f.t.Fatal(err)
	}
}

func homeNum(n int) *int { return &n }

func homeCardOf(cards []HomeCard, id int64) *HomeCard {
	for i := range cards {
		if cards[i].TitleID == id {
			return &cards[i]
		}
	}
	return nil
}

// Just arrived counts only files from the last two weeks: an old season
// with one new episode elsewhere names the season that is new, a season
// with one new file among old ones says one new episode, and titles with
// nothing new stay on the row with a plain line.
func TestHomeArrivalsCountsOnlyNewFiles(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	f := homeFixture{t, s}
	now := time.Now()
	old, fresh := now.AddDate(0, 0, -90), now.Add(-time.Hour)
	aired := now.AddDate(0, 0, -100)

	// Season 5 all came in three months ago; today one Season 1 episode arrived.
	a, av := f.title("show", "Old Five")
	a1, a5 := f.part(a, "season", homeNum(1), "Season 1"), f.part(a, "season", homeNum(5), "Season 5")
	for e := 1; e <= 10; e++ {
		f.item(mediafiles.Item{TitleID: a.ID, PartID: &a5, Kind: "episode", AirDate: &aired, Numbers: mediafiles.Numbers{Season: homeNum(5), Episode: homeNum(e)}}, av, &old, "in_library")
	}
	f.item(mediafiles.Item{TitleID: a.ID, PartID: &a1, Kind: "episode", AirDate: &aired, Numbers: mediafiles.Numbers{Season: homeNum(1), Episode: homeNum(3)}}, av, &fresh, "in_library")

	// Nine episodes from a month ago and one from today, same season.
	b, bv := f.title("show", "One New")
	b5 := f.part(b, "season", homeNum(5), "Season 5")
	month := now.AddDate(0, 0, -30)
	for e := 1; e <= 10; e++ {
		at := &month
		if e == 10 {
			at = &fresh
		}
		f.item(mediafiles.Item{TitleID: b.ID, PartID: &b5, Kind: "episode", AirDate: &aired, Numbers: mediafiles.Numbers{Season: homeNum(5), Episode: homeNum(e)}}, bv, at, "in_library")
	}

	// Nothing new: a show, an artist with old albums, a movie.
	c, cv := f.title("show", "Quiet Show")
	c1 := f.part(c, "season", homeNum(1), "Season 1")
	f.item(mediafiles.Item{TitleID: c.ID, PartID: &c1, Kind: "episode", AirDate: &aired}, cv, &old, "in_library")
	ar, arv := f.title("artist", "Old Band")
	for _, name := range []string{"First", "Second"} {
		al := f.part(ar, "album", nil, name)
		f.item(mediafiles.Item{TitleID: ar.ID, PartID: &al, Kind: "track"}, arv, &old, "in_library")
	}
	m, mv := f.title("movie", "Old Movie")
	f.item(mediafiles.Item{TitleID: m.ID, Kind: "movie"}, mv, &old, "in_library")

	// One new album, one old one.
	nb, nbv := f.title("artist", "New Band")
	oldAlbum, newAlbum := f.part(nb, "album", nil, "Back Catalog"), f.part(nb, "album", nil, "Fresh Record")
	f.item(mediafiles.Item{TitleID: nb.ID, PartID: &oldAlbum, Kind: "track"}, nbv, &old, "in_library")
	f.item(mediafiles.Item{TitleID: nb.ID, PartID: &newAlbum, Kind: "track"}, nbv, &fresh, "in_library")

	cards, err := homeArrivals(context.Background(), s.Read(), "t.state != 'removed'", nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 6 {
		t.Fatalf("every title stays on the row: %d cards", len(cards))
	}
	for _, w := range []struct {
		id         int64
		line, href string
	}{
		{a.ID, "S1 · 1 new episode", fmt.Sprintf("/library/%d?season=1", a.ID)},
		{b.ID, "S5 · 1 new episode", fmt.Sprintf("/library/%d?season=5", b.ID)},
		{c.ID, "Show", fmt.Sprintf("/library/%d", c.ID)},
		{ar.ID, "Music", fmt.Sprintf("/library/%d", ar.ID)},
		{m.ID, "Movie", fmt.Sprintf("/library/%d", m.ID)},
		{nb.ID, "Fresh Record", fmt.Sprintf("/library/%d", nb.ID)},
	} {
		got := homeCardOf(cards, w.id)
		if got == nil || got.Line != w.line || got.Href != w.href {
			t.Errorf("title %d: %+v, want line %q href %q", w.id, got, w.line, w.href)
		}
	}
	if got := homeCardOf(cards, nb.ID); got == nil || len(got.Albums) != 1 {
		t.Errorf("only the new album is listed: %+v", got)
	}
	if got := homeCardOf(cards, ar.ID); got == nil || len(got.Albums) != 0 {
		t.Errorf("no album is new: %+v", got)
	}
}

// A better copy of an episode or movie you already had is not new on Just
// arrived: it keeps the time its first copy came in, also once the copy is
// itself older than two weeks. The same holds for one downloaded again after
// its file was deleted, which leaves a gone file like a replace by hand.
func TestHomeArrivalsBetterCopyIsNotNew(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	f := homeFixture{t, s}
	now := time.Now()
	old, fresh, days := now.AddDate(0, 0, -90), now.Add(-time.Hour), now.AddDate(0, 0, -3)
	aired := now.AddDate(0, 0, -100)
	// older adds the copy a better one replaced, still naming its Slot: an
	// upgrade marks it replaced, a replace by hand gone.
	older := func(v mediafiles.Version, sl mediafiles.Slot, name, state string) {
		f.write(func(ins func(string, any)) {
			ins("files", &mediafiles.File{SlotIDs: []int64{sl.ID}, VersionID: v.ID, RelativePath: name, AddedAt: old,
				Origin: "imported", PlacedBy: "move", Role: "main", State: state})
		})
	}
	replaced := func(v mediafiles.Version, sl mediafiles.Slot, name string) { older(v, sl, name, "replaced") }

	up, upv := f.title("movie", "Upgraded Movie")
	replaced(upv, f.item(mediafiles.Item{TitleID: up.ID, Kind: "movie"}, upv, &fresh, "in_library"), "up-old.mkv")

	byHand, byHandv := f.title("movie", "Replaced By Hand")
	older(byHandv, f.item(mediafiles.Item{TitleID: byHand.ID, Kind: "movie"}, byHandv, &fresh, "in_library"), "hand-old.mkv", "gone")

	band, bandv := f.title("artist", "Upgraded Band")
	album := f.part(band, "album", nil, "Lossless Now")
	replaced(bandv, f.item(mediafiles.Item{TitleID: band.ID, PartID: &album, Kind: "track"}, bandv, &fresh, "in_library"), "track-old.mp3")

	// Upgraded 20 days ago, first had 90 days ago: behind a first copy from 30.
	aged, agedv := f.title("movie", "Aged Upgrade")
	twenty, thirty := now.AddDate(0, 0, -20), now.AddDate(0, 0, -30)
	replaced(agedv, f.item(mediafiles.Item{TitleID: aged.ID, Kind: "movie"}, agedv, &twenty, "in_library"), "aged-old.mkv")
	month, monthv := f.title("movie", "Month Old")
	f.item(mediafiles.Item{TitleID: month.ID, Kind: "movie"}, monthv, &thirty, "in_library")

	// Only main files count: an older subtitle naming the Slot does not.
	subbed, subbedv := f.title("movie", "Old Subtitle")
	ss := f.item(mediafiles.Item{TitleID: subbed.ID, Kind: "movie"}, subbedv, &days, "in_library")
	f.write(func(ins func(string, any)) {
		ins("files", &mediafiles.File{SlotIDs: []int64{ss.ID}, VersionID: subbedv.ID, RelativePath: "old.srt", AddedAt: old,
			Origin: "imported", PlacedBy: "move", Role: "subtitle", State: "gone"})
	})

	// A deleted Slot's id given out again: an older copy that named it, in
	// another Version or written before the new Slot existed, is not its.
	across, acrossv := f.title("movie", "Reused Elsewhere")
	as := f.item(mediafiles.Item{TitleID: across.ID, Kind: "movie"}, acrossv, &days, "in_library")
	same, samev := f.title("movie", "Reused Here")
	sameSlot := f.item(mediafiles.Item{TitleID: same.ID, Kind: "movie"}, samev, &days, "in_library")
	older(upv, as, "elsewhere-old.mkv", "gone")
	older(samev, sameSlot, "here-old.mkv", "gone")
	f.exec("UPDATE files SET updated_at = ? WHERE relative_path = 'here-old.mkv'", database.FormatTime(old))

	first, firstv := f.title("movie", "First Copy")
	f.item(mediafiles.Item{TitleID: first.ID, Kind: "movie"}, firstv, &days, "in_library")

	// A first 4K copy of a movie you had in the main Version.
	k, kv := f.title("movie", "Four K")
	ks := f.item(mediafiles.Item{TitleID: k.ID, Kind: "movie"}, kv, &old, "in_library")
	f.write(func(ins func(string, any)) {
		fourK := mediafiles.Version{TitleID: k.ID, Label: "4K", LibraryFolderID: 1, PickRulesID: 1, FolderName: "Four K 4K"}
		ins("versions", &fourK)
		file := mediafiles.File{VersionID: fourK.ID, RelativePath: "k4.mkv", AddedAt: fresh, Origin: "imported", PlacedBy: "move", Role: "main", State: "present"}
		ins("files", &file)
		ins("slots", &mediafiles.Slot{ItemID: ks.ItemID, VersionID: fourK.ID, State: "in_library", FileID: &file.ID})
	})

	// Episode 1 got a better copy, episode 2 its first one.
	sh, shv := f.title("show", "Mixed Show")
	s1 := f.part(sh, "season", homeNum(1), "Season 1")
	e1 := f.item(mediafiles.Item{TitleID: sh.ID, PartID: &s1, Kind: "episode", AirDate: &aired, Numbers: mediafiles.Numbers{Season: homeNum(1), Episode: homeNum(1)}}, shv, &fresh, "in_library")
	replaced(shv, e1, "mixed-e1-old.mkv")
	f.item(mediafiles.Item{TitleID: sh.ID, PartID: &s1, Kind: "episode", AirDate: &aired, Numbers: mediafiles.Numbers{Season: homeNum(1), Episode: homeNum(2)}}, shv, &fresh, "in_library")

	only, onlyv := f.title("show", "Only Upgrades")
	o1 := f.part(only, "season", homeNum(1), "Season 1")
	oe := f.item(mediafiles.Item{TitleID: only.ID, PartID: &o1, Kind: "episode", AirDate: &aired, Numbers: mediafiles.Numbers{Season: homeNum(1), Episode: homeNum(1)}}, onlyv, &fresh, "in_library")
	replaced(onlyv, oe, "only-e1-old.mkv")

	cards, err := homeArrivals(context.Background(), s.Read(), "t.state != 'removed'", nil, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []struct {
		id   int64
		line string
	}{
		{up.ID, "Movie"},
		{byHand.ID, "Movie"},
		{band.ID, "Music"},
		{first.ID, "New movie"},
		{subbed.ID, "New movie"},
		{across.ID, "New movie"},
		{same.ID, "New movie"},
		{k.ID, "Movie"},
		{sh.ID, "S1 · 1 new episode"},
		{only.ID, "Show"},
	} {
		if got := homeCardOf(cards, w.id); got == nil || got.Line != w.line {
			t.Errorf("title %d: %+v, want line %q", w.id, got, w.line)
		}
	}
	at := map[int64]int{}
	for i, c := range cards {
		at[c.TitleID] = i
	}
	if at[first.ID] > at[up.ID] || at[first.ID] > at[k.ID] {
		t.Errorf("better copies from today come before a first copy from 3 days ago: %v", at)
	}
	if at[month.ID] > at[aged.ID] {
		t.Errorf("a better copy from 20 days ago comes before a first copy from 30 days ago: %v", at)
	}
}

// A wave of better copies larger than one read (homeArrivalsLimit) does not
// push a first copy from before it off Just arrived, also when the upgraded
// shows are themselves from the last two weeks and would fill the row.
func TestHomeArrivalsUpgradeWaveKeepsFirstCopies(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		shows int
		had   int // days since the shows first arrived
		line  string
	}{{"one old show", 1, 90, "Show"}, {"a row of recent shows", homeCardsMax, 10, "Season 1 added"}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := homeStore(t)
			f := homeFixture{t, s}
			now := time.Now()
			fresh, days, had := now.Add(-time.Hour), now.AddDate(0, 0, -3), now.AddDate(0, 0, -c.had)
			for n := range c.shows {
				show, v := f.title("show", fmt.Sprintf("Upgraded Show %d", n))
				season := f.part(show, "season", homeNum(1), "Season 1")
				f.item(mediafiles.Item{TitleID: show.ID, PartID: &season, Kind: "episode", Numbers: mediafiles.Numbers{Season: homeNum(1), Episode: homeNum(1)}}, v, &fresh, "in_library")
			}
			f.exec(`WITH RECURSIVE n(x) AS (SELECT 2 UNION ALL SELECT x + 1 FROM n WHERE x < ?)
				INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, part_id, kind, numbers)
				SELECT i.created_at, i.created_by, i.updated_at, i.updated_by, i.title_id, i.part_id, i.kind, json_object('season', 1, 'episode', x)
				FROM items i, n`, (2*homeArrivalsLimit+100)/c.shows)
			f.exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, added_at, origin, placed_by, role, state)
				SELECT i.created_at, i.created_by, i.updated_at, i.updated_by, '[]', v.id, 'new-' || i.id, ?, 'imported', 'move', 'main', 'present'
				FROM items i JOIN versions v ON v.title_id = i.title_id WHERE i.id NOT IN (SELECT item_id FROM slots)`, database.FormatTime(fresh))
			f.exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state, file_id)
				SELECT i.created_at, i.created_by, i.updated_at, i.updated_by, i.id, f.version_id, 'in_library', f.id
				FROM items i JOIN files f ON f.relative_path = 'new-' || i.id`)
			f.exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, added_at, origin, placed_by, role, state)
				SELECT created_at, created_by, updated_at, updated_by, json_array(id), version_id, 'old-' || id, ?, 'imported', 'move', 'main', 'replaced'
				FROM slots`, database.FormatTime(had))
			first, fv := f.title("movie", "First Copy")
			f.item(mediafiles.Item{TitleID: first.ID, Kind: "movie"}, fv, &days, "in_library")

			cards, err := homeArrivals(context.Background(), s.Read(), "t.state != 'removed'", nil, now)
			if err != nil {
				t.Fatal(err)
			}
			if len(cards) < 2 || cards[0].TitleID != first.ID || cards[0].Line != "New movie" || cards[1].Line != c.line {
				t.Errorf("%d cards, want the first copy and then an upgraded show (%q): %+v", len(cards), c.line, cards)
			}
		})
	}
}

// Coming soon and New season show the day an episode really airs. A
// day-only episode is stored as the next midnight UTC and must not read one
// day late; a timed one is shown on the server's local day. A movie already
// in the Library is not coming soon because of a later disc date.
func TestHomeSoonDays(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	f := homeFixture{t, s}
	zone := time.FixedZone("east-us", -5*3600)
	now := time.Now().In(zone)
	midnight := func(days int) time.Time {
		d := now.UTC().AddDate(0, 0, days)
		return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	}

	// A day-only episode in a week: stored as the start of its day.
	day := midnight(7)
	dayStart := day
	dayText := day.Format("2006-01-02")
	u, uv := f.title("show", "Day Only")
	u2 := f.part(u, "season", homeNum(2), "Season 2")
	f.item(mediafiles.Item{TitleID: u.ID, PartID: &u2, Kind: "episode", AirDate: &dayStart, AirDay: &dayText, Numbers: mediafiles.Numbers{Season: homeNum(2), Episode: homeNum(1)}}, uv, nil, "not_out_yet")

	// A timed episode at 02:00 UTC is 21:00 the evening before here.
	timedAt := midnight(9).Add(2 * time.Hour)
	tm, tv := f.title("show", "Prime Time")
	t1 := f.part(tm, "season", homeNum(1), "Season 1")
	f.item(mediafiles.Item{TitleID: tm.ID, PartID: &t1, Kind: "episode", AirDate: &timedAt, AirTimed: true, Numbers: mediafiles.Numbers{Season: homeNum(1), Episode: homeNum(4)}}, tv, nil, "not_out_yet")

	// Two movies with a disc date in ten days: one already on disk.
	disc := midnight(10)
	have, hv := f.title("movie", "Have It")
	f.item(mediafiles.Item{TitleID: have.ID, Kind: "movie"}, hv, &now, "in_library")
	want, wv := f.title("movie", "Want It")
	f.item(mediafiles.Item{TitleID: want.ID, Kind: "movie"}, wv, nil, "wanted")
	for _, id := range []int64{have.ID, want.ID} {
		f.exec(`UPDATE titles SET physical_date = ? WHERE id = ?`, database.FormatTime(disc), id)
	}

	ctx := context.Background()
	soon, err := homeComingSoon(ctx, s.Read(), "t.state != 'removed'", nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if c := homeCardOf(soon, u.ID); c == nil || c.Line != "S2E1 · "+day.Format("Jan 2") || c.At != dayText {
		t.Errorf("day-only episode: %+v, want %s", c, day.Format("Jan 2"))
	}
	local := timedAt.In(zone)
	if c := homeCardOf(soon, tm.ID); c == nil || c.Line != "S1E4 · "+local.Format("Jan 2") || c.At[:10] != local.Format("2006-01-02") {
		t.Errorf("timed episode: %+v, want %s", c, local.Format("Jan 2"))
	}
	if c := homeCardOf(soon, have.ID); c != nil {
		t.Errorf("a movie in the Library is not coming soon: %+v", c)
	}
	if c := homeCardOf(soon, want.ID); c == nil || c.Line != "Out "+disc.Format("Jan 2") {
		t.Errorf("a movie without a copy is coming soon: %+v", c)
	}

	seasons, err := homeNewSeasons(ctx, s.Read(), "t.state != 'removed'", nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if c := homeCardOf(seasons, u.ID); c == nil || c.Line != "Season 2 · "+day.Format("Jan 2") || c.At != dayText {
		t.Errorf("new season: %+v, want %s", c, day.Format("Jan 2"))
	}
}

func TestHomeAirDay(t *testing.T) {
	t.Parallel()
	zone := time.FixedZone("east-us", -5*3600)
	for _, c := range []struct {
		at       string
		timed    bool
		airDay   string
		day, at2 string
	}{
		{"2026-11-11T00:00:00.000000000Z", false, "2026-11-10", "2026-11-10", "2026-11-10"},
		{"2026-11-10T00:00:00.000000000Z", false, "", "2026-11-10", "2026-11-10"},
		{"2026-11-11T02:00:00.000000000Z", true, "2026-11-10", "2026-11-10", "2026-11-10T21:00:00-05:00"},
		{"2026-11-11T15:00:00.000000000Z", true, "", "2026-11-11", "2026-11-11T10:00:00-05:00"},
		{"odd", false, "", "odd", "odd"},
	} {
		if day, at := homeAirDay(c.at, c.timed, c.airDay, zone); day != c.day || at != c.at2 {
			t.Errorf("%+v: %q %q", c, day, at)
		}
	}
	if got := homeDayLabel("2026-11-10"); got != "Nov 10" {
		t.Errorf("label %q", got)
	}
}

// Your asks tells a stuck or paused download apart from one waiting to start.
func TestHomeAskProgressStates(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	f := homeFixture{t, s}
	f.exec(`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES (1, 't', '{}', 't', '{}', 'member', 'member', 'x')`)
	states := map[string]float64{"downloading": 0.5, "stalled": 0.7, "paused": 0.3, "queued": 0}
	ids := map[string]int64{}
	for state, progress := range states {
		m, v := f.title("movie", "Asked "+state)
		slot := f.item(mediafiles.Item{TitleID: m.ID, Kind: "movie"}, v, nil, "downloading")
		ids[state] = m.ID
		var did int64
		f.write(func(ins func(string, any)) {
			dr := domain.Downloader{Adapter: "sabnzbd", Name: "Lab " + state, Protocol: "usenet", URL: "http://lab.invalid", PathMap: []domain.PathMap{}, AfterImport: "leave", State: "ok"}
			ins("downloaders", &dr)
			d := domain.Download{DownloaderID: dr.ID, ExternalID: "lab-" + state, SlotIDs: []int64{slot.ID}, Progress: progress, State: state, FilesSeen: []domain.SeenFile{}, StartedBy: domain.System}
			ins("downloads", &d)
			ask := domain.Ask{Kind: "movie", TMDBID: fmt.Sprint(m.ID), Name: m.Name, State: "approved", TitleID: &m.ID, AskedBy: 1, AskedAt: time.Now(), SourceIDs: map[string]string{}}
			ins("asks", &ask)
			did = d.ID
		})
		f.exec(`UPDATE slots SET active_download_id = ? WHERE id = ?`, did, slot.ID)
	}
	got, err := homeAskProgress(context.Background(), s.Read(), 1)
	if err != nil {
		t.Fatal(err)
	}
	for state, progress := range states {
		p, ok := got[fmt.Sprint(ids[state])]
		if !ok || p.State != state || p.Progress != progress {
			t.Errorf("%s: %+v (listed %v)", state, p, ok)
		}
	}
}
