package sources

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// TopicSites is the live event for open pages: the sites, or how they
// answered their last check, changed.
const TopicSites = "source_sites"

// listSites lists the built-in sites a Source can read directly. It answers
// at once with the list and the check results in use and looks for newer ones
// in the background; open pages hear "source_sites" when some came. With ?refresh=1, which Refresh
// sends, it looks first and answers with what came.
func (h *Handlers) listSites(w http.ResponseWriter, r *http.Request) {
	if h.Cards != nil {
		if r.URL.Query().Get("refresh") != "1" {
			h.Cards.Opened(r.Context())
		} else if !h.refreshSites(w, r) {
			return
		}
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"sites": Sites(), "facts": siteFacts(), "status": siteStatuses(r.Context(), h.sitesChanged)})
}

// refreshSites looks for a newer list now; false means it wrote the error.
func (h *Handlers) refreshSites(w http.ResponseWriter, r *http.Request) bool {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	err := h.Cards.Refresh(ctx)
	switch {
	case err == nil:
		return true
	case errors.Is(err, outbound.ErrOffline):
		webserver.Fail(w, http.StatusConflict, "Offline mode is on")
	case len(cards.Current()) == 0:
		webserver.Fail(w, http.StatusBadGateway, "couldn't get the list of sites; check that HolyArrs can reach the internet")
	default:
		webserver.Fail(w, http.StatusBadGateway, "couldn't get the newest list of sites; the sites you see still work")
	}
	return false
}

func (h *Handlers) sitesChanged() {
	if h.Live != nil {
		h.Live.Publish(TopicSites, map[string]any{})
	}
}
