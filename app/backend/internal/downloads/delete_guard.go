package downloads

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// cantCheckShared is why files stay when the client's list could not be read.
const cantCheckShared = "HolyArrs could not check whether another torrent uses them"

// cantReach is why files stay when the client could not say where they are.
func cantReach(dr domain.Downloader) string { return "HolyArrs could not reach " + dr.Name }

// cantReadFolders is why files stay when the Library folders could not be read.
const cantReadFolders = "HolyArrs could not read its Library folders"

// sharedKeep says, for each id about to be removed with its files, why its
// files must stay: another torrent in the same Downloader, not removed in
// the same request, has data at, in or around the same place (a cross-seed),
// or a Library file is a link to them.
// Ids missing from the answer may lose their files.
func (m *Manager) sharedKeep(ctx context.Context, e Engine, dr domain.Downloader, ids []string) map[string]string {
	out := map[string]string{}
	linked := m.linkedCheck(ctx, dr)
	if dr.Protocol == "usenet" {
		// Its jobs share no files, but a Library file may be a link to them,
		// also one placed before the path pair for it was taken away.
		if domain.HasLinkPair(dr.PathMap) || m.linksPlaced(ctx) {
			for _, id := range ids {
				if j, err := e.Get(ctx, id); err == nil {
					if why := linked(j); why != "" {
						out[id] = why
					}
				} else if !errors.Is(err, ErrNotFound) {
					out[id] = cantReach(dr)
				}
			}
		}
		return out
	}
	if len(ids) == 0 {
		return out
	}
	jobs, err := m.clientJobs(ctx, e, dr)
	if err != nil {
		for _, id := range ids {
			out[id] = cantCheckShared
		}
		return out
	}
	asked := map[string]bool{}
	for _, id := range ids {
		asked[strings.ToLower(id)] = true
	}
	inRequest := func(j Job) bool { return asked[strings.ToLower(j.ID)] || j.AltID != "" && asked[strings.ToLower(j.AltID)] }
	for _, id := range ids {
		for _, j := range jobs {
			if sameJob(j, id) {
				why := sharedWhy(dr, jobs, j, inRequest)
				if why == "" {
					why = linked(j)
				}
				if why != "" {
					out[id] = why
				}
				break
			}
		}
	}
	return out
}

// clientJobs is every torrent the Downloader holds: the sync reader's copy
// when it is fresh and whole, else a fresh list.
func (m *Manager) clientJobs(ctx context.Context, e Engine, dr domain.Downloader) ([]Job, error) {
	if m.Sync != nil {
		if v := m.Sync.View(dr.ID); v.Fresh && v.Complete && v.Scope == "" && len(v.Items) > 0 {
			jobs := make([]Job, 0, len(v.Items))
			for _, j := range v.Items {
				jobs = append(jobs, j)
			}
			return jobs, nil
		}
	}
	return listEverything(ctx, e, dr)
}

// sameJob says j is the torrent known by id, by either of its hashes.
func sameJob(j Job, id string) bool {
	return id != "" && (strings.EqualFold(j.ID, id) || strings.EqualFold(j.AltID, id))
}

// sharedWhy says why target's files must stay because another torrent,
// not skipped, uses them, or "".
func sharedWhy(dr domain.Downloader, jobs []Job, target Job, skip func(Job) bool) string {
	content := contentOf(target)
	if content == "" {
		return ""
	}
	local := mapLocal(content, dr.PathMap)
	for _, o := range jobs {
		if sameJob(o, target.ID) || sameJob(o, target.AltID) || skip(o) {
			continue
		}
		oc := contentOf(o)
		if oc == "" {
			continue
		}
		ol := mapLocal(oc, dr.PathMap)
		if domain.SameOrUnder(ol, local) || domain.SameOrUnder(local, ol) {
			return "another torrent in " + dr.Name + " uses " + content
		}
	}
	return ""
}

// linksPlaced says whether any import placed a link. Without one no Usenet
// Downloader is asked where a job's files are.
func (m *Manager) linksPlaced(ctx context.Context) bool {
	if m.Store == nil {
		return false
	}
	placed, err := mediafiles.LinksPlaced(ctx, m.Store.Read())
	return placed || err != nil
}

// linkedWhy says why j's files must stay because a Library file is a link to
// them, or "". The import's record says where to look, the link on disk
// decides: a better copy may have taken its place.
func (m *Manager) linkedWhy(ctx context.Context, dr domain.Downloader, j Job) string {
	return m.linkedCheck(ctx, dr)(j)
}

// linkedCheck is linkedWhy for many jobs: the imports are read once, for the
// first job that needs them.
func (m *Manager) linkedCheck(ctx context.Context, dr domain.Downloader) func(Job) string {
	links := sync.OnceValues(func() ([]mediafiles.PlacedLink, error) { return mediafiles.PlacedLinks(ctx, m.Store.Read()) })
	return func(j Job) string { return m.linkedTo(ctx, dr, j, links) }
}

func (m *Manager) linkedTo(ctx context.Context, dr domain.Downloader, j Job, links func() ([]mediafiles.PlacedLink, error)) string {
	content := contentOf(j)
	if content == "" || m.Store == nil {
		return ""
	}
	const cantRead = "HolyArrs could not read its Library folders"
	local := filepath.Clean(mapLocal(content, dr.PathMap))
	inside := func(p string) bool { return domain.SameOrUnder(filepath.Clean(p), local) }
	all, err := links()
	if err != nil {
		return cantRead
	}
	paths, err := mediafiles.LinkedPaths(ctx, m.Store.Read(), all, inside)
	if err != nil {
		return cantRead
	}
	for _, p := range paths {
		fi, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			// On a drive that is not mounted a link only looks gone.
			if m.libraryAway(ctx, p) {
				return cantRead
			}
			continue
		}
		if err == nil && fi.Mode()&os.ModeSymlink == 0 {
			continue
		}
		to := ""
		if err == nil {
			to, err = os.Readlink(p)
		}
		if err != nil {
			return cantRead
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(p), to)
		}
		if inside(to) {
			return "a Library file is a link to them"
		}
	}
	return ""
}

// libraryAway says the Library folder that holds p can't be told to be there.
func (m *Manager) libraryAway(ctx context.Context, p string) bool {
	lfs, err := database.Select[mediafiles.LibraryFolder](ctx, m.Store.Read(), "library_folders", "stand_in = 0")
	if err != nil {
		return true
	}
	for _, lf := range lfs {
		if domain.SameOrUnder(p, lf.Path) && importer.FolderThere(ctx, m.Store.Read(), lf) != nil {
			return true
		}
	}
	return false
}

// sharedKeepByID is sharedKeep for a Downloader known by its id.
func (m *Manager) sharedKeepByID(ctx context.Context, e Engine, downloaderID int64, ids []string) map[string]string {
	var dr domain.Downloader
	if err := database.Get(ctx, m.Store.Read(), "downloaders", downloaderID, &dr); err != nil || e == nil {
		out := map[string]string{}
		for _, id := range ids {
			out[id] = cantCheckShared
		}
		return out
	}
	return m.sharedKeep(ctx, e, dr, ids)
}
