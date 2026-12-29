package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards/readers"
)

// A site that gives no key and no lasting cookie is signed in to with a user
// name and a password. HolyArrs fills in the site's own form, keeps the
// cookies the site answers with as the session, and signs in again by itself
// once the site drops it. A picture check or a two-step code is for the
// person: HolyArrs shows the picture and never reads it.

// siteLogin is what a Source signs in with.
type siteLogin struct {
	source             int64
	address            string // as saved
	user, pass, second string
	// passMark and secondMark tell whether the saved secrets are still these.
	passMark, secondMark [32]byte
	hasSecond            bool
	vault                *secrets.Vault // nil keeps no session
	// byHand is a person's own Test: they can answer a picture check, and it
	// goes ahead after a sign-in that failed.
	byHand bool
}

// sessionFresh is how long a session that just worked is trusted for a file.
const sessionFresh = 10 * time.Minute

// signInAgain is the least time between two automatic sign-ins. A session
// refused sooner means the site doesn't keep it, so more tries won't help.
const signInAgain = 5 * time.Minute

// errSignInChanged is a sign-in whose Source was saved anew or removed.
var errSignInChanged = &Error{Kind: KindLoginRefused, Msg: "the sign-in was changed meanwhile; press Test again"}

// otherCheck matches the checks that only run in a browser on the site's own
// page, so HolyArrs cannot show them.
var otherCheck = regexp.MustCompile(`(?i)class\s*=\s*["'][^"']*\b(g-recaptcha|h-captcha|cf-turnstile)\b`)

// passwordLogin says whether src signs in with a password: its card takes one
// and it was saved with one. A Source saved with a cookie before its card
// took passwords keeps its cookie.
func passwordLogin(src domain.Source) bool {
	card := siteCard(src.Extra[extraSiteKind])
	return src.Format == "site" && card != nil && card.SignIn.Type == "password" && src.Extra[extraSiteLogin] == "password"
}

// hide lists what may never show in a message.
func (l *siteLogin) hide() []string {
	if l == nil {
		return nil
	}
	out := asShown(l.pass, l.second)
	if len(l.user) >= 4 {
		out = append(out, asShown(l.user)...)
	}
	return out
}

// asShown is each value as it is and as a web page shows it, with its spaces
// run together.
func asShown(values ...string) (out []string) {
	for _, v := range values {
		out = append(out, v)
		if w := strings.Join(strings.Fields(v), " "); w != v {
			out = append(out, w)
		}
	}
	return out
}

// cookieValues are the values in a Cookie line long enough to be a secret.
func cookieValues(cookie string) (out []string) {
	for _, part := range strings.Split(cookie, "; ") {
		// A short one without a digit is a setting such as a language, not a session.
		if _, v, _ := strings.Cut(part, "="); len(v) >= 20 || len(v) >= 8 && strings.ContainsAny(v, "0123456789") {
			out = append(out, v)
		}
	}
	return out
}

// linkWithoutSession takes the session out of a link's path and query. The
// link works without it: HolyArrs fetches the file with the session it has then.
func linkWithoutSession(link, cookie string) string {
	u, err := url.Parse(link)
	if err != nil || u.Host == "" {
		return link
	}
	i := strings.Index(link, u.Host) + len(u.Host)
	return link[:i] + withoutSession(link[i:], cookie)
}

// withoutSession takes the session out of a text.
func withoutSession(s, cookie string) string {
	for _, v := range cookieValues(cookie) {
		s = strings.ReplaceAll(strings.ReplaceAll(s, v, ""), url.QueryEscape(v), "")
	}
	return s
}

// signInAsk is a sign-in that waits for the person: a picture to read, a
// two-step code, or both. It goes on with the page it began on, since the
// picture only counts for that visit.
type signInAsk struct {
	why     *Error
	client  *Client
	card    *cards.Card
	login   *siteLogin // as it was when the page was opened
	jar     http.CookieJar
	form    *readers.Form
	page    string
	Picture []byte
	Code    bool
	source  int64
	until   time.Time
}

func (a *signInAsk) Error() string { return a.why.Error() }
func (a *signInAsk) Unwrap() error { return a.why }

