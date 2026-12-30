package shows

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// ShowRefresh says what one show details refresh did.
type ShowRefresh struct {
	Dropped bool   `json:"dropped,omitempty"`
	Source  string `json:"details_source"`
	// AltStale says the release-name numbers could not be read.
	AltStale bool `json:"-"`
	ShowSync
}

// RefreshShow fetches a show's details and episodes from its details
// source and brings its seasons, episodes and Slots in line. A show the
// source no longer knows is flagged (dropped_at), never deleted.
func (s *Service) RefreshShow(ctx context.Context, titleID int64, by domain.Actor, jobID *int64) (ShowRefresh, error) {
	return s.refreshShow(ctx, titleID, "", by, jobID)
}

// SwitchSource makes a show follow another details source: the show is
// found there from the ids already known, then refreshed from it. When the
// new source does not know the show nothing changes.
func (s *Service) SwitchSource(ctx context.Context, titleID int64, source string, by domain.Actor) (ShowRefresh, error) {
	if !metadata.ValidShowSource(source) {
		return ShowRefresh{}, metadata.ErrUnknownSource
	}
	return s.refreshShow(ctx, titleID, source, by, nil)
}

func (s *Service) refreshShow(ctx context.Context, titleID int64, switchTo string, by domain.Actor, jobID *int64) (ShowRefresh, error) {
	var out ShowRefresh
	var t mediafiles.Title
	if err := database.Get(ctx, s.Store.Read(), "titles", titleID, &t); err != nil {
		return out, err
	}
	if t.Kind != "show" {
		return out, library.ErrNotShow
	}
	source := t.MetadataSource
	if switchTo != "" {
		source = switchTo
	}
	out.Source = source
	p, err := s.showSource(source)
	if err != nil {
		return out, err
	}
	defs, err := library.ReadShowDefaults(ctx, s.Store.Read())
	if err != nil {
		return out, err
	}
	now := s.Clock()
	sh, err := s.lookupKnown(metadata.NoCache(ctx), p, source, t.Name, t.SourceIDs)
	if err == nil && source == "tvdb" && sh.Source != "" && sh.Source != "tvdb" {
		// TVDB has no working key and TMDB answered for it (TVDBOrTMDB):
		// a show kept on TVDB stays as it was instead of taking TMDB's
		// seasons.
		return out, metadata.ErrNoTVDBKey
	}
	if errors.Is(err, metadata.ErrShowNotFound) {
		if switchTo != "" && switchTo != t.MetadataSource {
			return out, fmt.Errorf("%s does not know this show: %w", sourceName(switchTo), err)
		}
		out.Dropped = true
		first := t.DroppedAt == nil
		// "Not found" fetched nothing, so the fetch time stays as it was,
		// as for movies and music: a never-fetched show is asked again.
		err := s.Store.Write(ctx, func(tx *sql.Tx) error {
			if err := library.StillMatchedTx(ctx, tx, &t); err != nil {
				return err
			}
			_, err := tx.Exec("UPDATE titles SET dropped_at = COALESCE(dropped_at, ?), updated_at = ?, updated_by = ? WHERE id = ?",
				database.FormatTime(now), database.FormatTime(now), library.ActorText(by), titleID)
			return err
		})
		if err == nil && first {
			s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventTitleDropped, TitleID: &titleID, JobID: jobID,
				Summary: t.Name + " is no longer known to " + sourceName(source) + "; kept and flagged", GroupKey: library.GroupKey(titleID)})
		}
		return out, err
	}
	if err != nil {
		return out, err
	}
	for k, v := range t.SourceIDs {
		if sh.IDs != nil && sh.IDs[k] == "" {
			sh.IDs[k] = v // a TVMaze id learnt earlier saves a search
		}
	}
	s.addAirTimes(metadata.NoCache(ctx), &sh)
	refused := copiedTMDB(sh.IDs)
	s.fixCopiedTMDB(ctx, &sh)
	// The wide picture got from TMDB before is kept for the same show, so a
	// refresh does not ask TMDB again.
	if sh.Source != "tmdb" && sh.Backdrop == "" && sh.IDs["tmdb"] != "" && sh.IDs["tmdb"] == t.SourceIDs["tmdb"] {
		sh.Backdrop = t.Backdrop
	}
	s.fillFromTMDB(ctx, &sh, refused)
	s.applyEpisodeGroup(metadata.NoCache(ctx), t, &sh)
	out.AltStale = sh.AltStale
	was, wasTMDB := t.MetadataSource, t.TrustedTMDB()
	if was != source { // files may move between episodes
		unlock, err := s.Store.LockFilesCtx(ctx)
		if err != nil {
			return out, err
		}
		defer unlock()
	}
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := library.StillMatchedTx(ctx, tx, &t); err != nil {
			return err
		}
		original := t.Original()
		applyShow(&t, sh)
		t.MetadataSource = source
		if was != source && source != "tmdb" {
			t.EpisodeGroupID = nil // a chosen episode order is TMDB's own
		}
		t.DroppedAt = nil
		t.RefreshedAt = &now
		if err := database.Update(tx, "titles", &t, by); err != nil {
			return err
		}
		if was != source {
			if err := mediafiles.ForgetSeasonWordsTx(tx, titleID); err != nil {
				return err
			}
		}
		if t.Original() != original {
			if err := mediafiles.RepickMainAudioTx(ctx, tx, t, now, by); err != nil {
				return err
			}
		}
		var plan *switchPlan
		var err error
		if was != source {
			if plan, err = planSwitchTx(ctx, tx, titleID, sh, by); err != nil {
				return err
			}
		}
		if out.ShowSync, err = syncShowTx(ctx, tx, t, sh, defs, "", now, by); err != nil {
			return err
		}
		return plan.finishTx(ctx, tx, titleID, by)
	})
	if err != nil {
		return out, err
	}
	s.CachePoster(ctx, titleID, sh.Poster, by)
	if was != source {
		s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventSourceSwitched, TitleID: &titleID, JobID: jobID,
			Summary: t.Name + " now follows " + sourceName(source), Data: map[string]any{"from": was, "to": source}, GroupKey: library.GroupKey(titleID)})
	}
	data := map[string]any{"details_source": source, "status": t.Status, "seasons_added": out.SeasonsAdded, "episodes_added": out.EpisodesAdded,
		"episodes_changed": out.EpisodesChanged, "episodes_removed": out.EpisodesRemoved, "episodes_dropped": out.EpisodesDropped}
	if v := t.TrustedTMDB(); v != "" && v != wasTMDB {
		data["new_tmdb"] = v // people may wait for the show under this id
	}
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventTitleRefreshed, TitleID: &titleID, JobID: jobID,
		Summary: "Refreshed details of " + t.Name + " from " + sourceName(source), GroupKey: library.GroupKey(titleID), Data: data})
	if out.SeasonsAdded+out.EpisodesAdded+out.EpisodesRemoved+out.EpisodesDropped > 0 {
		s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventEpisodesChanged, TitleID: &titleID, JobID: jobID,
			Summary: fmt.Sprintf("%s: %d new seasons, %d new episodes, %d removed, %d no longer listed but kept", t.Name,
				out.SeasonsAdded, out.EpisodesAdded, out.EpisodesRemoved, out.EpisodesDropped), GroupKey: library.GroupKey(titleID),
			Data: map[string]any{"seasons_added": out.SeasonsAdded, "episodes_added": out.EpisodesAdded, "episodes_removed": out.EpisodesRemoved, "episodes_dropped": out.EpisodesDropped}})
	}
	s.episodeGateEvents(ctx, t, out.Opened, out.Closed, by, jobID)
	return out, nil
}

