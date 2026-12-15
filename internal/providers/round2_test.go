package providers

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Health lists every host of Binance's that rests, not only the last, and calls neither Binance nor
// Binance.US failing for it: the status dot turns amber for a source whose charts failed.
func TestHealthListsEveryRestingHost(t *testing.T) {
	resetState()
	defer resetState()
	healthMu.Lock()
	saved := health
	health = map[string]HealthEntry{"binance": {OK: true, At: isoNow()}}
	healthMu.Unlock()
	defer func() {
		healthMu.Lock()
		health = saved
		healthMu.Unlock()
	}()
	until := time.Now().Add(time.Minute)
	restFor("binance", "api.binance.com", until, "banned", 418)
	restFor("binance", "data-api.binance.vision", until, "slow down", 429)
	restFor("binance-us", "", until, "banned", 418)
	b, _ := json.Marshal(Health())
	var h map[string]struct {
		OK           bool   `json:"ok"`
		Resting      string `json:"resting"`
		RestingHosts []struct {
			Host  string `json:"host"`
			Until string `json:"until"`
			Why   string `json:"why"`
		} `json:"restingHosts"`
	}
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	bin := h["binance"]
	if !bin.OK || len(bin.RestingHosts) != 2 || bin.RestingHosts[0].Host != "api.binance.com" || bin.RestingHosts[0].Why != "banned" ||
		bin.RestingHosts[1].Host != "data-api.binance.vision" || bin.RestingHosts[1].Until != isoTime(until) {
		t.Errorf("binance in health: %s", b)
	}
	if us := h["binance-us"]; !us.OK || us.Resting == "" {
		t.Errorf("binance-us rests without having failed a chart, and health says %+v", us)
	}
}

// slowDisk has syncFile wait until the returned func is called, and says on the channel that it was reached.
func slowDisk(t *testing.T) (reached chan struct{}, release func()) {
	t.Helper()
	reached, gate := make(chan struct{}, 4), make(chan struct{})
	old := syncFile
	syncFile = func(*os.File) error { reached <- struct{}{}; <-gate; return nil }
	t.Cleanup(func() { syncFile = old })
	return reached, func() { close(gate) }
}

// A slow disk holds up the write, not the requests that count meanwhile; Close waits for the write, so that
// the folder isn't freed under it, and saves what was counted since.
func TestASlowDiskDoesntHoldTheCounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.json")
	u, err := OpenUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	reached, release := slowDisk(t)
	first := make(chan error, 1)
	go func() { first <- u.Add("coinbase", 1) }()
	<-reached
	counted := make(chan int, 1)
	go func() {
		u.Add("coinbase", 1)
		counted <- u.Count("coinbase", 24*time.Hour, time.Now())
	}()
	select {
	case n := <-counted:
		if n != 2 {
			t.Errorf("counted %d, want 2", n)
		}
	case <-time.After(2 * time.Second):
		release()
		t.Fatal("a count waited for the disk")
	}
	closed := make(chan error, 1)
	go func() { closed <- u.Close() }()
	select {
	case <-closed:
		t.Error("Close returned during a write")
	case <-time.After(50 * time.Millisecond):
	}
	release()
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	again, err := OpenUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := again.Count("coinbase", 24*time.Hour, time.Now()); n != 2 {
		t.Fatalf("the file counts %d, want 2", n)
	}
}

// A write that failed is tried again with everything it had to save, the CLI's counts too.
func TestAFailedWriteKeepsItsCounts(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		dir := filepath.Join(t.TempDir(), "data")
		path := filepath.Join(dir, "usage.json")
		u, err := OpenUsage(path) // the folder isn't there yet: the write fails
		if err != nil {
			t.Fatal(err)
		}
		u.SetReadOnly(readOnly)
		u.Add("coinbase", 3)
		if err := u.Flush(); err == nil {
			t.Fatal("no error without a folder")
		}
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := u.Flush(); err != nil {
			t.Fatal(err)
		}
		again, _ := OpenUsage(path)
		if n := again.Count("coinbase", 24*time.Hour, time.Now()); n != 3 {
			t.Errorf("read-only %v: the file counts %d, want 3", readOnly, n)
		}
	}
}

// Every caller of a shared fetch carries its box, since any of them may be the one that reaches the cache
// first and fetches; the box lasts until the last of them is done.
func TestAnyCallerOfASharedFetchCarriesItsPriority(t *testing.T) {
	ctx := context.Background()
	_, doneChart := sharePriority(ctx, "shared-test")
	alert, doneAlert := sharePriority(WithPriority(ctx, PriorityAlerts), "shared-test")
	if p := PriorityOf(alert); p != PriorityChart {
		t.Errorf("the alert's fetch, which a chart waits for, has priority %d", p)
	}
	doneAlert()
	doneChart()
	backfill, doneBackfill := sharePriority(WithPriority(ctx, PriorityBackfill), "shared-test")
	screener, doneScreener := sharePriority(WithPriority(ctx, PriorityScreener), "shared-test")
	doneBackfill()
	_, doneLate := sharePriority(ctx, "shared-test") // a chart joins after the first caller left
	if p := PriorityOf(screener); p != PriorityChart {
		t.Errorf("the fetch still running has priority %d after a chart joined", p)
	}
	_ = backfill
	doneScreener()
	doneLate()
	boxMu.Lock()
	defer boxMu.Unlock()
	if _, ok := boxes["shared-test"]; ok {
		t.Error("the box outlived its callers")
	}
}

// A crash between a write and its rename leaves a temporary file, which the process that holds the folder's
// lock removes; one that only reads the counts leaves it, since it may be another process's write.
func TestStaleWritesAreSwept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "usage.json")
	stale := path + ".tmp-999-1"
	for _, f := range []string{stale, path + ".bad-20261215-000000", filepath.Join(dir, "state.json.tmp-1")} {
		if err := os.WriteFile(f, []byte("half"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	u, err := OpenUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err != nil {
		t.Fatalf("opening the counts removed another process's write: %v", err)
	}
	u.Sweep()
	var left []string
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		left = append(left, e.Name())
	}
	if got := strings.Join(left, " "); got != "state.json.tmp-1 usage.json.bad-20261215-000000" {
		t.Fatalf("left %q", got)
	}
}
