package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// emailsSeen is each person's email as GET /users shows it to s; "-" for one
// that is left out.
func emailsSeen(t *testing.T, s *signedIn) map[int64]string {
	t.Helper()
	var x struct {
		Users []struct {
			ID    int64   `json:"id"`
			Email *string `json:"email"`
		} `json:"users"`
	}
	if err := json.Unmarshal(s.call("GET", "/api/v1/users", "", 200), &x); err != nil {
		t.Fatal(err)
	}
	out := map[int64]string{}
	for _, u := range x.Users {
		out[u.ID] = "-"
		if u.Email != nil {
			out[u.ID] = *u.Email
		}
	}
	return out
}

// personRow is a person's role, permissions and views in GET /users.
func personRow(t *testing.T, s *signedIn, id int64) string {
	t.Helper()
	var x struct {
		Users []struct {
			ID           int64    `json:"id"`
			Role         string   `json:"role"`
			Perms        []string `json:"perms"`
			PersonalView bool     `json:"personal_view"`
		} `json:"users"`
	}
	if err := json.Unmarshal(s.call("GET", "/api/v1/users", "", 200), &x); err != nil {
		t.Fatal(err)
	}
	for _, u := range x.Users {
		if u.ID == id && len(u.Perms) > 0 {
			return fmt.Sprint(u.Role, u.Perms, u.PersonalView)
		}
	}
	t.Fatalf("no person %d with permissions", id)
	return ""
}

// myEmail is the email a person sees in My account.
func myEmail(t *testing.T, s *signedIn) string {
	t.Helper()
	var x struct{ Email string }
	if err := json.Unmarshal(s.call("GET", "/api/v1/my/alerts", "", 200), &x); err != nil {
		t.Fatal(err)
	}
	return x.Email
}

func personPath(s *signedIn) string { return "/api/v1/users/" + itoa(s.id) }

// The owner's field and My account are the same email, and the last save counts.
func TestOwnerSavesPersonEmail(t *testing.T) {
	r := newAskRig(t)
	set := func(body string, code int) string { return string(r.owner.call("PUT", personPath(r.ana), body, code)) }
	is := func(when, want string) {
		t.Helper()
		if got, seen := myEmail(t, r.ana), emailsSeen(t, r.owner)[r.ana.id]; got != want || seen != want {
			t.Errorf("%s: My account has %q, the owner sees %q, want %q", when, got, seen, want)
		}
	}
	is("at first", "")
	set(`{"email":" ana@example.test "}`, 200)
	is("typed by the owner", "ana@example.test")
	r.ana.call("PUT", "/api/v1/my/alerts", `{"email":"own@example.test","discord_id":"123456789012345678"}`, 200)
	is("changed in My account", "own@example.test")
	set(`{"email":"back@example.test"}`, 200)
	is("changed by the owner", "back@example.test")
	if b := r.ana.call("GET", "/api/v1/my/alerts", "", 200); !strings.Contains(string(b), "123456789012345678") {
		t.Errorf("the Discord id is gone: %s", b)
	}

	// Not one plain address: nothing of that save is kept.
	before := personRow(t, r.owner, r.ana.id)
	for _, bad := range []string{"no", "a@example.test, b@example.test", "Ana <ana@example.test>"} {
		b, _ := json.Marshal(map[string]any{"email": bad, "personal_view": true, "perms": []string{}})
		if out := set(string(b), 400); !strings.Contains(out, "does not look right") || !strings.Contains(out, `"code":"email"`) {
			t.Errorf("%q: %s", bad, out)
		}
	}
	is("after bad ones", "back@example.test")
	if after := personRow(t, r.owner, r.ana.id); after != before {
		t.Errorf("a refused email saved the rest: %s, was %s", after, before)
	}

	set(`{"email":""}`, 200)
	is("cleared by the owner", "")
}

