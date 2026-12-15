package state

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The state is its owner's only after a save too, also in a folder that others can open.
func TestASavedStateIsItsOwners(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file modes")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	st := open(t, dir)
	for _, body := range []string{`{"symbol":"BTCUSDT"}`, `{"symbol":"ETHUSDT"}`} {
		mustPatch(t, st, body)
		if err := st.Flush(); err != nil {
			t.Fatal(err)
		}
		files, err := filepath.Glob(filepath.Join(dir, File+"*"))
		if err != nil || len(files) == 0 {
			t.Fatal(files, err)
		}
		for _, f := range files {
			fi, err := os.Stat(f)
			if err != nil {
				t.Fatal(err)
			}
			if m := fi.Mode().Perm(); m != 0o600 {
				t.Errorf("%s has mode %o after a save, want 600", filepath.Base(f), m)
			}
		}
	}
}
