package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/barstore"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// The bar store behind the chains: a chart reads what was kept and asks its source for the rest, and shows
// the bars it showed without the store.

// withBarStore puts a store in a new folder behind the chains for the test, writable while writable says so.
func withBarStore(t *testing.T, writable *atomic.Bool) *barstore.Store {
	t.Helper()
	if writable == nil {
		writable = &atomic.Bool{}
		writable.Store(true)
	}
	s, err := barstore.Open(t.TempDir(), barstore.DefaultCap, writable.Load)
	if err != nil {
		t.Fatal(err)
	}
	SetStore(s)
	t.Cleanup(func() {
		SetStore(nil)
		s.Close()
	})
	return s
}

// chartOf is loadCandles, failing the test on an error.
func chartOf(t *testing.T, s Symbol, tf string, limit int, end int64) series.Chart {
	t.Helper()
	ch, err := loadCandles(context.Background(), s, tf, limit, end)
	if err != nil {
		t.Fatalf("%s %s: %v", s.ID, tf, err)
	}
	return ch
}

// stored is every bar the store has of k.
func stored(t *testing.T, st *barstore.Store, k barstore.Key) barstore.Found {
	t.Helper()
	f, err := st.Read(k, -4e9, time.Now().Unix()+86400)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func sameBars(t *testing.T, what string, got, want []series.Candle) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d bars, without the store %d", what, len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s: bar %d is %+v, without the store %+v", what, i, got[i], want[i])
		}
	}
}

func TestAStoredChartAsksOnlyForTheNewest(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 9000*hour) / hour * hour
	setHandler(binanceKlines(born, hour))
	s := sym("BINANCE", "XUSDT")
	first := chartOf(t, s, "1h", 5000, 0)
	FlushStore()
	before := len(requestsTo("binance-a.test"))
	if before < 6 {
		t.Fatalf("the first load asked %d times", before)
	}
	resetCalls()
	second := chartOf(t, s, "1h", 5000, 0)
	asked := requestsTo("binance-a.test")
	if len(asked) != 1 {
		t.Fatalf("the second load asked %d times: %v", len(asked), asked)
	}
	if n, _ := strconv.Atoi(query(t, asked[0], "limit")); n > 8 {
		t.Fatalf("the second load asked for %d bars: %s", n, asked[0])
	}
	sameBars(t, "the second load", second.Candles, first.Candles)
	if f := stored(t, st, barstore.Key{Source: "binance", Symbol: "XUSDT", Interval: "1h"}); len(f.Bars) < 5000 {
		t.Fatalf("%d bars stored", len(f.Bars))
	}
	t.Logf("a load of 5,000 1h bars: %d requests the first time, %d the second", before, len(asked))
}

func TestTheFormingBarIsNotStored(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 500*hour) / hour * hour
	setHandler(binanceKlines(born, hour))
	ch := chartOf(t, sym("BINANCE", "XUSDT"), "1h", 300, 0)
	FlushStore()
	forming := ch.Candles[len(ch.Candles)-1].Time
	f := stored(t, st, barstore.Key{Source: "binance", Symbol: "XUSDT", Interval: "1h"})
	if n := len(f.Bars); n == 0 || f.Bars[n-1].Time >= forming {
		t.Fatalf("the store's last bar is %+v, the forming one opened at %d", f.Bars[len(f.Bars)-1], forming)
	}
	if h := f.Holes[len(f.Holes)-1]; h[0] > forming {
		t.Fatalf("the forming bar's time isn't a hole: %v", f.Holes)
	}
}

func TestCandlesBeforeReadsTheStore(t *testing.T) {
	freshBinance(t)
	resetState()
	withBarStore(t, nil)
	born := (time.Now().Unix() - 9000*hour) / hour * hour
	setHandler(binanceKlines(born, hour))
	s := sym("BINANCE", "XUSDT")
	full := chartOf(t, s, "1h", 3000, 0)
	FlushStore()
	end := full.Candles[2000].Time
	resetCalls()
	page := chartOf(t, s, "1h", 500, end)
	if asked := callList(); len(asked) != 0 {
		t.Fatalf("a page of stored bars asked upstream %d times: %v", len(asked), asked[0].url)
	}
	SetStore(nil)
	want := chartOf(t, s, "1h", 500, end)
	sameBars(t, "a page before a time", page.Candles, want.Candles)
	if page.Reached != want.Reached {
		t.Fatalf("Reached %v, without the store %v", page.Reached, want.Reached)
	}
}

