package sources

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// SourceView is a Source as the API shows it: the key, a passkey in the
// address path and the proxy password are masked, never sent.
type SourceView struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Format   string `json:"format"`
	// Site is the built-in site a site-format Source reads.
	Site string `json:"site,omitempty"`
	// SiteUser is the person's user id on that site, when it asks for one beside the key.
	SiteUser string `json:"site_user,omitempty"`
	// NamedSite is the site from the list this Source was added as, when it is read as an ordinary feed or tracker.
	NamedSite string `json:"named_site,omitempty"`
	// SiteLogin is "cookie" when the Source signs in with a browser cookie, "password" with a password.
	SiteLogin string `json:"site_login,omitempty"`
	// SiteAgent is the browser user agent sent with that cookie.
	SiteAgent string `json:"site_agent,omitempty"`
	// SiteSecret is masked when a second secret beside the password is saved.
	SiteSecret string              `json:"site_secret,omitempty"`
	URL        string              `json:"url"`
	APIKey     string              `json:"api_key"`
	UseFor     domain.SourceUse    `json:"use_for"`
	Kinds      []string            `json:"kinds"`
	Categories map[string][]int    `json:"categories"`
	MinSeeders *int                `json:"min_seeders"`
	Limits     domain.SourceLimits `json:"limits"`
	Priority   int                 `json:"priority"`
	// State is the stored state (enabled, paused, disabled); Health says
	// it in plain words (working, unreachable, auth_failed, disabled).
	State  string `json:"state"`
	Health Health `json:"health"`
	// AllowLocal says the Source may reach the local network.
	AllowLocal      bool     `json:"allow_local_network"`
	Proxy           string   `json:"proxy"`
	ProxyPassword   string   `json:"proxy_password"`
	ProxyAllowLocal bool     `json:"proxy_allow_local_network"`
	Summary         Summary  `json:"summary"`
	Tags            []string `json:"tags"`
	OnlyIfEmpty     bool     `json:"only_if_empty"`
	// MultiLanguages are what MULTi means on this Source.
	MultiLanguages []string `json:"multi_languages"`
	// NoLanguageLanguages are the audio languages a release here carries when its name shows none.
	NoLanguageLanguages []string `json:"no_language_languages"`
	// DownloaderID is the one Downloader this Source's grabs go to; 0 is any.
	DownloaderID int64 `json:"downloader_id"`
	// Via names the app that made this Source: "jackett" for a Jackett
	// bridge site, "prowlarr" for one Prowlarr's app sync wrote; empty when
	// it was added here.
	Via string `json:"via,omitempty"`
}

// viaOf says which app made x (see SourceView.Via). "old_app" is the mark
// the old-app indexer routes leave on a Source Prowlarr wrote.
func viaOf(x domain.Source) string {
	switch {
	case x.Extra[extraBridge] != "":
		return "jackett"
	case x.Extra["old_app"] != "":
		return "prowlarr"
	}
	return ""
}

// SourceViewOf is x as the API shows it, with its summary.
func SourceViewOf(x domain.Source, sum Summary) SourceView {
	v := SourceView{ID: x.ID, Name: x.Name, Protocol: x.Protocol, Format: x.Format, Site: x.Extra[extraSiteKind], NamedSite: x.Extra[extraNamedSite], SiteUser: x.Extra[extraSiteUser], SiteLogin: x.Extra[extraSiteLogin], SiteAgent: x.Extra[extraSiteAgent], URL: MaskURL(siteAddress(x)), UseFor: x.UseFor, OnlyIfEmpty: onlyIfEmpty(x), Kinds: x.Kinds,
		Categories: x.Categories, MinSeeders: x.MinSeeders, Limits: x.Limits, Priority: x.Priority, State: x.State, Health: HealthOf(x),
		AllowLocal: x.AllowLocal, Proxy: x.ProxyURL, ProxyAllowLocal: x.ProxyAllowLocal, Summary: sum, Tags: x.Tags, MultiLanguages: x.MultiLanguages, NoLanguageLanguages: x.NoLanguageLanguages, Via: viaOf(x)}
	if card := siteCard(v.Site); v.SiteLogin == "" && card != nil && card.SignIn.Type == "password" {
		v.SiteLogin = "cookie" // added while its site took only that
	}
	if v.NoLanguageLanguages == nil {
		v.NoLanguageLanguages = []string{}
	}
	if v.MultiLanguages == nil {
		v.MultiLanguages = []string{}
	}
	if v.Tags == nil {
		v.Tags = []string{}
	}
	if x.DownloaderID != nil {
		v.DownloaderID = *x.DownloaderID
	}
	if v.Kinds == nil {
		v.Kinds = []string{}
	}
	if x.SecretRef != nil {
		v.APIKey = secrets.Masked
	}
	if x.SiteSecretRef != nil {
		v.SiteSecret = secrets.Masked
	}
	if x.ProxySecretRef != nil {
		v.ProxyPassword = secrets.Masked
	}
	return v
}

