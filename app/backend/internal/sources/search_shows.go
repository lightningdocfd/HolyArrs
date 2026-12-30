package sources

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const (
	// Show search settings.
	SettingMissingShows = "missing_search_shows"
	SettingPackUpgrade  = "season_pack_upgrade"
	SettingPackPrefer   = "season_pack_prefer"
	SettingMultiSeason  = "multi_season_packs"
)

// showRules are the season pack settings read once per search.
type showRules struct {
	packAny     bool
	packsFirst  bool
	multiSeason bool
}

func (s *Searcher) showRules(ctx context.Context) showRules {
	db := s.Store.Read()
	return showRules{
		packAny:     Setting(ctx, db, SettingPackUpgrade) == "any",
		packsFirst:  Setting(ctx, db, SettingPackPrefer) == "always",
		multiSeason: Setting(ctx, db, SettingMultiSeason) == "true",
	}
}

// epSlot is one episode of a show with its Slot in one Version.
type epSlot struct {
	ref mediafiles.EpisodeRef
	it  mediafiles.Item
	// sl is nil when the episode has no Slot in this Version.
	sl      *mediafiles.Slot
	cur     *mediafiles.Current
	hasFile bool
	// kept means the show is kept up to date and the Slot is wanted (mediafiles.SlotKept).
	kept bool
	// soon means aired, or airing within a day, when season packs may be taken.
	soon bool
	// placeholder means a last episode with no air date after a season that
	// finished airing a while ago; it does not hold back the season's packs.
	placeholder bool
	runtime     int
}

// showSet is a show search: the show's episodes in one Version and the Slots asked for.
type showSet struct {
	ti     mediafiles.Title
	ver    mediafiles.Version
	pr     mediafiles.PickRules
	eps    []epSlot
	target map[int64]bool
	// notOut holds target Slots that were not out yet; a hand search skips that gate.
	notOut map[int64]bool
	// single is an episode search, where season packs are refused.
	single bool
	// window is set when the show takes season packs that many episodes ahead
	// (qBittorrent only): an episode search may take a pack for its next
	// episodes when no single episode passes. packed holds the episode Items of
	// a pack already being fetched that way.
	window int
	packed map[int64]bool
	// listing is a search that only lists Releases for a person to pick from.
	listing bool
	// seasonNames are the show's real season names by season number, which
	// Releases may use instead of "S02".
	seasonNames map[int]string
	// seasonWords are the other names a person gave the seasons.
	seasonWords map[int][]mediafiles.SeasonWord
	// upgrades are the Slots a release policy says the Release judged now improves, with its reason; judgeShow sets it per Release.
	upgrades map[int64]string
	// otherCopy is what other copies take of each episode Item, when this is
	// the show's 4K copy (mediafiles.OtherCopies); judgeShow sets it.
	otherCopy map[int64]int
	// protected holds the Slots whose copy is protected; a release policy never sees or upgrades them. Read once per judging pass, and only when the profile asks a policy.
	protected map[int64]bool
}

// packWindow is how many episodes ahead the show takes season packs, or 0
// when it takes whole seasons (the setting is off, or no qBittorrent HolyArrs
// may change takes its torrents).
func (s *Searcher) packWindow(ctx context.Context, ti mediafiles.Title) int {
	if ti.Kind != "show" || ti.PackWindow <= 0 || s.PackReady == nil || !s.PackReady(ctx, ti.Tags) {
		return 0
	}
	return ti.PackWindow
}

// EpisodeLabel names an episode item: S01E02, or its air day for a daily show.
func EpisodeLabel(it mediafiles.Item) string {
	s, e := 0, 0
	if it.Numbers.Season != nil {
		s = *it.Numbers.Season
	}
	if it.Numbers.Episode != nil {
		e = *it.Numbers.Episode
	}
	return fmt.Sprintf("S%02dE%02d", s, e)
}

