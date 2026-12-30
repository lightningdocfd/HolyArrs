package migrate

import (
	"context"
	"fmt"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// countedShow has two seasons whose episodes are named only "Episode N", and
// files whose numbers in the name are no episode here, so only the old app's
// list places them. The old app dates season 2's episodes 7 and 8 on late.
func countedShow(late string) (metadata.Show, []string, []TitleFile) {
	sh := metadata.Show{Source: "tmdb", Name: "Cunk on Earth", Year: 2022, IDs: map[string]string{"tmdb": "79063", "tvdb": cunkSonarr["tvdb"]},
		Seasons: []metadata.Season{{Number: 1}, {Number: 2}}}
	var files []string
	var old []TitleFile
	for _, e := range []struct {
		season, number int
		day, oldDay    string
	}{
		{1, 7, "2020-01-13", ""},
		{2, 6, "2021-03-01", "2021-03-01"},
		{2, 7, "2021-03-08", late},
		{2, 8, "2021-03-08", late},
	} {
		title := fmt.Sprintf("Episode %d", e.number)
		aired, _ := time.Parse(time.DateOnly, e.day)
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: e.season, Number: e.number, Name: title, AirDate: &aired, AirDay: e.day})
		if e.oldDay == "" {
			continue
		}
		name := fmt.Sprintf("Cunk on Earth - S02E%d - x WEBDL-1080p.mkv", e.number+10)
		files = append(files, "Season 02/"+name)
		old = append(old, TitleFile{Name: name, Quality: "WEBDL-1080p", Episodes: []OldEpisode{{Season: e.season, Number: e.number, AirDate: e.oldDay, Title: title}}})
	}
	return sh, files, old
}

// onOwnEpisode counts the files on the episode of season 2 their name ends in
// (S02E17 holds episode 7).
const onOwnEpisode = `SELECT count(*) FROM slots s JOIN items i ON i.id = s.item_id JOIN files f ON f.id = s.file_id
	WHERE json_extract(i.numbers, '$.season') = 2
	AND instr(f.relative_path, 'S02E' || (json_extract(i.numbers, '$.episode') + 10)) > 0`

const leftForNumbering = `SELECT count(*) FROM files WHERE leftover_reason = 'season_numbered_otherwise' AND slot_ids = '[]'`

// Episodes named only "Episode N" in every season, dated a day apart by the
// old app, take their files by season and number; importing again changes
// nothing.
func TestCountedNamesADayApartPlaced(t *testing.T) {
	sh, files, old := countedShow("2021-03-07")
	l, _ := cunkSetupOld(t, cunkSonarr, []metadata.Show{sh}, old, files...)
	for range 2 {
		l.move(t, Choices{})
		if on, all, left := l.count(t, onOwnEpisode), l.count(t, showFilled), l.count(t, leftForNumbering); on != 3 || all != 3 || left != 0 {
			t.Fatalf("%d on their episode, %d filled, %d left", on, all, left)
		}
	}
}

// Files an earlier import left for their numbering stay so on a rescan, and
// importing again places them once the old app's list tells them.
func TestImportAgainPlacesFilesLeftForNumbering(t *testing.T) {
	sh, files, old := countedShow("2021-03-06")
	l, _ := cunkSetupOld(t, cunkSonarr, []metadata.Show{sh}, old, files...)
	l.move(t, Choices{})
	if _, err := l.mv.Library.Rescan(context.Background(), domain.System); err != nil {
		t.Fatal(err)
	}
	if on, left := l.count(t, onOwnEpisode), l.count(t, leftForNumbering); on != 1 || left != 2 {
		t.Fatalf("first: %d on their episode, %d left", on, left)
	}
	old[1].Episodes[0].AirDate, old[2].Episodes[0].AirDate = "2021-03-07", "2021-03-07"
	again := &Snapshot{Kind: Sonarr, Via: ViaAPI, Folders: []Folder{{Path: "/tv"}},
		Titles: []Title{{SourceID: 1, Kind: "show", Name: "Cunk on Earth", Year: 2022, IDs: cunkSonarr, Path: "/tv/Cunk on Earth", Monitored: true,
			Seasons: cunkSeasons, Files: old}}}
	again.finish()
	saved, err := Save(context.Background(), l.st, 1, again)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps = []int64{saved.ID}
	l.move(t, Choices{})
	if on, left := l.count(t, onOwnEpisode), l.count(t, leftForNumbering); on != 3 || left != 0 {
		t.Fatalf("again: %d on their episode, %d left", on, left)
	}
}
