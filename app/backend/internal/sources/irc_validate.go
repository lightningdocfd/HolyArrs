package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// Errors for an IRC network, channel or rule that cannot be saved. Each
// message is shown to the person as it is.
var (
	ErrIRCName          = errors.New("give it a name of 1 to 70 characters")
	ErrIRCNameUsed      = errors.New("another one has that name")
	ErrIRCServer        = errors.New("the server must look like irc.example.org or irc.example.org:6697, with no scheme or path")
	ErrIRCConfig        = errors.New("the connection settings cannot be used")
	ErrIRCSASL          = errors.New("a SASL login needs both an account and a password")
	ErrIRCSecretAgain   = errors.New("the address changed to another host or port, or TLS was turned off; type the stored passwords again, and remove the channel keys and invite commands to type them again on each channel, so none is sent to a new host or without TLS by itself")
	ErrIRCChannelName   = errors.New("a channel name starts with # & + or !, and an added channel cannot be renamed")
	ErrIRCChannelUsed   = errors.New("that channel is already on this network")
	ErrIRCChannelInUse  = errors.New("a rule reads that channel; change the rule first")
	ErrIRCRuleChannel   = errors.New("a rule can only read channels that were added to its network")
	ErrIRCRule          = errors.New("the rule cannot be used")
	ErrIRCURL           = errors.New("the torrent address must start with http:// or https:// and a fixed host, as in https://tracker.example/download/{id}")
	ErrIRCPasskey       = errors.New("a passkey is 4 to 200 letters, digits, dots, dashes, underscores or tildes")
	ErrIRCPasskeyNeeded = errors.New("the address uses {passkey}, so give the passkey")
	ErrIRCPasskeyGroup  = errors.New("a line pattern cannot define a group called passkey; {passkey} is the stored passkey")
	ErrIRCNetwork       = errors.New("the rule needs a network")
	ErrIRCURLSecret     = errors.New("the torrent address holds a key; put {passkey} where the key goes and type the key in the passkey field, where it stays secret")
)

const (
	// ircPasskeyMark stands in for the stored passkey while the engine checks
	// and fills an address. Announced values are escaped, so a % in one becomes
	// %25 and a NUL is refused: no announce can write this text.
	ircPasskeyMark = "%00passkey%00"
	// ircRuleBytes caps a stored rule; the engine's own limits are far lower.
	ircRuleBytes = 32 << 10
)

var (
	reIRCPasskeyHole = regexp.MustCompile(`\{passkey(\|raw)?\}`)
	reIRCOrigin      = regexp.MustCompile(`^(https?)://([A-Za-z0-9.\-]+|\[[0-9A-Fa-f:.]+\])(:[0-9]{1,5})?(/|$)`)
	rePasskey        = regexp.MustCompile(`^[A-Za-z0-9._~\-]{4,200}$`)
	// reIRCHoles is a query value made only of template holes.
	reIRCHoles = regexp.MustCompile(`^(\{[A-Za-z0-9_]+(\|raw)?\})+$`)
	reIRCHole  = regexp.MustCompile(`\{[A-Za-z0-9_]+(\|raw)?\}`)
	reIRCWords = regexp.MustCompile(`[A-Za-z0-9]+`)
	reIRCHex   = regexp.MustCompile(`^[0-9A-Fa-f]+$`)
)

// ircSecretParams are query parameters trackers use for a personal key. A
// literal value under one of them would be stored and shown in the rule, so
// the key must come through the {passkey} hole instead.
var ircSecretParams = map[string]bool{"authkey": true, "torrent_pass": true, "passkey": true, "pass": true, "key": true, "apikey": true,
	"api_key": true, "rss_key": true, "token": true, "secret": true, "auth": true, "sid": true,
	"torrentpass": true, "pk": true, "rsskey": true}

// ircPathSecret says a fixed part of the path reads like a personal key: the
// segment after one named as a key, or a long run of letters and digits.
func ircPathSecret(path string) bool {
	named := false
	for i, segment := range strings.Split(path, "/") {
		literal := reIRCHole.ReplaceAllString(segment, " ")
		// The first parts are the scheme and the host.
		if i > 2 {
			if named && strings.TrimSpace(literal) != "" {
				return true
			}
			for _, word := range reIRCWords.FindAllString(literal, -1) {
				if ircKeyWord(word) {
					return true
				}
			}
		}
		named = ircSecretParams[strings.ToLower(segment)] && segment != "auth" && segment != "sid"
	}
	return false
}

// ircKeyWord says a run of letters and digits reads like a personal key.
func ircKeyWord(word string) bool {
	return len(word) >= 16 && reIRCHex.MatchString(word) && mixedKey(word, 2) || len(word) >= 24 && mixedKey(word, 4)
}

// mixedKey says a word has at least n digits and n letters.
func mixedKey(word string, n int) bool {
	digits := 0
	for _, r := range word {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	return digits >= n && len(word)-digits >= n
}

// ircURLSecret says an address template gives a key literally, in the path or
// as the value of a known key parameter, rather than through a template hole.
func ircURLSecret(tpl string) bool {
	path, query, ok := strings.Cut(tpl, "?")
	path, _, _ = strings.Cut(path, "#")
	if ircPathSecret(path) {
		return true
	}
	if !ok {
		return false
	}
	query, _, _ = strings.Cut(query, "#")
	for _, part := range strings.FieldsFunc(query, func(r rune) bool { return r == '&' || r == ';' }) {
		name, value, _ := strings.Cut(part, "=")
		if n, err := url.QueryUnescape(name); err == nil {
			name = n
		}
		if !ircSecretParams[strings.ToLower(strings.TrimSpace(name))] || value == "" {
			continue
		}
		if !reIRCHoles.MatchString(value) {
			return true
		}
	}
	return false
}

// foldIRC compares channel names the way a server that announces nothing does.
func foldIRC(s string) string { return irc.CaseRFC1459.Fold(s) }

func cleanIRCName(name string, max int) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > max {
		return "", ErrIRCName
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", ErrIRCName
		}
	}
	return name, nil
}

