package alerts_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/hub"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// feed stands in for the hub: the test hands each subscriber its updates, on the test's goroutine.
type feed struct {
	mu   sync.Mutex
	subs map[string][]*fsub // by symbol|tf
	prio []providers.Priority
}

type fsub struct {
	sub hub.Sub
	fn  func(hub.Update)
	off bool
}

func newFeed() *feed { return &feed{subs: map[string][]*fsub{}} }

func (f *feed) Subscribe(s hub.Sub, p providers.Priority, fn func(hub.Update)) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	x := &fsub{sub: s, fn: fn}
	k := s.Symbol + "|" + s.TF
	f.subs[k] = append(f.subs[k], x)
	f.prio = append(f.prio, p)
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		x.off = true
	}
}

// live is the symbol|tf keys with a subscription that is on, sorted.
func (f *feed) live() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for k, list := range f.subs {
		for _, x := range list {
			if !x.off {
				out = append(out, k)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// send hands u to every subscriber of symbol and tf that is on, and returns when they are done.
func (f *feed) send(symbol, tf string, u hub.Update) {
	f.mu.Lock()
	var fns []func(hub.Update)
	for _, x := range f.subs[symbol+"|"+tf] {
		if !x.off {
			fns = append(fns, x.fn)
		}
	}
	f.mu.Unlock()
	u.Sub = hub.Sub{Symbol: symbol, TF: tf}
	for _, fn := range fns {
		fn(u)
	}
}

// bars is a source whose bars the test sets, by symbol; one that isn't set has flat.
type bars struct {
	mu    sync.Mutex
	by    map[string][]series.Candle
	flat  []series.Candle
	calls map[string]int
}

func newBars(flat []series.Candle) *bars {
	return &bars{by: map[string][]series.Candle{}, flat: flat, calls: map[string]int{}}
}

func (b *bars) set(symbol string, c []series.Candle) {
	b.mu.Lock()
	b.by[symbol] = c
	b.mu.Unlock()
}

func (b *bars) count(symbol string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.calls[symbol]
}

func (b *bars) candles(_ context.Context, symbol, tf string, limit int) ([]series.Candle, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls[symbol]++
	c, ok := b.by[symbol]
	if !ok {
		c = b.flat
	}
	return slices.Clone(c[max(0, len(c)-limit):]), nil
}

const hour = int64(3600)

// hourly is n hourly bars at close, the last one opening at end.
func hourly(n int, end int64, close float64) []series.Candle {
	out := make([]series.Candle, n)
	for i := range out {
		out[i] = series.Candle{Time: end - int64(n-1-i)*hour, Open: close, High: close, Low: close, Close: close, Volume: 1}
	}
	return out
}

func bar(t int64, c float64) series.Candle {
	return series.Candle{Time: t, Open: c, High: c, Low: c, Close: c, Volume: 1}
}

// streamed is a manager in a fresh data folder on f and src, at a clock that the test sets.
func streamed(t *testing.T, f *feed, src *bars, now *atomic.Int64) *alerts.Manager {
	t.Helper()
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	return onFeed(t, f, src, now)
}

// onFeed is a manager on the data folder there is, loaded and on f.
func onFeed(t *testing.T, f *feed, src *bars, now *atomic.Int64) *alerts.Manager {
	t.Helper()
	m := alerts.New()
	m.Candles = src.candles
	m.Now = func() time.Time { return time.Unix(now.Load(), 0) }
	m.Load()
	m.UseFeed(f)
	t.Cleanup(m.Stop)
	return m
}

func clock(at int64) *atomic.Int64 {
	var n atomic.Int64
	n.Store(at)
	return &n
}

const end = int64(1_800_000_000) // an hour's start: the forming bar opens here

func TestAnUpdateChecksItsSymbol(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 99_000))
	m := streamed(t, f, src, clock(end+60))
	a := add(t, m, `{"symbol":"BTCUSDT","tf":"1h","left":"close","op":"crossesAbove","right":100000}`)
	alerts.WaitOpen(m)
	if got := f.live(); strings.Join(got, ",") != "BTCUSDT|1h" {
		t.Fatalf("subscribed %v", got)
	}
	if n := len(firedFor(m, a)); n != 0 {
		t.Fatalf("fired %d before the price crossed", n)
	}
	f.send("BTCUSDT", "1h", hub.Update{Bars: []series.Candle{bar(end, 100_500)}})
	fired := firedFor(m, a)
	if len(fired) != 1 {
		t.Fatalf("fired %d times on the update that crossed", len(fired))
	}
	if v, _ := fired[0].Get("barTime"); v != float64(end) {
		t.Errorf("barTime %v", v)
	}
	if p, _ := f.prioOf(0); p != providers.PriorityAlerts {
		t.Errorf("subscribed at priority %v", p)
	}
}

func (f *feed) prioOf(i int) (providers.Priority, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if i >= len(f.prio) {
		return 0, false
	}
	return f.prio[i], true
}

func TestAnUpdateChecksOnlyItsSymbol(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 10))
	m := streamed(t, f, src, clock(end+60))
	for i := range 500 {
		add(t, m, fmt.Sprintf(`{"symbol":"S%d","tf":"1h","left":"close","op":"crossesAbove","right":100,"trigger":"oncePerBar"}`, i))
	}
	alerts.WaitOpen(m)
	if n := len(f.live()); n != 500 {
		t.Fatalf("%d subscriptions", n)
	}
	before := alerts.Judged(m)
	f.send("S7", "1h", hub.Update{Bars: []series.Candle{bar(end, 11)}})
	if n := alerts.Judged(m) - before; n != 1 {
		t.Errorf("one update checked %d alerts", n)
	}
}

