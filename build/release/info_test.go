package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var (
	testCommit = strings.Repeat("ab12", 10) // 40 hex characters
	testPage   = strings.Repeat("cd34", 16) // 64
)

func TestBuildInfoRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "build-info.json")
	in := BuildInfo{Version: "0.1.0", Commit: testCommit, Go: "go1.27.1", PageSHA256: testPage, MacSigned: true, WindowsSigning: "signpath"}
	if err := WriteBuildInfo(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := ReadBuildInfo(path)
	if err != nil || out != in {
		t.Errorf("got %+v, %v; want %+v", out, err, in)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"PageSHA256": "`+testPage+`"`) || !strings.HasSuffix(string(raw), "}\n") {
		t.Errorf("file: %s", raw)
	}
}

func TestBuildInfoRejectsWhatItCannotSay(t *testing.T) {
	dir := t.TempDir()
	if err := WriteBuildInfo(filepath.Join(dir, "a"), BuildInfo{Version: "0.1.0", Commit: testCommit, Go: "g", PageSHA256: testPage, WindowsSigning: "magic"}); err == nil {
		t.Error("an unknown signing state is written")
	}
	if err := WriteBuildInfo(filepath.Join(dir, "b"), BuildInfo{Commit: testCommit, Go: "g", PageSHA256: testPage, WindowsSigning: "none"}); err == nil {
		t.Error("a build info with no version is written")
	}
}

func TestPageHashFromBuildJSON(t *testing.T) {
	p := filepath.Join(t.TempDir(), "build.json")
	os.WriteFile(p, []byte(`{"go":"go1.27.1","wasm":10,"gzip":5,"sha256":"deadbeef"}`), 0o644)
	if got, err := PageHash(p); err != nil || got != "deadbeef" {
		t.Errorf("%q, %v", got, err)
	}
	os.WriteFile(p, []byte(`{"go":"x"}`), 0o644)
	if _, err := PageHash(p); err == nil {
		t.Error("a build.json with no hash passes")
	}
	if _, err := PageHash(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("a missing file passes")
	}
}

func TestBuildInfoNeedsACommitAndAPageHash(t *testing.T) {
	dir := t.TempDir()
	ok := BuildInfo{Version: "0.1.0", Commit: testCommit, Go: "g", PageSHA256: testPage, WindowsSigning: "none"}
	for name, mod := range map[string]func(*BuildInfo){
		"no commit":        func(b *BuildInfo) { b.Commit = "" },
		"short commit":     func(b *BuildInfo) { b.Commit = "abc" },
		"uppercase commit": func(b *BuildInfo) { b.Commit = strings.ToUpper(testCommit) },
		"not hex commit":   func(b *BuildInfo) { b.Commit = strings.Repeat("g", 40) },
		"no page hash":     func(b *BuildInfo) { b.PageSHA256 = "" },
		"short page hash":  func(b *BuildInfo) { b.PageSHA256 = "ff" },
		"page not hex":     func(b *BuildInfo) { b.PageSHA256 = strings.Repeat("z", 64) },
	} {
		b := ok
		mod(&b)
		if err := WriteBuildInfo(filepath.Join(dir, "x.json"), b); err == nil {
			t.Errorf("%s is written", name)
		}
	}
	if err := WriteBuildInfo(filepath.Join(dir, "x.json"), ok); err != nil {
		t.Error(err)
	}
}
