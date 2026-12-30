package library

import (
	"context"
	"database/sql"
	"maps"
	"os"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// changedMusicFacts gives a music file's facts with its size and modified
// time as they are on disk now, or nil when there is nothing to store. A
// changed file that was checked before is read again; one nobody checked is
// never opened. A file with no stamp yet counts as changed only when its size
// did, so a rescan does not write every track once just to stamp it.
func changedMusicFacts(root string, f mediafiles.File, onDisk os.FileInfo) map[string]any {
	_, stamped := inspectionSize(f.MediaInfo["inspection_size"])
	if f.Size == onDisk.Size() && (!stamped || videoFactsUnchanged(f.MediaInfo, onDisk)) {
		return nil
	}
	full, fi := libraryFile(root, f.RelativePath)
	if fi == nil {
		return nil
	}
	info := maps.Clone(f.MediaInfo)
	if info == nil {
		info = map[string]any{}
	}
	if status, _ := info["inspection_status"].(string); status != "" {
		info, _ = readMusicFacts(full, info)
	}
	info["inspection_size"] = fi.Size()
	info["inspection_modified"] = strconv.FormatInt(fi.ModTime().UnixNano(), 10)
	return info
}

// updateMusicFile stores what changedMusicFacts read.
// The quality and languages stay: the video updates judge them by rules that
// do not fit a track.
func (s *Service) updateMusicFile(ctx context.Context, fileID int64, info map[string]any, by domain.Actor) error {
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		var f mediafiles.File
		if err := database.Get(ctx, tx, "files", fileID, &f); err != nil {
			return err
		}
		f.MediaInfo = info
		if n, ok := inspectionSize(info["inspection_size"]); ok {
			f.Size = n
		}
		return mediafiles.SetFileFactsTx(ctx, tx, f, s.now(), by)
	})
}
