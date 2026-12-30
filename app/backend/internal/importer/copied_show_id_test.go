package importer

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A new show folder does not take the name a copied TMDB id belongs to.
func TestNewShowFolderCopiedID(t *testing.T) {
	old := mediafiles.TitleNamer
	t.Cleanup(func() { mediafiles.TitleNamer = old })
	mediafiles.TitleNamer = func(string, string, string) string { return "Fremd" }
	ns := mediafiles.NamingDefaults()
	ns.TitleLanguage = "de"
	for _, c := range []struct {
		ids  map[string]string
		want string
	}{
		{map[string]string{"tmdb": "7", "tvdb": "7"}, "Dark (2017)"},
		{map[string]string{"tmdb": "7", "tvmaze": "7"}, "Dark (2017)"},
		{map[string]string{"tmdb": "7", "tvdb": "8"}, "Fremd (2017)"},
	} {
		if got := showFolder(ns, "", "Dark", 2017, c.ids); got != c.want {
			t.Errorf("%v: %q, want %q", c.ids, got, c.want)
		}
	}
}
