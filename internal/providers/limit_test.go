package providers

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// fakeClock is a clock a test moves by hand. After's channel fires when Advance passes its time.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []fakeTimer
	asked  []time.Duration
}

type fakeTimer struct {
	at time.Time
	ch chan time.Time
}

// newFakeClock starts at now, since a rest is over at the real time it ends.
func newFakeClock() *fakeClock { return &fakeClock{now: time.Now().Truncate(time.Second)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) At(at time.Time) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = append(c.asked, at.Sub(c.now))
	ch := make(chan time.Time, 1)
	if !at.After(c.now) {
		ch <- c.now
		return ch
	}
	c.timers = append(c.timers, fakeTimer{at, ch})
	return ch
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	kept := c.timers[:0]
	for _, t := range c.timers {
		if !t.at.After(c.now) {
			t.ch <- c.now
			continue
		}
		kept = append(kept, t)
	}
	c.timers = kept
}

func (c *fakeClock) lastAsked() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.asked) == 0 {
		return 0
	}
	return c.asked[len(c.asked)-1]
}

// limited is a provider with the limits given, registered for one test.
type limited struct {
	id     string
	limits []Limit
}

func (p limited) ID() string { return p.id }
func (p limited) Declare(Plan) Declaration {
	return Declaration{Name: strings.ToUpper(p.id[:1]) + p.id[1:], Serves: []Capability{{Class: USStock, Kind: Bars}}, Limits: p.limits}
}
func (limited) Fields() []KeyField              { return nil }
func (limited) Probe(ctx context.Context) error { return nil }

func registerLimited(t *testing.T, id string, limits ...Limit) {
	t.Helper()
	Register(limited{id, limits})
	t.Cleanup(func() { unregister(id) })
}

// eventually waits up to a second for cond, which another goroutine makes true.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("%s didn't happen", what)
}

