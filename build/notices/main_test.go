package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"tradecraft/internal/notices"
)

// root is the repository.
func root(t *testing.T) string {
	t.Helper()
	r, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// offline keeps go list off the network: the tests read the module cache only.
var offline = []string{"GOPROXY=off", "GOFLAGS=-mod=readonly"}

// linked is what go list says the released binaries link, listed once for all the tests.
var linked = sync.OnceValues(func() ([]Package, error) {
	r, err := filepath.Abs("../..")
	if err != nil {
		return nil, err
	}
	return listPackages(Config{Root: r, Targets: Targets, Env: offline})
})

func linkedPackages(t *testing.T) []Package {
	t.Helper()
	pkgs, err := linked()
	if err != nil {
		t.Fatalf("%v\nThe tests read the module cache without the network: run go mod download first.", err)
	}
	return pkgs
}

// generated is the notices file as the generator writes it now.
var generated = sync.OnceValues(func() (string, error) {
	r, err := filepath.Abs("../..")
	if err != nil {
		return "", err
	}
	return Generate(Config{Root: r, Targets: Targets, Packages: linked})
})

// sectionOf is the part of the notices file about one module or extra.
func sectionOf(t *testing.T, text, module string) string {
	t.Helper()
	parts := strings.Split(text, "\n"+rule+"\n")
	for i := 1; i+1 < len(parts); i += 2 {
		if head := parts[i]; strings.HasPrefix(head, module+" ") {
			return head + "\n" + parts[i+1]
		}
	}
	t.Fatalf("the notices have no section for %s", module)
	return ""
}

func ptr(s string) *string { return &s }

// fixtures is made-up modules in testdata, as go list would report their packages.
func fixtures(t *testing.T, pkgs ...[3]string) func() ([]Package, error) {
	t.Helper()
	td, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	return func() ([]Package, error) {
		var out []Package
		for _, p := range pkgs { // module folder in testdata, package folder in it, binary
			modDir := filepath.Join(td, p[0])
			out = append(out, Package{Binary: p[2], Dir: filepath.Join(modDir, filepath.FromSlash(p[1])),
				Module: "example.com/" + p[0], Version: "v1.0.0", ModuleDir: modDir})
		}
		return out, nil
	}
}

// The checked-in file, embedded in every binary, is what the generator writes from today's module graph.
func TestNoticesAreCurrent(t *testing.T) {
	want, err := generated()
	if err != nil {
		t.Fatal(err)
	}
	if d := firstDiff(notices.Text(), want); d != "" {
		t.Fatalf("internal/notices/THIRD_PARTY_NOTICES.txt is out of date (%s).\nRun go run ./build/notices and commit the file.", d)
	}
	// What -check reads is the same file.
	dir := t.TempDir()
	out := filepath.Join(dir, "notices.txt")
	if err := os.WriteFile(out, []byte(want), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root(t), outFile))
	if err != nil || string(b) != notices.Text() {
		t.Fatalf("the embedded text isn't %s: %v", outFile, err)
	}
}

