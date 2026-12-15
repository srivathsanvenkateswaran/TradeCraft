package instance

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// folder makes a data folder of mode with files of 0664 in it, as a group shares them.
func folder(t *testing.T, mode os.FileMode, files ...string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("no file modes")
	}
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(filepath.Join(dir, "imports"), 0o775); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("[]"), 0o664); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(dir, f), 0o664); err != nil { // whatever the umask
			t.Fatal(err)
		}
	}
	for _, d := range []string{dir, filepath.Join(dir, "imports")} {
		if err := os.Chmod(d, mode); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func mode(t *testing.T, path ...string) os.FileMode {
	t.Helper()
	st, err := os.Stat(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return st.Mode().Perm()
}

// take acquires dir and gives it back. It returns what was logged.
func take(t *testing.T, dir string) string {
	t.Helper()
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)
	w, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	w.Release()
	return said.String()
}

var (
	ours = []string{"alerts.json", "alerts.json.bad-1765800000", "alert-log.json", "state.json", "state.json.12.tmp",
		"usage.json.bad-20261215-101112", "pairing.json", "secrets.json", "feeds.json", "feeds.json.imported", "desktop.json",
		"imports/BTC_1M.csv"}
	theirs = []string{"notes.txt", "state.json.txt", "my-state.json", "holidays.csv", "imports/holidays.csv", "imports/notes.txt"}
)

// The default data folder is its owner's only, and so are TradeCraft's files in it. Other files keep their
// modes.
func TestTheDataFolderIsItsOwners(t *testing.T) {
	t.Setenv("QT_DATA_DIR", "")
	dir := folder(t, 0o775, append(append([]string{}, ours...), theirs...)...)
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "state.json.bad-1")); err != nil {
		t.Fatal(err)
	}
	said := take(t, dir)
	for _, d := range []string{"", "imports"} {
		if m := mode(t, dir, d); m != 0o700 {
			t.Errorf("the folder %q is %v", d, m)
		}
	}
	for _, f := range ours {
		if m := mode(t, dir, f); m != 0o600 {
			t.Errorf("%s is %v", f, m)
		}
	}
	for _, f := range theirs {
		if m := mode(t, dir, f); m != 0o664 {
			t.Errorf("%s isn't TradeCraft's and is %v", f, m)
		}
	}
	if m := mode(t, outside); m != 0o644 {
		t.Errorf("the file behind a link is %v", m)
	}
	if strings.Count(said, "\n") != 1 || !strings.Contains(said, dir) || !strings.Contains(said, "alerts.json") {
		t.Errorf("the log says %q", said)
	}
	if again := take(t, dir); again != "" {
		t.Errorf("the second start says %q", again)
	}
}

// A folder that QT_DATA_DIR names may be shared on purpose: it keeps its mode, and the log says that others
// can read it.
func TestANamedDataFolderKeepsItsMode(t *testing.T) {
	dir := folder(t, 0o775, "alerts.json", "notes.txt")
	t.Setenv("QT_DATA_DIR", dir+string(filepath.Separator))
	take(t, dir)
	if m := mode(t, dir); m != 0o775 {
		t.Errorf("the folder is %v", m)
	}
	if a, n := mode(t, dir, "alerts.json"), mode(t, dir, "notes.txt"); a != 0o600 || n != 0o664 {
		t.Errorf("alerts.json is %v, notes.txt %v", a, n)
	}
	if said := take(t, dir); strings.Count(said, "\n") != 1 || !strings.Contains(said, "QT_DATA_DIR") {
		t.Errorf("the log says %q", said)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if said := take(t, dir); said != "" {
		t.Errorf("a private folder: %q", said)
	}
	// One that isn't there is made, and is private.
	made := filepath.Join(t.TempDir(), "new")
	t.Setenv("QT_DATA_DIR", made)
	if said := take(t, made); said != "" || mode(t, made) != 0o700 {
		t.Errorf("a new folder is %v: %q", mode(t, made), said)
	}
}
