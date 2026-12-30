package shows

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// ShowAlreadyAddedError says the show is already in the Library.
type ShowAlreadyAddedError struct{ TitleID int64 }

// InLibrary is the title already in the Library.
func (e *ShowAlreadyAddedError) InLibrary() int64 { return e.TitleID }

func (e *ShowAlreadyAddedError) Error() string {
	return fmt.Sprintf("this show is already in the Library (Title %d)", e.TitleID)
}

// ErrShowNeverAdd says the show is on the Never-add list.
var ErrShowNeverAdd = errors.New("this show is on the Never-add list")

// ErrTVDBIDNeedsKey is a tvdb:<id> no keyless source knows: only TVDB
// itself could look it up, and no TVDB key is set. It is a not-found.
var ErrTVDBIDNeedsKey = fmt.Errorf("%w: TMDB and TVMaze have no show with this TheTVDB id. Add your own TheTVDB key in Settings to look it up on TheTVDB", metadata.ErrShowNotFound)

// LookupShow finds one show by "<kind>:<id>" for the given details source.
// The id may belong to another source (a TMDB id while adding with
// TVMaze): that source is asked first for the show's other ids.
func (s *Service) LookupShow(ctx context.Context, id, source string) (metadata.Show, error) {
	kind, v, ok := splitShowID(id)
	if !ok {
		return metadata.Show{}, metadata.ErrShowNotFound
	}
	p, err := s.showSource(source)
	if err != nil {
		return metadata.Show{}, err
	}
	ids := map[string]string{kind: v}
	// Ask the id's own source, then TVMaze (no key needed) for a TVDB or
	// IMDb id, for the show's other ids. The first show found this way is
	// kept: when the chosen source has no link for the id, that show is
	// used instead of finding nothing (as Sonarr does).
	var found metadata.Show
	var helperErr error
	noKey := false // TVDB itself was skipped for want of a key
	helpers := []string{kind}
	if kind == "tvdb" || kind == "imdb" {
		helpers = append(helpers, "tvmaze")
	}
	for _, h := range helpers {
		if h == source {
			continue
		}
		other, err := s.showSource(h)
		if err != nil || other == nil {
			continue
		}
		sh, err := other.Show(ctx, id)
		switch {
		case err == nil:
			for k, x := range sh.IDs {
				if ids[k] == "" {
					ids[k] = x
				}
			}
			if found.Source == "" {
				found = sh
			}
		case errors.Is(err, metadata.ErrNoTVDBKey):
			noKey = noKey || h == "tvdb"
		case errors.Is(err, metadata.ErrShowNotFound):
		default:
			if helperErr == nil {
				helperErr = err
			}
		}
	}
	sh, err := lookupShow(ctx, p, source, ids)
	if errors.Is(err, metadata.ErrShowNotFound) && found.Source != "" {
		// The chosen source cannot look a TVDB or IMDb id up itself (the
		// metadata server's TVMaze reads only its own ids): find the same
		// show there by name, matched on the ids the other source gave.
		if m, ok := findByName(ctx, p, source, found); ok {
			sh, err = m, nil
		}
	}
	if errors.Is(err, metadata.ErrShowNotFound) {
		switch {
		case found.Source != "":
			sh, err = found, nil
		case helperErr != nil:
			return metadata.Show{}, helperErr
		case noKey:
			return metadata.Show{}, ErrTVDBIDNeedsKey
		}
	}
	if err != nil {
		return sh, err
	}
	// Keep the ids learnt on the way that the source did not repeat.
	if sh.IDs == nil {
		sh.IDs = map[string]string{}
	}
	for k, x := range ids {
		if sh.IDs[k] == "" {
			sh.IDs[k] = x
		}
	}
	return sh, nil
}

func splitShowID(id string) (kind, v string, ok bool) {
	for i := 0; i < len(id); i++ {
		if id[i] == ':' {
			kind, v = id[:i], id[i+1:]
			return kind, v, v != "" && (kind == "tmdb" || kind == "tvdb" || kind == "tvmaze" || kind == "imdb")
		}
	}
	return "", "", false
}

// listForAdd is library.ListFolders, replaced in tests.
var listForAdd = library.ListFolders

