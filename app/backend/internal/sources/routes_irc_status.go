package sources

import (
	"net/http"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// IRCStatusView says what one network is doing, in the words the Sources
// settings show. Reason fields are plain words and never hold a password.
type IRCStatusView struct {
	NetworkID int64  `json:"network_id"`
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	// State is idle, connecting, connected, failed or stopped.
	State string `json:"state"`
	// Running says the app has a connection loop for the network now.
	Running        bool                   `json:"running"`
	LastError      string                 `json:"last_error"`
	LastEventAt    *time.Time             `json:"last_event_at"`
	ConnectedAt    *time.Time             `json:"connected_at"`
	LastAnnounceAt *time.Time             `json:"last_announce_at"`
	Channels       []IRCChannelStatusView `json:"channels"`
	Rules          []IRCRuleStatusView    `json:"rules"`
	Counts         IRCStatusCounts        `json:"counts"`
}

// IRCChannelStatusView is whether one channel is joined and why not.
type IRCChannelStatusView struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Joined  bool   `json:"joined"`
	Reason  string `json:"reason"`
}

// IRCRuleStatusView is when a rule last read an announce and why it could not.
type IRCRuleStatusView struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	Enabled        bool       `json:"enabled"`
	LastAnnounceAt *time.Time `json:"last_announce_at"`
	LastError      string     `json:"last_error"`
}

// IRCStatusCounts are totals. The announce counts cover every network since
// the app started, because announces share one queue.
type IRCStatusCounts struct {
	Channels         int    `json:"channels"`
	ChannelsJoined   int    `json:"channels_joined"`
	Rules            int    `json:"rules"`
	RulesEnabled     int    `json:"rules_enabled"`
	AnnouncesHandled uint64 `json:"announces_handled"`
	AnnouncesDropped uint64 `json:"announces_dropped"`
	// AnnouncesFiltered counts announces left out by a rule's freeleech or category settings.
	AnnouncesFiltered uint64 `json:"announces_filtered"`
}

func (h *Handlers) ircNetworkStatus(w http.ResponseWriter, r *http.Request) {
	n, ok := h.ircNetworkOf(w, r)
	if !ok {
		return
	}
	rules, err := h.IRC.ListRules(r.Context(), n.ID)
	if err != nil {
		ircError(w, err, "rule")
		return
	}
	v := IRCStatusView{NetworkID: n.ID, Name: n.Name, Enabled: n.Enabled, State: n.State, LastError: n.LastError,
		LastEventAt: n.LastEventAt, ConnectedAt: n.ConnectedAt, Channels: []IRCChannelStatusView{}, Rules: []IRCRuleStatusView{}}
	if h.IRCRun != nil {
		v.Running = h.IRCRun.IsRunning(n.ID)
		v.Counts.AnnouncesHandled, v.Counts.AnnouncesDropped = h.IRCRun.Handled(), h.IRCRun.Dropped()
		v.Counts.AnnouncesFiltered = h.IRCRun.Filtered()
	}
	for _, c := range n.Channels {
		v.Channels = append(v.Channels, IRCChannelStatusView{ID: c.ID, Name: c.Name, Enabled: c.Enabled, Joined: c.Joined, Reason: c.LastError})
		v.Counts.Channels++
		if c.Joined {
			v.Counts.ChannelsJoined++
		}
	}
	for _, rule := range rules {
		if h.IRCRun != nil {
			if at, reason, ok := h.IRCRun.PendingNote(rule.ID); ok {
				rule.LastAnnounceAt, rule.LastError = &at, reason
			}
		}
		v.Rules = append(v.Rules, IRCRuleStatusView{ID: rule.ID, Name: rule.Name, Enabled: rule.Enabled, LastAnnounceAt: rule.LastAnnounceAt, LastError: rule.LastError})
		v.Counts.Rules++
		if rule.Enabled {
			v.Counts.RulesEnabled++
		}
		if t := rule.LastAnnounceAt; t != nil && (v.LastAnnounceAt == nil || t.After(*v.LastAnnounceAt)) {
			v.LastAnnounceAt = t
		}
	}
	webserver.WriteJSON(w, http.StatusOK, v)
}

// restartIRCNetwork drops a network's connection so the reader starts it
// again with the stored settings.
func (h *Handlers) restartIRCNetwork(w http.ResponseWriter, r *http.Request) {
	n, ok := h.ircNetworkOf(w, r)
	if !ok {
		return
	}
	if h.IRCRun == nil {
		webserver.Fail(w, http.StatusServiceUnavailable, "the IRC reader is not running")
		return
	}
	if !n.Enabled {
		webserver.Fail(w, http.StatusConflict, "turn the network on first")
		return
	}
	h.IRCRun.Restart(n.ID)
	webserver.WriteJSON(w, http.StatusAccepted, map[string]any{"restarting": true})
}

// ircChannelLog answers a channel's last lines and what was made of them.
// Channel text is other people's, so it asks as much as changing the network.
func (h *Handlers) ircChannelLog(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	n, ok := h.ircNetworkOf(w, r)
	if !ok {
		return
	}
	id, ok := ircPathID(w, r, "channel_id", "channel")
	if !ok {
		return
	}
	i := slices.IndexFunc(n.Channels, func(c IRCChannelView) bool { return c.ID == id })
	if i < 0 {
		webserver.Fail(w, http.StatusNotFound, "no such channel")
		return
	}
	lines := []IRCLogEntry{}
	if h.IRCRun != nil {
		lines = h.IRCRun.Log(n.ID, n.Channels[i].Name)
	}
	w.Header().Set("Cache-Control", "no-store")
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"lines": lines})
}
