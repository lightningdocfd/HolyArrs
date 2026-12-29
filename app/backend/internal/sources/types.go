package sources

import (
	"context"
	"net/http"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

// Publisher sends live events.
type Publisher interface {
	Publish(topic string, data any) uint64
}

// SecretReader opens stored secrets.
type SecretReader interface {
	Get(ctx context.Context, id int64) (string, error)
}

// Catalog is what the routes ask of the library: a Title from the request
// path and the plain-words names of Slots and Parts. The library sits below
// this package, so the program wires it in.
type Catalog interface {
	// TitleFromPath reads the {id} path value and answers 404 itself when
	// there is no such Title.
	TitleFromPath(w http.ResponseWriter, r *http.Request) (mediafiles.Title, bool)
	EpisodeLabels(ctx context.Context, slotIDs []int64) string
	AlbumLabels(ctx context.Context, slotIDs []int64) string
	PartLabel(ctx context.Context, partID int64) (titleID int64, title, season, album string)
}

// OldApps is the arr (Sonarr and Radarr style) side of connecting
// Prowlarr: its keys and its on switch live outside this package.
type OldApps interface {
	// CanMakeKeys is false when the app runs without sign-in, so no key can be made.
	CanMakeKeys() bool
	// KeySides says which sides (sonarr, radarr) already have a key.
	KeySides(ctx context.Context) (map[string]bool, error)
	MakeKey(r *http.Request, side string) (string, error)
	DeleteKey(r *http.Request, side string) error
	On(ctx context.Context) bool
	SetOn(ctx context.Context, by domain.Actor, on bool) error
}

// IRCNetwork is one IRC server HolyArrs stays connected to. The passwords are
// in the vault; the record holds only the id of each. The refs never leave
// this package as JSON.
type IRCNetwork struct {
	domain.Meta
	Name                string     `db:"name" json:"name"`
	Server              string     `db:"server" json:"server"`
	TLS                 bool       `db:"tls" json:"tls"`
	Nick                string     `db:"nick" json:"nick"`
	Username            string     `db:"username" json:"username"`
	RealName            string     `db:"real_name" json:"real_name"`
	Enabled             bool       `db:"enabled" json:"enabled"`
	AllowLocal          bool       `db:"allow_local_network" json:"allow_local_network"`
	ServerPasswordRef   *int64     `db:"server_password_ref" json:"-"`
	SASLAccount         string     `db:"sasl_account" json:"sasl_account"`
	SASLPasswordRef     *int64     `db:"sasl_password_ref" json:"-"`
	NickServPasswordRef *int64     `db:"nickserv_password_ref" json:"-"`
	State               string     `db:"state" json:"state"`
	LastError           string     `db:"last_error" json:"last_error"`
	LastEventAt         *time.Time `db:"last_event_at" json:"last_event_at"`
	ConnectedAt         *time.Time `db:"connected_at" json:"connected_at"`
}

// IRCChannel is a channel to join on a network.
type IRCChannel struct {
	domain.Meta
	NetworkID int64  `db:"network_id" json:"network_id"`
	Name      string `db:"name" json:"name"`
	KeyRef    *int64 `db:"key_secret_ref" json:"-"`
	// InviteCommand is a value saved before invite commands went to the
	// vault; a save moves it to InviteRef and leaves this empty.
	InviteCommand string `db:"invite_command" json:"-"`
	InviteRef     *int64 `db:"invite_secret_ref" json:"-"`
	Enabled       bool   `db:"enabled" json:"enabled"`
	Joined        bool   `db:"joined" json:"joined"`
	LastError     string `db:"last_error" json:"last_error"`
}

// IRCRule says how to read one announcer's lines on a network. Definition is
// the engine's rule as the person wrote it, so its address may still hold the
// {passkey} hole; the passkey itself is the secret of the rule's Source.
type IRCRule struct {
	domain.Meta
	NetworkID      int64      `db:"network_id" json:"network_id"`
	SourceID       int64      `db:"source_id" json:"source_id"`
	Name           string     `db:"name" json:"name"`
	Enabled        bool       `db:"enabled" json:"enabled"`
	Definition     irc.Rule   `db:"definition,json" json:"definition"`
	LastAnnounceAt *time.Time `db:"last_announce_at" json:"last_announce_at"`
	LastError      string     `db:"last_error" json:"last_error"`
	// Freeleech is "any" or "only"; Categories and ExcludeCategories are
	// wildcard patterns, see IRCFilter.
	Freeleech         string   `db:"freeleech" json:"freeleech"`
	Categories        []string `db:"categories,json" json:"categories"`
	ExcludeCategories []string `db:"exclude_categories,json" json:"exclude_categories"`
	// Preset is the announce list entry that keeps the definition current;
	// empty for a rule a person wrote or has since changed.
	Preset string `db:"preset" json:"preset"`
	// PresetTerms is what the person agreed to when the rule was set up from
	// the list: who is trusted and where secrets go. See presetTerms.
	PresetTerms string `db:"preset_terms" json:"-"`
}
