package irc

import (
	"errors"
	"testing"
)

func TestTemplateExpand(t *testing.T) {
	vars := map[string]string{"id": "42", "name": "A B&c=d/e", "host": "evil.example", "raw": "x/y z", "dots": ".."}
	tests := []struct {
		name, tpl, want string
		bad             bool
	}{
		{"escaped by default", "https://t.example/dl/{id}/{name}.torrent", "https://t.example/dl/42/A%20B%26c%3Dd%2Fe.torrent", false},
		{"raw", "https://t.example/{raw|raw}", "", true}, // raw value has a space
		{"raw ok", "https://t.example/{id|raw}", "https://t.example/42", false},
		{"missing var rejected", "https://t.example/{nope}x", "", true},
		{"dot segment escaped", "https://t.example/{dots}", "https://t.example/%2E%2E", false},
		{"http allowed", "http://t.example/{id}", "http://t.example/42", false},
		{"variable cannot supply host", "https://{host}/x", "https://evil.example/x", false},
		{"no scheme", "t.example/{id}", "", true},
		{"ftp refused", "ftp://t.example/{id}", "", true},
		{"no host", "https:///{id}", "", true},
		{"variable alone cannot make scheme", "{name}", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tp, err := parseTemplate(tc.tpl)
			if err != nil {
				t.Fatal(err)
			}
			got, err := tp.expand(vars)
			if tc.bad {
				if err == nil {
					t.Fatalf("want error, got %q", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestParseTemplateErrors(t *testing.T) {
	for _, s := range []string{"", "  ", "https://x/{id", "https://x/{}", "https://x/{a b}", "https://x/{a|bad}", "https://x/{a|raw|x}"} {
		if _, err := parseTemplate(s); !errors.Is(err, ErrTemplate) {
			t.Errorf("%q: got %v", s, err)
		}
	}
}
