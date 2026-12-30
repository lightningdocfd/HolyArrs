package requests

import (
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// readMessages marks the person's messages read: the ones named, or all of
// them when the call names none (no body or no ids).
func (h *AskHandlers) readMessages(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs *[]int64 `json:"ids"`
	}
	if !webserver.DecodeOptional(w, r, &in, `send {"ids": [1, 2]}, or nothing for every message`) {
		return
	}
	var err error
	if in.IDs == nil {
		err = MarkRead(r.Context(), h.Store, h.Person(r).UserID)
	} else {
		err = MarkTheseRead(r.Context(), h.Store, h.Person(r).UserID, *in.IDs)
	}
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
