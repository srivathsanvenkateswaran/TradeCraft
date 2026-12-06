package server

import (
	"bufio"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"

	"tradecraft/internal/adblock"
	"tradecraft/web"
)

// Content blockers match request URLs against tracker lists, and the match is a substring of
// the path, not a file name: EasyPrivacy blocks "/quant.js" (Quantcast), so web/lib/quant.js
// was blocked, one blocked module import stopped the whole app, and Firefox with uBlock showed
// a blank page. testdata/blocklist.txt is a trimmed snapshot of the generic path rules in
// EasyPrivacy, EasyList and uBlock's privacy list; refresh it with
//
//	go run ./internal/adblock/refresh
//
// The test asks every UI file's URL, and the custom indicator path, whether any rule blocks it.

const origin = "http://localhost:3777"

func loadBlocklist(t *testing.T) []*adblock.Rule {
	t.Helper()
	f, err := os.Open("testdata/blocklist.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rules []*adblock.Rule
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if r, ok := adblock.Parse(sc.Text()); ok {
			rules = append(rules, r)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(rules) < 1000 {
		t.Fatalf("testdata/blocklist.txt parsed to %d rules; it should hold thousands. Regenerate it with go run ./internal/adblock/refresh", len(rules))
	}
	return rules
}

func blockedBy(rules []*adblock.Rule, url, typ string) []string {
	var hits []string
	for _, r := range rules {
		if r.Match(adblock.Request{URL: url, Type: typ}) {
			hits = append(hits, r.Raw)
		}
	}
	return hits
}

func resourceType(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".js", ".mjs":
		return "script"
	case ".css":
		return "stylesheet"
	case ".html":
		return "document"
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".ico":
		return "image"
	case ".woff", ".woff2", ".ttf", ".otf":
		return "font"
	case ".json", ".csv", ".txt":
		return "xmlhttprequest"
	}
	return "other"
}

// The snapshot has to catch the names that actually broke: if it stops matching these, it is
// stale or the matcher is wrong, and the UI-file test below would pass for the wrong reason.
func TestBlocklistCatchesKnownTrackerPaths(t *testing.T) {
	rules := loadBlocklist(t)
	for _, p := range []string{"/lib/quant.js", "/js/pageview.js", "/lib/event-tracking.js"} {
		if hits := blockedBy(rules, origin+p, "script"); len(hits) == 0 {
			t.Errorf("no rule in testdata/blocklist.txt blocks %s", p)
		}
	}
}

func TestUIFilesAreNotBlockedByTrackerLists(t *testing.T) {
	rules := loadBlocklist(t)

	check := func(p, typ string) {
		t.Helper()
		if hits := blockedBy(rules, origin+p, typ); len(hits) > 0 {
			t.Errorf("%s (%s) is blocked by %q; a content blocker would stop the app loading it. Rename the file", p, typ, hits)
		}
	}

	files := 0
	err := fs.WalkDir(web.Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		check("/"+p, resourceType(p))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("no files found in the embedded web UI")
	}

	// The page itself, and custom indicators, which the user names (see routes_custom.go).
	check("/", "document")
	check("/custom/", "script")
	check("/custom/indicator.js?v=1", "script")
}