// loadShow reads a show's episodes with their Slots in one Version.
func (s *Searcher) loadShow(ctx context.Context, ti mediafiles.Title, ver mediafiles.Version) (showSet, error) {
	db := s.Store.Read()
	set := showSet{ti: ti, ver: ver, target: map[int64]bool{}, notOut: map[int64]bool{}}
	if err := mediafiles.LoadPickRules(ctx, db, ver.PickRulesID, &set.pr); err != nil {
		return set, err
	}
	parts, err := mediafiles.PartsOfTitle(ctx, db, ti.ID)
	if err != nil {
		return set, err
	}
	set.nameSeasons(parts)
	partKept, partLive := map[int64]bool{}, map[int64]bool{}
	for _, p := range parts {
		partKept[p.ID] = p.KeepUpToDate && p.DroppedAt == nil
		partLive[p.ID] = p.DroppedAt == nil
	}
	its, err := mediafiles.EpisodesOfTitle(ctx, db, ti.ID)
	if err != nil {
		return set, err
	}
	slots, err := mediafiles.VersionSlotsOfTitle(ctx, db, ver.ID, ti.ID)
	if err != nil {
		return set, err
	}
	byItem := map[int64]*mediafiles.Slot{}
	for i := range slots {
		byItem[slots[i].ItemID] = &slots[i]
	}
	curBatch := newSlotCurrentBatch(ctx, db, ti, ver, slots, set.pr)
	soon := time.Now().Add(24 * time.Hour)
	for _, it := range its {
		e := epSlot{it: it, sl: byItem[it.ID]}
		e.ref = mediafiles.RefOf(it)
		if it.Runtime != nil {
			e.runtime = *it.Runtime
		}
		e.soon = it.AirDate != nil && !it.AirDate.After(soon)
		itemKept := it.KeepUpToDate && (it.PartID == nil || partKept[*it.PartID])
		e.kept = ti.KeepUpToDate && itemKept && ver.KeepUpToDate
		if e.sl != nil {
			e.kept = ti.KeepUpToDate && (it.PartID == nil || partLive[*it.PartID]) && mediafiles.SlotKept(*e.sl, itemKept, ver.KeepUpToDate)
		}
		if e.sl != nil {
			e.cur, e.hasFile = curBatch.of(ctx, db, it, *e.sl)
		}
		set.eps = append(set.eps, e)
	}
	// A leftover file in the folder may be an empty episode: no copy is
	// looked for beside it until a person matches or dismisses it.
	refs := make([]mediafiles.EpisodeRef, len(set.eps))
	for i, e := range set.eps {
		refs[i] = e.ref
	}
	held, err := mediafiles.LeftoverEpisodes(ctx, db, ver.ID, set.order(), func() ([]mediafiles.EpisodeRef, error) { return refs, nil })
	if err != nil {
		return set, err
	}
	for i := range set.eps {
		if e := &set.eps[i]; e.sl != nil && e.sl.FileID == nil && held[e.it.ID] {
			e.kept = false
		}
	}
	// The last dated episode of each season, to spot placeholders after it.
	last := map[int]epSlot{}
	for _, e := range set.eps {
		if l, ok := last[e.ref.Season]; e.it.AirDate != nil && (!ok || e.ref.Episode > l.ref.Episode) {
			last[e.ref.Season] = e
		}
	}
	// Only one undated episode straight after it is a placeholder; a run of
	// undated ones is a real unaired stretch.
	after := map[int]int{}
	for _, e := range set.eps {
		if l, ok := last[e.ref.Season]; ok && e.it.AirDate == nil && e.ref.Episode > l.ref.Episode {
			after[e.ref.Season]++
		}
	}
	settled := time.Now().AddDate(0, 0, -14)
	for i := range set.eps {
		e := &set.eps[i]
		l, ok := last[e.ref.Season]
		e.placeholder = e.ref.Season > 0 && e.it.AirDate == nil && ok && e.ref.Episode == l.ref.Episode+1 && after[e.ref.Season] == 1 && l.it.AirDate.Before(settled)
	}
	return set, nil
}

func (set showSet) ref() mediafiles.TitleRef {
	r := mediafiles.TitleRef{ID: set.ti.ID, Name: set.ti.SearchName(), Aliases: set.ti.SearchAliases(), Kind: "show", SourceIDs: set.ti.SourceIDs, SeasonNames: set.seasonNames, SeasonWords: set.seasonWords}
	if set.ti.Year != nil {
		r.Year = *set.ti.Year
	}
	if set.ti.OriginalLanguage != nil {
		r.OriginalLanguage = *set.ti.OriginalLanguage
	}
	return r
}

