package downloads

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// Decypharr 2 names a torrent's folder after the magnet while it downloads and
// after the real torrent once it is done, and lists no files then. The names
// noted before must be looked for in the folder it has now.

// lostWait is how long after a download finished a folder that holds none of
// its files is taken as one still being filled, by a share or a sync. It ends
// before the import's own wait (10 minutes), whose tries run every minute.
const lostWait = 9 * time.Minute

// finishedFiles is readFinished for a job whose Downloader lists no files.
// When the read finds none it looks for noted, the files listed while the job
// downloaded, in the folder the job has now.
func (m *Manager) finishedFiles(j Job, noted []domain.SeenFile, dr domain.Downloader) Job {
	save, files := readFinished(j, dr.PathMap, mapLocal(m.SavePath, dr.PathMap))
	if len(files) == 0 {
		if found, _ := inRenamedFolder(noted, j, dr); found != nil {
			save, files = parentDir(j.ContentPath), found
		}
	}
	j.SavePath, j.Files = save, files
	return j
}

// inRenamedFolder looks for noted in the folder j has now, by name only, as
// the import does: under their own names, or without the folder they were in.
// One media file found is enough, since the others may still be on their way;
// every file keeps its noted size, so the import waits for a half-copied one.
// The names it returns start at the folder above j's own. lost says the folder
// holds something but none of them. A folder that jobs may share (not below
// the save folder), or one that can't be read, tells nothing.
func inRenamedFolder(noted []domain.SeenFile, j Job, dr domain.Downloader) (found []File, lost bool) {
	save, content := domain.PathKey(j.SavePath), domain.PathKey(j.ContentPath)
	if len(noted) == 0 || dr.Protocol != "torrent" || save == "" || !strings.HasPrefix(content, save+"/") {
		return nil, false
	}
	local := filepath.Clean(mapLocal(j.ContentPath, dr.PathMap))
	base := path.Base(strings.ReplaceAll(j.ContentPath, `\`, "/"))
	isMedia := func(f domain.SeenFile) bool { return importer.IsMedia(path.Ext(f.Name)) }
	media, told := slices.ContainsFunc(noted, isMedia), hasPriority(noted)
	for _, strip := range []bool{false, true} {
		var list []File
		there := false
		for _, f := range noted {
			name := strings.ReplaceAll(f.Name, `\`, "/")
			if strip {
				var ok bool
				if _, name, ok = strings.Cut(name, "/"); !ok {
					return nil, false // named in the job's folder already: still on its way
				}
			}
			if !filepath.IsLocal(filepath.FromSlash(name)) {
				return nil, false
			}
			if !media || isMedia(f) {
				_, err := os.Lstat(filepath.Join(local, name))
				if err != nil && !errors.Is(err, fs.ErrNotExist) {
					return nil, false
				}
				there = there || err == nil
			}
			if !told {
				f.Progress = 1 // noted part way; the job is done, and no file was switched off
			}
			list = append(list, File{Name: base + "/" + name, Size: f.Size, Progress: f.Progress, Priority: f.Priority})
		}
		if there {
			return list, false
		}
	}
	dir, err := os.Open(local)
	if err != nil {
		return nil, false
	}
	defer dir.Close()
	in, _ := dir.Readdirnames(1)
	return nil, len(in) > 0
}

// hasPriority reports whether the Downloader said which files it fetches.
func hasPriority(files []domain.SeenFile) bool {
	return slices.ContainsFunc(files, func(f domain.SeenFile) bool { return f.Priority != 0 })
}

// asDone is a list noted part way and kept after the job was done, so that no
// file in it reads as switched off.
func asDone(noted []domain.SeenFile) []domain.SeenFile {
	noted = slices.Clone(noted)
	for i := range noted {
		noted[i].Progress = 1
	}
	return noted
}

// biggest is the size of the biggest file noted.
func biggest(files []domain.SeenFile) (n int64) {
	for _, f := range files {
		n = max(n, f.Size)
	}
	return n
}
