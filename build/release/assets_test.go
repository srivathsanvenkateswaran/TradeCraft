package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// firstRelease is the overview's list of what version 0.1.0 attaches, 29 files besides the two
// that describe them.
var firstRelease = []string{
	"tradecraft-0.1.0-macos-universal.dmg",
	"tradecraft-0.1.0-windows-x64.msi",
	"tradecraft-0.1.0-windows-arm64.msi",
	"tradecraft-0.1.0-windows-x64-portable.zip",
	"tradecraft-0.1.0-windows-arm64-portable.zip",
	"tradecraft-0.1.0-linux-x86_64.AppImage",
	"tradecraft-0.1.0-linux-x86_64.deb",
	"tradecraft-0.1.0-linux-x86_64.rpm",
	"tradecraft-0.1.0-linux-x86_64.pkg.tar.zst",
	"tradecraft-0.1.0-linux-x86_64.tar.gz",
	"tradecraft-0.1.0-linux-aarch64.AppImage",
	"tradecraft-0.1.0-linux-aarch64.deb",
	"tradecraft-0.1.0-linux-aarch64.rpm",
	"tradecraft-0.1.0-linux-aarch64.pkg.tar.zst",
	"tradecraft-0.1.0-linux-aarch64.tar.gz",
	"tradecraft-server-0.1.0-linux-x86_64.tar.gz",
	"tradecraft-server-0.1.0-linux-aarch64.tar.gz",
	"tradecraft-server-0.1.0-linux-armv7.tar.gz",
	"tradecraft-server-0.1.0-macos-arm64.zip",
	"tradecraft-server-0.1.0-macos-x86_64.zip",
	"tradecraft-server-0.1.0-windows-x64.zip",
	"tradecraft-server-0.1.0-windows-arm64.zip",
	"tradecraft-cli-0.1.0-linux-x86_64.tar.gz",
	"tradecraft-cli-0.1.0-linux-aarch64.tar.gz",
	"tradecraft-cli-0.1.0-linux-armv7.tar.gz",
	"tradecraft-cli-0.1.0-macos-arm64.zip",
	"tradecraft-cli-0.1.0-macos-x86_64.zip",
	"tradecraft-cli-0.1.0-windows-x64.zip",
	"tradecraft-cli-0.1.0-windows-arm64.zip",
}

func names(as []Asset) []string {
	var out []string
	for _, a := range as {
		out = append(out, a.Name())
	}
	return out
}

func TestExpectedForTheFirstRelease(t *testing.T) {
	got := names(Expected("0.1.0", AllFamilies))
	if len(got) != 29 {
		t.Fatalf("%d assets, want 29: %v", len(got), got)
	}
	want := slices.Clone(firstRelease)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("expected list differs\n got: %v\nwant: %v", got, want)
	}
}

func TestExpectedByFamily(t *testing.T) {
	for family, n := range map[string]int{"macos": 1, "windows": 4, "linux": 10, "server": 7, "cli": 7} {
		if got := len(Expected("0.1.0", []string{family})); got != n {
			t.Errorf("%s: %d assets, want %d", family, got, n)
		}
	}
	if got := len(Expected("0.1.0", []string{"server", "cli"})); got != 14 {
		t.Errorf("server and cli: %d assets, want 14", got)
	}
	if got := Expected("0.1.0", []string{"nonsense"}); len(got) != 0 {
		t.Errorf("an unknown family has assets: %v", got)
	}
}

// The launcher reads the desktop app's files with the stem "tradecraft".
func TestAssetNamesParseAsTheLauncherDoes(t *testing.T) {
	wantOS := map[string]string{"dmg": "macos", "msi": "windows", "portable.zip": "windows"}
	for _, a := range Expected("0.1.0", []string{"macos", "windows", "linux"}) {
		got, ok := ParseLikeLauncher(a.Name(), "tradecraft")
		if !ok {
			t.Errorf("%s doesn't parse", a.Name())
			continue
		}
		if got != a {
			t.Errorf("%s parses as %+v, want %+v", a.Name(), got, a)
		}
		if w, ok := wantOS[a.Kind]; ok && got.OS != w {
			t.Errorf("%s: os %q, want %q", a.Name(), got.OS, w)
		}
	}
}

