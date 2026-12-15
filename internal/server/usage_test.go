package server_test

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// The server starts under the data folder's lock, so a usage.json write that a crash left unfinished is
// nobody's any more, and it goes.
func TestTheServerSweepsUnfinishedCounts(t *testing.T) {
	testServer(t) // a fresh data folder
	stale := filepath.Join(store.DataDir, "usage.json.tmp-999-1")
	if err := os.WriteFile(stale, []byte("half"), 0o644); err != nil {
		t.Fatal(err)
	}
	server.New(server.Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}})
	alerts.Default().Stop()
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
}
