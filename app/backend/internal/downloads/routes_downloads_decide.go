package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func (a *Web) removeDownload(w http.ResponseWriter, r *http.Request) {
	id, ok := idIn(w, r, "download")
	if !ok {
		return
	}
	st, err := a.readDownloaderSettings(r.Context())
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	var in struct {
		DeleteFiles *bool   `json:"delete_files"`
		TurnDown    *bool   `json:"turn_down"`
		SearchAgain *bool   `json:"search_again"`
		InClient    *string `json:"in_client"`
	}
	if !webserver.DecodeOptional(w, r, &in, `body is {"in_client": "remove" | "leave", "delete_files": bool, "turn_down": bool, "search_again": bool}, each optional (defaults in Settings > Downloaders)`) {
		return
	}
	c := RemoveChoice{DeleteFiles: st.RemoveDeleteFiles, TurnDown: st.RemoveTurnDown, SearchAgain: st.RemoveSearchAgain, InClient: st.RemoveInClient}
	if in.DeleteFiles != nil {
		// The old body: removed from the Downloader, files as asked.
		c.DeleteFiles, c.InClient = *in.DeleteFiles, ""
	}
	if in.InClient != nil {
		if !validInClient(*in.InClient) {
			webserver.Fail(w, http.StatusBadRequest, `in_client is "remove" or "leave"`)
			return
		}
		c.InClient = *in.InClient
	}
	if in.TurnDown != nil {
		c.TurnDown = *in.TurnDown
	}
	if in.SearchAgain != nil {
		c.SearchAgain = *in.SearchAgain
	}
	who := ""
	if p, ok := webserver.From(r.Context()); ok {
		who = p.Name
	}
	note, err := a.Manager().RemoveSaid(r.Context(), id, c, actor(r), who)
	switch {
	case errors.Is(err, database.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		webserver.Fail(w, http.StatusNotFound, "no such download")
	case errors.Is(err, ErrNotActive), errors.Is(err, ErrImporting), errors.Is(err, ErrCutOff), errors.Is(err, ErrDownloaderReadOnly):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case err != nil:
		webserver.Internal(w, "api", err)
	default:
		var d domain.Download
		_ = database.Get(r.Context(), a.Store.Read(), "downloads", id, &d)
		if d.ExternalID != "" {
			a.forgetTorrents(r.Context(), d.DownloaderID, []string{d.ExternalID})
		}
		v := DownloadViewOf(d)
		v.Label = PhaseLabels["removed"]
		if d.StateReason != nil {
			v.Text = upperFirst(*d.StateReason) + "."
		}
		// The Downloader's refusal, so the page can say it at once.
		webserver.WriteJSON(w, http.StatusOK, struct {
			DownloadView
			ClientNote string `json:"client_note,omitempty"`
			// Left is true when the job stays in the Downloader.
			Left bool `json:"left,omitempty"`
		}{v, note, hiddenKeys(r.Context(), a.read())[clientKey{d.DownloaderID, strings.ToLower(d.ExternalID)}]})
	}
}

// importDownload asks again for the import of a finished download that still
// waits for it.
func (a *Web) importDownload(w http.ResponseWriter, r *http.Request) {
	id, ok := idIn(w, r, "download")
	if !ok {
		return
	}
	err := a.Manager().ImportAgain(r.Context(), id, actor(r))
	switch {
	case errors.Is(err, errNoAnswer):
		webserver.Fail(w, http.StatusBadGateway, err.Error())
	case errors.Is(err, database.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		webserver.Fail(w, http.StatusNotFound, "no such download")
	case errors.Is(err, ErrNotWaiting):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case err != nil:
		webserver.Internal(w, "api", err)
	default:
		w.WriteHeader(http.StatusAccepted)
	}
}

// DecisionView is one movie waiting for a person on Needs a decision.
type DecisionView struct {
	SlotID      int64         `json:"slot_id"`
	TitleID     int64         `json:"title_id"`
	Title       string        `json:"title"`
	Year        *int          `json:"year,omitempty"`
	Version     string        `json:"version"`
	Versions    int           `json:"versions"` // how many Versions the Title has
	Why         string        `json:"why"`      // ran_out, conflict, not_replaced, not_sent, link_refused, taken, other
	Reason      string        `json:"reason"`
	ReleaseID   *int64        `json:"release_id,omitempty"`
	ReleaseName string        `json:"release_name,omitempty"`
	HasCopy     bool          `json:"has_copy"`
	Copy        *DecisionCopy `json:"copy,omitempty"`
	Incoming    *DecisionCopy `json:"incoming,omitempty"`
	Since       time.Time     `json:"since"`
	// RetryAt is when the import is tried again on its own; absent when the
	// card waits for a person.
	RetryAt *time.Time `json:"retry_at,omitempty"`
	// Shows: the episode, and the pack it came in (the other episodes of
	// the same download that also wait for a decision).
	// Artists: Episode is the track, Pack every track of the album
	// download, and Album names the album.
	Kind        string        `json:"kind"` // movie, show, artist
	Episode     *EpisodeLine  `json:"episode,omitempty"`
	Album       string        `json:"album,omitempty"`
	DownloadID  *int64        `json:"download_id,omitempty"`
	PackSlotIDs []int64       `json:"pack_slot_ids,omitempty"`
	Pack        []EpisodeLine `json:"pack,omitempty"` // every episode of that download
	// ImportFile names the one video a movie's finished download holds:
	// Review can import it into this movie (the "import" action).
	ImportFile string `json:"import_file,omitempty"`
	// ImportFolder is the finished download's folder as HolyArrs sees it:
	// Review opens Import files by hand there to match the files.
	ImportFolder string `json:"import_folder,omitempty"`
	// Reading: Import again reads the download's folder right now.
	Reading bool `json:"reading,omitempty"`
	// InTheWay: a file HolyArrs did not place sits where this one goes.
	// The card offers Keep the one there (a rescan links it) and Replace it
	// (it goes to Recently deleted, and comes back if the import fails).
	InTheWay bool `json:"in_the_way,omitempty"`
	decision decisionKey
}

// DecisionCopy summarizes an existing library file or incoming release for side-by-side comparison.
type DecisionCopy struct {
	Name    string               `json:"name,omitempty"`
	Size    int64                `json:"size,omitempty"`
	Read    *sources.ReleaseRead `json:"read,omitempty"`
	Runtime int                  `json:"runtime,omitempty"`
}

// why sorts a Slot's last reason into the ways it ends up waiting. One it does
// not know is "other", never "ran_out": the Why box then shows the reason itself.
func why(reason string) string {
	// A Pick rules name at the end of a reason is a person's own words, never a sign of why.
	reason = importer.WithoutRulesName(reason)
	switch {
	case strings.HasPrefix(reason, importer.ReviewHeldPrefix):
		// First: what follows are the plugin's own words.
		return "conflict"
	case strings.HasPrefix(reason, "no Source "), strings.HasPrefix(reason, "Indexer "):
		// These hold an Indexer's name and its error, which may say anything.
		return "other"
	case strings.Contains(reason, "not replaced (setting)"):
		return "not_replaced"
	case strings.HasPrefix(reason, "not sent: the Release link"):
		// The Release link led to an address HolyArrs may not reach.
		return "link_refused"
	case strings.HasPrefix(reason, "not sent:"):
		// No Downloader takes the title's tags.
		return "not_sent"
	case strings.HasPrefix(reason, "nothing could be placed"), strings.Contains(reason, "import"),
		strings.Contains(reason, "could not be placed"), strings.HasPrefix(reason, "nothing in the download could be matched"), strings.HasPrefix(reason, "no file in the download matched"),
		// The unpack reasons (importer/unpack.go): the import could not finish, Releases did not run out.
		strings.Contains(reason, "RAR file"), strings.Contains(reason, "archive file"), strings.HasPrefix(reason, "Packed in "), strings.HasPrefix(reason, "Not enough free space to unpack"),
		// The file was refused in place of the copy, or its edition was not settled (importer/upgrade.go, copyfacts.go).
		strings.Contains(reason, "copy in place"), strings.HasPrefix(reason, "edition "), strings.HasPrefix(reason, "file and release name disagree about the edition"),
		// The file is not the whole movie (importer/split_movie.go).
		strings.HasPrefix(reason, "the movie came in "),
		// The files arrived and a check held them for a person (importer/unread_reason.go, copyfacts.go, file_checks.go), or reading them took too long.
		strings.HasPrefix(reason, "HolyArrs refused "), reason == importer.SlowReadWhy,
		strings.HasPrefix(reason, "inspected audio does not establish"), strings.HasPrefix(reason, "the first audio track is "),
		reason == "the file holds no video track", reason == "the file holds no audio track", strings.HasPrefix(reason, "it plays "):
		return "conflict"
	case strings.HasPrefix(reason, "no ") && strings.HasSuffix(reason, " Downloader is set up"), reason == "automatic downloads are off", reason == ErrOutsideTorrent.Error():
		// A new search found Releases that nothing takes (sources/no_downloader.go), or the Downloader holds the torrent outside HolyArrs.
		return "not_sent"
	case reason == "", strings.Contains(reason, "passed the Pick rules"):
		return "ran_out"
	}
	return "other"
}

// downloaded says whether the card waits on files that arrived: a Release
// that was never sent, or that failed, has nothing to compare.
func downloaded(d DecisionView) bool {
	return d.DownloadID != nil && (d.Why == "conflict" || d.Why == "not_replaced" || d.Why == "taken")
}

// Keep the raw decision before formatting its reason. Even a Slot that
// still needs a decision may now be waiting on a different Release.
type decisionKey struct {
	reason, since, kind       string
	chosen, release, download sql.NullInt64
	pausedRetry               bool
}

const decisionFields = `COALESCE(s.last_reason, ''), s.updated_at, t.kind, s.chosen_release_id,
		(SELECT d.release_id FROM downloads d WHERE EXISTS (SELECT 1 FROM json_each(d.slot_ids) WHERE value = s.id) ORDER BY d.id DESC LIMIT 1),
		(SELECT d.id FROM downloads d WHERE EXISTS (SELECT 1 FROM json_each(d.slot_ids) WHERE value = s.id) ORDER BY d.id DESC LIMIT 1)
		FROM slots s JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id JOIN versions v ON v.id = s.version_id
		WHERE s.state = 'needs_a_decision' AND t.state != 'removed'`

// The card and the write must select the same target. An unsent retry has
// no new Download, so the latest historical row can be another Release.
func (d *decisionKey) scan(row interface{ Scan(...any) error }, prefix ...any) error {
	if err := row.Scan(append(prefix, &d.reason, &d.since, &d.kind, &d.chosen, &d.release, &d.download)...); err != nil {
		return err
	}
	d.pausedRetry = strings.TrimPrefix(d.reason, "not sent: ") == errPausedRetry.Error()
	if d.pausedRetry {
		d.release, d.download = d.chosen, sql.NullInt64{}
	}
	return nil
}

func (dv DecisionView) checkTurnDown(tx *sql.Tx) error {
	var now decisionKey
	err := now.scan(tx.QueryRow("SELECT "+decisionFields+" AND s.id = ?", dv.SlotID))
	if errors.Is(err, sql.ErrNoRows) || err == nil && now != dv.decision {
		return errMovedOn
	}
	return err
}

func (a *Web) decisions(ctx context.Context, slotID int64) ([]DecisionView, error) {
	q := `SELECT s.id, t.id, t.name, t.year, v.label, (SELECT count(*) FROM versions v2 WHERE v2.title_id = t.id),
		s.file_id, ` + decisionFields
	args := []any{}
	if slotID > 0 {
		q += " AND s.id = ?"
		args = append(args, slotID)
	}
	rows, err := a.Store.Read().QueryContext(ctx, q+" ORDER BY s.updated_at DESC, s.id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DecisionView{}
	fileIDs := []sql.NullInt64{}
	for rows.Next() {
		var dv DecisionView
		var year, fid sql.NullInt64
		var d decisionKey
		if err := d.scan(rows, &dv.SlotID, &dv.TitleID, &dv.Title, &year, &dv.Version, &dv.Versions, &fid); err != nil {
			return nil, err
		}
		dv.decision, dv.Reason, dv.Kind = d, d.reason, d.kind
		fileIDs = append(fileIDs, fid)
		if d.download.Valid {
			dv.DownloadID = &d.download.Int64
		}
		if year.Valid {
			y := int(year.Int64)
			dv.Year = &y
		}
		if d.release.Valid {
			dv.ReleaseID = &d.release.Int64
		}
		dv.Since, _ = time.Parse(database.TimeLayout, d.since)
		dv.Why = why(dv.Reason)
		if d.pausedRetry {
			dv.Why, dv.Reason = "not_sent", errPausedRetry.Error()
		}
		out = append(out, dv)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	a.retryTimes(ctx, out)
	a.fillDecisionDetails(ctx, out)
	for i := range out {
		if fileIDs[i].Valid {
			var relName, relPath, qualJSON, infoJSON, grp, state string
			var size int64
			if a.Store.Read().QueryRowContext(ctx, "SELECT COALESCE(release_name, ''), COALESCE(relative_path, ''), COALESCE(size, 0), COALESCE(quality, ''), COALESCE(media_info, ''), COALESCE(release_group, ''), COALESCE(state, '') FROM files WHERE id = ?", fileIDs[i].Int64).
				Scan(&relName, &relPath, &size, &qualJSON, &infoJSON, &grp, &state) == nil && state == "present" {
				out[i].HasCopy = true
				if downloaded(out[i]) {
					name := relName
					if name == "" {
						name = filepath.Base(relPath)
					}
					c := buildFileDecisionCopy(name, size, qualJSON, infoJSON, mediafiles.File{ReleaseName: &relName, Group: &grp}.ReleaseGroup())
					out[i].Copy = &c
				}
			}
		}
		if out[i].Kind == "movie" && out[i].DownloadID != nil {
			if f := a.importer().ReviewFile(ctx, *out[i].DownloadID); f != "" {
				out[i].ImportFile = filepath.Base(f)
			}
		}
		if out[i].DownloadID != nil {
			out[i].ImportFolder = a.importer().ReviewFolder(ctx, *out[i].DownloadID)
			out[i].Reading = a.Manager().Rereading(*out[i].DownloadID)
			if importer.TargetTaken(out[i].Reason) {
				_, out[i].InTheWay = a.importer().TakenStep(ctx, out[i].SlotID, *out[i].DownloadID)
			}
		}
		if out[i].Reason != "" {
			out[i].Reason = upperFirst(out[i].Reason) + "."
		}
	}
	return out, nil
}

func (a *Web) fillDecisionDetails(ctx context.Context, out []DecisionView) {
	if len(out) == 0 {
		return
	}
	db := a.Store.Read()
	var artistSlotIDs, dlIDs, relIDs, epSlotIDs []int64
	for _, dv := range out {
		if dv.Kind == "artist" {
			artistSlotIDs = append(artistSlotIDs, dv.SlotID)
		}
		if dv.Kind == "show" || dv.Kind == "artist" {
			epSlotIDs = append(epSlotIDs, dv.SlotID)
			if dv.DownloadID != nil {
				dlIDs = append(dlIDs, *dv.DownloadID)
			}
		}
		if dv.ReleaseID != nil {
			relIDs = append(relIDs, *dv.ReleaseID)
		}
	}
	albums := map[int64]string{}
	if len(artistSlotIDs) > 0 {
		raw, _ := json.Marshal(artistSlotIDs)
		if rows, err := db.QueryContext(ctx, `SELECT s.id, p.name FROM slots s JOIN items i ON i.id = s.item_id JOIN parts p ON p.id = i.part_id
			WHERE s.id IN (SELECT value FROM json_each(?))`, string(raw)); err == nil {
			for rows.Next() {
				var sid int64
				var name string
				if rows.Scan(&sid, &name) == nil {
					albums[sid] = name
				}
			}
			_ = rows.Close()
		}
	}
	dls := map[int64]domain.Download{}
	if len(dlIDs) > 0 {
		raw, _ := json.Marshal(dlIDs)
		if list, err := database.Select[domain.Download](ctx, db, "downloads", "id IN (SELECT value FROM json_each(?))", string(raw)); err == nil {
			for _, d := range list {
				dls[d.ID] = d
				if len(d.SlotIDs) > 1 {
					epSlotIDs = append(epSlotIDs, d.SlotIDs...)
				}
			}
		}
	}
	eps := episodeLinesMap(ctx, db, epSlotIDs)
	type release struct {
		name, parsed string
		size         int64
	}
	rels := map[int64]release{}
	if len(relIDs) > 0 {
		raw, _ := json.Marshal(relIDs)
		if rows, err := db.QueryContext(ctx, "SELECT id, name, COALESCE(size, 0), COALESCE(parsed, '') FROM releases WHERE id IN (SELECT value FROM json_each(?))", string(raw)); err == nil {
			for rows.Next() {
				var rid int64
				var rel release
				if rows.Scan(&rid, &rel.name, &rel.size, &rel.parsed) == nil {
					rels[rid] = rel
				}
			}
			_ = rows.Close()
		}
	}
	for i := range out {
		if out[i].Kind == "artist" {
			out[i].Album = albums[out[i].SlotID]
		}
		if out[i].Kind == "show" || out[i].Kind == "artist" {
			if e, ok := eps[out[i].SlotID]; ok {
				out[i].Episode = &e
			}
			if out[i].DownloadID != nil {
				if d, ok := dls[*out[i].DownloadID]; ok && len(d.SlotIDs) > 1 {
					pack := make([]EpisodeLine, 0, len(d.SlotIDs))
					seen := map[int64]bool{}
					for _, sid := range d.SlotIDs {
						if seen[sid] {
							continue
						}
						seen[sid] = true
						if e, ok := eps[sid]; ok {
							pack = append(pack, e)
						}
					}
					SortLines(pack)
					out[i].Pack = pack
					for _, e := range pack {
						if e.State == string(mediafiles.SlotNeedsADecision) {
							out[i].PackSlotIDs = append(out[i].PackSlotIDs, e.SlotID)
						}
					}
				}
			}
		}
		if out[i].ReleaseID != nil {
			if rel, ok := rels[*out[i].ReleaseID]; ok {
				out[i].ReleaseName = rel.name
				if downloaded(out[i]) {
					var parsed map[string]any
					if rel.parsed != "" {
						_ = json.Unmarshal([]byte(rel.parsed), &parsed)
					}
					out[i].Incoming = &DecisionCopy{Name: rel.name, Size: rel.size, Read: sources.ReadOf(parsed)}
				}
			}
		}
	}
}

func (a *Web) needsDecision(w http.ResponseWriter, r *http.Request) {
	list, err := a.decisions(r.Context(), 0)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"items": list, "count": len(list)})
}

// decide runs a person's choice for a Slot that needs a decision:
// search (search again by hand), turn_down (turn its last Release down,
// then search again) or stop (stop looking: Keep up to date off for that
// Version, the Slot rests). Choosing a Release by hand and trying another
// Version happen on the Movie page.
// errMovedOn is a Slot that left Needs a decision while a choice was made.
var errMovedOn = errors.New("the slot no longer needs a decision")

// BeforeDecide lets tests change a Slot between the read and the write.
var BeforeDecide func()

func (a *Web) decide(w http.ResponseWriter, r *http.Request) {
	id, ok := idIn(w, r, "slot")
	if !ok {
		return
	}
	var in struct {
		Action  string `json:"action"`
		Pack    bool   `json:"pack"`
		Replace bool   `json:"replace"`
	}
	if !webserver.Decode(w, r, &in, `body is {"action": "search" | "turn_down" | "stop" | "import" | "replace_in_the_way" | "keep_in_the_way", "pack": bool (optional, for every episode of the same download), "replace": bool (import only)}`) {
		return
	}
	list, err := a.decisions(r.Context(), id)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	if len(list) == 0 {
		webserver.Fail(w, http.StatusNotFound, "this movie or episode does not need a decision")
		return
	}
	dv := list[0]
	noun := "movie"
	many := dv.Kind == "show" || dv.Kind == "artist" // one Slot of many in a download
	switch dv.Kind {
	case "show":
		noun = "episode"
	case "artist":
		noun = "track"
	}
	targets := []DecisionView{dv}
	if in.Pack {
		if !many || len(dv.PackSlotIDs) == 0 {
			webserver.Fail(w, http.StatusBadRequest, "this "+noun+" did not come in a pack")
			return
		}
		targets = nil
		for _, sid := range dv.PackSlotIDs {
			if l, err := a.decisions(r.Context(), sid); err == nil && len(l) == 1 {
				targets = append(targets, l[0])
			}
		}
	}
	if BeforeDecide != nil {
		BeforeDecide()
	}
	by := actor(r)
	who := "someone"
	if p, ok := webserver.From(r.Context()); ok {
		who = p.Name
	}
	switch in.Action {
	case "import":
		a.importReviewFile(w, r, dv, in.Pack, in.Replace)
	case "replace_in_the_way":
		a.replaceInTheWay(w, r, targets)
	case "keep_in_the_way":
		a.keepInTheWay(w, r, dv)
	case "turn_down":
		if dv.ReleaseID == nil {
			webserver.Fail(w, http.StatusConflict, "there is no Release to turn down for this "+noun)
			return
		}
		reason := "turned down by " + who + " on Needs a decision"
		// An episode turns the Release down for that episode only; a pack
		// (or a movie) for everything it holds.
		var only int64
		if many && !in.Pack {
			only = dv.SlotID
		}
		err = a.searcher().TurnDownIf(r.Context(), *dv.ReleaseID, only, reason, by, dv.checkTurnDown)
		if errors.Is(err, errMovedOn) {
			webserver.Fail(w, http.StatusConflict, "the decision for this "+noun+" has changed")
			return
		}
		if err != nil {
			sources.SearchError(w, err)
			return
		}
		fallthrough
	case "search":
		if a.Queue == nil {
			webserver.Fail(w, http.StatusServiceUnavailable, "searches are not running")
			return
		}
		var queued []int64
		for _, t := range targets {
			jid, _, err := a.Queue.Enqueue(r.Context(), jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: t.SlotID}, map[string]any{"by_hand": true},
				"hand_search_slot:"+itoa(t.SlotID), by)
			if err != nil {
				webserver.Internal(w, "api", err)
				return
			}
			queued = append(queued, jid)
		}
		webserver.WriteJSON(w, http.StatusAccepted, map[string]any{"job_id": queued[0], "job_ids": queued, "action": in.Action})
	case "stop":
		to := mediafiles.SlotWanted
		if dv.HasCopy {
			to = mediafiles.SlotBetterWanted
		}
		reason := "stopped looking (" + who + ")"
		var stopped []DecisionView
		err := a.Store.Write(r.Context(), func(tx *sql.Tx) error {
			stopped = nil
			for _, t := range targets {
				// The Slot may have moved on since it was read: only one that
				// still needs a decision stops, and nothing is written otherwise.
				var state string
				if err := tx.QueryRow("SELECT state FROM slots WHERE id = ?", t.SlotID).Scan(&state); err != nil {
					return err
				}
				if state != string(mediafiles.SlotNeedsADecision) {
					if t.SlotID == id {
						return errMovedOn
					}
					continue
				}
				// A movie stops for its Version; an episode for itself, so
				// the rest of the show keeps going.
				q := "UPDATE versions SET keep_up_to_date = 0, updated_at = ? WHERE id = (SELECT version_id FROM slots WHERE id = ?)"
				if t.Kind == "show" || t.Kind == "artist" {
					q = "UPDATE items SET keep_up_to_date = 0, updated_at = ? WHERE id = (SELECT item_id FROM slots WHERE id = ?)"
				}
				if _, err := tx.Exec(q, database.FormatTime(time.Now()), t.SlotID); err != nil {
					return err
				}
				st := mediafiles.SlotWanted
				if t.HasCopy {
					st = mediafiles.SlotBetterWanted
				}
				if err := mediafiles.MoveSlotTx(tx, t.SlotID, st, reason, by); err != nil {
					return err
				}
				stopped = append(stopped, t)
			}
			return nil
		})
		if errors.Is(err, errMovedOn) {
			webserver.Fail(w, http.StatusConflict, "this "+noun+" no longer needs a decision")
			return
		}
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		for _, t := range stopped {
			tid, sid := t.TitleID, t.SlotID
			name := t.Title + " (" + t.Version + ")"
			if t.Episode != nil {
				name = t.Title + " " + t.Episode.Label
			}
			e := &domain.Event{Actor: by, Kind: "stopped_looking", Summary: "Stopped looking for " + name, TitleID: &tid, SlotID: &sid}
			if a.Store.AddEvent(r.Context(), e) == nil && a.Live != nil {
				a.Live.Publish("event", e)
			}
			st := mediafiles.SlotWanted
			if t.HasCopy {
				st = mediafiles.SlotBetterWanted
			}
			if a.Live != nil {
				a.Live.Publish("slot", map[string]any{"id": sid, "state": st, "reason": reason})
			}
		}
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"action": "stop", "state": to, "stopped": len(stopped)})
	default:
		webserver.Fail(w, http.StatusBadRequest, `action is "search", "turn_down", "stop" or "import"`)
	}
}

