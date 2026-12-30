package requests

import (
	"context"
	"database/sql"
	"sync"
	"testing"
	"time"
)

// Single sign-on fills in an email once. One that is typed stays, and one
// that was taken out stays out.
func TestFillEmail(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	want := func(when, email string) {
		t.Helper()
		if got, err := ReadTargets(ctx, r.st.Read(), r.ana.UserID); err != nil || *got.Email != email {
			t.Errorf("%s: %q, want %q (%v)", when, *got.Email, email, err)
		}
	}
	fill := func(email string) {
		t.Helper()
		if err := FillEmail(ctx, r.st, r.ana.UserID, email); err != nil {
			t.Fatal(err)
		}
	}
	save := func(x Targets) {
		t.Helper()
		if err := SaveTargets(ctx, r.st, r.ana.UserID, x); err != nil {
			t.Fatal(err)
		}
	}
	fill("Ana <ana@example.test>")
	want("not a plain address", "")
	none, mine := "", "mine@example.test"
	save(Targets{DiscordID: "112233445566", Email: &none}) // no email yet: that takes nothing out
	save(Targets{DiscordID: "112233445566"})
	fill("ana@example.test")
	want("none yet", "ana@example.test")
	fill("other@example.test")
	want("there is one", "ana@example.test")
	writes := r.st.WriteCount()
	fill("ana@example.test")
	if n := r.st.WriteCount() - writes; n != 0 {
		t.Errorf("a sign-in of somebody who has an email writes %d times", n)
	}
	// A page that was open before the email came saves the rest.
	save(Targets{DiscordID: "223344556677"})
	want("something else saved", "ana@example.test")
	save(Targets{Email: &none})
	fill("ana@example.test")
	want("taken out", "")
	save(Targets{DiscordID: "112233445566"})
	fill("ana@example.test")
	want("taken out, then something else saved", "")
	save(Targets{Email: &mine})
	fill("ana@example.test")
	want("typed again", "mine@example.test")
}

// A sign-in doesn't wait behind writes that are already waiting, such as a
// large import's.
func TestFillEmailGoesAheadOfWaitingWrites(t *testing.T) {
	r := newRig(t)
	running, first, second := make(chan bool), make(chan bool), make(chan bool)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer close(second)
	done := make(chan error, 1)
	wg.Go(func() {
		_ = r.st.Write(context.Background(), func(*sql.Tx) error { close(running); <-first; return nil })
	})
	<-running
	wg.Go(func() { _ = r.st.Write(context.Background(), func(*sql.Tx) error { <-second; return nil }) })
	time.Sleep(50 * time.Millisecond) // now the second one waits
	wg.Go(func() { done <- FillEmail(context.Background(), r.st, r.ana.UserID, "ana@example.test") })
	time.Sleep(50 * time.Millisecond)
	close(first)
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the sign-in waits behind another write")
	}
}

// An email typed while a sign-in waits to save its own is not overwritten.
func TestFillEmailWhileSaving(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	typed, saved := make(chan bool), make(chan bool)
	var wg sync.WaitGroup
	wg.Go(func() {
		err := r.st.Write(ctx, func(tx *sql.Tx) error {
			_, err := SaveEmail(tx, r.ana.UserID, "mine@example.test")
			close(typed)
			<-saved
			return err
		})
		if err != nil {
			t.Error(err)
		}
	})
	<-typed
	wg.Go(func() {
		if err := FillEmail(ctx, r.st, r.ana.UserID, "sso@example.test"); err != nil {
			t.Error(err)
		}
	})
	time.Sleep(50 * time.Millisecond) // now the sign-in has seen no email, and waits
	close(saved)
	wg.Wait()
	if got, err := ReadTargets(ctx, r.st.Read(), r.ana.UserID); err != nil || *got.Email != "mine@example.test" {
		t.Errorf("%q (%v)", *got.Email, err)
	}
}