// sessionAsk is cardAsk with a session, which stays out of what it gives back.
func (c *Client) sessionAsk(ctx context.Context, card *cards.Card, base string, q Query, cookie string) ([]Item, error) {
	items, err := c.cardAsk(ctx, card, base, q, cookie)
	for i := range items {
		it := &items[i]
		it.Link, it.InfoURL, it.GUID = linkWithoutSession(it.Link, cookie), linkWithoutSession(it.InfoURL, cookie), linkWithoutSession(it.GUID, cookie)
	}
	if se := (*Error)(nil); errors.As(err, &se) {
		clean := *se
		clean.Msg = withoutSession(se.Msg, cookie)
		return items, &clean
	}
	return items, err
}

// passwordSearch asks the site with the saved session, and signs in once when
// there is none or the site no longer takes it.
func (c *Client) passwordSearch(ctx context.Context, card *cards.Card, base string, q Query) ([]Item, error) {
	l := c.cfg.Login
	if l.user == "" || l.pass == "" {
		missing, _ := cardSignIn(card, false)
		return nil, &Error{Kind: KindLoginRefused, Msg: missing}
	}
	state := signInStateOf(l.source)
	cookie, _, _, err := l.session(ctx)
	if err != nil {
		return nil, err
	}
	if cookie != "" {
		items, err := c.sessionAsk(ctx, card, base, q, cookie)
		if !loginRefused(err) {
			if err == nil {
				state.mark(false)
			}
			return items, err
		}
	}
	if cookie, err = c.signIn(ctx, card, base, cookie); err != nil {
		return nil, err
	}
	if card.Uses == siteAvistaz {
		// Its sign-in is a call to the same API, so the site's gap counts here too.
		if err := c.wait(ctx); err != nil {
			return nil, err
		}
	}
	items, err := c.sessionAsk(ctx, card, base, q, cookie)
	switch {
	case loginRefused(err):
		l.stop(ctx)
		if why := c.siteWords(withoutSession(siteReason(err), cookie)); why != "" {
			return nil, &Error{Kind: KindLoginRefused, Msg: card.Name + " refused the sign-in: " + why}
		}
		return nil, &Error{Kind: KindLoginRefused, Msg: card.Name + " signed HolyArrs in but still asks to sign in"}
	case err == nil:
		state.mark(false)
	}
	return items, err
}

func loginRefused(err error) bool {
	var se *Error
	return errors.As(err, &se) && se.Kind == KindLoginRefused
}

// signIn gives a new session in place of old, the one the site refused. One
// caller signs in at a time; the others get the session it made.
func (c *Client) signIn(ctx context.Context, card *cards.Card, base, old string) (string, error) {
	l := c.cfg.Login
	state := signInStateOf(l.source)
	select {
	case state.turn <- struct{}{}:
		defer func() { <-state.turn }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	now, stopped, code, err := l.session(ctx)
	if err != nil {
		return "", err
	}
	if now != "" && now != old {
		return now, nil
	}
	if !l.byHand {
		again := &Error{Kind: KindLoginRefused, Msg: card.Name + " needs you to sign in again: press Test"}
		if stopped {
			return "", again
		}
		if since, _ := state.ages(); code || since < signInAgain {
			l.stop(ctx)
			return "", again
		}
	}
	if card.Uses == siteAvistaz {
		if old != "" {
			if err := c.wait(ctx); err != nil {
				return "", err
			}
		}
		return c.avistazSignIn(ctx, card, base)
	}
	ask, err := c.openSignIn(ctx, card, base)
	if err != nil {
		if loginRefused(err) || isKind(err, KindBroken) {
			l.stop(ctx)
		}
		return "", err
	}
	if len(ask.Picture) > 0 || l.byHand && ask.Code {
		l.stop(ctx) // no search tries until the person is through
		return "", ask
	}
	return ask.send(ctx, "", "")
}

func isKind(err error, kind string) bool {
	var se *Error
	return errors.As(err, &se) && se.Kind == kind
}

// lastAnswer keeps the header and address of the newest answer, which a
// sign-in page needs for its text encoding and its relative links.
type lastAnswer struct {
	next   http.RoundTripper
	header http.Header
	at     *url.URL
}

func (t *lastAnswer) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err == nil {
		t.header, t.at = resp.Header, req.URL
	}
	return resp, err
}

