package discover

import (
	"context"
	"database/sql"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// FolderOf names the folder a plugin was given that holds file (a real path)
// and the path inside it; ok is false when none does.
type FolderOf = func(file string) (name, rel string, ok bool)

// FoldersOf is a plugin's FolderOf, nil when it was given no folder
// (plugins.Engine.FoldersOf).
type FoldersOf = func(plugin string) FolderOf

// AddPluginFiles tells a plugin where it finds the file of each track or
// episode Slot: PluginFile (folder and path, as for the subtitle hook) and
// File without its Library path (size, quality, languages). Only for a plugin
// caller and only for files inside a folder the owner gave it; links out of
// that folder don't count. A file not found on its disk (in time) is marked
// PluginFileUnknown. Everyone else's Slots stay as they were, and for a plugin
// without a folder the disk is not looked at.
func AddPluginFiles(ctx context.Context, db *sql.DB, slots map[int64][]shows.EpisodeSlot, foldersOf FoldersOf) {
	who, ok := webserver.From(ctx)
	if !ok || !who.IsPlugin() || who.PluginID == "" || foldersOf == nil {
		return
	}
	folderOf := foldersOf(who.PluginID)
	if folderOf == nil {
		return
	}
	var ids []int64
	for _, sl := range slots {
		for _, s := range sl {
			if s.FileID != nil {
				ids = append(ids, *s.FileID)
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	fs, roots, err := mediafiles.PresentFilesWithRoots(ctx, db, ids)
	if err != nil {
		return
	}
	byRoot := map[string][]mediafiles.File{}
	files := map[int64]*mediafiles.File{}
	for i, f := range fs {
		if root, ok := roots[f.VersionID]; ok {
			byRoot[root] = append(byRoot[root], f)
			files[f.ID] = &fs[i]
		}
	}
	// Each Library folder on its own, so one that is away holds up no other.
	var wg sync.WaitGroup
	var mu sync.Mutex
	looked := map[int64]*shows.PluginFile{}
	for root, files := range byRoot {
		wg.Go(func() {
			found := lookFiles(ctx, root, files, folderOf)
			mu.Lock()
			defer mu.Unlock()
			for _, r := range found {
				looked[r.id] = r.pf
			}
		})
	}
	wg.Wait()
	for _, sl := range slots {
		for i := range sl {
			if sl[i].FileID == nil {
				continue
			}
			f := files[*sl[i].FileID]
			if f == nil {
				continue
			}
			if pf, ok := looked[f.ID]; !ok {
				sl[i].PluginFileUnknown = true
			} else if pf != nil {
				sl[i].PluginFile = pf
				if sl[i].File == nil {
					sl[i].File = TrimFile(f)
				}
			}
		}
	}
}
