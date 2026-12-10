// Command notices writes internal/notices/THIRD_PARTY_NOTICES.txt: the licence and NOTICE files of every
// module that TradeCraft's released binaries link, and of the parts that aren't Go modules (Go itself, the
// Inter typeface, Lightweight Charts, Quant Terminal). Every binary embeds the file, and the server serves
// it at /licenses.
//
//	go run ./build/notices          write the file, after a dependency changes
//	go run ./build/notices -check   fail when the file isn't what the generator writes (CI runs this)
//
// It lists the packages each binary links with `go list -deps`, for every system the release builds, and
// for each package walks from its folder up to its module's root collecting LICENSE*, LICENCE*, COPYING*,
// NOTICE*, UNLICENSE*, ATTRIB* and PATENTS* files, so a licence that sits beside the code it covers (a
// vendored hash, a ported algorithm) comes with the package that uses it. Each licence file is named with
// an SPDX expression: from its SPDX-License-Identifier line, else from the canonical text it holds
// (texts/), else from build/notices/overrides.txt, which a person writes with the reason. A licence it
// can't name, or one outside the allowed list (licences.go), fails the run with what to do.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The file this writes, its overrides and its extras, from the repository's root.
const (
	outFile       = "internal/notices/THIRD_PARTY_NOTICES.txt"
	overridesFile = "build/notices/overrides.txt"
	extrasFile    = "build/notices/extra/extras.txt"
)

