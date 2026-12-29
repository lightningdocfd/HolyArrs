package cards

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// The card list comes from the indexers site, signed, and no card ships with
// HolyArrs: until a list was fetched or loaded there is no site. A list is
// used only when it is newer than the one in use.

const (
	// DefaultListURL serves the signed card list.
	DefaultListURL = "https://api.holyarrs.com/addons/indexers/indexers.json"
	// CheckEvery is how often the list is fetched again.
	CheckEvery = 24 * time.Hour
	// lookAfter is how old the last look must be before an opened page asks
	// for a newer list; the address itself is cached for as long.
	lookAfter = 5 * time.Minute
	// refreshAfter is the same for a press on Refresh.
	refreshAfter = 30 * time.Second
	maxListSize  = 4 << 20
	savedName    = "indexers.json"
	// lookedName is touched at each look that worked; it holds the card version.
	lookedName = "looked"
)

// pinnedKeys are the ed25519 public keys (base64) a downloaded card list must
// be signed with. The private key is the INDEXER_SIGNING_KEY secret of the
// HolyArrs-Indexers repo; with no keys here no list is accepted.
var pinnedKeys = []string{
	"7cnIhtBbgmQ+VR1UFoP9k1dmFyrN28d9ckPuVBCz4CQ=", // main
}

// signed is the hosted file: the card list's bytes and their signature.
type signed struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

var current atomic.Pointer[map[string]*Card]

// Current gives the cards in use: those of the newest verified list.
func Current() map[string]*Card {
	if m := current.Load(); m != nil {
		return *m
	}
	return nil
}

// fresh says a look worked since the start, or this version of the cards made
// one in the last CheckEvery; until then the saved list may be older than this
// version, and lack sites.
var fresh atomic.Bool

// Fresh says whether the list was looked up lately.
func Fresh() bool { return fresh.Load() }

// Updater fetches the signed card list and swaps it in when it checks out.
type Updater struct {
	URL  string
	Dir  string // where the last good list is kept
	HTTP *http.Client
	Keys []ed25519.PublicKey // nil means the pinned keys
	// On, when set, says whether Run may fetch ("Add-on updates"); off,
	// the saved list stays in use and nothing is fetched.
	On func() bool
	// Needed, when set, says whether a saved Source is on a site the cards
	// in use don't have. It is fetched then, also while On says no.
	Needed func() bool
	// Changed, when set, is called after a look brought a newer list.
	Changed func()

	mu sync.Mutex
	// looked is when the last look at the address began, and lookErr how it ended.
	looked  time.Time
	lookErr error
	// busy is open while a look runs, else nil.
	busy chan struct{}
	// arrived are called, apart from Changed, after each newer list.
	arrived []func()
	// wanted says the config file waits for a site; wake tells Run so.
	wanted atomic.Bool
	wake   chan struct{}
}

// Want says whether something besides the saved Sources waits for a site the
// list lacks. Run then looks as it does for a saved Source.
func (u *Updater) Want(on bool) {
	if u.wanted.Swap(on) == on || !on {
		return
	}
	select {
	case u.woken() <- struct{}{}:
	default:
	}
}

func (u *Updater) woken() chan struct{} {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.wake == nil {
		u.wake = make(chan struct{}, 1)
	}
	return u.wake
}

// firstCheckAfter is how long after start Run first fetches when nothing is
// missing.
var firstCheckAfter = time.Minute

// retryAfter are the waits after failed looks while a site is missing; the
// last one repeats.
var retryAfter = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

// A good list that lacks a saved Source's site may get it soon, so it is
// fetched again every lackingEvery, lackingTries times, and daily after that.
var (
	lackingEvery = time.Hour
	lackingTries = 6
)

// missing says whether there is no list at all, or a saved Source or the
// config file needs a site the one in use lacks.
func (u *Updater) missing() bool {
	return len(Current()) == 0 || u.wanted.Load() || u.Needed != nil && u.Needed()
}

// Load puts the saved list in use. It runs before anything searches, so a
// Source on a site that came with a later list is known from the start.
func (u *Updater) Load() {
	raw, err := os.ReadFile(filepath.Join(u.Dir, savedName))
	if err != nil {
		return
	}
	if err := u.apply(raw); err != nil {
		log.Printf("site cards: saved list: %v", err)
		return
	}
	mark := filepath.Join(u.Dir, lookedName)
	st, err := os.Stat(mark)
	if err != nil {
		return // saved by a version before this mark
	}
	by, _ := os.ReadFile(mark)
	if age := time.Since(st.ModTime()); string(by) == strconv.Itoa(Version) && age >= 0 && age < CheckEvery {
		fresh.Store(true)
	}
}

// lookedNow notes a look that worked, for the next start.
func (u *Updater) lookedNow() {
	fresh.Store(true)
	if err := os.MkdirAll(u.Dir, 0o750); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(u.Dir, lookedName), []byte(strconv.Itoa(Version)), 0o640)
}

// Run looks for a newer list every CheckEvery until ctx ends. While a site is
// missing it looks at once, also with On off, and tries a failed look again
// after a short wait. Failures only log; the cards in use stay.
func (u *Updater) Run(ctx context.Context) {
	if len(u.keys()) == 0 {
		return
	}
	first := firstCheckAfter
	if u.missing() {
		first = 0
	}
	t := time.NewTimer(first)
	defer t.Stop()
	for failed, lacking := 0, 0; ; {
		select {
		case <-ctx.Done():
			return
		case <-u.woken():
			t.Reset(retryAfter[0])
			continue
		case <-t.C:
		}
		if outbound.Offline() || u.On != nil && !u.On() && !u.missing() {
			t.Reset(CheckEvery)
			continue
		}
		<-u.look(ctx, 0)
		u.mu.Lock()
		err := u.lookErr
		u.mu.Unlock()
		if !u.missing() {
			failed, lacking = 0, 0
			t.Reset(CheckEvery)
			continue
		}
		if err == nil {
			failed = 0
			if lacking++; lacking <= lackingTries {
				t.Reset(lackingEvery)
			} else {
				t.Reset(CheckEvery)
			}
			continue
		}
		t.Reset(retryAfter[min(failed, len(retryAfter)-1)])
		failed++
	}
}

