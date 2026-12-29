package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
)

// open loads each card of a list it can. A card of a newer format is skipped,
// so one list serves older installs.
func open(raw []byte) (map[string]*Card, error) {
	var x struct {
		Cards []json.RawMessage `json:"cards"`
	}
	if err := json.Unmarshal(raw, &x); err != nil {
		return nil, fmt.Errorf("the list: %w", err)
	}
	out := map[string]*Card{}
	for _, one := range x.Cards {
		var head struct {
			ID     string `json:"id"`
			Format int    `json:"format"`
			Uses   string `json:"uses"`
		}
		if json.Unmarshal(one, &head) == nil && head.Format > Version {
			continue
		}
		// On a card that only names a type, a key this version doesn't know is
		// left out, not the whole site: a later version can add one. On a card
		// with its own reader it could change what a value means, so that card
		// is skipped.
		c, err := parse(one, head.Uses == "")
		if err != nil {
			log.Printf("site cards: %s: %v", head.ID, err)
			continue
		}
		if out[c.ID] != nil {
			log.Printf("site cards: %s is on the list twice; the first one is used", c.ID)
			continue
		}
		out[c.ID] = c
	}
	return out, nil
}

// UseForTest puts m over the cards in use until the returned func is called.
func UseForTest(m map[string]*Card) (restore func()) {
	all := map[string]*Card{}
	for id, c := range Current() {
		all[id] = c
	}
	for id, c := range m {
		all[id] = c
	}
	old, was := current.Swap(&all), fresh.Swap(true)
	return func() {
		current.Store(old)
		fresh.Store(was)
	}
}

// EmptyForTest is a new install with no list, until the returned func is called.
func EmptyForTest() (restore func()) {
	old, n, was := current.Swap(nil), currentCounter.Swap(0), fresh.Swap(false)
	return func() {
		fresh.Store(was)
		current.Store(old)
		currentCounter.Store(n)
	}
}

// LookForTest looks at the address now, however new the last look is.
func (u *Updater) LookForTest() <-chan struct{} { return u.look(context.Background(), 0) }
