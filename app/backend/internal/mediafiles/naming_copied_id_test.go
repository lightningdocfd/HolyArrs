package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A show whose TMDB id only repeats its TVDB or TVmaze id keeps its stored
// name and episode names in a naming language: that id is another show's.
func TestNamingLanguageSkipsCopiedShowID(t *testing.T) {
	oldTitle, oldEpisode := TitleNamer, EpisodeNamer
	t.Cleanup(func() { TitleNamer, EpisodeNamer = oldTitle, oldEpisode })
	TitleNamer = func(string, string, string) string { return "Fremd" }
	EpisodeNamer = func(string, int, string) map[int]string { return map[int]string{1: "Andere"} }
	s := NamingDefaults()
	s.TitleLanguage = "de"
	s.ShowGroupByLetter = true
	s.SeasonFolderPattern = "{title} Season {season}"
	for _, c := range []struct {
		name  string
		ids   map[string]string
		named string
	}{
		{"tvdb copy", map[string]string{"tmdb": "7", "tvdb": "7"}, "Dark"},
		{"tvmaze copy", map[string]string{"tmdb": "7", "tvmaze": "7"}, "Dark"},
		{"real ids", map[string]string{"tmdb": "7", "tvdb": "8", "tvmaze": "9"}, "Fremd"},
		{"only tmdb", map[string]string{"tmdb": "7"}, "Fremd"},
	} {
		f := FactsFrom("Dark", 2017, c.ids, releasename.Result{}, "", ".mkv")
		episode := "As Above"
		if c.named != "Dark" {
			episode = "Andere"
		}
		ep := EpisodeFacts{NameFacts: f, Order: OrderAired, Season: 1, Episodes: []int{1}, Titles: []string{"As Above"}}
		letter := map[string]string{"Dark": "D", "Fremd": "F"}[c.named]
		if got, want := ShowFolderIn(s, f), letter+"/"+c.named+" (2017)"; got != want {
			t.Errorf("%s: show folder %q, want %q", c.name, got, want)
		}
		want := c.named + " (2017)/" + c.named + " Season 1/" + c.named + " - S01E01 - " + episode + ".mkv"
		if got := EpisodePath(s, ShowFolder(s, f), ep); got != want {
			t.Errorf("%s: episode %q, want %q", c.name, got, want)
		}
	}
	// A movie that happens to share the two numbers is still translated.
	movie := FactsFrom("Dark", 2017, map[string]string{"tmdb": "7", "tvdb": "7"}, releasename.Result{}, "", ".mkv")
	if got := Folder(s, movie); got != "Fremd (2017)" {
		t.Errorf("movie folder %q", got)
	}
}
