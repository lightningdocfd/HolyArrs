package sources

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// IRCControl is what the routes need from the running announce reader.
type IRCControl interface {
	// Restart ends a network's connection so it starts again.
	Restart(id int64)
	// IsRunning says whether a network has a connection loop.
	IsRunning(id int64) bool
	// Dropped and Handled count announces over every network.
	Dropped() uint64
	Filtered() uint64
	Handled() uint64
	// PendingNote is a rule's last announce note not written to the store
	// yet, so the status shows it before the next write.
	PendingNote(ruleID int64) (at time.Time, reason string, ok bool)
	// Log is a channel's last lines, newest first. ForgetLog and
	// ForgetChannelLog drop those of a removed network or channel.
	Log(network int64, channel string) []IRCLogEntry
	ForgetLog(network int64)
	ForgetChannelLog(network int64, channel string)
}

const (
	ircNetworkHelp = `send name, server (host or host:port), tls, nick, username, real_name, enabled, allow_local_network, server_password, clear_server_password, sasl_account, sasl_password, clear_sasl, nickserv_password, clear_nickserv_password, clear_channel_secrets; a password changes only when sent, and a new host or TLS turned off needs the passwords typed again and clear_channel_secrets`
	ircChannelHelp = `send name (starts with # & + or !), key, clear_key, invite_command, clear_invite_command, enabled; the key changes only when sent, and the invite command when sent, an empty one removing it`
	ircRuleHelp    = `send name, enabled, definition {channels, announcers, lines, url, fields, secret_fields, accept_notice, multiline_timeout_ms}, passkey, clear_passkey, kinds, priority, tags, limits, downloader_id, allow_local_network`
)

// IRCRoutes registers the IRC network, channel and rule routes. The caller
// registers them only while the irc_announce switch is on, so with it off
// the paths do not exist.
func (h *Handlers) IRCRoutes(m *webserver.Router) {
	m.Handle("GET /api/v1/irc/presets", webserver.PermManageLibrary, http.HandlerFunc(h.listIRCPresets))
	m.Handle("POST /api/v1/irc/presets/{id}/setup", webserver.PermSettings, http.HandlerFunc(h.setupIRCPreset))
	m.Handle("GET /api/v1/irc/networks", webserver.PermManageLibrary, http.HandlerFunc(h.listIRCNetworks))
	m.Handle("POST /api/v1/irc/networks", webserver.PermSettings, http.HandlerFunc(h.addIRCNetwork))
	m.Handle("GET /api/v1/irc/networks/{id}", webserver.PermManageLibrary, http.HandlerFunc(h.getIRCNetwork))
	m.Handle("PUT /api/v1/irc/networks/{id}", webserver.PermSettings, http.HandlerFunc(h.editIRCNetwork))
	m.Handle("DELETE /api/v1/irc/networks/{id}", webserver.PermSettings, http.HandlerFunc(h.deleteIRCNetwork))
	m.Handle("GET /api/v1/irc/networks/{id}/status", webserver.PermManageLibrary, http.HandlerFunc(h.ircNetworkStatus))
	m.Handle("GET /api/v1/irc/networks/{id}/channels/{channel_id}/log", webserver.PermSettings, http.HandlerFunc(h.ircChannelLog))
	m.Handle("POST /api/v1/irc/networks/{id}/restart", webserver.PermSettings, http.HandlerFunc(h.restartIRCNetwork))
	m.Handle("POST /api/v1/irc/networks/{id}/channels", webserver.PermSettings, http.HandlerFunc(h.addIRCChannel))
	m.Handle("PUT /api/v1/irc/networks/{id}/channels/{channel_id}", webserver.PermSettings, http.HandlerFunc(h.editIRCChannel))
	m.Handle("DELETE /api/v1/irc/networks/{id}/channels/{channel_id}", webserver.PermSettings, http.HandlerFunc(h.deleteIRCChannel))
	m.Handle("GET /api/v1/irc/networks/{id}/rules", webserver.PermManageLibrary, http.HandlerFunc(h.listIRCRules))
	m.Handle("POST /api/v1/irc/networks/{id}/rules", webserver.PermSettings, http.HandlerFunc(h.addIRCRule))
	m.Handle("GET /api/v1/irc/networks/{id}/rules/{rule_id}", webserver.PermManageLibrary, http.HandlerFunc(h.getIRCRule))
	m.Handle("PUT /api/v1/irc/networks/{id}/rules/{rule_id}", webserver.PermSettings, http.HandlerFunc(h.editIRCRule))
	m.Handle("DELETE /api/v1/irc/networks/{id}/rules/{rule_id}", webserver.PermSettings, http.HandlerFunc(h.deleteIRCRule))
}

