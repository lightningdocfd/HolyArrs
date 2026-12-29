package cards

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
)

func usesCard(id, head string) string {
	return fmt.Sprintf(`{%s,"id":%q,"name":"X","about":"x","languages":["en"],"kinds":["movie"],"addresses":["https://x.test"],"pacing":{"gap_ms":500,"per_hour":1,"timeout_ms":5000},"maintainers":["t"]}`, head, id)
}

const (
	withKey      = `,"sign_in":{"type":"key"}`
	withPassword = `,"sign_in":{"type":"password"}`
)

func TestUsesCheck(t *testing.T) {
	for head, ok := range map[string]bool{
		`"format":2,"uses":"torznab"` + withKey:                                            true,
		`"format":2,"uses":"newznab"` + withKey:                                            true,
		`"format":2,"uses":"unit3d"` + withKey:                                             true,
		`"format":2,"uses":"torznab","sign_in":{"type":"none"}`:                            true,
		`"format":2,"uses":"rss","feed":"/a?k={key}"` + withKey:                            true,
		`"format":2,"uses":"rss","feed":"/a","sign_in":{"type":"none"}`:                    true,
		`"format":1,"uses":"newznab"` + withKey:                                            false,
		`"format":3,"uses":"newznab"` + withKey:                                            false,
		`"format":2,"uses":"avistaz"` + withPassword:                                       true,
		`"format":2,"uses":"avistaz"` + withKey:                                            false,
		`"format":2,"uses":"torznab"` + withPassword:                                       false,
		`"format":2,"uses":"avistaz","sign_in":{"type":"password","where":"Your profile"}`: true,
		`"format":2,"uses":"avistaz","sign_in":{"type":"password","name":"PID"}`:           false,
		`"format":1,"uses":"avistaz"` + withPassword:                                       false,
		`"format":2,"uses":"avistaz","sign_in":{"type":"password","login":{"path":"/l","user":"u","password":"p","signed_in":"a"}}`: false,
		`"format":2,"uses":"gazelle"` + withKey:                                       false,
		`"format":2` + withKey:                                                        false,
		`"format":2,"uses":"newznab","sign_in":{"type":"cookie"}`:                     false,
		`"format":2,"uses":"unit3d","sign_in":{"type":"none"}`:                        false,
		`"format":2,"uses":"newznab","search":{"path":"/a?q={text}"}` + withKey:       false,
		`"format":2,"uses":"newznab","feed":"/a"` + withKey:                           false,
		`"format":2,"uses":"rss"` + withKey:                                           false,
		`"format":2,"uses":"rss","feed":"/{key}/a?b=1"` + withKey:                     false,
		`"format":2,"uses":"rss","feed":"/a?k={cookie}"` + withKey:                    false,
		`"format":2,"uses":"rss","feed":"/a?k={key}","sign_in":{"type":"none"}`:       false,
		`"format":2,"uses":"torznab","sign_in":{"type":"none","name":"API key"}`:      false,
		`"format":2,"uses":"torznab","later":{"server":"irc.x.test"}` + withKey:       false,
		`"format":2,"uses":"torznab","sign_in":{"type":"key","where":"Profile, API"}`: true,
	} {
		if _, err := Parse([]byte(usesCard("x", head))); (err == nil) != ok {
			t.Errorf("%s: %v", head, err)
		}
	}
}

// A later version may add a key to a card this one reads, or a new type. The
// first site keeps working here, and only the second is left out.
func TestListFromALaterVersion(t *testing.T) {
	list := `{"format":1,"counter":1,"cards":[` +
		usesCard("known", `"format":2,"uses":"torznab","later":{"server":"irc.x.test"}`+withKey) + "," +
		usesCard("new-type", `"format":2,"uses":"gazelle","options":{"a":1}`+withKey) + "," +
		usesCard("new-sign-in", `"format":2,"uses":"torznab","sign_in":{"type":"password"}`) + "," +
		usesCard("new-format", `"format":3,"uses":["torznab"]`) + `]}`
	sum := sha256.Sum256([]byte(list))
	got, err := open([]byte(list), hex.EncodeToString(sum[:]))
	if err != nil || len(got) != 1 || got["known"] == nil {
		t.Fatalf("%v %v", got, err)
	}
}
