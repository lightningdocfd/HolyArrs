package sources

import (
	"net/http"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// ircChannelOf reads {channel_id} and checks it belongs to the network in {id}.
func (h *Handlers) ircChannelOf(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, ok := h.ircNetworkOf(w, r)
	if !ok {
		return 0, false
	}
	cid, ok := ircPathID(w, r, "channel_id", "channel")
	if !ok {
		return 0, false
	}
	for _, c := range n.Channels {
		if c.ID == cid {
			return cid, true
		}
	}
	webserver.Fail(w, http.StatusNotFound, "no such channel")
	return 0, false
}

func (h *Handlers) addIRCChannel(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	n, ok := h.ircNetworkOf(w, r)
	if !ok {
		return
	}
	var in IRCChannelInput
	if !webserver.Decode(w, r, &in, ircChannelHelp) {
		return
	}
	c, err := h.IRC.AddChannel(r.Context(), n.ID, in, actorOf(r))
	if err != nil {
		ircError(w, err, "network")
		return
	}
	webserver.WriteJSON(w, http.StatusCreated, c)
}

func (h *Handlers) editIRCChannel(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	cid, ok := h.ircChannelOf(w, r)
	if !ok {
		return
	}
	var in IRCChannelInput
	if !webserver.Decode(w, r, &in, ircChannelHelp) {
		return
	}
	c, err := h.IRC.ChangeChannel(r.Context(), cid, in, actorOf(r))
	if err != nil {
		ircError(w, err, "channel")
		return
	}
	webserver.WriteJSON(w, http.StatusOK, c)
}

func (h *Handlers) deleteIRCChannel(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	cid, ok := h.ircChannelOf(w, r)
	if !ok {
		return
	}
	// The name is read before it goes, to drop the channel's log lines too.
	nid, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := h.IRC.GetNetwork(r.Context(), nid)
	if err != nil {
		ircError(w, err, "network")
		return
	}
	if err := h.IRC.RemoveChannel(r.Context(), cid); err != nil {
		ircError(w, err, "channel")
		return
	}
	for _, c := range n.Channels {
		if c.ID == cid && h.IRCRun != nil {
			h.IRCRun.ForgetChannelLog(n.ID, c.Name)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
