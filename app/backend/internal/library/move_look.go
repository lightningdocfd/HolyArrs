package library

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// lookAhead finds what would stop a move halfway before any file moves. before
// is what a try that was cut off wrote down. When it refuses for good, the
// copies of that try go, and Files that an older version left in the new folder
// go back, so the title is whole.
func (s *Service) lookAhead(ctx context.Context, p MovePlan, before *moveNotes) (*placed, error) {
	d := &placed{}
	refuse := func(format string, args ...any) (*placed, error) {
		return d, d.undo(p, jobError{code: "blocked", msg: fmt.Sprintf(format, args...), final: true})
	}
	if onePlace(p.fromRoot, p.toRoot) { // asked before again is set: undo would take the only files for copies
		return refuse("%s and %s are one and the same place, so nothing was moved", p.fromRoot, p.toRoot)
	}
	if before != nil && before.Plan.VersionID == p.VersionID {
		d.again, d.there, d.heldThere = true, before.There, before.HeldThere
		// The PC may have gone down too, and a drive can be late. The title's
		// new folder was made before the first file.
		if err := before.drivesThere(); err != nil {
			return nil, err
		}
	}
	// What an earlier try moved is found first: all of it goes back on a refusal.
	for _, st := range p.Steps {
		if st.movedBefore() {
			d.gone = append(d.gone, st)
		}
	}
	conflict, err := s.lookAtHeld(ctx, p, d, before)
	if err != nil {
		return nil, err
	}
	if p.heldOnly && len(p.Steps) > 0 {
		return refuse("the title got files after its folder was changed; move it again")
	}
	if conflict != "" {
		return refuse("%s", conflict)
	}
	var need int64
	for _, st := range d.place {
		if _, err := os.Lstat(st.To); errors.Is(err, fs.ErrNotExist) {
			need += st.size
		}
	}
	probed := ""
	for _, st := range p.Steps {
		src, err := os.Lstat(st.From)
		if err != nil {
			if st.movedBefore() {
				continue
			}
			if err := driveThere(p.fromRoot); err != nil {
				return nil, err
			}
			if err := titleThere(p.FromDir); err != nil && d.again {
				return nil, err // the old folder stays until the Library follows
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("moving %s: %w", st.From, err)
			}
			return refuse("%s was deleted or renamed; scan the folder, then move again", st.From)
		}
		if dst, err := os.Lstat(st.To); err != nil {
			need += src.Size()
		} else if dst.Size() != src.Size() {
			return refuse("%s already exists and is a different file; HolyArrs never replaces it", st.To)
		} else if !d.again {
			d.there = append(d.there, st.FileID)
		}
		if dir := filepath.Dir(st.From); dir != probed {
			probed = dir
			f, err := os.CreateTemp(dir, ".holyarrs-check-*")
			if err == nil {
				_ = f.Close()
				err = os.Remove(f.Name())
			}
			if errors.Is(err, fs.ErrPermission) { // a disk that went read-only still gives its files away
				return refuse("HolyArrs has no right to delete files in %s; check who owns that folder, then move again", dir)
			}
		}
	}
	if d.missing, err = mediafiles.VersionMissingCount(ctx, s.Store.Read(), p.VersionID); err != nil {
		return nil, err
	}
	if d.missing == 0 {
		// Every File is accounted for, so half a copy here is no File's last one.
		swept := ""
		for _, st := range slices.Concat(p.Steps, d.held) {
			if dir := filepath.Dir(st.To); dir != swept {
				swept = dir
				importer.SweepStaleParts(dir)
			}
		}
	}
	ok, err := s.roomFor(ctx, p, need, d)
	if err != nil {
		return nil, err
	}
	if !ok {
		return refuse("not enough free space in %s: the files need %d MB and %d MB must stay free, only %d MB are free",
			p.toRoot, need>>20, importer.MinFreeSpace>>20, freeSpace(p.toRoot)>>20)
	}
	d.gone = slices.DeleteFunc(d.gone, func(st MoveStep) bool { return !st.held }) // put counts the Files itself
	return d, nil
}

// driveThere fails when a Library folder that holds files looks like the folder
// its drive is mounted on while the drive is away: it is missing, or nothing is
// in it but what HolyArrs itself makes there.
func driveThere(root string) error {
	if !importer.OnlyOwnEntries(root) {
		return nil
	}
	return &importer.NotThereError{Reason: cmp.Or(unreachable(root, 1), "the folder is empty"), Path: root}
}

// titleThere fails when a title's folder that must be there is missing. Its
// drive is away then too, although other files lie under it.
func titleThere(dir string) error {
	if why := unreachable(dir, 0); why != "" {
		return &importer.NotThereError{Reason: why, Path: dir}
	}
	return nil
}

// afterCutOff holds a move back when another one was cut off while it put files
// into the same Library folder. The drive may be away, and in a new folder the
// Library knows no file yet that would tell. That move goes first. When it has
// given up, nothing goes into the folder while it is empty, unless a person said
// this drive is right; after a week it may have been emptied on purpose.
func (s *Service) afterCutOff(ctx context.Context, r *jobs.Run, lf mediafiles.LibraryFolder) error {
	root := lf.Path
	waits, gaveUp, err := jobs.ResultHeld(ctx, s.Store.Read(), KindMoveTitle, "$.notes.to", root, time.Now().AddDate(0, 0, -7))
	switch {
	case err != nil:
		return err
	case waits:
		return r.Later(fmt.Errorf("another move into %s was cut off and goes on first", root))
	case gaveUp && driveThere(root) != nil:
		if chosen, err := importer.ChosenDrive(ctx, s.Store.Read(), lf); err != nil || chosen {
			return err
		}
		return jobError{code: "folder_unusable", final: true,
			msg: fmt.Sprintf("nothing is in %s, although a move put files there; mount its drive, or if it is mounted make any folder in it, then move again", root)}
	}
	return nil
}

// roomFor says whether need more bytes fit in the new Library folder, or need
// not fit at once: then the move goes one by one.
func (s *Service) roomFor(ctx context.Context, p MovePlan, need int64, d *placed) (bool, error) {
	free := freeSpace(p.toRoot)
	if need == 0 || free < 0 || free >= need+importer.MinFreeSpace {
		return true, nil
	}
	if ok, _, _ := canLink(p.fromRoot, p.toRoot); ok {
		return true, nil // a second name takes no room
	}
	rules, err := importer.ReadFileRules(ctx, s.Store.Read())
	if err != nil {
		return false, err
	}
	// Two mounts of one disk, or two shares of one pool, have the same room.
	old := freeSpace(p.fromRoot)
	d.tight = rules.SkipFreeSpaceCheck || old < 0 || max(free-old, old-free) < 64<<20
	return d.tight, nil
}

// onePlace says two Library folders are one folder seen twice, such as a pool
// and one of its disks: a file made in one shows up in the other. Nothing else
// tells, the system calls them two. Removing an old file would remove the new
// one with it.
func onePlace(a, b string) bool {
	for _, d := range [][2]string{{a, b}, {b, a}} {
		f, err := os.CreateTemp(d[0], ".holyarrs-check-*")
		if err != nil {
			continue
		}
		_ = f.Close()
		_, err = os.Lstat(filepath.Join(d[1], filepath.Base(f.Name())))
		_ = os.Remove(f.Name())
		if err == nil {
			return true
		}
	}
	return false
}