// Opened looks for a newer list in the background when the last look is a few
// minutes old. It never waits, and does nothing while HolyArrs is offline, or
// while add-on updates are off and there is a list.
func (u *Updater) Opened(ctx context.Context) {
	if outbound.Offline() || u.On != nil && !u.On() && len(Current()) > 0 {
		return
	}
	// The list is for everyone, so leaving the page does not stop the look.
	u.look(context.WithoutCancel(ctx), lookAfter)
}

// Refresh looks for a newer list now and waits for it, also while add-on
// updates are off, since a person asked. A press right after a look answers
// with how that one went.
func (u *Updater) Refresh(ctx context.Context) error {
	if outbound.Offline() {
		return outbound.ErrOffline
	}
	select {
	case <-u.look(context.WithoutCancel(ctx), refreshAfter):
	case <-ctx.Done():
		return ctx.Err()
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.lookErr
}

// OnArrive has f called after each newer list from now on.
func (u *Updater) OnArrive(f func()) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.arrived = append(u.arrived, f)
}

// look starts one look at the address unless the last began less than age
// ago, and gives a channel that closes when it is done. While one runs,
// everybody shares it.
func (u *Updater) look(ctx context.Context, age time.Duration) <-chan struct{} {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.busy != nil {
		return u.busy
	}
	done := make(chan struct{})
	if !u.looked.IsZero() && time.Since(u.looked) < age {
		close(done)
		return done
	}
	u.looked, u.busy = time.Now(), done
	go func() {
		before := inUse()
		err := u.Check(ctx)
		if err != nil {
			log.Printf("site cards: %v", err)
		}
		u.mu.Lock()
		u.lookErr, u.busy = err, nil
		arrived := slices.Clone(u.arrived)
		u.mu.Unlock()
		if u.Changed != nil && inUse() != before {
			u.Changed()
		}
		if inUse() != before {
			for _, f := range arrived {
				go f()
			}
		}
		close(done)
	}()
	return done
}

// Check fetches the list once, and uses and saves it when it is good and
// newer than the cards in use.
func (u *Updater) Check(ctx context.Context) error {
	raw, err := u.fetch(ctx)
	if err != nil {
		return err
	}
	if err := u.apply(raw); errors.Is(err, errNotNewer) {
		u.lookedNow()
		return nil
	} else if err != nil {
		return err
	}
	u.lookedNow()
	if err := os.MkdirAll(u.Dir, 0o750); err != nil {
		return err
	}
	tmp := filepath.Join(u.Dir, savedName+".new")
	if err := os.WriteFile(tmp, raw, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(u.Dir, savedName))
}

// errNotNewer marks a good list that brings nothing new.
var errNotNewer = errors.New("the list is not newer than the one in use")

func (u *Updater) apply(raw []byte) error {
	payload, err := verify(raw, u.keys())
	if err != nil {
		return err
	}
	if counterOf(payload) <= inUse() {
		return errNotNewer
	}
	got, err := open(payload)
	if err != nil {
		return err
	}
	if len(got) == 0 {
		return errors.New("the list has no cards this version can use")
	}
	current.Store(&got)
	useAnnounces(payload)
	currentCounter.Store(counterOf(payload))
	return nil
}

var currentCounter atomic.Uint64

// inUse is the counter of the list in use; 0 when there is none.
func inUse() uint64 { return currentCounter.Load() }

func counterOf(list []byte) uint64 {
	var x struct {
		Counter uint64 `json:"counter"`
	}
	_ = json.Unmarshal(list, &x)
	return x.Counter
}

func verify(raw []byte, keys []ed25519.PublicKey) ([]byte, error) {
	var s signed
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil || len(s.Payload) == 0 || len(s.Signature) != ed25519.SignatureSize {
		return nil, errors.New("the signed list is malformed")
	}
	for _, k := range keys {
		if ed25519.Verify(k, s.Payload, s.Signature) {
			return s.Payload, nil
		}
	}
	return nil, errors.New("the list's signature does not match")
}

func (u *Updater) keys() []ed25519.PublicKey {
	if u.Keys != nil {
		return u.Keys
	}
	var out []ed25519.PublicKey
	for _, k := range pinnedKeys {
		b, err := base64.StdEncoding.DecodeString(k)
		if err == nil && len(b) == ed25519.PublicKeySize {
			out = append(out, b)
		}
	}
	return out
}

// fetch GETs the list over https, refusing redirects that leave its host.
func (u *Updater) fetch(ctx context.Context) ([]byte, error) {
	addr, err := url.Parse(u.URL)
	if err != nil || addr.Scheme != "https" || addr.Host == "" {
		return nil, fmt.Errorf("list address %q is not https", u.URL)
	}
	c := http.Client{Timeout: time.Minute}
	if u.HTTP != nil {
		c = *u.HTTP
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.Host != addr.Host || len(via) >= 5 {
			return fmt.Errorf("redirect to %s refused", req.URL.Redacted())
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the list answered %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxListSize+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxListSize {
		return nil, errors.New("the list is too large")
	}
	return raw, nil
}
