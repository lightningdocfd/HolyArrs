package importer

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"path/filepath"
	"strconv"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// What a plugin that checks finished downloads may answer.
const (
	CheckPass   = "pass"
	CheckReview = "review"
	CheckReject = "reject"
	// CheckWait: a plugin is still working on the download; ask again later.
	CheckWait = "wait"
	// CheckReplace: import the files in Dir in place of the download's.
	CheckReplace = "replace"
)

var errChangedDuringCheck = errors.New("the download changed while a plugin checked it; importing it again")

// errChangedDuringUnpack is the same for the time an archive is unpacked.
var errChangedDuringUnpack = errors.New("the movie or its Library folder changed while the archive was unpacked; importing it again")

// ReviewHeldPrefix starts the reason of a Slot a check held in Review. Import
// again on its card is the person deciding: that import skips the check.
const ReviewHeldPrefix = "held for review by a plugin"

// CheckAsk is one finished download put to the plugins that check imports.
type CheckAsk struct {
	Download domain.Download
	Protocol string
	Kind     string // movie, show or album
	Title    string
	Root     string   // the download's folder on this machine
	Files    []string // full paths of its files
	// Album and Tracks: an album download's album name and the tracks
	// HolyArrs expects, in disc and track order.
	Album  string
	Tracks []CheckTrack
	// Waiting are the plugins that answered wait the last time.
	Waiting []string
	// Import are the files HolyArrs would import as the download stands:
	// the videos and their side files. Empty when some waiting Slot would
	// get nothing.
	Import []string
}

// CheckTrack is one track an album download should hold.
type CheckTrack struct {
	Disc, Number int
	Title        string
	Seconds      int
}

// CheckAnswer is the strictest answer of the plugins asked; Reason says why.
type CheckAnswer struct {
	Answer string
	Reason string
	// Dir holds the replacement files (replace).
	Dir string
	// Waiting are the plugins to wait for (wait).
	Waiting []string
	// Hold (wait): one of them must not be skipped when the wait runs out.
	Hold bool
}