func TestAStoredPageSaysWhenHistoryEnds(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 700*hour) / hour * hour
	setHandler(binanceKlines(born, hour))
	s := sym("BINANCE", "NEWUSDT")
	if ch := chartOf(t, s, "1h", 1000, 0); !ch.Reached || ch.Candles[0].Time != born {
		t.Fatalf("the first load: Reached %v, first bar %d, born %d", ch.Reached, ch.Candles[0].Time, born)
	}
	FlushStore()
	for _, end := range []int64{born + 400*hour, born + 100*hour, born + 3*hour} {
		resetCalls()
		page := chartOf(t, s, "1h", 300, end)
		if asked := callList(); len(asked) != 0 {
			t.Fatalf("the page before %d asked upstream: %v", end, asked[0].url)
		}
		SetStore(nil)
		want := chartOf(t, s, "1h", 300, end)
		SetStore(st)
		sameBars(t, "a page", page.Candles, want.Candles)
		if page.Reached != want.Reached {
			t.Fatalf("the page before %d: Reached %v, without the store %v", end, page.Reached, want.Reached)
		}
	}
}

func TestScrollingBackFillsAHole(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 20000*hour) / hour * hour
	setHandler(binanceKlines(born, hour))
	s := sym("BINANCE", "XUSDT")
	chartOf(t, s, "1h", 1000, 0)
	FlushStore()
	end := (time.Now().Unix() - 5000*hour) / hour * hour
	resetCalls()
	first := chartOf(t, s, "1h", 1000, end)
	if len(callList()) == 0 {
		t.Fatal("a page before what is stored asked nothing")
	}
	FlushStore()
	f := stored(t, st, barstore.Key{Source: "binance", Symbol: "XUSDT", Interval: "1h"})
	if !slices.ContainsFunc(f.Bars, func(c series.Candle) bool { return c.Time == end-hour }) {
		t.Fatal("the page's bars weren't kept")
	}
	resetCalls()
	again := chartOf(t, s, "1h", 1000, end)
	if asked := callList(); len(asked) != 0 {
		t.Fatalf("the same page asked again: %v", asked[0].url)
	}
	sameBars(t, "the page again", again.Candles, first.Candles)
}

func TestBinanceUSIsStoredApart(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 500*hour) / hour * hour
	kl := binanceKlines(born, hour)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "binance-c.test" { // the main host and the mirror are down; Binance.US answers
			return status(r, 500, "{}"), nil
		}
		return kl(r)
	})
	chartOf(t, sym("BINANCE", "XUSDT"), "1h", 300, 0)
	FlushStore()
	if f := stored(t, st, barstore.Key{Source: "binance", Symbol: "XUSDT", Interval: "1h"}); len(f.Bars) != 0 {
		t.Fatalf("Binance.US's bars are stored as Binance's: %d", len(f.Bars))
	}
	if f := stored(t, st, barstore.Key{Source: "binance-us", Symbol: "XUSDT", Interval: "1h"}); len(f.Bars) == 0 {
		t.Fatal("Binance.US's bars weren't stored under binance-us")
	}
}

func TestAStandInIsStoredUnderItsOwnSource(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 500*day) / day * day
	kl := binanceKlines(born, day)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Host, "binance") {
			return kl(r)
		}
		return status(r, 500, "{}"), nil // Yahoo's gold isn't answering
	})
	ch := chartOf(t, sym("FX", "XAUUSD"), "1D", 300, 0)
	if ch.Freshness.Kind != series.StandIn {
		t.Fatalf("served by %s, %+v", ch.Provider, ch.Freshness)
	}
	FlushStore()
	if f := stored(t, st, barstore.Key{Source: "binance", Symbol: "PAXGUSDT", Interval: "1D"}); len(f.Bars) == 0 {
		t.Fatal("PAXG's bars weren't stored under binance and PAXGUSDT")
	}
	for _, k := range []barstore.Key{{Source: "binance", Symbol: "XAUUSD", Interval: "1D"}, {Source: "yahoo", Symbol: "XAUUSD", Interval: "1D"}} {
		if f := stored(t, st, k); len(f.Bars) != 0 {
			t.Fatalf("the stand-in's bars are stored under %+v", k)
		}
	}
}