func TestPausingUnsubscribes(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 10))
	m := streamed(t, f, src, clock(end+60))
	a := add(t, m, `{"symbol":"X","tf":"1h","left":"close","op":">","right":100,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	if len(f.live()) != 1 {
		t.Fatal("not subscribed")
	}
	if _, err := m.Update(id(a), obj(t, `{"active":false}`)); err != nil {
		t.Fatal(err)
	}
	alerts.WaitOpen(m)
	if got := f.live(); len(got) != 0 {
		t.Errorf("a paused alert keeps %v", got)
	}
	if _, err := m.Update(id(a), obj(t, `{"active":true}`)); err != nil {
		t.Fatal(err)
	}
	alerts.WaitOpen(m)
	if got := f.live(); len(got) != 1 {
		t.Errorf("restarted: %v", got)
	}
	m.Remove(id(a))
	alerts.WaitOpen(m)
	if got := f.live(); len(got) != 0 {
		t.Errorf("removed: %v", got)
	}
}

func TestAWatchlistEditMovesTheSubscriptions(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 10))
	m := streamed(t, f, src, clock(end+60))
	st, err := state.Open(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m.UseState(st)
	saveLists(t, st, `{"L":["A","B"]}`)
	a := add(t, m, `{"watchlist":"L","tf":"1h","left":"close","op":">","right":1,"trigger":"once"}`)
	alerts.WaitOpen(m)
	if got := strings.Join(f.live(), ","); got != "A|1h,B|1h" {
		t.Fatalf("subscribed %s", got)
	}
	saveLists(t, st, `{"L":["A","C"]}`)
	alerts.WaitOpen(m)
	if got := strings.Join(f.live(), ","); got != "A|1h,C|1h" {
		t.Errorf("after the edit: %s", got)
	}
	f.send("A", "1h", hub.Update{Bars: []series.Candle{bar(end, 12)}})
	f.send("C", "1h", hub.Update{Bars: []series.Candle{bar(end, 12)}})
	var syms []string
	for _, e := range firedFor(m, a) {
		s, _ := e.Get("symbol")
		syms = append(syms, s.(string))
	}
	sort.Strings(syms)
	if strings.Join(syms, ",") != "A,B,C" {
		t.Errorf("Only once fired for %v: once per symbol, B before it left the list", syms)
	}
}

func TestAWatchlistAlertSkipsSections(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 10))
	m := streamed(t, f, src, clock(end+60))
	st, err := state.Open(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m.UseState(st)
	saveLists(t, st, `{"L":["###TECH","A","###CRYPTO","B"]}`)
	add(t, m, `{"watchlist":"L","tf":"1h","left":"close","op":">","right":1,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	if got := strings.Join(f.live(), ","); got != "A|1h,B|1h" {
		t.Errorf("subscribed %s", got)
	}
	if n := src.count("###TECH") + src.count("###CRYPTO"); n != 0 {
		t.Errorf("a section was fetched %d times", n)
	}
}

func TestAGapIsCheckedOnce(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	now := clock(end + 60)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1h","left":"close","op":"crossesAbove","right":100,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	// Five hours pass unseen; the price crossed in the second of them and stayed above.
	later := append(hourly(400, end, 90), bar(end+hour, 95), bar(end+2*hour, 110), bar(end+3*hour, 111), bar(end+4*hour, 112), bar(end+5*hour, 113))
	src.set("X", later[5:])
	now.Store(end + 5*hour + 60)
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+5*hour, 113)}, Gap: true})
	fired := firedFor(m, a)
	if len(fired) != 1 {
		t.Fatalf("fired %d times for one crossing in the gap", len(fired))
	}
	if v, _ := fired[0].Get("barTime"); v != float64(end+2*hour) {
		t.Errorf("fired on %v, not on the bar that crossed (%d)", v, end+2*hour)
	}
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+5*hour, 114)}})
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+6*hour, 115)}})
	if n := len(firedFor(m, a)); n != 1 {
		t.Errorf("the next updates fired it again: %d", n)
	}
}

