package library

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"path"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const rejudgedSetting = "adopted_quality_rejudged"

// RejudgeAdopted runs once per install. Files moved over from the old apps
// were judged by a name reader that took "WEBDL-1080p" for a release group
// and ignored the resolution the file inspection read, so many good copies
// were marked "better copy wanted". It reads each adopted file's quality
// again and lets each Version's Slots swap to match. It returns how many
// Slots changed.
func (s *Service) RejudgeAdopted(ctx context.Context) (int, error) {
	if database.SettingOr(ctx, s.Store.Read(), "this_app", rejudgedSetting, "") != "" {
		return 0, nil
	}
	versionIDs, err := mediafiles.AdoptedVersionIDs(ctx, s.Store.Read())
	if err != nil {
		return 0, err
	}
	changed, err := s.rejudgeVersions(ctx, versionIDs, false, rejudgedSetting)
	if changed > 0 {
		log.Printf("library: read the quality of moved-over files again; %d slots changed", changed)
	}
	return changed, err
}

const codecRejudgedSetting = "inspected_codec_rejudged"

// RejudgeInspectedCodec runs once per install (#1814). The quality of a
// Library file used to take its video codec from the name alone, so a file
// transcoded after download (x264 in the name, HEVC on disk) kept the old
// codec in its stored quality, step and Slot states. It reads the quality
// of every present file the inspection read a codec for again. It returns
// how many Slots changed.
func (s *Service) RejudgeInspectedCodec(ctx context.Context) (int, error) {
	if database.SettingOr(ctx, s.Store.Read(), "this_app", codecRejudgedSetting, "") != "" {
		return 0, nil
	}
	versionIDs, err := mediafiles.InspectedCodecVersionIDs(ctx, s.Store.Read())
	if err != nil {
		return 0, err
	}
	changed, err := s.rejudgeVersions(ctx, versionIDs, true, codecRejudgedSetting)
	if changed > 0 {
		log.Printf("library: judged files by their inspected video codec; %d slots changed", changed)
	}
	return changed, err
}

// RecheckAdoptedPoints corrects files judged before the move assigned
// the imported profile. Run after loading the own traits.
func (s *Service) RecheckAdoptedPoints(ctx context.Context) (int, error) {
	const key = "adopted_points_rechecked"
	if database.SettingOr(ctx, s.Store.Read(), "this_app", key, "") != "" {
		return 0, nil
	}
	ids, err := mediafiles.AdoptedVersionIDs(ctx, s.Store.Read())
	if err != nil {
		return 0, err
	}
	return s.repairVersions(ctx, ids, key, func(tx *sql.Tx, id int64) (int, error) {
		var v mediafiles.Version
		if err := database.Get(ctx, tx, "versions", id, &v); errors.Is(err, database.ErrNotFound) {
			return 0, nil
		} else if err != nil {
			return 0, err
		}
		if !v.IsMain {
			return 0, nil
		}
		var t mediafiles.Title
		if err := database.Get(ctx, tx, "titles", v.TitleID, &t); err != nil {
			return 0, err
		}
		if t.State != "active" || t.WhyAdded != "import" || (t.Kind != "show" && t.Kind != "movie") {
			return 0, nil
		}
		var pr mediafiles.PickRules
		if err := database.Get(ctx, tx, "pick_rules", v.PickRulesID, &pr); err != nil {
			return 0, err
		}
		if pr.Body.Synced == nil || pr.Body.Synced.From != "import" || pr.Body.GoodEnoughPoints == nil {
			return 0, nil
		}
		slots, err := mediafiles.SettledAdoptedSlots(ctx, tx, v.ID)
		if err != nil {
			return 0, err
		}
		changes, err := goodEnoughSlotsTx(ctx, tx, v, t, pr, slots, t.KeepUpToDate, domain.System)
		return len(changes), err
	})
}

// RecheckTrackPoints runs once per install. Good enough points used to be
// counted from the name alone, so a file that reaches them with its audio
// tracks or size stayed marked "better copy wanted". Only marked files are
// judged again: no search starts because of it.
func (s *Service) RecheckTrackPoints(ctx context.Context) (int, error) {
	const key = "track_points_rechecked"
	if database.SettingOr(ctx, s.Store.Read(), "this_app", key, "") != "" {
		return 0, nil
	}
	sets, err := database.Select[mediafiles.PickRules](ctx, s.Store.Read(), "pick_rules", "1=1 ORDER BY id")
	if err != nil {
		return 0, err
	}
	var ids []int64
	for _, p := range sets {
		if p.Body.GoodEnoughPoints == nil {
			continue
		}
		vs, err := mediafiles.VersionIDsWithPickRules(ctx, s.Store.Read(), p.ID)
		if err != nil {
			return 0, err
		}
		for _, v := range vs {
			marked, err := mediafiles.MarkedSlotIDs(ctx, s.Store.Read(), v)
			if err != nil {
				return 0, err
			}
			ids = append(ids, marked...)
		}
	}
	// By Slot, not by Version: a show can have thousands of marked episodes,
	// too many for one write.
	return s.repairVersions(ctx, ids, key, func(tx *sql.Tx, id int64) (int, error) {
		var sl mediafiles.Slot
		if err := database.Get(ctx, tx, "slots", id, &sl); errors.Is(err, database.ErrNotFound) {
			return 0, nil
		} else if err != nil {
			return 0, err
		}
		var v mediafiles.Version
		if err := database.Get(ctx, tx, "versions", sl.VersionID, &v); err != nil {
			return 0, err
		}
		var t mediafiles.Title
		if err := database.Get(ctx, tx, "titles", v.TitleID, &t); err != nil {
			return 0, err
		}
		var pr mediafiles.PickRules
		if err := database.Get(ctx, tx, "pick_rules", v.PickRulesID, &pr); err != nil {
			return 0, err
		}
		return clearMarksTx(ctx, tx, v, t, pr, []mediafiles.Slot{sl}, domain.System)
	})
}

