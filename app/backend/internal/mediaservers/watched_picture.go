package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

const (
	// picturesKeep is how long a server's list of account pictures is used
	// again, so a page of people is one question; picturesRetry is how long
	// a server that did not answer is left alone.
	picturesKeep  = 10 * time.Minute
	picturesRetry = time.Minute
	maxPicture    = 2 << 20
)

// accountPictures is where one server keeps its accounts' pictures, by
// account id. The lock is held while the list is read: people shown together
// share one read.
type accountPictures struct {
	mu     sync.Mutex
	edited time.Time // the server's settings it was read with
	until  time.Time
	of     map[string]string
}

// hasPictures says whether a kind of server keeps pictures of its accounts.
func hasPictures(kind string) bool {
	return kind == "plex" || kind == "jellyfin" || kind == "emby"
}

// serverPicture is where HolyArrs shows an account's own picture. Whether
// there is one is only known once it is asked for.
func serverPicture(server int64, account string) *string {
	u := "/api/v1/library/stats/watched/" + strconv.FormatInt(server, 10) + "/" + url.PathEscape(account) + "/picture"
	return &u
}

// pictureOf is where the server keeps one account's picture: a web address
// for Plex, a path on the server for Jellyfin and Emby, "" for none.
func (l *Linker) pictureOf(ctx context.Context, m domain.MediaServer, account string) string {
	kept, _ := l.pictures.LoadOrStore(m.ID, &accountPictures{})
	p := kept.(*accountPictures)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.edited.Equal(m.UpdatedAt) && time.Now().Before(p.until) {
		return p.of[account]
	}
	ask, cancel := context.WithTimeout(ctx, playbackTimeout)
	defer cancel()
	of, err := l.readPictures(ask, m)
	if ctx.Err() != nil { // the page was closed: that says nothing about the server
		return ""
	}
	p.edited, p.of, p.until = m.UpdatedAt, of, time.Now().Add(picturesKeep)
	if err != nil {
		p.until = time.Now().Add(picturesRetry)
	}
	return of[account]
}

// noPicture leaves out an account whose picture could not be read, until the
// list is read again: one that fails is not waited for on every visit.
func (l *Linker) noPicture(server int64, account string) {
	if kept, ok := l.pictures.Load(server); ok {
		p := kept.(*accountPictures)
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.of, account)
	}
}

// readPictures lists the accounts of one server that have a picture.
func (l *Linker) readPictures(ctx context.Context, m domain.MediaServer) (map[string]string, error) {
	out := map[string]string{}
	if m.Kind == "plex" {
		b, err := l.do(ctx, m, http.MethodGet, "/accounts", nil) // External API path
		if err != nil {
			return nil, err
		}
		var ac struct {
			Accounts []struct {
				ID    string `xml:"id,attr"`
				Thumb string `xml:"thumb,attr"`
			} `xml:"Account"`
		}
		if err := outbound.UnmarshalXML(b, &ac); err != nil {
			return nil, errors.New("the server's answer was not a Plex account list")
		}
		for _, a := range ac.Accounts {
			if a.Thumb != "" {
				out[a.ID] = a.Thumb
			}
		}
		return out, nil
	}
	b, err := l.do(ctx, m, http.MethodGet, "/Users", nil)
	if err != nil {
		return nil, err
	}
	var us []struct {
		ID  string `json:"Id"`
		Tag string `json:"PrimaryImageTag"`
	}
	if err := json.Unmarshal(b, &us); err != nil {
		return nil, errors.New("the server's answer was not a user list")
	}
	for _, u := range us {
		if u.Tag != "" {
			out[u.ID] = "/Users/" + url.PathEscape(u.ID) + "/Images/Primary?tag=" + url.QueryEscape(u.Tag) // External API path
		}
	}
	return out, nil
}

// plexPictureClient reads the picture address a Plex server names: plex.tv,
// which sends it on (assets.plex.tv, or where the person's picture came from),
// so any public https address is followed and never the local network.
var plexPictureClient = &http.Client{
	Transport: &http.Transport{DialContext: outbound.PolicyDialer(outbound.PublicOnly).DialContext, IdleConnTimeout: time.Minute},
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 3 {
			return errors.New("the picture moved somewhere HolyArrs does not follow")
		}
		return nil
	},
}

// plexPicture reads one account's picture. The server's token is not sent.
func plexPicture(ctx context.Context, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return nil, errors.New("not a picture address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := plexPictureClient.Do(req)
	if err != nil {
		return nil, withoutAddress(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("no picture")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPicture+1))
	if err == nil && len(b) > maxPicture {
		err = errors.New("the picture is too big")
	}
	return b, err
}

// watchedPicture serves the picture an account has on its media server, for
// the people who may see who watched what. Only an account in that list has
// one, and the browser never names an address.
func (h *Handlers) watchedPicture(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("server"), 10, 64)
	if err != nil || h.Linker == nil {
		http.NotFound(w, r)
		return
	}
	account := r.PathValue("account")
	name, err := accountName(r.Context(), h.Store.Read(), watchAccount{server: id, key: account})
	if err != nil || name == "" {
		http.NotFound(w, r)
		return
	}
	m, err := getServer(r.Context(), h.Store.Read(), id)
	if err != nil || !m.Enabled || !hasPictures(m.Kind) {
		http.NotFound(w, r)
		return
	}
	at := h.Linker.pictureOf(r.Context(), m, account)
	if at == "" {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), playbackTimeout)
	defer cancel()
	var pic []byte
	if m.Kind == "plex" {
		pic, err = plexPicture(ctx, at)
	} else {
		err = h.Linker.doStream(ctx, m, http.MethodGet, at+"&maxWidth=256&maxHeight=256&quality=90", nil, maxPicture, func(body io.Reader) error {
			var err error
			pic, err = io.ReadAll(body)
			return err
		})
	}
	if err != nil {
		if r.Context().Err() == nil { // not just a closed page
			h.Linker.noPicture(id, account)
		}
		http.NotFound(w, r)
		return
	}
	writePicture(w, r, pic, "private, max-age=3600")
}

// writePicture answers with a picture a media server sent, or 404 when it is
// anything else.
func writePicture(w http.ResponseWriter, r *http.Request, pic []byte, cache string) {
	kind := http.DetectContentType(pic)
	switch kind {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(pic)
}
