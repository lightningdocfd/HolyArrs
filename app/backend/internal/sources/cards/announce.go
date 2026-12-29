package cards

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// The list can also say how a tracker announces new releases in IRC, so a
// person picks their site and types only what is theirs. The entries sit
// beside the cards, not in them: a version that knows nothing of them ignores
// the whole section, while an unknown key on a card would cost it that card.

// AnnounceVersion is the announce entry format this code understands.
// Entries with a higher number are skipped.
const AnnounceVersion = 1

// How a network wants a registered nick to sign in.
const (
	AnnounceSignInNone     = "none"
	AnnounceSignInNickServ = "nickserv"
	AnnounceSignInSASL     = "sasl"
)

// AnnounceInviteKey is the hole in an invite command for the key the person
// types. {nick} and {channel} are filled on each join.
const AnnounceInviteKey = "{invite_key}"

// Announce is one tracker's IRC announce channel and how to read it.
type Announce struct {
	Schema  string   `json:"$schema,omitempty"`
	Format  int      `json:"format"`
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	About   string   `json:"about"`
	Kinds   []string `json:"kinds"`
	Network struct {
		Name   string `json:"name"`
		Server string `json:"server"` // host:port, always over TLS
		SignIn string `json:"sign_in"`
	} `json:"network"`
	Channel struct {
		Name string `json:"name"`
		// Key says the channel has a key the person types.
		Key           bool   `json:"key,omitempty"`
		InviteCommand string `json:"invite_command,omitempty"`
	} `json:"channel"`
	Announcers []string       `json:"announcers"`
	Lines      []AnnounceLine `json:"lines"`
	// URL is the download address; {passkey} is the person's own key.
	URL                string            `json:"url"`
	Fields             map[string]string `json:"fields,omitempty"`
	SecretFields       []string          `json:"secret_fields,omitempty"`
	AcceptNotice       bool              `json:"accept_notice,omitempty"`
	MultilineTimeoutMS int               `json:"multiline_timeout_ms,omitempty"`
	// Source says where the server, channel and line format came from.
	Source      string   `json:"source"`
	Maintainers []string `json:"maintainers"`
}

// AnnounceLine is one line of an announce.
type AnnounceLine struct {
	Pattern  string `json:"pattern"`
	Optional bool   `json:"optional,omitempty"`
}

