//go:build js && wasm

package main

import "testing"

// The page opens the server's own pages in its tab and web pages in a new one, and nothing else: a link from a
// feed may be anything.
func TestOpenURLTakesOnlyPagesAndWebAddresses(t *testing.T) {
	for url, want := range map[string][2]string{
		"/":                         {"/", ""},
		"/news-flow/":               {"/news-flow/", ""},
		"https://example.com/a?x&y": {"", "https://example.com/a?x&y"},
		"http://example.com/":       {"", "http://example.com/"},
		"//elsewhere.example/x":     {"", ""},
		"/\\elsewhere.example/x":    {"", ""},
		"javascript:alert(1)":       {"", ""},
		"file:///etc/hosts":         {"", ""},
		"https://u:p@example.com/":  {"", ""},
		"https:///nohost":           {"", ""},
		"":                          {"", ""},
	} {
		if path, web := openTarget(url); path != want[0] || web != want[1] {
			t.Errorf("%q: the tab goes to %q and a new one to %q, want %q and %q", url, path, web, want[0], want[1])
		}
	}
}
