// Command site writes TradeCraft's landing page: site/index.html.tmpl filled from the latest published
// release, with the stylesheet, the script, the logo and the pictures beside it.
//
//	gh release view v0.1.0 --json tagName,isDraft,isPrerelease,assets >release.json
//	gh release download v0.1.0 -p build-info.json
//	go run ./build/site -release release.json -info build-info.json -out _site
//
// Without -release it writes the page of a project that has no release yet, which says how to build
// TradeCraft from source. Run it from the repository's root.
//
// The page offers only what the release has: a system whose package isn't among the release's files gets
// no button and no rows. It says how to run the Docker image and the systemd unit only when there is a
// release, whose archives and image they come from, and the repository has
// build/release/docker/compose.yaml and build/release/server/tradecraft-server.service, and shows that
// compose file as it is.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	repo = "srivathsanvenkateswaran/TradeCraft"
	// Repo is the project on GitHub, and Pages where the page is served.
	Repo  = "https://github.com/" + repo
	Pages = "https://srivathsanvenkateswaran.github.io/TradeCraft/"

	composePath = "build/release/docker/compose.yaml"
	unitPath    = "build/release/server/tradecraft-server.service"
)

// BuildInfo is the release's build-info.json, as build/release writes it. The page reads the signing state.
type BuildInfo struct {
	Version    string
	Commit     string
	Go         string
	PageSHA256 string
	MacSigned  bool // Developer ID and notarised; false for an ad-hoc signed app
	// WindowsSigning is "none", "signpath", "azure" or "certificate".
	WindowsSigning string
}

// SiteAsset is one file of the release. App, OS, Arch and Kind are empty for a file whose name isn't
// <app>-<version>-<os>-<arch>[-portable].<ext>, such as SHA256SUMS.txt.
type SiteAsset struct {
	Name                string
	Size                int64
	App, OS, Arch, Kind string
}

// Release is a published release as the page shows it.
type Release struct {
	Tag     string // v0.1.0
	Version string // 0.1.0
	Assets  []SiteAsset
	Info    BuildInfo
}

// Extras is what the page says beyond the release, by what the repository ships.
type Extras struct {
	Compose string // compose.yaml's text; empty before the Docker image exists
	Unit    bool   // the server archives carry tradecraft-server.service
}

// FindExtras reads them from the repository at root.
func FindExtras(root string) (Extras, error) {
	var x Extras
	raw, err := os.ReadFile(filepath.Join(root, composePath))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return x, err
	}
	x.Compose = string(raw)
	if _, err := os.Stat(filepath.Join(root, unitPath)); err == nil {
		x.Unit = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return x, err
	}
	return x, nil
}