// ircError answers a service error in plain words. what names the record
// ("network", "channel", "rule") for a missing one.
func ircError(w http.ResponseWriter, err error, what string) {
	switch {
	case errors.Is(err, ErrIRCNameUsed), errors.Is(err, ErrIRCChannelUsed), errors.Is(err, ErrIRCChannelInUse), errors.Is(err, ErrIRCSecretAgain),
		errors.Is(err, ErrIRCPresetNetwork), errors.Is(err, ErrIRCPresetChannel):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrIRCPreset):
		webserver.Fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrNoVault):
		webserver.Fail(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, database.ErrNotFound):
		webserver.Fail(w, http.StatusNotFound, "no such "+what)
	case errors.Is(err, ErrIRCName), errors.Is(err, ErrIRCServer), errors.Is(err, ErrIRCConfig), errors.Is(err, ErrIRCSASL),
		errors.Is(err, ErrIRCChannelName), errors.Is(err, ErrIRCRuleChannel), errors.Is(err, ErrIRCRule), errors.Is(err, ErrIRCURL), errors.Is(err, ErrIRCURLSecret),
		errors.Is(err, ErrIRCPasskey), errors.Is(err, ErrIRCPasskeyNeeded), errors.Is(err, ErrIRCPasskeyGroup), errors.Is(err, ErrIRCNetwork), errors.Is(err, ErrIRCFreeleech), errors.Is(err, ErrIRCCategory),
		errors.Is(err, ErrIRCPresetNick), errors.Is(err, ErrIRCInviteKey), errors.Is(err, ErrIRCChannelKey), errors.Is(err, ErrIRCNoPassword),
		errors.Is(err, ErrKinds), errors.Is(err, ErrPriority), errors.Is(err, ErrLimits):
		webserver.Fail(w, http.StatusBadRequest, err.Error())
	default:
		webserver.Internal(w, "irc", err)
	}
}

// ircPathID reads a positive path value or answers 404 naming the record.
func ircPathID(w http.ResponseWriter, r *http.Request, key, what string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || id <= 0 {
		webserver.Fail(w, http.StatusNotFound, "no such "+what)
		return 0, false
	}
	return id, true
}

// ircNetworkOf reads {id} and checks the network exists.
func (h *Handlers) ircNetworkOf(w http.ResponseWriter, r *http.Request) (IRCNetworkView, bool) {
	id, ok := ircPathID(w, r, "id", "network")
	if !ok {
		return IRCNetworkView{}, false
	}
	n, err := h.IRC.GetNetwork(r.Context(), id)
	if err != nil {
		ircError(w, err, "network")
		return IRCNetworkView{}, false
	}
	return n, true
}

func (h *Handlers) listIRCNetworks(w http.ResponseWriter, r *http.Request) {
	nets, err := h.IRC.ListNetworks(r.Context())
	if err != nil {
		ircError(w, err, "network")
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"networks": nets})
}

func (h *Handlers) getIRCNetwork(w http.ResponseWriter, r *http.Request) {
	if n, ok := h.ircNetworkOf(w, r); ok {
		webserver.WriteJSON(w, http.StatusOK, n)
	}
}

func (h *Handlers) addIRCNetwork(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	var in IRCNetworkInput
	if !webserver.Decode(w, r, &in, ircNetworkHelp) {
		return
	}
	n, err := h.IRC.AddNetwork(r.Context(), in, actorOf(r))
	if err != nil {
		ircError(w, err, "network")
		return
	}
	webserver.WriteJSON(w, http.StatusCreated, n)
}

func (h *Handlers) editIRCNetwork(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	id, ok := ircPathID(w, r, "id", "network")
	if !ok {
		return
	}
	var in IRCNetworkInput
	if !webserver.Decode(w, r, &in, ircNetworkHelp) {
		return
	}
	n, err := h.IRC.ChangeNetwork(r.Context(), id, in, actorOf(r))
	if err != nil {
		ircError(w, err, "network")
		return
	}
	webserver.WriteJSON(w, http.StatusOK, n)
}

func (h *Handlers) deleteIRCNetwork(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	id, ok := ircPathID(w, r, "id", "network")
	if !ok {
		return
	}
	rules, _ := h.IRC.ListRules(r.Context(), id)
	if err := h.IRC.RemoveNetwork(r.Context(), id); err != nil {
		ircError(w, err, "network")
		return
	}
	for _, rule := range rules {
		h.forgetSource(rule.SourceID)
	}
	if h.IRCRun != nil {
		h.IRCRun.ForgetLog(id)
	}
	w.WriteHeader(http.StatusNoContent)
}

// forgetSource drops what the searcher keeps for a removed Source.
func (h *Handlers) forgetSource(id int64) {
	if h.Search == nil {
		return
	}
	if sr := h.Search(); sr != nil {
		sr.ForgetSource(id)
	}
}