// ParseAnnounce reads and checks one entry. Unknown keys are refused: one
// could change what the others mean. The line patterns are checked by the
// reader that runs them.
func ParseAnnounce(b []byte) (*Announce, error) {
	if len(b) > MaxBytes {
		return nil, fmt.Errorf("the entry is %d KB; the most is %d KB", len(b)>>10, MaxBytes>>10)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var a Announce
	if err := d.Decode(&a); err != nil {
		return nil, fmt.Errorf("not an announce entry: %w", err)
	}
	if err := a.check(); err != nil {
		return nil, err
	}
	return &a, nil
}

func (a *Announce) check() error {
	var errs []error
	bad := func(f string, x ...any) { errs = append(errs, fmt.Errorf(f, x...)) }
	if a.Format < 1 || a.Format > AnnounceVersion {
		bad("format must be 1 to %d", AnnounceVersion)
	}
	if !idRe.MatchString(a.ID) {
		bad("id %q: use 1-40 lowercase letters, numbers and dashes", a.ID)
	}
	if strings.TrimSpace(a.Name) == "" || len(a.Name) > 60 {
		bad("name: 1-60 characters")
	}
	if strings.TrimSpace(a.About) == "" || len(a.About) > 160 {
		bad("about: one short line, up to 160 characters")
	}
	if len(a.Kinds) == 0 {
		bad("kinds: at least one of movie, tv, music")
	}
	for _, k := range a.Kinds {
		if k != "movie" && k != "tv" && k != "music" {
			bad("kinds: %q is not movie, tv or music", k)
		}
	}
	if strings.TrimSpace(a.Network.Name) == "" || len(a.Network.Name) > 60 {
		bad("network.name: 1-60 characters")
	}
	host, port, err := net.SplitHostPort(a.Network.Server)
	if n, perr := strconv.Atoi(port); err != nil || perr != nil || n < 1 || n > 65535 || !publicName(host) {
		bad("network.server: a host name in lowercase and a port, as in irc.example.org:6697")
	}
	switch a.Network.SignIn {
	case AnnounceSignInNone, AnnounceSignInNickServ, AnnounceSignInSASL:
	default:
		bad(`network.sign_in: "none", "nickserv" or "sasl"`)
	}
	if len(a.Channel.Name) < 2 || len(a.Channel.Name) > 200 || !strings.ContainsAny(a.Channel.Name[:1], "#&+!") {
		bad("channel.name: starts with # & + or !")
	}
	if a.Channel.InviteCommand != "" {
		if bot, words := InviteParts(a.Channel.InviteCommand); words == "" || !inviteBot(bot) {
			bad("channel.invite_command: a bot's nick and its words; not a services account, a channel or a list")
		}
	}
	if len(a.Announcers) == 0 {
		bad("announcers: at least one nick")
	}
	if len(a.Lines) == 0 {
		bad("lines: at least one pattern")
	}
	u, err := url.Parse(strings.NewReplacer("{", "", "}", "", "|", "").Replace(a.URL))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || !fixedHost(a.URL) {
		bad("url: https:// and a fixed host, as in https://tracker.example/download/{id}")
	}
	if strings.TrimSpace(a.Source) == "" {
		bad("source: say where the server, channel and line format came from")
	}
	if len(a.Maintainers) == 0 {
		bad("maintainers: at least one GitHub name")
	}
	return errors.Join(errs...)
}

var (
	reHostName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+([a-z]{2,63}|xn--[a-z0-9-]{2,59})$`)
	reBotNick  = regexp.MustCompile("^[A-Za-z_`^|\\[\\]\\\\][A-Za-z0-9_`^|\\[\\]\\\\-]*$")
)

// publicName says host is a name on the public internet. A last label of
// letters rules out every written form of an address, such as 127.1 or 0x7f.1.
func publicName(host string) bool {
	if !reHostName.MatchString(host) {
		return false
	}
	for _, s := range []string{".localhost", ".localdomain", ".local", ".internal", ".lan", ".home.arpa"} {
		if strings.HasSuffix(host, s) {
			return false
		}
	}
	return true
}

// InviteParts splits an invite command the way it is sent: who gets the
// message, and what it says.
func InviteParts(command string) (bot, words string) {
	rest := strings.TrimSpace(command)
	first, after, _ := strings.Cut(rest, " ")
	if strings.EqualFold(first, "msg") || strings.EqualFold(first, "/msg") {
		rest = strings.TrimSpace(after)
	}
	bot, words, _ = strings.Cut(rest, " ")
	return bot, strings.TrimSpace(words)
}

// inviteBot refuses a target an entry could use to act as the person: the
// network's services (NickServ and the like) obey whoever is signed in, and a
// channel or a list would say it in public.
func inviteBot(nick string) bool {
	return reBotNick.MatchString(nick) && !strings.HasSuffix(strings.ToLower(nick), "serv")
}

// fixedHost says no announced value can choose the host.
func fixedHost(tpl string) bool {
	rest, ok := strings.CutPrefix(tpl, "https://")
	if !ok {
		return false
	}
	host, _, _ := strings.Cut(rest, "/")
	return !strings.ContainsAny(host, "{}?#")
}

// openAnnounces loads each announce entry of a list it can use, and gives the
// ids the list names, usable here or not.
func openAnnounces(list []byte) (got map[string]*Announce, listed []string) {
	got = map[string]*Announce{}
	var x struct {
		Announce []json.RawMessage `json:"announce"`
	}
	// A section of an unknown shape costs only the announce entries.
	if err := json.Unmarshal(list, &x); err != nil {
		log.Printf("announce list: %v", err)
		return got, nil
	}
	for _, one := range x.Announce {
		var head struct {
			ID     string `json:"id"`
			Format int    `json:"format"`
		}
		if err := json.Unmarshal(one, &head); err != nil {
			continue
		}
		listed = append(listed, head.ID)
		if head.Format > AnnounceVersion {
			continue
		}
		a, err := ParseAnnounce(one)
		if err != nil {
			log.Printf("announce list: %s: %v", head.ID, err)
			continue
		}
		if got[a.ID] == nil {
			got[a.ID] = a
		}
	}
	return got, listed
}

var (
	currentAnnounces atomic.Pointer[map[string]*Announce]
	// currentListed is every id a downloaded list names; nil until one is in use.
	currentListed atomic.Pointer[map[string]bool]
)

// AnnounceRemoved says a downloaded list is in use and no longer names id.
// The built-in list alone proves nothing: an entry set up from a later list is
// missing from it.
func AnnounceRemoved(id string) bool {
	l := currentListed.Load()
	return l != nil && !(*l)[id]
}

// AnnounceListed says a downloaded list names id, usable here or not.
func AnnounceListed(id string) bool {
	l := currentListed.Load()
	return l != nil && (*l)[id]
}

var builtinAnnounces = sync.OnceValue(func() map[string]*Announce {
	got, _ := openAnnounces(bundle)
	return got
})

// Announces gives the announce entries in use, by id: those of the newest
// verified downloaded list, else the built-in ones.
func Announces() map[string]*Announce {
	if m := currentAnnounces.Load(); m != nil {
		return *m
	}
	return builtinAnnounces()
}

// useAnnounces puts a downloaded list's entries in use. As with cards, one the
// list names but this version cannot use keeps its built-in entry.
func useAnnounces(list []byte) {
	got, listed := openAnnounces(list)
	for _, id := range listed {
		if b := builtinAnnounces()[id]; got[id] == nil && b != nil {
			got[id] = b
		}
	}
	currentAnnounces.Store(&got)
	all := map[string]bool{}
	for _, id := range listed {
		all[id] = true
	}
	currentListed.Store(&all)
}

// UseAnnouncesForTest acts as a downloaded list naming the keys of m, until
// the returned func is called. A nil value is listed but unusable here.
func UseAnnouncesForTest(m map[string]*Announce) (restore func()) {
	old, oldListed := currentAnnounces.Load(), currentListed.Load()
	use, listed := map[string]*Announce{}, map[string]bool{}
	for id, a := range m {
		listed[id] = true
		if a != nil {
			use[id] = a
		}
	}
	currentAnnounces.Store(&use)
	currentListed.Store(&listed)
	return func() {
		currentAnnounces.Store(old)
		currentListed.Store(oldListed)
	}
}

// ForgetDownloadedForTest goes back to the built-in list.
func ForgetDownloadedForTest() {
	current.Store(nil)
	currentCounter.Store(0)
	currentAnnounces.Store(nil)
	currentListed.Store(nil)
}
