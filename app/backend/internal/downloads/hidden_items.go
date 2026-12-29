package downloads

import (
	"errors"
	"net/http"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Hiding a job HolyArrs may not remove (#2547): on a Downloader set so
// HolyArrs only reads it, Remove takes a finished or failed job off the
// Downloads screen and leaves it in the Downloader, as the arr apps'
// "ignore" does. Leave it there does the same on any Downloader. The mark lives on the job's dl_items row, so it ends with
// the row once the Downloader drops the job.

// hideKeyMax caps one item key; client ids are short (an info hash, a
// SABnzbd nzo id, an NZBGet number).
const hideKeyMax = 200

// hideOnly says Remove on a client job only hides it: its Downloader is
// read-only and the job has ended (finished, also one stopped after sharing,
// or failed), so nothing in the Downloader is left waiting on HolyArrs.
func hideOnly(locked bool, j Job) bool {
	return locked && (j.State == StateFinished || j.State == StateFailed)
}

// hideItems answers a bulk "hide", for jobs the reader lists now: ended ones
// of a read-only Downloader, or any the person leaves in another one. A job
// that left it or runs again since the page read it is skipped, so one job
// can't hold back the rest; count says how many were hidden, running how many
// still run. One HolyArrs still follows (an old download listed as a client
// row) ends as Leave it there does, or its seeding rules would remove it later.
// Hiding another app's job is a Downloader owner's call, as removing it is.
func (a *Web) hideItems(w http.ResponseWriter, r *http.Request, id int64, keys []string) {
	if len(keys) == 0 || len(keys) > 1000 {
		webserver.Fail(w, http.StatusBadRequest, "hashes needs 1 to 1000 item ids")
		return
	}
	for _, k := range keys {
		if strings.TrimSpace(k) == "" || len(k) > hideKeyMax {
			webserver.Fail(w, http.StatusBadRequest, "hashes are the Downloader's own item ids")
			return
		}
	}
	var d domain.Downloader
	if database.Get(r.Context(), a.read(), "downloaders", id, &d) != nil || d.Removed {
		webserver.Fail(w, http.StatusNotFound, ErrNoDownloader.Error())
		return
	}
	if a.DLSync == nil {
		webserver.Fail(w, http.StatusConflict, ErrNotSupported.Error())
		return
	}
	jobs := map[string]Job{}
	for _, j := range a.DLSync.Store.Current(id).Items {
		jobs[strings.ToLower(j.ID)] = j
	}
	exact, running := make([]string, 0, len(keys)), 0
	for _, item := range keys {
		j, ok := jobs[strings.ToLower(item)]
		if !ok {
			continue // gone since the page was read: nothing left to hide
		}
		if readOnlyFor(d) && !hideOnly(true, j) {
			running++
			continue
		}
		exact = append(exact, j.ID)
	}
	if len(exact) == 0 && running > 0 {
		webserver.Fail(w, http.StatusConflict, "only finished or failed jobs can be hidden; these are still running")
		return
	}
	if len(exact) == 0 {
		// All gone from the Downloader already: nothing is left to hide.
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "count": 0, "running": 0})
		return
	}
	if !a.changeOutsideOK(w, r, id, exact) {
		return
	}
	followed, err := a.Manager().followedJobs(r.Context(), id)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	who := ""
	if p, ok := webserver.From(r.Context()); ok {
		who = p.Name
	}
	refused := ""
	for _, k := range exact {
		row, ok := followed[strings.ToLower(k)]
		if !ok {
			continue
		}
		if _, err := a.Manager().RemoveSaid(r.Context(), row, RemoveChoice{InClient: InClientLeave}, actor(r), who); errors.Is(err, ErrImporting) || errors.Is(err, ErrCutOff) || errors.Is(err, ErrDownloaderReadOnly) {
			refused = err.Error() // the others are still left
		} else if err != nil && !errors.Is(err, ErrNotActive) {
			webserver.Internal(w, "api", err)
			return
		}
	}
	outside := make([]string, 0, len(exact))
	for _, k := range exact {
		if _, ok := followed[strings.ToLower(k)]; !ok {
			outside = append(outside, k)
		}
	}
	if len(outside) > 0 {
		if err := a.Manager().HideItems(r.Context(), id, outside); err != nil {
			webserver.Fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.manyChangedEvent(r, id, outside, "hide", "hid from Downloads", nil)
	}
	if refused != "" {
		webserver.Fail(w, http.StatusConflict, refused)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(exact), "running": running})
}