// read is a file of the data folder as JSON.
func read(t *testing.T, name string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(store.Path(name))
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAFireIsSavedBeforeItsWebhook(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	m := streamed(t, f, src, clock(end+60))
	var seen []map[string]any
	var logged []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, logged = read(t, "alerts"), read(t, "alert-log")
	}))
	t.Cleanup(srv.Close)
	add(t, m, `{"symbol":"X","tf":"1h","left":"close","op":"crossesAbove","right":100,"trigger":"once","webhook":"`+srv.URL+`"}`)
	alerts.WaitOpen(m)
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end, 101)}})
	if len(seen) != 1 {
		t.Fatal("the webhook wasn't called")
	}
	a := seen[0]
	if a["lastBar"] != float64(end) || a["checkedTo"] != float64(end-hour) || a["active"] != false || a["fired"] != 1.0 {
		t.Errorf("alerts.json when the webhook was sent: lastBar %v, checkedTo %v, active %v, fired %v", a["lastBar"], a["checkedTo"], a["active"], a["fired"])
	}
	if len(logged) != 1 || logged[0]["webhook"] != "pending" {
		t.Errorf("alert-log.json when the webhook was sent: %v", logged)
	}
	if l := read(t, "alert-log"); l[0]["webhook"] != "sent" {
		t.Errorf("after: %v", l[0]["webhook"])
	}
}

