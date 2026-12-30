package migrate

import (
	"context"
	"fmt"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A show on two nights in a row that Sonarr dates a day early: every file
// takes its own episode, and a rescan and a second import change nothing.
func TestTwoNightsADayEarlyPlaced(t *testing.T) {
	sh := metadata.Show{Source: "tmdb", Name: "Cunk on Earth", Year: 2022, IDs: map[string]string{"tmdb": "79063", "tvdb": cunkSonarr["tvdb"]},
		Seasons: []metadata.Season{{Number: 2}}}
	var files []string
	var old []TitleFile
	for n := 1; n <= 6; n++ {
		aired := time.Date(2021, 1, 2+7*((n-1)/2)+(n-1)%2, 0, 0, 0, 0, time.UTC)
		title := fmt.Sprintf("Episode %d", n)
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 2, Number: n, Name: title, AirDate: &aired, AirDay: aired.Format(time.DateOnly)})
		name := fmt.Sprintf("Cunk on Earth - S02E%d - x WEBDL-1080p.mkv", n+10)
		files = append(files, "Season 02/"+name)
		old = append(old, TitleFile{Name: name, Quality: "WEBDL-1080p", Episodes: []OldEpisode{{Season: 2, Number: n, AirDate: aired.AddDate(0, 0, -1).Format(time.DateOnly), Title: title}}})
	}
	l, _ := cunkSetupOld(t, cunkSonarr, []metadata.Show{sh}, old, files...)
	for range 2 {
		l.move(t, Choices{})
		if _, err := l.mv.Library.Rescan(context.Background(), domain.System); err != nil {
			t.Fatal(err)
		}
		if on, all := l.count(t, onOwnEpisode), l.count(t, showFilled); on != 6 || all != 6 {
			t.Fatalf("%d on their episode, %d filled, want 6", on, all)
		}
	}
}
