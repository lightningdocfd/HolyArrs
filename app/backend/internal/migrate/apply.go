package migrate

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/migrate/secretsfile"
)

// KindMove is the Job that runs an approved move; KindUndo undoes one.
const (
	KindMove = "migrate_move"
	KindUndo = "migrate_undo"
)

// Results a report line can have. The dry run says what would happen (create,
// adopt, change); the move says what did (created, adopted, changed).
const (
	ResCreate   = "create"
	ResCreated  = "created"
	ResAdopt    = "adopt"
	ResAdopted  = "adopted"
	ResChange   = "change"
	ResChanged  = "changed"
	ResMatched  = "matched"   // mapped onto something already here
	ResAlready  = "already"   // already here (or moved before): nothing added
	ResSkipped  = "skipped"   // its group was left out, or its part is off
	ResNotFound = "not_found" // its folder is not on this server
	ResFailed   = "failed"
	ResRemoved  = "removed" // undo
	ResKept     = "kept"    // undo: left in place, with the reason
)

// Line is one item's result.
type Line struct {
	Group  string `json:"group"`
	Key    string `json:"key"`
	Name   string `json:"name"`
	Result string `json:"result"`
	Detail string `json:"detail,omitempty"`
	Needs  string `json:"needs,omitempty"`
	// Choose says this person needs (or had) the owner's Same person or
	// Leave out choice, and why: ChooseSameName, ChooseNumericID or
	// ChooseMergeGone. It stays after a choice is made, so the screen keeps
	// the row and the choice can be changed.
	Choose string `json:"choose,omitempty"`
	// Attention marks a title whose old Library folder is not here as one:
	// AttnUnreachable (it came over as wanted into another folder) or
	// AttnUnchecked (its folder is on this server but was left out, so the
	// title stays behind). Folder names that old folder.
	Attention string `json:"attention,omitempty"`
	Folder    string `json:"folder,omitempty"`
	// TitleID is the show here an AttnSeasons line is about, so the Done
	// page can open it (its name here can differ from the old app's).
	TitleID int64 `json:"title_id,omitempty"`
	// Here is the show's name here when only the old app's TMDB id found
	// it, under another name: the owner checks it is the same show.
	Here string `json:"here,omitempty"`
	// open says the choice is still missing (the person stays behind).
	open bool
	// missing names the old folder a not-found line could not find here.
	missing string
}

// Why a title's line needs a look (Line.Attention).
const (
	AttnUnreachable = "unreachable"
	AttnUnchecked   = "unchecked"
	// AttnSeasons: the show was found only by the old app's TMDB id, under
	// another name, so its files wait to be placed by hand.
	AttnSeasons = "seasons"
)

// Why a person needs the owner's choice (Line.Choose).
const (
	ChooseSameName  = "same_name"  // someone here has the same name
	ChooseNumericID = "numeric_id" // only a numeric id, which cannot prove the same person
	ChooseMergeGone = "merge_gone" // the person picked for Same person is no longer here
)

// Report is what a dry run, a move or an undo did.
type Report struct {
	Move       int64          `json:"move,omitempty"`
	Dry        bool           `json:"dry"`
	Undo       bool           `json:"undo,omitempty"`
	Apps       []string       `json:"apps"`
	At         time.Time      `json:"at"`
	Lines      []Line         `json:"lines"`
	Counts     map[string]int `json:"counts"`
	NotMoved   []NotMoved     `json:"not_moved"`
	NeedsInput []string       `json:"needs_input"`
	Notes      []string       `json:"notes,omitempty"`
	Next       []string       `json:"next"`
	// Checking counts the shows a dry run had no time to look up; they are
	// looked up after it answers, and the next dry run has them.
	Checking int `json:"checking,omitempty"`
}

// Mover runs moves. It never moves, renames or deletes a media file and
// never contacts or writes to the old apps: it works from kept Snapshots.
type Mover struct {
	// dryShows keeps the dry runs' show lookups by source and id; dryWarm
	// says the shows a dry run had no time for are being looked up.
	dryMu    sync.Mutex
	dryShows map[string]dryShow
	dryWarm  bool
	Store    *database.Store
	Library  *library.Service
	Queue    *jobs.Queue
	// PartOn says whether a part is on. The part keys are movies, shows,
	// music, subtitles and wishlist (the requests part keeps its old key);
	// nil counts every part on.
	PartOn func(part string) bool
	Now    func() time.Time
	// Secrets lets a moved Source going through Prowlarr get the Prowlarr
	// key kept from its read; nil leaves those Sources without a key.
	Secrets *secrets.Vault
}