func sourceName(source string) string {
	switch source {
	case "tmdb":
		return "TMDB"
	case "tvmaze":
		return "TVMaze"
	case "tvdb":
		return "TVDB"
	}
	return source
}

// episodeGateEvents records each episode Slot that crossed the gate.
func (s *Service) episodeGateEvents(ctx context.Context, t mediafiles.Title, opened, closed []int64, by domain.Actor, jobID *int64) {
	for _, list := range []struct {
		ids  []int64
		kind string
		to   mediafiles.SlotState
		says string
	}{{opened, domain.EventGateOpened, mediafiles.SlotWanted, " has aired: it is wanted now"}, {closed, domain.EventGateClosed, mediafiles.SlotNotOutYet, " has not aired yet: its air date moved"}} {
		for _, id := range list.ids {
			slot := id
			name := t.Name + " " + library.EpisodeLabel(ctx, s.Store.Read(), slot)
			s.Emit(ctx, &domain.Event{Actor: by, Kind: list.kind, TitleID: &t.ID, SlotID: &slot, JobID: jobID, Summary: name + list.says, GroupKey: library.GroupKey(t.ID)})
			s.Publish("slot", map[string]any{"id": slot, "state": list.to})
		}
	}
}

// applyEpisodeGroup numbers a TMDB show's episodes by its chosen episode
// order, over any anime numbers. When the order cannot be read the stored
// numbers stay.
func (s *Service) applyEpisodeGroup(ctx context.Context, t mediafiles.Title, sh *metadata.Show) {
	if t.EpisodeGroupID == nil || *t.EpisodeGroupID == "" || sh.Source != "tmdb" {
		return
	}
	if s.EpisodeGroups == nil {
		sh.AltStale = true
		return
	}
	g, err := s.EpisodeGroups.EpisodeGroup(ctx, *t.EpisodeGroupID)
	if err != nil {
		sh.AltStale = true
		return
	}
	sh.Episodes = slices.Clone(sh.Episodes) // a cached answer stays as it was
	g.SetNumbers(sh.Episodes)
	sh.AltStale, sh.Grouped = false, true
}