// clearMarksTx clears the mark of the Slots whose File is good enough after all,
// and does nothing else: no search starts, and a File still short stays as it
// is. A Slot that looks for a copy of a File gone from disk keeps looking.
func clearMarksTx(ctx context.Context, tx *sql.Tx, v mediafiles.Version, t mediafiles.Title, pr mediafiles.PickRules, slots []mediafiles.Slot, by domain.Actor) (int, error) {
	changed := 0
	for _, sl := range slots {
		looks := sl.State == mediafiles.SlotBetterWanted
		if sl.FileID == nil || sl.GoodEnough && !looks {
			continue
		}
		var f mediafiles.File
		if err := database.Get(ctx, tx, "files", *sl.FileID, &f); err != nil || !slotGoodTx(ctx, tx, v, t, pr, sl, f) {
			continue
		}
		rests := looks && f.State == "present"
		if sl.GoodEnough && !rests {
			continue
		}
		if rests {
			if err := mediafiles.MoveSlotTx(tx, sl.ID, mediafiles.SlotInLibrary, "the points of its file were counted again", by); err != nil {
				return 0, err
			}
		}
		if err := mediafiles.MarkSlotGoodTx(tx, sl.ID); err != nil {
			return 0, err
		}
		changed++
	}
	return changed, nil
}

// rejudgeVersions reads the quality of each Version's files again (adopted
// ones only unless all), then marks the setting done.
func (s *Service) rejudgeVersions(ctx context.Context, versionIDs []int64, all bool, setting string) (int, error) {
	return s.repairVersions(ctx, versionIDs, setting, func(tx *sql.Tx, id int64) (int, error) {
		return rejudgeVersionTx(ctx, tx, id, all, domain.System)
	})
}

// repairVersions runs repair on each Version (or Slot) id, 50 in a write, then
// marks the setting done.
func (s *Service) repairVersions(ctx context.Context, versionIDs []int64, setting string, repair func(*sql.Tx, int64) (int, error)) (int, error) {
	changed := 0
	// Small writes, so the app stays responsive on a large Library.
	for start := 0; start < len(versionIDs); start += 50 {
		batch := versionIDs[start:min(start+50, len(versionIDs))]
		err := s.Store.Write(ctx, func(tx *sql.Tx) error {
			for _, id := range batch {
				n, err := repair(tx, id)
				if err != nil {
					return err
				}
				changed += n
			}
			return nil
		})
		if err != nil {
			return changed, err
		}
	}
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		return database.PutSetting(tx, "this_app", setting, time.Now().UTC().Format(time.RFC3339), domain.System, time.Now())
	})
	return changed, err
}

// rejudgeVersionTx stores the quality read again from each adopted file of
// a Version (every present file when all), then swaps its Slots' states to
// match.
func rejudgeVersionTx(ctx context.Context, tx *sql.Tx, versionID int64, all bool, by domain.Actor) (int, error) {
	var v mediafiles.Version
	if err := database.Get(ctx, tx, "versions", versionID, &v); err != nil {
		return 0, nil
	}
	var t mediafiles.Title
	if err := database.Get(ctx, tx, "titles", v.TitleID, &t); err != nil {
		return 0, nil
	}
	files, err := database.Select[mediafiles.File](ctx, tx, "files", "version_id = ?", versionID)
	if err != nil {
		return 0, err
	}
	for _, f := range files {
		if (!all && f.Origin != "adopted") || f.State != "present" || f.ReleaseName == nil || *f.ReleaseName == "" {
			continue
		}
		p := releasename.Parse(mediafiles.JudgeName(*f.ReleaseName, f.MediaInfo), releasename.Hints{Size: f.Size, Show: t.Kind == "show"})
		q := mediafiles.QualityOf(p, f.MediaInfo)
		q.Audio = f.Quality.Audio
		if q.Resolution == f.Quality.Resolution && q.Source == f.Quality.Source && q.Codec == f.Quality.Codec {
			continue
		}
		f.Quality = q
		if f.MediaInfo == nil {
			f.MediaInfo = map[string]any{}
		}
		f.MediaInfo["step"] = mediafiles.StepFor(p)
		if err := database.Update(tx, "files", &f, by); err != nil {
			return 0, err
		}
	}
	ch, err := goodEnoughTx(ctx, tx, v, t.KeepUpToDate, by)
	return len(ch), err
}

