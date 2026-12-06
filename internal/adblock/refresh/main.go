// Command refresh rebuilds internal/server/testdata/blocklist.txt, the trimmed filter-list
// snapshot that internal/server/assets_test.go checks the UI's file paths against.
//
//	go run ./internal/adblock/refresh
//
// It downloads EasyPrivacy, EasyList and uBlock Origin's privacy list, keeps only the blocking
// rules that could match a first-party request to localhost for a script, stylesheet, image,
// font, XHR/fetch or the page itself, and writes them sorted and de-duplicated.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"tradecraft/internal/adblock"
)

var sources = []string{
	"https://easylist.to/easylist/easyprivacy.txt",
	"https://easylist.to/easylist/easylist.txt",
	"https://ublockorigin.github.io/uAssets/filters/privacy.txt",
}

// Request types the UI makes to its own origin.
var types = []string{"script", "stylesheet", "image", "font", "xmlhttprequest", "other", "document"}

// A pattern that spells out a host or scheme ("example.com/ads", "http://", "|https:") needs a
// request to that host. The UI's requests all go to localhost, so such a rule can't match.
var hostLiteral = regexp.MustCompile(`(?i)://|^\|?https?:|[a-z0-9-]\.(?:com|net|org|io|info|biz|co|ru|cn|de|uk|tv|me|us|eu|fr|jp|br|in|it|nl|pl|se|ch|es|ca|au|xyz|top|site|online|club|cc|ws|to|ly|fm|im|gg)(?:[/^:*?|]|$)`)

// namesAHost reports whether a URL pattern needs a particular host or scheme to match.
func namesAHost(p string) bool {
	if len(p) > 2 && p[0] == '/' && p[len(p)-1] == '/' {
		// A /regex/ rule: one that spells out http(s) is written against a full URL.
		return strings.Contains(p, "http")
	}
	return hostLiteral.MatchString(p)
}

func main() {
	out := flag.String("out", "internal/server/testdata/blocklist.txt", "snapshot file to write")
	flag.Parse()

	kept := map[string]bool{}
	var sourceNotes []string
	total := 0
	for _, url := range sources {
		lines, version, err := fetch(url)
		if err != nil {
			fmt.Fprintln(os.Stderr, "refresh:", err)
			os.Exit(1)
		}
		n := 0
		for _, line := range lines {
			total++
			r, ok := adblock.Parse(line)
			if !ok || !r.AppliesTo(types...) || namesAHost(patternOf(r)) {
				continue
			}
			if !kept[r.Raw] {
				kept[r.Raw] = true
				n++
			}
		}
		sourceNotes = append(sourceNotes, fmt.Sprintf("!   %s (%s)", url, version))
		fmt.Printf("%s: %d lines, %d new rules kept\n", url, len(lines), n)
	}

	rules := make([]string, 0, len(kept))
	for r := range kept {
		rules = append(rules, r)
	}
	sort.Strings(rules)

	f, err := os.Create(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "refresh:", err)
		os.Exit(1)
	}
	w := bufio.NewWriter(f)
	fmt.Fprintf(w, "! Content-blocker filter snapshot for TradeCraft's asset-name test.\n")
	fmt.Fprintf(w, "! Generated %s by: go run ./internal/adblock/refresh\n", time.Now().UTC().Format("2006-01-02"))
	fmt.Fprintf(w, "! Sources:\n%s\n", strings.Join(sourceNotes, "\n"))
	fmt.Fprintf(w, "! Trimmed from %d lines to %d rules. Kept: blocking rules whose pattern is not\n", total, len(rules))
	fmt.Fprintf(w, "! anchored to a domain (||) and does not spell out a host, that are not limited to\n")
	fmt.Fprintf(w, "! named sites (domain=) or third-party requests, and apply to script, stylesheet,\n")
	fmt.Fprintf(w, "! image, font, xmlhttprequest, other or document requests. Dropped: comments,\n")
	fmt.Fprintf(w, "! cosmetic rules, @@ exceptions, and rules with options that don't block a request\n")
	fmt.Fprintf(w, "! (redirect, csp, removeparam, replace, badfilter...). Rules are copied verbatim.\n")
	for _, r := range rules {
		fmt.Fprintln(w, r)
	}
	if err := w.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, "refresh:", err)
		os.Exit(1)
	}
	f.Close()
	fi, _ := os.Stat(*out)
	fmt.Printf("wrote %s: %d rules, %d bytes\n", *out, len(rules), fi.Size())
}

// patternOf returns the URL pattern part of a rule line, without its $options.
func patternOf(r *adblock.Rule) string {
	p := r.Raw
	if len(p) > 2 && p[0] == '/' {
		if i := strings.LastIndex(p, "/$"); i > 0 {
			return p[:i+1]
		}
		if p[len(p)-1] == '/' {
			return p
		}
	}
	if i := strings.LastIndex(p, "$"); i >= 0 {
		return p[:i]
	}
	return p
}

func fetch(url string) (lines []string, version string, err error) {
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("%s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	version = "no version header"
	for _, l := range strings.Split(string(body), "\n") {
		l = strings.TrimRight(l, "\r")
		if strings.HasPrefix(l, "! Version:") {
			version = "version " + strings.TrimSpace(strings.TrimPrefix(l, "! Version:"))
		} else if strings.HasPrefix(l, "! Last modified:") && version == "no version header" {
			version = "last modified " + strings.TrimSpace(strings.TrimPrefix(l, "! Last modified:"))
		}
		lines = append(lines, l)
	}
	return lines, version, nil
}