// askCheck puts the download to the plugins and returns the strictest
// answer. It lets the import go on (pass) when nothing is wired, the
// plugin is down or its answer is unusable: that is the plugin's problem,
// raised elsewhere, never a reason to lose the download.
func (im *Importer) askCheck(ctx context.Context, sl mediafiles.Slot, decided bool, d domain.Download, dr domain.Downloader, kind, title, root string, importing []string, by domain.Actor) CheckAnswer {
	if im.Check == nil || decided {
		// A person pressed Import again on a held download: they have decided.
		return CheckAnswer{Answer: CheckPass}
	}
	var files []string
	for _, f := range d.FilesSeen {
		files = append(files, inSameNamedFolder(filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/")))))
	}
	ask := CheckAsk{Download: d, Protocol: dr.Protocol, Kind: kind, Title: title, Root: root, Files: files, Import: importing}
	if kind == "album" {
		ask.Album, ask.Tracks = albumTracks(ctx, im.Store.Read(), sl.ItemID)
	}
	w := waitingFrom(ctx)
	if !w.giveUp {
		ask.Waiting = w.plugins
	}
	ans := im.Check(ctx, ask)
	if ans.Answer == CheckWait && w.giveUp {
		if ans.Hold {
			return CheckAnswer{Answer: CheckReview, Reason: ans.Reason}
		}
		return CheckAnswer{Answer: CheckPass}
	}
	return ans
}

// checkBeforeImport runs the plugin check for a download about to be
// imported. handled is true when it ended the import: the files stay
// where they are and the Slot goes to Review (review) or the Release is
// turned down and searched again (reject). repl is set when a plugin handed
// back files to import instead; a ProcessingError says one is still working.
// seen gets the files as they were when the plugins were asked.
func (im *Importer) checkBeforeImport(ctx context.Context, d domain.Download, dr domain.Downloader, sl mediafiles.Slot, kind string, by domain.Actor, seen checkedFiles) (imp *mediafiles.Import, handled bool, repl *replacement, err error) {
	// Ask when any Slot of the download still waits for it, not only the
	// first one: the others of a pack or album may be live while it is not.
	var live []int64
	decided := true // a person let every waiting Slot in after a hold; one that was not held is still asked about
	for _, id := range d.SlotIDs {
		var s mediafiles.Slot
		if mediafiles.LoadSlot(ctx, im.Store.Read(), id, &s) == nil && (s.State == mediafiles.SlotDownloading || s.State == mediafiles.SlotImporting) &&
			(s.ActiveDownloadID == nil || *s.ActiveDownloadID == d.ID) {
			live = append(live, id)
			decided = decided && s.LastReason != nil && strings.HasPrefix(*s.LastReason, ReviewHeldPrefix)
		}
	}
	if len(live) == 0 {
		return nil, false, nil, nil // the import's own checks answer these
	}
	if !im.checkOn() && len(waitingFrom(ctx).plugins) == 0 {
		return nil, false, nil, nil // no plugin would look: skip the plan
	}
	root, ok := domain.MapPath(d.SavePath, dr.PathMap)
	if !ok {
		return nil, false, nil, nil
	}
	// HolyArrs judges the download first, so a plugin only works on files
	// that would be imported and is never blamed for a download's faults.
	importing, left, all := im.importable(ctx, d.ID, live, by)
	for _, f := range d.FilesSeen {
		seen.take([]string{inSameNamedFolder(filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/"))))})
	}
	seen.take(importing)
	if !all {
		importing = []string{}
	}
	ans := im.askCheck(ctx, sl, decided, d, dr, kind, titleOf(ctx, im.Store.Read(), sl.ItemID), root, importing, by)
	if ans.Answer == CheckReview || ans.Answer == CheckReject {
		dropUnpack(root, d.ID) // kept for the plugin; no import follows now
		// Hold or refuse under the files lock, so no other import of this
		// download places files between the Slot reads below and the writes.
		defer im.Store.LockFiles()()
	}
	// A side file that turned up while they looked was never offered to them.
	if (ans.Answer == CheckPass || ans.Answer == CheckReplace) && len(seen) > 0 {
		var now []string
		if ReadSideFiles(ctx, im.Store.Read()).On { // only those can join a download's files
			now, _, _ = im.importable(ctx, d.ID, live, by)
		}
		if !seen.same(now) {
			return nil, false, nil, errChangedDuringCheck
		}
	}
	// A plugin that answered wait may answer from what it saw first: files
	// changed since then were never looked at, so a person decides.
	first := waitingFrom(ctx).files
	if len(first) > 0 && (ans.Answer == CheckPass || ans.Answer == CheckReplace) && !sameMarks(first, seen.marks()) {
		ans = CheckAnswer{Answer: CheckReview, Reason: "the files changed while a plugin worked on them"}
		dropUnpack(root, d.ID)
		defer im.Store.LockFiles()()
	}
	switch ans.Answer {
	case CheckWait:
		if len(first) == 0 {
			first = seen.marks()
		}
		return nil, false, nil, &ProcessingError{Plugins: ans.Waiting, Reason: ans.Reason, Files: first}
	case CheckReplace:
		// A plugin's files that would not do are never a reason to lose the
		// download: the originals are imported as if it had not answered.
		files, err := replacementFiles(ans.Dir)
		if err != nil {
			log.Printf("importer: download %d: the files a plugin handed back cannot be read, so the originals are imported: %v", d.ID, err)
			return nil, false, nil, nil
		}
		r := &replacement{dir: ans.Dir, files: files, left: left}
		if _, _, fills := im.importable(withReplacement(ctx, r), d.ID, live, by); !fills {
			log.Printf("importer: download %d: the files a plugin handed back would not import, so the originals are imported", d.ID)
			return nil, false, nil, nil
		}
		return nil, false, r, nil
	case CheckReview:
		why := ReviewHeldPrefix
		if ans.Reason != "" {
			why += ": " + ans.Reason
		}
		imp = &mediafiles.Import{DownloadID: &d.ID, FromPath: root, Kind: kind, Plan: []mediafiles.PlanStep{}, Result: []mediafiles.PlaceResult{}, Mode: "auto", State: "held"}
		err = im.Store.Write(ctx, func(tx *sql.Tx) error {
			for _, id := range d.SlotIDs {
				var s mediafiles.Slot
				if mediafiles.LoadSlot(ctx, tx, id, &s) != nil || (s.State != mediafiles.SlotDownloading && s.State != mediafiles.SlotImporting) ||
					(s.ActiveDownloadID != nil && *s.ActiveDownloadID != d.ID) {
					continue
				}
				if s.State == mediafiles.SlotDownloading {
					if err := mediafiles.MoveSlotTx(tx, id, mediafiles.SlotImporting, "importing", by); err != nil {
						return err
					}
				}
				if err := mediafiles.MoveSlotTx(tx, id, mediafiles.SlotNeedsADecision, why, by); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return nil, true, nil, err
		}
		for _, id := range d.SlotIDs {
			im.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotNeedsADecision, "reason": why})
		}
		return imp, true, nil, nil
	case CheckReject:
		lie := "a plugin turned the download down"
		if ans.Reason != "" {
			lie += ": " + ans.Reason
		}
		for _, id := range d.SlotIDs {
			var s mediafiles.Slot
			if mediafiles.LoadSlot(ctx, im.Store.Read(), id, &s) != nil || (s.State != mediafiles.SlotDownloading && s.State != mediafiles.SlotImporting) ||
				(s.ActiveDownloadID != nil && *s.ActiveDownloadID != d.ID) {
				continue
			}
			i := &mediafiles.Import{DownloadID: &d.ID, FromPath: root, Kind: kind, Plan: []mediafiles.PlanStep{}, Result: []mediafiles.PlaceResult{}, Mode: "auto", State: "planned"}
			to, err := im.reject(ctx, i, s, d, lie, by, s.FileID != nil, mediafiles.SlotKept(s, false, false))
			if err != nil {
				return i, true, nil, err
			}
			imp = i
			slotID, dlID := s.ID, d.ID
			e := &domain.Event{Actor: by, Kind: "import_rejected", SlotID: &slotID, DownloadID: &dlID, Summary: "Import rejected: " + lie,
				Data: map[string]any{"import_id": i.ID, "release_id": d.ReleaseID, "reason": lie}, GroupKey: "slot:" + strconv.FormatInt(slotID, 10)}
			if im.Store.AddEvent(ctx, e) == nil {
				im.publish("event", e)
			}
			im.publish("slot", map[string]any{"id": s.ID, "state": to, "reason": lie})
			im.publish("import", i)
			if d.ReleaseID != nil && im.OnRejected != nil {
				im.OnRejected(ctx, s.ID)
			}
		}
		if imp == nil {
			return nil, false, nil, nil
		}
		if d.ReleaseID != nil && im.OnDownloadRejected != nil {
			im.OnDownloadRejected(ctx, d.ID)
		}
		return imp, true, nil, nil
	}
	return nil, false, nil, nil
}
