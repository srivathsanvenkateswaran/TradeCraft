package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// The page's own files and the repository's, from this package's folder.
const (
	siteDir  = "../../site"
	repoRoot = "../.."
)

// The recorded release has the first release's 29 files, SHA256SUMS.txt and build-info.json; the
// Mac-only one has what main builds today: the Mac app, the server and the command line.
const (
	fullRelease = "testdata/release.json"
	macRelease  = "testdata/release-mac-only.json"
	unsigned    = "testdata/build-info-unsigned.json"
	signed      = "testdata/build-info-signed.json"
)

func load(t *testing.T, release, info string) *Release {
	t.Helper()
	r, err := LoadRelease(release, info)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// withDocker is the page's extras once the repository ships the compose file and the unit.
func withDocker(t *testing.T) Extras {
	t.Helper()
	raw, err := os.ReadFile("testdata/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return Extras{Compose: string(raw), Unit: true}
}

func render(t *testing.T, r *Release, x Extras) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Render(&buf, filepath.Join(siteDir, "index.html.tmpl"), r, x); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// pages is every variant of the page, by name.
func pages(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"full, unsigned":   render(t, load(t, fullRelease, unsigned), withDocker(t)),
		"full, signed":     render(t, load(t, fullRelease, signed), withDocker(t)),
		"Mac only":         render(t, load(t, macRelease, unsigned), Extras{}),
		"no release":       render(t, nil, Extras{}),
		"no release, both": render(t, nil, withDocker(t)),
	}
}

var (
	hrefRE   = regexp.MustCompile(`href="([^"]*)"`)
	tagRE    = regexp.MustCompile(`<[^>]*>`)
	openTag  = regexp.MustCompile(`<([a-z][a-z0-9]*)\b([^>]*)>`)
	attrRE   = regexp.MustCompile(`\b(src|href|srcset|action|poster|data)="([^"]*)"`)
	noticeRE = regexp.MustCompile(`(?s)<p id="notice">(.*?)</p>`)
	// The one question that names it, and its answer.
	affiliationRE = regexp.MustCompile(`(?s)<details id="faq-affiliation">\s*<summary>(.*?)</summary>\s*<p>(.*?)</p>\s*</details>`)
)

const downloads = "https://github.com/srivathsanvenkateswaran/TradeCraft/releases/download/"

// downloadLinks is every link of page to a file of a release.
func downloadLinks(page string) []string {
	var out []string
	for _, m := range hrefRE.FindAllStringSubmatch(page, -1) {
		if strings.Contains(m[1], "/releases/download/") {
			out = append(out, html.UnescapeString(m[1]))
		}
	}
	return out
}

// section is the element of page with the id, up to the next element that has one of the same kind. The
// page's sections don't nest.
func section(t *testing.T, page, id string) string {
	t.Helper()
	_, rest, ok := strings.Cut(page, `<section id="`+id+`"`)
	if !ok {
		_, rest, ok = strings.Cut(page, `<section class="hero" id="`+id+`"`)
	}
	if !ok {
		t.Fatalf("the page has no section %q", id)
	}
	body, _, ok := strings.Cut(rest, "</section>")
	if !ok {
		t.Fatalf("the section %q doesn't end", id)
	}
	return body
}

// table is the table of all downloads.
func table(t *testing.T, page string) string {
	t.Helper()
	_, rest, ok := strings.Cut(section(t, page, "downloads"), "<table>")
	body, _, ok2 := strings.Cut(rest, "</table>")
	if !ok || !ok2 {
		t.Fatal("the downloads have no table")
	}
	return body
}

func text(fragment string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagRE.ReplaceAllString(fragment, " "))), " ")
}

func TestEveryLinkPointsAtAnAssetOfTheRelease(t *testing.T) {
	for _, release := range []string{fullRelease, macRelease} {
		r := load(t, release, unsigned)
		page := render(t, r, withDocker(t))
		links := downloadLinks(page)
		if len(links) < len(r.Assets) {
			t.Fatalf("%s: %d download links for %d files", release, len(links), len(r.Assets))
		}
		for _, link := range links {
			name, ok := strings.CutPrefix(link, downloads+"v0.1.0/")
			if !ok {
				t.Errorf("%s: %s isn't a file of v0.1.0 of this repository", release, link)
				continue
			}
			if !slices.ContainsFunc(r.Assets, func(a SiteAsset) bool { return a.Name == name }) {
				t.Errorf("%s: the page links %s, which the release doesn't have", release, name)
			}
		}
	}
}

func TestEveryAssetIsInTheTable(t *testing.T) {
	for _, release := range []string{fullRelease, macRelease} {
		r := load(t, release, unsigned)
		table := table(t, render(t, r, Extras{}))
		for _, a := range r.Assets {
			link := `href="` + downloads + "v0.1.0/" + a.Name + `"`
			if n := strings.Count(table, link); n != 1 {
				t.Errorf("%s: the table links %s %d times, want once", release, a.Name, n)
			}
		}
		if !strings.Contains(table, human(r.Assets[0].Size)) {
			t.Errorf("%s: the table doesn't say the first file's size, %s", release, human(r.Assets[0].Size))
		}
	}
}

