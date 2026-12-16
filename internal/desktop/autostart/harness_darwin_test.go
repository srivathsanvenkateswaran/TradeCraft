package autostart

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A test that forgets newHarness gets an error, not the real LaunchAgents folder.
// Nor SMAppService: the test binary is never registered.
func init() {
	launchAgentsDir = func() (string, error) { return "", errors.New("a test used the real LaunchAgents folder") }
	mainApp = appService{usable: func() bool { return false }, status: func() int { return smNotRegistered },
		register:     func() error { return errors.New("a test used the real SMAppService") },
		unregister:   func() error { return errors.New("a test used the real SMAppService") },
		openSettings: func() error { return errors.New("a test used the real System Settings") }}
}

// newHarness points the LaunchAgents folder at a temp folder.
func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Library", "LaunchAgents") // missing, as on a Mac that has none yet
	old := launchAgentsDir
	launchAgentsDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { launchAgentsDir = old })
	own := filepath.Join(dir, ID+".plist")
	other := filepath.Join(dir, "com.example.other.plist")
	return &harness{
		exe:     "/Users/me/Trade Craft/tradecraft-desktop",
		fixture: fixture(t, "launchagent.plist"),
		entry: func() ([]byte, bool) {
			b, err := os.ReadFile(own)
			return b, err == nil
		},
		plantOther: func() {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(other, plist("/bin/other"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		otherStays: func() bool { _, err := os.Stat(other); return !errors.Is(err, os.ErrNotExist) },
		otherExe:   "/Applications/Other Copy/tradecraft-desktop",
	}
}
