package sources

import (
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// ircRuleOf reads {rule_id} and checks it belongs to the network in {id}.
func (h *Handlers) ircRuleOf(w http.ResponseWriter, r *http.Request) (IRCRuleView, bool) {
	n, ok := h.ircNetworkOf(w, r)
	if !ok {
		return IRCRuleView{}, false
	}
	rid, ok := ircPathID(w, r, "rule_id", "rule")
	if !ok {
		return IRCRuleView{}, false
	}
	rule, err := h.IRC.GetRule(r.Context(), rid)
	if err != nil {
		ircError(w, err, "rule")
		return IRCRuleView{}, false
	}
	if rule.NetworkID != n.ID {
		webserver.Fail(w, http.StatusNotFound, "no such rule")
		return IRCRuleView{}, false
	}
	return rule, true
}

func (h *Handlers) listIRCRules(w http.ResponseWriter, r *http.Request) {
	n, ok := h.ircNetworkOf(w, r)
	if !ok {
		return
	}
	rules, err := h.IRC.ListRules(r.Context(), n.ID)
	if err != nil {
		ircError(w, err, "rule")
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (h *Handlers) getIRCRule(w http.ResponseWriter, r *http.Request) {
	if rule, ok := h.ircRuleOf(w, r); ok {
		webserver.WriteJSON(w, http.StatusOK, rule)
	}
}

func (h *Handlers) addIRCRule(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	n, ok := h.ircNetworkOf(w, r)
	if !ok {
		return
	}
	var in IRCRuleInput
	if !webserver.Decode(w, r, &in, ircRuleHelp) {
		return
	}
	in.NetworkID = n.ID
	rule, err := h.IRC.AddRule(r.Context(), in, actorOf(r))
	if err != nil {
		ircError(w, err, "rule")
		return
	}
	webserver.WriteJSON(w, http.StatusCreated, rule)
}

func (h *Handlers) editIRCRule(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	cur, ok := h.ircRuleOf(w, r)
	if !ok {
		return
	}
	var in IRCRuleInput
	if !webserver.Decode(w, r, &in, ircRuleHelp) {
		return
	}
	in.NetworkID = cur.NetworkID
	rule, err := h.IRC.ChangeRule(r.Context(), cur.ID, in, actorOf(r))
	if err != nil {
		ircError(w, err, "rule")
		return
	}
	webserver.WriteJSON(w, http.StatusOK, rule)
}

func (h *Handlers) deleteIRCRule(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	cur, ok := h.ircRuleOf(w, r)
	if !ok {
		return
	}
	if err := h.IRC.RemoveRule(r.Context(), cur.ID); err != nil {
		ircError(w, err, "rule")
		return
	}
	h.forgetSource(cur.SourceID)
	w.WriteHeader(http.StatusNoContent)
}