func TestAnAnswerAfterARemovedKeyIsDropped(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 500*hour) / hour * hour
	kl := binanceKlines(born, hour)
	// The source is forgotten while its answer is on its way, once: binanceGet asks all of Binance's hosts
	// at once and returns with the first, so the others' requests can reach this handler after the test has
	// closed the store (and after it has ended), where Forget fails with the store closed.
	var forget sync.Once
	setHandler(func(r *http.Request) (*http.Response, error) {
		forget.Do(func() {
			if err := st.Forget("binance"); err != nil {
				t.Error(err)
			}
		})
		return kl(r)
	})
	chartOf(t, sym("BINANCE", "XUSDT"), "1h", 300, 0)
	FlushStore()
	if f := stored(t, st, barstore.Key{Source: "binance", Symbol: "XUSDT", Interval: "1h"}); len(f.Bars) != 0 {
		t.Fatalf("%d bars that were asked for before the source was forgotten were kept", len(f.Bars))
	}
}

func TestOnlyTheLockHolderWrites(t *testing.T) {
	freshBinance(t)
	resetState()
	var writable atomic.Bool
	st := withBarStore(t, &writable)
	born := (time.Now().Unix() - 500*hour) / hour * hour
	setHandler(binanceKlines(born, hour))
	chartOf(t, sym("BINANCE", "XUSDT"), "1h", 300, 0)
	FlushStore()
	if f := stored(t, st, barstore.Key{Source: "binance", Symbol: "XUSDT", Interval: "1h"}); len(f.Bars) != 0 {
		t.Fatalf("a process without the lock stored %d bars", len(f.Bars))
	}
}

// A split changes the stored bars: they are forgotten, and the chart is the source's.
func TestAChangedPastIsFetchedAgain(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 900*hour) / hour * hour
	kl := binanceKlines(born, hour)
	var halved atomic.Bool
	setHandler(func(r *http.Request) (*http.Response, error) {
		res, err := kl(r)
		if halved.Load() {
			res.Body = halveRows(t, res)
		}
		return res, err
	})
	s := sym("BINANCE", "XUSDT")
	chartOf(t, s, "1h", 500, 0)
	FlushStore()
	halved.Store(true)
	got := chartOf(t, s, "1h", 500, 0)
	FlushStore()
	SetStore(nil)
	want := chartOf(t, s, "1h", 500, 0)
	SetStore(st)
	sameBars(t, "after the change", got.Candles, want.Candles)
}

// halveRows is a Binance answer's body with every price halved, as after a split.
func halveRows(t *testing.T, res *http.Response) io.ReadCloser {
	t.Helper()
	var rows [][]any
	if err := json.NewDecoder(res.Body).Decode(&rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		for i := 1; i <= 4; i++ {
			v, _ := strconv.ParseFloat(r[i].(string), 64)
			r[i] = strconv.FormatFloat(v/2, 'f', -1, 64)
		}
	}
	b, _ := json.Marshal(rows)
	return io.NopCloser(bytes.NewReader(b))
}

type wants struct {
	mu   sync.Mutex
	list []string
}

func (w *wants) Want(symbol, reason string) {
	w.mu.Lock()
	w.list = append(w.list, symbol+" "+reason)
	w.mu.Unlock()
}

// The fill's sources serve US stocks: only those are wanted, by their ticker.
func TestOnlyUSStocksAreWantedForTheFill(t *testing.T) {
	resetState()
	w := &wants{}
	SetFiller(w)
	defer SetFiller(nil)
	for _, s := range []string{"US:AAPL", "BINANCE:BTCUSDT", "FX:EURUSD", "US:MSFT"} {
		Want(ForHost(t.Context()), s, "chart")
		Want(t.Context(), s+"X", "chart") // not the host's
	}
	if want := []string{"AAPL chart", "MSFT chart"}; !slices.Equal(w.list, want) {
		t.Fatalf("wanted %v, want %v", w.list, want)
	}
}

// A key added or changed may reach further back: where its symbols begin is asked again.
func TestAChangedKeyClearsItsBegins(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 300*hour) / hour * hour
	setHandler(binanceKlines(born, hour))
	chartOf(t, sym("BINANCE", "NEWUSDT"), "1h", 1000, 0)
	FlushStore()
	k := barstore.Key{Source: "binance", Symbol: "NEWUSDT", Interval: "1h"}
	if _, ok := st.Begins(k); !ok {
		t.Fatal("no begin was kept")
	}
	KeyChanged("binance")
	FlushStore()
	if _, ok := st.Begins(k); ok {
		t.Fatal("the begin stayed after the key changed")
	}
}