var (
	tagRule  = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)
	nameRule = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`) // the launcher's rule, and safe in an address
)

// LoadRelease reads what `gh release view --json tagName,isDraft,isPrerelease,assets` printed and the
// release's build-info.json. It refuses a draft, a pre-release, a tag that isn't a version, a file name
// that couldn't be one of ours and a build-info.json of another version: the page shows the latest stable
// release or none.
func LoadRelease(releaseJSON, infoJSON string) (*Release, error) {
	raw, err := os.ReadFile(releaseJSON)
	if err != nil {
		return nil, err
	}
	var gh struct {
		TagName      string `json:"tagName"`
		IsDraft      bool   `json:"isDraft"`
		IsPrerelease bool   `json:"isPrerelease"`
		Assets       []struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(raw, &gh); err != nil {
		return nil, fmt.Errorf("%s: %w", releaseJSON, err)
	}
	switch {
	case !tagRule.MatchString(gh.TagName):
		return nil, fmt.Errorf("%s: the tag %q isn't a version like vX.Y.Z", releaseJSON, gh.TagName)
	case gh.IsDraft:
		return nil, fmt.Errorf("%s is a draft: the page shows published releases only", gh.TagName)
	case gh.IsPrerelease || strings.Contains(gh.TagName, "-"):
		return nil, fmt.Errorf("%s is a pre-release: the page shows the latest stable release only", gh.TagName)
	}
	r := &Release{Tag: gh.TagName, Version: strings.TrimPrefix(gh.TagName, "v")}
	for _, a := range gh.Assets {
		if !nameRule.MatchString(a.Name) || a.Size < 0 {
			return nil, fmt.Errorf("%s has the file %q (%d bytes), which no release of ours holds", gh.TagName, a.Name, a.Size)
		}
		r.Assets = append(r.Assets, parse(a.Name, a.Size, r.Version))
	}
	raw, err = os.ReadFile(infoJSON)
	if err != nil {
		return nil, fmt.Errorf("the release's build-info.json: %w", err)
	}
	if err := json.Unmarshal(raw, &r.Info); err != nil {
		return nil, fmt.Errorf("%s: %w", infoJSON, err)
	}
	if r.Info.Version != r.Version {
		return nil, fmt.Errorf("%s is of version %q, not of %s", infoJSON, r.Info.Version, gh.TagName)
	}
	return r, nil
}

// parse reads a file's name as build/release names it: <app>-<version>-<os>-<arch>[-portable].<ext>.
func parse(name string, size int64, version string) SiteAsset {
	a := SiteAsset{Name: name, Size: size}
	for _, app := range []string{"tradecraft-server", "tradecraft-cli", "tradecraft"} {
		rest, ok := strings.CutPrefix(name, app+"-"+version+"-")
		if !ok {
			continue
		}
		os, rest, ok := strings.Cut(rest, "-")
		if !ok {
			return a
		}
		arch, kind, ok := strings.Cut(rest, ".")
		if portable, isPortable := strings.CutSuffix(arch, "-portable"); isPortable && kind == "zip" {
			arch, kind = portable, "portable.zip"
		}
		if !ok || strings.Contains(arch, "-") {
			return a
		}
		a.App, a.OS, a.Arch, a.Kind = app, os, arch, kind
		return a
	}
	return a
}

// human is a size as the page says it, in decimal units as browsers and file managers show downloads.
func human(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d B", n)
	case n < 999_950:
		return fmt.Sprintf("%.1f kB", float64(n)/1e3)
	case n < 999_950_000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}

// Link is a file to download.
type Link struct{ Label, Name, URL, Size string }

// Choice is the download the hero offers a system's visitor, with the others of that system beside it.
type Choice struct {
	OS, Arch string
	Words    string // the architecture in words: Apple silicon and Intel
	Button   string // Download for macOS
	File     Link
	Meta     string // Version 0.1.0 · Apple silicon and Intel · .dmg · 42.1 MB
	Note     string // the first-open steps of an unsigned build
	Needs    string // what the system has to have
	Others   []Link
}

// Missing is the sentence for the visitors of a system the release has no desktop package for. It sends
// them to the server when the release has one for their system.
type Missing struct {
	OS, System string
	Server     bool // the release has a server archive for the system
}

// Platform is a system's card among the ways to install: its packages by architecture, or none when the
// release has no desktop package for it.
type Platform struct {
	OS, System string
	Choices    []Choice
	Server     bool // the release has a server archive for the system
}

// Row is a file in the table of all downloads, and Group a system's or a program's rows.
type Row struct {
	System string
	File   Link
	What   string
}
type Group struct {
	ID, Title, Note string
	Rows            []Row
}

// View is what the template is filled from.
type View struct {
	Repo, Pages string
	Release     *Release
	ReleaseURL  string
	Choices     []Choice
	Missing     []Missing
	Platforms   []Platform // macOS, Windows and Linux, in that order; empty without a release
	Systems     string     // "macOS, Windows and Linux": the systems with a desktop package
	Groups      []Group
	HasServer   bool
	Sums        *Link
	Needs       []string // what the desktop app needs of each system, once each
	Example     string   // a file name for the commands that check a download
	Extras
}

var systems = map[string]string{"macos": "macOS", "windows": "Windows", "linux": "Linux"}

var archWords = map[string]string{
	"universal": "Apple silicon and Intel", "x64": "x64", "arm64": "Arm64", "x86_64": "x86_64", "aarch64": "aarch64",
	"armv7": "ARMv7",
}

var kindWords = map[string]string{
	"dmg": "Disk image", "msi": "Installer", "portable.zip": "Portable zip", "AppImage": "AppImage", "deb": "Debian and Ubuntu",
	"rpm": "Fedora and openSUSE", "pkg.tar.zst": "Arch", "tar.gz": "Tarball", "zip": "Zip",
}

const (
	macNote = "Unsigned for now: after the first try, open System Settings › Privacy & Security and click Open Anyway."
	winNote = "Unsigned for now: if Windows warns, click More info, then Run anyway."
)

func (r *Release) url(name string) string { return Repo + "/releases/download/" + r.Tag + "/" + name }

func (r *Release) link(a SiteAsset, label string) Link {
	return Link{Label: label, Name: a.Name, URL: r.url(a.Name), Size: human(a.Size)}
}

// find is the release's file of an app for a system, if it has one.
func (r *Release) find(app, os, arch, kind string) (SiteAsset, bool) {
	for _, a := range r.Assets {
		if a.App == app && a.OS == os && a.Arch == arch && a.Kind == kind {
			return a, true
		}
	}
	return SiteAsset{}, false
}

// choices is the hero's download for each system and architecture the release has a desktop package for.
func (r *Release) choices() []Choice {
	var out []Choice
	add := func(os, arch, first, needs, note string, others ...string) {
		a, ok := r.find("tradecraft", os, arch, first)
		if !ok {
			return
		}
		c := Choice{OS: os, Arch: arch, Words: archWords[arch], Button: "Download for " + systems[os], File: r.link(a, ""), Note: note, Needs: needs,
			Meta: "Version " + r.Version + " · " + archWords[arch] + " · ." + first + " · " + human(a.Size)}
		for _, kind := range others {
			if b, ok := r.find("tradecraft", os, arch, kind); ok {
				c.Others = append(c.Others, r.link(b, kindWords[kind]+" (."+strings.TrimPrefix(kind, "portable.")+")"))
			}
		}
		out = append(out, c)
	}
	var mac, win string
	if !r.Info.MacSigned {
		mac = macNote
	}
	if r.Info.WindowsSigning == "none" || r.Info.WindowsSigning == "" {
		win = winNote
	}
	add("macos", "universal", "dmg", macNeeds, mac)
	add("windows", "x64", "msi", "", win, "portable.zip")
	add("windows", "arm64", "msi", "", win, "portable.zip")
	add("linux", "x86_64", "AppImage", linuxNeeds, "", "deb", "rpm", "pkg.tar.zst", "tar.gz")
	add("linux", "aarch64", "AppImage", linuxNeeds, "", "deb", "rpm", "pkg.tar.zst", "tar.gz")
	return out
}

// What a system has to have for the desktop app. Linux's is the glibc of the release's build machines.
const (
	macNeeds   = "The Mac app needs macOS 13 or later."
	linuxNeeds = "The Linux packages need glibc 2.35 or later: Ubuntu 22.04, Debian 12, Fedora 36 and newer. On an older system, tradecraft-server runs TradeCraft in the browser."
)

// groups is the table of all downloads: the desktop app by system, the server, the command line, and what
// a download is checked with. Every file of the release is in exactly one row.
func (r *Release) groups() []Group {
	desktop := Group{ID: "desktop", Title: "Desktop app"}
	server := Group{ID: "server", Title: "Server, for the browser version and self-hosting",
		Note: "One program with the web version inside it. Unpack it, run tradecraft-server and open the address it prints."}
	cli := Group{ID: "cli", Title: "Command line", Note: "tradecraft-cli, for scripts and AI agents."}
	checks := Group{ID: "checks", Title: "Checksums and build details"}
	other := Group{ID: "other", Title: "Other files"}
	system := func(a SiteAsset) string {
		s := systems[a.OS]
		if w, ok := archWords[a.Arch]; ok && a.Arch != "universal" {
			s += " " + w
		} else if !ok {
			s += " " + a.Arch
		}
		return s
	}
	for _, a := range r.Assets {
		row := Row{File: r.link(a, a.Name)}
		kind, known := kindWords[a.Kind]
		switch {
		case a.Name == "SHA256SUMS.txt":
			row.What = "The SHA-256 of every other file"
			checks.Rows = append(checks.Rows, row)
		case a.Name == "build-info.json":
			row.What = "What was built, and how it is signed"
			checks.Rows = append(checks.Rows, row)
		case systems[a.OS] == "" || !known:
			other.Rows = append(other.Rows, row)
		case a.App == "tradecraft":
			row.System, row.What = system(a), kind
			if a.Arch == "universal" {
				row.What += ", Apple silicon and Intel"
			}
			desktop.Rows = append(desktop.Rows, row)
		case a.App == "tradecraft-server":
			row.System, row.What = system(a), kind
			server.Rows = append(server.Rows, row)
		default:
			row.System, row.What = system(a), kind
			cli.Rows = append(cli.Rows, row)
		}
	}
	var out []Group
	for _, g := range []Group{desktop, server, cli, checks, other} {
		if len(g.Rows) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// list joins words as a sentence does: "macOS, Windows and Linux".
func list(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

func view(r *Release, x Extras) View {
	v := View{Repo: Repo, Pages: Pages, Release: r, Extras: x}
	if r == nil {
		return v
	}
	v.ReleaseURL = Repo + "/releases/tag/" + r.Tag
	v.Choices, v.Groups = r.choices(), r.groups()
	var have []string
	for _, os := range []string{"macos", "windows", "linux"} {
		p := Platform{OS: os, System: systems[os]}
		for _, c := range v.Choices {
			if c.OS == os {
				p.Choices = append(p.Choices, c)
			}
		}
		p.Server = slices.ContainsFunc(r.Assets, func(a SiteAsset) bool { return a.App == "tradecraft-server" && a.OS == os })
		if len(p.Choices) > 0 {
			have = append(have, systems[os])
		} else {
			v.Missing = append(v.Missing, Missing{OS: os, System: systems[os], Server: p.Server})
		}
		v.Platforms = append(v.Platforms, p)
	}
	v.Systems = list(have)
	for _, c := range v.Choices {
		if c.Needs != "" && !slices.Contains(v.Needs, c.Needs) {
			v.Needs = append(v.Needs, c.Needs)
		}
	}
	for _, a := range r.Assets {
		v.HasServer = v.HasServer || a.App == "tradecraft-server"
		if a.Name == "SHA256SUMS.txt" {
			l := r.link(a, a.Name)
			v.Sums = &l
		}
		if v.Example == "" && a.App != "" {
			v.Example = a.Name
		}
	}
	return v
}

// Render writes the page from the template at tmpl: for r, or for a project without a release when r is nil.
func Render(w io.Writer, tmpl string, r *Release, x Extras) error {
	t, err := template.New(filepath.Base(tmpl)).Option("missingkey=error").ParseFiles(tmpl)
	if err != nil {
		return err
	}
	return t.Execute(w, view(r, x))
}

// static is the files that go beside the page as they are.
var static = []string{"style.css", "pick.js", "favicon.svg"}

// Build writes the whole site into out: the page, the files beside it, and those of the pictures MANIFEST
// lists that the page names. The others, the .jpg copies for the launcher request, stay in the repository.
func Build(site, out string, r *Release, x Extras) error {
	if err := os.MkdirAll(filepath.Join(out, "img"), 0o755); err != nil {
		return err
	}
	var page bytes.Buffer
	if err := Render(&page, filepath.Join(site, "index.html.tmpl"), r, x); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "index.html"), page.Bytes(), 0o644); err != nil {
		return err
	}
	files := append([]string(nil), static...)
	list, err := os.ReadFile(filepath.Join(site, "img", "MANIFEST"))
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(list), "\n") {
		if f := strings.Fields(line); len(f) >= 3 && !strings.HasPrefix(line, "#") {
			if !nameRule.MatchString(f[1]) {
				return fmt.Errorf("MANIFEST lists %q, which isn't a file's name", f[1])
			}
			if bytes.Contains(page.Bytes(), []byte("img/"+f[1])) {
				files = append(files, "img/"+f[1])
			}
		}
	}
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(site, filepath.FromSlash(f)))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, filepath.FromSlash(f)), raw, 0o644); err != nil {
			return err
		}
	}
	// GitHub Pages serves the files as they are, without Jekyll.
	return os.WriteFile(filepath.Join(out, ".nojekyll"), nil, 0o644)
}

func run(args []string, stderr io.Writer) error {
	fl := flag.NewFlagSet("site", flag.ContinueOnError)
	fl.SetOutput(stderr)
	release := fl.String("release", "", "what gh release view --json tagName,isDraft,isPrerelease,assets printed; without it, the page of a project with no release yet")
	info := fl.String("info", "", "the release's build-info.json")
	out := fl.String("out", "_site", "the folder to write the site into")
	root := fl.String("root", ".", "the repository")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fl.Arg(0))
	}
	var r *Release
	switch {
	case *release != "" && *info == "":
		return errors.New("-release needs -info, the release's build-info.json")
	case *release == "" && *info != "":
		return errors.New("-info needs -release")
	case *release != "":
		var err error
		if r, err = LoadRelease(*release, *info); err != nil {
			return err
		}
	}
	x, err := FindExtras(*root)
	if err != nil {
		return err
	}
	return Build(filepath.Join(*root, "site"), *out, r, x)
}

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "site:", err)
		}
		os.Exit(1)
	}
}
