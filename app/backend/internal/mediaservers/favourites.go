package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Jellyfin and Emby favourites: neither has a watchlist and both can only mark
// what they hold, so a requested movie or show becomes the requester's
// favourite once it is on the server. Each title is handled once, so a
// favourite the person takes off stays off; one they had already is never
// taken away.

// Favourite is one requested title that arrived for a person who wants it
// marked.
type Favourite struct {
	UserID, AskID, TitleID int64
}

// Favourites is what the Requests tell the media servers about favourites.
type Favourites struct {
	// Wanted lists the requested titles to mark.
	Wanted func(ctx context.Context) ([]Favourite, error)
	// Still is another request of the person for the title, or 0.
	Still func(ctx context.Context, userID, titleID, askID int64) (int64, error)
}

// FavouritePass marks the wanted titles that are on a Jellyfin or Emby server
// now. One that is not there yet is tried again on the next pass.
func (l *Linker) FavouritePass(ctx context.Context) error {
	ctx = background(ctx)
	if l.Favs.Wanted == nil {
		return nil
	}
	l.favouring.Lock()
	defer l.favouring.Unlock()
	want, err := l.Favs.Wanted(ctx)
	if err != nil || len(want) == 0 {
		return err
	}
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range ms {
		if m.TokenSecretID == nil || (m.Kind != "jellyfin" && m.Kind != "emby") {
			continue
		}
		// One person's refusal (an account of another server) never holds
		// back the others.
		for _, f := range want {
			if err := l.favourite(ctx, m, f); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				log.Printf("media servers: %s: favourite: %v", m.Name, err)
				errs = append(errs, fmt.Errorf("%s: %w", m.Name, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (l *Linker) favourite(ctx context.Context, m domain.MediaServer, f Favourite) error {
	db := l.Store.Read()
	done, err := favouriteDone(ctx, db, f.UserID, m.ID, f.TitleID)
	if err != nil || done {
		return err
	}
	links, err := accounts.LinksOfPerson(ctx, db, f.UserID)
	if err != nil {
		return err
	}
	var mine []string
	for _, k := range links {
		if k.Provider == m.Kind {
			mine = append(mine, k.ExtID)
		}
	}
	if len(mine) == 0 {
		return nil
	}
	var t mediafiles.Title
	if err := mediafiles.LoadTitle(ctx, db, f.TitleID, &t); err != nil {
		return err
	}
	ids := showIDs(t.TrustedIDs())
	if len(ids) == 0 {
		return nil
	}
	item, _, err := l.findItem(ctx, m, t.Kind, ids)
	if err != nil || item == "" {
		return err
	}
	account, had, err := l.favouriteAccount(ctx, m, mine, item)
	if err != nil || account == "" {
		return err
	}
	if !had {
		if _, err := l.do(ctx, m, http.MethodPost, favouritePath(account, item), nil); err != nil {
			return err
		}
	}
	return saveFavourite(ctx, l.Store, favouriteRow{f.UserID, m.ID, f.TitleID, f.AskID, account, item, !had}, time.Now().UTC())
}

// favouriteAccount is the person's account on this server that sees the item,
// and whether it is its favourite already. A link names only the kind of
// server, so with two Jellyfin servers an account the server refuses belongs
// to the other one. "" means none can see it yet.
func (l *Linker) favouriteAccount(ctx context.Context, m domain.MediaServer, accounts []string, item string) (string, bool, error) {
	for _, account := range accounts {
		// Read as that account: a library they may not see answers nothing.
		b, err := l.do(ctx, m, http.MethodGet, "/Users/"+url.PathEscape(account)+"/Items?Ids="+url.QueryEscape(item), nil)
		if err != nil {
			if ctx.Err() != nil {
				return "", false, ctx.Err()
			}
			continue
		}
		var got struct {
			Items []struct {
				UserData struct {
					IsFavorite bool `json:"IsFavorite"`
				} `json:"UserData"`
			} `json:"Items"`
		}
		if err := json.Unmarshal(b, &got); err != nil {
			return "", false, errors.New("the server's answer was not an item list")
		}
		if len(got.Items) > 0 {
			return account, got.Items[0].UserData.IsFavorite, nil
		}
	}
	return "", false, nil
}

func favouritePath(account, item string) string {
	return "/Users/" + url.PathEscape(account) + "/FavoriteItems/" + url.PathEscape(item)
}

// Unfavourite takes back what a turned-down or removed request marked, unless
// the person still asks for that title another way. Problems are only logged.
func (l *Linker) Unfavourite(ctx context.Context, askID int64, users []int64) {
	l.favouring.Lock()
	defer l.favouring.Unlock()
	// The time limit starts here: a long pass may hold the lock first.
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for _, u := range users {
		if err := l.unfavourite(ctx, askID, u); err != nil {
			log.Printf("media servers: favourite: ask %d, user %d: %v", askID, u, err)
		}
	}
}

func (l *Linker) unfavourite(ctx context.Context, askID, userID int64) error {
	rows, err := favouritesOfAsk(ctx, l.Store.Read(), userID, askID)
	if err != nil || len(rows) == 0 {
		return err
	}
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range rows {
		var other int64
		if l.Favs.Still != nil {
			if other, err = l.Favs.Still(ctx, userID, r.title, askID); err != nil {
				return err
			}
		}
		if other != 0 {
			errs = append(errs, moveFavourite(ctx, l.Store, r, other))
			continue
		}
		for _, m := range ms {
			if m.ID == r.server && r.marked && m.TokenSecretID != nil {
				_, err := l.do(ctx, m, http.MethodDelete, favouritePath(r.account, r.item), nil)
				errs = append(errs, err)
			}
		}
		errs = append(errs, dropFavourite(ctx, l.Store, r))
	}
	return errors.Join(errs...)
}
