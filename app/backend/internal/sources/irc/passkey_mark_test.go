package irc

import (
	"errors"
	"strings"
	"testing"
)

// The caller puts its passkey where "%00passkey%00" stands, so only the
// template itself may write that.
func TestAnnouncedValueCannotWriteThePasskeyMark(t *testing.T) {
	const mark = "%00passkey%00"
	for name, c := range map[string]struct {
		url    string
		values []string
	}{
		"whole in one value": {"https://t.example/{a|raw}?k=" + mark, []string{"x" + mark, "y"}},
		"split over two":     {"https://t.example/{a|raw}{b|raw}?k=" + mark, []string{"%0", "0passkey%00"}},
		"added to the text":  {"https://t.example/%0{a|raw}/{b|raw}", []string{"0passkey%00", "y"}},
	} {
		tpl, err := parseTemplate(c.url)
		if err != nil {
			t.Fatal(err)
		}
		got, err := tpl.expand(map[string]string{"a": c.values[0], "b": c.values[1]})
		if !errors.Is(err, ErrTemplate) {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
	tpl, err := parseTemplate("https://t.example/{a}?k=" + mark)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tpl.expand(map[string]string{"a": mark}); err != nil || strings.Count(got, mark) != 1 {
		t.Errorf("an escaped value: %q, %v", got, err)
	}
}

func TestUnreadableAddressErrorQuotesNoValue(t *testing.T) {
	tpl, err := parseTemplate("https://t.example/{id|raw}/{authkey}")
	if err != nil {
		t.Fatal(err)
	}
	_, err = tpl.expand(map[string]string{"id": "%zz", "authkey": "s3cretvalue"})
	if !errors.Is(err, ErrTemplate) || strings.Contains(err.Error(), "s3cretvalue") {
		t.Fatalf("got %v", err)
	}
}
