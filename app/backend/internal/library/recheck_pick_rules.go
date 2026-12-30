package library

import (
	"context"
	"database/sql"
	"slices"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// KindRecheckPickRules re-checks the good enough state of every file whose
// Version uses a Pick rules set, after the set changed. A Job without a set is
// the one QueueRecheckWantedLanguage asks for.
const KindRecheckPickRules = "recheck_pick_rules"

// QueueRecheckPickRules queues the re-check for a saved Pick rules set. Each
// revision gets its own Job, so a save during a running re-check is judged
// again with the newest rules.
func (s *Service) QueueRecheckPickRules(ctx context.Context, p mediafiles.PickRules, by domain.Actor) error {
	if s == nil || s.Queue == nil {
		return nil
	}
	key := KindRecheckPickRules + ":" + strconv.FormatInt(p.ID, 10) + ":" + strconv.Itoa(p.Revision)
	_, _, err := s.Queue.Enqueue(ctx, KindRecheckPickRules, &domain.Subject{Type: "pick_rules", ID: p.ID}, nil, key, by)
	return err
}

func (s *Service) handleRecheckPickRules(ctx context.Context, r *jobs.Run) error {
	recheck := s.recheckWantedLanguage
	if r.Job.Subject != nil {
		recheck = func(ctx context.Context, by domain.Actor) (int, error) {
			return RecheckPickRules(ctx, s.Store, r.Job.Subject.ID, by)
		}
	}
	n, err := recheck(ctx, JobActor(r))
	r.SetResult(map[string]any{"slot_changes": n})
	return err
}

// wantedLanguageRechecked is set once the files were judged again after files,
// too, had to be in a language their Pick rules want. The name changes when that
// judgement does, so installs do it once more: _2 is for files without sound.
const wantedLanguageRechecked = "wanted_language_rechecked_2"

// QueueRecheckWantedLanguage runs once per install. It gives the files of every
// Pick rules set and every Version that asks for certain languages the re-check
// a save does, some minutes from now: a large Library must not slow down the start.
func (s *Service) QueueRecheckWantedLanguage(ctx context.Context) error {
	if database.SettingOr(ctx, s.Store.Read(), "this_app", wantedLanguageRechecked, "") != "" {
		return nil
	}
	_, _, err := s.Queue.EnqueueAt(ctx, KindRecheckPickRules, nil, nil, KindRecheckPickRules+":wanted_language", domain.System, time.Now().Add(5*time.Minute))
	return err
}

func (s *Service) recheckWantedLanguage(ctx context.Context, by domain.Actor) (int, error) {
	if err := s.noteSoundBeside(ctx, by); err != nil {
		return 0, err
	}
	sets, err := database.Select[mediafiles.PickRules](ctx, s.Store.Read(), "pick_rules", "1=1 ORDER BY id")
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, p := range sets {
		if !p.Body.Language.AsksLanguage() {
			continue
		}
		n, err := RecheckPickRules(ctx, s.Store, p.ID, by)
		changed += n
		if err != nil {
			return changed, err
		}
	}
	versions, err := database.Select[mediafiles.Version](ctx, s.Store.Read(), "versions", "audio_languages NOT IN ('[]', 'null') ORDER BY id")
	if err != nil {
		return changed, err
	}
	ids := make([]int64, len(versions))
	for i, v := range versions {
		ids[i] = v.ID
	}
	n, err := recheckVersions(ctx, s.Store, ids, 0, by)
	changed += n
	if err != nil {
		return changed, err
	}
	return changed, s.Store.Write(ctx, func(tx *sql.Tx) error {
		return database.PutSetting(tx, "this_app", wantedLanguageRechecked, time.Now().UTC().Format(time.RFC3339), domain.System, time.Now())
	})
}

// recheckAudioTx judges the Slots of a file again when a new read of it (info)
// finds another edition or other audio than was stored, and its Version or
// Pick rules ask for one. With only good enough points asked, it just clears
// marks: no search starts.
func recheckAudioTx(ctx context.Context, tx *sql.Tx, was mediafiles.File, info map[string]any, by domain.Actor) error {
	newEdition := was.MediaInfo["edition"] != info["edition"]
	if !newEdition && mediafiles.NoAudioTrack(was.MediaInfo) == mediafiles.NoAudioTrack(info) && slices.Equal(mediafiles.SoundLanguages(was.MediaInfo), mediafiles.SoundLanguages(info)) && was.MediaInfo["audio_unknown"] == info["audio_unknown"] && was.MediaInfo["first_audio_language"] == info["first_audio_language"] && slices.Equal(mediafiles.FileLanguages(was.MediaInfo, nil), mediafiles.FileLanguages(info, nil)) {
		return nil
	}
	var v mediafiles.Version
	if err := database.Get(ctx, tx, "versions", was.VersionID, &v); err != nil {
		return err
	}
	var pr mediafiles.PickRules
	if err := database.Get(ctx, tx, "pick_rules", v.PickRulesID, &pr); err != nil {
		return err
	}
	pointsOnly := len(v.AudioLanguages) == 0 && !pr.Body.Language.AsksLanguage() && (!newEdition || v.Edition == "")
	if pointsOnly && pr.Body.GoodEnoughPoints == nil {
		return nil
	}
	var t mediafiles.Title
	if err := database.Get(ctx, tx, "titles", v.TitleID, &t); err != nil {
		return err
	}
	slots, err := database.Select[mediafiles.Slot](ctx, tx, "slots", "file_id = ?", was.ID)
	if err != nil {
		return err
	}
	if pointsOnly {
		_, err = clearMarksTx(ctx, tx, v, t, pr, slots, by)
		return err
	}
	_, err = goodEnoughSlotsTx(ctx, tx, v, t, pr, slots, t.KeepUpToDate, by)
	return err
}

// RecheckPickRules works out the good enough state of the files of every
// Version that uses the Pick rules set, in small writes so a large Library
// stays responsive. It returns how many Slots changed.
func RecheckPickRules(ctx context.Context, st *database.Store, pickRulesID int64, by domain.Actor) (int, error) {
	ids, err := mediafiles.VersionIDsWithPickRules(ctx, st.Read(), pickRulesID)
	if err != nil {
		return 0, err
	}
	return recheckVersions(ctx, st, ids, pickRulesID, by)
}

// recheckVersions is RecheckPickRules for these Versions. One that has moved to
// other Pick rules since is skipped (pickRulesID 0: whichever rules it has).
func recheckVersions(ctx context.Context, st *database.Store, ids []int64, pickRulesID int64, by domain.Actor) (int, error) {
	changed := 0
	for start := 0; start < len(ids); start += 50 {
		batch := ids[start:min(start+50, len(ids))]
		err := st.Write(ctx, func(tx *sql.Tx) error {
			for _, id := range batch {
				var v mediafiles.Version
				if err := database.Get(ctx, tx, "versions", id, &v); err != nil || pickRulesID != 0 && v.PickRulesID != pickRulesID {
					continue
				}
				var t mediafiles.Title
				if err := database.Get(ctx, tx, "titles", v.TitleID, &t); err != nil {
					continue
				}
				ch, err := goodEnoughTx(ctx, tx, v, t.KeepUpToDate, by)
				if err != nil {
					return err
				}
				changed += len(ch)
			}
			return nil
		})
		if err != nil {
			return changed, err
		}
	}
	return changed, nil
}