// The screener's technicals read a symbol's stored daily bars: the deepest source's, never two mixed.
func TestStoredDailyIsOneSourcesBars(t *testing.T) {
	resetState()
	st := withBarStore(t, nil)
	keep := func(source string, from, n int64) {
		k := barstore.Key{Source: source, Symbol: "AAPL", Interval: "1D"}
		f, _ := st.Read(k, 0, 1)
		var cs []series.Candle
		for i := range n {
			cs = append(cs, series.Candle{Time: from + i*day, Open: 1, High: 1, Low: 1, Close: float64(i), Volume: 1})
		}
		if err := st.Keep(k, barstore.Answer{Ticket: f.Ticket, From: from, To: from + n*day, Bars: cs, Newest: from + n*day}); err != nil {
			t.Fatal(err)
		}
	}
	d := StoredDaily{}
	if got := d.Daily("AAPL"); len(got) != 0 {
		t.Fatalf("%d bars from an empty store", len(got))
	}
	keep("yahoo", 1700006400, 50)
	if got := d.Daily("AAPL"); len(got) != 49 && len(got) != 50 {
		t.Fatalf("%d of Yahoo's bars", len(got))
	}
	keep("tiingo", 1600000000/day*day, 300)
	if got := d.Daily("AAPL"); len(got) < 299 || got[0].Time != 1600000000/day*day {
		t.Fatalf("%d bars from %d, want Tiingo's", len(got), got[0].Time)
	}
	w := &wants{}
	SetFiller(w)
	defer SetFiller(nil)
	d.Want(context.Background(), "AAPL", "screener") // not the host's
	d.Want(ForHost(context.Background()), "US:AAPL", "screener")
	if !slices.Equal(w.list, []string{"AAPL screener"}) {
		t.Fatalf("wanted %v", w.list)
	}
}

// klinesPriced is binanceKlines with every price close, which says which exchange answered.
func klinesPriced(born, step int64, close string) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		n, _ := strconv.Atoi(q.Get("limit"))
		endMs := time.Now().UnixMilli()
		if e := q.Get("endTime"); e != "" {
			endMs, _ = strconv.ParseInt(e, 10, 64)
		}
		last := floorDiv(endMs/1000, step) * step
		rows := [][]any{}
		for at := max(born, last-int64(n-1)*step); at <= last; at += step {
			rows = append(rows, []any{at * 1000, close, close, close, close, "10"})
		}
		return jsonResp(r, 200, rows), nil
	}
}

// Binance.US answered and its bars were kept; then it fails once and binance.com answers the newest bars.
// The chart is binance.com's alone, never the two exchanges' bars together.
func TestBinanceUSThenGlobalIsNotMixed(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 3000*hour) / hour * hour
	us, global := klinesPriced(born, hour, "100.2"), klinesPriced(born, hour, "100")
	var globalUp atomic.Bool
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "binance-c.test" {
			if globalUp.Load() {
				return status(r, 500, "{}"), nil
			}
			return us(r)
		}
		if globalUp.Load() {
			return global(r)
		}
		return status(r, 451, "{}"), nil
	})
	s := sym("BINANCE", "XUSDT")
	chartOf(t, s, "1h", 500, 0)
	FlushStore()
	globalUp.Store(true)
	got := chartOf(t, s, "1h", 500, 0)
	FlushStore()
	SetStore(nil)
	want := chartOf(t, s, "1h", 500, 0)
	SetStore(st)
	sameBars(t, "Binance.US, then binance.com", got.Candles, want.Candles)
}

// A fill source's key that the keychain gave only after the start starts the fill again.
func TestALateKeyStartsTheFill(t *testing.T) {
	var n atomic.Int32
	OnFillKeyChanged(func() { n.Add(1) })
	defer OnFillKeyChanged(nil)
	KeyArrived("tiingo")
	KeyArrived("binance")
	if n.Load() != 1 {
		t.Fatalf("the fill started again %d times, want once", n.Load())
	}
}

