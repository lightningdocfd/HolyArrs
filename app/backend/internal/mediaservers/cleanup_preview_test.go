package mediaservers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// A preview can take a while. It counts only for the rule it looked at: a rule
// that was changed meanwhile picks titles nobody has seen yet.
func TestCleanupRuleChangedDuringPreview(t *testing.T) {
	const rule = `{"name":"Old","kind":"movie","state":"preview","grace_days":7,"conditions":{"last_watched_days":0}}`
	const wider = `{"name":"Old","kind":"movie","state":"preview","grace_days":7,"conditions":{"added_unwatched_days":0}}`
	const renamed = `{"name":"Older","kind":"movie","state":"preview","grace_days":30,"conditions":{"last_watched_days":0}}`
	for _, s := range []struct {
		name, method, body, on string
		preview, code          int // the answers to the preview and to turning the rule on after it
	}{
		{"not changed", "", "", rule, http.StatusOK, http.StatusOK},
		{"picks other titles", "PUT", wider, wider, http.StatusOK, http.StatusConflict},
		{"new name and wait", "PUT", renamed, renamed, http.StatusOK, http.StatusOK},
		{"removed", "DELETE", "", rule, http.StatusOK, http.StatusNotFound},
	} {
		t.Run(s.name, func(t *testing.T) {
			w, _, c, _ := cleanupWorld(t, 4)
			do := cleanupMux(w, c)
			made := saveRule(t, w, CleanupRule{Name: "Old", State: "preview", GraceDays: 7, Conditions: CleanupConditions{LastWatchedDays: intp(0)}})
			path := "/api/v1/library/cleanup-rules/" + strconv.FormatInt(made.ID, 10)
			plan, changed := c.Remove, false
			c.Remove = func(ctx context.Context, id int64, ch library.RemoveChoice, apply bool, by domain.Actor) (library.RemovePlan, error) {
				if s.method != "" && !changed {
					changed = true
					if rec := do(nil, s.method, path, s.body); rec.Code >= 300 {
						t.Fatalf("change during the preview: %d %s", rec.Code, rec.Body)
					}
				}
				return plan(ctx, id, ch, apply, by)
			}
			if rec := do(nil, "GET", path+"/preview", ""); rec.Code != s.preview {
				t.Fatalf("preview: %d %s", rec.Code, rec.Body)
			}
			if s.method != "" && !changed {
				t.Fatal("the rule was not changed during the preview")
			}
			on := strings.Replace(s.on, `"state":"preview"`, `"state":"on"`, 1)
			if rec := do(nil, "PUT", path, on); rec.Code != s.code {
				t.Fatalf("turn on: got %d, want %d: %s", rec.Code, s.code, rec.Body)
			}
		})
	}
}

// With watch history off a watch rule finds nothing: that says nothing about
// what it picks once the history is on again, so it is no preview.
func TestCleanupPreviewWithWatchHistoryOff(t *testing.T) {
	w, _, c, _ := cleanupWorld(t, 4)
	do := cleanupMux(w, c)
	watch := saveRule(t, w, CleanupRule{Name: "Watched", State: "preview", Conditions: CleanupConditions{LastWatchedDays: intp(0)}})
	asked := saveRule(t, w, CleanupRule{Name: "Asked", State: "preview", Conditions: CleanupConditions{AskedBy: []int64{1}}})
	if err := SetWatchHistory(context.Background(), w.s, false, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		rule   CleanupRule
		counts bool
	}{{watch, false}, {asked, true}} {
		if rec := do(nil, "GET", "/api/v1/library/cleanup-rules/"+strconv.FormatInt(s.rule.ID, 10)+"/preview", ""); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", s.rule.Name, rec.Code, rec.Body)
		}
		got, err := getCleanupRule(context.Background(), w.s.Read(), s.rule.ID)
		if err != nil || (got.PreviewedAt != nil) != s.counts {
			t.Fatalf("%s: previewed at %v, want counted %v, %v", s.rule.Name, got.PreviewedAt, s.counts, err)
		}
	}
}
