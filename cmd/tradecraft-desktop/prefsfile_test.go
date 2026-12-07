package main

import (
	"os"
	"path/filepath"
	"testing"

	"tradecraft/internal/desktop/shell"
)

var _ shell.PrefsStore = prefsFile{}

func TestPrefsFile(t *testing.T) {
	dir := t.TempDir()
	f := prefsFile{dir: dir}
	b, err := f.Load()
	if b != nil || err != nil {
		t.Fatalf("no file: %q, %v", b, err)
	}
	for _, s := range []string{`{"window":{"w":1100}}`, `{}`} {
		if err := f.Save([]byte(s)); err != nil {
			t.Fatal(err)
		}
		if b, err := f.Load(); string(b) != s || err != nil {
			t.Fatalf("read %q, %v after saving %q", b, err, s)
		}
	}
	names, _ := os.ReadDir(dir)
	if len(names) != 1 || names[0].Name() != "desktop.json" {
		t.Errorf("the folder has %v", names)
	}
	// A folder that isn't there is an error, and leaves nothing behind.
	gone := prefsFile{dir: filepath.Join(dir, "gone")}
	if err := gone.Save([]byte(`{}`)); err == nil {
		t.Error("no error saving into a folder that doesn't exist")
	}
	if _, err := os.Stat(gone.dir); !os.IsNotExist(err) {
		t.Errorf("the folder exists: %v", err)
	}
}
