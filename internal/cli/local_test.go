package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/instance"
	"tradecraft/internal/providers"
	"tradecraft/internal/store"
	"tradecraft/internal/version"
)

// coinbaseRT answers Coinbase's candles with a few daily bars and refuses every other host.
type coinbaseRT struct{ asked *atomic.Int32 }

func (rt coinbaseRT) RoundTrip(r *http.Request) (*http.Response, error) {
	body := []byte(`{"message":"not in this test"}`)
	code := 404
	if r.URL.Host == "api.exchange.coinbase.com" {
		rt.asked.Add(1)
		end := time.Now().Unix() / 86400 * 86400
		rows := [][6]float64{}
		for i := range 20 {
			rows = append(rows, [6]float64{float64(end - int64(i)*86400), 1, 2, 1.5, 1.6, 10})
		}
		body, _ = json.Marshal(rows)
		code = 200
	}
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
}

// onlineLocal is a Local on a fresh data folder with the providers asking a fake Coinbase.
func onlineLocal(t *testing.T) (*Local, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	oldRT, oldOffline, oldLimiter, oldDir := httpx.Client.Transport, httpx.Offline, providers.ActiveLimiter(), store.DataDir
	httpx.Client.Transport = coinbaseRT{&asked}
	httpx.Offline = false
	httpx.Shared = httpx.NewCache(400)
	t.Cleanup(func() {
		httpx.Client.Transport, httpx.Offline, store.DataDir = oldRT, oldOffline, oldDir
		providers.SetLimiter(oldLimiter)
		providers.SetStore(nil)
		httpx.Shared = httpx.NewCache(400)
	})
	paths := testPaths()
	paths.DataDir = t.TempDir()
	l := NewLocal(paths, version.Short())
	l.FindApp = func(context.Context, string) string { return "" }
	return l, &asked
}

func usageCount(t *testing.T, dir, source string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "usage.json"))
	if err != nil {
		return 0
	}
	var doc struct {
		Sources map[string]struct {
			Day      string `json:"day"`
			DayCount int    `json:"dayCount"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("usage.json: %v %s", err, b)
	}
	return doc.Sources[source].DayCount
}

func TestLocalUsesTheLimiter(t *testing.T) {
	l, asked := onlineLocal(t)
	ctx := context.Background()
	for _, limit := range []int{10, 11} { // two loads the cache doesn't join
		if _, err := l.Candles(ctx, "COINBASE:BTC-USD", "1D", limit); err != nil {
			t.Fatal(err)
		}
	}
	if asked.Load() != 2 {
		t.Fatalf("Coinbase asked %d times", asked.Load())
	}
	lim := providers.ActiveLimiter()
	if lim != l.limiter {
		t.Fatal("the local mode's limiter isn't the one requests wait on")
	}
	if n := lim.Usage().Count("coinbase", 24*time.Hour, time.Now()); n != 2 {
		t.Fatalf("the limiter counted %d Coinbase requests, want both commands' 2", n)
	}
}

func TestLocalWritesUsageUnderTheLock(t *testing.T) {
	l, _ := onlineLocal(t)
	os.WriteFile(filepath.Join(l.Paths.DataDir, "usage.json"),
		[]byte(`{"sources":{"coinbase":{"day":"`+time.Now().UTC().Format("2006-01-02")+`","dayCount":5,"month":"`+time.Now().UTC().Format("2006-01")+`","monthCount":5}}}`), 0o644)
	if _, err := l.Candles(context.Background(), "COINBASE:BTC-USD", "1D", 10); err != nil {
		t.Fatal(err)
	}
	if n := usageCount(t, l.Paths.DataDir, "coinbase"); n != 6 {
		t.Fatalf("usage.json counts %d Coinbase requests today, want the 5 before and this one", n)
	}
	// The lock is free again.
	w, err := instance.TryAcquire(l.Paths.DataDir)
	if err != nil {
		t.Fatalf("the lock wasn't released: %v", err)
	}
	w.Release()
}

func TestLocalSkipsTheWriteWhenAnAppHoldsTheLock(t *testing.T) {
	l, _ := onlineLocal(t)
	w, err := instance.Acquire(l.Paths.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := l.Candles(context.Background(), "COINBASE:BTC-USD", "1D", 10)
	if err != nil || len(raw) == 0 {
		t.Fatalf("the command didn't answer: %v", err)
	}
	if _, err := os.Stat(filepath.Join(l.Paths.DataDir, "usage.json")); !os.IsNotExist(err) {
		t.Fatalf("usage.json written while another process holds the lock: %v", err)
	}
	if skipped, err := l.withLock(func() error { t.Fatal("ran under a lock it didn't take"); return nil }); !skipped || err != nil {
		t.Fatalf("skipped %v, %v", skipped, err)
	}
	w.Release()
	// Once the lock is free, the next command writes what this process counted, its own count included.
	if _, err := l.Candles(context.Background(), "COINBASE:BTC-USD", "1D", 11); err != nil {
		t.Fatal(err)
	}
	if n := usageCount(t, l.Paths.DataDir, "coinbase"); n != 2 {
		t.Fatalf("usage.json counts %d, want 2", n)
	}
}

// barsKept is whether the data folder's bar store has Coinbase's daily bars of BTC-USD.
func barsKept(t *testing.T, dir string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, "cache", "bars", "coinbase", "BTC-USD", "1D"))
	return err == nil
}

func TestTheCLIKeepsBarsUnderTheLock(t *testing.T) {
	l, _ := onlineLocal(t)
	if _, err := l.Candles(context.Background(), "COINBASE:BTC-USD", "1D", 10); err != nil {
		t.Fatal(err)
	}
	if !barsKept(t, l.Paths.DataDir) {
		t.Fatal("the bars the command fetched weren't kept")
	}
	if w, err := instance.TryAcquire(l.Paths.DataDir); err != nil {
		t.Fatalf("the lock wasn't released: %v", err)
	} else {
		w.Release()
	}
}

func TestTheCLIKeepsBarsInMemoryWithoutTheLock(t *testing.T) {
	l, _ := onlineLocal(t)
	w, err := instance.Acquire(l.Paths.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Candles(context.Background(), "COINBASE:BTC-USD", "1D", 10); err != nil {
		t.Fatal(err)
	}
	// This test holds the lock as an app would, so the process "holds" it too: what counts is that the
	// command itself didn't write while another Writer had the folder.
	w.Release()
	if barsKept(t, l.Paths.DataDir) {
		t.Fatal("the command wrote the bar store while another process held the lock")
	}
	// The next command, with the lock free, keeps what this process fetched.
	if _, err := l.Candles(context.Background(), "COINBASE:BTC-USD", "1D", 11); err != nil {
		t.Fatal(err)
	}
	if !barsKept(t, l.Paths.DataDir) {
		t.Fatal("the bars held in memory weren't kept once the lock was free")
	}
}
