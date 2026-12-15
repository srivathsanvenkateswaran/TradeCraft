package keys

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fileOnly(t *testing.T, dir string) *Keys {
	t.Helper()
	k, err := Open(Options{DataDir: dir, ID: "x", NoOS: true, Env: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestTheFileIsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no mode bits")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, File)
	// One that a copy left readable to everybody is closed when it is opened, and every write closes it.
	if err := os.WriteFile(file, []byte(`{"keys":{"fred":{"key":"made-up"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chmod(file, 0o644)
	k := fileOnly(t, dir)
	mode := func() os.FileMode {
		st, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		return st.Mode().Perm()
	}
	if mode() != 0o600 {
		t.Errorf("after Open: %v", mode())
	}
	if err := k.Set("finnhub", map[string]string{"key": "made-up"}); err != nil {
		t.Fatal(err)
	}
	if mode() != 0o600 {
		t.Errorf("after Set: %v", mode())
	}
	// Nothing else is left beside it.
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Errorf("the folder has %v", files)
	}
}

// A write that fails leaves the file as it was and no half of a new one.
func TestAFailedWriteKeepsTheFile(t *testing.T) {
	dir := t.TempDir()
	k := fileOnly(t, dir)
	if err := k.Set("fred", map[string]string{"key": "first"}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, File))
	old := rename
	rename = func(string, string) error { return os.ErrPermission }
	err := k.Set("fred", map[string]string{"key": "second"})
	rename = old
	if err == nil {
		t.Fatal("no error")
	}
	after, _ := os.ReadFile(filepath.Join(dir, File))
	if !bytes.Equal(before, after) {
		t.Errorf("the file changed")
	}
	if v, _, _ := k.Get("fred", "key"); v != "first" {
		t.Errorf("Get gives %q after the failed write", v)
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("the folder has %v", files)
	}
}

// A file that can't be read is kept as it is: nothing is written over it, and its text isn't in the error.
func TestABrokenFileIsKept(t *testing.T) {
	dir := t.TempDir()
	const text = `{"keys":{"fred":{"key":"made-up-value-0009"}`
	os.WriteFile(filepath.Join(dir, File), []byte(text), 0o600)
	k, err := Open(Options{DataDir: dir, ID: "x", NoOS: true, Env: func(n string) string {
		return map[string]string{"TC_KEY_FRED_KEY": "from-env"}[n]
	}})
	if err == nil || strings.Contains(err.Error(), "made-up") {
		t.Fatalf("Open: %v", err)
	}
	// The variables still work, and a Set refuses rather than lose what the file has.
	if v, from, _ := k.Get("fred", "key"); v != "from-env" || from != FromEnv {
		t.Errorf("Get: %q %q", v, from)
	}
	if k.Set("finnhub", map[string]string{"key": "x"}) == nil {
		t.Error("Set wrote over a file that couldn't be read")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, File)); string(b) != text {
		t.Errorf("the file is %s", b)
	}
}

// What a later version adds to the file stays.
func TestUnknownKeysOfTheFileAreKept(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, File), []byte(`{"later":{"a":1},"keys":{}}`), 0o600)
	if err := fileOnly(t, dir).Set("fred", map[string]string{"key": "x"}); err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	b, _ := os.ReadFile(filepath.Join(dir, File))
	if json.Unmarshal(b, &doc) != nil || len(doc["later"]) == 0 {
		t.Errorf("the file is %s", b)
	}
}

// Another process (a tradecraft-cli that took the folder's lock) changed the keys: the next read has them.
func TestAnotherProcesssChangeIsSeen(t *testing.T) {
	dir := t.TempDir()
	long := fileOnly(t, dir) // an MCP server that runs for hours
	long.Get("fred", "key")
	if err := fileOnly(t, dir).Set("fred", map[string]string{"key": "new"}); err != nil {
		t.Fatal(err)
	}
	long.checked = long.checked.Add(-2 * recheck)
	if v, _, _ := long.Get("fred", "key"); v != "new" {
		t.Errorf("Get gives %q", v)
	}
	// And a write after somebody else's keeps it.
	if err := fileOnly(t, dir).Set("tiingo", map[string]string{"token": "theirs"}); err != nil {
		t.Fatal(err)
	}
	if err := long.Set("finnhub", map[string]string{"key": "mine"}); err != nil {
		t.Fatal(err)
	}
	if v, _, _ := fileOnly(t, dir).Get("tiingo", "token"); v != "theirs" {
		t.Errorf("the other process's key is %q", v)
	}
}

// Without a data folder keys come from the environment only, and nothing is written anywhere.
func TestNoDataFolder(t *testing.T) {
	k := fileOnly(t, "")
	if k.Set("fred", map[string]string{"key": "x"}) == nil {
		t.Error("Set has nowhere to write and says nothing")
	}
}

// A key kept in the file moves into the OS's store when it is set again and there is one, and leaves the file.
func TestAFileKeyMovesWhenSetAgain(t *testing.T) {
	dir := t.TempDir()
	fileOnly(t, dir).Set("fred", map[string]string{"key": "in-the-file"})
	f := withFake(t)
	k := open(t, dir)
	if v, _, _ := k.Get("fred", "key"); v != "in-the-file" {
		t.Fatalf("Get gives %q", v)
	}
	if err := k.Set("fred", map[string]string{"key": "in-the-store"}); err != nil {
		t.Fatal(err)
	}
	if len(f.values) != 1 {
		t.Errorf("the store has %v", f.values)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, File)); bytes.Contains(b, []byte("in-the")) {
		t.Errorf("the file still has a value: %s", b)
	}
	if v, _, _ := k.Get("fred", "key"); v != "in-the-store" {
		t.Errorf("Get gives %q", v)
	}
}

// Once the process is about to free the folder, nothing of it writes there, a Set that was waiting for the user
// included.
func TestNothingIsWrittenAfterClose(t *testing.T) {
	dir := t.TempDir()
	k := fileOnly(t, dir)
	if err := k.Set("fred", map[string]string{"key": "before"}); err != nil {
		t.Fatal(err)
	}
	k.Close()
	if k.Set("fred", map[string]string{"key": "after"}) == nil || k.Remove("fred") == nil {
		t.Error("no error")
	}
	if v, _, _ := k.Get("fred", "key"); v != "before" {
		t.Errorf("Get gives %q", v)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	k.Set("fred", map[string]string{"key": "after"})
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("the folder is there again")
	}

	// In the middle of a Set: what it had written last lists the item, so it can be removed at the next start.
	f := withFake(t)
	dir = t.TempDir()
	k = open(t, dir)
	asked, unlock := make(chan struct{}), make(chan struct{})
	f.set = func(string) error { close(asked); <-unlock; return nil }
	done := make(chan error, 1)
	go func() { done <- k.Set("fred", map[string]string{"key": "late"}) }()
	<-asked
	closed := make(chan struct{})
	go func() { k.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("Close waits for the user")
	}
	close(unlock)
	<-done
	if v, _, _ := open(t, dir).Get("fred", "key"); v != "late" {
		t.Errorf("the next start has %q", v)
	}
}