// Register handles the move and undo Jobs.
func (m *Mover) Register(q *jobs.Queue) {
	q.Handle(KindMove, m.handle)
	q.Handle(KindUndo, m.handleUndo)
}

func (m *Mover) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

func (m *Mover) partOn(p string) bool { return m.PartOn == nil || m.PartOn(p) }

// Errors the move routes answer with; their text is safe to show.
var (
	ErrNoMove   = errors.New("no such import")
	ErrMoveBusy = errors.New("this import is still running")
	ErrUndone   = errors.New("this import was already undone")
	// ErrNoSnapshotPicked asks for at least one snapshot.
	ErrNoSnapshotPicked = errors.New("pick at least one read app")
	ErrTooManySnaps     = errors.New("pick at most 12 read apps")
	// ErrPlanChanged: the move must start from the plan its dry run showed.
	ErrPlanChanged = errors.New("the plan changed since its dry run; dry run again")
)

// LoadPlan builds the Plan for kept Snapshots.
func LoadPlan(ctx context.Context, st *database.Store, ids []int64, ch Choices) (*Plan, error) {
	if len(ids) == 0 {
		return nil, ErrNoSnapshotPicked
	}
	if len(ids) > 12 {
		return nil, ErrTooManySnaps
	}
	if err := ValidRules(ch.PathRules); err != nil {
		return nil, err
	}
	var in []Input
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		_, s, err := Get(ctx, st, id)
		if err != nil {
			return nil, err
		}
		in = append(in, Input{ID: id, Snap: s})
	}
	ch.Libraries = append(ch.Libraries, libraryFolders(ctx, st)...)
	return BuildPlan(in, ch), nil
}

// SuggestRules suggests a path rule for every old library folder that is
// not on this server as it is: to a Library folder here with the same last
// name, or else to the only Library folder here of the same kind (an old
// Sonarr "/data/TV Shows" goes to the one shows folder).
func SuggestRules(ctx context.Context, st *database.Store, p *Plan) []PathRule {
	return append(suggestUnseen(ctx, st, p), fourKRules(p, HereFolders(ctx, st))...)
}

// suggestUnseen is SuggestRules for old folders this server cannot see.
func suggestUnseen(ctx context.Context, st *database.Store, p *Plan) []PathRule {
	var here []string
	kindOf := map[string]string{}
	rows, err := st.Read().QueryContext(ctx, "SELECT path, kind FROM library_folders ORDER BY id")
	if err == nil {
		for rows.Next() {
			var s, k string
			if rows.Scan(&s, &k) == nil {
				here = append(here, s)
				kindOf[s] = k
			}
		}
		rows.Close()
	}
	oldKind := map[string]string{}
	for _, g := range p.Groups {
		for _, it := range g.Items {
			if it.Folder != nil {
				oldKind[it.Folder.OldPath] = it.Folder.Kind
			}
		}
	}
	out := []PathRule{}
	for _, old := range p.Paths {
		if isDir(filepath.FromSlash(old)) {
			continue
		}
		base := strings.ToLower(old[strings.LastIndexByte(old, '/')+1:])
		found := ""
		for _, h := range here {
			if strings.ToLower(filepath.Base(h)) == base {
				found = h
				break
			}
		}
		if found == "" {
			var same []string
			for _, h := range here {
				if k := oldKind[old]; k != "" && kindOf[h] == k {
					same = append(same, h)
				}
			}
			if len(same) == 1 {
				found = same[0]
			}
		}
		if found != "" && holdsTitles(p, old, found) {
			out = append(out, PathRule{From: old, To: filepath.ToSlash(found)})
		}
	}
	return out
}

