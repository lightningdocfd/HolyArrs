package cards

import (
	"fmt"
	"testing"
)

func TestPasswordCardCheck(t *testing.T) {
	const good = `"path":"/login.php","user":"u","password":"p","signed_in":"a.out"`
	for login, ok := range map[string]bool{
		good: true,
		good + `,"form":"form#in","submit":"/take.php","check":"/","fields":{"keep":"1"},"code":"c","error":".no"`: true,
		good + `,"picture":"img.c","picture_field":"x"`:                                                            true,
		good + `,"second":"pin","second_name":"PIN"`:                                                               true,
		good + `,"picture":"img.c"`:                                                                                false,
		good + `,"second":"pin"`:                                                                                   false,
		good + `,"submit":"//other.test/in"`:                                                                       false,
		good + `,"submit":"https://other.test/in"`:                                                                 false,
		good + `,"check":"/{cookie}"`:                                                                              false,
		good + `,"error":"p:hover"`:                                                                                false,
		good + `,"unknown":"x"`:                                                                                    false,
		`"path":"/login.php","user":"u","password":"p"`:                                                            false,
		`"user":"u","password":"p","signed_in":"a"`:                                                                false,
	} {
		for format, fine := range map[int]bool{1: false, 2: ok} {
			raw := fmt.Sprintf(`{"format":%d,"id":"x","name":"X","about":"x","languages":["en"],"kinds":["movie"],"private":true,"addresses":["https://x.test"],"pacing":{"gap_ms":500,"per_hour":1,"timeout_ms":5000},"maintainers":["t"],
"sign_in":{"type":"password","login":{%s}},"search":{"path":"/s?q={text}","headers":{"Cookie":"{cookie}"}},"reader":{"type":"json","items":"*","fields":{"title":"n","link":"l"}}}`, format, login)
			if _, err := Parse([]byte(raw)); (err == nil) != fine {
				t.Errorf("format %d %s: %v", format, login, err)
			}
		}
	}
}
