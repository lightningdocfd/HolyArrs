package sources

import (
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

const ircPresetHelp = `send nick and password (both empty when the site's server is already added), account (SASL, when not the nick), passkey, invite_key, channel_key, as the list entry asks`

func (h *Handlers) listIRCPresets(w http.ResponseWriter, r *http.Request) {
	presets, err := h.IRC.Presets(r.Context())
	if err != nil {
		ircError(w, err, "site")
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"presets": presets})
}

func (h *Handlers) setupIRCPreset(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	var in IRCPresetInput
	if !webserver.Decode(w, r, &in, ircPresetHelp) {
		return
	}
	rule, err := h.IRC.SetupPreset(r.Context(), r.PathValue("id"), in, actorOf(r))
	if err != nil {
		ircError(w, err, "rule")
		return
	}
	webserver.WriteJSON(w, http.StatusCreated, rule)
}
