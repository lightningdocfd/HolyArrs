package main

import (
	"context"
	"errors"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/health"
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
	setupmod "github.com/HolyArrs/holyarrs/app/backend/internal/setup"
)

// startAuth makes the sign-in guard from the environment, with the owner and
// API key it asks for. serve calls it before the routes are served, so the
// wizard never gets the chance to hand a fresh install to its first visitor.
func startAuth(ctx context.Context, s *database.Store, vault *secrets.Vault, c config, unmapped bool) (*accounts.Auth, *setupmod.ConfigFile, error) {
	sso, err := accounts.SSOFromEnv(c.URLBase)
	if err != nil {
		return nil, nil, err
	}
	env, err := accounts.ReadEnvSetup()
	if err != nil {
		return nil, nil, err
	}
	au := accounts.New(s, accounts.Options{Vault: vault, SafeMode: c.SafeMode, SSO: sso, ConfigUnmapped: unmapped,
		DiscreetSignin: func(ctx context.Context) bool { return health.DiscreetSigninOn(ctx, s) }, Emails: emailsOf(s)})
	if err := au.ApplyEnvSetup(ctx, env); err != nil {
		au.Close()
		return nil, nil, err
	}
	// Read here, so a bad file stops the start before anything is served.
	file, err := readConfigFile(ctx, s)
	if err != nil {
		au.Close()
		return nil, nil, err
	}
	return au, file, nil
}

// emailsOf hands the accounts the email of each person, which Requests keeps.
func emailsOf(s *database.Store) accounts.Emails {
	return accounts.Emails{Save: requests.SaveEmail, All: func(ctx context.Context) (map[int64]string, error) {
		return requests.Emails(ctx, s.Read())
	}, Fill: func(ctx context.Context, id int64, email string) error { return requests.FillEmail(ctx, s, id, email) }}
}

// authRefused holds the plain failure page for an owner or API key variable a
// person has to fix, instead of exiting into a restart loop that would only
// meet the same refusal. Other errors (single sign-on, the database) exit as
// before.
func authRefused(err error, hold func(error) error) error {
	var es *accounts.EnvSetupError
	if errors.As(err, &es) {
		return hold(err)
	}
	return err
}