// Whoever sends PUT /users/{id} without email, as every caller did before
// there was one, changes nothing about it.
func TestPersonEmailLeftOutIsUnchanged(t *testing.T) {
	r := newAskRig(t)
	r.owner.call("PUT", personPath(r.ana), `{"email":"ana@example.test"}`, 200)
	for _, body := range []string{`{}`, `{"perms":["ask"],"personal_view":true}`, `{"state":"disabled"}`, `{"state":"active"}`, `{"email":null}`} {
		r.owner.call("PUT", personPath(r.ana), body, 200)
		if got := emailsSeen(t, r.owner)[r.ana.id]; got != "ana@example.test" {
			t.Errorf("%s: %q", body, got)
		}
	}
}

// An open My account page saves its other fields without the email, so it
// doesn't take away what the owner typed meanwhile.
func TestMyEmailLeftOutIsUnchanged(t *testing.T) {
	r := newAskRig(t)
	r.owner.call("PUT", personPath(r.ana), `{"email":"ana@example.test"}`, 200)
	for body, want := range map[string]string{
		`{"discord_id":"","new_episodes":false}`:         "ana@example.test",
		`{"discord_id":"123456789012345678"}`:            "ana@example.test",
		`{"discord_id":"","email":" new@example.test "}`: "new@example.test",
		`{"discord_id":"","email":""}`:                   "",
	} {
		r.owner.call("PUT", personPath(r.ana), `{"email":"ana@example.test"}`, 200)
		answer := string(r.ana.call("PUT", "/api/v1/my/alerts", body, 200))
		if got := myEmail(t, r.ana); got != want || !strings.Contains(answer, `"email":"`+want+`"`) {
			t.Errorf("%s: %q, want %q, answer %s", body, got, want, answer)
		}
	}
}

// The email follows the same rules as the rest of a person: an admin only
// reaches members, and nobody the owner or themselves.
func TestPersonEmailWhoMay(t *testing.T) {
	r := newAskRig(t)
	bo := r.bo
	r.owner.call("PUT", personPath(r.ana), `{"role":"admin","email":"ana@example.test"}`, 200)
	r.owner.call("PUT", personPath(bo), `{"email":"bo@example.test"}`, 200)
	r.owner.call("PUT", "/api/v1/my/alerts", `{"email":"luis@example.test"}`, 200)
	var owner int64
	for id, email := range emailsSeen(t, r.owner) {
		if email == "-" {
			owner = id
		}
	}
	seen := emailsSeen(t, r.ana)
	if seen[bo.id] != "bo@example.test" || seen[r.ana.id] != "-" || seen[owner] != "-" || len(seen) != 3 {
		t.Errorf("an admin sees %v", seen)
	}
	r.ana.call("PUT", personPath(bo), `{"email":"new@example.test"}`, 200)
	for _, id := range []int64{owner, r.ana.id} {
		r.ana.call("PUT", "/api/v1/users/"+itoa(id), `{"email":"x@example.test"}`, 403)
	}
	bo.call("GET", "/api/v1/users", "", 403)
	bo.call("PUT", personPath(r.ana), `{"email":"x@example.test"}`, 403)
	r.owner.call("PUT", personPath(bo), `{"role":"admin"}`, 200)
	if got := emailsSeen(t, r.ana)[bo.id]; got != "-" {
		t.Errorf("an admin sees another admin's: %s", got)
	}
	r.ana.call("PUT", personPath(bo), `{"email":"x@example.test"}`, 403)
	if a, b, o := myEmail(t, r.ana), myEmail(t, bo), myEmail(t, r.owner); a != "ana@example.test" || b != "new@example.test" || o != "luis@example.test" {
		t.Errorf("%s, %s, %s", a, b, o)
	}
}

// History says that the email was changed, not to what.
func TestPersonEmailHistory(t *testing.T) {
	r := newAskRig(t)
	for _, body := range []string{`{"email":"ana@example.test"}`, `{"email":"ana@example.test"}`, `{"email":""}`} {
		r.owner.call("PUT", personPath(r.ana), body, 200)
	}
	n := 0
	evs, err := r.st.EventsAfter(context.Background(), 0, []string{"account_changed"}, 500)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		b, _ := json.Marshal(e)
		if strings.Contains(string(b), "example.test") {
			t.Errorf("an address is in History: %s", b)
		}
		if strings.Contains(string(b), "changed ana: email") {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d lines, want 2: the second save changed nothing", n)
	}
}