func TestACrashAfterAFireDoesntFireAgain(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	m := streamed(t, f, src, clock(end+60))
	var files map[string][]byte
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) > 1 {
			return
		}
		files = map[string][]byte{}
		for _, n := range []string{"alerts", "alert-log"} {
			files[n], _ = os.ReadFile(store.Path(n))
		}
	}))
	t.Cleanup(srv.Close)
	add(t, m, `{"symbol":"X","tf":"1h","left":"close","op":"crossesAbove","right":100,"trigger":"oncePerBar","webhook":"`+srv.URL+`"}`)
	alerts.WaitOpen(m)
	up := hub.Update{Bars: []series.Candle{bar(end, 101)}}
	f.send("X", "1h", up)
	if files == nil {
		t.Fatal("no webhook")
	}
	// The process died in the webhook: the next one starts on the files as they were then.
	m.Stop()
	store.DataDir = t.TempDir()
	for n, b := range files {
		os.WriteFile(store.Path(n), b, 0o600)
	}
	src.set("X", append(hourly(399, end-hour, 90), bar(end, 101)))
	f2 := newFeed()
	m2 := onFeed(t, f2, src, clock(end+120))
	alerts.WaitOpen(m2)
	f2.send("X", "1h", up)
	f2.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end, 102)}})
	h := m2.History()
	if len(h) != 1 {
		t.Fatalf("%d fires after the restart, the first one's among them", len(h))
	}
	if w, _ := h[0].Get("webhook"); w != "not sent: TradeCraft stopped before sending it" {
		t.Errorf("the entry left pending says %v", w)
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("the webhook was called %d times", n)
	}
}

func TestShutdownMidFire(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	m := streamed(t, f, src, clock(end+60))
	called, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(called)
			<-release
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	a := add(t, m, `{"symbol":"X","tf":"1h","left":"close","op":"crossesAbove","right":100,"trigger":"oncePerBar","webhook":"`+srv.URL+`"}`)
	alerts.WaitOpen(m)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end, 101)}})
	}()
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("the webhook wasn't called")
	}
	m.Stop()
	if l := read(t, "alert-log"); len(l) != 1 || l[0]["webhook"] != "pending" {
		t.Errorf("after Stop the log has %v", l)
	}
	if s := read(t, "alerts"); s[0]["lastBar"] != float64(end) || s[0]["fired"] != 1.0 {
		t.Errorf("after Stop the alert is %v", s[0])
	}
	close(release)
	<-done
	if l := read(t, "alert-log"); l[0]["webhook"] != "pending" {
		t.Errorf("a stopped manager wrote the outcome: %v", l[0]["webhook"])
	}
	m2 := onFeed(t, newFeed(), src, clock(end+120))
	alerts.WaitOpen(m2)
	if w, _ := firedFor(m2, a)[0].Get("webhook"); w != "not sent: TradeCraft stopped before sending it" {
		t.Errorf("after the next start: %v", w)
	}
	if l := read(t, "alert-log"); l[0]["webhook"] != "not sent: TradeCraft stopped before sending it" {
		t.Errorf("the file after the next start: %v", l[0]["webhook"])
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("the webhook was called %d times", n)
	}
}

func TestARestartChecksTheBarsMissedWhileDown(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	minute := int64(60)
	now := end + 3600
	// Down for an hour: the alert was checked to an hour back; the price crossed 30 minutes back.
	saved := fmt.Sprintf(`[{"id":"a1","symbol":"X","tf":"1m","left":"close","op":"crossesAbove","right":100,"conditions":null,"match":"all","indicators":{},"trigger":"oncePerBar","webhook":"","message":"","active":true,"createdAt":"2027-01-15T08:00:00.000Z","lastBar":null,"fired":0,"checkedTo":%d}]`, now-3600)
	os.WriteFile(store.Path("alerts"), []byte(saved), 0o600)
	c := make([]series.Candle, 400)
	for i := range c {
		at := now - int64(399-i)*minute
		px := 90.0
		if at >= now-30*minute {
			px = 110
		}
		c[i] = bar(at, px)
	}
	src := newBars(c)
	m := onFeed(t, newFeed(), src, clock(now+10))
	alerts.WaitOpen(m)
	h := m.History()
	if len(h) != 1 {
		t.Fatalf("%d fires at start", len(h))
	}
	if v, _ := h[0].Get("barTime"); v != float64(now-30*minute) {
		t.Errorf("fired on %v, the crossing was at %d", v, now-30*minute)
	}
}

