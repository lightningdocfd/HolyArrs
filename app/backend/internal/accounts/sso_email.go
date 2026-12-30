package accounts

import (
	"context"
	"log"
	"strings"
	"time"
)

// ssoEmailWait is how long a sign-in waits for the provider's userinfo when
// only the email is missing, and after which one is no longer saved.
const ssoEmailWait = 3 * time.Second

// ssoEmail is the email in a provider's answer; "" when there is none or the
// provider doesn't stand by it. Many leave email_verified out, and some send
// it as text.
func ssoEmail(claims map[string]any) string {
	switch v := claims["email_verified"].(type) {
	case nil:
	case bool:
		if !v {
			return ""
		}
	case string:
		if !strings.EqualFold(v, "true") {
			return ""
		}
	default:
		return ""
	}
	email, _ := claims["email"].(string)
	if email = strings.TrimSpace(email); !ssoText(email, 254) {
		return ""
	}
	return email
}

// keepSSOEmail hands on the email the provider sent, for people who have none
// in My account. It never decides who signs in, and a failure stops nobody. A
// write that is running holds it up no longer than the session's own.
func (a *Auth) keepSSOEmail(ctx context.Context, userID int64, email string) {
	if email == "" || a.emails.Fill == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, ssoEmailWait)
	defer cancel()
	if err := a.emails.Fill(ctx, userID, email); err != nil {
		log.Printf("auth: could not keep the email from single sign-on for user %d: %v", userID, err)
	}
}