// holdsTitles says whether a Library folder here holds the folder of at
// least one title from the old folder, or the old folder has no titles. A
// folder that holds none of them is not the same folder seen another way,
// so it is not suggested: those titles come over as wanted and need
// attention instead of quietly getting a folder they are not in.
func holdsTitles(p *Plan, old, here string) bool {
	libs := map[string]bool{}
	for _, g := range p.Groups {
		for _, it := range g.Items {
			if f := it.Folder; f != nil && f.OldPath == old {
				libs[f.Path] = true
			}
		}
	}
	seen := false
	for _, g := range p.Groups {
		for _, it := range g.Items {
			for _, pl := range titlePlaces(it.Title) {
				if seen = seen || libs[pl[0]]; libs[pl[0]] && isDir(filepath.Join(here, pl[1])) {
					return true
				}
			}
		}
	}
	return !seen
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// run is one pass over a Plan.
type run struct {
	m      *Mover
	ctx    context.Context
	move   int64
	moveAt time.Time
	dry    bool
	by     domain.Actor
	rep    *Report
	people map[string]int64
	// personStable records whether a planned person has a provider-scoped
	// identity. It is populated before any groups run so request ownership
	// stays safe even when the People group itself is skipped.
	personStable map[string]bool
	// personMarked says an older mark may resolve this planned person. A
	// skipped group and explicit skip/merge/owner choices must be resolved by
	// this run (or fall back to the current owner), never by an older mark.
	personMarked map[string]bool
	owner        int64
	// noLookup stops request name lookups for the rest of the run once
	// one fails; the Requests fill-in finds those names later.
	noLookup bool
	// found is the real name askDetails found for the item it just ran.
	found string
	// choose is set by one() for the item it just ran (Line.Choose).
	choose string
	// ruleIDs are the Pick rules this run made from profiles, by the name
	// the plan gave them (the name here may differ when it was taken).
	ruleIDs map[string]int64
	// attn and attnFolder are set by title() for the item it just ran, and
	// attnTitle with AttnSeasons.
	attn, attnFolder string
	// missing is set by folder() and title() for the item it just ran when
	// its old Library folder is not on this server (Line.missing).
	missing   string
	attnTitle int64
	here      string
	// preview is the plan's own quick check: shows are not looked up.
	preview bool
	// lookupBy ends a dry run's show lookups; unchecked lists the shows
	// that were not looked up in time (Report.Checking).
	lookupBy time.Time
	// watch, in a background check, hears each item as it is done; such a
	// check has no overall time limit, only one per lookup (dryCallLimit).
	watch     func(done, total int, name, result string)
	unchecked []TitlePlan
	// foldersOff says the Library folders group was left out; coming lists the
	// planned Library folders here this run adds, by kind (comingAll: in order).
	foldersOff bool
	coming     map[string][]string
	comingAll  []string
	// left names the planned Library folders set to "Don't bring them"; away those
	// whose share is not mounted (mountPoints);
	// unseen, by the folder here a path rule points at, an old folder this
	// server cannot see whose titles are not in that folder.
	left, away map[string]bool
	unseen     map[string]string
	// claimed is the dry run's record of the folders this import's titles
	// take here, by claimKey: claimMain for a title's own folder, claimFourK
	// for a merged movie's 4K copy. The real run reads the Library instead.
	claimed map[string]string
	// movieFolders counts the movies of this import by folder name, any case.
	movieFolders map[string]int
	// prowlarr is the kept Prowlarr address and key, read once.
	prowlarr *secretsfile.MoveCredential
	// collections is what the Movie collections group checks, read once.
	collections *collectionsHere
	// noWait: titles the metadata server keeps out fail at once (deferred is set), to wait after the rest.
	noWait, deferred bool
	tvdbTries        map[string]int // waits for TheTVDB by show id (sourceWithFiles)
	tvdbOver         bool           // no more waits for it
	ids              movieIDs
}

// referenceTime returns the persisted start of this move. Source timestamps
// that could not be preserved use this stable value, so a retry after a stop
// cannot silently change request history to a later wall-clock time.
func (r *run) referenceTime() (time.Time, error) {
	if !r.moveAt.IsZero() {
		return r.moveAt, nil
	}
	var created string
	if err := r.m.Store.Read().QueryRowContext(r.ctx, "SELECT created_at FROM moves WHERE id = ?", r.move).Scan(&created); err != nil {
		return time.Time{}, err
	}
	t, err := time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return time.Time{}, err
	}
	r.moveAt = t.UTC()
	return r.moveAt, nil
}

