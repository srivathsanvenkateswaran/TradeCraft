package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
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

// The name is in NOTICE's sentences in the footer and nowhere else, in what is written and in what is
// deployed, and the only pictures are the app's own, which MANIFEST lists, and the logo.
func TestNoTradingViewBranding(t *testing.T) {
	name := regexp.MustCompile(`(?i)trading\s*view`)
	for variant, page := range pages(t) {
		rest := noticeRE.ReplaceAllString(page, "")
		if rest == page {
			t.Fatalf("%s: no notice to leave out", variant)
		}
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
		t.Errorf("the page names %d of MANIFEST's pictures, want the four it shows and the one a link's preview shows", len(want)-5)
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
			raw = []byte(noticeRE.ReplaceAllString(string(raw), ""))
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
				if !slices.Contains(strings.Fields(f[1]), "app-dark") {
					t.Errorf("%s: the frame %q of a picture that loads late has no backdrop", name, f[1])
				}
				if !strings.Contains(m[1], "-dark.png") && !strings.Contains(m[1], `src="img/web.png"`) {
					t.Errorf("%s: <img%s> has the dark backdrop and isn't a dark picture", name, m[1])
				}
			}
		}
		if n := len(img.FindAllString(page, -1)); first != 1 || late != 2 || n != 3 {
			t.Errorf("%s: %d pictures, %d at once and %d late in their frames; want 3, 1 and 2", name, n, first, late)
		}
	}
}

// What the page says is in the download is in the desktop window today. The README's Limits list what the
// window lacks next to the browser version it serves: alerts, the strategy tester, the screener, the heatmap
// and paper trading. Those cards say where they are, each in one line of the class "where", which is the
// line to take out when the window gets the feature. The title and the headline promise none of them.
func TestTheCopyClaimsWhatTheDownloadDoes(t *testing.T) {
	later := regexp.MustCompile(`(?i)alerts?|paper trad|strategy tester|screener|heatmap`)
	card := regexp.MustCompile(`(?s)<li>(.*?)</li>`)
	for name, page := range pages(t) {
		for _, head := range []string{"title", "h1"} {
			m := regexp.MustCompile(`(?s)<` + head + `>(.*?)</` + head + `>`).FindStringSubmatch(page)
			if m == nil || later.MatchString(m[1]) {
				t.Errorf("%s: the <%s> is %q, which promises what the desktop window hasn't got", name, head, m)
			}
		}
		for _, meta := range regexp.MustCompile(`<meta (?:name|property)="(?:description|og:description|og:title)" content="([^"]*)"`).FindAllStringSubmatch(page, -1) {
			if later.MatchString(meta[1]) {
				t.Errorf("%s: a description says %q", name, meta[1])
			}
		}
		var told int
		for _, c := range card.FindAllStringSubmatch(section(t, page, "features"), -1) {
			where := regexp.MustCompile(`(?s)<p class="where">(.*?)</p>`).FindStringSubmatch(c[1])
			if !later.MatchString(text(c[1])) {
				if where != nil {
					t.Errorf("%s: a card of what the window has says %q", name, text(where[1]))
				}
				continue
			}
			told++
			if where == nil || !strings.Contains(where[1], "browser version") || !strings.Contains(where[1], "http://localhost:3777") ||
				!strings.Contains(where[1], "desktop window") {
				t.Errorf("%s: the card %q doesn't say where it is today", name, text(c[1]))
			}
		}
		if told != 3 {
			t.Errorf("%s: %d cards say where their feature is, want 3", name, told)
		}
		data := text(section(t, page, "data"))
		for _, gone := range []string{"names its source", "says when its prices are delayed", "says how fresh"} {
			if strings.Contains(data, gone) {
				t.Errorf("%s: the page says a chart %q, and no chart shows that yet", name, gone)
			}
		}
		if !strings.Contains(data, "The README lists which source is delayed by how much.") || !strings.Contains(data, "from one exchange") {
			t.Errorf("%s: the data section doesn't send the reader to the README's list, or calls one exchange's prices the market's", name)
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