// No licence ships as "unknown": the index names every module, and a licence the matcher can't name stops
// the generator, naming the module and saying what to do, until overrides.txt names it.
func TestEveryLicenceIsNamed(t *testing.T) {
	mods := notices.Modules()
	if len(mods) < 20 {
		t.Fatalf("the index has %d modules", len(mods))
	}
	for _, m := range mods {
		if m.License == "" || strings.Contains(strings.ToLower(m.License), "unknown") {
			t.Errorf("%s %s: licence %q", m.Path, m.Version, m.License)
		}
		if _, err := identifiers(m.License); err != nil {
			t.Errorf("%s: %v", m.Path, err)
		}
	}

	// Without the overrides, the MCP SDK's transition notice and goja's Lucent notice have no name.
	_, err := Generate(Config{Root: root(t), Packages: linked, Overrides: ptr("")})
	if err == nil {
		t.Fatal("the generator named every licence without its overrides")
	}
	for _, want := range []string{
		"github.com/modelcontextprotocol/go-sdk v1.9.0: can't name the licence in LICENSE",
		"doesn't say whether they combine with AND or OR",
		"`github.com/modelcontextprotocol/go-sdk/LICENSE <SPDX expression> # sha256:",
		"github.com/dop251/goja/ftoa/LICENSE_LUCENE",
		overridesFile,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error doesn't say %q:\n%v", want, err)
		}
	}

	// A made-up module whose licence nobody can name.
	_, err = Generate(Config{Root: root(t), Packages: fixtures(t, [3]string{"unnamed", ".", "tradecraft"}), Overrides: ptr("")})
	if err == nil || !strings.Contains(err.Error(), "example.com/unnamed v1.0.0: can't name the licence in LICENSE: it matches none") {
		t.Errorf("an unnamed licence: %v", err)
	}
	// Named by an override, with the hash of the text read and the reason, it goes through.
	text, err := Generate(Config{Root: root(t), Packages: fixtures(t, [3]string{"unnamed", ".", "tradecraft"}),
		Overrides: ptr("example.com/unnamed/LICENSE MIT # sha256:" + unnamedHash(t) + " a test\n")})
	if err != nil || !strings.Contains(text, "\nexample.com/unnamed v1.0.0 MIT\n") {
		t.Errorf("with an override: %v", err)
	}
	// A module with no licence file at all.
	_, err = Generate(Config{Root: root(t), Packages: fixtures(t, [3]string{"nothing", ".", "tradecraft"}), Overrides: ptr("")})
	if err == nil || !strings.Contains(err.Error(), "example.com/nothing v1.0.0 has no licence file") {
		t.Errorf("no licence file: %v", err)
	}
	// An override that no module needs any more.
	_, err = Generate(Config{Root: root(t), Packages: fixtures(t, [3]string{"example", ".", "tradecraft"}),
		Overrides: ptr("example.com/gone/LICENSE MIT # sha256:0123456789abcdef it was needed once\n")})
	if err == nil || !strings.Contains(err.Error(), "names example.com/gone/LICENSE, which no linked module has: remove the line") {
		t.Errorf("a stale override: %v", err)
	}
}

// Every identifier in the index is on the allowed list, and a licence that isn't (copyleft, pulled in by a
// new dependency) stops the generator, naming it.
func TestEveryLicenceIsAllowed(t *testing.T) {
	// goja's ftoa/LICENSE_LUCENE is Lucent's notice, SPDX's SMLNJ: that is on the list, HPND is not.
	// regexp2's Unicode tables come under Unicode-3.0, Gio's text-input protocol glue under HPND-sell-variant.
	if !allowed["SMLNJ"] || allowed["HPND"] || !allowed["Unicode-3.0"] || !allowed["HPND-sell-variant"] {
		t.Errorf("SMLNJ allowed %v, HPND allowed %v, Unicode-3.0 allowed %v", allowed["SMLNJ"], allowed["HPND"], allowed["Unicode-3.0"])
	}
	for _, m := range notices.Modules() {
		if bad := disallowed(m.License); len(bad) > 0 {
			t.Errorf("%s %s: %v isn't allowed", m.Path, m.Version, bad)
		}
	}
	_, err := Generate(Config{Root: root(t), Packages: fixtures(t, [3]string{"gpl", ".", "tradecraft-server"}), Overrides: ptr("")})
	if err == nil || !strings.Contains(err.Error(), "example.com/gpl v1.0.0 is licensed GPL-3.0-only, and GPL-3.0-only isn't on the allowed list") {
		t.Errorf("a GPL module: %v", err)
	}
	// An override can't sneak one in either.
	_, err = Generate(Config{Root: root(t), Packages: fixtures(t, [3]string{"unnamed", ".", "tradecraft"}),
		Overrides: ptr("example.com/unnamed/LICENSE MIT OR LGPL-2.1-only # sha256:" + unnamedHash(t) + " a test\n")})
	if err == nil || !strings.Contains(err.Error(), "LGPL-2.1-only isn't on the allowed list") {
		t.Errorf("an override to LGPL: %v", err)
	}
}