// With the script off the page is what the HTML says: the button to the full list shows, every choice the
// script would make is hidden, and the table's links are plain links.
func TestWorksWithoutScript(t *testing.T) {
	page := render(t, load(t, fullRelease, unsigned), Extras{})
	var choices, shown int
	for _, m := range openTag.FindAllStringSubmatch(page, -1) {
		if !strings.Contains(m[2], "data-choice") {
			continue
		}
		choices++
		hidden := regexp.MustCompile(`\bhidden\b`).MatchString(m[2])
		switch {
		case strings.Contains(m[2], `data-choice="all"`):
			shown++
			if hidden {
				t.Error("the choice that needs no script is hidden")
			}
		case !hidden:
			t.Errorf("a choice only the script can make is shown without it: <%s%s>", m[1], m[2])
		}
	}
	// One for every system's package (a Mac, two of Windows, two of Linux), the phone's sentence and the list.
	if choices != 7 || shown != 1 {
		t.Errorf("%d choices, %d shown without the script; want 7 and 1", choices, shown)
	}
	all := regexp.MustCompile(`(?s)<[a-z]+[^>]*data-choice="all".*?<a[^>]*href="#downloads"`)
	if !all.MatchString(page) {
		t.Error("the choice without a script has no link to the list of downloads")
	}
	if got := len(downloadLinks(table(t, page))); got != 31 {
		t.Errorf("the table has %d plain links, want 31", got)
	}
	if strings.Contains(page, "<noscript") {
		t.Error("the page has a <noscript>: it is to be whole without one")
	}
}