// AddShow adds a show by id with its season choice, new-season policy,
// episode order and details source. Seasons, episodes, a main Version and
// one Slot per episode are written at once; each Slot starts not out yet
// or wanted from its air date. A folder scan Job follows.
func (s *Service) AddShow(ctx context.Context, id string, opt ShowAddOptions, by domain.Actor) (int64, int64, error) {
	db := s.Store.Read()
	defs, err := library.ReadShowDefaults(ctx, db)
	if err != nil {
		return 0, 0, err
	}
	if opt.SeasonNumbers != nil || opt.FirstSeason {
		opt.Seasons = library.SeasonsNone
	}
	if opt.Specials != nil {
		defs.KeepSpecials = *opt.Specials
	}
	if opt.UpgradeOverServer {
		// Only what the server holds is replaced, matched by season and
		// episode in the aired order servers number by.
		opt.Seasons, opt.KeepUpToDate = library.SeasonsAll, nil
		opt.NewSeasons, opt.EpisodeOrder = "none", library.OrderAired
	}
	if opt.Seasons == "" {
		opt.Seasons = defs.SeasonChoice
	}
	if opt.Seasons == library.SeasonsPilot {
		opt.NewSeasons = "none"
	} else if opt.NewSeasons == "" {
		opt.NewSeasons = defs.NewSeasons
	}
	if opt.EpisodeOrder == "" {
		opt.EpisodeOrder = defs.EpisodeOrder
	}
	if opt.Source == "" {
		opt.Source = defs.Source
	}
	if opt.WhyAdded == "" {
		opt.WhyAdded = "by_hand"
	}
	switch {
	case !library.ValidSeasonChoice(opt.Seasons):
		return 0, 0, library.ErrBadSeasonChoice
	case opt.NewSeasons != "all" && opt.NewSeasons != "none":
		return 0, 0, library.ErrBadNewSeasons
	case !mediafiles.ValidSeasonFolders(opt.SeasonFolders):
		return 0, 0, library.ErrBadSeasonFolders
	case !library.ValidOrder(opt.EpisodeOrder):
		return 0, 0, library.ErrBadOrder
	case !metadata.ValidShowSource(opt.Source):
		return 0, 0, metadata.ErrUnknownSource
	}
	switch opt.WhyAdded {
	case "by_hand", "list", "series_follow", "ask", "import", "migration":
	default:
		return 0, 0, library.ErrUnknownWhyAdded
	}
	// A show whose seasons the old app numbers differently arrives not kept
	// up to date: nothing is searched while its files wait to be placed.
	keep := (opt.KeepUpToDate == nil || *opt.KeepUpToDate) && !opt.SeasonsDiffer

	lf, hands, turn, err := library.TitleFolder(ctx, s.Store, opt.LibraryFolderID, "show", opt.PickRulesID, s.DownloadFolders(ctx), opt.WhyAdded != "by_hand", by)
	if err != nil {
		return 0, 0, err
	}
	defer library.DropTurn(turn)
	if h := library.CheckUse(lf, s.DownloadFolders(ctx)); !hands && !h.Usable() {
		return 0, 0, &library.FolderError{Health: h}
	}
	sh, err := s.LookupShow(ctx, id, opt.Source)
	if err != nil {
		return 0, 0, err
	}
	if sh.Source != "" && sh.Source != opt.Source && metadata.ValidShowSource(sh.Source) {
		// The chosen source has no link for this id: the show comes from
		// the source that knows it, and stays with it on refresh.
		opt.Source = sh.Source
	}
	s.addAirTimes(ctx, &sh)
	refused := copiedTMDB(sh.IDs)
	s.fixCopiedTMDB(ctx, &sh)
	s.fillFromTMDB(ctx, &sh, refused)
	aliases := s.AnimeAliases(ctx, "show", sh.IDs["tmdb"], sh.Name)
	ns, err := mediafiles.ReadNaming(ctx, db)
	if err != nil {
		return 0, 0, err
	}
	var adoptFiles []library.AdoptEpisodeFile
	if opt.Adopt != nil {
		adoptFiles = mapEpisodeFiles(library.ListVideosN(lf.Path, opt.Adopt.FolderName, maxShowVideos, showFileNames(sh)...), sh, opt.EpisodeOrder)
		for i := range adoptFiles {
			if opt.SeasonsDiffer {
				adoptFiles[i].Keys, adoptFiles[i].Episodes, adoptFiles[i].Why = nil, []string{}, "the old app numbers this show's seasons differently"
			}
		}
		opt.Adopt.SeasonsDiffer = opt.SeasonsDiffer
		opt.Adopt.inspected = inspectAdoptFiles(lf.Path, adoptFiles, sh.OriginalLanguage)
		if opt.SeasonFolders == "" {
			opt.SeasonFolders = library.SeasonFoldersOnDisk(opt.Adopt.FolderName, adoptFiles)
		}
	}
	// A nil list takes the server's default copies; an empty one is the
	// caller's own choice of none.
	if opt.MoreVersions == nil {
		c := opt.Copies
		if c == nil {
			d, err := library.DefaultCopies(ctx, db, "show")
			if err != nil {
				return 0, 0, err
			}
			c = &d
		}
		main := opt.PickRulesID
		if main == 0 && lf.DefaultPickRules != nil {
			main = *lf.DefaultPickRules
		}
		mv, fourK, ok, err := library.SecondCopy(ctx, db, "show", *c, main, opt.MainFourK || mostlyFourK(opt.Adopt), opt.MainLabel)
		if err != nil {
			return 0, 0, err
		}
		if ok {
			opt.MainFourK, opt.MoreVersions = fourK, []library.VersionInput{mv}
		}
	}
	if len(opt.MoreVersions) > 5 {
		return 0, 0, library.ErrTooManyVersions
	}
	for i, mv := range opt.MoreVersions {
		if _, err := library.CleanLabel(mv.Label); err != nil {
			return 0, 0, err
		}
		if mv.LibraryFolderID == 0 {
			mv.LibraryFolderID = library.RulesFolder(ctx, db, mv.PickRulesID, "show")
			opt.MoreVersions[i] = mv
		}
		if mv.LibraryFolderID != 0 && mv.LibraryFolderID != lf.ID {
			if _, err := library.CheckVersionFolder(ctx, db, mv.LibraryFolderID, "show", s.DownloadFolders(ctx)); err != nil {
				return 0, 0, err
			}
		}
	}
	var copies map[[2]int]mediafiles.ServerCopy
	if opt.UpgradeOverServer {
		if copies, err = mediafiles.ServerCopies(ctx, db, "show", mediafiles.Title{Kind: "show", SourceIDs: sh.IDs}.TrustedIDs()); err != nil {
			return 0, 0, err
		}
	}
	// Listing the Library folder can be slow, so it is done before taking
	// the writer; which folders are taken is still checked inside the write.
	var onDisk library.FolderList
	if opt.Adopt == nil {
		if err := refuseShow(ctx, db, sh.IDs); err != nil {
			return 0, 0, err
		}
		onDisk = listForAdd(lf.Path, mediafiles.ShowFolderIn(ns, mediafiles.NameFacts{Title: sh.Name, Year: max(sh.Year, 0), TMDB: sh.IDs["tmdb"], TVDB: sh.IDs["tvdb"], TVmaze: sh.IDs["tvmaze"], IMDB: sh.IDs["imdb"]}))
	}
	now := s.Clock()
	var t mediafiles.Title
	var sync ShowSync
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := refuseShow(ctx, tx, sh.IDs); err != nil {
			return err
		}
		prID := opt.PickRulesID
		if prID == 0 && lf.DefaultPickRules != nil {
			prID = *lf.DefaultPickRules
		}
		if prID == 0 {
			if err := tx.QueryRow("SELECT id FROM pick_rules WHERE name = ?", mediafiles.GoodEverydayName).Scan(&prID); err != nil {
				return fmt.Errorf("pick rules: %w", err)
			}
		} else if err := library.PickRulesFor(tx, &prID, "show"); err != nil {
			return err
		}
		order, choice := opt.EpisodeOrder, opt.Seasons
		var from *time.Time
		if choice == library.SeasonsFuture {
			f := now
			from = &f
			opt.NewSeasons = "all" // new seasons air later: wanted
		}
		if lf.LookOnly {
			keep = false // look-only: never searched
		}
		t = mediafiles.Title{Kind: "show", Aliases: aliases, MetadataSource: opt.Source, EpisodeOrder: &order, KeepUpToDate: keep,
			NewPartsPolicy: opt.NewSeasons, ReleaseGate: library.GateReleased, MusicTypes: []string{}, WhyAdded: opt.WhyAdded, Artwork: []string{},
			SeasonFolders: opt.SeasonFolders, State: "active", GateDriver: "none", SeasonChoice: &choice, FutureFrom: from, RefreshedAt: &now, Tags: library.TitleTags(lf, opt.Tags)}
		applyShow(&t, sh)
		if _, err := database.Insert(tx, "titles", &t, by); err != nil {
			return err
		}
		if opt.SeasonsDiffer {
			if err := mediafiles.MarkSeasonsDifferTx(ctx, tx, t.ID); err != nil {
				return err
			}
		}
		year := 0
		if t.Year != nil {
			year = *t.Year
		}
		var folder string
		if opt.Adopt != nil {
			folder = opt.Adopt.FolderName
		} else {
			// A folder for this show already on disk under a slightly different
			// name is used as is, so the scan after the add finds its files.
			var err error
			if folder, err = onDisk.FindForAdd(ctx, tx, lf.ID, &t, year, library.MainLabelFor(opt.MainFourK, opt.MainLabel), opt.MainFourK); err != nil {
				return err
			}
		}
		v := &mediafiles.Version{TitleID: t.ID, Label: library.MainLabelFor(opt.MainFourK, opt.MainLabel), PickRulesID: prID, LibraryFolderID: lf.ID, FolderName: folder, KeepUpToDate: keep, IsMain: true, FourK: opt.MainFourK, AskLine: opt.MainLine, AudioLanguages: library.NewTitleAudio(&lf, opt.Adopt != nil)}
		if _, err := database.Insert(tx, "versions", v, by); err != nil {
			return err
		}
		var err error
		sync, err = syncShowTx(ctx, tx, t, sh, defs, choice, now, by)
		if err != nil {
			return err
		}
		// Seasons named one by one start kept up to date with all their
		// episodes, in the same write, so the scan and search after the
		// add already see them.
		if keep {
			ts, who := database.FormatTime(now), library.ActorText(by)
			if opt.FirstSeason {
				var first sql.NullInt64
				if err := tx.QueryRow("SELECT COALESCE(MIN(CASE WHEN number >= 1 THEN number END), MIN(number)) FROM parts WHERE title_id = ? AND kind = 'season'", t.ID).Scan(&first); err != nil {
					return err
				}
				if first.Valid {
					opt.SeasonNumbers = append(opt.SeasonNumbers, int(first.Int64))
				}
			}
			for _, n := range opt.SeasonNumbers {
				if _, err := tx.Exec("UPDATE parts SET keep_up_to_date = 1, updated_at = ?, updated_by = ? WHERE title_id = ? AND kind = 'season' AND number = ?", ts, who, t.ID, n); err != nil {
					return err
				}
				if _, err := tx.Exec("UPDATE items SET keep_up_to_date = 1, updated_at = ?, updated_by = ? WHERE part_id IN (SELECT id FROM parts WHERE title_id = ? AND kind = 'season' AND number = ?)", ts, who, t.ID, n); err != nil {
					return err
				}
			}
		}
		if opt.UpgradeOverServer {
			if err := mediafiles.SetUpgradeOverServer(tx, t.ID); err != nil {
				return err
			}
			var rules mediafiles.PickRules
			if err := database.Get(ctx, tx, "pick_rules", prID, &rules); err != nil {
				return err
			}
			opt.KeepEpisode = func(season, episode int, _ *time.Time) bool {
				c, ok := copies[[2]int{season, episode}]
				return ok && !c.GoodEnough(t, rules.Body)
			}
		}
		if keep && opt.KeepEpisode != nil {
			if err := narrowEpisodesTx(ctx, tx, t.ID, opt.KeepEpisode, by); err != nil {
				return err
			}
		}
		// More Versions after the episodes, so each gets one Slot per episode.
		for _, mv := range opt.MoreVersions {
			if _, err := library.AddVersionTx(ctx, tx, t, mv, now, by); err != nil {
				return err
			}
		}
		if opt.Adopt == nil {
			return nil
		}
		if err := adoptEpisodesTx(ctx, tx, *v, keep, adoptFiles, opt.Adopt, now, by); err != nil || !opt.KeepHave || !keep {
			return err
		}
		// The episodes a file was adopted for stay kept up to date, so they
		// get better copies, and so do their seasons (Future turns off a
		// season with nothing left to air); the other episodes stay off.
		return keepHaveTx(tx, t.ID, v.ID, false, database.FormatTime(now), library.ActorText(by))
	})
	if err != nil {
		return 0, 0, err
	}
	library.KeepTurn(ctx, s.Store, turn)
	s.CachePoster(ctx, t.ID, sh.Poster, by)
	added := map[string]any{"why_added": t.WhyAdded, "seasons": opt.Seasons, "new_seasons": opt.NewSeasons, "episode_order": opt.EpisodeOrder,
		"details_source": opt.Source, "episodes": sync.EpisodesAdded, "wanted": countWanted(ctx, s.Store.Read(), t.ID)}
	if opt.ListName != "" {
		added["list_name"] = opt.ListName
	}
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventTitleAdded, TitleID: &t.ID, Summary: "Added " + t.Name,
		Data: added, GroupKey: library.GroupKey(t.ID)})
	var params map[string]any
	if opt.SearchOnAdd {
		params = map[string]any{"then": []any{library.StepSearchShow}}
	}
	jobID, _, err := s.Queue.Enqueue(ctx, library.KindScanTitle, &domain.Subject{Type: "title", ID: t.ID}, params, "scan_title:"+strconv.FormatInt(t.ID, 10), by)
	return t.ID, jobID, err
}

