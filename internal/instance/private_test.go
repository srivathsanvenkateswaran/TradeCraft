package instance

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Whoever takes the data folder makes it and what is in it its owner's only.
func TestTheDataFolderIsItsOwners(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file modes")
	}
	dir := filepath.Join(t.TempDir(), "data")
	outside := filepath.Join(t.TempDir(), "outside")
	files := []string{"alerts.json", "alert-log.json", "state.json", "imports/X.csv"}
	if err := os.MkdirAll(filepath.Join(dir, "imports"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range append([]string{outside}, files...) {
		if !filepath.IsAbs(f) {
			f = filepath.Join(dir, f)
		}
		if err := os.WriteFile(f, []byte("[]"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	w, err := TryAcquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Release()
	mode := func(path string) os.FileMode {
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return st.Mode().Perm()
	}
	for _, d := range []string{dir, filepath.Join(dir, "imports")} {
		if m := mode(d); m != 0o700 {
			t.Errorf("%s is %v", d, m)
		}
	}
	for _, f := range files {
		if m := mode(filepath.Join(dir, f)); m != 0o600 {
			t.Errorf("%s is %v", f, m)
		}
	}
	if m := mode(outside); m != 0o644 {
		t.Errorf("the file behind a link is %v", m)
	}
}