// A split that the source applies a few bars late (Yahoo's, a day after the split's own bar) is seen too.
func TestALateSplitIsSeen(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	born := (time.Now().Unix() - 900*hour) / hour * hour
	kl := binanceKlines(born, hour)
	var before atomic.Int64 // bars before this time are halved
	setHandler(func(r *http.Request) (*http.Response, error) {
		res, err := kl(r)
		if cut := before.Load(); cut > 0 {
			var rows [][]any
			json.NewDecoder(res.Body).Decode(&rows)
			for _, row := range rows {
				if int64(row[0].(float64))/1000 < cut {
					for i := 1; i <= 4; i++ {
						v, _ := strconv.ParseFloat(row[i].(string), 64)
						row[i] = strconv.FormatFloat(v/2, 'f', -1, 64)
					}
				}
			}
			res = jsonResp(r, 200, rows)
		}
		return res, err
	})
	s := sym("BINANCE", "XUSDT")
	first := chartOf(t, s, "1h", 500, 0)
	FlushStore()
	// The last stored bar keeps its price; the three before it were halved since.
	before.Store(first.Candles[len(first.Candles)-3].Time)
	got := chartOf(t, s, "1h", 500, 0)
	FlushStore()
	SetStore(nil)
	want := chartOf(t, s, "1h", 500, 0)
	SetStore(st)
	sameBars(t, "after a late split", got.Candles, want.Candles)
}

// The CLI, which keeps nothing until its command ends, doesn't read bars it saw change; it forgets them
// when it keeps.
func TestTheCLIDoesNotReadBarsThatChanged(t *testing.T) {
	freshBinance(t)
	resetState()
	st := withBarStore(t, nil)
	SetStoreHeld(st)
	born := (time.Now().Unix() - 900*hour) / hour * hour
	kl := binanceKlines(born, hour)
	var halved atomic.Bool
	setHandler(func(r *http.Request) (*http.Response, error) {
		res, err := kl(r)
		if halved.Load() {
			res.Body = halveRows(t, res)
		}
		return res, err
	})
	s := sym("BINANCE", "XUSDT")
	first := chartOf(t, s, "1h", 500, 0)
	if KeepHeld() == 0 {
		t.Fatal("nothing was kept")
	}
	halved.Store(true)
	chartOf(t, s, "1h", 500, 0) // sees the change
	end := first.Candles[200].Time
	got := chartOf(t, s, "1h", 100, end)
	KeepHeld()
	SetStore(nil)
	want := chartOf(t, s, "1h", 100, end)
	sameBars(t, "a page after a change", got.Candles, want.Candles)
	k := barstore.Key{Source: "binance", Symbol: "XUSDT", Interval: "1h"}
	if f := stored(t, st, k); len(f.Bars) > 0 && f.Bars[0].Close == 1.5 {
		t.Fatal("the bars from before the change are still kept")
	}
}

// The screener's technical columns come from the store's daily bars; a paired page's screen asks the fill
// for nothing, the host's for the symbols the store lacks.
func TestTheScreenersTechnicalsFillFromTheStore(t *testing.T) {
	st := withBarStore(t, nil)
	keep := func(symbol string, start, step float64) {
		k := barstore.Key{Source: "tiingo", Symbol: symbol, Interval: "1D"}
		f, _ := st.Read(k, 0, 1)
		bars := trend(260, start, step)
		last := bars[len(bars)-1].Time + day
		if err := st.Keep(k, barstore.Answer{Ticket: f.Ticket, From: bars[0].Time, To: last, Bars: bars, Newest: last}); err != nil {
			t.Fatal(err)
		}
	}
	keep("AAPL", 100, 1)
	keep("MSFT", 400, -1)
	withScreenNet(t, nil, &screenNet{nasdaq: usRows})
	SetDailyStore(StoredDaily{})
	t.Cleanup(func() { SetDailyStore(nil); clearTechnicals() })
	w := &wants{}
	SetFiller(w)
	defer SetFiller(nil)

	// A browser paired with the host: the columns, and no symbol queued.
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "us", Sort: "rsi", Desc: true})
	if err != nil {
		t.Fatal(err)
	}
	aapl, _ := rowOf(p, "US:AAPL")
	msft, _ := rowOf(p, "US:MSFT")
	if aapl.Values["rsi"] < 70 || msft.Values["rsi"] > 30 || p.Rows[0].Symbol != "US:AAPL" {
		t.Fatalf("rows %+v", p.Rows)
	}
	if len(w.list) != 0 {
		t.Fatalf("a paired page's screen wanted %v", w.list)
	}
	// The host's: the symbols without stored bars are wanted, by their tickers.
	clearTechnicals()
	if _, err := Screen(ForHost(context.Background()), market.ScreenQuery{Market: "us", Sort: "rsi", Desc: true}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(w.list, "XOM screener") || slices.Contains(w.list, "AAPL screener") {
		t.Fatalf("the host's screen wanted %v", w.list)
	}
}