// SeasonVersion is one season and Version of a show to search.
type SeasonVersion struct{ PartID, VersionID int64 }

// ShowSeasonsToSearch lists, for a whole-show search, every season with an
// episode kept up to date that is looking for a copy, in a show and
// Version kept up to date, or with a Slot that wants its episode itself.
func ShowSeasonsToSearch(ctx context.Context, db database.Lister, titleID int64) ([]SeasonVersion, error) {
	return seasonsToSearch(ctx, db, titleID, "0")
}

// ShowSeasonsByHand is ShowSeasonsToSearch for a person's search, which also
// looks for episodes whose files are gone from disk.
func ShowSeasonsByHand(ctx context.Context, db database.Lister, titleID int64) ([]SeasonVersion, error) {
	return seasonsToSearch(ctx, db, titleID, mediafiles.GoneSlotSQL)
}

func seasonsToSearchSQL(also string) string {
	return `SELECT DISTINCT p.id, s.version_id FROM parts p JOIN items i ON i.part_id = p.id JOIN slots s ON s.item_id = i.id
		JOIN titles t ON t.id = p.title_id JOIN versions v ON v.id = s.version_id
		WHERE p.title_id = ? AND t.keep_up_to_date = 1 AND COALESCE(s.keep_up_to_date, v.keep_up_to_date = 1 AND p.keep_up_to_date = 1 AND i.keep_up_to_date = 1) = 1
		AND i.dropped_at IS NULL
		AND (+s.state IN ('wanted', 'better_wanted', 'failed', 'rejected', 'stalled') OR ` + also + `) ORDER BY p.number, s.version_id`
}

