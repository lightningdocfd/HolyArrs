package sources

import (
	"context"
	"database/sql"
	"log"
	"path"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// slotCurrentBatch preloads the files, server copies, and library path for a
// show or album's Slots in a constant number of queries instead of per Slot.
type slotCurrentBatch struct {
	ti            mediafiles.Title
	ver           mediafiles.Version
	pr            mediafiles.PickRules
	files         map[int64]mediafiles.File
	serverUpgrade bool
	serverCopies  map[[2]int]mediafiles.ServerCopy
	// oneByOne: a batch read failed, so each Slot reads its own and one bad
	// row does not make every other Slot look empty.
	oneByOne  bool
	libLoaded bool
	libPath   string
	libErr    error
}

func newSlotCurrentBatch(ctx context.Context, db *sql.DB, ti mediafiles.Title, ver mediafiles.Version, slots []mediafiles.Slot, pr mediafiles.PickRules) slotCurrentBatch {
	b := slotCurrentBatch{ti: ti, ver: ver, pr: pr}
	seenIDs := make(map[int64]struct{}, len(slots))
	var fileIDs []int64
	hasEmpty := false
	for _, sl := range slots {
		if sl.FileID == nil {
			hasEmpty = true
			continue
		}
		if _, ok := seenIDs[*sl.FileID]; !ok {
			seenIDs[*sl.FileID] = struct{}{}
			fileIDs = append(fileIDs, *sl.FileID)
		}
	}
	if len(fileIDs) > 0 {
		fs, err := loadFilesByID(ctx, db, fileIDs)
		if err != nil {
			log.Printf("sources: files of title %d: %v", ti.ID, err)
			b.oneByOne = true
		}
		b.files = fs
	}
	if hasEmpty && (ti.Kind == "movie" || ti.Kind == "show") && mediafiles.UpgradesOverServer(ctx, db, ti.ID) {
		b.serverUpgrade = true
		copies, err := mediafiles.ServerCopies(ctx, db, ti.Kind, ti.TrustedIDs())
		if err != nil {
			log.Printf("sources: server copies of title %d: %v", ti.ID, err)
			b.oneByOne = true
		}
		b.serverCopies = copies
	}
	return b
}

func (b *slotCurrentBatch) of(ctx context.Context, db *sql.DB, it mediafiles.Item, sl mediafiles.Slot) (*mediafiles.Current, bool) {
	if b.oneByOne {
		return currentOfFile(ctx, db, b.ti, sl, b.pr)
	}
	if sl.FileID == nil {
		if !b.serverUpgrade {
			return nil, false
		}
		var season, episode int
		if b.ti.Kind == "show" {
			if it.Numbers.Season != nil {
				season = *it.Numbers.Season
			}
			if it.Numbers.Episode != nil {
				episode = *it.Numbers.Episode
			}
		}
		c, ok := b.serverCopies[[2]int{season, episode}]
		if !ok {
			return nil, false
		}
		return c.Current(b.ti, b.pr.Body), false
	}
	f, ok := b.files[*sl.FileID]
	if !ok || f.State != "present" {
		return nil, false
	}
	name := strings.TrimSuffix(path.Base(f.RelativePath), path.Ext(f.RelativePath))
	if f.ReleaseName != nil && *f.ReleaseName != "" {
		name = *f.ReleaseName
	}
	if cur := mediafiles.CurrentOfOwnedFile(f, name, b.ver, b.ti, b.pr.Body); cur.Step != "" {
		return &cur, true
	}
	if mediafiles.IsMusicRules(b.pr.Body) {
		if word := b.trackFormat(ctx, db, f); word != "" {
			if cur := mediafiles.CurrentOfTrackFile(f, name+" ["+word+"]", b.pr.Body); cur.Step != "" {
				return &cur, true
			}
		}
	}
	return nil, true
}

func (b *slotCurrentBatch) trackFormat(ctx context.Context, db *sql.DB, f mediafiles.File) string {
	ext := strings.ToLower(path.Ext(f.RelativePath))
	switch ext {
	case "":
		return ""
	case ".m4a", ".mka", ".mp4":
		if !b.libLoaded {
			b.libPath, b.libErr = mediafiles.LibraryPathOfVersion(ctx, db, b.ver.ID)
			b.libLoaded = true
		}
		if b.libErr != nil {
			return ""
		}
		info, err := mediafiles.Inspect(filepath.Join(b.libPath, filepath.FromSlash(f.RelativePath)))
		if err != nil {
			return ""
		}
		if l, known := info.Lossless(); known && l {
			return "LOSSLESS"
		}
		return info.AudioWord()
	case ".tak":
		return "LOSSLESS"
	}
	return strings.ToUpper(strings.TrimPrefix(ext, "."))
}

// currentOfFile describes the file a Slot of Title ti holds and whether that file is present.
func currentOfFile(ctx context.Context, db *sql.DB, ti mediafiles.Title, sl mediafiles.Slot, pr mediafiles.PickRules) (*mediafiles.Current, bool) {
	if sl.FileID == nil {
		return currentOfServerCopy(ctx, db, ti, sl.ItemID, pr), false
	}
	var f mediafiles.File
	if err := mediafiles.LoadFile(ctx, db, *sl.FileID, &f); err != nil || f.State != "present" {
		return nil, false
	}
	name := strings.TrimSuffix(path.Base(f.RelativePath), path.Ext(f.RelativePath))
	if f.ReleaseName != nil && *f.ReleaseName != "" {
		name = *f.ReleaseName
	}
	var ver mediafiles.Version
	_ = database.Get(ctx, db, "versions", sl.VersionID, &ver)
	if cur := mediafiles.CurrentOfOwnedFile(f, name, ver, ti, pr.Body); cur.Step != "" {
		return &cur, true
	}
	if mediafiles.IsMusicRules(pr.Body) {
		if word := trackFormat(ctx, db, f); word != "" {
			if cur := mediafiles.CurrentOfTrackFile(f, name+" ["+word+"]", pr.Body); cur.Step != "" {
				return &cur, true
			}
		}
	}
	return nil, true
}

// currentOfServerCopy is the copy a media server holds of the Slot's item,
// for a title added to get better copies than that one.
func currentOfServerCopy(ctx context.Context, db *sql.DB, ti mediafiles.Title, itemID int64, pr mediafiles.PickRules) *mediafiles.Current {
	if (ti.Kind != "movie" && ti.Kind != "show") || !mediafiles.UpgradesOverServer(ctx, db, ti.ID) {
		return nil
	}
	var season, episode int
	if ti.Kind == "show" {
		var it mediafiles.Item
		if mediafiles.LoadItem(ctx, db, itemID, &it) != nil {
			return nil
		}
		if it.Numbers.Season != nil {
			season = *it.Numbers.Season
		}
		if it.Numbers.Episode != nil {
			episode = *it.Numbers.Episode
		}
	}
	c, ok, err := mediafiles.ServerCopyOf(ctx, db, ti.Kind, ti.TrustedIDs(), season, episode)
	if err != nil {
		log.Printf("sources: server copies of title %d: %v", ti.ID, err)
	}
	if !ok {
		return nil
	}
	return c.Current(ti, pr.Body)
}

// trackFormat is the format word of a track file: its extension, or for a file
// that may hold either kind the codec read from its library folder. A lossless
// copy must stay protected however it was named.
func trackFormat(ctx context.Context, db *sql.DB, f mediafiles.File) string {
	ext := strings.ToLower(path.Ext(f.RelativePath))
	switch ext {
	case "":
		return ""
	case ".m4a", ".mka", ".mp4":
		lib, err := mediafiles.LibraryPathOfVersion(ctx, db, f.VersionID)
		if err != nil {
			return ""
		}
		info, err := mediafiles.Inspect(filepath.Join(lib, filepath.FromSlash(f.RelativePath)))
		if err != nil {
			return ""
		}
		if l, known := info.Lossless(); known && l {
			return "LOSSLESS"
		}
		return info.AudioWord()
	case ".tak":
		return "LOSSLESS"
	}
	return strings.ToUpper(strings.TrimPrefix(ext, "."))
}
