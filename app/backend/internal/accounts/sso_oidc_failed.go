package accounts

import (
	"errors"
	"strconv"
	"strings"

	"golang.org/x/oauth2"
)

// Why a sign-in failed after the provider sent the browser back, in words for
// the log. They never reach the browser and hold no code, secret or token.

// oidcFailure is errOIDCProvider with the reason.
type oidcFailure string

func (oidcFailure) Error() string { return errOIDCProvider.Error() }
func (oidcFailure) Unwrap() error { return errOIDCProvider }

// oidcProviderText makes text from outside safe for one log line: secrets
// blanked, cut short and quoted.
func oidcProviderText(s string, secrets ...string) string {
	for _, secret := range secrets {
		if len(secret) >= 8 { // a shorter one would blank ordinary words
			s = strings.ReplaceAll(s, secret, "***")
		}
	}
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return strconv.Quote(s)
}

// oidcAnswerFailure describes an error the provider put in the callback address.
func oidcAnswerFailure(code, description string, secrets ...string) string {
	why := "the provider answered with error " + oidcProviderText(code, secrets...)
	if description != "" {
		why += ", " + oidcProviderText(description, secrets...)
	}
	if code == "invalid_scope" {
		why += "; allow the openid and profile scopes for HolyArrs, and groups when group roles are set (Keycloak needs a client scope named groups), and email when \"Ask for the email too\" is on"
	}
	return why
}

// oidcTokenFailure describes a failed code exchange.
func oidcTokenFailure(err error, secrets ...string) string {
	re := (*oauth2.RetrieveError)(nil)
	if !errors.As(err, &re) {
		return "could not use the token endpoint: " + oidcProviderText(err.Error(), secrets...)
	}
	why := "the token endpoint refused"
	if re.Response != nil {
		why += " with HTTP " + strconv.Itoa(re.Response.StatusCode)
	}
	if re.ErrorCode != "" {
		why += ", error " + oidcProviderText(re.ErrorCode, secrets...)
	}
	if re.ErrorDescription != "" {
		why += ", " + oidcProviderText(re.ErrorDescription, secrets...)
	}
	if re.ErrorCode == "invalid_client" || re.ErrorCode == "unauthorized_client" {
		why += "; check the client id or secret in HolyArrs and the client's settings in the provider"
	}
	return why
}

// oidcIDTokenFailure describes an ID token that did not pass the checks.
func oidcIDTokenFailure(err error, raw string) string {
	why := "the ID token was refused: " + oidcProviderText(err.Error(), raw)
	switch msg := err.Error(); {
	case strings.Contains(msg, "expired"), strings.Contains(msg, "nbf"):
		why += "; check the clock on the HolyArrs and provider servers"
	case strings.Contains(msg, "algorithm"):
		why += "; set the provider to sign ID tokens with RS256"
	}
	return why
}