// sourceIDRule marks a Release matched by the id its Source gave.
const sourceIDRule = mediafiles.SourceIDRule

// sameID says the ids a Source gives for a release are this show's (TVDB
// or IMDb), so the release is the show's even when its name or year is not.
// The TMDB id decides only for a show with neither: TMDB can list as one show
// what TVDB lists as two.
func (set showSet) sameID(it Item) bool {
	if tvdbOf(set.ti.SourceIDs) == 0 && imdbOf(set.ti.SourceIDs) == "" {
		tmdb, _ := strconv.Atoi(set.ti.TrustedTMDB())
		return it.TMDb > 0 && it.TMDb == tmdb
	}
	return idsAre(set.ti.SourceIDs, it)
}

// labels names each episode Slot, like S01E02.
func (set showSet) labels() map[int64]string {
	out := map[int64]string{}
	for _, e := range set.eps {
		if e.sl != nil {
			out[e.sl.ID] = e.ref.Label()
		}
	}
	return out
}

func (set showSet) order() string {
	if set.ti.EpisodeOrder != nil {
		return *set.ti.EpisodeOrder
	}
	return "aired"
}

// coverLabel names the episodes a release holds in a few words.
func coverLabel(eps []*epSlot) string {
	if len(eps) == 0 {
		return "no episode"
	}
	if len(eps) > 3 {
		seasons := []string{}
		for _, e := range eps {
			n := fmt.Sprintf("%d", e.ref.Season)
			if !slices.Contains(seasons, n) {
				seasons = append(seasons, n)
			}
		}
		return fmt.Sprintf("%d episodes of season %s", len(eps), strings.Join(seasons, ", "))
	}
	ls := make([]string, len(eps))
	for i, e := range eps {
		ls[i] = e.ref.Label()
	}
	return strings.Join(ls, ", ")
}

var lookingNow = []mediafiles.SlotState{mediafiles.SlotWanted, mediafiles.SlotBetterWanted}

