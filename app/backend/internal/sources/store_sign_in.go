package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// The session of a Source that signs in with a password. Its column is not
// part of domain.Source: a sign-in can happen while a person saves the
// Source, and a whole-row save must not put an old session back.

// extraSignInStop is the Extra key that stops automatic sign-ins until a
// person signs in or changes the sign-in, so a refused password or a picture
// check is never tried again and again. signInCode marks an account that
// needed a two-step code, which only a person can give.
const (
	extraSignInStop = "sign_in_stop"
	extraSignInCode = "sign_in_code"
)

// signInState is what this process remembers of one Source's session.
type signInState struct {
	// turn lets one caller sign in at a time; the others then use its session.
	turn chan struct{}
	mu   sync.Mutex
	// signedIn is the last sign-in, worked the last time the site took the session.
	signedIn, worked time.Time
}

var signInStates sync.Map // Source id -> *signInState

func signInStateOf(id int64) *signInState {
	s, _ := signInStates.LoadOrStore(id, &signInState{turn: make(chan struct{}, 1)})
	return s.(*signInState)
}

func (s *signInState) mark(signedIn bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.worked = time.Now()
	if signedIn {
		s.signedIn = s.worked
	}
}

// forget starts anew after the sign-in was changed.
func (s *signInState) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.signedIn, s.worked = time.Time{}, time.Time{}
}

func (s *signInState) ages() (signedIn, worked time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.signedIn), time.Since(s.worked)
}

// session reads the saved session, "" when there is none, and whether
// automatic sign-ins are stopped.
func (l *siteLogin) session(ctx context.Context) (cookie string, stopped, code bool, err error) {
	if l.vault == nil {
		return "", false, false, nil
	}
	// Another caller can put a new session in place between the two reads.
	for range 3 {
		if cookie, stopped, code, err = l.readSession(ctx); !errors.Is(err, secrets.ErrNotFound) {
			break
		}
	}
	return cookie, stopped, code, err
}

func (l *siteLogin) readSession(ctx context.Context) (cookie string, stopped, code bool, err error) {
	var ref sql.NullInt64
	err = l.vault.Store().Read().QueryRowContext(ctx, `SELECT session_secret_ref, json_extract(extra, '$.`+extraSignInStop+`') IS NOT NULL,
		json_extract(extra, '$.`+extraSignInCode+`') IS NOT NULL FROM sources WHERE id = ?`, l.source).Scan(&ref, &stopped, &code)
	if err != nil || !ref.Valid {
		return "", stopped, code, err
	}
	if cookie, err = l.vault.Get(ctx, ref.Int64); err != nil {
		return "", stopped, code, fmt.Errorf("reading the Source session: %w", err)
	}
	return cookie, stopped, code, nil
}

// current gives the session the Source has in tx, and errSignInChanged when
// its address, user name or password isn't the one l was made with any more.
func (l *siteLogin) current(ctx context.Context, tx *sql.Tx) (session sql.NullInt64, err error) {
	var pass, second sql.NullInt64
	var user sql.NullString
	var address string
	err = tx.QueryRowContext(ctx, `SELECT session_secret_ref, secret_ref, site_secret_ref, json_extract(extra, '$.`+extraSiteUser+`'), url FROM sources WHERE id = ?`,
		l.source).Scan(&session, &pass, &second, &user, &address)
	if errors.Is(err, sql.ErrNoRows) {
		return session, errSignInChanged
	}
	if err != nil {
		return session, err
	}
	if user.String != l.user || address != l.address || second.Valid != l.hasSecond {
		return session, errSignInChanged
	}
	// By what is saved, not by its id: a new secret can get an old one's id.
	same, err := secrets.SameTx(ctx, tx, pass.Int64, l.passMark)
	if err == nil && same && l.hasSecond {
		same, err = secrets.SameTx(ctx, tx, second.Int64, l.secondMark)
	}
	if err == nil && !same {
		err = errSignInChanged
	}
	return session, err
}

// check says whether the sign-in l was made with is still the saved one.
func (l *siteLogin) check(ctx context.Context) error {
	if l.vault == nil {
		return nil
	}
	return l.vault.Store().Write(ctx, func(tx *sql.Tx) error {
		_, err := l.current(ctx, tx)
		return err
	})
}

// keep saves the session a sign-in gave. A Source whose sign-in was changed
// or that was removed meanwhile keeps none.
func (l *siteLogin) keep(ctx context.Context, cookie string, usedCode bool) error {
	if l.vault == nil {
		return nil
	}
	return l.vault.Store().Write(ctx, func(tx *sql.Tx) error {
		ref, err := l.current(ctx, tx)
		if err != nil {
			return err
		}
		if ref.Valid {
			if err := secrets.DeleteTx(ctx, tx, ref.Int64); err != nil {
				return err
			}
		}
		id, err := l.vault.PutTx(tx, "source_session", cookie, domain.System)
		if err != nil {
			return err
		}
		mark := "json_remove(extra, '$." + extraSignInStop + "', '$." + extraSignInCode + "')"
		if usedCode {
			mark = "json_set(json_remove(extra, '$." + extraSignInStop + "'), '$." + extraSignInCode + "', '1')"
		}
		_, err = tx.ExecContext(ctx, "UPDATE sources SET session_secret_ref = ?, extra = "+mark+" WHERE id = ?", id, l.source)
		return err
	})
}

// stop ends automatic sign-ins until a person steps in.
func (l *siteLogin) stop(ctx context.Context) {
	if l.vault == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	_ = l.vault.Store().Write(ctx, func(tx *sql.Tx) error {
		if _, err := l.current(ctx, tx); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE sources SET extra = json_set(extra, '$."+extraSignInStop+"', '1') WHERE id = ?", l.source)
		return err
	})
}

// readSignInMarksTx puts the marks a sign-in left since src was read on it, so
// a save of something else neither loses nor brings back one.
func readSignInMarksTx(ctx context.Context, tx *sql.Tx, src *domain.Source) error {
	for _, k := range []string{extraSignInStop, extraSignInCode} {
		var v sql.NullString
		if err := tx.QueryRowContext(ctx, "SELECT json_extract(extra, '$."+k+"') FROM sources WHERE id = ?", src.ID).Scan(&v); err != nil {
			return err
		}
		delete(src.Extra, k)
		if v.Valid {
			src.Extra[k] = v.String
		}
	}
	return nil
}

// forgetSessionTx drops a Source's session.
func forgetSessionTx(ctx context.Context, tx *sql.Tx, id int64) error {
	var ref sql.NullInt64
	err := tx.QueryRowContext(ctx, "SELECT session_secret_ref FROM sources WHERE id = ?", id).Scan(&ref)
	if err != nil || !ref.Valid {
		return err
	}
	if err := secrets.DeleteTx(ctx, tx, ref.Int64); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE sources SET session_secret_ref = NULL WHERE id = ?", id)
	return err
}