// A file that offers a choice keeps the expression that says so, not one of its parts.
func TestDualLicencesKeepTheirExpression(t *testing.T) {
	byPath := map[string]string{}
	for _, m := range notices.Modules() {
		byPath[m.Path] = m.License
	}
	if got := byPath["gioui.org/shader"]; got != "Unlicense OR MIT" {
		t.Errorf("gioui.org/shader is %q", got)
	}
	// Gio's own LICENSE keeps its choice inside the module's expression, beside its Wayland glue's notices.
	if got := byPath["gioui.org"]; !strings.HasPrefix(got, "(Unlicense OR MIT) AND ") {
		t.Errorf("gioui.org is %q", got)
	}
	// go-text's own files are Unlicense OR BSD-3-Clause; the HarfBuzz port in it is MIT.
	if got := byPath["github.com/go-text/typesetting"]; got != "(Unlicense OR BSD-3-Clause) AND MIT" {
		t.Errorf("github.com/go-text/typesetting is %q", got)
	}
	if s := sectionOf(t, notices.Text(), "github.com/go-text/typesetting"); !strings.Contains(s, "\n--- LICENSE (Unlicense OR BSD-3-Clause) ---\n") {
		t.Errorf("go-text's LICENSE isn't labelled with its expression:\n%.300s", s)
	}
	if got := and([]string{"Unlicense OR BSD-3-Clause", "MIT", "MIT"}); got != "(Unlicense OR BSD-3-Clause) AND MIT" {
		t.Errorf("and = %q", got)
	}
	if got := and([]string{"MIT AND BSD-3-Clause", "MIT", "Unicode-3.0"}); got != "MIT AND BSD-3-Clause AND Unicode-3.0" {
		t.Errorf("and = %q", got)
	}
}

// A licence beside the code it covers comes with that code's package, under its path in the module, and
// only when the package is linked.
func TestNestedLicencesAreIncluded(t *testing.T) {
	text := notices.Text()
	for module, files := range map[string][]string{
		"github.com/go-text/typesetting": {"harfbuzz/LICENSE (MIT)"},
		"github.com/dop251/goja":         {"ftoa/LICENSE_LUCENE (SMLNJ)", "ftoa/internal/fast/LICENSE_V8 (BSD-3-Clause)"},
		"github.com/evanw/esbuild":       {"internal/xxhash/LICENSE.txt (MIT)"},
		// regexp2's ATTRIB holds Microsoft's MIT notice for the corefx code it ports and Go's BSD-3-Clause;
		// its syntax tables are generated from Unicode data, whose licence sits in internal/unicodegen,
		// where no linked package is: overrides.txt adds it.
		"github.com/dlclark/regexp2/v2": {"ATTRIB (MIT AND BSD-3-Clause)", "internal/unicodegen/UNICODE-LICENSE.txt (Unicode-3.0)"},
	} {
		s := sectionOf(t, text, module)
		for _, f := range files {
			if !strings.Contains(s, "\n--- "+f+" ---\n") {
				t.Errorf("%s has no %s", module, f)
			}
		}
	}
	// pprof's third_party/svgpan isn't linked, nor are esbuild's npm folders.
	if strings.Contains(text, "svgpan") || strings.Contains(text, "npm/") {
		t.Error("a licence of a package that isn't linked is in the notices")
	}

	with, err := Generate(Config{Root: root(t), Overrides: ptr(""), Packages: fixtures(t,
		[3]string{"example", ".", "tradecraft"}, [3]string{"example", "nested", "tradecraft-cli"})})
	if err != nil {
		t.Fatal(err)
	}
	s := sectionOf(t, with, "example.com/example")
	if !strings.Contains(s, "\n--- nested/LICENSE_V8 (BSD-3-Clause) ---\n") || !strings.Contains(s, "Licence: MIT AND BSD-3-Clause\nLinked into: tradecraft, tradecraft-cli\n") {
		t.Errorf("with the nested package linked:\n%s", s)
	}
	without, err := Generate(Config{Root: root(t), Overrides: ptr(""), Packages: fixtures(t, [3]string{"example", ".", "tradecraft"})})
	if err != nil {
		t.Fatal(err)
	}
	if s := sectionOf(t, without, "example.com/example"); strings.Contains(s, "LICENSE_V8") || !strings.Contains(s, "Licence: MIT\n") {
		t.Errorf("without the nested package linked:\n%s", s)
	}

	// An ATTRIB file is collected like a licence; a file the walk doesn't reach comes in through overrides.txt.
	b, err := os.ReadFile("testdata/example/third_party/DATA-LICENSE.txt")
	if err != nil {
		t.Fatal(err)
	}
	added, err := Generate(Config{Root: root(t), Packages: fixtures(t, [3]string{"example", ".", "tradecraft"}, [3]string{"attrib", ".", "tradecraft"}),
		Overrides: ptr("example.com/example +third_party/DATA-LICENSE.txt Unicode-3.0 # sha256:" + textHash(string(b)) + " the tables are generated from it\n")})
	if err != nil {
		t.Fatal(err)
	}
	if s := sectionOf(t, added, "example.com/example"); !strings.Contains(s, "Licence: MIT AND Unicode-3.0\n") || !strings.Contains(s, "\n--- third_party/DATA-LICENSE.txt (Unicode-3.0) ---\n") {
		t.Errorf("with an added file:\n%s", s)
	}
	if s := sectionOf(t, added, "example.com/attrib"); !strings.Contains(s, "\n--- ATTRIB (MIT) ---\n") {
		t.Errorf("an ATTRIB file:\n%s", s)
	}
	// An added file that isn't there is an error, not a silent gap.
	_, err = Generate(Config{Root: root(t), Packages: fixtures(t, [3]string{"example", ".", "tradecraft"}),
		Overrides: ptr("example.com/example +third_party/GONE.txt MIT # sha256:0123456789abcdef gone\n")})
	if err == nil || !strings.Contains(err.Error(), "third_party/GONE.txt") {
		t.Errorf("a missing added file: %v", err)
	}
}

