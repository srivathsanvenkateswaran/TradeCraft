package adblock

import "testing"

func TestMatch(t *testing.T) {
	const base = "http://localhost:3777"
	tests := []struct {
		name string
		rule string
		path string
		typ  string
		want bool
	}{
		{"plain path substring", "/quant.js", "/lib/quant.js", "script", true},
		{"substring in the middle", "/quant.js", "/lib/quant.js?v=2", "script", true},
		{"similar name is fine", "/quant.js", "/lib/robustness.js", "script", false},
		{"suffix of a longer name", "/quant.js", "/lib/myquant.js", "script", false},
		{"pageview", "/pageview.js", "/js/pageview.js", "script", true},
		{"event tracking", "/event-tracking.js", "/lib/event-tracking.js", "script", true},
		{"wildcard", "/track*.js", "/js/tracker-v2.js", "script", true},
		{"wildcard needs the rest", "/track*.js", "/js/tracker-v2.css", "stylesheet", false},
		{"separator at end of URL", "/api/track^", "/api/track", "xmlhttprequest", true},
		{"separator before query", "/api/track^", "/api/track?x=1", "xmlhttprequest", true},
		{"separator is not a letter", "/api/track^", "/api/tracker", "xmlhttprequest", false},
		{"start anchor", "|http://localhost:3777/ads", "/ads/x.js", "script", true},
		{"start anchor misses a later match", "|http://localhost:3777/ads", "/lib/ads/x.js", "script", false},
		{"end anchor", "x.js|", "/lib/x.js", "script", true},
		{"end anchor misses a query", "x.js|", "/lib/x.js?v=1", "script", false},
		{"domain anchor on another host", "||tracker.example^", "/lib/x.js", "script", false},
		{"domain anchor on localhost", "||localhost^", "/lib/x.js", "script", true},
		{"case-insensitive by default", "/QUANT.JS", "/lib/quant.js", "script", true},
		{"match-case", "/QUANT.JS$match-case", "/lib/quant.js", "script", false},
		{"regex", `/\/quant\d?\.js/`, "/lib/quant2.js", "script", true},
		{"third-party only skips first party", "/quant.js$third-party", "/lib/quant.js", "script", false},
		{"3p alias", "/quant.js$3p", "/lib/quant.js", "script", false},
		{"first-party only matches", "/quant.js$~third-party", "/lib/quant.js", "script", true},
		{"1p alias", "/quant.js$1p", "/lib/quant.js", "script", true},
		{"type option matches", "/quant.js$script", "/lib/quant.js", "script", true},
		{"type option skips other types", "/quant.js$image", "/lib/quant.js", "script", false},
		{"negated type", "/quant.js$~script", "/lib/quant.js", "script", false},
		{"negated type other", "/quant.js$~image", "/lib/quant.js", "script", true},
		{"several types", "/quant.js$image,script", "/lib/quant.js", "script", true},
		{"xhr alias", "/api/track$xhr", "/api/track", "xmlhttprequest", true},
		{"site-restricted rule", "/quant.js$domain=example.com", "/lib/quant.js", "script", false},
		{"rule excluding sites still applies", "/quant.js$domain=~example.com", "/lib/quant.js", "script", true},
		{"untyped rule leaves the page alone", "/index", "/index.html", "document", false},
		{"document rule blocks the page", "/index$document", "/index.html", "document", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, ok := Parse(tt.rule)
			if !ok {
				t.Fatalf("Parse(%q) rejected a blocking rule", tt.rule)
			}
			got := r.Match(Request{URL: base + tt.path, Type: tt.typ})
			if got != tt.want {
				t.Errorf("%q against %s (%s): got %v, want %v", tt.rule, tt.path, tt.typ, got, tt.want)
			}
		})
	}
}

func TestParseSkipsWhatItDoesNotModel(t *testing.T) {
	for _, line := range []string{
		"", "! a comment", "[Adblock Plus 1.1]",
		"##.ad-banner", "example.com##.ad", "example.com#@#.ad", "example.com#?#div:has(.ad)",
		"@@/quant.js", "@@||example.com^$script",
		"/quant.js$redirect=noopjs", "/quant.js$csp=script-src 'none'", "/quant.js$removeparam=x",
		"/quant.js$badfilter", "/quant.js$replace=/a/b/,script",
		`/(?=lookahead)x/`,
	} {
		if r, ok := Parse(line); ok {
			t.Errorf("Parse(%q) = %+v, want not ok", line, r)
		}
	}
}

func TestAppliesTo(t *testing.T) {
	tests := []struct {
		rule string
		want bool
	}{
		{"/quant.js", true},
		{"/quant.js$script", true},
		{"/quant.js$image", false},
		{"/quant.js$third-party", false},
		{"/quant.js$domain=example.com", false},
		{"||example.com/quant.js", false},
		{"/quant.js$popup", false},
	}
	for _, tt := range tests {
		r, ok := Parse(tt.rule)
		if !ok {
			t.Fatalf("Parse(%q) failed", tt.rule)
		}
		if got := r.AppliesTo("script"); got != tt.want {
			t.Errorf("AppliesTo(%q) = %v, want %v", tt.rule, got, tt.want)
		}
	}
}