func seasonsToSearch(ctx context.Context, db database.Lister, titleID int64, also string) ([]SeasonVersion, error) {
	rows, err := db.QueryContext(ctx, seasonsToSearchSQL(also), titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []SeasonVersion
	for rows.Next() {
		var x SeasonVersion
		if err := rows.Scan(&x.PartID, &x.VersionID); err != nil {
			return nil, err
		}
		list = append(list, x)
	}
	return list, rows.Err()
}

// searchShow is the whole-show search after a new show's scan: an
// automatic search of each season, queued the way the missing search and
// a failed download queue one (no by_hand, so the release gate holds).
func (s *Service) searchShow(ctx context.Context, titleID int64, by domain.Actor) error {
	list, err := ShowSeasonsToSearch(ctx, s.Store.Read(), titleID)
	if err != nil {
		return err
	}
	for _, x := range list {
		if _, _, err := s.Queue.Enqueue(ctx, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: x.PartID},
			map[string]any{"version_id": x.VersionID}, fmt.Sprintf("search_season:%d:%d", x.PartID, x.VersionID), by); err != nil {
			return err
		}
	}
	return nil
}

// countWantedSQL starts from the title's items, not from every wanted Slot.
const countWantedSQL = "SELECT count(*) FROM items i CROSS JOIN slots sl ON sl.item_id = i.id WHERE i.title_id = ? AND sl.state = 'wanted'"

