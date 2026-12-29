package downloads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

var jobSuffix = regexp.MustCompile(`\.\d{1,3}$`)

// ClearFinished removes finished jobs from the Downloader that downloadID
// names. A clear that fails waits and is tried again on a later sync (see
// retryClears) until it works or the job is gone.
func (m *Manager) ClearFinished(ctx context.Context, downloadID int64) {
	var d domain.Download
	if err := database.Get(ctx, m.Store.Read(), "downloads", downloadID, &d); err != nil || d.ReleaseID == nil || d.ExternalID == "" {
		m.clearDone(ctx, downloadID)
		return
	}
	// A person who removed the download decided about its job and files; an
	// import by hand afterwards never clears them.
	if d.State == "cleaned" {
		m.clearDone(ctx, downloadID)
		return
	}
	// A video no episode fits is the only copy: the job stays (#2571).
	if left, err := mediafiles.UnmatchedWaiting(ctx, m.Store.Read(), []int64{d.ID}); err != nil || len(left[d.ID]) > 0 {
		m.clearDone(ctx, downloadID)
		return
	}
	// So is the file of an episode that still waits, on its card or for its
	// import. Placing the last one asks for the clear again.
	if wait, err := mediafiles.SlotsWaiting(ctx, m.Store.Read(), d.ID); err != nil || wait {
		m.clearDone(ctx, downloadID)
		return
	}
	// And the file of an episode that is wanted again because nothing could
	// be read from its name. An album says which of its files were not read,
	// and is judged by that below.
	album, err := mediafiles.TracksOnly(ctx, m.Store.Read(), d.SlotIDs)
	if err != nil {
		m.clearDone(ctx, downloadID)
		return
	}
	if owed, err := mediafiles.SlotsOwed(ctx, m.Store.Read(), d.ID, d.SlotIDs); err != nil || owed && !album {
		m.clearDone(ctx, downloadID)
		return
	}
	var dr domain.Downloader
	if err := database.Get(ctx, m.Store.Read(), "downloaders", d.DownloaderID, &dr); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			m.clearDone(ctx, downloadID)
		}
		return
	}
	// A path pair that places links needs the downloaded files kept: the
	// Library entries point at them.
	if dr.Protocol != "usenet" && !ownType(dr) || !dr.ClearFinished || readOnlyFor(dr) || dr.Removed || domain.HasLinkPair(dr.PathMap) {
		m.clearDone(ctx, downloadID)
		return
	}
	// A music file whose track HolyArrs could not tell, while a track of the
	// album is still looked for, may be that one: the job stays.
	if left, err := mediafiles.TrackFileLeft(ctx, m.Store.Read(), d.ID, d.SlotIDs); err != nil || left {
		m.clearDone(ctx, downloadID)
		if left {
			m.event(ctx, &d, "download_not_removed", fmt.Sprintf("The imported download stays in %s: it holds a music file that may be a missing track. Match it by hand, then remove the download", dr.Name))
		}
		return
	}
	if ownType(dr) {
		m.clearOwnType(ctx, d, dr)
		return
	}
	e, left, err := m.engineToRemove(ctx, dr, &d)
	if left != "" {
		m.clearDone(ctx, downloadID)
		return
	}
	var folder string
	var seen bool // the files were on disk here before the clear
	look := func() error {
		_, err := os.Lstat(filepath.Clean(mapLocal(folder, dr.PathMap)))
		return err
	}
	if err == nil {
		if j, gerr := e.Get(ctx, d.ExternalID); gerr == nil {
			folder = j.ContentPath
			seen = folder != "" && look() == nil
		}
		err = e.Remove(ctx, d.ExternalID, true)
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		// A Downloader that is busy or slow to answer is tried later, not
		// a failure. A real refusal goes in History once.
		if tries := m.clearLater(ctx, d.ID, err); tries == 1 && !busy(err) {
			m.event(ctx, &d, "download_not_removed", fmt.Sprintf("Could not clear the imported download from %s: %v", dr.Name, firstLine(err.Error())))
		}
		return
	}
	m.clearDone(ctx, d.ID)
	var relName string
	var rel domain.Release
	if database.Get(ctx, m.Store.Read(), "releases", *d.ReleaseID, &rel) == nil {
		relName = rel.Name
	}
	said := "Cleared the imported download from " + dr.Name
	if root, rel, emptyOnly := m.finishedFolder(ctx, folder, relName, dr); rel != "" {
		rerr := func() error {
			rt, err := os.OpenRoot(root)
			if err != nil {
				return err
			}
			defer rt.Close()
			if emptyOnly {
				// Remove, not RemoveAll: it refuses a folder that still holds anything.
				return rt.Remove(rel)
			}
			return rt.RemoveAll(rel)
		}()
		if rerr != nil {
			m.event(ctx, &d, "download_not_removed", fmt.Sprintf("Cleared the imported download from %s, but its files could not be deleted: %v", dr.Name, firstLine(rerr.Error())))
			return
		}
		said = "Cleared the imported download and its files from " + dr.Name
	} else if seen && errors.Is(look(), os.ErrNotExist) {
		// Some Downloaders, such as Decypharr, delete the files themselves.
		said = "Cleared the imported download and its files from " + dr.Name
	} else if folder != "" {
		// The Downloader keeps a finished job's files when its history row
		// goes, so say where they stayed and what lets HolyArrs reach them.
		said += "; its files were kept in " + folder + ": HolyArrs deletes them only inside a path pair or the save path it can see, and never in or around a Library folder or HolyArrs's own data"
	}
	m.event(ctx, &d, "download_removed", said)
}