func (h *Handlers) listSources(w http.ResponseWriter, r *http.Request) {
	srcs, err := database.Select[domain.Source](r.Context(), h.Store.Read(), "sources", "1=1 ORDER BY priority, name")
	if err != nil {
		webserver.Internal(w, "sources", err)
		return
	}
	sums, err := h.search().Summarise(r.Context(), time.Now())
	if err != nil {
		webserver.Internal(w, "sources", err)
		return
	}
	out := []SourceView{}
	for _, x := range srcs {
		out = append(out, SourceViewOf(x, sums[x.ID]))
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"sources": out})
}

const sourceHelp = `send name, format (torznab, newznab, rss or site; a site Source also sends site: an id from GET /api/v1/sources/sites; for unit3d, any UNIT3D tracker, url is its address and api_key your API token there), url, and if needed api_key (for a site that asks for a user id, site_user is that id; for a site that signs in with a cookie, api_key is the browser cookie with an optional site_agent; for a site with sign_in password, site_user is your user name and api_key your password, with site_secret when the site asks one more), protocol, use_for {feed, auto_search, hand_search}, only_if_empty (ask it only when the other Sources find nothing), kinds, categories, min_seeders, limits, priority (1 to 50), allow_local_network, proxy, proxy_password, proxy_allow_local_network, multi_languages (language codes a MULTi release carries here), no_language_languages (language codes a release here carries when its name shows none)`

// readSource reads a Source body; the masked placeholder keeps the stored secret.
func readSource(w http.ResponseWriter, r *http.Request) (Input, bool) {
	var in Input
	if !webserver.Decode(w, r, &in, sourceHelp) {
		return in, false
	}
	if in.APIKey == secrets.Masked {
		in.APIKey = ""
	}
	if in.SiteSecret == secrets.Masked {
		in.SiteSecret = ""
	}
	if in.ProxyPassword == secrets.Masked {
		in.ProxyPassword = ""
	}
	return in, true
}

func sourceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNameUsed), errors.Is(err, ErrKeyAgain), errors.Is(err, ErrLoginAgain), errors.Is(err, ErrKeyAgainProxy), errors.Is(err, ErrProxyAgain),
		errors.Is(err, ErrPathKey), errors.Is(err, ErrPathKeyNone), errors.Is(err, ErrPathKeyRSS):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrNoVault), errors.Is(err, ErrNoList):
		webserver.Fail(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, database.ErrNotFound):
		webserver.Fail(w, http.StatusNotFound, "no such Source")
	case errors.Is(err, ErrName), errors.Is(err, ErrFormat), errors.Is(err, ErrSite), errors.Is(err, ErrProtocol), errors.Is(err, ErrURL),
		errors.Is(err, ErrPriority), errors.Is(err, ErrLimits), errors.Is(err, ErrLanguages), errors.Is(err, ErrKinds), errors.Is(err, ErrUse),
		errors.Is(err, ErrProxy), errors.Is(err, ErrSeeders), errors.Is(err, ErrSeedGoal), errors.Is(err, ErrSiteKey), errors.Is(err, ErrFeedKey), errors.Is(err, ErrSiteUser), errors.Is(err, ErrSiteName), errors.Is(err, ErrPasswordPlain), errors.Is(err, ErrSiteLogin), errors.Is(err, ErrNotKey):
		webserver.Fail(w, http.StatusBadRequest, err.Error())
	default:
		webserver.Internal(w, "sources", err)
	}
}

func sourceID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		webserver.Fail(w, http.StatusNotFound, "no such Source")
		return 0, false
	}
	return id, true
}

// PublishSource tells open screens that a Source changed.
func (h *Handlers) PublishSource(x domain.Source) {
	if h.Live != nil {
		h.Live.Publish("source", map[string]any{"id": x.ID, "health": HealthOf(x)})
	}
}

// ircOn says the IRC announce switch is on.
func (h *Handlers) ircOn() bool { return h.IRCOn == nil || h.IRCOn() }