func countWanted(ctx context.Context, db database.Querier, titleID int64) int {
	var n int
	_ = db.QueryRowContext(ctx, countWantedSQL, titleID).Scan(&n)
	return n
}

// SetSeason switches Keep up to date for one season and all its episodes.
func (s *Service) SetSeason(ctx context.Context, titleID int64, number int, keep bool, by domain.Actor) error {
	var t mediafiles.Title
	err := s.Store.Write(ctx, recheckAfter(ctx, &titleID, by, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "titles", titleID, &t); err != nil {
			return err
		}
		if t.Kind != "show" {
			return library.ErrNotShow
		}
		var partID int64
		if err := tx.QueryRow("SELECT id FROM parts WHERE title_id = ? AND kind = 'season' AND number = ?", titleID, number).Scan(&partID); errors.Is(err, sql.ErrNoRows) {
			return library.ErrNoSuchSeason
		} else if err != nil {
			return err
		}
		ts, who := database.FormatTime(s.Clock()), library.ActorText(by)
		if _, err := tx.Exec("UPDATE parts SET keep_up_to_date = ?, updated_at = ?, updated_by = ? WHERE id = ?", keep, ts, who, partID); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE items SET keep_up_to_date = ?, updated_at = ?, updated_by = ? WHERE part_id = ?", keep, ts, who, partID)
		return err
	}))
	if err != nil {
		return err
	}
	word := map[bool]string{true: "on", false: "off"}[keep]
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventSeasonChanged, TitleID: &titleID,
		Summary: fmt.Sprintf("%s season %d: Keep up to date %s", t.Name, number, word), Data: map[string]any{"season": number, "keep_up_to_date": keep},
		GroupKey: library.GroupKey(titleID)})
	return nil
}

