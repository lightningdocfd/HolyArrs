package cards

import (
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards/readers"
)

// Login says how a site is signed in to with a user name and a password. It
// is for a site that gives no key and no lasting cookie (format 2).
type Login struct {
	// Path is the page that holds the sign-in form.
	Path string `json:"path"`
	// Form is the form's selector; without it, the form that holds the password box.
	Form string `json:"form,omitempty"`
	// Submit is the path the form is sent to; without it, the form's own.
	Submit string `json:"submit,omitempty"`
	// User and Password are the names of the form's boxes.
	User     string `json:"user"`
	Password string `json:"password"`
	// Second is the box for one more secret some sites ask for, and
	// SecondName what the site calls it.
	Second     string `json:"second,omitempty"`
	SecondName string `json:"second_name,omitempty"`
	// Fields are sent as they are, such as "stay signed in".
	Fields map[string]string `json:"fields,omitempty"`
	// Picture is the selector of the picture check, and PictureField the box
	// for what the person reads in it.
	Picture      string `json:"picture,omitempty"`
	PictureField string `json:"picture_field,omitempty"`
	// Code is the box for a two-step code.
	Code string `json:"code,omitempty"`
	// Error is the selector of the site's own words when it says no.
	Error string `json:"error,omitempty"`
	// SignedIn is the selector of something only a signed-in page has, such
	// as the sign-out link. It is looked for on the page Check, or on the
	// answer to the form.
	SignedIn string `json:"signed_in"`
	Check    string `json:"check,omitempty"`
}

// checkLogin checks the sign-in page of a card of type "password".
func (c *Card) checkLogin(bad func(string, ...any)) {
	l := c.SignIn.Login
	if c.Format == 1 {
		bad(`sign_in.type "password" needs format 2`)
	}
	if l == nil {
		bad(`sign_in.login: how to sign in, for type "password"`)
		return
	}
	for name, p := range map[string]string{"path": l.Path, "submit": l.Submit, "check": l.Check} {
		if (p != "" || name == "path") && (!strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || slotRe.MatchString(p)) {
			bad("sign_in.login.%s: starts with one / and has no slot", name)
		}
	}
	if l.User == "" || l.Password == "" {
		bad("sign_in.login: user and password, the names of the form's boxes")
	}
	if l.SignedIn == "" {
		bad("sign_in.login.signed_in: the selector of something only a signed-in page has")
	}
	if (l.Picture == "") != (l.PictureField == "") {
		bad("sign_in.login: picture and picture_field go together")
	}
	if (l.Second == "") != (l.SecondName == "") || len(l.SecondName) > 40 {
		bad("sign_in.login: second and second_name (up to 40 characters) go together")
	}
	for name, s := range map[string]string{"form": l.Form, "picture": l.Picture, "error": l.Error, "signed_in": l.SignedIn} {
		if s != "" {
			if err := readers.CheckSelector(s); err != nil {
				bad("sign_in.login.%s: %v", name, err)
			}
		}
	}
}