// errIRCOwned is the answer when a Source that an IRC rule owns is changed on its own.
const errIRCOwned = "this Source comes from an IRC rule; change, pause or remove it with its rule in the IRC settings"

// ircOwned answers 409 and returns true for a Source of format irc: its
// rule owns the name, address, state and removal, so the Source routes must
// not change them behind the rule's back. With the IRC switch off the rule's
// page is gone, so offOK lets pause, resume and removal through rather than
// strand the Source.
func ircOwned(w http.ResponseWriter, r *http.Request, h *Handlers, id int64, offOK bool) bool {
	if offOK && !h.ircOn() {
		return false
	}
	var x domain.Source
	if err := database.Get(r.Context(), h.Store.Read(), "sources", id, &x); err != nil || x.Format != "irc" {
		return false
	}
	webserver.Fail(w, http.StatusConflict, errIRCOwned)
	return true
}

func (h *Handlers) addSource(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	in, ok := readSource(w, r)
	if !ok {
		return
	}
	x, err := Add(r.Context(), h.Store, h.Vault, in, actorOf(r))
	if err != nil {
		sourceError(w, err)
		return
	}
	h.PublishSource(x)
	webserver.WriteJSON(w, http.StatusCreated, SourceViewOf(x, Summary{}))
}

func (h *Handlers) editSource(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	id, ok := sourceID(w, r)
	if !ok || ircOwned(w, r, h, id, false) {
		return
	}
	in, ok := readSource(w, r)
	if !ok {
		return
	}
	x, err := Change(r.Context(), h.Store, h.Vault, id, in, actorOf(r))
	if err != nil {
		sourceError(w, err)
		return
	}
	h.PublishSource(x)
	webserver.WriteJSON(w, http.StatusOK, SourceViewOf(x, Summary{}))
}

