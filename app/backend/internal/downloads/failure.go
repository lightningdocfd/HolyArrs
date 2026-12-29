package downloads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

const (
	// Caps for walking a finished download on disk, so a huge or deeply nested tree cannot stall a sync.
	walkMaxFiles = 10000
	walkMaxDepth = 6
)

// ErrNotActive means the download already ended, so there is nothing to fail or remove.
var ErrNotActive = errors.New("this download is not active any more")

// dangerousExt lists file types that run code when opened. A Release with one is treated as malware, not media.
var dangerousExt = map[string]bool{".exe": true, ".scr": true, ".bat": true, ".cmd": true, ".com": true, ".pif": true, ".vbs": true,
	".js": true, ".jar": true, ".msi": true, ".ps1": true, ".lnk": true, ".apk": true, ".hta": true, ".wsf": true, ".wsh": true,
	".vbe": true, ".jse": true, ".msc": true, ".cpl": true, ".scf": true, ".reg": true, ".dll": true, ".sh": true, ".appimage": true}

// archiveExt lists archive types. They are only suspect on a torrent with no media and nothing big enough to unpack.
var archiveExt = map[string]bool{".zip": true, ".rar": true, ".7z": true, ".gz": true, ".tar": true, ".zipx": true, ".cab": true, ".arj": true}

// RemoveChoice is what the user picked when removing a download.
type RemoveChoice struct {
	DeleteFiles bool `json:"delete_files"`
	TurnDown    bool `json:"turn_down"`
	SearchAgain bool `json:"search_again"`
	// InClient is what happens in the Downloader: "remove" (with its files)
	// or "leave". Empty keeps the old way: removed, files as DeleteFiles says.
	InClient string `json:"in_client,omitempty"`
}

// stays reports whether the download stays in the Downloader.
func (c RemoveChoice) stays() bool {
	return c.InClient == InClientLeave
}

// The Remove dialog's choices for the Downloader.
const (
	InClientRemove = "remove"
	InClientLeave  = "leave"
)

// MarkFailed fails an active download by hand. who is shown in the reason.
func (m *Manager) MarkFailed(ctx context.Context, downloadID int64, by domain.Actor, who string) error {
	var d domain.Download
	if err := database.Get(ctx, m.Store.Read(), "downloads", downloadID, &d); err != nil {
		return err
	}
	if !isActive(d.State) {
		return ErrNotActive
	}
	var dr domain.Downloader
	if err := database.Get(ctx, m.Store.Read(), "downloaders", d.DownloaderID, &dr); err != nil {
		return err
	}
	next := d
	next.State = "failed"
	reason := "marked failed"
	if who != "" {
		reason += " by " + who
	}
	next.StateReason = &reason
	if !m.failed(ctx, dr, d, next, m.settings(ctx), by) {
		return ErrNotActive
	}
	return nil
}

// Discard removes a rejected download and its files from the client, only when the remove-failed setting is on. A download the client no longer has counts as done.
// It never acts once an import of it placed files or was cut short placing them (mediafiles.ImportRefused).
// A torrent is not cut short before its seeding goal, which would count against the person on a private
// tracker: it is marked for Remove after seeding, which removes it with its files once seeding is done.
func (m *Manager) Discard(ctx context.Context, downloadID int64) error {
	if !m.settings(ctx).removeFailed {
		return nil
	}
	var d domain.Download
	if err := database.Get(ctx, m.Store.Read(), "downloads", downloadID, &d); err != nil {
		return err
	}
	var dr domain.Downloader
	if err := database.Get(ctx, m.Store.Read(), "downloaders", d.DownloaderID, &dr); err != nil {
		return err
	}
	if ok, err := mediafiles.ImportRefused(ctx, m.Store.Read(), d.ID, d.SlotIDs); err != nil || !ok {
		return err
	}
	if dr.Protocol == "torrent" {
		return m.seedThenRemove(ctx, dr, d)
	}
	e, _, err := m.engineToRemove(ctx, dr, &d)
	if e == nil {
		return err
	}
	if err := e.Remove(ctx, d.ExternalID, true); err != nil && !errors.Is(err, ErrNotFound) {
		m.event(ctx, &d, "download_not_removed", fmt.Sprintf("Could not remove the rejected download from %s: %v", dr.Name, firstLine(err.Error())))
		return err
	}
	m.event(ctx, &d, "download_removed", "Removed the rejected download from "+dr.Name)
	return nil
}