// keepHaveTx keeps the episodes that have a file up to date, with their
// seasons. versionID 0 counts a file in any Version. With only set, every
// other episode and season is switched off and Specials stay off, as the
// old apps' "existing" choice does.
func keepHaveTx(tx *sql.Tx, titleID, versionID int64, only bool, ts, who string) error {
	has := "SELECT item_id FROM slots WHERE file_id IS NOT NULL AND (? = 0 OR version_id = ?)"
	if only {
		if _, err := tx.Exec(`UPDATE slots SET keep_up_to_date = NULL WHERE keep_up_to_date IS NOT NULL
			AND item_id IN (SELECT id FROM items WHERE title_id = ? AND kind = 'episode')`, titleID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE items SET keep_up_to_date = CASE WHEN id IN (`+has+`)
			AND part_id IN (SELECT id FROM parts WHERE title_id = ? AND kind = 'season' AND number > 0) THEN 1 ELSE 0 END, updated_at = ?, updated_by = ?
			WHERE title_id = ? AND kind = 'episode'`, versionID, versionID, titleID, ts, who, titleID); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE parts SET keep_up_to_date = CASE WHEN id IN (SELECT part_id FROM items WHERE title_id = ? AND kind = 'episode' AND keep_up_to_date = 1) THEN 1 ELSE 0 END,
			updated_at = ?, updated_by = ? WHERE title_id = ? AND kind = 'season'`, titleID, ts, who, titleID)
		return err
	}
	if _, err := tx.Exec(`UPDATE items SET keep_up_to_date = 1, updated_at = ?, updated_by = ? WHERE title_id = ? AND kind = 'episode' AND keep_up_to_date = 0
		AND id IN (`+has+`) AND part_id IN (SELECT id FROM parts WHERE title_id = ? AND kind = 'season' AND number > 0)`, ts, who, titleID, versionID, versionID, titleID); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE parts SET keep_up_to_date = 1, updated_at = ?, updated_by = ? WHERE title_id = ? AND kind = 'season' AND keep_up_to_date = 0 AND number > 0
		AND id IN (SELECT part_id FROM items WHERE id IN (`+has+`))`, ts, who, titleID, versionID, versionID)
	return err
}

// KeepOnlyHave keeps exactly the episodes that have a file up to date,
// and their seasons; everything else, Specials included, is switched off.
// It is the old apps' season pass choice "existing".
func (s *Service) KeepOnlyHave(ctx context.Context, titleID int64, by domain.Actor) error {
	var t mediafiles.Title
	err := s.Store.Write(ctx, recheckAfter(ctx, &titleID, by, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "titles", titleID, &t); err != nil {
			return err
		}
		if t.Kind != "show" {
			return library.ErrNotShow
		}
		return keepHaveTx(tx, titleID, 0, true, database.FormatTime(s.Clock()), library.ActorText(by))
	}))
	if err != nil {
		return err
	}
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventSeasonChanged, TitleID: &titleID,
		Summary: t.Name + ": Keep up to date only episodes you have", Data: map[string]any{"keep_up_to_date": "existing"},
		GroupKey: library.GroupKey(titleID)})
	return nil
}

// KeepEpisodes keeps single episodes of one season up to date. A season
// not kept yet is switched on with only these episodes; in a kept season
// the episodes are switched on too.
func (s *Service) KeepEpisodes(ctx context.Context, titleID int64, number int, episodes []int, by domain.Actor) error {
	if len(episodes) == 0 {
		return nil
	}
	var t mediafiles.Title
	err := s.Store.Write(ctx, recheckAfter(ctx, &titleID, by, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "titles", titleID, &t); err != nil {
			return err
		}
		if t.Kind != "show" {
			return library.ErrNotShow
		}
		var partID int64
		var keep bool
		if err := tx.QueryRow("SELECT id, keep_up_to_date FROM parts WHERE title_id = ? AND kind = 'season' AND number = ?", titleID, number).Scan(&partID, &keep); errors.Is(err, sql.ErrNoRows) {
			return library.ErrNoSuchSeason
		} else if err != nil {
			return err
		}
		ts, who := database.FormatTime(s.Clock()), library.ActorText(by)
		if !keep {
			if _, err := tx.Exec("UPDATE parts SET keep_up_to_date = 1, updated_at = ?, updated_by = ? WHERE id = ?", ts, who, partID); err != nil {
				return err
			}
			if _, err := tx.Exec("UPDATE items SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE part_id = ? AND kind = 'episode' AND keep_up_to_date = 1", ts, who, partID); err != nil {
				return err
			}
		}
		args := []any{ts, who, partID}
		for _, n := range episodes {
			args = append(args, n)
		}
		_, err := tx.Exec("UPDATE items SET keep_up_to_date = 1, updated_at = ?, updated_by = ? WHERE part_id = ? AND kind = 'episode' AND json_extract(numbers, '$.episode') IN ("+
			strings.TrimSuffix(strings.Repeat("?,", len(episodes)), ",")+")", args...)
		return err
	}))
	if err != nil {
		return err
	}
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventSeasonChanged, TitleID: &titleID,
		Summary: fmt.Sprintf("%s season %d: Keep up to date on for %d episodes", t.Name, number, len(episodes)), Data: map[string]any{"season": number, "episodes": episodes},
		GroupKey: library.GroupKey(titleID)})
	return nil
}

// KeepFuture switches a show in the Library to Future seasons only: what it
// keeps stays kept, episodes still to air (and their seasons) are kept up
// to date, and seasons found later are wanted.
func (s *Service) KeepFuture(ctx context.Context, titleID int64, by domain.Actor) error {
	var t mediafiles.Title
	err := s.Store.Write(ctx, recheckAfter(ctx, &titleID, by, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "titles", titleID, &t); err != nil {
			return err
		}
		if t.Kind != "show" {
			return library.ErrNotShow
		}
		now := s.Clock()
		choice := library.SeasonsFuture
		t.KeepUpToDate, t.NewPartsPolicy, t.SeasonChoice, t.FutureFrom = true, "all", &choice, &now
		if err := database.Update(tx, "titles", &t, by); err != nil {
			return err
		}
		ts, who := database.FormatTime(now), library.ActorText(by)
		ahead := "(air_date IS NULL OR air_date > ?)"
		if _, err := tx.Exec("UPDATE items SET keep_up_to_date = 1, updated_at = ?, updated_by = ? WHERE title_id = ? AND kind = 'episode' AND keep_up_to_date = 0 AND "+ahead,
			ts, who, titleID, ts); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE parts SET keep_up_to_date = 1, updated_at = ?, updated_by = ? WHERE title_id = ? AND kind = 'season' AND number > 0 AND keep_up_to_date = 0
			AND id IN (SELECT part_id FROM items WHERE title_id = ? AND kind = 'episode' AND `+ahead+`)`, ts, who, titleID, titleID, ts)
		return err
	}))
	if err != nil {
		return err
	}
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventSeasonChanged, TitleID: &titleID,
		Summary: t.Name + ": Future seasons only", Data: map[string]any{"season_choice": library.SeasonsFuture}, GroupKey: library.GroupKey(titleID)})
	return nil
}

