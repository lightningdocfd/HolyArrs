package ai

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

const (
	dayForm = "2006-01-02"
	// calendarPage is how many dates one answer holds: a date carries more
	// text than a row of the list tools.
	calendarPage = 100
)

// toolCalendar lists today through today + days, both included, in the
// server's own days, the way the calendar feed places them. The calendar
// route cuts on UTC days and stops before its "to", so a day more is read on
// each side and what falls outside is left out here.
func toolCalendar(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	days, _ := strconv.Atoi(str(args, "days"))
	if days < 1 {
		days = 14
	}
	now := h.clock()
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	last := today.AddDate(0, 0, min(days, 60))
	v, err := h.read(r, who, "/api/v1/calendar?from="+today.AddDate(0, 0, -1).Format(dayForm)+"&to="+last.AddDate(0, 0, 2).Format(dayForm))
	if err != nil {
		return nil, err
	}
	from, to := today.Format(dayForm), last.Format(dayForm)
	kept := []map[string]any{}
	for _, e := range rows(v, "dates") {
		if day := calendarDay(e, now.Location()); day >= from && day <= to {
			e["day"] = day
			if f, _ := e["followers"].([]any); len(f) > listMax {
				e["followers"] = f[:listMax]
			}
			kept = append(kept, e)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool {
		return str(kept[i], "day")+str(kept[i], "date") < str(kept[j], "day")+str(kept[j], "date")
	})
	all := make([]any, len(kept))
	for i, e := range kept {
		all[i] = e
	}
	out, _ := v.(map[string]any)
	if out == nil {
		out = map[string]any{}
	}
	if len(kept) == 0 && len(rows(v, "dates")) > 0 {
		delete(out, "library_empty") // the route only looks when it has no dates at all
	}
	p := pagedBy(all, args, calendarPage)
	out["from"], out["to"], out["dates"] = from, to, p["items"]
	out["total"], out["page"], out["pages"] = p["total"], p["page"], p["pages"]
	return out, nil
}

// calendarDay is the day a date belongs to: a known air time on the day it is
// in loc, else the air or release day.
func calendarDay(e map[string]any, loc *time.Location) string {
	at, _ := time.Parse(time.RFC3339, str(e, "date"))
	if e["timed"] == true {
		return at.In(loc).Format(dayForm)
	}
	if day := str(e, "air_day"); day != "" {
		return day
	}
	return at.UTC().Format(dayForm)
}