// A file's SPDX-License-Identifier line names it, whatever text follows.
func TestAnSPDXLineWins(t *testing.T) {
	b, err := os.ReadFile("testdata/spdx/LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	if expr, why := name(string(b)); expr != "MIT" {
		t.Errorf("the ISC text under an MIT line is %q (%s)", expr, why)
	}
	if expr, _ := name(strings.Replace(string(b), "SPDX-License-Identifier: MIT\n", "", 1)); expr != "ISC" {
		t.Errorf("without the line it is %q", expr)
	}
	for text, want := range map[string]string{
		"// SPDX-License-Identifier: Apache-2.0 OR MIT\n":             "Apache-2.0 OR MIT",
		"/* SPDX-License-Identifier: (MIT OR Unlicense) AND ISC */\n": "(MIT OR Unlicense) AND ISC",
		"SPDX-License-Identifier: MIT OR\n":                           "",
	} {
		if got, _ := name(text); got != want {
			t.Errorf("%q names %q, want %q", text, got, want)
		}
	}
}

// Each override says why: an override without a reason is a licence nobody checked.
func TestOverridesNeedAReason(t *testing.T) {
	const h = "# sha256:0123456789abcdef "
	for text, want := range map[string]string{
		"example.com/x/LICENSE MIT\n":                            "example.com/x/LICENSE has no reason",
		"example.com/x/LICENSE MIT # sha256:0123456789abcdef\n":  "example.com/x/LICENSE has no reason",
		"example.com/x/LICENSE MIT # why\n":                      "has no sha256: of the text it was reviewed against",
		"example.com/x/LICENSE MIT # sha256:0123 why\n":          "has no sha256: of the text it was reviewed against",
		"example.com/x/LICENSE " + h + "why\n":                   "example.com/x/LICENSE has no licence",
		"example.com/x/LICENSE MIT AND " + h + "why\n":           "isn't an SPDX expression",
		"a/L MIT " + h + "one\n\n# note\na/L ISC " + h + "two\n": "a/L is also on line 1",
	} {
		if _, err := readOverrides(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
	if _, err := readOverrides("example.com/x + MIT " + h + "why\n"); err == nil || !strings.Contains(err.Error(), "names no file after +") {
		t.Errorf("a + without a file: %v", err)
	}
	o, err := readOverrides("example.com/x +a/b.txt MIT " + h + "added\n")
	if x := o["example.com/x/a/b.txt"]; err != nil || x == nil || x.module != "example.com/x" || x.add != "a/b.txt" || x.expr != "MIT" {
		t.Errorf("an added file: %v %+v", err, x)
	}
	o, err = readOverrides("# a comment\n\nexample.com/x/LICENSE MIT AND Apache-2.0 # sha256:0123456789ABCDEF both texts\n")
	if x := o["example.com/x/LICENSE"]; err != nil || x.expr != "MIT AND Apache-2.0" || x.reason != "both texts" || x.sha != "0123456789abcdef" {
		t.Errorf("a good line: %v %+v", err, x)
	}
	b, err := os.ReadFile(filepath.Join(root(t), overridesFile))
	if err != nil {
		t.Fatal(err)
	}
	o, err = readOverrides(string(b))
	if err != nil {
		t.Fatal(err)
	}
	if m := o["github.com/modelcontextprotocol/go-sdk/LICENSE"]; m == nil || m.expr != "MIT AND Apache-2.0" {
		t.Errorf("the MCP SDK's override: %+v", m)
	}
}

// unnamedHash is the hash overrides.txt gives testdata/unnamed/LICENSE.
func unnamedHash(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/unnamed/LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	return textHash(string(b))
}

// An override holds for the text a person read: a changed licence text fails the generator, and -check
// with it, until someone reads it again. An override names a file, never a whole module.
func TestAChangedLicenceNeedsAnotherReview(t *testing.T) {
	_, err := Generate(Config{Root: root(t), Packages: fixtures(t, [3]string{"unnamed", ".", "tradecraft"}),
		Overrides: ptr("example.com/unnamed/LICENSE MIT # sha256:0123456789abcdef read in 2026\n")})
	if err == nil || !strings.Contains(err.Error(), "example.com/unnamed v1.0.0: the licence text of LICENSE changed since it was reviewed (overrides.txt:1 says sha256:0123456789abcdef, it is now sha256:"+unnamedHash(t)+")") {
		t.Errorf("a changed text: %v", err)
	}
	_, err = Generate(Config{Root: root(t), Packages: fixtures(t, [3]string{"unnamed", ".", "tradecraft"}),
		Overrides: ptr("example.com/unnamed MIT # sha256:" + unnamedHash(t) + " the whole module\n")})
	if err == nil || !strings.Contains(err.Error(), "overrides.txt:1 names the module example.com/unnamed: name its licence files instead") {
		t.Errorf("a whole-module override: %v", err)
	}
	if h := textHash("a\r\nb\n"); h != textHash("a\nb\n") || len(h) != 16 {
		t.Errorf("textHash = %q", h)
	}
}

// A notice that lives only in a source file's header comment (Gio's Wayland glue, generated from the
// Wayland protocols) comes in through overrides.txt as that comment, without the code around it.
func TestSourceNoticesAreIncluded(t *testing.T) {
	s := sectionOf(t, notices.Text(), "gioui.org")
	for _, want := range []string{
		"\n--- app/wayland_xdg_shell.h, from its header comment (MIT) ---\n\nCopyright © 2008-2013 Kristian Høgsberg\n",
		"\n--- app/wayland_xdg_decoration.h, from its header comment (MIT) ---\n\nCopyright © 2018 Simon Ser\n",
		"\n--- app/wayland_text_input.h, from its header comment (HPND-sell-variant) ---\n",
		"Copyright © 2018       Purism SPC\n",
		"Licence: (Unlicense OR MIT) AND HPND-sell-variant AND MIT\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("Gio's section has no %q", want)
		}
	}
	if strings.Contains(s, "#ifndef") || strings.Contains(s, " * ") || strings.Contains(s, "<pre>") {
		t.Error("Gio's section has code or comment markup from the headers")
	}
	for in, want := range map[string]string{
		"/* Generated */\n\n/**\n * @page x\n * <pre>\n *\n * Copyright © 2018 A\n *\n * Permission is granted.\n * </pre>\n */\nint x;\n": "Copyright © 2018 A\n\nPermission is granted.\n",
		"// Copyright 2020 B\n// Use it.\n\npackage x\n":       "Copyright 2020 B\nUse it.\n",
		"/*\n * Copyright (c) 2019 C\n * Free.\n */\nint y;\n": "Copyright (c) 2019 C\nFree.\n",
		"int z; /* no notice */\n":                             "",
	} {
		if got := headerNotice(in); got != want {
			t.Errorf("headerNotice(%q) = %q, want %q", in, got, want)
		}
	}
}

// Google's PATENTS grant travels with the golang.org/x modules that have one, beside their licence, and
// doesn't change their licence expression.
func TestPatentGrantsAreIncluded(t *testing.T) {
	for _, module := range []string{"golang.org/x/sys", "golang.org/x/text", "golang.org/x/net", "golang.org/x/image", "golang.org/x/sync", "golang.org/x/time"} {
		s := sectionOf(t, notices.Text(), module)
		if !strings.Contains(s, "\n--- PATENTS (patent grant) ---\n\nAdditional IP Rights Grant (Patents)\n") || !strings.Contains(s, "Licence: BSD-3-Clause\n") {
			t.Errorf("%s:\n%.400s", module, s)
		}
	}
	if s := sectionOf(t, notices.Text(), "golang.org/x/oauth2"); strings.Contains(s, "PATENTS") {
		t.Error("golang.org/x/oauth2 has no PATENTS file, yet the notices show one")
	}
}

// Modules only one system links are in: the release builds every system's binaries.
func TestPlatformModulesAreIncluded(t *testing.T) {
	s := sectionOf(t, notices.Text(), "github.com/godbus/dbus/v5") // Linux's desktop app only
	if !strings.Contains(s, "Linked into: tradecraft\n") {
		t.Errorf("godbus:\n%.300s", s)
	}
	pkgs := linkedPackages(t)
	if !slices.ContainsFunc(pkgs, func(p Package) bool { return p.Module == "github.com/godbus/dbus/v5" }) {
		t.Error("go list found no godbus package")
	}
	// Stage 4's key store adds github.com/danieljoos/wincred for Windows; once it is in go.mod, it must be here.
	if b, _ := os.ReadFile(filepath.Join(root(t), "go.mod")); strings.Contains(string(b), "github.com/danieljoos/wincred") {
		sectionOf(t, notices.Text(), "github.com/danieljoos/wincred")
	}
}

// The parts that aren't Go modules are in, each file under its path in the repository.
func TestTheExtrasAreIncluded(t *testing.T) {
	text := notices.Text()
	for module, files := range map[string][]string{
		"go":                 {"build/notices/extra/go.LICENSE (BSD-3-Clause)"},
		"inter":              {"internal/desktop/fonts/OFL.txt (OFL-1.1)"},
		"lightweight-charts": {"web/vendor/lightweight-charts.LICENSE (Apache-2.0)", "web/vendor/lightweight-charts.NOTICE (notice)"},
		"quant-terminal":     {"quant-terminal/LICENSE (MIT)", "quant-terminal/NOTICE (notice)"},
	} {
		s := sectionOf(t, text, module)
		for _, f := range files {
			if !strings.Contains(s, "\n--- "+f+" ---\n") {
				t.Errorf("%s has no %s", module, f)
			}
		}
	}
	if s := sectionOf(t, text, "go"); !strings.HasPrefix(s, "go go1.") {
		t.Errorf("Go's section starts %.40q", s)
	}
	if !strings.Contains(sectionOf(t, text, "lightweight-charts"), "TradingView Lightweight Charts™\nCopyright") {
		t.Error("Lightweight Charts' upstream NOTICE isn't quoted")
	}
	// go.LICENSE is the installed Go's LICENSE, where the install keeps it.
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	goroot := strings.TrimSpace(string(out))
	ours, err := os.ReadFile(filepath.Join(root(t), "build/notices/extra/go.LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(goroot, "LICENSE"), filepath.Join(goroot, "..", "LICENSE")} {
		if b, err := os.ReadFile(p); err == nil {
			if string(b) != string(ours) {
				t.Errorf("build/notices/extra/go.LICENSE differs from %s: copy Go's LICENSE there", p)
			}
			return
		}
	}
	t.Logf("no LICENSE found at %s or above it", goroot)
}

// Every canonical text names itself, with its placeholders filled and its optional parts present or not;
// two texts in one file, or a text with more terms, are not named.
func TestCanonicalTexts(t *testing.T) {
	for _, id := range order {
		b, err := texts.ReadFile("texts/" + id + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		full := strings.ReplaceAll(strings.ReplaceAll(string(b), "\n<<optional>>\n", "\n\n"), "<<>>", "Example Holder Inc.")
		required := strings.ReplaceAll(strings.Split(string(b), "\n<<optional>>\n")[0], "<<>>", "the authors")
		for _, text := range []string{full, required, "Copyright (c) 2026 Someone\n\n" + required} {
			if got, why := name(text); got != id {
				t.Errorf("%s names as %q: %s", id, got, why)
			}
		}
	}
	mit, _ := texts.ReadFile("texts/MIT.txt")
	apache, _ := texts.ReadFile("texts/Apache-2.0.txt")
	if got, why := name(string(mit) + "\n" + strings.Split(string(apache), "\n<<optional>>\n")[0]); got != "" || !strings.Contains(why, "MIT") {
		t.Errorf("MIT and Apache-2.0 together name as %q (%s)", got, why)
	}
	if got, why := name(string(mit) + "\nThe Software may not be used by anyone for anything commercial, in any country, on any day.\n"); got != "" || !strings.Contains(why, "more words") {
		t.Errorf("MIT with more terms names as %q (%s)", got, why)
	}
	// A few words can change the terms: only a title may stand beside the text.
	for _, extra := range []string{"Files under foo are licensed under GPL.", "Except the fonts.", "Non-commercial use only.",
		"The new modified revised simplified BSD license version"} {
		if got, why := name(string(mit) + "\n" + extra + "\n"); got != "" || !strings.Contains(why, "more words") {
			t.Errorf("MIT with %q names as %q (%s)", extra, got, why)
		}
	}
	for _, title := range []string{"The MIT License (MIT)\n\n", "MIT License\n\n", "The BSD 3-Clause License\n\n"} {
		body := string(mit)
		if strings.Contains(title, "BSD") {
			b, _ := texts.ReadFile("texts/BSD-3-Clause.txt")
			body = strings.ReplaceAll(string(b), "<<>>", "the authors")
		}
		if got, why := name(title + body); got == "" {
			t.Errorf("%q and its text: %s", title, why)
		}
	}
}

// go list's errors span lines ("missing go.sum entry ...; to add:" and the go get line after it). The
// generator says all of it.
func TestGoListErrorsAreWhole(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":  "module example.com/broken\n\ngo 1.21\n\nrequire example.com/missing v1.0.0\n",
		"main.go": "package main\n\nimport _ \"example.com/missing\"\n\nfunc main() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err := listPackages(Config{Root: dir, Targets: []Target{{Binary: "broken", Package: ".", GOOS: "linux", GOARCH: "amd64"}},
		Env: append([]string{"GOWORK=off", "GOTOOLCHAIN=local"}, offline...)})
	if err == nil {
		t.Fatal("go list reported nothing for a missing module")
	}
	if msg := err.Error(); !strings.Contains(msg, "example.com/missing") || !strings.Contains(msg, "go get") {
		t.Errorf("the error lost its lines:\n%s", msg)
	}
}
