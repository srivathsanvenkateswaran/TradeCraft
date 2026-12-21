package webclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

var _ shell.Data = (*Client)(nil)

// testBars are n hourly bars.
func testBars(n int) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		p := 100 + float64(i)
		bars[i] = series.Candle{Time: 1_700_000_000 + 3600*int64(i), Open: p, High: p + 2, Low: p - 1.5, Close: p + 0.25, Volume: 1e6 * p}
	}
	return bars
}

func TestCandles(t *testing.T) {
	want := series.Chart{Symbol: "BINANCE:BTCUSDT", Tf: "1h", Provider: "Binance", Candles: testBars(3), Notes: []string{"delayed"}, Reached: true}
	c := serve(t, map[string]any{"/api/candles?limit=3&symbol=BINANCE%3ABTCUSDT&tf=1h": want})
	got, err := c.Candles(context.Background(), "BINANCE:BTCUSDT", "1h", 3)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestCandlesNotReached(t *testing.T) {
	c := serve(t, map[string]any{"/api/candles?limit=3&symbol=A&tf=1h": series.Chart{Symbol: "A", Candles: testBars(3)}})
	if got, err := c.Candles(context.Background(), "A", "1h", 3); err != nil || got.Reached || len(got.Candles) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestSearchTakesTheProvidersShape(t *testing.T) {
	c := serve(t, map[string]any{"/api/search?q=eth+%26+co": []providers.SearchResult{{Symbol: "BINANCE:ETHUSDT", Name: "Ethereum", Type: "crypto", Exchange: "Binance"}}})
	got, err := c.Search(context.Background(), "eth & co")
	if err != nil || len(got) != 1 || got[0] != (shell.Symbol{ID: "BINANCE:ETHUSDT", Name: "Ethereum", Type: "crypto", Exchange: "Binance"}) {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestResolve(t *testing.T) {
	c := serve(t, map[string]any{"/api/resolve?symbol=aapl": providers.Symbol{ID: "US:AAPL", Exchange: "US", Ticker: "AAPL"}})
	if got, err := c.Resolve(context.Background(), "aapl"); err != nil || got != "US:AAPL" {
		t.Fatalf("%q, %v", got, err)
	}
}

func TestQuotes(t *testing.T) {
	c := serve(t, map[string]any{"/api/quotes?symbols=A%2CB%2CC": map[string]providers.Quote{
		"A": {Price: 1.5, ChangePct: -2},
		"B": {Error: "no data"},
		"C": {Price: 3, ChangePct: math.NaN()}, // a source without the day's change
	}})
	got, err := c.Quotes(context.Background(), []string{"A", "B", "C"})
	if err != nil || len(got) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
	// How current a quote is comes with it, for the watchlist's letter.
	delayed := series.Freshness{Kind: series.Delayed, DelayMin: 10, Source: "Yahoo", Reason: "CME charges for live futures data", Fix: "massive"}
	d := serve(t, map[string]any{"/api/quotes?symbols=D": map[string]providers.Quote{"D": {Price: 2, ChangePct: 1, Fresh: delayed}}})
	if q, err := d.Quotes(context.Background(), []string{"D"}); err != nil || q["D"] != (shell.Quote{Price: 2, ChangePct: 1, Fresh: delayed}) {
		t.Errorf("a delayed quote: %+v, %v", q, err)
	}
	if got["A"] != (shell.Quote{Price: 1.5, ChangePct: -2}) || got["B"] != (shell.Quote{Err: "no data"}) {
		t.Errorf("%+v", got)
	}
	// The desktop's has NaN, which a row shows as a dash. A 0 would be shown as 0.00%.
	if q := got["C"]; q.Price != 3 || !math.IsNaN(q.ChangePct) || q.Err != "" {
		t.Errorf("C: %+v", q)
	}
	// The source's previous close comes with a quote that has one.
	e := serve(t, map[string]any{"/api/quotes?symbols=E": map[string]providers.Quote{"E": {Price: 102, ChangePct: 2, PrevClose: 100}}})
	if q, err := e.Quotes(context.Background(), []string{"E"}); err != nil || q["E"] != (shell.Quote{Price: 102, ChangePct: 2, PrevClose: 100}) {
		t.Errorf("a quote with its close: %+v, %v", q, err)
	}
	// Outside regular hours the trade after them comes in fields of its own.
	pre := providers.Quote{Price: 337.76, ChangePct: 2.75, PrevClose: 328.73, ExtPrice: 337.67, ExtChangePct: -0.03, Session: "pre"}
	x := serve(t, map[string]any{"/api/quotes?symbols=X": map[string]providers.Quote{"X": pre}})
	want := shell.Quote{Price: 337.76, ChangePct: 2.75, PrevClose: 328.73, ExtPrice: 337.67, ExtChangePct: -0.03, Session: "pre"}
	if q, err := x.Quotes(context.Background(), []string{"X"}); err != nil || q["X"] != want {
		t.Errorf("a pre-market quote: %+v, %v", q, err)
	}
}

// longList is 250 symbols: the server answers for the first 200 of a request.
func longList() []string {
	syms := make([]string, 250)
	for i := range syms {
		syms[i] = fmt.Sprintf("X:%d", i)
	}
	return syms
}

// quotesOf answers a request for quotes with the price 1 for each symbol.
func quotesOf(w http.ResponseWriter, syms []string) {
	reply := map[string]providers.Quote{}
	for _, s := range syms {
		reply[s] = providers.Quote{Price: 1}
	}
	json.NewEncoder(w).Encode(reply)
}

// The two requests are out at the same time, so a slow one doesn't take the other's time.
func TestQuotesOfALongList(t *testing.T) {
	sizes := make(chan int, 10)
	both := make(chan struct{})
	var n atomic.Int32
	c := serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		syms := strings.Split(r.URL.Query().Get("symbols"), ",")
		sizes <- len(syms)
		if n.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
			quotesOf(w, syms)
		case <-time.After(5 * time.Second):
			w.WriteHeader(504)
			io.WriteString(w, "the other request didn't come")
		}
	})
	got, err := c.Quotes(context.Background(), longList())
	if err != nil || len(got) != 250 {
		t.Fatalf("%d quotes, %v", len(got), err)
	}
	if a, b := recv(t, sizes), recv(t, sizes); max(a, b) != 200 || min(a, b) != 50 || len(sizes) != 0 {
		t.Errorf("requests for %d and %d symbols, and %d more", a, b, len(sizes))
	}
	if got, err := c.Quotes(context.Background(), nil); err != nil || len(got) != 0 || len(sizes) != 0 {
		t.Errorf("no symbols: %v, %v, %d requests", got, err, len(sizes))
	}
}

// When one request fails there are no quotes, and its error is the answer without waiting for the other.
func TestQuotesWhenOneRequestFails(t *testing.T) {
	for _, fails := range []int{200, 50} {
		out := make(chan struct{})
		c := serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
			if len(strings.Split(r.URL.Query().Get("symbols"), ",")) == fails {
				select {
				case <-out: // the other is on its way too
				case <-r.Context().Done():
				}
				w.WriteHeader(502)
				io.WriteString(w, `{"error":"no quotes"}`)
				return
			}
			close(out)
			<-r.Context().Done()
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if got, err := c.Quotes(ctx, longList()); got != nil || err == nil || err.Error() != "no quotes" {
			t.Errorf("the request for %d failed: %d quotes, %v", fails, len(got), err)
		}
		cancel()
	}
	// The caller's own end is its error.
	c := serveFunc(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	if got, err := c.Quotes(ctx, longList()); got != nil || err != context.Canceled {
		t.Errorf("cancelled: %v, %v", got, err)
	}
}

func TestSources(t *testing.T) {
	c := serve(t, map[string]any{"/api/health": map[string]any{"ok": true, "app": "tradecraft", "providers": map[string]providers.HealthEntry{
		"Binance": {OK: true, At: "2026-12-08T09:00:00.000Z"},
		"Yahoo":   {At: "2026-12-08T09:00:00.000Z", Error: "429"},
	}}})
	got, err := c.Sources(context.Background())
	if want := (map[string]shell.Source{"Binance": {OK: true}, "Yahoo": {Error: "429"}}); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestIndicatorsListsBuiltInsThenCustom(t *testing.T) {
	ids := func(defs []ta.Def) (out []string) {
		for _, d := range defs {
			out = append(out, d.ID)
		}
		return out
	}
	low := 1.0
	custom := ta.Def{ID: "custom:x", Name: "X", Group: "Custom", Overlay: true, Levels: []float64{30},
		Inputs:  []ta.Input{{Key: "n", Label: "N", Type: "int", Default: 14.0, Min: &low}, {Key: "source", Type: "source", Default: "close"}},
		Outputs: []ta.Output{{Key: "value", Label: "X", Kind: "line", Color: "#ff9800"}}}
	c := serve(t, map[string]any{"/api/indicators/custom": []ta.Def{custom}})
	got, err := c.Indicators(context.Background())
	if want := append(ids(ta.All()), "custom:x"); err != nil || !reflect.DeepEqual(ids(got), want) {
		t.Fatalf("%v, %v", ids(got), err)
	}
	if last := got[len(got)-1]; !reflect.DeepEqual(last, custom) {
		t.Errorf("%+v", last)
	}

	c = &Client{Fetch: failing{errors.New("Failed to fetch")}}
	if got, err := c.Indicators(context.Background()); err == nil || !reflect.DeepEqual(ids(got), ids(ta.All())) {
		t.Errorf("without the server: %v, %v", ids(got), err)
	}
}

func TestComputeBuiltInStaysInThePage(t *testing.T) {
	c := &Client{} // a request would panic
	bars, params := testBars(30), map[string]any{"length": 5.0}
	got, err := c.Compute(context.Background(), "ema", bars, params, ta.On{Tf: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	want, _ := ta.Compute("ema", bars, params)
	if g, w := mustJSON(t, got), mustJSON(t, want); g != w {
		t.Errorf("%s, want %s", g, w)
	}
}

func TestComputeCustomAsksTheServer(t *testing.T) {
	var asked []string
	c := serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+r.RequestURI+" "+string(b))
		io.WriteString(w, `{"value":[1,null,3],"barColors":["#fff",null,"#000"],"extendBars":2}`)
	})
	nan := math.NaN()
	bars := []series.Candle{
		{Time: 1_700_000_000, Open: 1, High: 2.5, Low: 0.00000012, Close: 1e6, Volume: 1234567.25},
		{Time: 1_700_003_600, Open: nan, High: nan, Low: nan, Close: nan, Volume: 0}, // computed on another indicator's line
	}
	got, err := c.Compute(context.Background(), "custom:x", bars, map[string]any{"n": 3.0, "source": "close"}, ta.On{Symbol: "US:AAPL", Tf: "4h"})
	if err != nil {
		t.Fatal(err)
	}
	if v := got.Series["value"]; len(v) != 3 || v[0] != 1 || !math.IsNaN(v[1]) || v[2] != 3 {
		t.Errorf("%v", got.Series)
	}
	if !reflect.DeepEqual(got.BarColors, []string{"#fff", "", "#000"}) || got.ExtendBars == nil || *got.ExtendBars != 2 {
		t.Errorf("%+v", got)
	}
	want := `POST /api/indicators/compute {"id":"custom:x","params":{"n":3,"source":"close"},"symbol":"US:AAPL","tf":"4h","bars":[[1700000000,1,2.5,1.2e-07,1e+06,1.23456725e+06],[1700003600,null,null,null,null,0]]}`
	if len(asked) != 1 || asked[0] != want {
		t.Errorf("asked %q\nwant  %q", asked, want)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// waits is a fake After: each wait of length d is sent on waits[d]'s channel for the test to fire.
type waits struct {
	mu sync.Mutex
	by map[time.Duration]chan chan time.Time
}

func (w *waits) of(d time.Duration) chan chan time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.by == nil {
		w.by = map[time.Duration]chan chan time.Time{}
	}
	if w.by[d] == nil {
		w.by[d] = make(chan chan time.Time, 100)
	}
	return w.by[d]
}

func (w *waits) After(d time.Duration) <-chan time.Time {
	c := make(chan time.Time, 1)
	w.of(d) <- c
	return c
}

// fire ends the next wait of length d.
func (w *waits) fire(t *testing.T, d time.Duration) { recv(t, w.of(d)) <- time.Time{} }

// recv is the next value of c, or a failed test when there is none.
func recv[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("nothing came")
		panic("unreachable")
	}
}

func TestLivePollsWithoutADial(t *testing.T) {
	asked := make(chan url.Values, 10)
	var mu sync.Mutex
	n := 5
	c := serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		asked <- r.URL.Query()
		mu.Lock()
		defer mu.Unlock()
		json.NewEncoder(w).Encode(series.Chart{Symbol: "BINANCE:BTCUSDT", Candles: testBars(n)})
		n++
	})
	w := &waits{}
	c.After = w.After
	updates := make(chan live.Update, 10)
	// Binance streams this one, but without a Dial there is no socket.
	f := c.Live("BINANCE:BTCUSDT", "Binance", "1h", func(u live.Update) { updates <- u })
	if u := recv(t, updates); u.State != live.Polling || u.Bars != nil {
		t.Errorf("first: %+v", u)
	}
	for want := 5; want < 7; want++ {
		w.fire(t, 3*time.Second)
		if q := recv(t, asked); q.Get("limit") != "5" || q.Get("symbol") != "BINANCE:BTCUSDT" || q.Get("tf") != "1h" {
			t.Errorf("asked for %v", q)
		}
		if u := recv(t, updates); !u.Poll || !reflect.DeepEqual(u.Bars, testBars(want)) {
			t.Errorf("%+v, want %d bars", u, want)
		}
	}
	f.Stop()
	recv(t, f.Done())
}

