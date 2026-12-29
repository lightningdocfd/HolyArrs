package sources

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// Errors for a password sign-in that cannot be saved, shown as they are.
var (
	ErrSiteName      = errors.New("type a user name of up to 200 characters, on one line")
	ErrPasswordPlain = errors.New("the address must start with https://, so your password is never sent in the open")
	ErrLoginAgain    = errors.New("the way to sign in changed; type the password or the cookie again")
)

// ErrNotKey refuses a whole line where a site wants the bare key.
var ErrNotKey = errors.New("paste only the key itself, not a whole link or cookie")

// takesOther is ErrSiteLogin with the site to choose instead.
type takesOther string

func (e takesOther) Error() string { return string(e) }

func (takesOther) Is(target error) bool { return target == ErrSiteLogin }

// cleanSiteUser checks who the person is on the site: a number, or on a site
// with a password sign-in the user name.
func cleanSiteUser(site Site, raw string) (string, error) {
	user := strings.TrimSpace(raw)
	if site.SignIn == "password" {
		if len(user) > 200 || strings.ContainsAny(user, "\r\n") {
			return "", ErrSiteName
		}
	} else if len(user) > 20 || strings.Trim(user, "0123456789") != "" {
		return "", ErrSiteUser
	}
	return user, nil
}

// fillSite copies what a person sets for their account on a built-in site.
func fillSite(in Input, src *domain.Source, site Site, isNew bool) error {
	if site.ID == "" {
		return nil
	}
	if src.Extra == nil {
		src.Extra = map[string]string{}
	}
	src.Extra[extraSiteKind] = site.ID
	if in.SiteUser != nil {
		user, err := cleanSiteUser(site, *in.SiteUser)
		if err != nil {
			return err
		}
		if user == "" {
			delete(src.Extra, extraSiteUser)
		} else {
			src.Extra[extraSiteUser] = user
		}
	}
	if in.SiteLogin != nil {
		switch strings.TrimSpace(*in.SiteLogin) {
		case "", "passkey", "password":
			// On a key site "cookie" says what the saved secret is, so it
			// stays until a key replaces it (saveSignInTx).
			if site.SignIn != "key" || src.Extra[extraSiteLogin] != "cookie" {
				delete(src.Extra, extraSiteLogin)
			}
			if site.SignIn == "password" {
				src.Extra[extraSiteLogin] = "password"
			}
		case "cookie":
			if site.SignIn != "password" || site.Uses == siteAvistaz {
				if by := cookieTwin(site.ID); by != nil {
					return takesOther(site.Name + " takes no browser cookie: choose the site " + by.Name + " (" + by.ID + ") for that")
				}
				return ErrSiteLogin
			}
			src.Extra[extraSiteLogin] = "cookie"
		default:
			return ErrSiteLogin
		}
	}
	if in.SiteLogin == nil && isNew && site.SignIn == "password" {
		src.Extra[extraSiteLogin] = "password"
	}
	if in.SiteAgent != nil {
		agent := strings.TrimSpace(*in.SiteAgent)
		if len(agent) > 500 || strings.ContainsAny(agent, "\r\n") {
			return ErrSiteLogin
		}
		if agent == "" {
			delete(src.Extra, extraSiteAgent)
		} else {
			src.Extra[extraSiteAgent] = agent
		}
	}
	return nil
}

// signsInWithPassword says whether a Source being saved signs in with a
// password: the choice sent now, else the one it had.
func signsInWithPassword(site Site, in Input, src *domain.Source, isNew bool) bool {
	if site.SignIn != "password" {
		return false
	}
	if in.SiteLogin != nil {
		return strings.TrimSpace(*in.SiteLogin) != "cookie"
	}
	return isNew || src.Extra[extraSiteLogin] == "password"
}

// checkPasswordSource refuses a password with no user name, one that would be
// sent in the open, and a whole line where the bare key goes.
func checkPasswordSource(src *domain.Source, key string) error {
	if card := siteCard(src.Extra[extraSiteKind]); src.Format == "site" && card != nil && wholeLine(card, key) {
		return ErrNotKey
	}
	if !passwordLogin(*src) {
		return nil
	}
	if (key != "" || src.SecretRef != nil) && src.Extra[extraSiteUser] == "" {
		return ErrSiteName
	}
	if !strings.HasPrefix(strings.ToLower(src.URL), "https://") && !src.AllowLocal {
		return ErrPasswordPlain
	}
	return nil
}

// takesPassword says whether src's site can take a password. One whose card
// is gone for now may again later, so a password saved for it stays one.
func takesPassword(src domain.Source) bool {
	card := siteCard(src.Extra[extraSiteKind])
	return src.Format == "site" && (card == nil || card.SignIn.Type == "password")
}

// siteSecret is the second secret to save, kept for a password sign-in only.
func siteSecret(in Input, src domain.Source) string {
	if !passwordLogin(src) {
		return ""
	}
	return in.SiteSecret
}

// secretWay is what a Source's saved secret is: a key, a password or a
// browser cookie; "" when its site has no card to tell.
func secretWay(src domain.Source) string {
	if src.Format != "site" {
		return "key"
	}
	if src.Extra[extraSiteLogin] == "cookie" {
		return "cookie"
	}
	site, _ := SiteByID(src.Extra[extraSiteKind])
	return site.SignIn
}

// otherSecretWay says whether a save moves a Source to another kind of feed or
// site that takes a different secret.
func otherSecretWay(old, src domain.Source) bool {
	return (old.Format != src.Format || old.Extra[extraSiteKind] != src.Extra[extraSiteKind]) && secretWay(old) != secretWay(src)
}