// judgeShow judges every release for a show search and ranks them.
func (s *Searcher) judgeShow(ctx context.Context, set showSet, all []found, hand, skipGate bool, rules showRules) ([]mediafiles.ReleaseFacts, []mediafiles.Verdict, error) {
	bad := s.dangerousSeen(ctx)
	refs := make([]mediafiles.EpisodeRef, len(set.eps))
	byItem := map[int64]*epSlot{}
	for i := range set.eps {
		refs[i] = set.eps[i].ref
		byItem[set.eps[i].it.ID] = &set.eps[i]
	}
	slotIDs := make([]int64, 0, len(set.eps))
	for i := range set.eps {
		if set.eps[i].sl != nil {
			slotIDs = append(slotIDs, set.eps[i].sl.ID)
		}
	}
	turnedFor := s.turnedDownFor(ctx, slotIDs)
	if set.window > 0 {
		rules.packAny = false // every episode of the window must gain
	}
	tref := set.ref()
	checks := Checks(ctx, s.Store.Read())
	body := withVersionAudio(set.pr.Body, set.ver.AudioLanguages)
	var err error
	if set.otherCopy, err = mediafiles.OtherCopies(ctx, s.Store.Read(), set.ver); err != nil {
		return nil, nil, err
	}
	rels := make([]mediafiles.ReleaseFacts, len(all))
	vs := make([]mediafiles.Verdict, len(all))
	ms := make([]mediafiles.Match, len(all))
	byIDs := make([]bool, len(all))
	namesake, doubts := s.namesakes(ctx, tref), make([]doubt, len(all))
	var asks []policyAsk
	if body.ReleasePolicy != "" && s.ReleasePolicy != nil {
		set.protected = map[int64]bool{}
		for _, e := range set.eps {
			if e.sl != nil && e.cur != nil && slotHasProtectedCopy(ctx, s.Store.Read(), e.sl.ID) {
				set.protected[e.sl.ID] = true
			}
		}
	}
	for i, f := range all {
		p := parseItem(f.item, releasename.Hints{Size: f.item.Size, Show: true, MultiLanguages: f.src.MultiLanguages, NoLanguage: f.src.NoLanguageLanguages}, tref)
		rels[i] = mediafiles.ReleaseFacts{Name: f.item.Title, Parse: p, Size: f.item.Size, Protocol: f.item.Protocol, Seeders: f.item.Seeders, ClaimedSeeders: f.item.ClaimedSeeders,
			PublishedAt: f.item.Published, InfoHash: f.item.InfoHash, SourcePriority: f.src.Priority, Freeleech: f.item.Freeleech, Dangerous: bad.has(listingHash(f.item.InfoHash, f.item.Link), f.item.Title)}
		m := mediafiles.MatchRelease(p, []mediafiles.TitleRef{tref})
		sameID := f.byID || set.sameID(f.item)
		doubts[i] = namesake(f, p, sameID)
		byID := sameID // kept with the Release even when the name says it too: a show of the same name may be added while it waits
		if byID && m.Title == nil {
			m = mediafiles.Match{Title: &tref, Conf: releasename.Sure, Detail: tref.Name + " by the id the Source gives"}
		}
		ms[i], byIDs[i] = m, byID
		if m.Title != nil && body.ReleasePolicy != "" {
			// The slots the name's episodes match, before any per-Slot gain filter.
			if slots := set.policySlots(p, refs, byItem); len(slots) > 0 {
				asks = append(asks, policyAsk{idx: i, slots: slots})
			}
		}
	}
	var pv *policyView
	if len(asks) > 0 {
		current := map[int64]string{}
		for _, a := range asks {
			for _, id := range a.slots {
				for k := range set.eps {
					if e := &set.eps[k]; e.sl != nil && e.sl.ID == id && e.cur != nil {
						current[id] = s.currentReleaseName(ctx, *e.sl)
					}
				}
			}
		}
		pv = s.policyEvaluate(ctx, body.ReleasePolicy, all, asks, current)
	}
	for i, f := range all {
		m, byID := ms[i], byIDs[i]
		pv.prepare(i, &rels[i])
		set.upgrades = pv.upgradesOf(i)
		ss := mediafiles.SlotSet{Match: m, MinSeeders: f.src.MinSeeders, FreeleechOnly: f.src.Limits.FreeleechOnly, HandSearch: hand, Listing: set.listing, SkipGate: skipGate, Out: true,
			Checks: checks}
		if byID {
			// Kept with the Release, so it stays matched when it is judged again while it waits.
			ss.MatchReasons = append(ss.MatchReasons, mediafiles.Reason{Step: "match", Rule: mediafiles.SourceIDRule, Effect: "pass", Detail: "the Source's id for it is this show's"})
		}
		if ss.Match.Title != nil {
			set.lines(&ss, rels[i], refs, byItem, rules, turnedFor)
		}
		if len(ss.SlotIDs) == 1 && ss.Current != nil {
			// Judge compares one Slot's copy: the advice for that Slot.
			rels[i].PolicyUpgrade = set.upgrades[ss.SlotIDs[0]]
		}
		rels[i].WholeMinutes = ss.WholeMinutes
		rels[i].Parse.Languages = mediafiles.AudioNamed(rels[i], ss)
		vs[i] = copyChoiceVerdict(set.ti, set.ver, body.Language, "", rels[i], mediafiles.Judge(rels[i], ss, body), checks.NameShowsAudio)
		if doubts[i].why != "" { // after the other reasons, which a person picking by hand needs to see
			vs[i].Passed, vs[i].Outcome, vs[i].HoldUntil = false, "refused", nil
			vs[i].Reasons = append(vs[i].Reasons, matchFail(doubts[i].rule, doubts[i].why))
		}
	}
	s.refuseLive(ctx, all, vs)
	s.refuseFake(ctx, set.ti, all, vs)
	if set.window > 0 {
		packWindow(rels, vs)
	}
	s.refuseOverLimits(ctx, rels, vs, time.Now())
	s.holdStalled(ctx, rels, vs, hand, time.Now())
	for i := range vs {
		pv.finish(i, &vs[i])
	}
	if rules.packsFirst {
		mediafiles.RankPacksFirst(rels, vs, body)
	} else {
		mediafiles.Rank(rels, vs, body)
	}
	return rels, vs, nil
}

func matchFail(rule, detail string) mediafiles.Reason {
	return mediafiles.Reason{Step: "match", Rule: rule, Effect: "fail", Detail: detail}
}