func (r *run) sourceOrMoveTime(source string) (time.Time, error) {
	if t, ok := sourceTime(source); ok {
		return t.UTC(), nil
	}
	return r.referenceTime()
}

// folderGroup reads the Library folders group: whether it was left out,
// and the folders on this server it adds (none whose part is off).
func (r *run) folderGroup(p *Plan) {
	r.coming, r.comingAll, r.left, r.unseen, r.movieFolders, r.away = map[string][]string{}, nil, map[string]bool{}, map[string]string{}, map[string]int{}, r.mountPoints(p)
	for _, g := range p.Groups {
		for _, it := range g.Items {
			r.planMovie(it.Title)
		}
		if g.Name != GroupFolders {
			continue
		}
		r.foldersOff = g.Skipped
		for _, it := range g.Items {
			if f := it.Folder; f != nil && f.Left {
				r.left[filepath.Clean(filepath.FromSlash(f.Path))] = true
			}
			if f := it.Folder; f != nil && f.Path != f.OldPath && !isDir(filepath.FromSlash(f.OldPath)) && !holdsTitles(p, f.OldPath, f.Path) {
				r.unseen[filepath.Clean(filepath.FromSlash(f.Path))] = f.OldPath
			}
			if f := it.Folder; f != nil && !g.Skipped && !f.Left && r.m.partOn(partOf(it)) && isDir(filepath.FromSlash(f.Path)) && !r.away[filepath.Clean(filepath.FromSlash(f.Path))] {
				r.coming[f.Kind] = append(r.coming[f.Kind], filepath.Clean(filepath.FromSlash(f.Path)))
				r.comingAll = append(r.comingAll, filepath.Clean(filepath.FromSlash(f.Path)))
			}
		}
	}
}

// PreviewTitles makes a title's plan line say what the import will do
// with it whenever that is not "uses the folder where it is": left out
// with its folder at "Don't bring them", wanted and needing attention, or
// added with no files. It asks the same check the dry run makes.
func (m *Mover) PreviewTitles(ctx context.Context, p *Plan) {
	r := &run{m: m, ctx: ctx, dry: true, preview: true}
	r.folderGroup(p)
	// A slow disk must not hold the plan past what a proxy waits: the lines
	// not reached in time just keep their plain text.
	end := time.Now().Add(previewBudget)
	for gi := range p.Groups {
		g := &p.Groups[gi]
		if g.Name != GroupTitles || g.Skipped {
			continue
		}
		for i := range g.Items {
			it := &g.Items[i]
			if it.Title == nil || (partOf(*it) != "" && !m.partOn(partOf(*it))) {
				continue
			}
			if time.Now().After(end) || ctx.Err() != nil {
				return
			}
			if res, detail := r.title(*it); res != ResAdopt {
				it.Detail = detail
			}
		}
	}
}

// previewBudget is how long the plan may spend on PreviewTitles.
var previewBudget = 20 * time.Second

// Run dry-runs (dry) or applies a Plan. progress, when set, hears how far
// it is.
func (m *Mover) Run(ctx context.Context, moveID int64, p *Plan, dry bool, by domain.Actor, progress func(done, total int)) *Report {
	return m.run(ctx, moveID, p, dry, by, progress, nil)
}

// DryCheck dry-runs a Plan in the background: no overall time limit, each
// show lookup is cut off after dryCallLimit, and watch hears every item.
func (m *Mover) DryCheck(ctx context.Context, p *Plan, by domain.Actor, watch func(done, total int, name, result string)) *Report {
	return m.run(ctx, 0, p, true, by, nil, watch)
}