// silentConn is an open socket that says nothing.
type silentConn struct {
	once   sync.Once
	closed chan struct{}
}

func (c *silentConn) Read(ctx context.Context) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.closed:
		return nil, io.EOF
	}
}

func (c *silentConn) Close() { c.once.Do(func() { close(c.closed) }) }

// The feed dials with the client's Dial, and takes a jump of the client's clock for a sleep of the machine.
// A clock that leaves out the time the page was hidden doesn't jump when the browser holds the hidden
// page's timers back.
func TestLiveUsesTheClientsDialAndClock(t *testing.T) {
	dialled := make(chan string, 10)
	var mu sync.Mutex
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	advance := func(d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		now = now.Add(d)
	}
	w := &waits{}
	c := serve(t, map[string]any{"/api/candles?limit=5&symbol=BINANCE%3ABTCUSDT&tf=1h": series.Chart{Candles: testBars(5)}})
	c.After = w.After
	c.Now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	c.Dial = func(_ context.Context, url string) (live.Conn, error) {
		dialled <- url
		return &silentConn{closed: make(chan struct{})}, nil
	}
	f := c.Live("BINANCE:BTCUSDT", "Binance", "1h", func(live.Update) {})
	const socket = "wss://stream.binance.com:9443/ws/btcusdt@kline_1h"
	if u := recv(t, dialled); u != socket {
		t.Errorf("dialled %s", u)
	}
	const tick = 5 * time.Second
	first := recv(t, w.of(tick))
	advance(tick)
	first <- time.Time{}
	second := recv(t, w.of(tick)) // armed again: the socket stays
	if len(dialled) != 0 {
		t.Error("dialled again without a jump")
	}
	advance(time.Minute)
	second <- time.Time{}
	if u := recv(t, dialled); u != socket {
		t.Errorf("dialled %s", u)
	}
	f.Stop()
	recv(t, f.Done())
}

// A chart the server couldn't load comes with the sources it tried, as the desktop's error has them.
func TestAFailedChartsTriedSources(t *testing.T) {
	tried := []series.Tried{{Source: "Upstox", ID: "upstox", Why: "not set", NoKey: true}, {Source: "Yahoo", ID: "yahoo", Why: "no such symbol"}}
	err := answerError(502, []byte(`{"error":"No source could load this chart. Yahoo: HTTP 404","tried":[{"source":"Upstox","id":"upstox","why":"not set","noKey":true},{"source":"Yahoo","id":"yahoo","why":"no such symbol"}]}`))
	if got := series.TriedOf(err); !slices.Equal(got, tried) {
		t.Errorf("tried %+v", got)
	}
	var se statusError
	if !errors.As(err, &se) || se.status != 502 || err.Error() != "No source could load this chart. Yahoo: HTTP 404" {
		t.Errorf("the error is %v (%+v)", err, se)
	}
	if got := series.TriedOf(answerError(502, []byte(`{"error":"no"}`))); got != nil {
		t.Errorf("a plain answer tried %+v", got)
	}
}
