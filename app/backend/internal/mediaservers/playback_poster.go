package mediaservers

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// playbackPoster serves only a recorded poster, using the saved owner
// credential server-side. The browser never supplies an upstream path.
func (h *Handlers) playbackPoster(w http.ResponseWriter, r *http.Request) {
	m, ok := h.playbackServerViewed(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("play"), 10, 64)
	if err != nil || id < 1 || h.Linker == nil {
		http.NotFound(w, r)
		return
	}
	path, err := playbackThumb(r.Context(), h.Store.Read(), m.ID, id)
	thumb := plexThumbPath
	if m.Kind != "plex" {
		thumb = jellyThumbPath
	}
	if err != nil || !thumb.MatchString(path) {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), playbackTimeout)
	defer cancel()
	// An original can be several megabytes. Ask the server for a card-sized
	// image before applying the response limit.
	address := path + "?maxWidth=360&maxHeight=540" // External API path
	if m.Kind == "plex" {
		address = "/photo/:/transcode?" + url.Values{"url": {path}, "width": {"360"}, "height": {"540"}}.Encode()
	}
	var art []byte
	err = h.Linker.doStream(ctx, m, http.MethodGet, address, nil, 2<<20, func(body io.Reader) error {
		var err error
		art, err = io.ReadAll(body)
		return err
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	writePicture(w, r, art, "private, max-age=300")
}
