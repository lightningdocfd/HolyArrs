package sources

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// The Indexers tab shows each site as the indexers website does: a one-line
// description, its languages and whether it answered the site's last check.

// SiteFacts is what the Indexers tab shows beside a site.
type SiteFacts struct {
	About     string   `json:"about"`
	Languages []string `json:"languages"`
	// Experimental marks a site nobody has tried with an account yet.
	Experimental bool `json:"experimental,omitempty"`
}

var unit3dFacts = SiteFacts{About: "Any tracker that runs UNIT3D, read with your own API token there.", Languages: []string{}}

// siteFacts gives every site's facts, a carded site's from its card.
func siteFacts() map[string]SiteFacts {
	sites := Sites()
	out := make(map[string]SiteFacts, len(sites))
	for _, s := range sites {
		if isGeneric(s.ID) {
			out[s.ID] = unit3dFacts
		} else if c := cards.Current()[s.ID]; c != nil {
			about, experimental := cardAbout(c.About)
			out[s.ID] = SiteFacts{about, once(c.Languages), experimental}
		}
	}
	return out
}

// cardAbout is a card's line as the page shows it. Released versions refuse a
// card with a key they don't know, so a card says it is experimental with its
// first word, which the page shows as a badge instead. That a private site
// takes the browser cookie shows in the form.
func cardAbout(line string) (about string, experimental bool) {
	about, experimental = strings.CutPrefix(line, "Experimental. ")
	return strings.TrimSuffix(about, " Needs your browser cookie."), experimental
}

// once is list with each entry kept once, in its order.
func once(list []string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// SiteStatus is one site's answer to the indexers website's check, run there every 6 hours.
type SiteStatus struct {
	OK   bool   `json:"ok"`
	Code int    `json:"code"`
	At   string `json:"at"`
}

// statusURL is the public site check results, next to the card list.
var statusURL = "https://api.holyarrs.com/addons/indexers/status.json"

var siteStatusCache struct {
	sync.Mutex
	at   time.Time
	data map[string]SiteStatus
	busy bool
}

// siteStatuses gives the website's check results so far. They are read at most
// once an hour in the background, and changed is called when that brought new
// ones; a failed read keeps the last good copy.
func siteStatuses(ctx context.Context, changed func()) map[string]SiteStatus {
	c := &siteStatusCache
	c.Lock()
	defer c.Unlock()
	if statusURL != "" && !c.busy && (c.at.IsZero() || time.Since(c.at) >= time.Hour) {
		c.busy = true
		// The answer is for everyone, so leaving the page does not cancel it.
		go readSiteStatuses(context.WithoutCancel(ctx), statusURL, changed)
	}
	return c.data
}

func readSiteStatuses(ctx context.Context, url string, changed func()) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var out map[string]SiteStatus
	ok := false
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil); err == nil {
		if resp, err := http.DefaultClient.Do(req); err == nil {
			defer resp.Body.Close()
			ok = resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) == nil
		}
	}
	c := &siteStatusCache
	c.Lock()
	news := ok && !maps.Equal(c.data, out)
	if ok {
		c.at, c.data = time.Now(), out
	} else {
		c.at = time.Now().Add(-50 * time.Minute) // try again in 10 minutes
	}
	c.busy = false
	c.Unlock()
	if news && changed != nil {
		changed()
	}
}