// SetEpisode switches Keep up to date for one episode.
func (s *Service) SetEpisode(ctx context.Context, itemID int64, keep bool, by domain.Actor) (mediafiles.Item, error) {
	var it mediafiles.Item
	err := s.Store.Write(ctx, recheckAfter(ctx, &it.TitleID, by, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "items", itemID, &it); err != nil {
			return err
		}
		if it.Kind != "episode" {
			return database.ErrNotFound
		}
		it.KeepUpToDate = keep
		return database.Update(tx, "items", &it, by)
	}))
	if err != nil {
		return it, err
	}
	var name string
	_ = s.Store.Read().QueryRowContext(ctx, "SELECT name FROM titles WHERE id = ?", it.TitleID).Scan(&name)
	label := fmt.Sprintf("S%02dE%02d", library.Deref(it.Numbers.Season), library.Deref(it.Numbers.Episode))
	word := map[bool]string{true: "on", false: "off"}[keep]
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventSeasonChanged, TitleID: &it.TitleID,
		Summary: fmt.Sprintf("%s %s: Keep up to date %s", name, label, word), Data: map[string]any{"item_id": it.ID, "keep_up_to_date": keep},
		GroupKey: library.GroupKey(it.TitleID)})
	return it, nil
}

// SetEpisodeInVersion makes one Version's own choice for an episode: keep
// true wants it in that Version whatever the episode and the Version say,
// false leaves it out there, nil follows them again. The other Versions
// are not changed, so a dubbed Version that is not kept up to date can
// want only the episodes asked for in it.
func (s *Service) SetEpisodeInVersion(ctx context.Context, itemID, versionID int64, keep *bool, by domain.Actor) (mediafiles.Item, mediafiles.Slot, mediafiles.Version, error) {
	var it mediafiles.Item
	var sl mediafiles.Slot
	var v mediafiles.Version
	err := s.Store.Write(ctx, recheckAfter(ctx, &it.TitleID, by, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "items", itemID, &it); err != nil {
			return err
		}
		if it.Kind != "episode" {
			return database.ErrNotFound
		}
		if err := database.Get(ctx, tx, "versions", versionID, &v); err != nil {
			return err
		}
		slots, err := database.Select[mediafiles.Slot](ctx, tx, "slots", "item_id = ? AND version_id = ?", itemID, versionID)
		if err != nil {
			return err
		}
		if len(slots) == 0 {
			return database.ErrNotFound
		}
		sl = slots[0]
		sl.KeepUpToDate = keep
		return database.Update(tx, "slots", &sl, by)
	}))
	if err != nil {
		return it, sl, v, err
	}
	var name string
	_ = s.Store.Read().QueryRowContext(ctx, "SELECT name FROM titles WHERE id = ?", it.TitleID).Scan(&name)
	// The episode line of SetEpisode, with the Version beside the episode and what the Slot now does.
	label := fmt.Sprintf("S%02dE%02d (%s)", library.Deref(it.Numbers.Season), library.Deref(it.Numbers.Episode), v.Label)
	word := map[bool]string{true: "on", false: "off"}[mediafiles.SlotKept(sl, it.KeepUpToDate, v.KeepUpToDate)]
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventSeasonChanged, TitleID: &it.TitleID,
		Summary: fmt.Sprintf("%s %s: Keep up to date %s", name, label, word), Data: map[string]any{"item_id": it.ID, "version_id": v.ID, "keep_up_to_date": keep},
		GroupKey: library.GroupKey(it.TitleID)})
	return it, sl, v, nil
}