// lines works out which episodes and Slots a show release covers and applies
// the season pack rules.
func (set showSet) lines(ss *mediafiles.SlotSet, rel mediafiles.ReleaseFacts, refs []mediafiles.EpisodeRef, byItem map[int64]*epSlot, rules showRules,
	turnedFor func(int64) []string) {
	p := rel.Parse
	found, past, why := mediafiles.MatchRun(p, set.order(), refs)
	if why != "" {
		ss.MatchReasons = append(ss.MatchReasons, matchFail("episode", why))
		return
	}
	covered := make([]*epSlot, 0, len(found))
	for _, r := range found {
		covered = append(covered, byItem[r.ItemID])
	}
	for _, e := range covered {
		if e != nil && e.it.Name != nil {
			ss.EpisodeTitles = append(ss.EpisodeTitles, *e.it.Name)
		}
	}
	held := "holds " + coverLabel(covered)
	if len(found) == 1 && mediafiles.ByName(p, found[0]) {
		held += fmt.Sprintf(" (its name says %s; its number says S%02dE%02d)", p.Show.Name, p.Show.Seasons[0], p.Show.Episodes[0])
	}
	ss.MatchReasons = append(ss.MatchReasons, mediafiles.Reason{Step: "match", Rule: "episode", Effect: "pass", Detail: held})
	if past != "" {
		ss.MatchReasons = append(ss.MatchReasons, mediafiles.Reason{Step: "match", Rule: "episode_past_end", Effect: "warn",
			Detail: "the name also lists " + past + ", which the show does not have; the rest is matched"})
	}
	pack := mediafiles.IsPack(p)
	if !set.listing && set.ti.SeasonChoice != nil && *set.ti.SeasonChoice == "pilot" && (pack || len(found) > 1) && !allKept(covered) {
		ss.MatchReasons = append(ss.MatchReasons, matchFail("pilot_only", "only the pilot is selected; takes a single episode release"))
		return
	}
	if (p.Kind.Value == releasename.KindMultiSeason || p.Kind.Value == releasename.KindComplete) && !rules.multiSeason {
		ss.MatchReasons = append(ss.MatchReasons, matchFail("several_seasons", "holds more than one season; Releases with several seasons are not taken (Settings > Search)"))
		return
	}
	partial := pack && set.window > 0 && rel.Protocol == "torrent"
	if partial && (p.Kind.Value == releasename.KindMultiSeason || p.Kind.Value == releasename.KindComplete) {
		ss.MatchReasons = append(ss.MatchReasons, matchFail("several_seasons", "holds more than one season; a season pack a few episodes at a time must hold one"))
		return
	}
	if set.single && pack && !partial {
		ss.MatchReasons = append(ss.MatchReasons, matchFail("season_pack", "a season pack; an episode search takes only that episode"))
		return
	}
	asked := false
	for _, e := range covered {
		asked = asked || e.sl != nil && set.target[e.sl.ID]
	}
	if !asked {
		ss.MatchReasons = append(ss.MatchReasons, matchFail("not_asked", "holds "+coverLabel(covered)+", not what was searched for"))
		return
	}
	runtime, whole := 0, past == ""
	for _, e := range covered {
		runtime += e.runtime
		whole = whole && e.runtime > 0
	}
	ss.RuntimeMinutes = runtime
	if whole {
		ss.WholeMinutes = runtime
	}
	// No length known: count the episodes instead.
	if runtime == 0 {
		ss.FloorEpisodes = len(covered)
	}
	for _, e := range covered {
		if a := e.it.AirDate; a != nil && (ss.OutSince == nil || a.After(*ss.OutSince)) {
			ss.OutSince = a
		}
	}

	if partial {
		set.windowLines(ss, rel, covered, turnedFor)
		return
	}
	if len(covered) == 1 {
		e := covered[0]
		ss.SlotIDs = []int64{e.sl.ID}
		ss.Current = e.cur
		ss.OtherCopy = set.otherCopy[e.it.ID]
		ss.TurnedDown = turnedFor(e.sl.ID)
		ss.Out = !set.notOut[e.sl.ID]
		if ss.Out {
			ss.GateDetail = e.ref.Label() + " has aired"
		} else {
			ss.GateDetail = e.ref.Label() + " has not aired yet"
		}
		return
	}

	if pack {
		for _, e := range covered {
			if e.kept && !e.soon && !e.placeholder {
				ss.Out = false
				ss.GateDetail = fmt.Sprintf("not every episode of season %d has aired (%s has not)", e.ref.Season, e.ref.Label())
				break
			}
		}
		if ss.Out {
			ss.GateDetail = "every episode it holds has aired"
		}
	}
	var noGain, turnedSome []string
	var left []int64 // listed for a person, and left to the other copy
	targetTurned := false
	for _, e := range covered {
		if e.sl == nil {
			continue
		}
		isTarget := set.target[e.sl.ID]
		if !isTarget && !(e.kept && slices.Contains(lookingNow, e.sl.State)) {
			if e.kept && e.sl.State != mediafiles.SlotNotOutYet {
				noGain = append(noGain, e.ref.Label()+" is "+strings.ReplaceAll(string(e.sl.State), "_", " "))
			}
			continue
		}
		if rel.TurnedDownIn(turnedFor(e.sl.ID)) {
			turnedSome = append(turnedSome, e.ref.Label())
			targetTurned = targetTurned || isTarget
			continue
		}
		if set.listing && set.leftToOther(rel, e) != "" {
			left = append(left, e.sl.ID)
		}
		ok, used := set.gains(rel, e)
		if !ok {
			noGain = append(noGain, e.ref.Label()+" "+set.noGainWhy(rel, e))
			continue
		}
		if used {
			ss.MatchReasons = append(ss.MatchReasons, mediafiles.Reason{Step: "better", Rule: "policy_upgrade", Effect: "pass", Detail: e.ref.Label() + ": " + set.upgrades[e.sl.ID]})
		}
		if isTarget && set.notOut[e.sl.ID] {
			ss.Out = false
			ss.GateDetail = e.ref.Label() + " has not aired yet"
		}
		ss.SlotIDs = append(ss.SlotIDs, e.sl.ID)
	}
	if len(turnedSome) > 0 {
		ss.MatchReasons = append(ss.MatchReasons, mediafiles.Reason{Step: "match", Rule: "turned_down_some", Effect: "warn",
			Detail: "turned down before for " + strings.Join(turnedSome, ", ") + "; not used for those"})
	}
	if len(noGain) > 0 {
		r := mediafiles.Reason{Step: "match", Rule: "pack_share", Effect: "warn", Detail: "not every episode would gain: " + strings.Join(noGain, "; ")}
		if !rules.packAny {
			r.Effect = "fail"
			r.Detail += " (Settings > Search: every episode must gain)"
		}
		ss.MatchReasons = append(ss.MatchReasons, r)
	}
	if len(left) > 0 && (!rules.packAny || len(ss.SlotIDs) == 0) {
		// Refused, but still these episodes', so a person can pick it with force.
		if rules.packAny {
			ss.MatchReasons = append(ss.MatchReasons, matchFail("no_gain", "every episode is left to the other copy or has a copy as good"))
		}
		ss.SlotIDs = append(ss.SlotIDs, left...)
	}
	hasTarget := false
	for _, id := range ss.SlotIDs {
		hasTarget = hasTarget || set.target[id]
	}
	switch {
	case !hasTarget && targetTurned && len(ss.SlotIDs) == 0:
		ss.TurnedDown = []string{rel.Name}
	case !hasTarget:
		ss.MatchReasons = append(ss.MatchReasons, matchFail("no_gain", "not better than the copies in place of what was searched for"))
	}
}