// OldRelease is what the old app recorded of the release one of its files
// came from: the name it was downloaded as (Sonarr's and Radarr's scene
// name), its release group and its indexer flags.
type OldRelease struct {
	Name  string `json:"name,omitempty"`
	Group string `json:"group,omitempty"`
	// Flags are its indexer flags (mediafiles.IndexerFlags).
	Flags []string `json:"flags,omitempty"`
}

// SetRecordedFiles stores what the old app recorded for each of a title's
// present files (by file base name): the quality, and for an adopted file
// the release it came from. It reads each file's quality again and lets
// the title's Slots swap to match. It returns how many files it updated. A
// move calls it for titles it adopts and for titles already here, so
// moving again after reading the old app updates them.
func (s *Service) SetRecordedFiles(ctx context.Context, titleID int64, qualities map[string]string, releases map[string]OldRelease, by domain.Actor) (int, error) {
	return s.setRecordedFiles(ctx, titleID, 0, qualities, releases, by)
}

// SetVersionRecordedFiles is SetRecordedFiles for one Version of the
// title. A 1080p and a 4K copy often share a file name, so what one old
// app recorded must reach only the copy it came from.
func (s *Service) SetVersionRecordedFiles(ctx context.Context, titleID, versionID int64, qualities map[string]string, releases map[string]OldRelease, by domain.Actor) (int, error) {
	return s.setRecordedFiles(ctx, titleID, versionID, qualities, releases, by)
}

// setRecordedFiles does both; versionID 0 means every Version.
func (s *Service) setRecordedFiles(ctx context.Context, titleID, versionID int64, qualities map[string]string, releases map[string]OldRelease, by domain.Actor) (int, error) {
	if len(qualities) == 0 && len(releases) == 0 {
		return 0, nil
	}
	updated := 0
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		versions, err := database.Select[mediafiles.Version](ctx, tx, "versions", "title_id = ? AND (? = 0 OR id = ?)", titleID, versionID, versionID)
		if err != nil {
			return err
		}
		for _, v := range versions {
			files, err := database.Select[mediafiles.File](ctx, tx, "files", "version_id = ?", v.ID)
			if err != nil {
				return err
			}
			for _, f := range files {
				if f.State != "present" {
					continue
				}
				changed := takeOldRelease(&f, releases[path.Base(f.RelativePath)])
				if q := qualities[path.Base(f.RelativePath)]; q != "" {
					if old, _ := f.MediaInfo[mediafiles.RecordedQualityKey].(string); old != q {
						if f.MediaInfo == nil {
							f.MediaInfo = map[string]any{}
						}
						f.MediaInfo[mediafiles.RecordedQualityKey] = q
						changed = true
					}
				}
				if !changed {
					continue
				}
				if err := database.Update(tx, "files", &f, by); err != nil {
					return err
				}
				updated++
			}
			if _, err := rejudgeVersionTx(ctx, tx, v.ID, false, by); err != nil {
				return err
			}
		}
		return nil
	})
	return updated, err
}

// takeOldRelease gives an adopted File the release the old app recorded
// for it, and says whether it changed anything. The old app's scene name
// becomes the release name only while the File's release name is its own
// file name (as adoption sets it) or empty: a name HolyArrs took from a
// Release it downloaded is kept. The group is set only when the File has
// none or the rest of an ID tag: the old app's, else the one its new release
// name names. The flags are taken only when the File has none.
func takeOldRelease(f *mediafiles.File, r OldRelease) bool {
	if f.Origin != "adopted" || r.Name == "" && r.Group == "" && len(r.Flags) == 0 {
		return false
	}
	changed := false
	if len(r.Flags) > 0 && len(mediafiles.SourceFlags(f.MediaInfo)) == 0 {
		if f.MediaInfo == nil {
			f.MediaInfo = map[string]any{}
		}
		f.MediaInfo[mediafiles.SourceFlagsKey] = r.Flags
		changed = true
	}
	base := strings.TrimSuffix(path.Base(f.RelativePath), path.Ext(f.RelativePath))
	if r.Name != "" && (f.ReleaseName == nil || *f.ReleaseName == "" || *f.ReleaseName == base) && r.Name != base {
		name := r.Name
		f.ReleaseName = &name
		changed = true
	}
	if f.Group == nil || *f.Group == "" || releasename.IsIDTagGroup(*f.Group) {
		g := r.Group
		if releasename.IsIDTagGroup(g) {
			g = ""
		}
		if g == "" && f.ReleaseName != nil {
			g = releasename.Parse(*f.ReleaseName, releasename.Hints{}).Group.Value
		}
		if g != "" {
			f.Group = &g
			changed = true
		}
	}
	return changed
}