// importer places files the way the import job does, for Review's Import this file.
func (a *Web) importer() *importer.Importer {
	im := &importer.Importer{Store: a.Store, OnImported: a.Manager().ClearFinished}
	if a.Live != nil {
		im.Live = a.Live
	}
	return im
}

// importReviewFile imports a movie's one downloaded video into the movie it
// was grabbed for: the person decided the file is that movie. A movie that
// has a file keeps it unless replace is sent; the old file then goes to the
// holding folder (Recently deleted).
func (a *Web) importReviewFile(w http.ResponseWriter, r *http.Request, dv DecisionView, pack, replace bool) {
	switch {
	case dv.Kind != "movie" || pack:
		webserver.Fail(w, http.StatusBadRequest, "only a movie's download is imported from here; use Import files by hand")
		return
	case dv.DownloadID == nil || dv.ImportFile == "":
		webserver.Fail(w, http.StatusConflict, "the download has no single video to import; use Import files by hand")
		return
	case dv.HasCopy && !replace:
		webserver.Fail(w, http.StatusConflict, "this movie already has a file; send replace to put this one in its place")
		return
	}
	res, err := a.importer().ImportReviewFile(r.Context(), dv.SlotID, *dv.DownloadID, replace, actor(r))
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	if res.Outcome != "placed" {
		webserver.Fail(w, http.StatusConflict, res.Error)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"action": "import", "result": res})
}

