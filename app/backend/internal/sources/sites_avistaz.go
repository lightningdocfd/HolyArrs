package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// siteAvistaz is the type of AvistaZ and its sister sites. The person gives a
// user name, a password and a PID; the site trades them for a token, and its
// search API takes that token.
const siteAvistaz = "avistaz"

// avistazAPI starts the paths of the API these sites made for such programs.
const avistazAPI = "/api/v1/jackett/"

// avistazPID is what these sites call the secret they ask beside the password.
const avistazPID = "PID"

// avistazToken starts the saved session, so it has the name=value shape every
// other session has and is taken out of links and messages the same way.
const avistazToken = "token="

// avistazSignIn trades the user name, password and PID for a new token.
func (c *Client) avistazSignIn(ctx context.Context, card *cards.Card, base string) (string, error) {
	l := c.cfg.Login
	if l.second == "" {
		return "", &Error{Kind: KindLoginRefused, Msg: card.Name + " needs your " + avistazPID}
	}
	if err := l.check(ctx); err != nil {
		return "", err
	}
	form := url.Values{"username": {l.user}, "password": {l.pass}, "pid": {l.second}}
	raw, err := c.send(ctx, http.MethodPost, base+avistazAPI+"auth", []byte(form.Encode()),
		http.Header{"Content-Type": {"application/x-www-form-urlencoded"}, "Accept": {"application/json"}})
	if err != nil {
		if avistazStatus(err, http.StatusUnprocessableEntity) {
			err = &Error{Kind: KindLoginRefused, reason: siteReason(err)}
		}
		failed := (&signInAsk{card: card, login: l}).failed(ctx, err)
		if why := c.siteWords(siteReason(err)); why != "" && loginRefused(err) {
			return "", &Error{Kind: KindLoginRefused, Msg: card.Name + " refused the sign-in: " + why}
		}
		return "", failed
	}
	var got struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(raw, &got) != nil || got.Token == "" {
		l.stop(ctx)
		return "", &Error{Kind: KindBroken, Msg: card.Name + " gave no session after the sign-in"}
	}
	session := avistazToken + got.Token
	if err := l.keep(ctx, session, false); err != nil {
		return "", err
	}
	signInStateOf(l.source).mark(true)
	return session, nil
}

// avistazStatus says whether err is an answer with this status.
func avistazStatus(err error, status int) bool {
	var se *Error
	return errors.As(err, &se) && strings.HasPrefix(se.Msg+" ", strconv.Itoa(status)+" ")
}

// siteReason is the site's own words in a refusal, "" for none.
func siteReason(err error) string {
	if se := (*Error)(nil); errors.As(err, &se) {
		return se.reason
	}
	return ""
}

// siteWords is what a site said with nothing of the sign-in in it. It is cut
// last, so a cut never leaves part of a secret.
func (c *Client) siteWords(said string) string {
	r := []rune(c.scrub(said))
	return string(r[:min(len(r), 200)])
}

// jsonReason is the "message" of a JSON answer on one line, kept short.
func jsonReason(body []byte) string {
	var a struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &a) != nil {
		return ""
	}
	r := []rune(strings.Join(strings.Fields(a.Message), " "))
	return string(r[:min(len(r), 1000)])
}

// episodeRange is a run of episodes with no season before it ("E05-24").
var episodeRange = regexp.MustCompile(`(?i)\bEP?(\d{1,4})(?:v\d)?[ ._]?(?:[-~–—～]|to)[ ._]?(?:EP?)?(\d{1,3})(?:END|v\d)?\b`)

// rangeAsOne says whether a name holds a run of episodes but reads as only its
// first: a search for that one episode would take a whole season.
func rangeAsOne(name string) bool {
	m := episodeRange.FindStringSubmatch(name)
	if m == nil {
		return false
	}
	first, _ := strconv.Atoi(m[1])
	last, _ := strconv.Atoi(m[2])
	show := releasename.Parse(name, releasename.Hints{Show: true}).Show
	return last > first && show != nil && len(show.Episodes) == 1
}

