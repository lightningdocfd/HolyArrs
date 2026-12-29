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
			delete(src.Extra, extraSiteLogin)
			if site.SignIn == "password" {
				src.Extra[extraSiteLogin] = "password"
			}
		case "cookie":
			if site.ID != "iptorrents" && site.SignIn != "password" || site.Uses == siteAvistaz {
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

// checkPasswordSource refuses a password with no user name, and one that
// would be sent in the open.
func checkPasswordSource(src *domain.Source, key string) error {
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

// saveSignInTx saves the second secret, and drops the session when anything it
// was made with changed: the next search or Test signs in anew.
func saveSignInTx(ctx context.Context, tx *sql.Tx, v *secrets.Vault, in Input, old domain.Source, src *domain.Source, key string, by domain.Actor) error {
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