func main() {
	check := flag.Bool("check", false, "don't write: fail when the file differs from what would be written")
	out := flag.String("out", "", "the `file` to write or check (default "+outFile+" in the repository)")
	flag.Parse()
	if err := run(*check, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(check bool, out string) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	if out == "" {
		out = filepath.Join(root, outFile)
	}
	text, err := Generate(Config{Root: root, Targets: Targets})
	if err != nil {
		return err
	}
	if check {
		old, err := os.ReadFile(out)
		if err != nil {
			return fmt.Errorf("%v: run go run ./build/notices to write it", err)
		}
		if d := firstDiff(string(old), text); d != "" {
			return fmt.Errorf("%s is out of date (%s).\nRun go run ./build/notices and commit the file: it lists the licences of the modules TradeCraft links", out, d)
		}
		return nil
	}
	return os.WriteFile(out, []byte(text), 0o644)
}

// firstDiff says where two texts first differ, or "" when they are the same.
func firstDiff(have, want string) string {
	if have == want {
		return ""
	}
	h, w := strings.Split(have, "\n"), strings.Split(want, "\n")
	for i := 0; i < max(len(h), len(w)); i++ {
		var a, b string
		if i < len(h) {
			a = h[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			return fmt.Sprintf("line %d is %q, and the generator writes %q", i+1, a, b)
		}
	}
	return "the line endings differ"
}

func repoRoot() (string, error) {
	b, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return "", fmt.Errorf("go env GOMOD: %v", err)
	}
	mod := strings.TrimSpace(string(b))
	if mod == "" || mod == os.DevNull {
		return "", errors.New("run it inside TradeCraft's repository")
	}
	return filepath.Dir(mod), nil
}

// Target is one released binary on one system: what `go list -deps` is asked about.
type Target struct {
	Binary, Package, GOOS, GOARCH string
	Cgo                           bool
}

// Targets are the binaries the release builds and the systems it builds them for. The macOS and Linux
// desktop builds use cgo; everything else is built without it.
var Targets = func() []Target {
	var ts []Target
	for _, sys := range []string{"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64"} {
		goos, goarch, _ := strings.Cut(sys, "/")
		ts = append(ts, Target{"tradecraft", "./cmd/tradecraft-desktop", goos, goarch, goos != "windows"})
	}
	for _, sys := range []string{"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "linux/arm", "windows/amd64", "windows/arm64"} {
		goos, goarch, _ := strings.Cut(sys, "/")
		ts = append(ts, Target{"tradecraft-server", "./cmd/tradecraft", goos, goarch, false},
			Target{"tradecraft-cli", "./cmd/tradecraft-cli", goos, goarch, false})
	}
	return append(ts, Target{"tradecraft-web", "./cmd/tradecraft-web", "js", "wasm", false})
}()

// Config is what Generate reads.
type Config struct {
	Root    string   // the repository
	Targets []Target // what to list
	Env     []string // more environment for go list (the tests turn the network off)
	// Packages, when set, replaces go list: the tests give made-up modules.
	Packages func() ([]Package, error)
	// Overrides, when set, replaces overrides.txt's text.
	Overrides *string
}

// Package is one linked package of a module.
type Package struct {
	Binary                     string // the binary that links it
	Dir                        string // its folder
	Module, Version, ModuleDir string
}

// listPackages runs go list for every target at once and returns the packages that come from modules
// other than TradeCraft's own (the standard library is the "go" extra).
func listPackages(cfg Config) ([]Package, error) {
	var (
		mu   sync.Mutex
		all  []Package
		errs []error
		wg   sync.WaitGroup
		sem  = make(chan struct{}, 4)
	)
	for _, t := range cfg.Targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// -e lists the packages even when one has an error, so that a missing notices file doesn't stop
			// the run that writes it; every other error is reported below.
			cmd := exec.Command("go", "list", "-e", "-deps", "-f",
				`{{with .Error}}error	{{$.ImportPath}}: {{printf "%q" .Error}}
{{end}}{{with .Module}}{{if not .Main}}{{$.Dir}}	{{.Path}}	{{with .Replace}}{{.Version}}	{{.Dir}}{{else}}{{.Version}}	{{.Dir}}{{end}}{{end}}{{end}}`, t.Package)
			cmd.Dir = cfg.Root
			cgo := "0"
			if t.Cgo {
				cgo = "1"
			}
			cmd.Env = append(append(os.Environ(), "GOOS="+t.GOOS, "GOARCH="+t.GOARCH, "CGO_ENABLED="+cgo, "GOFLAGS=-mod=readonly"), cfg.Env...)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			b, err := cmd.Output()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, fmt.Errorf("go list -deps %s for %s/%s: %v\n%s(go mod download fetches the modules it needs)", t.Package, t.GOOS, t.GOARCH, err, stderr.String()))
				return
			}
			for _, line := range strings.Split(string(b), "\n") {
				if msg, ok := strings.CutPrefix(line, "error\t"); ok {
					// The error is quoted, so that one spanning lines stays on this one.
					if path, quoted, ok := strings.Cut(msg, ": "); ok {
						if text, err := strconv.Unquote(quoted); err == nil {
							msg = path + ": " + text
						}
					}
					if !strings.Contains(msg, filepath.Base(outFile)) {
						errs = append(errs, fmt.Errorf("go list -deps %s for %s/%s: %s", t.Package, t.GOOS, t.GOARCH, msg))
					}
					continue
				}
				f := strings.Split(line, "\t")
				if len(f) != 4 {
					continue
				}
				if f[3] == "" {
					errs = append(errs, fmt.Errorf("%s %s isn't in the module cache: run go mod download", f[1], f[2]))
					continue
				}
				all = append(all, Package{Binary: t.Binary, Dir: f[0], Module: f[1], Version: f[2], ModuleDir: f[3]})
			}
		}()
	}
	wg.Wait()
	return all, errors.Join(errs...)
}

// licenceFile reports whether a file's name makes it a licence, NOTICE, ATTRIB (attributions) or PATENTS
// (a patent grant, as golang.org/x modules have) file.
var licenceFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice|unlicense|attrib|patents)`)

// noticeFile and patentsFile are the files that travel with a licence without being one: they don't change
// the module's licence expression.
var (
	noticeFile  = regexp.MustCompile(`(?i)(^|[.])notice`)
	patentsFile = regexp.MustCompile(`(?i)^patents`)
)

// Module is one module or extra in the file.
type Module struct {
	Path, Version string
	License       string   // the SPDX expression
	Binaries      []string // what links or carries it
	Files         []File
	Note          string // for an extra: what of it TradeCraft carries
}

// File is a licence or NOTICE file of a module.
type File struct {
	Rel     string // its path in the module, or in the repository for an extra
	License string // its SPDX expression; "" for a NOTICE file
	Text    string
	Header  bool // Text is the notice in a source file's header comment, not the whole file
}

var (
	// sourceFile is a file of code, whose notice is in its header comment: overrides.txt can add one.
	sourceFile   = regexp.MustCompile(`\.(c|h|cc|cpp|m|go|s|js|mjs)$`)
	blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	lineComments = regexp.MustCompile(`(?m)(?:^[ \t]*//.*\n?)+`)
	preBlock     = regexp.MustCompile(`(?s)<pre>(.*?)</pre>`)
)