// avistazAsk searches with the token, one ask after the other until one finds
// something.
func (c *Client) avistazAsk(ctx context.Context, card *cards.Card, base string, q Query, session string) ([]Item, error) {
	asks := avistazAsks(q)
	if len(asks) == 0 {
		return nil, ErrNothingToSearch
	}
	head := http.Header{"Authorization": {"Bearer " + strings.TrimPrefix(session, avistazToken)}, "Accept": {"application/json"}}
	for i, v := range asks {
		if i > 0 {
			if err := c.wait(ctx); err != nil {
				return nil, err
			}
		}
		v.Set("in", "1")
		v.Set("limit", "50")
		raw, err := c.send(ctx, http.MethodGet, base+avistazAPI+"torrents?"+v.Encode(), nil, head)
		switch se := (*Error)(nil); {
		case avistazStatus(err, http.StatusNotFound) && errors.As(err, &se) && !se.page && !q.feed:
			// How these sites say that nothing was found. A web page or no
			// newest list at all means the API isn't at this address.
			continue
		case avistazStatus(err, http.StatusPreconditionFailed):
			return nil, &Error{Kind: KindLoginRefused, Msg: card.Name + " asks to sign in again", reason: siteReason(err)}
		case err != nil:
			return nil, err
		}
		items, err := parseAvistaz(card.Name, raw)
		if se := (*Error)(nil); errors.As(err, &se) {
			se.Msg = c.siteWords(withoutSession(se.Msg, session))
		}
		items = slices.DeleteFunc(items, func(it Item) bool { return rangeAsOne(it.Title) })
		if err != nil || len(items) > 0 {
			return items, err
		}
	}
	return nil, nil
}

// avistazAsks lists what to ask for q, best first: by the title's id, then by
// name, since many Asian titles lack one of the ids. Their first season is
// mostly named without a season ("Some Drama E05"), so it is asked that way too.
func avistazAsks(q Query) []url.Values {
	kind := "1"
	switch {
	case q.feed:
		return []url.Values{{"type": {avistazFeedKind(q.Categories)}}}
	case q.Music:
		kind = "3"
	case q.TV:
		kind = "2"
	}
	id := url.Values{}
	// A number of its own, a date and the last try are only in the name.
	if !q.Music && !q.byName && q.Words == "" && !strings.Contains(q.Episode, "/") {
		switch imdb := fullIMDb(q.IMDb); {
		case imdb != "":
			id.Set("imdb", imdb)
		case q.TMDb > 0:
			id.Set("tmdb", strconv.Itoa(q.TMDb))
		case q.TV && q.TVDB > 0:
			id.Set("tvdb", strconv.Itoa(q.TVDB))
		}
	}
	bare := q
	bare.Title, bare.Year = "", 0
	number := strings.TrimSpace(siteText(bare)) // S01E05, S01 or nothing
	special := ""
	if n, err := strconv.Atoi(q.Episode); err == nil && q.TV && q.Season == 0 {
		special = fmt.Sprintf("S00E%02d", n)
	}
	noSeason := ""
	if q.TV && strings.HasPrefix(number, "S01E") {
		noSeason = strings.TrimPrefix(number, "S01")
	}
	var out []url.Values
	add := func(text string, byID bool) {
		ask := url.Values{"type": {kind}}
		if byID {
			for k := range id {
				ask.Set(k, id.Get(k))
			}
		}
		if text != "" {
			ask.Set("search", text)
		}
		out = append(out, ask)
	}
	byID := len(id) > 0
	if byID {
		if special != "" {
			add(special, true)
		}
		add(number, true)
		if noSeason != "" {
			add(noSeason, true)
		}
	}
	name := siteText(q)
	if special != "" {
		name += " " + special
	}
	if !q.Music && textQuery(Query{Title: q.Title}) == "" {
		name = "" // a number or a year alone names nothing
	}
	if name != "" && (!byID || noSeason == "") {
		add(name, false)
	}
	if name != "" && special != "" && !byID {
		add(strings.TrimSuffix(name, " "+special), false)
	}
	if name != "" && noSeason != "" {
		add(strings.TrimSuffix(name, number)+noSeason, false)
	}
	return out
}