// visitor is a Client with cookies of its own for one sign-in, under the
// Source's network rules.
func (c *Client) visitor(jar http.CookieJar) *Client {
	h := *c.http
	h.Jar = jar
	next := h.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	h.Transport = &lastAnswer{next: next}
	cfg := c.cfg
	// The pages of one sign-in keep the site's gap, but a long one would end the visit.
	cfg.GapMS, cfg.PerWindow = min(cfg.GapMS, 2000), 0
	return &Client{cfg: cfg, http: &h}
}

// visit opens a page. The header it sends also keeps the page from going to a
// bot-check solver, whose browser would not share these cookies.
func (c *Client) visit(ctx context.Context, method, address, referer, body string) ([]byte, *readers.Page, error) {
	head := http.Header{"Accept": {"text/html,application/xhtml+xml,*/*;q=0.8"}}
	if referer != "" {
		head.Set("Referer", referer)
	}
	var payload []byte
	if method == http.MethodPost {
		payload = []byte(body)
		head.Set("Content-Type", "application/x-www-form-urlencoded")
		if u, err := url.Parse(address); err == nil {
			head.Set("Origin", u.Scheme+"://"+u.Host)
		}
	}
	if err := c.wait(ctx); err != nil {
		return nil, nil, err
	}
	raw, err := c.send(ctx, method, address, payload, head)
	if err != nil {
		return nil, nil, err
	}
	last := c.http.Transport.(*lastAnswer)
	page, err := readers.ParsePage(raw, last.header.Get("Content-Type"), last.at)
	if err != nil {
		return nil, nil, &Error{Kind: KindBroken, Msg: "the sign-in page can't be read"}
	}
	return raw, page, nil
}

// openSignIn opens the site's sign-in page and fills in the form.
func (c *Client) openSignIn(ctx context.Context, card *cards.Card, base string) (*signInAsk, error) {
	s, l := card.SignIn.Login, c.cfg.Login
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	v := c.visitor(jar)
	raw, page, err := v.visit(ctx, http.MethodGet, base+s.Path, "", "")
	if err != nil {
		return nil, err
	}
	form, err := page.Form(s.Form, s.Password)
	if err != nil && s.Submit == "" {
		if otherCheck.Match(raw) {
			return nil, otherCheckError(card)
		}
		return nil, &Error{Kind: KindBroken, Msg: card.Name + " shows no sign-in form HolyArrs knows"}
	}
	if s.Submit != "" {
		form.Action = base + s.Submit
	}
	// The password goes to the Source's own site only, whatever the page says.
	if !sameOrigin(form.Action, base) {
		return nil, &Error{Kind: KindBroken, Msg: card.Name + "'s sign-in form leads to another site"}
	}
	for k, val := range s.Fields {
		form.Set(k, val)
	}
	form.Set(s.User, l.user)
	form.Set(s.Password, l.pass)
	if s.Second != "" {
		form.Set(s.Second, l.second)
	}
	ask := &signInAsk{why: &Error{Kind: KindLoginRefused, Msg: card.Name + " needs you to finish signing in: press Test"},
		client: v, card: card, login: l, jar: jar, form: form, page: base + s.Path, Code: s.Code != "", source: l.source}
	if s.Picture != "" && page.Has(s.Picture) {
		if ask.Picture, err = v.picture(ctx, page.Source(s.Picture), base, ask.page); err != nil {
			return nil, err
		}
		return ask, nil
	}
	if otherCheck.Match(raw) {
		return nil, otherCheckError(card)
	}
	return ask, nil
}

func otherCheckError(card *cards.Card) *Error {
	return &Error{Kind: KindLoginRefused, Msg: card.Name + " shows a check that only works in a browser; sign in with the browser cookie instead"}
}

func sameOrigin(a, b string) bool {
	x, err := url.Parse(a)
	y, err2 := url.Parse(b)
	return err == nil && err2 == nil && x.Scheme == y.Scheme && strings.EqualFold(x.Host, y.Host)
}

// pictureTypes are the pictures a page may show; no SVG, which can hold a program.
var pictureTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp"}

// picture gets the picture check on the same visit, so the answer fits it.
func (c *Client) picture(ctx context.Context, address, base, referer string) ([]byte, error) {
	bad := &Error{Kind: KindBroken, Msg: "the site's picture check can't be read"}
	if !sameOrigin(address, base) {
		return nil, bad
	}
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	raw, err := c.send(ctx, http.MethodGet, address, nil, http.Header{"Accept": {"image/*"}, "Referer": {referer}})
	if err != nil {
		return nil, err
	}
	if len(raw) > 1<<20 || pictureType(raw) == "" {
		return nil, bad
	}
	return raw, nil
}