// gains says the Release improves on the Slot's copy, and used says it does only because a release policy advised the upgrade. A Slot with advice is compared under the Version's effective rules, as Judge reads them; every other Slot keeps the stock comparison.
func (set showSet) gains(rel mediafiles.ReleaseFacts, e *epSlot) (gains, used bool) {
	if set.leftToOther(rel, e) != "" {
		return false, false
	}
	up := set.upgrades[e.sl.ID]
	if up == "" || set.protected[e.sl.ID] {
		return mediafiles.Gains(rel, set.pr.Body, e.cur), false
	}
	rel.PolicyUpgrade = up
	return mediafiles.GainsWithPolicy(rel, withVersionAudio(set.pr.Body, set.ver.AudioLanguages), e.cur)
}

// leftToOther says why the 4K copy leaves the Release's step for this episode
// to the show's other copy, or "".
func (set showSet) leftToOther(rel mediafiles.ReleaseFacts, e *epSlot) string {
	return mediafiles.LeftToOtherCopy(rel, set.pr.Body, set.otherCopy[e.it.ID])
}

// noGainWhy says why a Release that does not gain was left out; a policy
// refusal with no kept trait to name reads as a copy as good.
func (set showSet) noGainWhy(rel mediafiles.ReleaseFacts, e *epSlot) string {
	if why := set.leftToOther(rel, e); why != "" {
		return why
	}
	if why := mediafiles.GainsWhy(rel, set.pr.Body, e.cur); why != "" {
		return why
	}
	return "already has a copy as good"
}