// normalizeIRCServer returns host:port, with the usual port for the transport when none is given.
func normalizeIRCServer(server string, tls bool) (string, error) {
	server = strings.TrimSpace(server)
	if server == "" || strings.ContainsAny(server, " \t/\\@?#") || strings.Contains(server, "://") {
		return "", ErrIRCServer
	}
	host, port, err := net.SplitHostPort(server)
	if err != nil {
		host, port = strings.Trim(server, "[]"), "6667"
		if tls {
			port = "6697"
		}
		if strings.Count(server, ":") > 1 && !strings.HasPrefix(server, "[") {
			host = server // a bare IPv6 address
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || host == "" || len(host) > 253 {
		return "", ErrIRCServer
	}
	return net.JoinHostPort(strings.ToLower(host), strconv.Itoa(n)), nil
}

// ircClientSecrets are the plain passwords the engine checks for control characters.
type ircClientSecrets struct{ server, sasl, nickserv string }

// checkIRCClient asks the engine to accept the network and its channels, so a
// bad nick, channel name or invite command fails when it is saved. The dial
// function is never called.
func checkIRCClient(n IRCNetwork, chans []irc.Channel, sec ircClientSecrets) error {
	cfg := irc.Config{
		Server: n.Server, TLS: n.TLS, Nick: n.Nick, User: n.Username, RealName: n.RealName,
		ServerPassword: sec.server, SASL: irc.SASL{Account: n.SASLAccount, Password: sec.sasl}, NickServPassword: sec.nickserv,
		Channels: chans,
		Dial:     func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("not used") },
	}
	if _, err := irc.NewClient(cfg); err != nil {
		return fmt.Errorf("%w: %v", ErrIRCConfig, err)
	}
	return nil
}

// ircEngineRule is the rule the engine reads: the {passkey} hole is replaced by
// the mark that runtime later swaps for the stored passkey.
func ircEngineRule(def irc.Rule) irc.Rule {
	def.URL = reIRCPasskeyHole.ReplaceAllString(def.URL, ircPasskeyMark)
	return def
}

func ircUsesPasskey(def irc.Rule) bool { return reIRCPasskeyHole.MatchString(def.URL) }

// ircOrigin returns scheme://host[:port] from the fixed start of an address template.
func ircOrigin(tpl string) (string, error) {
	m := reIRCOrigin.FindStringSubmatch(tpl)
	if m == nil {
		return "", ErrIRCURL
	}
	if m[3] != "" {
		if p, _ := strconv.Atoi(m[3][1:]); p < 1 || p > 65535 {
			return "", ErrIRCURL
		}
	}
	origin := strings.ToLower(m[1]) + "://" + strings.ToLower(m[2]) + m[3]
	if u, err := url.Parse(origin); err != nil || u.Hostname() == "" {
		return "", ErrIRCURL
	}
	return origin, nil
}

func checkPasskey(p string) error {
	if !rePasskey.MatchString(p) {
		return ErrIRCPasskey
	}
	return nil
}

// checkIRCRule checks a rule the way the engine will read it and returns its
// cleaned form and the origin its addresses stay on. channels are the names
// on the rule's network; hasPasskey says a passkey is or will be stored.
func checkIRCRule(name string, def irc.Rule, channels []string, hasPasskey bool) (irc.Rule, string, error) {
	def.Name = name
	if b, err := json.Marshal(def); err != nil || len(b) > ircRuleBytes {
		return def, "", fmt.Errorf("%w: it is too large", ErrIRCRule)
	}
	origin, err := ircOrigin(def.URL)
	if err != nil {
		return def, "", err
	}
	if ircURLSecret(def.URL) {
		return def, "", ErrIRCURLSecret
	}
	for _, l := range def.Lines {
		if re, err := regexp.Compile(l.Pattern); err == nil && slices.Contains(re.SubexpNames(), "passkey") {
			return def, "", ErrIRCPasskeyGroup
		}
	}
	if _, err := irc.NewMatcher(ircEngineRule(def)); err != nil {
		return def, "", fmt.Errorf("%w: %w", ErrIRCRule, err)
	}
	if ircUsesPasskey(def) && !hasPasskey {
		return def, "", ErrIRCPasskeyNeeded
	}
	for _, c := range def.Channels {
		if !channelListed(channels, c) {
			return def, "", ErrIRCRuleChannel
		}
	}
	return def, origin, nil
}

func channelListed(channels []string, name string) bool {
	for _, c := range channels {
		if foldIRC(c) == foldIRC(name) {
			return true
		}
	}
	return false
}

// ircRulesUsingChannel lists the names of the rules that read a channel.
func ircRulesUsingChannel(rules []IRCRule, channel string) []string {
	var out []string
	for _, r := range rules {
		if channelListed(r.Definition.Channels, channel) {
			out = append(out, r.Name)
		}
	}
	return out
}
