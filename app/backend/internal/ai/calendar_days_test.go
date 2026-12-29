package ai

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// calendarRig answers the calendar route with the dates in [from, to), as the
// real route does.
func calendarRig(t *testing.T, now time.Time, dates ...any) *rig {
	t.Helper()
	g := newRig(t)
	g.h.SetClock(func() time.Time { return now })
	g.h.Inner = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/calendar" {
			t.Errorf("asked %s", r.URL.Path)
		}
		from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
		in := []any{}
		for _, d := range dates {
			if at := str(d.(map[string]any), "date"); at >= from && at < to {
				in = append(in, d)
			}
		}
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"dates": in, "library_empty": false})
	})
	return g
}

func names(m map[string]any) []string {
	out := []string{}
	for _, e := range rows(m, "dates") {
		out = append(out, str(e, "day")+" "+str(e, "name"))
	}
	return out
}

func TestCalendarToolIncludesLastDay(t *testing.T) {
	g := calendarRig(t, time.Date(2026, 12, 27, 23, 30, 0, 0, time.UTC))
	for _, c := range []struct {
		name string
		args map[string]any
		to   string
	}{
		{"tomorrow", map[string]any{"days": 1.0}, "2026-12-28"},
		{"over the new year", map[string]any{"days": 8.0}, "2027-01-04"},
		{"the most", map[string]any{"days": 60.0}, "2027-02-25"},
		{"no number", map[string]any{}, "2027-01-10"},
		{"too few", map[string]any{"days": 0.0}, "2027-01-10"},
		{"too many", map[string]any{"days": 90.0}, "2027-02-25"},
		{"far too many", map[string]any{"days": "9999999999999999999999"}, "2027-02-25"},
	} {
		m, msg, isErr := g.tool("calendar", c.args)
		if isErr {
			t.Fatalf("%s: %s", c.name, msg)
		}
		if m["from"] != "2026-12-27" || m["to"] != c.to {
			t.Errorf("%s: %v to %v, want 2026-12-27 to %s", c.name, m["from"], m["to"], c.to)
		}
	}
}

// An evening show in New York airs after midnight UTC: it still belongs to
// its own evening, a date without a time stays on its day, and the answer is
// in day order (the route sorts by UTC and adds followed shows at the end).
func TestCalendarToolUsesTheServersDay(t *testing.T) {
	timed := func(name, at string) any {
		return map[string]any{"kind": "episode", "name": name, "date": at, "timed": true, "air_day": at[:10]}
	}
	allDay := func(name, day string) any {
		return map[string]any{"kind": "digital", "name": name, "date": day + "T00:00:00Z", "timed": false}
	}
	for _, c := range []struct {
		zone  string
		dates []any
		want  []string
	}{
		{"America/New_York", []any{timed("last night", "2026-12-27T02:00:00Z"), allDay("today", "2026-12-27"), allDay("tomorrow", "2026-12-28"), timed("tonight", "2026-12-28T02:00:00Z"),
			timed("tomorrow night", "2026-12-29T02:00:00Z"), allDay("after", "2026-12-29"), timed("followed", "2026-12-27T20:00:00Z")},
			[]string{"2026-12-27 today", "2026-12-27 followed", "2026-12-27 tonight", "2026-12-28 tomorrow", "2026-12-28 tomorrow night"}},
		{"Pacific/Auckland", []any{allDay("yesterday", "2026-12-26"), timed("this morning", "2026-12-26T20:00:00Z"),
			allDay("tomorrow", "2026-12-28"), timed("after", "2026-12-28T12:00:00Z")},
			[]string{"2026-12-27 this morning", "2026-12-28 tomorrow"}},
	} {
		loc, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		g := calendarRig(t, time.Date(2026, 12, 27, 8, 0, 0, 0, loc), c.dates...)
		m, msg, isErr := g.tool("calendar", map[string]any{"days": 1.0})
		if got := names(m); isErr || fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: %v %s, want %v", c.zone, got, msg, c.want)
		}
	}
}

// A busy week is not cut short without a word.
func TestCalendarToolPages(t *testing.T) {
	var dates []any
	for i := range calendarPage + 30 {
		dates = append(dates, map[string]any{"kind": "digital", "name": fmt.Sprint(i), "date": "2026-12-28T00:00:00Z"})
	}
	g := calendarRig(t, time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC), dates...)
	for page, want := range map[string]int{"1": calendarPage, "2": 30} {
		m, _, _ := g.tool("calendar", map[string]any{"days": 7.0, "page": page})
		if got := len(names(m)); got != want || fmt.Sprint(m["total"], m["pages"]) != fmt.Sprint(len(dates), 2) {
			t.Errorf("page %s: %d dates, total %v, pages %v", page, got, m["total"], m["pages"])
		}
	}
}

// Only yesterday's date came back: that says nothing about an empty Library.
func TestCalendarToolNothingInRange(t *testing.T) {
	g := calendarRig(t, time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC), map[string]any{"kind": "digital", "name": "gone", "date": "2026-12-26T00:00:00Z"})
	m, _, _ := g.tool("calendar", map[string]any{"days": 1.0})
	if _, said := m["library_empty"]; said || len(names(m)) != 0 {
		t.Errorf("answer %v", m)
	}
}