// replaceInTheWay puts each card's downloaded file in place of the file
// HolyArrs did not place that blocks it (Replace it). The file in the way
// goes to Recently deleted and comes back when the import fails.
func (a *Web) replaceInTheWay(w http.ResponseWriter, r *http.Request, targets []DecisionView) {
	var res []importer.ByHandResult
	for _, t := range targets {
		if !t.InTheWay || t.DownloadID == nil {
			continue
		}
		one, err := a.importer().ReplaceTaken(r.Context(), t.SlotID, *t.DownloadID, actor(r))
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		res = append(res, one)
	}
	if len(res) == 0 {
		webserver.Fail(w, http.StatusConflict, "no file is in the way of this download any more; import again")
		return
	}
	if len(res) == 1 && res[0].Outcome != "placed" {
		webserver.Fail(w, http.StatusConflict, res[0].Error)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"action": "replace_in_the_way", "results": res})
}

// keepInTheWay keeps the file HolyArrs did not place (Keep the one there):
// a rescan of the title links it to its episode or movie, as Sonarr and
// Radarr rescan when an import finds its target taken. Nothing on disk
// changes.
func (a *Web) keepInTheWay(w http.ResponseWriter, r *http.Request, dv DecisionView) {
	if !dv.InTheWay {
		webserver.Fail(w, http.StatusConflict, "no file is in the way of this download any more; import again")
		return
	}
	if a.Queue == nil {
		webserver.Fail(w, http.StatusServiceUnavailable, "searches are not running")
		return
	}
	const kind = "rescan_title" // library.KindRescanTitle
	jid, _, err := a.Queue.Enqueue(r.Context(), kind, &domain.Subject{Type: "title", ID: dv.TitleID}, nil, kind+":"+strconv.FormatInt(dv.TitleID, 10), actor(r))
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusAccepted, map[string]any{"action": "keep_in_the_way", "job_id": jid})
}