func (m *Mover) run(ctx context.Context, moveID int64, p *Plan, dry bool, by domain.Actor, progress func(done, total int), watch func(done, total int, name, result string)) *Report {
	r := &run{watch: watch, m: m, ctx: ctx, move: moveID, dry: dry, by: by, people: map[string]int64{}, personStable: map[string]bool{}, personMarked: map[string]bool{},
		rep: &Report{Move: moveID, Dry: dry, Apps: p.Apps, At: m.now(), Lines: []Line{}, Counts: map[string]int{},
			NotMoved: append([]NotMoved{}, p.NotMoved...), NeedsInput: append([]string{}, p.NeedsInput...), Notes: p.Notes}}
	if dry && watch == nil {
		r.lookupBy = time.Now().Add(dryLookupBudget)
	}
	r.folderGroup(p)
	for _, g := range p.Groups {
		for _, it := range g.Items {
			if it.Person != nil {
				r.personStable[it.Key] = it.Person.StableIdentity
				r.personMarked[it.Key] = !g.Skipped && it.Person.Choice != PersonSkip && it.Person.Choice != PersonMerge && it.Person.Role != "owner"
			}
		}
	}
	_ = m.Store.Read().QueryRowContext(ctx, "SELECT id FROM users WHERE role = 'owner'").Scan(&r.owner)
	if r.owner == 0 {
		r.owner = by.ID
	}
	total := 0
	for _, g := range p.Groups {
		total += len(g.Items)
	}
	done := 0
	var again, last []later
	r.noWait = !dry && library.HasAdoptWait(ctx)
	// handle brings in one item and writes its line; a retry puts the line
	// where the first try left it (at, or -1 for a new line).
	handle := func(g *Group, it Item, at int) {
		if ctx.Err() != nil {
			if at < 0 {
				r.line(g.Name, it, ResFailed, "the import was stopped before this", "")
			}
			return
		}
		var res, detail string
		r.choose, r.deferred, r.ids.last = "", false, false
		r.attn, r.attnFolder, r.found, r.attnTitle, r.here, r.missing = "", "", "", 0, "", ""
		switch {
		case g.Skipped && !strings.HasPrefix(it.Key, "names:"):
			res, detail = ResSkipped, "you left "+strings.ToLower(GroupLabels[g.Name])+" out"
		case partOf(it) != "" && !m.partOn(partOf(it)):
			res, detail = ResSkipped, "its part is off"
		default:
			if res, detail = r.one(g.Name, it); r.ids.lastTurn && res != ResFailed {
				detail += mergedNote
			}
			detail += r.keptOwnLimits(it, res)
		}
		if r.deferred && at < 0 && res == ResFailed {
			again = append(again, later{it, len(r.rep.Lines)})
		}
		if r.ids.last {
			last = append(last, later{it, at})
			if at < 0 {
				last[len(last)-1].line = len(r.rep.Lines)
			}
		}
		// The old app's past downloads come to the title's History,
		// also for a title moved before.
		if !r.dry && it.Title != nil && len(it.Title.History) > 0 && (res == ResAlready || res == ResAdopted || res == ResCreated || res == ResChanged) {
			if id := r.titleHere(it.Title); id != 0 {
				r.bringPast(id, it.Title)
			}
		}
		needs := r.needsAfter(it, res)
		if at >= 0 {
			r.rep.Counts[r.rep.Lines[at].Result]--
		}
		r.line(g.Name, it, res, detail, needs)
		if at >= 0 {
			last := len(r.rep.Lines) - 1
			r.rep.Lines[at] = r.rep.Lines[last]
			r.rep.Lines = r.rep.Lines[:last]
		}
		l := &r.rep.Lines[len(r.rep.Lines)-1]
		if at >= 0 {
			l = &r.rep.Lines[at]
		}
		if r.found != "" {
			l.Name = r.found
		}
		if res == ResNotFound && r.missing != "" {
			l.missing = r.missing
		}
		if r.attn != "" {
			l.Attention, l.Folder, l.TitleID = r.attn, r.attnFolder, r.attnTitle
		}
		if r.here != "" {
			l.Here, l.TitleID = r.here, r.attnTitle
		}
		if r.choose != "" {
			l.Choose = r.choose
			l.open = res == ResSkipped && it.Person != nil && it.Person.Choice != PersonSkip
		}
		if at < 0 {
			done++
			if watch != nil {
				watch(done, total, it.Name, res)
			}
			if progress != nil && (done%25 == 0 || done == total) {
				progress(done, total)
			}
		}
	}
	// retry gives lines another turn: those still kept out, and whether one came in.
	retry := func(g *Group, lines []later) (still []later, got bool) {
		for _, a := range lines {
			if ctx.Err() != nil {
				break
			}
			handle(g, a.it, a.line)
			if r.rep.Lines[a.line].Result != ResFailed {
				got = true
			} else if r.deferred {
				still = append(still, a)
			}
		}
		return still, got
	}
	for gi := range p.Groups {
		g := &p.Groups[gi]
		for _, it := range g.Items {
			handle(g, it, -1)
		}
		// Titles the metadata server kept out are tried again together once
		// the rest of their group is in, one wait per round (not one per
		// title), so one stuck title never holds the others back. It runs
		// before the later groups, whose items (turned-down releases, asks)
		// need their title in the Library. A title that comes in starts the
		// waits over.
		wait := func() {
			got := false
			for len(again) > 0 && library.AdoptWaitRound(ctx, len(again), got) {
				again, got = retry(g, again)
			}
			again, _ = retry(g, r.giveUpTVDB(again))
		}
		wait()
		// Movies merged into another one of this import, now that it is in.
		r.ids.lastTurn = true
		again, _ = retry(g, last)
		wait()
		again, last, r.ids.lastTurn = nil, nil, false
	}
	r.noWait = false
	r.rep.Next = next(r.rep)
	if r.rep.Checking = len(r.unchecked); dry {
		r.warm(r.unchecked)
	}
	return r.rep
}