func pictureType(raw []byte) string {
	kind := http.DetectContentType(raw)
	for _, k := range pictureTypes {
		if kind == k {
			return k
		}
	}
	return ""
}

// send submits the form, with what the person answered, and keeps the session
// the site gives. A form filled in before the sign-in was changed isn't sent.
func (a *signInAsk) send(ctx context.Context, answer, code string) (string, error) {
	s, c, l := a.card.SignIn.Login, a.client, a.login
	if err := l.check(ctx); err != nil {
		return "", err
	}
	if len(a.Picture) > 0 {
		a.form.Set(s.PictureField, answer)
	}
	if s.Code != "" {
		a.form.Set(s.Code, code)
	}
	_, page, err := c.visit(ctx, http.MethodPost, a.form.Action, a.page, a.form.Encode())
	if err != nil {
		return "", a.failed(ctx, err)
	}
	in := page.Has(s.SignedIn)
	if !in && s.Check != "" {
		_, check, err := c.visit(ctx, http.MethodGet, c.cfg.siteBase()+s.Check, a.form.Action, "")
		if err != nil && !loginRefused(err) {
			return "", a.failed(ctx, err)
		}
		in = err == nil && check.Has(s.SignedIn)
	}
	if !in {
		l.stop(ctx)
		msg := a.card.Name + " did not take the user name and password"
		if s.Error != "" {
			// The site's own words could repeat what it was sent, and run long.
			if said := []rune(c.scrub(page.Text(s.Error))); len(said) > 0 {
				msg = a.card.Name + " refused the sign-in: " + string(said[:min(len(said), 200)])
			}
		}
		return "", &Error{Kind: KindLoginRefused, Msg: msg}
	}
	cookie := a.cookies(c.cfg.siteBase() + a.card.Search.Path)
	if cookie == "" {
		l.stop(ctx)
		return "", &Error{Kind: KindBroken, Msg: a.card.Name + " gave no session after the sign-in"}
	}
	if err := l.keep(ctx, cookie, code != ""); err != nil {
		return "", err
	}
	signInStateOf(l.source).mark(true)
	return cookie, nil
}

// failed is what went wrong once the password was sent. Unless the site was
// only down or busy, HolyArrs doesn't send it again by itself: the site can
// count any other answer as a wrong password.
func (a *signInAsk) failed(ctx context.Context, err error) error {
	if ctx.Err() != nil || isKind(err, KindRateLimited) || isKind(err, KindDown) && !errors.Is(err, errRedirectAway) && !errors.Is(err, errRedirectLoop) {
		return err
	}
	a.login.stop(ctx)
	if loginRefused(err) {
		return &Error{Kind: KindLoginRefused, Msg: a.card.Name + " refused the sign-in"}
	}
	return err
}

// cookies is the Cookie line a browser would send to address now.
func (a *signInAsk) cookies(address string) string {
	address, _, _ = strings.Cut(address, "?")
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	var parts []string
	for _, k := range a.jar.Cookies(u) {
		parts = append(parts, k.Name+"="+k.Value)
	}
	return strings.Join(parts, "; ")
}

func (cfg Config) siteBase() string { return strings.TrimRight(cfg.URL, "/") }

// passwordFileHeader is the session a password site needs for its files. One
// that didn't just work is tried on the newest list first, which signs in
// again when the site dropped it: a Release can wait for days before its grab.
func passwordFileHeader(ctx context.Context, card *cards.Card, src domain.Source, sec SecretReader) (http.Header, error) {
	cfg, err := ConfigFor(ctx, src, sec)
	if err != nil || cfg.Login == nil {
		return nil, err
	}
	if _, worked := signInStateOf(src.ID).ages(); worked > sessionFresh && card.Latest != nil {
		if _, err := New(cfg).passwordSearch(ctx, card, cfg.siteBase(), Query{feed: true}); loginRefused(err) {
			return nil, err
		}
	}
	cookie, _, _, err := cfg.Login.session(ctx)
	if err != nil || cookie == "" {
		return nil, err
	}
	return http.Header{"Cookie": {cookie}}, nil
}

// signInWords are the words for a sign-in with a password, for the person.
func signInWords(card *cards.Card) (missing, refused string) {
	return card.Name + " needs your user name and password", card.Name + " asks to sign in again"
}