func TestABucketSpacesRequests(t *testing.T) {
	c := newFakeClock()
	l := newLimiter(nil, c)
	ctx := context.Background()
	for i := range 8 {
		if err := l.Wait(ctx, "coinbase", 1); err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
	}
	done := make(chan error, 1)
	go func() { done <- l.Wait(ctx, "coinbase", 1) }()
	eventually(t, "the ninth waiting", func() bool { return l.queued("coinbase") == 1 && c.lastAsked() > 0 })
	select {
	case err := <-done:
		t.Fatalf("the ninth went at once: %v", err)
	default:
	}
	if d := c.lastAsked(); d < 124*time.Millisecond || d > 126*time.Millisecond {
		t.Fatalf("the ninth waits %s, want 125ms", d)
	}
	c.Advance(125 * time.Millisecond)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestBinanceCountsWeight(t *testing.T) {
	l := newLimiter(nil, newFakeClock())
	if err := l.Wait(context.Background(), "binance", 20); err != nil {
		t.Fatal(err)
	}
	if got := l.available("binance"); got != 4980 {
		t.Fatalf("%v weight left, want 4980", got)
	}
	l.Observe("binance", http.Header{"X-Mbx-Used-Weight-1m": {"3000"}}, 200)
	if got := l.available("binance"); got != 2000 {
		t.Fatalf("after the header said 3000 used: %v left, want 2000", got)
	}
}

func TestAChartNeverWaitsBehindBackfill(t *testing.T) {
	registerLimited(t, "onetoken", Limit{Per: time.Minute, N: 2})
	l := newLimiter(nil, newFakeClock())
	ctx := context.Background()
	if err := l.Wait(ctx, "onetoken", 1); err != nil {
		t.Fatal(err)
	}
	// One token left: a backfill asking first doesn't take it.
	if err := l.Wait(WithPriority(ctx, PriorityBackfill), "onetoken", 1); !errors.Is(err, ErrBusy) {
		t.Fatalf("backfill: %v, want ErrBusy", err)
	}
	if err := l.Wait(WithPriority(ctx, PriorityChart), "onetoken", 1); err != nil {
		t.Fatalf("chart: %v", err)
	}

	// Tiingo's day nearly spent: backfill stops, the chart goes.
	registerLimited(t, "nearlyspent", Limit{Per: 24 * time.Hour, N: 10, Budget: true})
	u := memUsage()
	l = newLimiter(u, newFakeClock())
	u.addAt("nearlyspent", 9, 0, l.clock.Now())
	if err := l.Wait(WithPriority(ctx, PriorityBackfill), "nearlyspent", 1); !errors.Is(err, ErrBusy) {
		t.Fatalf("backfill on a nearly spent day: %v", err)
	}
	if err := l.Wait(ctx, "nearlyspent", 1); err != nil {
		t.Fatalf("chart on a nearly spent day: %v", err)
	}
}

func TestPrioritiesQueueInOrder(t *testing.T) {
	registerLimited(t, "queue", Limit{Per: time.Second, N: 1})
	c := newFakeClock()
	l := newLimiter(nil, c)
	ctx := context.Background()
	if err := l.Wait(ctx, "queue", 1); err != nil {
		t.Fatal(err)
	}
	order := make(chan Priority, 3)
	for i, p := range []Priority{PriorityAlerts, PriorityWatchlist, PriorityLive} {
		go func() {
			if err := l.Wait(WithPriority(ctx, p), "queue", 1); err != nil {
				t.Error(err)
			}
			order <- p
		}()
		eventually(t, "a waiter queueing", func() bool { return l.queued("queue") == i+1 })
	}
	var got []Priority
	for range 3 {
		c.Advance(time.Second)
		select {
		case p := <-order:
			got = append(got, p)
		case <-time.After(2 * time.Second):
			t.Fatalf("nobody went; so far %v", got)
		}
	}
	if want := []Priority{PriorityLive, PriorityWatchlist, PriorityAlerts}; !slices.Equal(got, want) {
		t.Fatalf("went in order %v, want %v", got, want)
	}
}

func restOfSource(id string) (Rest, bool) {
	for _, r := range Resting() {
		if r.Source == id {
			return r, true
		}
	}
	return Rest{}, false
}

func TestRetryAfterRestsTheSource(t *testing.T) {
	resetState()
	l := newLimiter(nil, newFakeClock())
	now := l.clock.Now()
	l.Observe("coinbase", http.Header{"Retry-After": {"30"}}, 429)
	r, ok := restOfSource("coinbase")
	if !ok || !r.Until.Equal(now.Add(30*time.Second)) || r.Why == "" {
		t.Fatalf("resting %+v %v", r, ok)
	}
	if err := l.Wait(context.Background(), "coinbase", 1); err == nil || httpx.StatusOf(err) != 429 {
		t.Fatalf("a resting source was asked: %v", err)
	}
	resetState()

	// Through a chart: Binance blocked, Coinbase rate limiting with Retry-After, so Kraken serves; the next
	// chart doesn't ask Coinbase again.
	coinbaseAsked := 0
	var mu sync.Mutex
	setHandler(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host {
		case "api.exchange.coinbase.com":
			mu.Lock()
			coinbaseAsked++
			mu.Unlock()
			res := status(r, 429, "slow down")
			res.Header.Set("Retry-After", "30")
			return res, nil
		case "api.kraken.com":
			rows := [][]any{}
			for i := range 20 {
				rows = append(rows, []any{1700000000 + i*86400, "1", "2", "0.5", "1.5", "1.2", "10", 5})
			}
			return jsonResp(r, 200, map[string]any{"error": []string{}, "result": map[string]any{"XXBTZUSD": rows, "last": 1}}), nil
		}
		return status(r, 451, "blocked"), nil
	})
	for i := range 2 {
		httpx.Shared = httpx.NewCache(400)
		ch, err := GetCandles(context.Background(), "BINANCE:BTCUSDT", "1D", 10)
		if err != nil || ch.Provider != "Kraken" {
			t.Fatalf("load %d: %q %v", i+1, ch.Provider, err)
		}
	}
	if coinbaseAsked != 1 {
		t.Fatalf("Coinbase asked %d times, want once before it rested", coinbaseAsked)
	}
	if _, ok := restOfSource("coinbase"); !ok {
		t.Fatal("Coinbase isn't listed as resting")
	}
	resetState()
}