// headerNotice is the copyright notice in a source file: the first comment that has "Copyright" in it, or
// what its <pre> block holds (wayland-scanner's headers), without the comment's markers. It is "" when
// no comment has one.
func headerNotice(src string) string {
	var comment string
	for _, c := range append(blockComment.FindAllString(src, -1), lineComments.FindAllString(src, -1)...) {
		if strings.Contains(c, "Copyright") && (comment == "" || strings.Index(src, c) < strings.Index(src, comment)) {
			comment = c
		}
	}
	if m := preBlock.FindStringSubmatch(comment); m != nil {
		comment = m[1]
	}
	var lines []string
	for _, l := range strings.Split(comment, "\n") {
		l = strings.TrimLeft(l, " \t")
		for _, marker := range []string{"/**", "/*", "*/", "//", "*"} {
			if rest, ok := strings.CutPrefix(l, marker); ok {
				l = rest
				break
			}
		}
		l = strings.TrimRight(strings.TrimSuffix(strings.TrimPrefix(l, " "), "*/"), " \t")
		lines = append(lines, l)
	}
	text := strings.Trim(strings.Join(lines, "\n"), "\n")
	if text == "" {
		return ""
	}
	return text + "\n"
}

// override is one line of overrides.txt.
type override struct {
	expr, reason string
	sha          string // textHash of the text the person read
	module, add  string // for an added file: its module, and its path in the module
	line         int
	used         bool
}

// shaRe is the hash at the start of an override's comment.
var shaRe = regexp.MustCompile(`^sha256:([0-9a-fA-F]{16})\b\s*`)

// textHash is the first 16 hex digits of the SHA-256 of a licence text, with Windows line endings as Unix's.
func textHash(text string) string {
	sum := sha256.Sum256([]byte(strings.ReplaceAll(text, "\r\n", "\n")))
	return hex.EncodeToString(sum[:8])
}

// readOverrides reads overrides.txt, where each line names one licence file, reviewed by a person:
//
//	<module path>/<file in the module> <SPDX expression> # sha256:<hash of the text read> <reason>
//	<module path> +<file in the module> <SPDX expression> # sha256:<hash> <reason>
//
// The first names a file the generator found and couldn't name. The second adds a file that the walk from
// the linked packages doesn't reach, such as the licence of data a linked package was generated from,
// kept in a folder of its own. For an extra, the file is its path in the repository. The hash ties the
// line to the text: when the file changes, the line no longer holds.
func readOverrides(text string) (map[string]*override, error) {
	out := map[string]*override{}
	var errs []error
	for i, line := range strings.Split(text, "\n") {
		n := i + 1
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		body, comment, ok := strings.Cut(line, "#")
		comment = strings.TrimSpace(comment)
		key, expr, _ := strings.Cut(strings.TrimSpace(body), " ")
		expr = strings.TrimSpace(expr)
		var module, add string
		if rest, ok := strings.CutPrefix(expr, "+"); ok {
			add, expr, _ = strings.Cut(rest, " ")
			expr = strings.TrimSpace(expr)
			if add == "" {
				errs = append(errs, fmt.Errorf("%s:%d: %s names no file after +: write <module path> +<file in the module> <SPDX expression>", overridesFile, n, key))
				continue
			}
			module, key = key, key+"/"+add
		}
		sha := shaRe.FindStringSubmatch(comment)
		reason := comment
		if sha != nil {
			reason = strings.TrimSpace(comment[len(sha[0]):])
		}
		switch {
		case ok && sha == nil:
			errs = append(errs, fmt.Errorf("%s:%d: %s has no sha256: of the text it was reviewed against: write # sha256:<the hash the generator gives> <reason>", overridesFile, n, key))
		case !ok || reason == "":
			errs = append(errs, fmt.Errorf("%s:%d: %s has no reason: end the line with why the licence is %q", overridesFile, n, key, expr))
		case expr == "":
			errs = append(errs, fmt.Errorf("%s:%d: %s has no licence: write <module path> <SPDX expression> # reason", overridesFile, n, key))
		case out[key] != nil:
			errs = append(errs, fmt.Errorf("%s:%d: %s is also on line %d", overridesFile, n, key, out[key].line))
		default:
			if _, err := identifiers(expr); err != nil {
				errs = append(errs, fmt.Errorf("%s:%d: %v", overridesFile, n, err))
				continue
			}
			out[key] = &override{expr: expr, reason: reason, sha: strings.ToLower(sha[1]), module: module, add: add, line: n}
		}
	}
	return out, errors.Join(errs...)
}

