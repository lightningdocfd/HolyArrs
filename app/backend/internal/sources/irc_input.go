package sources

import (
	"fmt"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// IRCNetworkInput is what a person sets on a network. A password changes only
// when sent: empty keeps the stored one, and the clear flags remove it. Nil
// fields keep the stored value, or the default for a new network.
type IRCNetworkInput struct {
	Name       string  `json:"name"`
	Server     string  `json:"server"`
	TLS        *bool   `json:"tls"`
	Nick       string  `json:"nick"`
	Username   *string `json:"username"`
	RealName   *string `json:"real_name"`
	Enabled    *bool   `json:"enabled"`
	AllowLocal *bool   `json:"allow_local_network"`

	ServerPassword      string  `json:"server_password"`
	ClearServerPassword bool    `json:"clear_server_password"`
	SASLAccount         *string `json:"sasl_account"`
	SASLPassword        string  `json:"sasl_password"`
	// ClearSASL removes both the account and its password.
	ClearSASL             bool   `json:"clear_sasl"`
	NickServPassword      string `json:"nickserv_password"`
	ClearNickServPassword bool   `json:"clear_nickserv_password"`
	// ClearChannelSecrets removes the channel keys and invite commands. A
	// change of host, or turning TLS off, needs it when any is stored: the
	// network route cannot take them typed again, so they are removed and
	// typed again on each channel.
	ClearChannelSecrets bool `json:"clear_channel_secrets"`
}

// String and GoString keep the passwords out of anything that prints the input.
func (in IRCNetworkInput) String() string {
	return fmt.Sprintf("irc network input{name: %q, server: %q, nick: %q, passwords: %s}", in.Name, in.Server, in.Nick,
		setWord(in.ServerPassword != "" || in.SASLPassword != "" || in.NickServPassword != ""))
}

// GoString is String for %#v.
func (in IRCNetworkInput) GoString() string { return in.String() }

// IRCChannelInput is what a person sets on a channel. The name is fixed once
// the channel is added. The key changes only when sent. The invite command
// often carries a tracker key, so it is a secret too: nil keeps the stored
// one, and an empty one or ClearInviteCommand removes it.
type IRCChannelInput struct {
	Name               string  `json:"name"`
	Key                string  `json:"key"`
	ClearKey           bool    `json:"clear_key"`
	InviteCommand      *string `json:"invite_command"`
	ClearInviteCommand bool    `json:"clear_invite_command"`
	Enabled            *bool   `json:"enabled"`
}

// String and GoString keep the key and the invite command out of anything that prints the input.
func (in IRCChannelInput) String() string {
	return fmt.Sprintf("irc channel input{name: %q, key: %s, invite command: %s}", in.Name, setWord(in.Key != ""),
		setWord(in.InviteCommand != nil && *in.InviteCommand != ""))
}

// GoString is String for %#v.
func (in IRCChannelInput) GoString() string { return in.String() }

// IRCRuleInput is what a person sets on a rule. Definition is the engine's
// rule; its address may hold {passkey}, filled from Passkey when announces
// are read. Nil Definition keeps the stored one. The rule's Source takes the
// other fields the way a Source does.
type IRCRuleInput struct {
	NetworkID    int64                `json:"network_id"`
	Name         string               `json:"name"`
	Enabled      *bool                `json:"enabled"`
	Definition   *irc.Rule            `json:"definition"`
	Passkey      string               `json:"passkey"`
	ClearPasskey bool                 `json:"clear_passkey"`
	Kinds        []string             `json:"kinds"`
	Priority     *int                 `json:"priority"`
	Tags         []string             `json:"tags"`
	Limits       *domain.SourceLimits `json:"limits"`
	DownloaderID *int64               `json:"downloader_id"`
	AllowLocal   *bool                `json:"allow_local_network"`
	// Freeleech is "any" or "only"; empty keeps the stored one. A nil list
	// keeps the stored patterns and an empty one clears them.
	Freeleech         string   `json:"freeleech"`
	Categories        []string `json:"categories"`
	ExcludeCategories []string `json:"exclude_categories"`
	// preset is set only when the rule is made from the announce list.
	preset, presetTerms string
}

// String and GoString keep the passkey out of anything that prints the input.
func (in IRCRuleInput) String() string {
	return fmt.Sprintf("irc rule input{name: %q, network: %d, passkey: %s}", in.Name, in.NetworkID, setWord(in.Passkey != ""))
}

// GoString is String for %#v.
func (in IRCRuleInput) GoString() string { return in.String() }

func setWord(set bool) string {
	if set {
		return "set"
	}
	return "none"
}

// IRCNetworkView is a network as the web app reads it: passwords are only
// said to be set.
type IRCNetworkView struct {
	ID                  int64            `json:"id"`
	Name                string           `json:"name"`
	Server              string           `json:"server"`
	TLS                 bool             `json:"tls"`
	Nick                string           `json:"nick"`
	Username            string           `json:"username"`
	RealName            string           `json:"real_name"`
	Enabled             bool             `json:"enabled"`
	AllowLocal          bool             `json:"allow_local_network"`
	HasServerPassword   bool             `json:"has_server_password"`
	SASLAccount         string           `json:"sasl_account"`
	HasSASLPassword     bool             `json:"has_sasl_password"`
	HasNickServPassword bool             `json:"has_nickserv_password"`
	State               string           `json:"state"`
	LastError           string           `json:"last_error"`
	LastEventAt         *time.Time       `json:"last_event_at"`
	ConnectedAt         *time.Time       `json:"connected_at"`
	Channels            []IRCChannelView `json:"channels"`
}

// IRCChannelView is a channel as the web app reads it.
type IRCChannelView struct {
	ID        int64  `json:"id"`
	NetworkID int64  `json:"network_id"`
	Name      string `json:"name"`
	HasKey    bool   `json:"has_key"`
	// HasInviteCommand only says one is stored: it may hold a tracker key.
	HasInviteCommand bool   `json:"has_invite_command"`
	Enabled          bool   `json:"enabled"`
	Joined           bool   `json:"joined"`
	LastError        string `json:"last_error"`
}

// IRCRuleView is a rule as the web app reads it.
type IRCRuleView struct {
	ID             int64               `json:"id"`
	NetworkID      int64               `json:"network_id"`
	SourceID       int64               `json:"source_id"`
	Name           string              `json:"name"`
	Enabled        bool                `json:"enabled"`
	Definition     irc.Rule            `json:"definition"`
	HasPasskey     bool                `json:"has_passkey"`
	Kinds          []string            `json:"kinds"`
	Priority       int                 `json:"priority"`
	Tags           []string            `json:"tags"`
	Limits         domain.SourceLimits `json:"limits"`
	DownloaderID   *int64              `json:"downloader_id"`
	AllowLocal     bool                `json:"allow_local_network"`
	LastAnnounceAt *time.Time          `json:"last_announce_at"`
	LastError      string              `json:"last_error"`
	// What the rule keeps; see IRCFilter.
	Freeleech         string   `json:"freeleech"`
	Categories        []string `json:"categories"`
	ExcludeCategories []string `json:"exclude_categories"`
	// Preset is the announce list entry that keeps the rule's lines current.
	Preset string `json:"preset"`
	// ListChanged says the list now names another server, channel or
	// download host than the rule uses, which is never taken on its own.
	ListChanged bool `json:"list_changed"`
	// ListRemoved says the entry left the list, which switches the rule off.
	ListRemoved bool `json:"list_removed"`
}
