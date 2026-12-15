package providers

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// How much was asked of which source is its owner's only.
func TestTheUsageFileIsItsOwners(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file modes")
	}
	path := filepath.Join(t.TempDir(), "usage.json")
	if err := writeUsage(path, []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if m := fi.Mode().Perm(); m != 0o600 {
		t.Errorf("mode %o, want 600", m)
	}
}
