package main

import (
	"context"
	"log"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// siteCards puts the saved list of site cards in use and gives what fetches
// newer ones, signed.
func siteCards(c config) *cards.Updater {
	u := &cards.Updater{URL: c.CardListURL, Dir: filepath.Join(c.ConfigDir, "cards")}
	u.Load()
	return u
}

// runSiteCards keeps the list current until ctx ends: on its own only while
// "Add-on updates" is on. Open pages hear when a newer one came.
func runSiteCards(ctx context.Context, u *cards.Updater, pe *plugins.Engine, hub *webserver.LiveHub, announces *sources.IRCService) {
	u.On = pe.AutoUpdatesOn
	// A list saved or built in since the last run may hold a corrected line
	// format for a rule set up from it.
	apply := func() {
		if announces == nil {
			return
		}
		if err := announces.ApplyList(ctx); err != nil {
			log.Printf("announce list: %v", err)
		}
	}
	apply()
	u.Changed = func() {
		hub.Publish(sources.TopicSites, map[string]any{})
		apply()
	}
	go u.Run(ctx)
}
