package instance

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWriteReadRemove(t *testing.T) {
	dir := t.TempDir()
	if _, ok := Read(dir); ok {
		t.Fatal("no file yet")
	}
	info := Info{PID: os.Getpid(), Port: 3991, URL: "http://127.0.0.1:3991", DataDir: dir}
	if err := Write(dir, info); err != nil {
		t.Fatal(err)
	}
	if got, ok := Read(dir); !ok || got != info {
		t.Fatalf("Read = %+v %v", got, ok)
	}
	Remove(dir, os.Getpid()+1) // someone else's: kept
	if _, ok := Read(dir); !ok {
		t.Fatal("Remove deleted another pid's file")
	}
	Remove(dir, os.Getpid())
	if _, ok := Read(dir); ok {
		t.Fatal("Remove left our file")
	}
}

func TestAlive(t *testing.T) {
	if !Alive(os.Getpid()) {
		t.Error("this process should be alive")
	}
	if Alive(0) || Alive(-1) {
		t.Error("pid 0 and -1 aren't processes")
	}
	if Alive(1 << 30) {
		t.Error("pid 1<<30 shouldn't exist")
	}
}

// A browser tab compares the id with the one it was loaded with, also after the server was started again.
func TestDirID(t *testing.T) {
	dir := t.TempDir()
	id := DirID(dir)
	// The id is 32 hex digits made from the path, so the path itself can't be read from it. A check that the
	// folder's name isn't in it would fail by chance: t.TempDir names folders 001, 002 and so on.
	if _, err := hex.DecodeString(id); len(id) != 32 || err != nil {
		t.Errorf("the id of %s is %q", dir, id)
	}
	if again := DirID(filepath.Join(dir, "x", "..") + string(filepath.Separator)); again != id {
		t.Errorf("another spelling of the folder has %q, not %q", again, id)
	}
	if other := DirID(t.TempDir()); other == id {
		t.Error("two folders have the same id")
	}
	t.Chdir(filepath.Dir(dir))
	if rel := DirID(filepath.Base(dir)); rel != id {
		t.Errorf("the relative path has %q, not %q", rel, id)
	}
	if runtime.GOOS == "windows" {
		if upper := DirID(strings.ToUpper(dir)); upper != id {
			t.Errorf("the path in capitals has %q, not %q", upper, id)
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if linked := DirID(link); linked != id {
		t.Errorf("the symlink has %q, not %q", linked, id)
	}
}

// A server with the page's program is opened at /app; one without it, and a record from before App (an earlier
// version, or one from before the lock), at its base, where / is the classic page.
func TestAppURL(t *testing.T) {
	if got := (Info{URL: "http://127.0.0.1:3991", App: true}).AppURL(); got != "http://localhost:3991/app" {
		t.Errorf("with the page: %q", got)
	}
	if got := (Info{URL: "http://127.0.0.1:3991"}).AppURL(); got != "http://localhost:3991" {
		t.Errorf("without: %q", got)
	}
}

func TestPageURL(t *testing.T) {
	for url, want := range map[string]string{
		"http://127.0.0.1:3991":    "http://localhost:3991",
		"http://localhost:3991":    "http://localhost:3991",
		"http://192.168.1.20:3991": "http://192.168.1.20:3991",
		"http://[::1]:3991":        "http://[::1]:3991",
		"":                         "",
	} {
		if got := (Info{URL: url}).PageURL(); got != want {
			t.Errorf("%q opens %q, want %q", url, got, want)
		}
	}
}

// The record says where keys are sent to: it is for its owner only, also in place of one from an older version.
func TestTheRecordIsItsOwners(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file modes")
	}
	dir := t.TempDir()
	os.WriteFile(Path(dir), []byte("{}"), 0o644)
	if err := Write(dir, Info{PID: 1}); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(Path(dir)); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("%v, %v", st.Mode(), err)
	}
}
