package downloads

import (
	"cmp"
	"context"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/files"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func spaceFeature() bool { return startup.FeatureOn(startup.UnpackSpace) }

var errSpaceSettings = errors.New("check the unpacking estimate and folder paths")

type SpacePaths struct {
	Download string `json:"download"`
	Unpack   string `json:"unpack"`
	Copy     bool   `json:"copy"`
}
type SpaceSettings struct {
	Enabled bool                 `json:"enabled"`
	Percent int                  `json:"percent"`
	Paths   map[int64]SpacePaths `json:"paths"`
}

func (c SpaceSettings) valid() bool {
	if c.Percent < 100 || c.Percent > 1000 || c.Paths == nil {
		return false
	}
	for id, p := range c.Paths {
		if id <= 0 || p.Download != "" && !filepath.IsAbs(p.Download) || p.Unpack != "" && !filepath.IsAbs(p.Unpack) {
			return false
		}
	}
	return true
}

type spaceNotice struct {
	DownloadID  int64  `json:"download_id,omitempty"`
	Name        string `json:"name"`
	Behind      string `json:"behind,omitempty"`
	Short       int64  `json:"short,omitempty"`
	Unknown     bool   `json:"unknown,omitempty"`
	Unsupported bool   `json:"unsupported,omitempty"`
	// Why is the whole line of a grab that waits for something else than space.
	Why string `json:"why,omitempty"`
}

func (n *spaceNotice) Error() string { return "waiting for space" }

type spaceManager struct {
	free     func(string) (uint64, error)
	mu       sync.Mutex
	sending  map[*spaceRow]bool
	notices  []spaceNotice
	observed map[int64]Job
	controls sync.Mutex
}
type spaceRow struct {
	packed, media                             bool
	id, client, release, size, slot           int64
	external, name, state, finished, protocol string
	maps                                      []domain.PathMap
	progress                                  float64
	owned                                     bool
	position                                  int
}

type volume struct {
	path  string
	left  int64
	first string
}
type spaceBudget struct {
	free    func(string) (uint64, error)
	volumes []*volume
	minimum int64
}

func (b *spaceBudget) disk(path string) *volume {
	if !filepath.IsAbs(path) {
		return nil
	}
	for _, v := range b.volumes {
		if path == v.path {
			return v
		}
		same, err := files.OnSameVolume(path, v.path)
		if err == nil && same {
			return v
		}
	}
	// Shares count too (NAS, FUSE, Windows drives in WSL2): what matters here
	// is how much fits, and imports already go by the same number.
	probe := b.free
	if probe == nil {
		probe = files.DiskFree
	}
	free, err := probe(path)
	if err != nil {
		return nil
	}
	v := &volume{path: path, left: int64(min(free, uint64(math.MaxInt64))) - b.minimum}
	b.volumes = append(b.volumes, v)
	return v
}

// A rejected request spends nothing, even when only its second drive is full.
func charge(name string, need map[*volume]int64, committed bool) *spaceNotice {
	var wait *spaceNotice
	for disk, n := range need {
		if disk == nil {
			wait = &spaceNotice{Name: name, Unknown: true}
			continue
		}
		if n > disk.left && (wait == nil || !wait.Unknown && n-disk.left > wait.Short) {
			wait = &spaceNotice{Name: name, Behind: disk.first, Short: n - disk.left}
		}
	}
	if wait == nil || committed {
		for disk, n := range need {
			if disk == nil {
				continue
			}
			if disk.first == "" {
				disk.first = name
			}
			disk.left = max(disk.left-n, -1<<61)
		}
	}
	return wait
}

func (r spaceRow) complete() bool {
	return r.progress >= 1 || r.state == "finished" || r.state == "seeding"
}
func archiveName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".rar", ".zip", ".7z":
		return true
	}
	return strings.Contains(strings.ToLower(name), "packed")
}

func (r spaceRow) amounts(percent int, total, written int64) (remaining, output, copySize int64) {
	size := min(max(r.size, 0), 1<<56)
	if !r.complete() {
		remaining = size - int64(float64(size)*max(r.progress, 0))
	}
	if total > 0 {
		output = total
	} else if !r.media && (r.packed || r.protocol == "usenet" || archiveName(r.name)) {
		output = int64(math.Ceil(float64(size) * float64(percent) / 100))
	}
	if output > 0 {
		copySize = output
	} else {
		copySize = size
	}
	return remaining, max(output-written, 0), copySize
}