// made says whether a live (not undone) move already made key, and its row.
func (r *run) made(key string) (int64, bool) {
	var id int64
	var what, marked string
	err := r.m.Store.Read().QueryRowContext(r.ctx, `SELECT m.row_id, m.what, m.fingerprint FROM move_made m JOIN moves v ON v.id = m.move_id
		WHERE m.key = ? AND v.state != 'undone' ORDER BY m.rowid DESC LIMIT 1`, key).Scan(&id, &what, &marked)
	if err != nil {
		return 0, false
	}
	return r.validateMade(id, what, marked)
}

func (r *run) madeThisMove(key string) (int64, bool) {
	var id int64
	var what, marked string
	err := r.m.Store.Read().QueryRowContext(r.ctx, `SELECT row_id, what, fingerprint FROM move_made
		WHERE move_id = ? AND key = ? ORDER BY rowid DESC LIMIT 1`, r.move, key).Scan(&id, &what, &marked)
	if err != nil {
		return 0, false
	}
	return r.validateMade(id, what, marked)
}

func (r *run) validateMade(id int64, what, marked string) (int64, bool) {
	fingerprintKind := markFingerprintKind(what)
	if _, rowIdentity := natural[fingerprintKind]; !rowIdentity {
		return id, true
	}
	// Natural-row marks written before fingerprints existed cannot prove that
	// a recycled SQLite id still belongs to the imported person or other row.
	// Retrying conservatively is safer than attaching ownership to a stranger.
	if marked == "" {
		return 0, false
	}
	current := fingerprint(r.ctx, r.m.Store.Read(), fingerprintKind, id)
	if current == "" {
		return 0, false
	}
	if what == "title" || what == "music_policy" {
		var state string
		if r.m.Store.Read().QueryRowContext(r.ctx, "SELECT state FROM titles WHERE id = ?", id).Scan(&state) != nil || state == "removed" {
			return 0, false
		}
		if current != marked {
			return 0, false
		}
	} else if !sameMarkedCreation(marked, current) {
		return 0, false
	}
	return id, true
}

func (r *run) madeItem(it Item) (int64, bool) {
	if id, ok := r.made(it.Key); ok {
		return id, true
	}
	// Numeric person aliases predate stable provider identities. They cannot
	// prove that a reused source id still names the same person, so request
	// ownership must never be recovered through them.
	if it.Person != nil {
		return 0, false
	}
	for _, key := range it.LegacyKeys {
		if id, ok := r.made(key); ok {
			return id, true
		}
	}
	return 0, false
}

func (r *run) hasActiveMark(key string) bool {
	var one int
	err := r.m.Store.Read().QueryRowContext(r.ctx, `SELECT 1 FROM move_made m JOIN moves v ON v.id=m.move_id
		WHERE m.key=? AND v.state!='undone' LIMIT 1`, key).Scan(&one)
	return err == nil
}