func TestServerAndCLIAreNotTheApp(t *testing.T) {
	for _, a := range Expected("0.1.0", []string{"server", "cli"}) {
		if got, ok := ParseLikeLauncher(a.Name(), "tradecraft"); ok {
			t.Errorf("%s parses as the app: %+v", a.Name(), got)
		}
	}
	// The launcher's own test case: a sibling app's name with the app's stem as a prefix.
	if got, ok := ParseLikeLauncher("figcraft-server-0.5.1-linux-x86_64.tar.gz", "figcraft"); ok {
		t.Errorf("figcraft-server parses as figcraft: %+v", got)
	}
}

func TestAPreReleaseVersionStillParses(t *testing.T) {
	for _, a := range Expected("0.1.0-rc.1", []string{"macos", "windows", "linux"}) {
		got, ok := ParseLikeLauncher(a.Name(), "tradecraft")
		if !ok || got.Version != "0.1.0-rc.1" || got != a {
			t.Errorf("%s parses as %+v, %v", a.Name(), got, ok)
		}
	}
}

func TestParseLikeLauncherRefuses(t *testing.T) {
	for _, name := range []string{
		"tradecraft-0.1.0-linux-armv7.tar.gz", // not an arch the launcher knows
		"tradecraft-0.1.0-plan9-x64.tar.gz",   // not an os
		"tradecraft-v0.1.0-linux-x86_64.deb",  // version must start with a digit
		"tradecraft-0.1.0-linux-x86_64.zip",   // only -portable.zip is read
		"tradecraft-0.1.0-linux-x86_64.exe",
		"tradecraft-0.1.0-x64.msi",
		"other-0.1.0-windows-x64.msi",
		"tradecraft-0.1.0-windows-x64.msi.sig",
	} {
		if got, ok := ParseLikeLauncher(name, "tradecraft"); ok {
			t.Errorf("%s parses as %+v", name, got)
		}
	}
	if _, ok := ParseLikeLauncher("TradeCraft-0.1.0-windows-x64.msi", "tradecraft"); !ok {
		t.Error("the stem should match without regard to case")
	}
}

func TestNamesUseOnlyTheLaunchersCharacters(t *testing.T) {
	ok := regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)
	for _, v := range []string{"0.1.0", "0.1.0-rc.1", "0.0.0-pr.57"} {
		for _, n := range names(Expected(v, AllFamilies)) {
			if !ok.MatchString(n) || strings.ContainsAny(n, "/\\ ") {
				t.Errorf("%q has a character the launcher refuses", n)
			}
		}
	}
	for _, bad := range []string{"a b.zip", "a/b.zip", "a$.zip", "ä.zip", "", "a\n.zip"} {
		if validName(bad) {
			t.Errorf("validName(%q) is true", bad)
		}
	}
}

func TestNameFillsInTheDefaultKind(t *testing.T) {
	for _, tc := range []struct{ app, os, arch, want string }{
		{"tradecraft-server", "linux", "armv7", "tradecraft-server-0.1.0-linux-armv7.tar.gz"},
		{"tradecraft-cli", "macos", "arm64", "tradecraft-cli-0.1.0-macos-arm64.zip"},
		{"tradecraft-cli", "windows", "x64", "tradecraft-cli-0.1.0-windows-x64.zip"},
	} {
		if got := (Asset{App: tc.app, Version: "0.1.0", OS: tc.os, Arch: tc.arch, Kind: DefaultKind(tc.os)}).Name(); got != tc.want {
			t.Errorf("got %s, want %s", got, tc.want)
		}
	}
}