// clearNow tries every imported download still waiting to be cleared from
// its Downloader at once, and answers how many still wait.
func (a *Web) clearNow(w http.ResponseWriter, r *http.Request) {
	webserver.WriteJSON(w, http.StatusOK, map[string]int{"left": a.Manager().ClearNow(r.Context())})
}

// cancelRemoval drops a removal from the Downloader still waiting, such as
// one the Downloader refused: the download stays there.
func (a *Web) cancelRemoval(w http.ResponseWriter, r *http.Request) {
	id, ok := idIn(w, r, "download")
	if !ok {
		return
	}
	if err := a.Manager().CancelRemoval(r.Context(), id); err != nil {
		webserver.Fail(w, http.StatusConflict, err.Error())
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]bool{"cancelled": true})
}

// buildFileDecisionCopy reads a stored file's quality, edition, play length
// and audio facts into the same short view a Release gets.
func buildFileDecisionCopy(name string, size int64, qualJSON, infoJSON, group string) DecisionCopy {
	var q mediafiles.Quality
	_ = json.Unmarshal([]byte(qualJSON), &q)
	var mi struct {
		Edition  string `json:"edition"`
		Seconds  int    `json:"runtime_seconds"`
		Channels string `json:"audio_channels"`
	}
	_ = json.Unmarshal([]byte(infoJSON), &mi)
	r := sources.ReleaseRead{Resolution: q.Resolution, Source: q.Source, Codec: q.Codec, HDR: q.HDR,
		Audio: q.Audio, Channels: mi.Channels, Group: group}
	if mi.Edition != "" {
		r.Edition = []string{mi.Edition}
	}
	return DecisionCopy{Name: name, Size: size, Read: &r, Runtime: mi.Seconds / 60}
}