func (m *Manager) finishedFolder(ctx context.Context, content, relName string, dr domain.Downloader) (root, rel string, emptyOnly bool) {
	if content == "" || relName == "" {
		return "", "", false
	}
	local := filepath.Clean(mapLocal(content, dr.PathMap))
	// A single-file Usenet job is often reported by its video file path, and a
	// move import already took that file into the Library. Step up to the job
	// folder when the reported path is a file or is already gone under a file
	// name, never when it already names the job folder itself.
	// When the reported file is gone, the job folder is deleted only if it is
	// empty, so nothing left beside the moved file can go with it.
	if fi, err := os.Lstat(local); err == nil && fi.Mode().IsRegular() {
		local = filepath.Dir(local)
	} else if errors.Is(err, os.ErrNotExist) && !sameJobName(filepath.Base(local), relName) {
		local, emptyOnly = filepath.Dir(local), true
	}
	if !sameJobName(filepath.Base(local), relName) {
		return "", "", false
	}
	fi, err := os.Lstat(local)
	if err != nil || !fi.IsDir() || fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return "", "", false
	}
	// As for a torrent's files: never in or around a Library folder or
	// HolyArrs's own data, and nothing when the Library folders cannot be read.
	if keep, err := m.libraryFolders(ctx); err != nil || nearLibrary(local, keep) {
		return "", "", false
	}
	var roots []string
	if m.SavePath != "" {
		roots = append(roots, m.SavePath)
	}
	for _, pm := range dr.PathMap {
		roots = append(roots, pm.Ours)
	}
	for _, r := range roots {
		if r = filepath.Clean(r); r == "" || r == "." || r == local || !underAny(local, []string{r}) {
			continue
		}
		if p, err := filepath.Rel(r, local); err == nil && p != "." && !filepath.IsAbs(p) {
			if importer.OwnData(local) {
				return "", "", false
			}
			return r, p, emptyOnly
		}
	}
	return "", "", false
}

func sameJobName(folder, relName string) bool {
	return strings.EqualFold(folder, relName) || strings.EqualFold(jobSuffix.ReplaceAllString(folder, ""), relName)
}

// busy reports whether err means the Downloader did not answer in time or
// is resting after failures, so the clear is simply tried again later.
func busy(err error) bool {
	return unreachable(err) && !errors.Is(err, ErrAuth)
}

// clearWaitFirst and clearWaitMax bound the wait between clear tries: it
// doubles from the first to the ceiling.
const (
	clearWaitFirst = time.Minute
	clearWaitMax   = time.Hour
)

func clearWaitAfter(tries int) time.Duration {
	w := clearWaitFirst
	for i := 1; i < tries && w < clearWaitMax; i++ {
		w *= 2
	}
	return min(w, clearWaitMax)
}

// retryClears tries again every clear whose wait is over.
func (m *Manager) retryClears(ctx context.Context) {
	list := m.dueClears(ctx)
	for _, d := range list {
		if ctx.Err() != nil {
			return
		}
		// A row that is downloading again belongs to a new grab: its old wait
		// to clear ends and the new download is never touched.
		if isActive(d.state) {
			m.clearDone(ctx, d.id)
			continue
		}
		m.ClearFinished(ctx, d.id)
	}
}

// ClearNow tries every waiting clear at once and returns how many still wait.
func (m *Manager) ClearNow(ctx context.Context) int {
	m.dueNow(ctx)
	m.retryClears(ctx)
	return m.waitingClears(ctx)
}

// ClearWait is an imported download still waiting to be cleared from its
// Downloader: when the next try runs, how many tries failed, and the last
// reason.
type ClearWait struct {
	NextTry time.Time `json:"next_try"`
	Tries   int       `json:"tries"`
	Reason  string    `json:"reason,omitempty"`
}