// Generate writes the notices file's text. It fails with every licence it can't name or that isn't
// allowed, each with what to do.
func Generate(cfg Config) (string, error) {
	list := cfg.Packages
	if list == nil {
		list = func() ([]Package, error) { return listPackages(cfg) }
	}
	pkgs, err := list()
	if err != nil {
		return "", err
	}
	var ot string
	if cfg.Overrides != nil {
		ot = *cfg.Overrides
	} else if b, err := os.ReadFile(filepath.Join(cfg.Root, overridesFile)); err == nil {
		ot = string(b)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	overrides, err := readOverrides(ot)
	if err != nil {
		return "", err
	}
	mods, problems := collect(pkgs, overrides)
	extras, err := readExtras(cfg.Root)
	if err != nil {
		return "", err
	}
	for _, m := range extras {
		problems = append(problems, nameModule(m, "", overrides)...)
	}
	for _, m := range mods {
		if o := overrides[m.Path]; o != nil {
			o.used = true
			problems = append(problems, fmt.Sprintf("%s:%d names the module %s: name its licence files instead (%s/<file>), so that each text is reviewed", overridesFile, o.line, m.Path, m.Path))
		}
	}
	for key, o := range overrides {
		if !o.used {
			problems = append(problems, fmt.Sprintf("%s:%d names %s, which no linked module has: remove the line", overridesFile, o.line, key))
		}
	}
	for _, m := range append(slices.Clone(mods), extras...) {
		if bad := disallowed(m.License); m.License != "" && len(bad) > 0 {
			problems = append(problems, fmt.Sprintf("%s %s is licensed %s, and %s isn't on the allowed list (%s): TradeCraft can't ship it. Drop the dependency, or ask the owner to allow the licence in build/notices/licences.go",
				m.Path, m.Version, m.License, strings.Join(bad, ", "), allowedList()))
		}
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		return "", errors.New("third-party licences:\n  " + strings.Join(problems, "\n  "))
	}
	return render(mods, extras), nil
}

// collect groups the packages by module and gathers each module's licence files.
func collect(pkgs []Package, overrides map[string]*override) ([]*Module, []string) {
	byPath := map[string]*Module{}
	files := map[string]map[string]bool{} // module path → licence file paths in the module
	dirs := map[string]string{}           // module path → its folder
	for _, p := range pkgs {
		m := byPath[p.Module]
		if m == nil {
			m = &Module{Path: p.Module, Version: p.Version}
			byPath[p.Module] = m
			files[p.Module] = map[string]bool{}
			dirs[p.Module] = p.ModuleDir
		}
		if !slices.Contains(m.Binaries, p.Binary) {
			m.Binaries = append(m.Binaries, p.Binary)
		}
		for _, rel := range licencesAbove(p.Dir, p.ModuleDir) {
			files[p.Module][rel] = true
		}
	}
	for _, o := range overrides {
		if files[o.module] != nil && o.add != "" {
			files[o.module][o.add] = true
		}
	}
	var mods []*Module
	var problems []string
	for path, m := range byPath {
		rels := make([]string, 0, len(files[path]))
		for rel := range files[path] {
			rels = append(rels, rel)
		}
		slices.SortFunc(rels, byDepth)
		for _, rel := range rels {
			b, err := os.ReadFile(filepath.Join(dirs[path], filepath.FromSlash(rel)))
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s %s: %v", path, m.Version, err))
				continue
			}
			f := File{Rel: rel, Text: string(b)}
			if sourceFile.MatchString(rel) { // a source file overrides.txt adds: its notice only
				f.Header = true
				if f.Text = headerNotice(f.Text); f.Text == "" {
					problems = append(problems, fmt.Sprintf("%s %s: %s has no comment with a copyright notice", path, m.Version, rel))
					continue
				}
			}
			m.Files = append(m.Files, f)
		}
		slices.SortFunc(m.Binaries, byBinary)
		problems = append(problems, nameModule(m, path, overrides)...)
		mods = append(mods, m)
	}
	slices.SortFunc(mods, func(a, b *Module) int { return strings.Compare(a.Path, b.Path) })
	return mods, problems
}