func (m *Manager) cost(ctx context.Context, b *spaceBudget, c SpaceSettings, r spaceRow) (map[*volume]int64, error) {
	p := c.Paths[r.client]
	if p.Download == "" && len(r.maps) == 1 {
		p.Download = r.maps[0].Ours
	}
	if p.Unpack == "" {
		p.Unpack = p.Download
	}
	dir, total, written := importer.UnpackSpace(r.id)
	if dir != "" {
		p.Unpack = filepath.Dir(dir)
	}
	left, output, copySize := r.amounts(c.Percent, total, written)
	copySize = max(0, copySize-importer.CopiedBytes(r.id))
	need := map[*volume]int64{}
	if r.size <= 0 {
		return map[*volume]int64{nil: 0}, nil
	}
	if left > 0 {
		need[b.disk(p.Download)] += left
	}
	if output > 0 {
		need[b.disk(p.Unpack)] += output
	}
	folder, copies, err := mediafiles.SlotFolder(ctx, m.Store.Read(), r.slot)
	if err != nil {
		return nil, err
	}
	var target *volume
	if copies {
		target = b.disk(folder)
	} else if folder != "" && r.protocol == "usenet" && !domain.HasLinkPair(r.maps) {
		// A Library folder's health leaves Usenet out, since its files are
		// moved. A move to another drive is still a full copy.
		if v := b.disk(folder); v != b.disk(p.Download) && v != b.disk(p.Unpack) {
			target = v
		}
	}
	// The option's room on the unpack drive stands in for a copy whose own
	// drive is not known or cannot be measured.
	if target == nil && p.Copy {
		target = b.disk(p.Unpack)
	}
	if target != nil || copies || p.Copy {
		need[target] += copySize
	}
	return need, nil
}

func beforeSpace(a, b spaceRow) int {
	if a.complete() != b.complete() {
		if a.complete() {
			return -1
		}
		return 1
	}
	if a.complete() {
		if d := cmp.Compare(b.finished, a.finished); d != 0 {
			return d
		}
	}
	if !a.complete() {
		if a.position <= 0 {
			a.position = math.MaxInt
		}
		if b.position <= 0 {
			b.position = math.MaxInt
		}
		if a.position != b.position {
			return cmp.Compare(a.position, b.position)
		}
	}
	return cmp.Compare(a.id, b.id)
}

// Pending sends cover crash recovery. While a call is in flight it may
// already have reached the journal or become a Download.
func (m *Manager) budget(ctx context.Context, c SpaceSettings) (map[int64]*spaceNotice, *spaceBudget, []spaceRow) {
	rows, err := spaceRows(ctx, m.Store.Read())
	if err != nil {
		return nil, nil, nil
	}
	rules, err := importer.ReadFileRules(ctx, m.Store.Read())
	if err != nil {
		return nil, nil, nil
	}
	b := &spaceBudget{free: m.diskSpace.free, minimum: int64(rules.MinFreeMB) << 20}
	for pending := range m.diskSpace.sending {
		if !slices.ContainsFunc(rows, func(r spaceRow) bool {
			return r.release == pending.release && r.client == pending.client && r.slot == pending.slot
		}) {
			rows = append(rows, *pending)
		}
	}
	for i := range rows {
		r := &rows[i]
		if j, ok := m.diskSpace.observed[r.id]; ok {
			r.position = j.QueuePos
			if j.Size > 0 && !r.complete() {
				r.size = j.Size
			}
			if clientHint(j.Detail) == "unpacking" {
				r.progress = 1
			}
		}
	}
	slices.SortStableFunc(rows, beforeSpace)
	waits := map[int64]*spaceNotice{}
	for _, r := range rows {
		if r.state == "paused" && !r.owned && !r.complete() {
			continue
		}
		need, err := m.cost(ctx, b, c, r)
		if err != nil {
			return nil, nil, nil
		}
		// Keep counting a transfer until it pauses. A paused transfer
		// gets first choice, but yields if it still cannot fit.
		wait := charge(r.name, need, !r.owned || r.complete())
		if wait != nil {
			waits[r.id] = wait
		}
	}
	return waits, b, rows
}

func (m *Manager) reserveSend(ctx context.Context, d domain.Downloader, rel domain.Release, slot int64) (func(), *spaceNotice) {
	m.diskSpace.mu.Lock()
	defer m.diskSpace.mu.Unlock()
	unknown := &spaceNotice{Name: rel.Name, Unknown: true}
	c, err := spaceSettings(ctx, m.Store.Read())
	if err != nil {
		return nil, unknown
	}
	if !c.Enabled {
		return nil, nil
	}
	_, b, _ := m.budget(ctx, c)
	if b == nil {
		return nil, unknown
	}
	r := &spaceRow{client: d.ID, release: rel.ID, name: rel.Name, protocol: d.Protocol, maps: d.PathMap, size: rel.Size, slot: slot}
	need, err := m.cost(ctx, b, c, *r)
	if err != nil {
		return nil, unknown
	}
	if wait := charge(r.name, need, false); wait != nil {
		return nil, wait
	}
	if m.diskSpace.sending == nil {
		m.diskSpace.sending = make(map[*spaceRow]bool)
	}
	m.diskSpace.sending[r] = true
	return func() { m.diskSpace.mu.Lock(); delete(m.diskSpace.sending, r); m.diskSpace.mu.Unlock() }, nil
}
