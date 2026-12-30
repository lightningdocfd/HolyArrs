package mediafiles

import "testing"

// {tmdb} is left empty for a copied id, in English too: media servers read it
// from the folder and file name and would take the show for another one.
func TestNamingTagSkipsCopiedShowID(t *testing.T) {
	s := NamingDefaults()
	s.ShowFolderPattern = "{title} ({year}) {tmdb-{tmdb}} {tvdb-{tvdb}}"
	s.SeasonFolderPattern = "Season {season} {tmdb-{tmdb}}"
	s.EpisodePattern = "{title} - {episode} {tmdb-{tmdb}}"
	for _, c := range []struct{ tvdb, tvmaze, want string }{
		{"7", "", "Dark (2017) {tvdb-7}/Season 1/Dark - S01E01.mkv"},
		{"8", "7", "Dark (2017) {tvdb-8}/Season 1/Dark - S01E01.mkv"},
		{"8", "9", "Dark (2017) {tmdb-7} {tvdb-8}/Season 1 {tmdb-7}/Dark - S01E01 {tmdb-7}.mkv"},
	} {
		f := NameFacts{Title: "Dark", Year: 2017, TMDB: "7", TVDB: c.tvdb, TVmaze: c.tvmaze, Ext: ".mkv"}
		got := EpisodePath(s, ShowFolderIn(s, f), EpisodeFacts{NameFacts: f, Order: OrderAired, Season: 1, Episodes: []int{1}, Titles: []string{"x"}})
		if got != c.want {
			t.Errorf("tvdb %s tvmaze %s: %q, want %q", c.tvdb, c.tvmaze, got, c.want)
		}
	}
}