// saveSignInTx saves the second secret, and drops the session when anything it
// was made with changed: the next search or Test signs in anew.
func saveSignInTx(ctx context.Context, tx *sql.Tx, v *secrets.Vault, in Input, old domain.Source, src *domain.Source, key string, by domain.Actor) error {
	if card := siteCard(src.Extra[extraSiteKind]); (key != "" || in.ClearKey) && src.Extra[extraSiteLogin] == "cookie" && (card == nil || card.SignIn.Type == "key") {
		// A new secret was typed, or none is kept. With no card yet the mark
		// goes too: a password site takes one with no mark as a cookie.
		delete(src.Extra, extraSiteLogin)
	}
	if (key != "" || in.ClearKey) && !takesPassword(*src) && src.Extra[extraSiteLogin] == "password" {
		delete(src.Extra, extraSiteLogin) // what is saved now is a key or a cookie
	}
	if signInChanged(in, old, *src, key) {
		delete(src.Extra, extraSignInStop)
		delete(src.Extra, extraSignInCode)
		signInStateOf(src.ID).forget()
		if err := forgetSessionTx(ctx, tx, src.ID); err != nil {
			return err
		}
		if !passwordLogin(*src) || hostOf(src.URL) != hostOf(old.URL) || in.ClearKey {
			if err := dropSecret(tx, &src.SiteSecretRef); err != nil {
				return err
			}
		}
	} else if err := readSignInMarksTx(ctx, tx, src); err != nil {
		return err
	}
	return putSecret(tx, v, &src.SiteSecretRef, "source_site_secret", siteSecret(in, *src), by)
}

// signInChanged says whether a save makes the saved session useless.
func signInChanged(in Input, old, now domain.Source, key string) bool {
	return key != "" || in.ClearKey || in.SiteSecret != "" || hostOf(old.URL) != hostOf(now.URL) ||
		old.Extra[extraSiteUser] != now.Extra[extraSiteUser] || old.Extra[extraSiteLogin] != now.Extra[extraSiteLogin]
}

// loginFor is what src signs in with. Without the vault it has no secrets.
func loginFor(ctx context.Context, src domain.Source, sec SecretReader) (l *siteLogin, err error) {
	l = &siteLogin{source: src.ID, address: src.URL, user: src.Extra[extraSiteUser], hasSecond: src.SiteSecretRef != nil}
	if l.vault, _ = sec.(*secrets.Vault); l.vault == nil {
		return l, nil
	}
	if src.SecretRef != nil {
		if l.pass, l.passMark, err = l.vault.GetVersion(ctx, *src.SecretRef); err != nil {
			return nil, fmt.Errorf("reading the Source password: %w", err)
		}
	}
	if l.hasSecond {
		if l.second, l.secondMark, err = l.vault.GetVersion(ctx, *src.SiteSecretRef); err != nil {
			return nil, fmt.Errorf("reading the Source's second secret: %w", err)
		}
	}
	return l, nil
}

// signInAnswer is what a person answered to a site's sign-in.
type signInAnswer struct {
	Step   string `json:"step"`
	Answer string `json:"answer"`
	Code   string `json:"code"`
}

const (
	signInLife = 10 * time.Minute
	maxSignIns = 20
)

// signInSteps keeps sign-ins that wait for a person, in memory: they hold a
// visit to the site that ends soon anyway. A Source has one at a time.
type signInSteps struct {
	mu    sync.Mutex
	steps map[string]*signInAsk
}

func (s *signInSteps) put(a *signInAsk, now time.Time) string {
	step := rand.Text()
	a.until = now.Add(signInLife)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.steps == nil || len(s.steps) >= maxSignIns {
		s.steps = map[string]*signInAsk{}
	}
	for k, o := range s.steps {
		if o.source == a.source || now.After(o.until) {
			delete(s.steps, k)
		}
	}
	s.steps[step] = a
	return step
}

// take gives a waiting sign-in once.
func (s *signInSteps) take(step string, source int64, now time.Time) *signInAsk {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.steps[step]
	if a == nil || a.source != source || now.After(a.until) {
		return nil
	}
	delete(s.steps, step)
	return a
}

// testClient tests a Source for a person. When its site asks for something
// only they can give, out gets a "sign_in" with the picture and a step to
// send the answer with.
func (h *Handlers) testClient(ctx context.Context, cfg Config, x domain.Source, said *signInAnswer, out map[string]any) (int, error) {
	if cfg.Login == nil {
		return New(cfg).Test(ctx)
	}
	cfg.Login.byHand = true
	if said != nil {
		a := h.signIns.take(said.Step, x.ID, time.Now())
		if a == nil {
			return 0, &Error{Kind: KindLoginRefused, Msg: "that sign-in ran out; press Test to start again"}
		}
		if _, err := a.send(ctx, strings.TrimSpace(said.Answer), strings.TrimSpace(said.Code)); err != nil {
			return 0, err
		}
	}
	n, err := New(cfg).Test(ctx)
	if ask := (*signInAsk)(nil); errors.As(err, &ask) {
		sign := map[string]any{"step": h.signIns.put(ask, time.Now()), "code": ask.Code}
		if len(ask.Picture) > 0 {
			sign["picture"] = "data:" + pictureType(ask.Picture) + ";base64," + base64.StdEncoding.EncodeToString(ask.Picture)
		}
		out["sign_in"] = sign
	}
	return n, err
}