func TestUpdatesAskNothingUpstream(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	m := streamed(t, f, src, clock(end+60))
	add(t, m, `{"symbol":"X","tf":"1h","left":"close","op":">","right":100,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	for i := range 100 {
		f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+int64(i/10)*hour, 90+float64(i%3))}})
	}
	if n := src.count("X"); n != 1 {
		t.Errorf("the source was asked %d times", n)
	}
}

func TestNothingIsWrittenWhenNothingChanged(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	m := streamed(t, f, src, clock(end+60))
	add(t, m, `{"symbol":"X","tf":"1h","left":"close","op":">","right":100,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	alerts.Flush(m)
	if err := os.Remove(store.Path("alerts")); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end, 91)}})
	}
	alerts.Flush(m)
	if _, err := os.Stat(store.Path("alerts")); err == nil {
		t.Error("alerts.json was written when no check changed an alert")
	}
	// A new bar moves checkedTo, which is written.
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+hour, 91)}})
	alerts.Flush(m)
	if s := read(t, "alerts"); s[0]["checkedTo"] != float64(end) {
		t.Errorf("checkedTo %v", s[0]["checkedTo"])
	}
}

func TestOncePerBarCloseWaitsForTheClose(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	m := streamed(t, f, src, clock(end+60))
	a := add(t, m, `{"symbol":"X","tf":"1h","left":"close","op":">","right":100,"trigger":"oncePerBarClose"}`)
	alerts.WaitOpen(m)
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end, 105)}})
	if n := len(firedFor(m, a)); n != 0 {
		t.Fatalf("fired %d times on a bar that is still forming", n)
	}
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+hour, 104)}})
	fired := firedFor(m, a)
	if len(fired) != 1 {
		t.Fatalf("fired %d times when the bar closed", len(fired))
	}
	if v, _ := fired[0].Get("barTime"); v != float64(end) {
		t.Errorf("barTime %v", v)
	}
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+hour, 106)}})
	if n := len(firedFor(m, a)); n != 1 {
		t.Errorf("fired again before the next close: %d", n)
	}
}

func TestFiredEventsCarryFreshness(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	m := streamed(t, f, src, clock(end+60))
	var events []*backtest.Object
	m.OnFire(func(e *backtest.Object) { events = append(events, e) })
	add(t, m, `{"symbol":"X","tf":"1h","left":"close","op":">","right":100,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end, 101)}, Fresh: series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Yahoo"}})
	if len(events) != 1 {
		t.Fatalf("%d events", len(events))
	}
	fr, _ := backtest.Prop(events[0], "fresh").(*backtest.Object)
	if fr == nil || backtest.Prop(fr, "kind") != "delayed" || backtest.Prop(fr, "delayMin") != 15.0 {
		b, _ := backtest.Marshal(events[0])
		t.Errorf("event %s", b)
	}
}

// One update checks one symbol's alerts: 2,000 alerts on 500 symbols.
func BenchmarkAnUpdateChecksOneSymbol(b *testing.B) {
	old := store.DataDir
	store.DataDir = b.TempDir()
	defer func() { store.DataDir = old }()
	f, src := newFeed(), newBars(hourly(400, end, 90))
	m := alerts.New()
	m.Candles = src.candles
	m.Now = func() time.Time { return time.Unix(end+60, 0) }
	m.Load()
	m.UseFeed(f)
	defer m.Stop()
	for i := range 2000 {
		in, _ := backtest.Decode([]byte(fmt.Sprintf(`{"symbol":"S%d","tf":"1h","left":"close","op":"crossesAbove","right":%d,"trigger":"oncePerBar"}`, i%500, 1000+i)))
		if _, err := m.Add(in); err != nil {
			b.Fatal(err)
		}
	}
	alerts.WaitOpen(m)
	var took []time.Duration
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := time.Now()
		f.send(fmt.Sprintf("S%d", i%500), "1h", hub.Update{Bars: []series.Candle{bar(end, 90+float64(i%7))}})
		took = append(took, time.Since(s))
	}
	b.StopTimer()
	slices.Sort(took)
	b.ReportMetric(float64(took[len(took)*99/100].Microseconds()), "p99-µs")
}
