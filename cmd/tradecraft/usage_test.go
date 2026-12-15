package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The program counts the sources' requests in usage.json: it opens the file once it holds the folder, which
// shows in an unfinished write being swept.
func TestTheProgramOpensTheCounts(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, "usage.json.tmp-999-1")
	if err := os.WriteFile(stale, []byte("half"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd, port := start(t, dir)
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the counts weren't opened: %v", err)
	}
	stop(t, cmd, port)
	if err := cmd.Wait(); err != nil {
		t.Error(err)
	}
}
