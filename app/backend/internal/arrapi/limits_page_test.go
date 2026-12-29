package arrapi

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// What docs/reference/old-app-api-limits.md says apps cannot do. When one of
// these starts to answer, change that page too (#2873).
func TestLimitsPage_Unanswered(t *testing.T) {
	h := newHookRig(t)
	for _, side := range []string{"sonarr", "radarr"} {
		for _, c := range [][2]string{{"GET", "system/backup"}, {"PUT", "config/downloadclient"}, {"PUT", "config/downloadclient/1"}} {
			if st, _ := h.do(side, c[0], c[1], `{}`); st != 404 && st != 405 {
				t.Errorf("%s %s %s: %d", side, c[0], c[1], st)
			}
		}
		body := `{"name":"x","implementation":"Discord","fields":[{"name":"url","value":"http://192.0.2.1/"}]}`
		if st, out := h.do(side, "POST", "notification?forceSave=true", body); st != 400 || !strings.Contains(out, "webhook records only") {
			t.Errorf("%s keeps a notification that is no webhook: %d %s", side, st, out)
		}
	}
	music := Lidarr(Deps{Store: h.st, Secrets: h.vault})
	for _, p := range []string{"qualityprofile", "customformat", "qualitydefinition", "delayprofile", "config/mediamanagement",
		"config/downloadclient", "config/naming", "notification", "system/backup"} {
		req := httptest.NewRequest("GET", "/lidarr/api/v1/"+p, nil)
		rec := httptest.NewRecorder()
		music.ServeHTTP(rec, req.WithContext(webserver.ContextWith(req.Context(), h.caller)))
		if rec.Code != 404 {
			t.Errorf("lidarr %s: %d", p, rec.Code)
		}
	}
}
