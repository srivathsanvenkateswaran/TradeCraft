package autostart

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// realAutostartDir is the function that finds the user's folder, which only its own test calls.
var realAutostartDir = autostartDir

// A test that forgets newHarness gets an error, not the real autostart folder.
func init() {
	autostartDir = func() (string, error) { return "", errors.New("a test used the real autostart folder") }
}

// newHarness points the autostart folder at a temp folder.
func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".config", "autostart") // missing, as on a desktop that has none yet
	old := autostartDir
	autostartDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { autostartDir = old })
	own := filepath.Join(dir, "tradecraft.desktop")
	other := filepath.Join(dir, "other.desktop")
	return &harness{
		exe:     "/home/me/Trade Craft/tradecraft-desktop",
		fixture: fixture(t, "tradecraft.desktop"),
		entry: func() ([]byte, bool) {
			b, err := os.ReadFile(own)
			return b, err == nil
		},
		plantOther: func() {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(other, desktopEntry("/usr/bin/other"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		otherStays: func() bool { _, err := os.Stat(other); return !errors.Is(err, os.ErrNotExist) },
		otherExe:   "/opt/other copy/tradecraft-desktop",
	}
}

func TestTheFolderFollowsXDGConfigHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/custom/config")
	if got, _ := realAutostartDir(); got != "/custom/config/autostart" {
		t.Errorf("with XDG_CONFIG_HOME the folder is %s", got)
	}
	t.Setenv("XDG_CONFIG_HOME", "relative/is/ignored")
	home, _ := os.UserHomeDir()
	if got, _ := realAutostartDir(); got != filepath.Join(home, ".config", "autostart") {
		t.Errorf("with a relative XDG_CONFIG_HOME the folder is %s", got)
	}
}