func TestOnlyAStableRelease(t *testing.T) {
	_, err := LoadRelease("testdata/release-prerelease.json", unsigned)
	if err == nil || !strings.Contains(err.Error(), "pre-release") || !strings.Contains(err.Error(), "v0.1.0-rc.1") {
		t.Errorf("a pre-release gave %v, want a refusal that names it", err)
	}
	draft := filepath.Join(t.TempDir(), "draft.json")
	if err := os.WriteFile(draft, []byte(`{"tagName":"v0.2.0","isDraft":true,"isPrerelease":false,"assets":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRelease(draft, unsigned); err == nil || !strings.Contains(err.Error(), "draft") {
		t.Errorf("a draft gave %v, want a refusal", err)
	}
}

// A release whose build-info.json is of another version isn't put on the page: the signing notes would
// be another build's.
func TestTheBuildInfoIsTheReleases(t *testing.T) {
	other := filepath.Join(t.TempDir(), "release.json")
	raw, err := os.ReadFile(fullRelease)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, bytes.ReplaceAll(raw, []byte("0.1.0"), []byte("0.2.0")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRelease(other, unsigned); err == nil || !strings.Contains(err.Error(), "0.1.0") {
		t.Errorf("build-info.json of 0.1.0 with the release v0.2.0 gave %v, want a refusal", err)
	}
	for _, tag := range []string{"0.1.0", "v0.1", "v0.1.0/..", `v0.1.0"`} {
		bad := filepath.Join(t.TempDir(), "release.json")
		if err := os.WriteFile(bad, []byte(`{"tagName":"`+strings.ReplaceAll(tag, `"`, `\"`)+`","assets":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadRelease(bad, unsigned); err == nil {
			t.Errorf("the tag %q was taken", tag)
		}
	}
}

func TestPageWithoutARelease(t *testing.T) {
	page := render(t, nil, Extras{})
	if links := downloadLinks(page); len(links) != 0 {
		t.Errorf("the page without a release links %v", links)
	}
	if strings.Contains(page, `id="downloads"`) || strings.Contains(page, "<table") {
		t.Error("the page without a release has a download table")
	}
	if strings.Contains(page, "data-choice") {
		t.Error("the page without a release has downloads to choose from")
	}
	source := section(t, page, "source")
	for _, want := range []string{"git clone https://github.com/srivathsanvenkateswaran/TradeCraft.git", "./start.sh", "go.dev/dl"} {
		if !strings.Contains(source, want) {
			t.Errorf("the build-from-source steps lack %q", want)
		}
	}
	if !strings.Contains(text(page), "first release") {
		t.Error("the page doesn't say that the first release is on its way")
	}
	if with := render(t, load(t, fullRelease, unsigned), Extras{}); strings.Contains(with, `id="source"`) {
		t.Error("the page with a release has the page-without-a-release's steps")
	}
}

func TestUnsignedNotesFollowBuildInfo(t *testing.T) {
	const mac, win = "Open Anyway", "Run anyway"
	page := render(t, load(t, fullRelease, unsigned), Extras{})
	for _, c := range []struct {
		os, note string
		want     int
	}{{"macos", mac, 1}, {"windows", win, 2}} {
		// Each choice runs to the next one; the choices of a system's packages come before the others.
		var got int
		for _, choice := range strings.Split(page, "data-choice=")[1:] {
			head, _, _ := strings.Cut(choice, ">")
			if strings.Contains(head, `data-os="`+c.os+`"`) && strings.Contains(choice, c.note) {
				got++
			}
		}
		if got != c.want {
			t.Errorf("%d of the %s choices carry their first-open steps, want %d", got, c.os, c.want)
		}
	}
	if !strings.Contains(page, "System Settings › Privacy &amp; Security") {
		t.Error("the Mac's note doesn't say where Open Anyway is")
	}
	page = render(t, load(t, fullRelease, signed), Extras{})
	for _, note := range []string{mac, win, "nsigned"} {
		if strings.Contains(page, note) {
			t.Errorf("the signed release's page says %q", note)
		}
	}
}

// The footer says NOTICE's sentences on the project's independence, all of them and nothing else.
func TestNoticeIsQuotedWhole(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, "NOTICE"))
	if err != nil {
		t.Fatal(err)
	}
	var want string
	for _, para := range strings.Split(string(raw), "\n\n") {
		if strings.HasPrefix(para, "TradeCraft is an independent project.") {
			want = strings.ReplaceAll(strings.TrimSpace(para), "\n", " ")
		}
	}
	if !strings.HasSuffix(want, `"TradingView" is a trademark of TradingView, Inc.`) {
		t.Fatalf("NOTICE's sentences weren't found: %q", want)
	}
	for name, page := range pages(t) {
		m := noticeRE.FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("%s: the footer has no notice", name)
		}
		if got := html.UnescapeString(m[1]); got != want {
			t.Errorf("%s: the footer says\n%q\nNOTICE says\n%q", name, got, want)
		}
	}
}

func TestNoReferrer(t *testing.T) {
	for name, page := range pages(t) {
		if !strings.Contains(page, `<meta name="referrer" content="no-referrer">`) {
			t.Errorf("%s: the page would tell GitHub where a download's visitor came from", name)
		}
	}
}

// manifest is site/img/MANIFEST: each picture's SHA-256 by its name.
func manifest(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(siteDir, "img", "MANIFEST"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if f := strings.Fields(line); len(f) >= 3 && !strings.HasPrefix(line, "#") {
			out[f[1]] = f[0]
		}
	}
	return out
}

// built is the files of the site as Build writes them for the full release, by their path.
func built(t *testing.T) map[string][]byte {
	t.Helper()
	out := t.TempDir()
	if err := Build(siteDir, out, load(t, fullRelease, unsigned), withDocker(t)); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	err := filepath.WalkDir(out, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		rel, _ := filepath.Rel(out, path)
		files[filepath.ToSlash(rel)] = raw
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// The name is in NOTICE's sentences in the footer, and in the one question that asks whether TradeCraft is
// affiliated with it, whose answer is "No." and the same sentences, whole. It is nowhere else, in what is
// written and in what is deployed, and the only pictures are the app's own, which MANIFEST lists, and the logo.
func TestNoTradingViewBranding(t *testing.T) {
	name := regexp.MustCompile(`(?i)trading\s*view`)
	for variant, page := range pages(t) {
		notice := noticeRE.FindStringSubmatch(page)
		if notice == nil {
			t.Fatalf("%s: no notice to leave out", variant)
		}
		asked := affiliationRE.FindStringSubmatch(page)
		if asked == nil {
			t.Fatalf("%s: no question about the affiliation", variant)
		}
		if got, want := text(asked[2]), "No. "+text(notice[1]); got != want {
			t.Errorf("%s: the answer is %q, want %q", variant, got, want)
		}
		if got := text(asked[1]); !strings.HasPrefix(got, "Is it affiliated with ") {
			t.Errorf("%s: the question is %q", variant, got)
		}
		rest := affiliationRE.ReplaceAllString(noticeRE.ReplaceAllString(page, ""), "")
		if at := name.FindStringIndex(rest); at != nil {
			t.Errorf("%s: the page names it outside the footer's notice: …%s…", variant, rest[max(0, at[0]-60):min(len(rest), at[1]+60)])
		}
	}
	listed := manifest(t)
	files := built(t)
	// Of MANIFEST's pictures the site has the ones its page names: the .jpg copies that only the launcher
	// request uses stay in the repository.
	want := []string{"index.html", "style.css", "pick.js", "favicon.svg", ".nojekyll"}
	for img := range listed {
		if strings.Contains(string(files["index.html"]), "img/"+img) {
			want = append(want, "img/"+img)
		}
	}
	if len(want) != 5+5 {
		t.Errorf("the page names %d of MANIFEST's pictures, want the four it shows (the app in both themes, the four charts, the browser's) and the one a link's preview shows", len(want)-5)
	}
	for path, raw := range files {
		if !slices.Contains(want, path) {
			t.Errorf("the site has %s, which is neither the page's nor in MANIFEST", path)
		}
		if img, ok := strings.CutPrefix(path, "img/"); ok {
			sum := sha256.Sum256(raw)
			if hex.EncodeToString(sum[:]) != listed[img] {
				t.Errorf("%s isn't the picture MANIFEST lists", path)
			}
		}
		if path != "index.html" && !strings.HasPrefix(path, "img/") && name.Match(raw) {
			t.Errorf("%s names it", path)
		}
	}
	for _, path := range want {
		if _, ok := files[path]; !ok {
			t.Errorf("the site lacks %s", path)
		}
	}
	// What is written, too: the template's own words, the stylesheet, the script and its test.
	err := filepath.WalkDir(siteDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(filepath.Base(filepath.Dir(path)), "img") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, ".tmpl") {
			raw = []byte(affiliationRE.ReplaceAllString(noticeRE.ReplaceAllString(string(raw), ""), ""))
		}
		if name.Match(raw) {
			t.Errorf("%s names it", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// The logo is the one the icons are drawn from.
	logo, err := os.ReadFile(filepath.Join(repoRoot, "build/release/icons/tradecraft.svg"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(files["favicon.svg"], logo) {
		t.Error("favicon.svg isn't build/release/icons/tradecraft.svg")
	}
}

// The browser asks nobody but the page's own host for anything: every address it loads by itself is
// relative, the only script is pick.js, nothing is styled or scripted inline, and the page's own policy
// forbids the rest.
func TestNoExternalRequests(t *testing.T) {
	for name, page := range pages(t) {
		var scripts []string
		for _, m := range openTag.FindAllStringSubmatch(page, -1) {
			tag, attrs := m[1], m[2]
			if tag == "a" {
				continue // a link is followed by the visitor, not loaded by the page
			}
			if tag == "script" {
				scripts = append(scripts, attrs)
			}
			if strings.Contains(attrs, "style=") || regexp.MustCompile(`\bon[a-z]+=`).MatchString(attrs) {
				t.Errorf("%s: <%s%s> has an inline style or handler", name, tag, attrs)
			}
			for _, a := range attrRE.FindAllStringSubmatch(attrs, -1) {
				if tag == "link" && (strings.Contains(attrs, `rel="canonical"`)) {
					continue
				}
				for _, part := range strings.Split(a[2], ",") {
					addr := strings.Fields(part + " x")[0]
					if strings.Contains(addr, ":") || strings.HasPrefix(addr, "/") {
						t.Errorf("%s: <%s> loads %s, which isn't relative", name, tag, addr)
					}
				}
			}
		}
		if len(scripts) != 1 || !strings.Contains(scripts[0], `src="pick.js"`) || !strings.Contains(scripts[0], `type="module"`) {
			t.Errorf("%s: the scripts are %q, want pick.js alone, as a module", name, scripts)
		}
		if strings.Contains(page, "<style") || strings.Contains(page, "<iframe") || strings.Contains(page, "<form") {
			t.Errorf("%s: the page has a <style>, an <iframe> or a <form>", name)
		}
		policy := `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src 'self'; style-src 'self'; script-src 'self'; base-uri 'none'; form-action 'none'">`
		if !strings.Contains(page, policy) {
			t.Errorf("%s: the page lacks its content security policy", name)
		}
	}
	for _, f := range []string{"style.css", "pick.js"} {
		raw, err := os.ReadFile(filepath.Join(siteDir, f))
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"@import", "url(", "http://", "https://", "//", "fetch(", "XMLHttpRequest", "sendBeacon", "import("} {
			if f == "pick.js" && bad == "//" {
				continue // its comments
			}
			if strings.Contains(string(raw), bad) {
				t.Errorf("%s has %q", f, bad)
			}
		}
	}
}

// A family the release doesn't have is left out: no choice for it, no row, and a sentence for its
// visitors that sends them to the server.
func TestAFamilyTheReleaseLacksIsLeftOut(t *testing.T) {
	page := render(t, load(t, macRelease, unsigned), Extras{})
	for _, gone := range []string{`data-os="windows"`, `data-os="linux"`, ".msi", ".AppImage", ".deb", "Download for Windows", "Download for Linux", "glibc"} {
		if strings.Contains(page, gone) {
			t.Errorf("the Mac-only release's page has %q", gone)
		}
	}
	for _, want := range []string{`data-os="macos"`, `data-missing="windows"`, `data-missing="linux"`, `data-missing="any"`, "Download for macOS"} {
		if !strings.Contains(page, want) {
			t.Errorf("the Mac-only release's page lacks %q", want)
		}
	}
	full := render(t, load(t, fullRelease, unsigned), Extras{})
	for _, gone := range []string{`data-missing="windows"`, `data-missing="linux"`, `data-missing="macos"`} {
		if strings.Contains(full, gone) {
			t.Errorf("the full release's page has %q", gone)
		}
	}
	for _, want := range []string{"Download for Windows", "Download for Linux", "Download for macOS", ".AppImage", ".pkg.tar.zst"} {
		if !strings.Contains(full, want) {
			t.Errorf("the full release's page lacks %q", want)
		}
	}
}

// The page says how to run Docker and the systemd unit only once the repository ships the compose file
// and the unit, and then shows the compose file itself.
func TestSelfHostingFollowsWhatTheRepositoryShips(t *testing.T) {
	r := load(t, fullRelease, unsigned)
	without := section(t, render(t, r, Extras{}), "self-host")
	for _, gone := range []string{"ocker", "compose", "systemctl", "useradd"} {
		if strings.Contains(without, gone) {
			t.Errorf("without the compose file and the unit the page says %q", gone)
		}
	}
	if !strings.Contains(without, "-host 0.0.0.0") {
		t.Error("the page doesn't say how the server answers other machines")
	}
	x := withDocker(t)
	with := html.UnescapeString(section(t, render(t, r, x), "self-host"))
	if !strings.Contains(with, strings.TrimSpace(x.Compose)) {
		t.Error("the page doesn't show the compose file as it is")
	}
	for _, want := range []string{"docker compose up -d", "docker compose logs", "sudo useradd --system", "sudo systemctl enable --now tradecraft-server"} {
		if !strings.Contains(with, want) {
			t.Errorf("with the compose file and the unit the page lacks %q", want)
		}
	}
	// What the repository ships is what Build finds.
	got, err := FindExtras(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	_, composeErr := os.Stat(filepath.Join(repoRoot, composePath))
	_, unitErr := os.Stat(filepath.Join(repoRoot, unitPath))
	if (got.Compose != "") != (composeErr == nil) || got.Unit != (unitErr == nil) {
		t.Errorf("FindExtras found compose %v and unit %v; the files say %v and %v", got.Compose != "", got.Unit, composeErr == nil, unitErr == nil)
	}
}

// The page names no exchange and no data provider: they are in the README's list, which it links.
func TestNoProviderIsNamed(t *testing.T) {
	names := regexp.MustCompile(`(?i)\b(binance|bybit|blofin|coinbase|kraken|deriv|nasdaq|yahoo|coingecko|forex factory|alpaca|polygon|massive|oanda|finnhub|tiingo|fred|fmp|upstox|angel one|edgar)\b`)
	for name, page := range pages(t) {
		if m := names.FindString(text(page)); m != "" {
			t.Errorf("%s: the page names %s", name, m)
		}
		if !strings.Contains(page, `href="https://github.com/srivathsanvenkateswaran/TradeCraft#where-the-data-comes-from"`) {
			t.Errorf("%s: the page doesn't link the README's list of sources", name)
		}
	}
}

// The pictures are of real markets, and the page says of which moment: the caption's date and time are the
// ones MANIFEST records for the snapshot the pictures were drawn from, and nothing on the page still speaks of
// the made-up symbol or of generated bars. The snapshot itself is never committed; where the file is, as on
// the machine that draws the pictures, its time is MANIFEST's too.
func TestThePicturesMomentIsTheSnapshots(t *testing.T) {
	list, err := os.ReadFile(filepath.Join(siteDir, "img", "MANIFEST"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`taken once at (\d{4}-\d\d-\d\d \d\d:\d\d:\d\d) \(UTC\)`).FindSubmatch(list)
	if m == nil {
		t.Fatal("MANIFEST doesn't say when the snapshot of the pictures' bars was taken")
	}
	taken, err := time.Parse("2006-01-02 15:04:05", string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot, "internal/desktop/shell/testdata/siteshots/snapshot.json"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		t.Fatal(err)
	default:
		var snap struct {
			Taken time.Time `json:"taken"`
		}
		if err := json.Unmarshal(raw, &snap); err != nil {
			t.Fatal(err)
		}
		if !snap.Taken.Equal(taken) {
			t.Errorf("the snapshot here was taken at %s and MANIFEST's pictures are of %s: draw them again", snap.Taken.UTC().Format(time.RFC3339), taken.Format(time.RFC3339))
		}
	}
	stale := regexp.MustCompile(`(?i)\bDEMO\b|generated (bars|symbol)|not real markets`)
	for name, page := range pages(t) {
		if want := taken.Format("2 January 2006, 15:04 UTC"); !strings.Contains(text(page), want) {
			t.Errorf("%s: the caption doesn't say %s, when the snapshot was taken", name, want)
		}
		if m := stale.FindString(page); m != "" {
			t.Errorf("%s: the page still says %q", name, m)
		}
	}
}

// The page's buttons and links take the logo's colour from one variable, which is the tile's colour in the
// logo that build/icons draws the icons from.
func TestTheBrandColourIsTheLogos(t *testing.T) {
	logo, err := os.ReadFile(filepath.Join(repoRoot, "build/release/icons/tradecraft.svg"))
	if err != nil {
		t.Fatal(err)
	}
	tile := regexp.MustCompile(`<rect width="32" height="32" rx="7" fill="(#[0-9a-f]{6})"`).FindSubmatch(logo)
	if tile == nil {
		t.Fatal("the logo has no tile")
	}
	css, err := os.ReadFile(filepath.Join(siteDir, "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	brand := regexp.MustCompile(`--brand:\s*(#[0-9a-f]{6});`).FindAllSubmatch(css, -1)
	if len(brand) != 1 || string(brand[0][1]) != string(tile[1]) {
		t.Errorf("style.css sets --brand %q; want it once, as the logo's %s", brand, tile[1])
	}
	if others := regexp.MustCompile(`(?i)`+string(tile[1])).FindAllIndex(css, -1); len(others) != 1 {
		t.Errorf("style.css writes the logo's colour %d times; want it once, in --brand", len(others))
	}
	for name, page := range pages(t) {
		if n := strings.Count(page, `fill="`+string(tile[1])+`"`); n != 0 {
			t.Errorf("%s: the inline logo writes the colour itself %d times and not from --brand", name, n)
		}
	}
}

func TestHumanSizes(t *testing.T) {
	for size, want := range map[int64]string{265: "265 B", 2871: "2.9 kB", 999_999: "1.0 MB", 9_437_184: "9.4 MB", 41_234_567: "41.2 MB", 1_500_000_000: "1.5 GB"} {
		if got := human(size); got != want {
			t.Errorf("human(%d) = %q, want %q", size, got, want)
		}
	}
}

// A file whose name isn't a program, system and kind of a release is still listed, and nothing is offered
// from it as a system's download.
func TestAnUnknownFileIsListedOnly(t *testing.T) {
	r := load(t, macRelease, unsigned)
	r.Assets = append(r.Assets, parse("tradecraft-0.1.0-haiku-x86_64.hpkg", 123, r.Version), parse("notes.txt", 5, r.Version))
	page := render(t, r, Extras{})
	for _, name := range []string{"tradecraft-0.1.0-haiku-x86_64.hpkg", "notes.txt"} {
		if strings.Count(page, downloads+"v0.1.0/"+name) != 1 {
			t.Errorf("%s isn't linked once", name)
		}
	}
	_, other, ok := strings.Cut(page, `id="downloads-other"`)
	if !ok || !strings.Contains(other, "haiku") || !strings.Contains(other, "notes.txt") {
		t.Error("the two files aren't under Other files, away from the systems' packages")
	}
	if _, err := LoadRelease(writeRelease(t, `{"tagName":"v0.1.0","assets":[{"name":"a b<c>.zip","size":1}]}`), unsigned); err == nil {
		t.Error("a file name with a space and a tag in it was taken")
	}
}

func writeRelease(t *testing.T, js string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "release.json")
	if err := os.WriteFile(path, []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// A picture below the first screen is fetched when the visitor gets near it. Until it has arrived its frame
// has the picture's size, from the width and height in the page, and the app's dark backdrop, so the visitor
// sees a window that is filling in and never an empty box that jumps open. The first picture isn't put off.
// The page shows the app in both of its themes: the light one is the second picture of the first frame, which
// a switch without a script shows, and its backdrop is the light app's.
func TestAPictureThatLoadsLateHasItsSizeAndBackdrop(t *testing.T) {
	css, err := os.ReadFile(filepath.Join(siteDir, "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?s)\.app-dark\s*\{[^}]*background:\s*#0[0-9a-f]{5};`).Match(css) {
		t.Error("style.css gives .app-dark no dark backdrop")
	}
	if !regexp.MustCompile(`(?s)(\.shot img,\s*\.browser img|\.browser img,\s*\.shot img)\s*\{[^}]*height:\s*auto;`).Match(css) {
		t.Error("style.css doesn't keep a picture's proportions")
	}
	if !regexp.MustCompile(`(?s)\.app-light\s*\{[^}]*background:\s*#fff;`).Match(css) {
		t.Error("style.css gives .app-light no light backdrop")
	}
	for _, want := range []string{"#theme-light:checked ~ .dark", "#theme-light:checked ~ .light", ".themes input:focus-visible + label"} {
		if !bytes.Contains(css, []byte(want)) {
			t.Errorf("style.css lacks the theme switch's rule %q", want)
		}
	}
	figure := regexp.MustCompile(`(?s)<figure class="([^"]*)">(.*?)</figure>`)
	img := regexp.MustCompile(`<img\b([^>]*)>`)
	for name, page := range pages(t) {
		var late, first int
		for _, f := range figure.FindAllStringSubmatch(page, -1) {
			for _, m := range img.FindAllStringSubmatch(f[2], -1) {
				for _, want := range []string{` width="`, ` height="`, ` alt="`} {
					if !strings.Contains(m[1], want) {
						t.Errorf("%s: <img%s> has no%s", name, m[1], strings.TrimSuffix(want, `="`))
					}
				}
				if !strings.Contains(m[1], `loading="lazy"`) {
					first++
					continue
				}
				late++
				light := strings.Contains(m[1], "-light.png")
				if !light && !strings.Contains(m[1], "-dark.png") && !strings.Contains(m[1], `src="img/web.png"`) {
					t.Errorf("%s: <img%s> is neither a dark picture nor a light one", name, m[1])
				}
				if backdrop := map[bool]string{false: "app-dark", true: "app-light"}[light]; !slices.Contains(strings.Fields(f[1]), backdrop) {
					t.Errorf("%s: the frame %q of a picture that loads late has no backdrop %s", name, f[1], backdrop)
				}
			}
		}
		if n := len(img.FindAllString(page, -1)); first != 1 || late != 3 || n != 4 {
			t.Errorf("%s: %d pictures, %d at once and %d late in their frames; want 4, 1 and 3", name, n, first, late)
		}
		for _, want := range []string{`src="img/app-dark.png"`, `src="img/app-light.png"`, `<input type="radio" name="theme" id="theme-dark" checked><label for="theme-dark">`,
			`<input type="radio" name="theme" id="theme-light"><label for="theme-light">`} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: the page lacks %s", name, want)
			}
		}
	}
}

// What the page says the app does is what the README says works: the window has had alerts, the strategy
// tester, the screener, the heatmaps and paper trading since stage 4, so no card sends the reader to the
// browser version for them any more. The page still says that the desktop app is a preview and links the
// README's limits, says that alerts wait while the computer sleeps and that no real order is placed, and
// promises no live stock prices.
func TestTheCopyClaimsWhatTheAppDoes(t *testing.T) {
	readme, err := os.ReadFile(filepath.Join(repoRoot, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	// The README's own figures and section names, which the cards repeat.
	for _, want := range []string{"| 15 chart types |", "| 89 built-in indicators, no cap per chart |", "| Drawing toolbar, 17 tools", "| Up to 16 charts at once |",
		"### Alerts", "### Paper trading", "### Strategies and the Strategy Tester", "### Screener and heatmaps", "### News, calendars, events and financials",
		"## Limits", "- No broker connection. Paper trading only, on purpose.", "**Check for updates**"} {
		if !bytes.Contains(readme, []byte(want)) {
			t.Errorf("the README no longer has %q, which the page's copy rests on", want)
		}
	}
	card := regexp.MustCompile(`(?s)<li>(.*?)</li>`)
	for name, page := range pages(t) {
		features := section(t, page, "features")
		if strings.Contains(features, `class="where"`) {
			t.Errorf("%s: a card still says its feature is only in the browser version", name)
		}
		cards := card.FindAllStringSubmatch(features, -1)
		if len(cards) != 9 {
			t.Errorf("%s: %d cards, want 9", name, len(cards))
		}
		said := text(features)
		for _, want := range []string{"15 chart types", "89 built in", "17 tools", "Up to 16 charts", "Alerts", "Strategy tester", "paper trading", "Screener", "News, calendars and financials",
			"The desktop app is a preview", "While it sleeps they wait", "no real order is ever placed"} {
			if !strings.Contains(said, want) {
				t.Errorf("%s: the features lack %q", name, want)
			}
		}
		if !strings.Contains(features, `href="https://github.com/srivathsanvenkateswaran/TradeCraft#limits"`) {
			t.Errorf("%s: the features don't link the README's limits", name)
		}
		data := text(section(t, page, "data"))
		for _, gone := range []string{"names its source", "says when its prices are delayed", "says how fresh", "real-time", "Real-time"} {
			if strings.Contains(data, gone) {
				t.Errorf("%s: the data section says %q", name, gone)
			}
		}
		for _, want := range []string{"The README lists which source is delayed by how much.", "from one exchange", "About 10 minutes delayed.", "daily-first",
			"Intraday history can be today's session only", "not rate limiting your connection", "at most once a day", "credential store"} {
			if !strings.Contains(data, want) {
				t.Errorf("%s: the data section lacks %q", name, want)
			}
		}
		// Nothing on the page gives advice or promises a result, and the footer's sentence stays.
		if n := strings.Count(text(page), "financial advice"); n != 1 {
			t.Errorf("%s: the page says \"financial advice\" %d times, want once, in the footer", name, n)
		}
	}
}

// The questions a trader asks before installing are answered on the page, each one opened by a click or a
// key without a script: whether it is free, where the data comes from, whether one's data is private, whether
// it is affiliated, and whether it can place real trades.
func TestTheQuestions(t *testing.T) {
	for name, page := range pages(t) {
		faq := section(t, page, "faq")
		asked := regexp.MustCompile(`(?s)<details[^>]*>\s*<summary>(.*?)</summary>\s*<p>(.*?)</p>\s*</details>`).FindAllStringSubmatch(faq, -1)
		answers := map[string]string{}
		for _, q := range asked {
			answers[text(q[1])] = text(q[2])
		}
		for q, want := range map[string]string{
			"Is it free?":                    "Yes.",
			"Where does the data come from?": "free public sources",
			"Is my data private?":            "plain files on your computer",
			"Can it place real trades?":      "No.",
		} {
			if !strings.Contains(answers[q], want) {
				t.Errorf("%s: %q is answered %q, want %q in it", name, q, answers[q], want)
			}
		}
		if len(asked) != strings.Count(faq, "<details") {
			t.Errorf("%s: a question isn't a <details> with a <summary> and one paragraph", name)
		}
	}
}

// Every way to install has a card in both states. With a release a system's card links its packages and
// nothing the release lacks; without one the cards say what the first release brings, and the page has the
// steps from source, a link to the releases on GitHub and no command for an image or an archive that
// doesn't exist yet.
func TestTheWaysToInstall(t *testing.T) {
	card := regexp.MustCompile(`(?s)<li>\s*<h3>(.*?)</h3>(.*?)</li>`)
	titles := func(page string) (out []string, by map[string]string) {
		by = map[string]string{}
		for _, c := range card.FindAllStringSubmatch(section(t, page, "install"), -1) {
			out = append(out, text(c[1]))
			by[text(c[1])] = c[2]
		}
		return out, by
	}
	want := []string{"macOS", "Windows", "Linux", "Docker", "In a browser, on this computer"}
	for name, page := range pages(t) {
		if got, _ := titles(page); !slices.Equal(got, want) {
			t.Errorf("%s: the ways to install are %q, want %q", name, got, want)
		}
	}

	r := load(t, fullRelease, unsigned)
	_, by := titles(render(t, r, withDocker(t)))
	for system, files := range map[string][]string{
		"macOS":   {"tradecraft-0.1.0-macos-universal.dmg"},
		"Windows": {"tradecraft-0.1.0-windows-x64.msi", "tradecraft-0.1.0-windows-arm64.msi", "tradecraft-0.1.0-windows-x64-portable.zip"},
		"Linux":   {"tradecraft-0.1.0-linux-x86_64.AppImage", "tradecraft-0.1.0-linux-aarch64.AppImage", "tradecraft-0.1.0-linux-aarch64.deb"},
	} {
		for _, f := range files {
			if !strings.Contains(by[system], `href="`+downloads+"v0.1.0/"+f+`"`) {
				t.Errorf("the card of %s doesn't link %s", system, f)
			}
		}
	}
	if !strings.Contains(by["Docker"], `href="#docker"`) || !strings.Contains(by["In a browser, on this computer"], `href="#downloads-server"`) {
		t.Error("the Docker card doesn't lead to the compose file, or the browser's to the server's downloads")
	}
	_, mac := titles(render(t, load(t, macRelease, unsigned), Extras{}))
	if got := text(mac["Windows"]); !strings.Contains(got, "no desktop app for Windows yet") || strings.Contains(mac["Windows"], "/releases/download/") {
		t.Errorf("the Mac-only release's Windows card says %q", got)
	}
	if strings.Contains(mac["Docker"], `href="#docker"`) {
		t.Error("without the compose file the Docker card links it")
	}

	for _, x := range []Extras{{}, withDocker(t)} {
		page := render(t, nil, x)
		install := text(section(t, page, "install"))
		if !strings.Contains(install, "What the first release brings") {
			t.Errorf("without a release the install section says %q", install)
		}
		for _, gone := range []string{"docker compose", "ghcr.io", "systemctl", "./tradecraft-server", `href="#downloads`, `href="#docker"`, "Version "} {
			if strings.Contains(page, gone) {
				t.Errorf("the page without a release has %q, which only a release makes true", gone)
			}
		}
		hero := section(t, page, "top")
		for _, want := range []string{`href="#source"`, `href="https://github.com/srivathsanvenkateswaran/TradeCraft/releases"`, "Nothing to download yet."} {
			if !strings.Contains(hero, want) {
				t.Errorf("the hero without a release lacks %q", want)
			}
		}
		// Every link inside the page leads somewhere on it.
		for _, m := range regexp.MustCompile(`href="#([^"]+)"`).FindAllStringSubmatch(page, -1) {
			if !strings.Contains(page, `id="`+m[1]+`"`) {
				t.Errorf("the page without a release links #%s, which it doesn't have", m[1])
			}
		}
	}
	for name, page := range pages(t) {
		for _, m := range regexp.MustCompile(`href="#([^"]+)"`).FindAllStringSubmatch(page, -1) {
			if !strings.Contains(page, `id="`+m[1]+`"`) {
				t.Errorf("%s: the page links #%s, which it doesn't have", name, m[1])
			}
		}
	}
}

// The sentence for a system without a desktop package names the server only when the release has a server
// archive for that system.
func TestTheServerIsOfferedOnlyWhereItExists(t *testing.T) {
	r := load(t, macRelease, unsigned)
	r.Assets = slices.DeleteFunc(r.Assets, func(a SiteAsset) bool { return a.App == "tradecraft-server" && a.OS == "windows" })
	page := render(t, r, Extras{})
	sentence := func(os string) string {
		m := regexp.MustCompile(`(?s)data-missing="` + os + `"[^>]*>(.*?)</div>`).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("no sentence for %s", os)
		}
		return text(m[1])
	}
	if got := sentence("windows"); strings.Contains(got, "server") || !strings.Contains(got, "no desktop app for Windows") {
		t.Errorf("without a Windows server archive, Windows visitors read %q", got)
	}
	if got := sentence("linux"); !strings.Contains(got, "runs TradeCraft in your browser on Linux") {
		t.Errorf("with a Linux server archive, Linux visitors read %q", got)
	}
}

// At the widths of a tablet and a desktop the table of downloads fits its box, so the Size column is in
// view: only the file names keep to one line, and the long descriptions wrap. On a phone each file is a
// block whose name wraps.
func TestTheTableFitsItsBox(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(siteDir, "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)
	if regexp.MustCompile(`(?s)\ntd,\s*thead th\s*\{[^}]*white-space:\s*nowrap`).MatchString(css) {
		t.Error("every cell is kept on one line, so the table is wider than its box")
	}
	phone := css[strings.Index(css, "@media (max-width: 600px)"):]
	for _, want := range []string{"tbody tr:not(.group)", "overflow-wrap: anywhere"} {
		if !strings.Contains(phone, want) {
			t.Errorf("the phone's rules lack %q", want)
		}
	}
	// The longest description is the one that made the table too wide.
	page := render(t, load(t, fullRelease, unsigned), Extras{})
	for _, row := range regexp.MustCompile(`(?s)<tr><td>.*?</tr>`).FindAllString(table(t, page), -1) {
		cells := regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`).FindAllStringSubmatch(row, -1)
		if len(cells) != 4 {
			t.Fatalf("a row has %d cells", len(cells))
		}
		if n := len(text(cells[2][1])); n > 60 {
			t.Errorf("a file's kind is %d characters: %q", n, text(cells[2][1]))
		}
	}
}
