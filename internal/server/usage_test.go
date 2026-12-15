package server_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/instance"
	"tradecraft/internal/providers"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// A server that wasn't given the counts' file leaves the data folder alone: only the programs, which hold the
// folder's lock and stop the server, open it. Binance's hosts are asked all at once at first, so some answers
// come after the chart's, when a test is already removing its folder.
func TestAServerWithoutUsageWritesNoCounts(t *testing.T) {
	_, do := testServer(t)
	online(t, binanceRows{{"1", "2", "0.5", "1.5", "10"}})
	httpx.Shared.Forget("candles:BINANCE:ODDCUSDT:1D:100") // kept from a run before, with -count
	if st, b := do("GET", "/api/candles?symbol=BINANCE:ODDCUSDT&tf=1D&limit=100", ""); st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	if n := providers.ActiveLimiter().Usage().Count("binance", 24*time.Hour, time.Now()); n == 0 {
		t.Fatal("the request wasn't counted in memory either")
	}
	if files, _ := filepath.Glob(filepath.Join(store.DataDir, "usage.json*")); len(files) > 0 {
		t.Fatalf("wrote %q", files)
	}
}

// The programs open the counts under the folder's lock, which removes a write that a crash left unfinished,
// and Stop closes them: what a straggling request counts after it isn't written.
func TestStopClosesTheCounts(t *testing.T) {
	testServer(t) // a fresh data folder
	w, err := instance.Acquire(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(store.DataDir, "usage.json")
	stale := file + ".tmp-999-1"
	if err := os.WriteFile(stale, []byte("half"), 0o644); err != nil {
		t.Fatal(err)
	}
	u := server.OpenUsage()
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the unfinished write is still there: %v", err)
	}
	s := server.New(server.Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}, Usage: u})
	if providers.ActiveLimiter().Usage() != u {
		t.Fatal("the limiter doesn't count in the file's counts")
	}
	u.Add("coinbase", 1)
	if err := s.Stop(&http.Server{Handler: s}, w); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatalf("Stop didn't save the counts: %v", err)
	}
	u.Add("coinbase", 1)
	if err := u.Flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("written after Stop: %v", err)
	}
}