// byDepth sorts a module's files: the root's first, then by path.
func byDepth(a, b string) int {
	if da, db := strings.Count(a, "/"), strings.Count(b, "/"); (da == 0) != (db == 0) {
		if da == 0 {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

var binaryOrder = []string{"tradecraft", "tradecraft-server", "tradecraft-cli", "tradecraft-web"}

func byBinary(a, b string) int { return slices.Index(binaryOrder, a) - slices.Index(binaryOrder, b) }

// licencesAbove is the licence and NOTICE files in dir and in every folder above it up to root, as paths
// relative to root with forward slashes.
func licencesAbove(dir, root string) []string {
	var out []string
	for {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if !e.IsDir() && licenceFile.MatchString(e.Name()) {
				rel, err := filepath.Rel(root, filepath.Join(dir, e.Name()))
				if err == nil {
					out = append(out, filepath.ToSlash(rel))
				}
			}
		}
		if filepath.Clean(dir) == filepath.Clean(root) {
			return out
		}
		up := filepath.Dir(dir)
		if up == dir || !strings.HasPrefix(dir, root) {
			return out
		}
		dir = up
	}
}

// nameModule names each of m's licence files and m itself, and says what is wrong. key is the module's
// path in overrides.txt ("" for an extra, whose files go by their path in the repository).
func nameModule(m *Module, key string, overrides map[string]*override) []string {
	var problems []string
	label := m.Path
	if key == "" {
		label = "the extra " + m.Path
	}
	var exprs []string
	for i := range m.Files {
		f := &m.Files[i]
		if noticeFile.MatchString(baseName(f.Rel)) || patentsFile.MatchString(baseName(f.Rel)) {
			continue
		}
		fileKey := f.Rel
		if key != "" {
			fileKey = key + "/" + f.Rel
		}
		if o := overrides[fileKey]; o != nil {
			o.used = true
			if h := textHash(f.Text); h != o.sha {
				problems = append(problems, fmt.Sprintf("%s %s: the licence text of %s changed since it was reviewed (%s:%d says sha256:%s, it is now sha256:%s). Read it again, and update the line's expression, hash and reason",
					label, m.Version, f.Rel, baseName(overridesFile), o.line, o.sha, h))
			}
			f.License = o.expr
		} else if expr, why := name(f.Text); expr != "" {
			f.License = expr
		} else {
			problems = append(problems, fmt.Sprintf("%s %s: can't name the licence in %s: %s. Read it, and add to %s the line `%s <SPDX expression> # sha256:%s <why>`",
				label, m.Version, f.Rel, why, overridesFile, fileKey, textHash(f.Text)))
		}
		exprs = append(exprs, f.License)
	}
	switch {
	case len(exprs) == 0:
		problems = append(problems, fmt.Sprintf("%s %s has no licence file in its linked packages' folders or above them. Find its licence: TradeCraft can't ship it without one",
			m.Path, m.Version))
	default:
		m.License = and(exprs)
	}
	return problems
}

// baseName is the last element of a slash-separated path.
func baseName(rel string) string { return rel[strings.LastIndex(rel, "/")+1:] }

// readExtras reads extra/extras.txt: the parts of TradeCraft that aren't Go modules.
//
//	<name> | <version> | <what of it TradeCraft carries, and in which binaries> | <file> <file>...
//
// A file is a path in the repository. A version "go.mod" is the Go release that go.mod names, which the
// release builds with.
func readExtras(root string) ([]*Module, error) {
	b, err := os.ReadFile(filepath.Join(root, extrasFile))
	if err != nil {
		return nil, err
	}
	var out []*Module
	sc := bufio.NewScanner(bytes.NewReader(b))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "|")
		if len(f) != 4 {
			return nil, fmt.Errorf("%s:%d: want <name> | <version> | <what it is> | <files>", extrasFile, n)
		}
		m := &Module{Path: strings.TrimSpace(f[0]), Version: strings.TrimSpace(f[1]), Note: strings.TrimSpace(f[2])}
		if m.Version == "go.mod" {
			if m.Version, err = goVersion(root); err != nil {
				return nil, err
			}
		}
		for _, rel := range strings.Fields(f[3]) {
			text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", extrasFile, n, err)
			}
			m.Files = append(m.Files, File{Rel: rel, Text: string(text)})
		}
		out = append(out, m)
	}
	return out, sc.Err()
}

