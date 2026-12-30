package hooks

import (
	"net/http"
	"strings"
	"testing"
)

// A page may say it is an action on movies, shows or episodes; the app lists it
// in their menus, for the same people who may open the page.
func TestPageOnTitles(t *testing.T) {
	g := newRig(t, map[string][]string{"art": {"pages.add"}})
	for _, bad := range []string{`["album"]`, `["movie","movie"]`, `["episode","show","episode"]`, `"movie"`} {
		body := `[{"id":"pick","title":"Choose poster","file":"pick.html","on_titles":` + bad + `}]`
		if w := g.do(plug("art"), "PUT", "/api/v1/plugin-hooks/pages", body); w.Code != http.StatusBadRequest {
			t.Errorf("on_titles %s: %d %s", bad, w.Code, w.Body)
		}
	}
	if w := g.do(plug("art"), "PUT", "/api/v1/plugin-hooks/pages", `[{"id":"pick","title":"Choose poster","file":"pick.html","on_titles":["movie","show","episode"]}]`); w.Code != http.StatusNoContent {
		t.Fatal(w.Code, w.Body)
	}
	g.h.Name = func(id string) string { return map[string]string{"art": "Postarr"}[id] }
	if w := g.do(owner, "GET", "/api/v1/plugin-pages", ""); !strings.Contains(w.Body.String(), `"on_titles":["movie","show","episode"]`) || !strings.Contains(w.Body.String(), `"plugin_name":"Postarr"`) {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
}
