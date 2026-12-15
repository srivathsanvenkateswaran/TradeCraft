package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCmd(args ...string) (string, error) {
	var out bytes.Buffer
	err := run(args, &out)
	return out.String(), err
}

func TestNameCommand(t *testing.T) {
	got, err := runCmd("name", "-app", "tradecraft-server", "-os", "linux", "-arch", "armv7", "-version", "0.1.0")
	if err != nil || got != "tradecraft-server-0.1.0-linux-armv7.tar.gz\n" {
		t.Errorf("%q, %v", got, err)
	}
	got, err = runCmd("name", "-app", "tradecraft", "-os", "windows", "-arch", "x64", "-kind", "portable.zip", "-version", "0.1.0")
	if err != nil || got != "tradecraft-0.1.0-windows-x64-portable.zip\n" {
		t.Errorf("%q, %v", got, err)
	}
	if _, err := runCmd("name", "-app", "tradecraft-server", "-os", "linux", "-version", "0.1.0"); err == nil {
		t.Error("no arch is accepted")
	}
	if _, err := runCmd("name", "-app", "x y", "-os", "linux", "-arch", "x64", "-version", "1"); err == nil {
		t.Error("a name with a space is accepted")
	}
}

func TestExpectedCommand(t *testing.T) {
	got, err := runCmd("expected", "-version", "0.1.0", "-families", "server,cli")
	lines := strings.Fields(got)
	if err != nil || len(lines) != 14 || lines[0] != "tradecraft-server-0.1.0-linux-x86_64.tar.gz" {
		t.Errorf("%v %v", lines, err)
	}
	if _, err := runCmd("expected", "-version", "0.1.0", "-families", "server,sever"); err == nil {
		t.Error("a mistyped family is accepted")
	}
}

func TestInfoSumsCheckCommands(t *testing.T) {
	dir := t.TempDir()
	for _, a := range Expected("0.1.0-rc.1", []string{"server", "cli"}) {
		os.WriteFile(filepath.Join(dir, a.Name()), []byte(a.Name()), 0o644)
	}
	page := filepath.Join(t.TempDir(), "build.json")
	os.WriteFile(page, []byte(`{"sha256":"`+testPage+`"}`), 0o644)
	if _, err := runCmd("check", "-version", "0.1.0-rc.1", "-families", "server,cli", dir); err == nil {
		t.Fatal("check passes before the sums and build info exist")
	}
	if _, err := runCmd("info", "-out", filepath.Join(dir, InfoFile), "-version", "0.1.0-rc.1", "-commit", testCommit, "-page", page); err != nil {
		t.Fatal(err)
	}
	if _, err := runCmd("sums", dir); err != nil {
		t.Fatal(err)
	}
	if _, err := runCmd("check", "-version", "0.1.0-rc.1", "-families", "server,cli", dir); err != nil {
		t.Fatal(err)
	}
	b, _ := ReadBuildInfo(filepath.Join(dir, InfoFile))
	if b.PageSHA256 != testPage || b.Commit != testCommit || b.WindowsSigning != "none" || b.MacSigned || b.Go == "" {
		t.Errorf("%+v", b)
	}
}

func TestUnknownCommand(t *testing.T) {
	if _, err := runCmd("frobnicate"); err == nil {
		t.Error("an unknown command is accepted")
	}
	if _, err := runCmd(); err == nil {
		t.Error("no command is accepted")
	}
}

func TestStrayArgumentsAreRefused(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "build.json")
	os.WriteFile(page, []byte(`{"sha256":"`+testPage+`"}`), 0o644)
	for _, args := range [][]string{
		// A flag that needs no value, followed by one: Go's parser stops there, and the rest would be ignored.
		{"info", "-out", filepath.Join(dir, "i.json"), "-version", "0.1.0", "-commit", testCommit, "-page", page, "-mac-signed", "true", "-windows-signing", "azure"},
		{"name", "-app", "tradecraft-server", "-os", "linux", "-arch", "armv7", "-version", "0.1.0", "extra"},
		{"expected", "-version", "0.1.0", "extra"},
		{"sums", dir, "extra"},
		{"check", "-version", "0.1.0", dir, "extra"},
	} {
		if _, err := runCmd(args...); err == nil {
			t.Errorf("%v is accepted", args)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "i.json")); err == nil {
		t.Error("info wrote a file with arguments it ignored")
	}
}

func TestNameRefusesWhatNoReleaseHolds(t *testing.T) {
	for _, args := range [][]string{
		{"-app", "nope", "-os", "linux", "-arch", "x86_64"},
		{"-app", "tradecraft-server", "-os", "darwin", "-arch", "arm64"},
		{"-app", "tradecraft-server", "-os", "linux", "-arch", "amd64"},
		{"-app", "tradecraft-server", "-os", "macos", "-arch", "armv7"},
		{"-app", "tradecraft-server", "-os", "linux", "-arch", "x86_64", "-kind", "zip"},
		{"-app", "tradecraft", "-os", "linux", "-arch", "x86_64", "-kind", "exe"},
	} {
		if got, err := runCmd(append([]string{"name", "-version", "0.1.0"}, args...)...); err == nil {
			t.Errorf("%v gives %q", args, got)
		}
	}
	if got, err := runCmd("name", "-app", "tradecraft", "-os", "linux", "-arch", "aarch64", "-kind", "deb", "-version", "0.1.0"); err != nil || got != "tradecraft-0.1.0-linux-aarch64.deb\n" {
		t.Errorf("%q, %v", got, err)
	}
}
