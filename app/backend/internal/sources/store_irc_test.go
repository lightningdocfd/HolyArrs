package sources

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/irc"
)

func TestIRCStoreRoundTrip(t *testing.T) {
	_, s := ircRig(t)
	ctx := context.Background()
	by := domain.System
	var net IRCNetwork
	var ch IRCChannel
	var rule IRCRule
	ref := int64(5)
	err := s.Write(ctx, func(tx *sql.Tx) error {
		net = IRCNetwork{Name: "Net", Server: "irc.example.org:6697", TLS: true, Nick: "holy", Enabled: true, State: "idle", ServerPasswordRef: &ref}
		if _, err := insertIRCNetworkTx(tx, &net, by); err != nil {
			return err
		}
		ch = IRCChannel{NetworkID: net.ID, Name: "#a", Enabled: true}
		if _, err := insertIRCChannelTx(tx, &ch, by); err != nil {
			return err
		}
		src := domain.Source{Name: "R (IRC)", Protocol: "torrent", Format: "irc", URL: "https://t.example", Kinds: []string{}, Categories: map[string][]int{},
			State: "enabled", Extra: map[string]string{}, Tags: []string{}, MultiLanguages: []string{}, NoLanguageLanguages: []string{}}
		sid, err := database.Insert(tx, "sources", &src, by)
		if err != nil {
			return err
		}
		rule = IRCRule{NetworkID: net.ID, SourceID: sid, Name: "R", Enabled: true, Freeleech: "only", Categories: []string{"Movies*"}, ExcludeCategories: []string{}, Definition: irc.Rule{Name: "R", Channels: []string{"#a"}, URL: "https://t.example/{id}"}}
		_, err = insertIRCRuleTx(tx, &rule, by)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	db := s.Read()
	got, err := getIRCNetwork(ctx, db, net.ID)
	if err != nil || got.Name != "Net" || got.ServerPasswordRef == nil || *got.ServerPasswordRef != 5 || got.NickServPasswordRef != nil || !got.TLS || got.LastEventAt != nil {
		t.Fatalf("network %+v %v", got, err)
	}
	if list, err := listIRCNetworks(ctx, db); err != nil || len(list) != 1 {
		t.Fatalf("networks %v %v", list, err)
	}
	if chans, err := listIRCChannels(ctx, db, net.ID); err != nil || len(chans) != 1 || chans[0].Name != "#a" || chans[0].Joined {
		t.Fatalf("channels %v %v", chans, err)
	}
	gr, err := getIRCRule(ctx, db, rule.ID)
	if err != nil || gr.Definition.URL != "https://t.example/{id}" || len(gr.Definition.Channels) != 1 || gr.SourceID != rule.SourceID ||
		gr.Freeleech != "only" || len(gr.Categories) != 1 || gr.Categories[0] != "Movies*" || gr.ExcludeCategories == nil || len(gr.ExcludeCategories) != 0 {
		t.Fatalf("rule %+v %v", gr, err)
	}
	if all, err := listIRCRules(ctx, db, 0); err != nil || len(all) != 1 {
		t.Fatalf("all rules %v %v", all, err)
	}
	if none, err := listIRCRules(ctx, db, net.ID+1); err != nil || len(none) != 0 {
		t.Fatalf("rules of another network %v %v", none, err)
	}

	now := time.Now().UTC()
	err = s.Write(ctx, func(tx *sql.Tx) error {
		if n, err := ircNetworksNamed(ctx, tx, "NET", 0); err != nil || n != 1 {
			t.Errorf("name count %d %v", n, err)
		}
		if n, err := ircNetworksNamed(ctx, tx, "NET", net.ID); err != nil || n != 0 {
			t.Errorf("name count ignoring itself %d %v", n, err)
		}
		if n, err := ircChannelsNamed(ctx, tx, net.ID, "#A", 0); err != nil || n != 1 {
			t.Errorf("channel count %d %v", n, err)
		}
		if n, err := ircRulesNamed(ctx, tx, net.ID, "r", 0); err != nil || n != 1 {
			t.Errorf("rule count %d %v", n, err)
		}
		if err := setIRCNetworkState(ctx, tx, net.ID, "connected", "", now); err != nil {
			return err
		}
		if err := setIRCChannelState(ctx, tx, ch.ID, true, ""); err != nil {
			return err
		}
		return noteIRCAnnounce(ctx, tx, rule.ID, now, "bad line")
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ = getIRCNetwork(ctx, db, net.ID)
	gc, _ := getIRCChannel(ctx, db, ch.ID)
	gr, _ = getIRCRule(ctx, db, rule.ID)
	if got.State != "connected" || got.ConnectedAt == nil || !gc.Joined || gr.LastAnnounceAt == nil || gr.LastError != "bad line" {
		t.Fatalf("state writes: %+v %+v %+v", got, gc, gr)
	}
	// A state write does not undo an edit made at the same time.
	err = s.Write(ctx, func(tx *sql.Tx) error {
		got.Nick = "renamed"
		if err := updateIRCNetworkTx(tx, &got, by); err != nil {
			return err
		}
		return setIRCNetworkState(ctx, tx, net.ID, "failed", "x", now)
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ = getIRCNetwork(ctx, db, net.ID); got.Nick != "renamed" || got.State != "failed" {
		t.Fatalf("after update %+v", got)
	}
	// Deleting the network takes its channels and rules; the Source stays for Remove.
	err = s.Write(ctx, func(tx *sql.Tx) error { return deleteIRCNetworkTx(ctx, tx, net.ID) })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := getIRCChannel(ctx, db, ch.ID); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("channel after network: %v", err)
	}
	if _, err := getIRCRule(ctx, db, rule.ID); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("rule after network: %v", err)
	}
}
