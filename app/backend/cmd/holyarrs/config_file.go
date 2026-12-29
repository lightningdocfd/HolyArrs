package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	setupmod "github.com/HolyArrs/holyarrs/app/backend/internal/setup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// configApplyLimit bounds applying the file, so a download app that never
// answers cannot keep HolyArrs on its starting page.
const configApplyLimit = 5 * time.Minute

// readConfigFile reads the file HOLYARRS_CONFIG_FILE names, or nil. Like the
// owner variables, a bad one is for a person to fix.
func readConfigFile(ctx context.Context, s *database.Store) (*setupmod.ConfigFile, error) {
	path := os.Getenv(setupmod.EnvConfigFile)
	if path == "" {
		return nil, nil
	}
	file, err := setupmod.ReadConfigFile(path)
	if err != nil {
		return nil, accounts.Refused(err, path)
	}
	if !accounts.HasOwner(ctx, s.Read()) {
		return nil, accounts.Refused(errors.New(setupmod.EnvConfigFile + " is set but there is no owner yet: set " +
			accounts.EnvOwnerName + " and " + accounts.EnvOwnerPassword + ", or finish setup first"))
	}
	return file, nil
}

// configured saves the file's setup, if there is one, then hands back the
// app's handler, so the app is served only once it is set up.
func configured(ctx context.Context, app http.Handler, a *handlers, au *accounts.Auth, s *database.Store, file *setupmod.ConfigFile) http.Handler {
	if file != nil {
		applyConfigFile(ctx, a, au, s, file)
	}
	return app
}

// applyConfigFile saves the file's setup as the owner.
func applyConfigFile(ctx context.Context, a *handlers, au *accounts.Auth, s *database.Store, file *setupmod.ConfigFile) {
	if a.s.SafeMode {
		log.Printf("config file: not applied in safe mode")
		return
	}
	owner := accounts.OwnerID(ctx, s.Read())
	limit, cancel := context.WithTimeout(ctx, configApplyLimit)
	defer cancel()
	who := webserver.Caller{UserID: owner, Name: "config file", Via: "api_key", Role: webserver.RoleOwner,
		Scopes: []string{webserver.ScopeAll, webserver.ScopeControl}}
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.configAPI.ServeHTTP(w, r.WithContext(webserver.ContextWith(r.Context(), who)))
	})
	report := func(res setupmod.ConfigResult, failed int) {
		log.Printf("config file: %d added, %d changed, %d already right, %d failed", res.Added, res.Changed, res.Unchanged, res.Failed)
		if file.FinishSetup && failed == 0 {
			if err := au.FinishSetup(ctx, owner); err != nil {
				log.Printf("config file: could not mark setup done: %v", err)
			}
		}
	}
	list := a.s.SiteCards
	if list != nil && len(lackingSites(file)) > 0 && !cards.Fresh() {
		// A fresh start has no site list yet: give the first look a moment.
		look, stop := context.WithTimeout(ctx, siteListLimit)
		if err := list.Refresh(look); err != nil {
			log.Printf("config file: the site list is not here yet: %v", err)
		}
		stop()
	}
	lacked := lackingSites(file)
	res := file.Apply(limit, api, configMemory{a.s.Secrets})
	report(res, res.Failed)
	// The Sources that failed for want of their site are added when a list
	// brings it. Nothing else in the file is touched again while HolyArrs runs.
	waiting := slices.DeleteFunc(res.FailedSources, func(n int) bool { return !slices.Contains(lacked, n) })
	if list == nil || len(waiting) == 0 {
		return
	}
	failed := res.Failed - len(waiting)
	var mu sync.Mutex
	arrived := func() {
		mu.Lock()
		defer mu.Unlock()
		var now, later []int
		for _, n := range waiting {
			if sources.HasSite(file.SourceSite(n)) {
				now = append(now, n)
			} else {
				later = append(later, n)
			}
		}
		if ctx.Err() != nil || len(now) == 0 {
			return
		}
		waiting = later
		limit, cancel := context.WithTimeout(ctx, configApplyLimit)
		defer cancel()
		res := file.AddSources(limit, api, configMemory{a.s.Secrets}, now)
		failed += res.Failed
		report(res, failed+len(waiting))
		list.Want(len(waiting) > 0)
	}
	list.Want(true)
	list.OnArrive(arrived)
	arrived() // it may have come since the check above
}

// siteListLimit is how long a start waits for the site list the file needs.
var siteListLimit = 20 * time.Second

// lackingSites are the places in the file of the Sources on a site there is
// no card for now.
func lackingSites(file *setupmod.ConfigFile) []int {
	var out []int
	for n := range file.SourceCount() {
		if id := file.SourceSite(n); id != "" && !sources.HasSite(id) {
			out = append(out, n)
		}
	}
	return out
}

// configMemory keeps the file's fingerprints sealed in the vault.
type configMemory struct{ v *secrets.Vault }

// The fingerprints sit in the app's own group, one key per entry.
const configMemoryGroup = "this_app"

func (m configMemory) Fingerprint(ctx context.Context, key string) string {
	if m.v == nil {
		return ""
	}
	v, _ := m.v.Setting(ctx, configMemoryGroup, "config_file."+key)
	return v
}

func (m configMemory) SetFingerprint(ctx context.Context, key, value string) {
	if m.v == nil {
		return
	}
	if err := m.v.SetSetting(ctx, configMemoryGroup, "config_file."+key, value, database.System); err != nil {
		log.Printf("config file: could not keep what was sent: %v", err)
	}
}

// checkConfigCmd is `holyarrs check-config -file <path>`: it reads the file
// and the secrets it names, as a start would, and changes nothing.
func checkConfigCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("holyarrs check-config", flag.ContinueOnError)
	fs.SetOutput(stderr)
	file := fs.String("file", os.Getenv(setupmod.EnvConfigFile), "the config file (YAML)")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 || *file == "" {
		fmt.Fprintln(stderr, "check-config: name the file with -file <path>")
		return 2
	}
	c, err := setupmod.ReadConfigFile(*file)
	if err != nil {
		fmt.Fprintf(stderr, "check-config: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "check-config: the file reads well: %s\n", c.Summary())
	return 0
}