// markTx records, in the transaction that made the row, that this move
// made it, with its fingerprint; before and after are a changed setting's
// old and new values.
func (r *run) markTx(tx *sql.Tx, key, what string, id int64, before, after string) error {
	fp := ""
	fingerprintKind := markFingerprintKind(what)
	if _, rowKind := natural[fingerprintKind]; id != 0 && rowKind {
		if fp = fingerprint(r.ctx, tx, fingerprintKind, id); fp == "" {
			return errors.New("the new row was not found to mark")
		}
	}
	_, err := tx.Exec(`INSERT OR REPLACE INTO move_made (move_id, key, what, row_id, before, after, fingerprint, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		r.move, key, what, id, before, after, fp, database.FormatTime(r.m.now()))
	return err
}

func (r *run) one(group string, it Item) (string, string) {
	// Ask items deliberately bypass marks from earlier moves so a later move
	// can keep its dependency claim. A repeat of this same move must keep its
	// original ask/relationship mark intact for undo.
	if it.Ask != nil {
		if exists, current := r.askMarkThisMove(it.Key); exists {
			if current {
				return ResAlready, "imported before"
			}
			return ResFailed, "the earlier request mark no longer proves the same request owner and relationship"
		}
	}
	if it.Person != nil {
		if !it.Person.StableIdentity {
			if id, ok := r.madeThisMove(it.Key); ok {
				r.people[it.Key] = id
				return ResAlready, "imported before in this import"
			}
			if r.hasActiveMark(it.Key) && it.Person.Role != "owner" {
				r.choose = ChooseNumericID
				if it.Person.Choice != PersonMerge && it.Person.Choice != PersonSkip {
					r.people[it.Key] = -2
					return ResSkipped, "HolyArrs can't tell if this is the same person. Choose Same person or Leave out."
				}
			}
		}
		for _, legacy := range it.LegacyKeys {
			if r.hasActiveMark(legacy) && it.Person.Role != "owner" {
				r.choose = ChooseNumericID
				if it.Person.Choice != PersonMerge && it.Person.Choice != PersonSkip {
					r.people[it.Key] = -2
					return ResSkipped, "HolyArrs can't tell if this is the same person. Choose Same person or Leave out."
				}
			}
		}
	}
	// Asks for its own mark: one switched on before can still need a warning.
	if it.Collection != nil {
		return r.collection(it)
	}
	if id, ok := r.madeItem(it); ok && group != GroupRules && it.Ask == nil &&
		(it.Person == nil || it.Person.StableIdentity && it.Person.Choice != PersonSkip && it.Person.Choice != PersonMerge && it.Person.Role != "owner") {
		if it.Person != nil {
			r.people[it.Key] = id
			if it.Person.SignIn != "" {
				return r.keepSignIn(it, id)
			}
		}
		if res, d, ok := r.takeFolder(id, it.Title, true); ok {
			return res, d
		}
		// A title moved before still takes the quality the old app recorded
		// for each file, so moving again after reading the old app updates it.
		if it.Title != nil && it.Title.Music == nil && (!r.dry || it.Title.FourK != nil) {
			return ResAlready, "imported before" + r.finishMovedTitle(id, it.Key, it.Title)
		}
		if it.Downloader != nil {
			if added := r.downloaderAgain(it, id); added != "" {
				return ResAlready, "imported before; " + added
			}
		}
		return r.importedBefore(it, id)
	}
	switch {
	case it.Folder != nil:
		return r.folder(it)
	case it.Rules != nil:
		return r.rules(it)
	case it.Protocol != nil:
		return r.protocol(it)
	case it.Title != nil:
		return r.title(it)
	case it.NeverAdd != nil:
		return r.neverAdd(it)
	case it.OutsideList != nil:
		return r.outsideList(it)
	case it.Source != nil:
		return r.source(it)
	case it.Downloader != nil:
		return r.downloader(it)
	case it.Naming != nil:
		return r.naming(it)
	case it.Subtitles != nil:
		return r.subtitles(it)
	case it.Person != nil:
		return r.person(it)
	case it.AskSettings != nil:
		return r.askSettings(it)
	case it.Ask != nil:
		return r.ask(it)
	case it.Alert != nil:
		return r.alert(it)
	case it.FileRules != nil:
		return r.fileRules(it)
	case it.TurnDown != nil:
		return r.turnDown(it)
	}
	return ResFailed, "nothing to do for it"
}