// policySlots lists the Slots a show Release's episodes match that this search could fill: with several episodes, only those asked for or kept and looking. Advice never widens this set.
func (set showSet) policySlots(p releasename.Result, refs []mediafiles.EpisodeRef, byItem map[int64]*epSlot) []int64 {
	found, why := mediafiles.MatchEpisodes(p, set.order(), refs)
	if why != "" {
		return nil
	}
	var out []int64
	asked := false
	for _, r := range found {
		e := byItem[r.ItemID]
		if e == nil || e.sl == nil || set.protected[e.sl.ID] {
			continue
		}
		asked = asked || set.target[e.sl.ID]
		if len(found) == 1 || set.target[e.sl.ID] || e.kept && slices.Contains(lookingNow, e.sl.State) {
			out = append(out, e.sl.ID)
		}
	}
	if !asked {
		return nil
	}
	return out
}

// showPick is one release chosen or held for some Slots of a show search.
type showPick struct {
	idx   int
	slots []int64
	held  bool
}

// pickShow takes the passing releases best first. A release holding an episode
// already taken in this pass is skipped, so each Slot gets one pick.
func (s *Searcher) pickShow(ctx context.Context, all []found, vs []mediafiles.Verdict, now time.Time) []showPick {
	order := []int{}
	for i := range vs {
		if vs[i].Passed && vs[i].Rank > 0 && len(vs[i].SlotIDs) > 0 {
			order = append(order, i)
		}
	}
	// A Release held for stalling (its own or its route's) goes after every other one while its hold
	// lasts, as in pickWinner: the next best one takes its episodes meanwhile.
	sort.SliceStable(order, func(a, b int) bool {
		x, y := vs[order[a]], vs[order[b]]
		if hx, hy := givesWay(x, now), givesWay(y, now); hx != hy {
			return hy
		}
		return x.Rank < y.Rank
	})
	taken := map[int64]bool{}
	picked := map[int64]int{} // by Source, those not held: a held one is not sent yet
	var out []showPick
	clashes := func(i int) bool { return slices.ContainsFunc(vs[i].SlotIDs, func(id int64) bool { return taken[id] }) }
	var full []int // over their Source's limit: they wait for what no other Release fills
	var room []*sourceFullError
	take := func(i int, held bool) {
		vs[i].Outcome = "chosen"
		if held {
			vs[i].Outcome = "held"
		}
		for _, id := range vs[i].SlotIDs {
			taken[id] = true
		}
		out = append(out, showPick{idx: i, slots: vs[i].SlotIDs, held: held})
	}
	var later []int // held longer than a better Release of the same Slots waits for room
	for _, i := range order {
		if clashes(i) {
			continue
		}
		if s.noDownloader(ctx, all[i].item.Protocol, &vs[i]) {
			continue
		}
		if f := limitReached(ctx, s.Store.Read(), all[i].src, now, picked[all[i].src.ID]); f != nil && !all[i].taken && !counted(ctx, s.Store.Read(), all[i].src, all[i].relID, now) {
			full, room = append(full, i), append(room, f)
			continue
		}
		waits := false
		for k, j := range full {
			waits = waits || sentLater(vs[i], room[k].until, now) && slices.ContainsFunc(vs[i].SlotIDs, func(id int64) bool { return slices.Contains(vs[j].SlotIDs, id) })
		}
		if waits {
			later = append(later, i)
			continue
		}
		held := vs[i].PolicyHold || vs[i].HoldUntil != nil && now.Before(*vs[i].HoldUntil)
		if !held && !all[i].taken { // a taken one is counted in the store already
			picked[all[i].src.ID]++
		}
		take(i, held)
	}
	for k, i := range full {
		if clashes(i) || s.followsDownload(ctx, vs[i].SlotIDs) {
			passOverForLimit(&vs[i], room[k].why)
			continue
		}
		holdForLimit(&vs[i], room[k], now)
		take(i, true)
	}
	for _, i := range later {
		if clashes(i) {
			vs[i].Outcome = "passed_over"
			continue
		}
		take(i, true)
	}
	return out
}

