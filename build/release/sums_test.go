package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSumsFormat(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"b.zip": "bee", "a.tar.gz": "ay", "build-info.json": "{}"})
	if err := WriteSums(dir); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, SumsFile))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 3 || !strings.HasSuffix(string(raw), "\n") {
		t.Fatalf("lines: %q", raw)
	}
	for i, name := range []string{"a.tar.gz", "b.zip", "build-info.json"} { // sorted by name
		sum := sha256.Sum256([]byte(map[string]string{"a.tar.gz": "ay", "b.zip": "bee", "build-info.json": "{}"}[name]))
		if want := hex.EncodeToString(sum[:]) + "  " + name; lines[i] != want {
			t.Errorf("line %d: %q, want %q", i, lines[i], want)
		}
	}
	if strings.Contains(string(raw), SumsFile) {
		t.Error("the sums list itself")
	}
	if p, err := exec.LookPath("sha256sum"); err == nil {
		cmd := exec.Command(p, "-c", SumsFile)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("sha256sum -c: %v\n%s", err, out)
		}
	}
	// Writing again, with the sums file there, gives the same file.
	if err := WriteSums(dir); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(filepath.Join(dir, SumsFile))
	if string(again) != string(raw) {
		t.Error("a second run changed the file")
	}
}

func TestSumsRefuseASubfolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteSums(dir); err == nil {
		t.Error("a folder inside the release folder is accepted")
	}
}

// release makes a folder that check accepts.
func release(t *testing.T, version string, families []string) string {
	t.Helper()
	dir := t.TempDir()
	for _, a := range Expected(version, families) {
		writeFiles(t, dir, map[string]string{a.Name(): "content of " + a.Name()})
	}
	if err := WriteBuildInfo(filepath.Join(dir, InfoFile), BuildInfo{Version: version, Commit: testCommit, Go: "go1.27.1", PageSHA256: testPage, WindowsSigning: "none"}); err != nil {
		t.Fatal(err)
	}
	if err := WriteSums(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestEveryAssetHasAChecksum(t *testing.T) {
	dir := release(t, "0.1.0", AllFamilies)
	if err := Check(dir, "0.1.0", AllFamilies); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, SumsFile))
	for _, a := range Expected("0.1.0", AllFamilies) {
		if !strings.Contains(string(raw), "  "+a.Name()+"\n") {
			t.Errorf("no line for %s", a.Name())
		}
	}
	// Drop one line: check names the file.
	var kept []string
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if !strings.HasSuffix(l, "-macos-universal.dmg") {
			kept = append(kept, l)
		}
	}
	os.WriteFile(filepath.Join(dir, SumsFile), []byte(strings.Join(kept, "\n")+"\n"), 0o644)
	err := Check(dir, "0.1.0", AllFamilies)
	if err == nil || !strings.Contains(err.Error(), "tradecraft-0.1.0-macos-universal.dmg") {
		t.Errorf("a missing sum line: %v", err)
	}
}

func TestCheckFindsAWrongChecksum(t *testing.T) {
	dir := release(t, "0.1.0", []string{"server"})
	writeFiles(t, dir, map[string]string{"tradecraft-server-0.1.0-linux-x86_64.tar.gz": "changed"})
	err := Check(dir, "0.1.0", []string{"server"})
	if err == nil || !strings.Contains(err.Error(), "tradecraft-server-0.1.0-linux-x86_64.tar.gz") {
		t.Errorf("a changed file: %v", err)
	}
}

func TestCheckFindsAMissingAsset(t *testing.T) {
	dir := release(t, "0.1.0", []string{"server", "cli"})
	if err := os.Remove(filepath.Join(dir, "tradecraft-cli-0.1.0-linux-armv7.tar.gz")); err != nil {
		t.Fatal(err)
	}
	WriteSums(dir)
	err := Check(dir, "0.1.0", []string{"server", "cli"})
	if err == nil || !strings.Contains(err.Error(), "tradecraft-cli-0.1.0-linux-armv7.tar.gz") {
		t.Errorf("a missing asset: %v", err)
	}
	empty := t.TempDir()
	err = Check(empty, "0.1.0", []string{"server", "cli"})
	if err == nil {
		t.Fatal("an empty folder passes")
	}
	if n := strings.Count(err.Error(), "tradecraft-"); n < 14 {
		t.Errorf("names %d of the 14 missing archives: %v", n, err)
	}
}

func TestCheckFindsAnExtraFile(t *testing.T) {
	dir := release(t, "0.1.0", []string{"server"})
	writeFiles(t, dir, map[string]string{"notes.txt": "x"})
	WriteSums(dir)
	err := Check(dir, "0.1.0", []string{"server"})
	if err == nil || !strings.Contains(err.Error(), "notes.txt") {
		t.Errorf("an extra file: %v", err)
	}
}

func TestCheckFindsAnotherVersion(t *testing.T) {
	dir := release(t, "0.1.0", []string{"server"})
	if err := Check(dir, "0.2.0", []string{"server"}); err == nil {
		t.Error("files of 0.1.0 pass as 0.2.0")
	}
	other := release(t, "0.1.0", []string{"server"})
	WriteBuildInfo(filepath.Join(other, InfoFile), BuildInfo{Version: "0.9.9", Commit: testCommit, Go: "g", PageSHA256: testPage, WindowsSigning: "none"})
	WriteSums(other)
	if err := Check(other, "0.1.0", []string{"server"}); err == nil || !strings.Contains(err.Error(), "0.9.9") {
		t.Errorf("a build-info.json of another version: %v", err)
	}
}

func TestCheckRefusesAnEmptyFile(t *testing.T) {
	dir := release(t, "0.1.0", []string{"server"})
	writeFiles(t, dir, map[string]string{"tradecraft-server-0.1.0-linux-armv7.tar.gz": ""})
	WriteSums(dir)
	err := Check(dir, "0.1.0", []string{"server"})
	if err == nil || !strings.Contains(err.Error(), "tradecraft-server-0.1.0-linux-armv7.tar.gz is empty") {
		t.Errorf("an empty archive: %v", err)
	}
}