func (h *Handlers) deleteSource(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	id, ok := sourceID(w, r)
	if !ok || ircOwned(w, r, h, id, true) {
		return
	}
	if err := Remove(r.Context(), h.Store, id); err != nil {
		sourceError(w, err)
		return
	}
	h.search().ForgetSource(id)
	h.handoff.forget(id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) setSourcePaused(w http.ResponseWriter, r *http.Request, paused bool) {
	id, ok := sourceID(w, r)
	if !ok || ircOwned(w, r, h, id, true) {
		return
	}
	x, err := SetPaused(r.Context(), h.Store, id, paused, actorOf(r))
	if err != nil {
		sourceError(w, err)
		return
	}
	h.PublishSource(x)
	webserver.WriteJSON(w, http.StatusOK, SourceViewOf(x, Summary{}))
}

func (h *Handlers) pauseSource(w http.ResponseWriter, r *http.Request) { h.setSourcePaused(w, r, true) }
func (h *Handlers) resumeSource(w http.ResponseWriter, r *http.Request) {
	h.setSourcePaused(w, r, false)
}

// TestSource asks a Source for its caps (or reads its rss feed) and says
// the result in plain words. A working answer ends a back-off pause; a
// failed test leaves the Source as it was. For a site that signs in with a
// password it also signs in, and the body then answers what the site asked.
func (h *Handlers) TestSource(w http.ResponseWriter, r *http.Request) {
	id, ok := sourceID(w, r)
	if !ok || ircOwned(w, r, h, id, false) {
		return
	}
	var in struct {
		SignIn *signInAnswer `json:"sign_in"`
	}
	if !webserver.DecodeOptional(w, r, &in, "send nothing, or sign_in {step, answer, code} with what a site asked for when signing in") {
		return
	}
	var x domain.Source
	if err := database.Get(r.Context(), h.Store.Read(), "sources", id, &x); err != nil {
		sourceError(w, err)
		return
	}
	h.runTestWith(w, r, x, false, actorOf(r), map[string]any{}, in.SignIn)
}

// trySource tries a paused Source now: it ends the wait, runs the same
// check as a test, and on a failure puts the back-off pause back.
func (h *Handlers) trySource(w http.ResponseWriter, r *http.Request) {
	id, ok := sourceID(w, r)
	if !ok || ircOwned(w, r, h, id, false) {
		return
	}
	var x domain.Source
	if err := database.Get(r.Context(), h.Store.Read(), "sources", id, &x); err != nil {
		sourceError(w, err)
		return
	}
	h.runTest(w, r, x, true)
}

// runTest checks a Source and writes the answer. repause puts a failing
// Source back on its back-off pause.
func (h *Handlers) runTest(w http.ResponseWriter, r *http.Request, x domain.Source, repause bool) {
	h.runTestWith(w, r, x, repause, actorOf(r), map[string]any{}, nil)
}

// runTestWith is runTest for a given person, with fields of the caller's own in the
// answer. said is what they answered to a site's sign-in, nil for none.
func (h *Handlers) runTestWith(w http.ResponseWriter, r *http.Request, x domain.Source, repause bool, by domain.Actor, out map[string]any, said *signInAnswer) {
	wasFailing := resting(x)
	if repause && x.State == "paused" {
		y, err := SetPaused(r.Context(), h.Store, x.ID, false, by)
		if err != nil {
			sourceError(w, err)
			return
		}
		x = y
	}
	var sec SecretReader
	if h.Vault != nil {
		sec = h.Vault
	}
	cfg, err := ConfigFor(r.Context(), x, sec)
	if err != nil {
		webserver.Internal(w, "sources", err)
		return
	}
	cfg.Timeout = 20 * time.Second
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	start := time.Now()
	items, err := h.testClient(ctx, cfg, x, said, out)
	took := time.Since(start)
	Record(context.WithoutCancel(r.Context()), h.Store, x.ID, "test", took, err)
	out["ok"], out["ms"] = err == nil, took.Milliseconds()
	if err != nil {
		// Worked out once, outside the database write: it may look at the address.
		dial := probeDialOf(x)
		cause := CauseAt(err, siteAddress(x), dial)
		out["text"], out["cause"] = explainWith(siteAddress(x), err, cause, dial), cause
		if se := (*Error)(nil); loginRefused(err) && errors.As(err, &se) && (cfg.Login != nil || se.Plain) {
			out["text"] = se.Msg
		}
		if repause && x.State == "enabled" && h.search() != nil {
			h.search().TryFailed(context.WithoutCancel(r.Context()), x, err)
			if database.Get(r.Context(), h.Store.Read(), "sources", x.ID, &x) == nil {
				h.PublishSource(x)
			}
		} else if x.State == "enabled" {
			// Keep why it failed, so the Source does not read as working
			// once the page is opened again.
			kind, detail := KindDown, ""
			var se *Error
			if errors.As(err, &se) {
				kind, detail = se.Kind, se.Detail
			}
			if h.Store.Write(r.Context(), func(tx *sql.Tx) error {
				if detail == BlockNoList || detail == BlockSiteGone {
					return nil
				}
				if err := markTestFailedTx(tx, r.Context(), x.ID, kind, detail); err != nil {
					return err
				}
				return setCauseTx(tx, r.Context(), x.ID, string(cause))
			}) == nil &&
				database.Get(r.Context(), h.Store.Read(), "sources", x.ID, &x) == nil {
				h.PublishSource(x)
			}
		}
	} else {
		if x.Extra[extraTestFailed] != "" {
			if err := h.Store.Write(r.Context(), func(tx *sql.Tx) error { return recoverSourceTx(tx, r.Context(), x.ID) }); err != nil {
				sourceError(w, err)
				return
			}
			if err := database.Get(r.Context(), h.Store.Read(), "sources", x.ID, &x); err != nil {
				sourceError(w, err)
				return
			}
		}
		out["text"] = "The Source answered."
		if x.Format == "rss" {
			out["text"] = "The feed answered with " + strconv.Itoa(items) + " Releases."
		}
		out["items"] = items
		if x.State == "paused" {
			if y, err := SetPaused(r.Context(), h.Store, x.ID, false, by); err == nil {
				x = y
			}
		}
		if wasFailing && HealthOf(x).State == StateWorking {
			if h.Search != nil {
				if search := h.search(); search != nil && search.OnRecovered != nil {
					search.OnRecovered(r.Context())
				}
			}
			h.PublishSource(x)
		}
	}
	out["health"] = HealthOf(x)
	webserver.WriteJSON(w, http.StatusOK, out)
}

func (h *Handlers) sourceStats(w http.ResponseWriter, r *http.Request) {
	id, ok := sourceID(w, r)
	if !ok {
		return
	}
	var x domain.Source
	if err := database.Get(r.Context(), h.Store.Read(), "sources", id, &x); err != nil {
		sourceError(w, err)
		return
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days < 1 || days > 90 {
		days = 14
	}
	st, err := h.search().StatsFor(r.Context(), id, days, time.Now())
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		webserver.Internal(w, "sources", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"source": SourceViewOf(x, st.Summary), "days": st.Days, "recent": st.Recent})
}
