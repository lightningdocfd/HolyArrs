package cards

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// The card list can also come from the indexers site, signed, so a fixed or
// new card reaches installs without a new release. The built-in list stays
// the floor: a downloaded list is used only when it is newer than it, and a
// site the list names but cannot use here keeps its built-in one.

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

// Current gives the cards in use: the newest verified downloaded list over
// the built-in one.
func Current() map[string]*Card {
	if m := current.Load(); m != nil {
		return *m
	}
	return Builtin()
}

// Updater fetches the signed card list and swaps it in when it checks out.
type Updater struct {
	URL  string
	Dir  string // where the last good list is kept
	HTTP *http.Client
	Keys []ed25519.PublicKey // nil means the pinned keys
	// On, when set, says whether Run may fetch ("Add-on updates"); off,
	// the saved list stays in use and nothing is fetched.
	On func() bool
	// Changed, when set, is called after a look brought a newer list.
	Changed func()

	mu sync.Mutex
	// looked is when the last look at the address began, and lookErr how it ended.
	looked  time.Time
	lookErr error
	// busy is open while a look runs, else nil.
	busy chan struct{}
}

// firstCheckAfter is how long after start Run first fetches.
var firstCheckAfter = time.Minute

// Load puts the saved list in use. It runs before anything searches, so a
// Source on a site that came with a later list is known from the start.
func (u *Updater) Load() {
	raw, err := os.ReadFile(filepath.Join(u.Dir, savedName))
	if err != nil {
		return
	}
	if err := u.apply(raw); err != nil {
		log.Printf("site cards: saved list: %v", err)
	}
}

// Run checks the site now and every CheckEvery until ctx ends. Failures only
// log; the cards in use stay.
func (u *Updater) Run(ctx context.Context) {
	if len(u.keys()) == 0 {
		return
	}
	t := time.NewTimer(firstCheckAfter)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if u.On != nil && !u.On() {
			t.Reset(CheckEvery)
			continue
		}
		<-u.look(ctx, 0)
		t.Reset(CheckEvery)
	}
}

// Opened looks for a newer list in the background when the last look is a few
// minutes old. It never waits, and does nothing while add-on updates are off or HolyArrs is offline.
func (u *Updater) Opened(ctx context.Context) {
	if outbound.Offline() || u.On != nil && !u.On() {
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
		u.mu.Unlock()
		if u.Changed != nil && inUse() != before {
			u.Changed()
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
		return nil
	} else if err != nil {
		return err
	}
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
	sum := sha256.Sum256(payload)
	got, err := open(payload, hex.EncodeToString(sum[:]))
	if err != nil {
		return err
	}
	if len(got) == 0 {
		return errors.New("the list has no cards this version can use")
	}
	// A site the list names but whose card is unusable here keeps its
	// built-in card; a site the list leaves out is turned off.
	builtin := Builtin()
	for _, id := range listedIDs(payload) {
		if got[id] == nil && builtin[id] != nil {
			got[id] = builtin[id]
		}
	}
	current.Store(&got)
	useAnnounces(payload)
	currentCounter.Store(counterOf(payload))
	return nil
}

// listedIDs is every site id the list names, usable here or not.
func listedIDs(list []byte) []string {
	var x struct {
		Cards []struct {
			ID string `json:"id"`
		} `json:"cards"`
	}
	_ = json.Unmarshal(list, &x)
	ids := make([]string, 0, len(x.Cards))
	for _, c := range x.Cards {
		ids = append(ids, c.ID)
	}
	return ids
}

var currentCounter atomic.Uint64

// inUse is the counter of the list in use; the built-in one when none was
// downloaded.
func inUse() uint64 {
	if c := currentCounter.Load(); c > 0 {
		return c
	}
	return counterOf(bundle)
}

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