// Regroup refreshes a show whose episode order was just changed from
// prev. When the new numbers cannot all be read, the order goes back to
// prev and the error is returned, so the order and its numbers change
// together.
func (s *Service) Regroup(ctx context.Context, titleID int64, prev *string, by domain.Actor) (ShowRefresh, error) {
	out, err := s.RefreshShow(ctx, titleID, by, nil)
	if err == nil && out.AltStale {
		err = library.ErrEpisodeGroupUnread
	}
	if errors.Is(err, library.ErrMatchChanged) {
		return out, err // it is another show now: the old order is not its own
	}
	if err != nil {
		if rerr := library.SetEpisodeGroup(ctx, s.Store, titleID, prev, by); rerr != nil {
			return out, errors.Join(err, rerr)
		}
		return out, err
	}
	// The seasons are counted another way now.
	if err := s.Store.Write(ctx, func(tx *sql.Tx) error { return mediafiles.ForgetSeasonWordsTx(tx, titleID) }); err != nil {
		return out, err
	}
	// Files that matched no episode by the old numbers may match by the
	// new ones: the show's folder is rescanned as a Job, which waits while
	// hands-off mode is on. A failed queue only leaves them for the next
	// rescan.
	// A rescan already running may have read the old numbers, so it does
	// not stand in for this one: a second one is queued behind it.
	if s.Queue != nil {
		key := library.KindRescanTitle + ":" + strconv.FormatInt(titleID, 10)
		var running int
		_ = s.Store.Read().QueryRowContext(ctx, "SELECT count(*) FROM jobs WHERE dedupe_key = ? AND state = 'running'", key).Scan(&running)
		if running > 0 {
			key += ":again"
		}
		_, _, _ = s.Queue.Enqueue(ctx, library.KindRescanTitle, &domain.Subject{Type: "title", ID: titleID}, nil, key, by)
	}
	return out, nil
}