func TestA418RestsBinance(t *testing.T) {
	resetState()
	defer resetState()
	l := newLimiter(nil, newFakeClock())
	now := l.clock.Now()
	l.Observe("binance", http.Header{"Retry-After": {"300"}}, 418)
	if r, ok := restOfSource("binance"); !ok || !r.Until.Equal(now.Add(5*time.Minute)) {
		t.Fatalf("resting %+v %v", r, ok)
	}
	resetState()
	l.Observe("binance", http.Header{}, 418)
	if r, ok := restOfSource("binance"); !ok || !r.Until.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("a 418 without Retry-After: resting %+v %v", r, ok)
	}
}

func TestYahooRestsTenMinutes(t *testing.T) {
	resetState()
	defer resetState()
	before := time.Now()
	yahooFailed(httpx.Upstream(429, "query1.finance.yahoo.com returned HTTP 429"))
	r, ok := restOfSource("yahoo")
	if !ok || r.Until.Before(before.Add(10*time.Minute-time.Second)) || r.Until.After(time.Now().Add(10*time.Minute+time.Second)) {
		t.Fatalf("resting %+v %v", r, ok)
	}
	if YahooAvailable() {
		t.Fatal("Yahoo still available")
	}
	yahooDownUntil.Store(0) // what resetState does
	if _, ok := restOfSource("yahoo"); ok {
		t.Fatal("Yahoo still resting")
	}
}

func TestBudgetsRefuseOverTheDay(t *testing.T) {
	registerLimited(t, "dailybudget", Limit{Per: 24 * time.Hour, N: 1000, Budget: true})
	u := memUsage()
	l := newLimiter(u, newFakeClock())
	u.addAt("dailybudget", 999, 0, l.clock.Now())
	if err := l.Wait(context.Background(), "dailybudget", 1); err != nil {
		t.Fatalf("the 1,000th: %v", err)
	}
	err := l.Wait(context.Background(), "dailybudget", 1)
	if err == nil || !strings.Contains(err.Error(), "00:00 UTC") || !strings.Contains(err.Error(), "1,000") {
		t.Fatalf("the 1,001st: %v", err)
	}
	if got := u.Count("dailybudget", 24*time.Hour, l.clock.Now()); got != 1000 {
		t.Fatalf("counted %d", got)
	}
}

func TestByteBudgetsCountBodies(t *testing.T) {
	registerLimited(t, "bytebudget", Limit{Per: 30 * 24 * time.Hour, N: 1000, Budget: true, Bytes: true})
	u := memUsage()
	l := newLimiter(u, newFakeClock())
	ctx := context.Background()
	for range 2 {
		if err := l.Wait(ctx, "bytebudget", 1); err != nil {
			t.Fatal(err)
		}
		l.Received("bytebudget", 600)
	}
	if err := l.Wait(ctx, "bytebudget", 1); err == nil {
		t.Fatal("1,200 bytes of 1,000 a month, and asked again")
	}
}

// The limiter is on every request httpx sends for a declared source, whether the source is on the context
// or only its host says it.
func TestRequestsWaitOnTheirSource(t *testing.T) {
	resetState()
	registerLimited(t, "hooked", Limit{Per: time.Hour, N: 1})
	old := ActiveLimiter()
	l := newLimiter(nil, newFakeClock())
	SetLimiter(l)
	defer SetLimiter(old)
	setHandler(func(r *http.Request) (*http.Response, error) { return jsonResp(r, 200, []any{}), nil })
	ctx := WithSource(context.Background(), "hooked")
	var v []any
	if err := getJSON(ctx, "https://hooked.example/a", nil, &v); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if err := getJSON(ctx, "https://hooked.example/b", nil, &v); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the second request in the hour: %v", err)
	}
	if n := len(callList()); n != 1 {
		t.Fatalf("%d requests reached the network", n)
	}
	// Coinbase's host is its source without a context.
	before := l.available("coinbase")
	getJSON(context.Background(), "https://api.exchange.coinbase.com/products", nil, &v)
	if l.available("coinbase") != before-1 {
		t.Fatalf("Coinbase's host didn't count: %v then %v", before, l.available("coinbase"))
	}
}

var _ = series.Live