// windowLines fills a season pack's Slots for an episode search or a feed check of a show
// that takes packs a few episodes at a time: the next wanted episodes of the
// pack, from the earliest, as many as the window. The searched episode must be
// among them.
func (set showSet) windowLines(ss *mediafiles.SlotSet, rel mediafiles.ReleaseFacts, covered []*epSlot, turnedFor func(int64) []string) {
	for _, e := range covered {
		if set.packed[e.it.ID] {
			ss.MatchReasons = append(ss.MatchReasons, matchFail("pack_window", "this season pack is already being fetched a few episodes at a time"))
			return
		}
	}
	eps := slices.Clone(covered)
	slices.SortStableFunc(eps, func(a, b *epSlot) int {
		if a.ref.Season != b.ref.Season {
			return a.ref.Season - b.ref.Season
		}
		return a.ref.Episode - b.ref.Episode
	})
	var win []*epSlot
	for _, e := range eps {
		if len(win) < set.window && e.sl != nil && e.soon && (set.target[e.sl.ID] || e.kept && e.sl.State == mediafiles.SlotWanted) {
			win = append(win, e)
		}
	}
	var target *epSlot
	for _, e := range win {
		if set.target[e.sl.ID] {
			target = e
		}
	}
	if target == nil {
		ss.MatchReasons = append(ss.MatchReasons, matchFail("pack_window", "a season pack; it is taken for its earliest wanted episodes, and this one is not among them"))
		return
	}
	ss.TurnedDown = turnedFor(target.sl.ID)
	ss.Out = !set.notOut[target.sl.ID]
	labels := make([]string, len(win))
	for i, e := range win {
		ss.SlotIDs = append(ss.SlotIDs, e.sl.ID)
		labels[i] = e.ref.Label()
		ok, used := set.gains(rel, e)
		if !ok {
			ss.MatchReasons = append(ss.MatchReasons, matchFail("no_gain", e.ref.Label()+" "+set.noGainWhy(rel, e)))
		} else if used {
			ss.MatchReasons = append(ss.MatchReasons, mediafiles.Reason{Step: "better", Rule: "policy_upgrade", Effect: "pass", Detail: e.ref.Label() + ": " + set.upgrades[e.sl.ID]})
		}
	}
	ss.GateDetail = "season pack, " + strings.Join(labels, ", ") + " only"
}

// allKept reports whether every episode a release holds is switched on, so a
// pilot-only show whose person turned on more episodes takes packs again.
func allKept(covered []*epSlot) bool {
	for _, e := range covered {
		if e == nil || !e.it.KeepUpToDate {
			return false
		}
	}
	return true
}

// packWindow refuses a season pack when a single episode passes for one of its
// episodes. A single whose name may lack the Version's audio language (MULTI,
// DUAL) does not push out a pack whose name shows it: ranking prefers that pack
// (#2541).
func packWindow(rels []mediafiles.ReleaseFacts, vs []mediafiles.Verdict) {
	sure, seen := map[int64]bool{}, map[int64]bool{}
	for i := range vs {
		if vs[i].Passed && !mediafiles.IsPack(rels[i].Parse) {
			for _, id := range vs[i].SlotIDs {
				seen[id] = true
				sure[id] = sure[id] || !vs[i].AudioUnsure
			}
		}
	}
	for i := range vs {
		single := sure
		if vs[i].AudioUnsure {
			single = seen
		}
		if vs[i].Passed && mediafiles.IsPack(rels[i].Parse) && slices.ContainsFunc(vs[i].SlotIDs, func(id int64) bool { return single[id] }) {
			vs[i].Passed, vs[i].Outcome = false, "refused"
			vs[i].Reasons = append(vs[i].Reasons, matchFail("pack_window", "a season pack; a single episode passed, so it is taken instead"))
		}
	}
}
