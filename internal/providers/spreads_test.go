package providers

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// spreadRig fakes Binance's bookTicker, counting the requests, and gives the cache a clock of its own.
// A ticker in refused is one Binance doesn't list: a request that names it is a 400, as Binance's -1121.
func spreadRig(t *testing.T, refused ...string) (requests *atomic.Int32, batched *atomic.Int32, clock *time.Time) {
	t.Helper()
	resetState()
	freshBinance(t)
	binanceKnownGood.Store(true) // one host is asked, not all three at once
	t.Cleanup(func() { binanceKnownGood.Store(false) })
	spreadMu.Lock()
	spreadCache, binanceUnlisted = map[string]*spreadEntry{}, map[string]time.Time{}
	spreadMu.Unlock()
	now := time.Unix(1_800_000_000, 0)
	spreadNow = func() time.Time { return now }
	t.Cleanup(func() { spreadNow = time.Now })
	requests, batched = &atomic.Int32{}, &atomic.Int32{}
	setHandler(func(r *http.Request) (*http.Response, error) {
		if !strings.Contains(r.URL.Path, "/ticker/bookTicker") {
			return status(r, 404, "not mocked"), nil
		}
		requests.Add(1)
		for _, bad := range refused {
			if strings.Contains(r.URL.RawQuery, bad) {
				return jsonResp(r, 400, map[string]any{"code": -1121, "msg": "Invalid symbol."}), nil
			}
		}
		if list := r.URL.Query().Get("symbols"); list != "" {
			batched.Add(1)
			var rows []map[string]string
			for _, s := range strings.Split(strings.Trim(list, "[]"), ",") {
				rows = append(rows, map[string]string{"symbol": strings.Trim(s, `"`), "bidPrice": "100.00", "askPrice": "100.01"})
			}
			return jsonResp(r, 200, rows), nil
		}
		time.Sleep(20 * time.Millisecond) // long enough for the others to come while it is on the way
		return jsonResp(r, 200, map[string]string{"symbol": r.URL.Query().Get("symbol"), "bidPrice": "100.00", "askPrice": "100.01"}), nil
	})
	return requests, batched, &now
}

// Many asking for one symbol at once make one request, and its answer is given again for 2 s.
func TestASpreadIsSharedAndKept(t *testing.T) {
	requests, _, clock := spreadRig(t)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if sp, err := GetSpreadShared(context.Background(), "BINANCE:BTCUSDT"); err != nil || sp.Bid != 100 || sp.Ask != 100.01 {
				t.Errorf("the spread is %+v, %v", sp, err)
			}
		})
	}
	wg.Wait()
	if n := requests.Load(); n != 1 {
		t.Fatalf("ten at once made %d requests", n)
	}
	*clock = clock.Add(time.Second)
	GetSpreadShared(context.Background(), "BINANCE:BTCUSDT")
	if n := requests.Load(); n != 1 {
		t.Errorf("a second later it asked again (%d requests)", n)
	}
	*clock = clock.Add(2 * time.Second)
	GetSpreadShared(context.Background(), "BINANCE:BTCUSDT")
	if n := requests.Load(); n != 2 {
		t.Errorf("3 s later it didn't ask again (%d requests)", n)
	}
}

// Binance's spot symbols asked for together are one bookTicker request, and the answers are the cache's.
func TestBinanceSymbolsGoAsOneRequest(t *testing.T) {
	requests, batched, _ := spreadRig(t)
	syms := []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "BINANCE:SOLUSDT"}
	got := GetSpreads(context.Background(), syms)
	for _, s := range syms {
		if a := got[s]; a.Err != "" || a.Bid != 100 || a.Ask != 100.01 || a.Source != "Binance" {
			t.Errorf("%s: %+v", s, a)
		}
	}
	if requests.Load() != 1 || batched.Load() != 1 {
		t.Fatalf("three symbols made %d requests, %d of them batched", requests.Load(), batched.Load())
	}
	GetSpreads(context.Background(), syms)
	if _, err := GetSpreadShared(context.Background(), "BINANCE:ETHUSDT"); err != nil || requests.Load() != 1 {
		t.Errorf("fresh answers were asked for again: %d requests, %v", requests.Load(), err)
	}
}

// One symbol in two spellings is one key: both are answered from one request, at once, where the second
// spelling used to wait for good on the claim the first had made in the same call (re-review, should-fix).
func TestTwoSpellingsOfASymbolAreOneRequest(t *testing.T) {
	requests, _, _ := spreadRig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	got := GetSpreads(ctx, []string{"BINANCE:BTCUSDT", "binance:btcusdt", " BINANCE:BTCUSDT "})
	if took := time.Since(start); took > time.Second {
		t.Fatalf("the answer took %v", took)
	}
	for _, s := range []string{"BINANCE:BTCUSDT", "binance:btcusdt", " BINANCE:BTCUSDT "} {
		if a := got[s]; a.Err != "" || a.Bid != 100 || a.Ask != 100.01 {
			t.Errorf("%q: %+v", s, a)
		}
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("two spellings made %d requests", n)
	}
}

// A ticker Binance refused fails the batch it is in once; after that it is asked alone and the rest go as
// one request again, until binanceUnlistedFor has passed.
func TestATickerBinanceRefusedLeavesTheBatches(t *testing.T) {
	requests, batched, clock := spreadRig(t, "NOPEUSDT")
	syms := []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "BINANCE:NOPEUSDT"}
	got := GetSpreads(context.Background(), syms)
	if got["BINANCE:BTCUSDT"].Err != "" || got["BINANCE:ETHUSDT"].Err != "" || got["BINANCE:NOPEUSDT"].Err == "" {
		t.Fatalf("the answers are %+v", got)
	}
	if n := requests.Load(); n != 4 {
		t.Fatalf("the failed batch and its three singles made %d requests", n)
	}
	*clock = clock.Add(3 * time.Second)
	requests.Store(0)
	batched.Store(0)
	got = GetSpreads(context.Background(), syms)
	if got["BINANCE:BTCUSDT"].Err != "" || got["BINANCE:NOPEUSDT"].Err == "" {
		t.Fatalf("the second answers are %+v", got)
	}
	if requests.Load() != 2 || batched.Load() != 1 {
		t.Errorf("the next poll made %d requests, %d batched; want the batch and NOPEUSDT alone", requests.Load(), batched.Load())
	}
	*clock = clock.Add(binanceUnlistedFor)
	requests.Store(0)
	GetSpreads(context.Background(), syms)
	if n := requests.Load(); n != 4 {
		t.Errorf("after %v NOPEUSDT wasn't tried in the batch again (%d requests)", binanceUnlistedFor, n)
	}
}