// avistazFeedKind is the kind of the newest list: the one the Source's
// categories name, or all.
func avistazFeedKind(categories []int) string {
	kind := "0"
	for _, n := range categories {
		k := map[int]string{2: "1", 5: "2", 3: "3"}[n/1000]
		if k == "" || kind != "0" && kind != k {
			return "0"
		}
		kind = k
	}
	return kind
}

type avistazRow struct {
	URL       string          `json:"url"`
	Download  string          `json:"download"`
	FileName  string          `json:"file_name"`
	Title     string          `json:"release_title"`
	InfoHash  string          `json:"info_hash"`
	Size      looseValue      `json:"file_size"`
	Files     looseValue      `json:"file_count"`
	Seeders   looseValue      `json:"seed"`
	Leechers  looseValue      `json:"leech"`
	Created   string          `json:"created_at_iso"`
	DownCount looseValue      `json:"download_multiply"`
	UpCount   looseValue      `json:"upload_multiply"`
	Audio     json.RawMessage `json:"audio"`
	IDs       json.RawMessage `json:"movie_tv"`
}

// parseAvistaz reads a result list. Each row, and its ids and languages, are
// read apart, so one of another shape never loses the list.
func parseAvistaz(name string, body []byte) ([]Item, error) {
	var a struct {
		Data []json.RawMessage `json:"data"`
	}
	unread := &Error{Kind: KindBroken, Msg: name + " answered with something that is not its result list"}
	if err := json.Unmarshal(body, &a); err != nil || a.Data == nil {
		if passwordField.Match(body) {
			return nil, &Error{Kind: KindLoginRefused, Msg: name + " asks to sign in again"}
		}
		if why := jsonReason(body); why != "" {
			return nil, &Error{Kind: KindBroken, Msg: name + " says: " + why}
		}
		return nil, unread
	}
	out := make([]Item, 0, len(a.Data))
	for _, raw := range a.Data {
		var x avistazRow
		if json.Unmarshal(raw, &x) != nil {
			continue
		}
		it := Item{Title: strings.TrimSpace(x.FileName), Link: x.Download, InfoURL: webLink(x.URL), GUID: x.URL, Protocol: "torrent",
			Size: x.Size.num(), Files: int(x.Files.num()), Seeders: x.Seeders.count()}
		if x.UpCount.num() >= 2 {
			it.addFlag(mediafiles.FlagDoubleUpload)
		}
		if it.Title == "" {
			it.Title = strings.TrimSpace(x.Title)
		}
		if it.Title == "" || it.Link == "" {
			continue
		}
		if it.GUID == "" {
			it.GUID = it.Link
		}
		if h := strings.ToLower(x.InfoHash); releasename.ValidInfoHash(h) {
			it.InfoHash = h
		}
		if l := x.Leechers.count(); it.Seeders != nil && l != nil {
			it.Peers = intPtr(*it.Seeders + *l)
		}
		if t, err := time.Parse(time.RFC3339Nano, x.Created); err == nil {
			it.Published = t.UTC()
		}
		if f, err := strconv.ParseFloat(x.DownCount.raw, 64); err == nil && f == 0 {
			it.addFlag(mediafiles.FlagFreeleech)
		}
		var ids struct {
			IMDb looseValue `json:"imdb"`
			TMDb looseValue `json:"tmdb"`
			TVDB looseValue `json:"tvdb"`
		}
		if json.Unmarshal(x.IDs, &ids) == nil {
			it.TMDb, it.TVDB = int(ids.TMDb.num()), int(ids.TVDB.num())
			if n := ids.IMDb.num(); n > 0 {
				it.IMDb = strconv.FormatInt(n, 10)
			}
		}
		var audio []struct {
			Language string `json:"language"`
		}
		if json.Unmarshal(x.Audio, &audio) == nil {
			for _, t := range audio {
				it.Languages = addLanguages(it.Languages, t.Language)
			}
		}
		out = append(out, it)
	}
	if len(out) == 0 && len(a.Data) > 0 {
		return nil, unread
	}
	return out, nil
}