// seedThenRemove marks a rejected torrent for Remove after seeding and says so in History.
func (m *Manager) seedThenRemove(ctx context.Context, dr domain.Downloader, d domain.Download) error {
	var marked bool
	if err := m.Store.Write(ctx, func(tx *sql.Tx) (err error) {
		marked, err = markRefusedTx(tx, d.ID)
		return err
	}); err != nil || !marked {
		return err
	}
	said := "Kept in " + dr.Name + " to finish seeding; it is removed with its files once seeding is done"
	if dr.AfterImport != "remove" {
		said = "Kept in " + dr.Name + " to seed: this Downloader keeps torrents after seeding, so remove it by hand when you like"
	}
	m.event(ctx, &d, "download_changed", said)
	return nil
}

// Remove ends an active download at the user's request. The row and slots change first and the client call comes after, so a client that is down cannot block the user; a retry is queued through removal_pending.
// TurnDown also rejects the Release. With SearchAgain the slots stay failed and OnFailed looks for another Release; otherwise they go back to wanted.
func (m *Manager) Remove(ctx context.Context, downloadID int64, c RemoveChoice, by domain.Actor, who string) error {
	_, err := m.RemoveSaid(ctx, downloadID, c, by, who)
	return err
}

// RemoveSaid is Remove that also returns the Downloader's refusal in words, or "".
func (m *Manager) RemoveSaid(ctx context.Context, downloadID int64, c RemoveChoice, by domain.Actor, who string) (string, error) {
	var d domain.Download
	if err := database.Get(ctx, m.Store.Read(), "downloads", downloadID, &d); err != nil {
		return "", err
	}
	if d.State == "cleaned" {
		// Already removed here: only a removal still waiting on the
		// Downloader is asked again, with the files as now chosen.
		if c.stays() {
			return "", ErrNotActive
		}
		note, err := m.RetryRemoval(ctx, d.ID, c.DeleteFiles)
		if errors.Is(err, ErrNoRemoval) {
			err = ErrNotActive
		}
		return note, err
	}
	// A finished download whose Downloader was removed may go too: nothing
	// else can end it. Only HolyArrs' own record changes then.
	dr, gone, err := m.downloaderGone(ctx, d.DownloaderID)
	if err != nil {
		return "", err
	}
	// A finished download on a Downloader HolyArrs may change goes too: the
	// person stops its seeding or clears it, and the Library copy stays.
	// A failed one goes too, so a job the Downloader or another tool already
	// dropped does not stay on the list for good. Only HolyArrs' own
	// record changes then when HolyArrs may not change that Downloader.
	removable := func(state string) bool { return isActive(state) || finishedState(state) || state == "failed" }
	if !removable(d.State) {
		return "", ErrNotActive
	}
	// On a Downloader HolyArrs may only read, an ended job leaves only
	// HolyArrs: its record ends and the job is hidden from Downloads, while
	// the Downloader keeps it (#2547).
	hide := false
	if !gone && readOnlyFor(dr) && (d.State == "failed" || finishedState(d.State)) {
		if finishedState(d.State) {
			if err := m.doneSettled(ctx, d, &c); err != nil {
				return "", err
			}
		}
		gone, hide = true, d.ExternalID != ""
		c.InClient, c.DeleteFiles = InClientLeave, false
	}
	// A running download on a Downloader HolyArrs may only read stays:
	// removing it here would end HolyArrs' record while it goes on there.
	if isActive(d.State) && !gone && readOnlyFor(dr) {
		return "", ErrDownloaderReadOnly
	}
	switch c.InClient {
	case InClientRemove:
		c.DeleteFiles = true
	case InClientLeave:
		// The job is the person's now: it stays off Downloads as well, or it
		// would come back there as a job from outside.
		c.DeleteFiles, hide = false, hide || !gone && d.ExternalID != ""
	}
	// Nothing is left there when the Downloader no longer has it.
	hide = hide && !m.jobGone(ctx, d)
	kept, later := "", false
	if finishedState(d.State) && !gone {
		if err := m.doneRemovable(ctx, dr, d, &c); err != nil {
			return "", err
		}
		if c.DeleteFiles {
			if kept, later = m.doneKeepWhy(ctx, dr, d); kept != "" {
				c.DeleteFiles = false
			}
		}
	} else if c.DeleteFiles && !gone && d.ExternalID != "" {
		// A cross-seed twin still in the client keeps the files.
		if e, err := m.engine(ctx, dr); err == nil {
			// A client that cannot list now is asked again when the removal is retried.
			if kept = m.sharedKeep(ctx, e, dr, []string{d.ExternalID})[d.ExternalID]; kept == cantCheckShared || kept == cantReach(dr) {
				kept = ""
			} else if kept != "" {
				c.DeleteFiles = false
			}
		}
	}
	reason := "removed"
	if who != "" {
		reason += " by " + who
	}
	next := d
	next.State, next.StateReason, next.Speed, next.UpSpeed, next.Seeds, next.Peers, next.ETA = "cleaned", &reason, 0, 0, 0, 0, nil
	cleanNow := m.now()
	next.CleanedAt = &cleanNow
	if d.State == "failed" && d.StateReason != nil && strings.HasPrefix(*d.StateReason, "dangerous files") {
		// Its Release stays blocked: the dangerous-files check reads this reason.
		next.StateReason = d.StateReason
	}
	search := c.TurnDown && c.SearchAgain
	var moved, freed []int64
	rest := map[int64]mediafiles.SlotState{}
	err = m.Store.Write(ctx, func(tx *sql.Tx) error {
		moved, freed = nil, nil
		// Read the state again inside the write so an earlier sync that ended the download wins.
		cur, err := asStoredTx(tx, &next)
		if err != nil {
			return err
		}
		if !removable(cur) {
			return ErrNotActive
		}
		if err := database.Update(tx, "downloads", &next, by); err != nil {
			return err
		}
		if hide {
			if err := hideItem(tx, d.DownloaderID, d.ExternalID, database.FormatTime(cleanNow)); err != nil {
				return err
			}
		}
		if err := settleRemovalTx(tx, d.ID, c, gone, later); err != nil {
			return err
		}
		if c.TurnDown && next.ReleaseID != nil {
			if err := sources.TurnDownWholeTx(tx, *next.ReleaseID, "the download was "+reason, by); err != nil {
				return err
			}
		}
		for _, sid := range next.SlotIDs {
			var state string
			var active, file sql.NullInt64
			if err := tx.QueryRow("SELECT state, active_download_id, file_id FROM slots WHERE id = ?", sid).Scan(&state, &active, &file); err != nil {
				continue
			}
			if !active.Valid || active.Int64 != d.ID {
				continue
			}
			// Clearing a failed download lets go of a Slot that has left it behind for
			// another Release, unless the person picks the next one (Block it only).
			if cur == "failed" && state != string(mediafiles.SlotDownloading) && state != string(mediafiles.SlotStalled) && state != string(mediafiles.SlotImporting) && state != string(mediafiles.SlotNeedsADecision) {
				if search || !c.TurnDown {
					if err := mediafiles.ClearSlotDownloadTx(tx, sid); err != nil {
						return err
					}
				}
				continue
			}
			if state == string(mediafiles.SlotNeedsADecision) {
				// An import waiting in Review goes with its download (#1070).
				to, err := releaseDecisionTx(tx, sid, reason, by)
				if err != nil {
					return err
				}
				rest[sid] = to
				if search && to != mediafiles.SlotInLibrary {
					moved = append(moved, sid)
				} else {
					freed = append(freed, sid)
				}
				continue
			}
			if state != string(mediafiles.SlotDownloading) && state != string(mediafiles.SlotStalled) {
				continue
			}
			if err := mediafiles.MoveSlotTx(tx, sid, mediafiles.SlotFailed, reason, by); err != nil {
				return err
			}
			if !search {
				to := mediafiles.SlotWanted
				if file.Valid {
					to = mediafiles.SlotBetterWanted
				}
				if err := mediafiles.MoveSlotTx(tx, sid, to, reason, by); err != nil {
					return err
				}
				rest[sid] = to
			}
			moved = append(moved, sid)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	m.publish("download", next)
	said := "Download " + reason
	extra := map[string]any{"delete_files": c.DeleteFiles, "left": hide}
	if kept != "" {
		said += "; its files were kept: " + kept
		extra["kept"] = kept
	}
	note := ""
	if later {
		// Nothing is removed yet: History says so now and says what
		// happened to the files once the later try works.
		note = dr.Name + " is not answering right now; HolyArrs tries again on the next sync"
		m.event(ctx, &next, "download_not_removed", note)
	} else {
		m.eventWith(ctx, &next, "download_removed", said, extra)
	}
	switch {
	case gone || later:
	case c.InClient == InClientLeave:
	default:
		note = m.removeFromClient(ctx, dr, d.ID, &next, c.DeleteFiles)
	}
	for _, sid := range freed {
		m.publish("slot", map[string]any{"id": sid, "state": rest[sid], "reason": reason})
	}
	for _, sid := range moved {
		if search {
			st, ok := rest[sid]
			if !ok {
				st = mediafiles.SlotFailed
			}
			m.publish("slot", map[string]any{"id": sid, "state": st, "reason": reason})
			if m.OnFailed != nil {
				m.OnFailed(ctx, sid)
			}
			continue
		}
		m.publish("slot", map[string]any{"id": sid, "state": rest[sid], "reason": reason})
	}
	return note, nil
}

// removeFromClient asks the Downloader to drop a removed download; a failure
// stays in removal_pending and is asked again later, unless the Downloader
// refused it outright (see removalRefused).
// It returns that refusal, or why the job stays there, in words, or "".
func (m *Manager) removeFromClient(ctx context.Context, dr domain.Downloader, id int64, next *domain.Download, deleteFiles bool) string {
	e, left, err := m.engineToRemove(ctx, dr, next)
	if e != nil {
		err = e.Remove(ctx, next.ExternalID, deleteFiles)
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		if why := refusal(err); why != "" {
			return m.removalRefused(ctx, next, dr, why, deleteFiles)
		}
		m.removalLater(ctx, id, "")
		summary := fmt.Sprintf("Could not remove the download from %s: %v; HolyArrs tries again on the next sync", dr.Name, firstLine(err.Error()))
		if errors.Is(err, outbound.ErrSuppressed) {
			summary = dr.Name + " is not answering right now; HolyArrs tries again on the next sync"
		}
		m.event(ctx, next, "download_not_removed", summary)
		return summary
	}
	m.removalDone(ctx, id)
	return left
}

// dangerous returns names of files that run code or hide their type. The bidi control characters reverse text, so a name can look like a harmless extension.
func dangerous(files []File) []string {
	var bad []string
	for _, f := range files {
		name := path.Base(strings.ReplaceAll(f.Name, `\`, "/"))
		ext := strings.ToLower(path.Ext(strings.TrimRight(name, ". ")))
		if dangerousExt[ext] || strings.ContainsAny(name, "‭‮⁦⁧⁨⁩") {
			bad = append(bad, name)
		}
	}
	return bad
}

// passwordNote spots the text file fake Releases ship to ask for a password.
func passwordNote(name string) bool {
	low := strings.ToLower(name)
	ext := path.Ext(low)
	return (ext == ".txt" || ext == ".html" || ext == ".htm") && strings.Contains(low, "password")
}

// shortcut spots internet shortcuts, a common way to point at a scam page.
func shortcut(name string) bool {
	ext := path.Ext(strings.ToLower(name))
	return ext == ".url" || ext == ".webloc"
}

// hasMedia reports whether any file is real media of a plausible size. Tiny samples do not count.
func hasMedia(files []File) bool {
	for _, f := range files {
		name := path.Base(strings.ReplaceAll(f.Name, `\`, "/"))
		ext := path.Ext(strings.TrimRight(name, ". "))
		switch {
		case importer.IsAudio(ext) && f.Size >= mediafiles.MinTrack:
			return true
		case (importer.IsVideo(ext) || importer.IsMedia(ext) && !importer.IsAudio(ext)) && f.Size >= mediafiles.MinVideo:
			return true
		}
	}
	return false
}

// shortcuts returns the names of internet shortcut files.
func shortcuts(files []File) []string {
	var out []string
	for _, f := range files {
		if name := path.Base(strings.ReplaceAll(f.Name, `\`, "/")); shortcut(name) {
			out = append(out, name)
		}
	}
	return out
}

// fakeFiles returns the names that make a Release look fake. Shortcuts are fine next to real media. Archives only count on a torrent with no media and no archive set big enough to unpack, since Usenet unpacks them itself.
func fakeFiles(files []File, protocol string) []string {
	bad := dangerous(files)
	media := hasMedia(files)
	unpackable := archiveSetSize(files) >= mediafiles.MinVideo
	var archives []string
	for _, f := range files {
		name := path.Base(strings.ReplaceAll(f.Name, `\`, "/"))
		ext := strings.ToLower(path.Ext(strings.TrimRight(name, ". ")))
		switch {
		case passwordNote(name):
			bad = append(bad, name)
		case shortcut(name):
			if !media {
				bad = append(bad, name)
			}
		case archiveExt[ext] || isRarPart(ext):
			archives = append(archives, name)
		}
	}
	if protocol == "torrent" && !media && !unpackable && len(archives) > 0 {
		bad = append(bad, archives...)
	}
	return bad
}

// archiveSetSize adds up the size of all archive parts.
func archiveSetSize(files []File) int64 {
	var n int64
	for _, f := range files {
		name := path.Base(strings.ReplaceAll(f.Name, `\`, "/"))
		ext := strings.ToLower(path.Ext(strings.TrimRight(name, ". ")))
		if k, _ := importer.ArchiveKind(name); ext == ".rar" || isRarPart(ext) || k != "" {
			n += f.Size
		}
	}
	return n
}

// isRarPart matches old style rar parts such as .r00 to .r99.
func isRarPart(ext string) bool {
	return len(ext) == 4 && ext[1] == 'r' && ext[2] >= '0' && ext[2] <= '9' && ext[3] >= '0' && ext[3] <= '9'
}

// fakeReason words the failure reason for a fake or dangerous Release.
func fakeReason(files []File, protocol string) string {
	if d := dangerous(files); len(d) > 0 {
		return "dangerous files: " + firstNames(d)
	}
	return "fake files instead of the media: " + strings.Join(fakeFiles(files, protocol), ", ")
}

// failed ends a download as failed or vanished and moves its slots. A failed download always replaces the Release; a vanished one only when the setting says so, else the slot waits for a user decision.
// It returns false when the download had already ended.
func (m *Manager) failed(ctx context.Context, dr domain.Downloader, old, next domain.Download, st settings, by domain.Actor) bool {
	reason := "failed"
	if next.StateReason != nil {
		reason = *next.StateReason
	}
	next.Speed, next.UpSpeed, next.Seeds, next.Peers, next.ETA = 0, 0, 0, 0, nil
	// replace is false for a vanished download when the user chose not to replace those.
	replace := next.State == "failed" || st.replaceVanished
	stalled := next.State == "failed" && strings.HasPrefix(reason, StallPrefix)
	var moved []int64
	stalls := 0
	err := m.Store.Write(ctx, func(tx *sql.Tx) error {
		cur, err := asStoredTx(tx, &next)
		if err != nil {
			return err
		}
		if !isActive(cur) && !(st.unpacked && finishedState(cur)) {
			return ErrNotActive
		}
		if err := database.Update(tx, "downloads", &next, by); err != nil {
			return err
		}
		if stalled && next.ReleaseID != nil {
			// The next send of this Release waits longer for each stall in a row.
			var rel domain.Release
			if err := database.Get(ctx, tx, "releases", *next.ReleaseID, &rel); err == nil {
				if stalls, err = m.addStallsTx(tx, rel, next); err != nil {
					return err
				}
			}
		}
		if replace && !stalled && next.ReleaseID != nil {
			// Turned down already, by a person or an import: that reason stays. The
			// failure counts for every Slot, so a turn-down for some no longer limits it.
			if _, err := tx.Exec(`UPDATE releases SET state = 'turned_down', hold_until = NULL,
				verdict = json_remove(CASE WHEN state = 'turned_down' AND json_extract(verdict, '$.turned_down_reason') IS NOT NULL THEN verdict
					ELSE json_set(COALESCE(verdict, '{}'), '$.turned_down_reason', ?) END, '$.turned_down_slot_ids'), updated_at = ? WHERE id = ?`,
				turnedDownWhy(next.State, reason), database.FormatTime(m.now()), *next.ReleaseID); err != nil {
				return err
			}
		}
		for _, sid := range next.SlotIDs {
			var state string
			var active sql.NullInt64
			if err := tx.QueryRow("SELECT state, active_download_id FROM slots WHERE id = ?", sid).Scan(&state, &active); err != nil {
				continue
			}
			if !active.Valid || active.Int64 != old.ID || (state != string(mediafiles.SlotDownloading) && state != string(mediafiles.SlotStalled) &&
				!(st.unpacked && state == string(mediafiles.SlotImporting))) {
				continue
			}
			if err := mediafiles.MoveSlotTx(tx, sid, mediafiles.SlotFailed, reason, by); err != nil {
				return err
			}
			if !replace {
				if err := waitNotReplacedTx(tx, sid, reason, by); err != nil {
					return err
				}
			}
			moved = append(moved, sid)
		}
		return nil
	})
	if err != nil {
		return false
	}
	m.publish("download", next)
	kind := "download_failed"
	if next.State == "vanished" {
		kind = "download_vanished"
	}
	summary := "Download failed: " + reason
	if next.State == "vanished" {
		// The person removed it in the Downloader: not worded as a failure.
		summary = upperFirst(reason)
	}
	var extra map[string]any
	if stalled {
		summary = "Download stalled: " + reason + ". The Downloader or its VPN may be offline. Files kept; searching again, and this Release can be picked again"
		if stalls > 1 {
			days := int(mediafiles.StallWait(stalls) / (24 * time.Hour))
			summary = fmt.Sprintf("Download stalled %d times in a row: %s. The Downloader or its VPN may be offline. Files kept; this Release waits %d days before it is sent again",
				stalls, reason, days)
			extra = map[string]any{"stall_count": stalls}
		}
	}
	m.eventWith(ctx, &next, kind, summary, extra)
	// Only a torrent has anything to seed; a stalled Usenet job is removed whatever the setting says.
	leave := next.State == "failed" && st.removeFailed && !st.removeStalled && dr.Protocol == "torrent" && (stalled || st.deadRule)
	if leave {
		m.event(ctx, &next, "download_changed", "Left in "+dr.Name+" to keep seeding (Remove stalled and dead torrents is off)")
	}
	if next.State == "failed" && st.removeFailed && !leave {
		if e, _, _ := m.engineToRemove(ctx, dr, &next); e != nil {
			// Keep the files when a torrent client itself reported the failure, so the user can look at them.
			// Usenet failures leave broken chunks in the client's incomplete folder once the history entry is removed.
			// A stall keeps them too: the download may only have paused.
			clientKept := strings.HasPrefix(reason, clientSaysPrefix) && dr.Protocol != "usenet"
			deleteFiles, kept := !clientKept && !stalled, ""
			if deleteFiles {
				if kept = m.sharedKeep(ctx, e, dr, []string{next.ExternalID})[next.ExternalID]; kept != "" {
					deleteFiles = false
				}
			}
			err := e.Remove(ctx, next.ExternalID, deleteFiles)
			if deleteFiles && errors.Is(err, ErrNotSupported) {
				// A Downloader that cannot delete files still drops the failed job.
				err = e.Remove(ctx, next.ExternalID, false)
			}
			if err != nil && !errors.Is(err, ErrNotFound) {
				m.event(ctx, &next, "download_not_removed", fmt.Sprintf("Could not remove the failed download from %s: %v", dr.Name, firstLine(err.Error())))
			} else {
				if kept != "" {
					why := kept
					m.event(ctx, &next, "download_changed", "Download removed; its files were kept: "+why)
				}
				m.letGo(ctx, dr.ID, next.ExternalID)
			}
		}
	}
	for _, sid := range moved {
		state := mediafiles.SlotFailed
		if !replace {
			state = mediafiles.SlotNeedsADecision
		}
		m.publish("slot", map[string]any{"id": sid, "state": state, "reason": reason})
		if replace && m.OnFailed != nil {
			m.OnFailed(ctx, sid)
		}
	}
	return true
}

// failDead fails a download the dead or crawling torrent rule caught. Like a
// stall, the Release is turned down and the Slots are searched again.
func (m *Manager) failDead(ctx context.Context, dr domain.Downloader, d domain.Download, reason string, st settings) {
	next := d
	next.State, next.StateReason = "failed", &reason
	st.deadRule = true
	m.failed(ctx, dr, d, next, st, domain.System)
}

// readFinished finds the final files of a finished job. It reads the disk
// through the path maps and only walks folders inside the save root or the
// mapped roots, so a client cannot point HolyArrs at a folder of other files.
// Outside them it never walks a folder; it lists at most the one file or link
// the job is, which a same-path mount holds there. If the path is not visible here, it falls back
// to the name and size the client gave.
func readFinished(j Job, pm []domain.PathMap, saveRoot string) (string, []File) {
	return readFinishedIn(context.Background(), j, pm, saveRoot)
}

// readFinishedIn is readFinished that stops walking a folder when ctx ends; what it read until then is not the whole list.
func readFinishedIn(ctx context.Context, j Job, pm []domain.PathMap, saveRoot string) (string, []File) {
	content := j.ContentPath
	if content == "" {
		return j.SavePath, nil
	}
	save, base := parentDir(content), path.Base(strings.ReplaceAll(content, `\`, "/"))
	local := filepath.Clean(mapLocal(content, pm))
	roots := []string{saveRoot}
	for _, m := range pm {
		roots = append(roots, m.Ours)
	}
	// Lstat so a symlink is not followed out of the roots.
	fi, err := os.Lstat(local)
	// Only inside the save root or a path pair the owner set up: a Downloader
	// never decides which folders HolyArrs reads. Outside them a folder lists
	// nothing but a file of its own name. The job's own folder is kept, so
	// the import can name the one above it and Import again can find it.
	inside := underAny(local, roots)
	if err == nil && fi.IsDir() && !inside {
		// Decypharr and zurg keep a one-file job in a folder named like the file.
		if in, err := os.Lstat(filepath.Join(local, filepath.Base(local))); err == nil && !in.IsDir() {
			return save, []File{{Name: base, Size: j.Size, Progress: 1}}
		}
		return content, nil
	}
	switch {
	case err == nil && fi.Mode().IsRegular():
		return save, []File{{Name: base, Size: fi.Size(), Progress: 1}}
	case err == nil && fi.Mode()&os.ModeSymlink != 0 && inside:
		// A job that is one link to a file counts as that file when links are
		// followed (HOLYARRS_FOLLOW_LINKS or a link pair). Outside the roots a
		// link keeps the name and size the client gave, so the import can say
		// that it leads nowhere.
		if size, ok := linkSize(local); ok {
			return save, []File{{Name: base, Size: size, Progress: 1}}
		}
	case err == nil && fi.IsDir():
		var out []File
		_ = filepath.WalkDir(local, func(p string, d fs.DirEntry, err error) error {
			if len(out) >= walkMaxFiles || ctx.Err() != nil {
				return fs.SkipAll
			}
			if err != nil {
				return nil
			}
			// Symlinks are never walked into, so the walk cannot leave the
			// roots. With links followed, a link to a file is listed: a
			// streaming drive's finished folder holds only links into its
			// mount. The importer checks the link's own folder is inside the
			// download, never its target.
			if d.Type()&fs.ModeSymlink != 0 {
				size, ok := linkSize(p)
				rel, err := filepath.Rel(local, p)
				if ok && err == nil {
					out = append(out, File{Name: base + "/" + filepath.ToSlash(rel), Size: size, Progress: 1})
				}
				return nil
			}
			if d.IsDir() {
				if rel, rerr := filepath.Rel(local, p); rerr == nil && rel != "." && strings.Count(filepath.ToSlash(rel), "/")+1 > walkMaxDepth {
					return fs.SkipDir
				}
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() || importer.IsAppleDouble(d.Name()) {
				return nil
			}
			rel, err := filepath.Rel(local, p)
			if err != nil {
				return nil
			}
			out = append(out, File{Name: base + "/" + filepath.ToSlash(rel), Size: info.Size(), Progress: 1})
			return nil
		})
		// An empty folder that is a root itself was read: its parent, which may
		// not be one, would say it was not.
		if len(out) == 0 && !underAny(filepath.Clean(mapLocal(save, pm)), roots) {
			return content, nil
		}
		return save, out
	}
	// A short extension suggests a single file, not a folder.
	if ext := path.Ext(base); ext != "" && len(ext) <= 5 {
		return save, []File{{Name: base, Size: j.Size, Progress: 1}}
	}
	return j.SavePath, nil
}

// linkSize is the size a followed link in a finished download counts as: its
// target's. A link to a video or music file that is not there (the streaming
// drive is not mounted) is listed too, with size 0, and logged, so the import
// stops with that reason rather than "no file matched". ok is false for a
// link that is not followed, or that leads to anything but a file.
func linkSize(p string) (int64, bool) {
	if fi, ok := importer.LinkedFile(p); ok {
		return fi.Size(), true
	}
	if importer.DeadLink(p) && importer.IsMedia(filepath.Ext(p)) {
		log.Printf("downloads: %s is a link to a file that is not there", p)
		return 0, true
	}
	return 0, false
}

// underAny reports whether p is inside any of the roots.
var underAny = importer.UnderAny

// mapLocal turns the client's path into ours.
func mapLocal(p string, maps []domain.PathMap) string {
	out, _ := domain.MapPath(p, maps)
	return out
}

// goneFromClient reports whether the Downloader answered that it has no job
// by this id at all.
func goneFromClient(ctx context.Context, e Engine, dr domain.Downloader, id string) bool {
	_, got := confirmGone(ctx, e, dr, SyncView{}, false, id)
	return id != "" && got == goneRemoved
}

// VanishedReason is the reason a download removed in its Downloader itself
// gets. History shows it as "Removed outside HolyArrs".
func VanishedReason(downloader string) string {
	if downloader == "" {
		downloader = "the Downloader"
	}
	return "removed outside HolyArrs: " + downloader + " no longer has it"
}

// ForgotReason is the reason a download gets when its Downloader started again and
// lost it: nothing was removed and its files stay where they are.
func ForgotReason(downloader string) string {
	if downloader == "" {
		downloader = "the Downloader"
	}
	return downloader + " restarted and forgot the download; nothing was deleted, and its files are left where they are"
}

// turnedDownWhy is the turned-down reason a Release gets when its download ends.
func turnedDownWhy(state, reason string) string {
	if state == "vanished" {
		return "the download was " + reason
	}
	return "the download failed: " + reason
}