var goLine = regexp.MustCompile(`(?m)^(go|toolchain)\s+(\S+)`)

// goVersion is the Go release go.mod asks for: its toolchain line, else its go line.
func goVersion(root string) (string, error) {
	b, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	v := ""
	for _, m := range goLine.FindAllStringSubmatch(string(b), -1) {
		if m[1] == "toolchain" || v == "" {
			v = m[2]
		}
	}
	if v == "" {
		return "", errors.New("go.mod has no go line")
	}
	return "go" + strings.TrimPrefix(v, "go"), nil
}

const rule = "================================================================================"

// render writes the file: the index, then each module's files in full, then the extras'.
func render(mods, extras []*Module) string {
	var b strings.Builder
	b.WriteString("Third-party licences in TradeCraft (module, version, SPDX licence expression):\n")
	for _, m := range append(slices.Clone(mods), extras...) {
		fmt.Fprintf(&b, "%s %s %s\n", m.Path, m.Version, m.License)
	}
	b.WriteString("\nTradeCraft's own licence is MIT OR Apache-2.0 (LICENSE-MIT, LICENSE-APACHE and NOTICE).\n" +
		"This file lists what the released binaries link or carry besides: tradecraft (the desktop app),\n" +
		"tradecraft-server, tradecraft-cli and tradecraft-web (the browser version's WebAssembly). Each licence\n" +
		"and NOTICE file follows in full, under its path in the module. It is generated by\n" +
		"`go run ./build/notices` from the module graph; don't edit it by hand.\n")
	for _, m := range mods {
		section(&b, m, "Linked into: "+strings.Join(m.Binaries, ", "))
	}
	for _, m := range extras {
		section(&b, m, m.Note)
	}
	return b.String()
}

func section(b *strings.Builder, m *Module, about string) {
	fmt.Fprintf(b, "\n%s\n%s %s\nLicence: %s\n%s\n%s\n", rule, m.Path, m.Version, m.License, about, rule)
	for _, f := range m.Files {
		label := f.License
		switch {
		case label != "":
		case patentsFile.MatchString(baseName(f.Rel)):
			label = "patent grant"
		default:
			label = "notice"
		}
		rel := f.Rel
		if f.Header {
			rel += ", from its header comment"
		}
		text := strings.TrimRight(strings.ReplaceAll(f.Text, "\r\n", "\n"), "\n \t")
		fmt.Fprintf(b, "\n--- %s (%s) ---\n\n%s\n", rel, label, text)
	}
}
