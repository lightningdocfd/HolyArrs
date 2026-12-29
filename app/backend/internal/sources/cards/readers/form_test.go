package readers

import (
	"errors"
	"net/url"
	"testing"
)

func pageOf(t *testing.T, raw, kind string) *Page {
	t.Helper()
	at, _ := url.Parse("https://x.test/a/login.php?next=1")
	p, err := ParsePage([]byte(raw), kind, at)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// The form goes out as a browser sends it, in the page's own text encoding.
func TestFormAsABrowserSendsIt(t *testing.T) {
	const form = `<form><input type=password name=other></form><form action="take.php">
<input type=hidden name=tok value="a&amp;b"><input name=user><input type=PASSWORD name=pw><input type=checkbox name=off value=1><input type=checkbox name=on checked>
<input type=radio name=r value=1><input type=radio name=r value=2 checked><select name=s><option value=x>X<option selected>Y</select><input name=dead value=1 disabled>
<input type=submit name=go value=Go><input type=submit name=forgot value=Forgot></form>`
	for kind, pw := range map[string]string{"text/html; charset=windows-1251": "%FF", "text/html; charset=ISO-8859-1": "%26%231103%3B", "": "%D1%8F"} {
		f, err := pageOf(t, form, kind).Form("", "pw")
		if err != nil || f.Action != "https://x.test/a/take.php" {
			t.Fatalf("%q: %v %+v", kind, err, f)
		}
		f.Set("user", "me")
		f.Set("pw", "я")
		if got, want := f.Encode(), "tok=a%26b&user=me&pw="+pw+"&on=on&r=2&s=Y&go=Go"; got != want {
			t.Errorf("%q:\n got %s\nwant %s", kind, got, want)
		}
	}
}

func TestFormOddPages(t *testing.T) {
	if f, err := pageOf(t, `<form><input type=password name=pw></form>`, "").Form("", "pw"); err != nil || f.Action != "https://x.test/a/login.php?next=1" {
		t.Fatalf("no action: %+v %v", f, err)
	}
	for _, raw := range []string{"", "<form></form>", `{"a":1}`, `<form action="%zz"><input type=password name=pw></form>`} {
		if _, err := pageOf(t, raw, "text/html; charset=nonsense").Form("", "pw"); !errors.Is(err, ErrNoForm) {
			t.Errorf("%q: %v", raw, err)
		}
	}
	p := pageOf(t, `<img class=c src="i.php?id=1&amp;x=2"><p class=no> Wrong  <b>name</b></p>`, "")
	if p.Source("img.c") != "https://x.test/a/i.php?id=1&x=2" || p.Text(".no") != "Wrong name" || p.Has("a") || p.Source("p") != "" {
		t.Fatal("page parts")
	}
}