// narrowEpisodesTx stops keeping up to date every kept episode of a show
// that keepEpisode says no to.
func narrowEpisodesTx(ctx context.Context, tx *sql.Tx, titleID int64, keepEpisode func(season, episode int, aired *time.Time) bool, by domain.Actor) error {
	its, err := database.Select[mediafiles.Item](ctx, tx, "items", "title_id = ? AND kind = 'episode' AND keep_up_to_date = 1", titleID)
	if err != nil {
		return err
	}
	for i := range its {
		it := &its[i]
		season, episode := 0, 0
		if it.Numbers.Season != nil {
			season = *it.Numbers.Season
		}
		if it.Numbers.Episode != nil {
			episode = *it.Numbers.Episode
		}
		if keepEpisode(season, episode, it.AirDate) {
			continue
		}
		it.KeepUpToDate = false
		if err := database.Update(tx, "items", it, by); err != nil {
			return err
		}
	}
	return nil
}

// findByName looks a show up on p by the name of the same show found on
// another source, and reads it by p's own id. It takes a hit only when the
// TVDB or IMDb id agrees, never on the name alone.
func findByName(ctx context.Context, p metadata.ShowProvider, source string, other metadata.Show) (metadata.Show, bool) {
	if other.Name == "" || (other.IDs["tvdb"] == "" && other.IDs["imdb"] == "") {
		return metadata.Show{}, false
	}
	hits, err := p.SearchShows(ctx, other.Name)
	if err != nil {
		return metadata.Show{}, false
	}
	for _, h := range hits {
		if id := h.IDs[source]; id != "" && metadata.SameShow(other, h) {
			if m, err := p.Show(ctx, source+":"+id); err == nil {
				return m, true
			}
			break
		}
	}
	return metadata.Show{}, false
}
