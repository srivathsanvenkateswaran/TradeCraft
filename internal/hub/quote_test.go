package hub

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub/hubtest"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// tickerEvent is BINANCE:BTCUSDT's 24-hour ticker as Binance's stream sends it, and tickerRest the same
// moment's row of /api/v3/ticker/24hr, which providers.GetQuotes reads (lastPrice, priceChangePercent).
const (
	tickerEvent = `{"e":"24hrTicker","E":1765862400123,"s":"BTCUSDT","p":"-1210.50000000","P":"-1.230","w":"97611.20",` +
		`"x":"98461.00","c":"97250.50000000","Q":"0.00120000","b":"97250.49","B":"1.2","a":"97250.50","A":"0.3",` +
		`"o":"98461.00000000","h":"98900.00","l":"96800.00","v":"18250.12","q":"1781234567.89","O":1765776000123,` +
		`"C":1765862400123,"F":1,"L":2,"n":3}`
	tickerRest = `{"symbol":"BTCUSDT","priceChange":"-1210.50000000","priceChangePercent":"-1.230","lastPrice":"97250.50000000"}`
)

// A ticker's price and change are those GetQuotes gives for the symbol: the same row of Binance's.
func TestAQuoteIsGetQuotes(t *testing.T) {
	q, ok := parseTicker([]byte(tickerEvent))
	if !ok {
		t.Fatal("the ticker wasn't read")
	}
	var rest struct {
		Last json.Number `json:"lastPrice"`
		Pct  json.Number `json:"priceChangePercent"`
	}
	if err := json.Unmarshal([]byte(tickerRest), &rest); err != nil {
		t.Fatal(err)
	}
	last, _ := rest.Last.Float64()
	pct, _ := rest.Pct.Float64()
	if q.Price != last || q.ChangePct != pct {
		t.Errorf("the ticker says %v %v%%, GetQuotes' row %v %v%%", q.Price, q.ChangePct, last, pct)
	}
	if _, ok := parseTicker([]byte(hubtest.Kline(0, 1, 1))); ok {
		t.Error("a kline was read as a ticker")
	}
}

// quotesAsked is a fake GetQuotes: it counts its calls and answers each symbol with its call's number.
type quotesAsked struct {
	mu    sync.Mutex
	calls [][]string
}

func (q *quotesAsked) get(_ context.Context, syms []string) map[string]providers.Quote {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls = append(q.calls, slices.Clone(syms))
	out := map[string]providers.Quote{}
	for _, s := range syms {
		out[s] = providers.Quote{Price: float64(len(q.calls)), ChangePct: 1}
	}
	return out
}

func (q *quotesAsked) count() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.calls)
}

// Two shells and a page with 30 Nasdaq symbols between them, some in two of them: one request every 5
// seconds for all of them.
func TestQuotesArePolledInOneBatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		qa := &quotesAsked{}
		h := New(Options{Quotes: qa.get})
		defer shut(t, h)
		var syms []string
		for i := range 30 {
			syms = append(syms, "US:S"+string(rune('A'+i%26))+string(rune('A'+i/26)))
		}
		var gs []*got
		for k, part := range [][]string{syms[:15], syms[10:25], syms[20:]} {
			for _, s := range part {
				g := &got{}
				h.Subscribe(Sub{Symbol: s, Kind: QuoteKind}, providers.PriorityWatchlist, g.add)
				if k == 0 {
					gs = append(gs, g)
				}
			}
		}
		synctest.Wait()
		time.Sleep(quoteEvery*3 + time.Second)
		synctest.Wait()
		if n := qa.count(); n != 4 { // at once, then each 5 seconds
			t.Errorf("%d requests in 16 s, want 4", n)
		}
		qa.mu.Lock()
		if got := qa.calls[len(qa.calls)-1]; len(got) != 30 {
			t.Errorf("the last request asked for %d symbols, want 30", len(got))
		}
		qa.mu.Unlock()
		last := gs[0].all()
		if len(last) == 0 || last[0].State != live.Polling {
			t.Fatalf("the first update is %+v, want Polling", last)
		}
		if q := last[len(last)-1].Quote; q == nil || q.Price != 4 {
			t.Errorf("the last quote is %+v", q)
		}
	})
}

// Quotes that keep joining don't hold the batch back: the first round is quoteGather after the first joined,
// however many join after it.
func TestJoiningQuotesDontDelayTheBatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		qa := &quotesAsked{}
		h := New(Options{Quotes: qa.get})
		defer shut(t, h)
		for i := range 10 { // one each 30 ms, for 300 ms
			h.Subscribe(Sub{Symbol: "US:J" + string(rune('A'+i)), Kind: QuoteKind}, providers.PriorityWatchlist, (&got{}).add)
			time.Sleep(30 * time.Millisecond)
			synctest.Wait()
			if i == 3 && qa.count() == 0 {
				t.Fatalf("nothing was asked %v after the first joined", 4*30*time.Millisecond)
			}
		}
	})
}

// A quote that joins a batch that runs is asked for on its own after quoteGather; the others wait for their
// round: a list that scrolls asks for the rows that came into view, not again for all of them.
func TestAJoinedQuoteIsAskedAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		qa := &quotesAsked{}
		h := New(Options{Quotes: qa.get})
		defer shut(t, h)
		h.Subscribe(Sub{Symbol: "US:AA", Kind: QuoteKind}, providers.PriorityWatchlist, (&got{}).add)
		h.Subscribe(Sub{Symbol: "US:BB", Kind: QuoteKind}, providers.PriorityWatchlist, (&got{}).add)
		time.Sleep(time.Second)
		synctest.Wait()
		g := &got{}
		h.Subscribe(Sub{Symbol: "US:CC", Kind: QuoteKind}, providers.PriorityWatchlist, g.add)
		time.Sleep(time.Second)
		synctest.Wait()
		qa.mu.Lock()
		calls := slices.Clone(qa.calls)
		qa.mu.Unlock()
		if len(calls) != 2 || !slices.Equal(calls[1], []string{"US:CC"}) {
			t.Fatalf("asked %v, want [US:AA US:BB] then [US:CC]", calls)
		}
		if all := g.all(); len(all) == 0 || all[len(all)-1].Quote == nil {
			t.Errorf("the joined quote got %+v", all)
		}
		time.Sleep(quoteEvery)
		synctest.Wait()
		qa.mu.Lock()
		defer qa.mu.Unlock()
		if n := len(qa.calls); n != 3 || len(qa.calls[2]) != 3 {
			t.Errorf("the round after asked %v, want all three", qa.calls[2:])
		}
	})
}

// dailyBars is a fake Options.Candles: yesterday's bar closed at 98,461.00 and today's is at its last price.
func dailyBars(_ context.Context, _, tf string, _ int) (series.Chart, error) {
	if tf != "1D" {
		return series.Chart{}, errors.New("only daily bars")
	}
	day := time.Now().Unix() / 86400 * 86400
	return series.Chart{Candles: []series.Candle{{Time: day - 86400, Close: 98461}, {Time: day, Close: 97250.5}}}, nil
}

// A Binance symbol's quote comes on its ticker stream, on the hub's combined connection, and nothing is
// polled for it. Its change is the day's, from yesterday's daily close, and not the ticker's rolling 24 hours,
// as tradingview.com's change of BINANCE:BTCUSDT is.
func TestABinanceQuoteIsStreamed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, qa := hubtest.NewBinance(), &quotesAsked{}
		h := New(Options{Dial: dialOf(f), Quotes: qa.get, Candles: dailyBars})
		defer shut(t, h)
		g := &got{}
		sub := h.Subscribe(Sub{Symbol: "BINANCE:BTCUSDT", Provider: "Binance", Kind: QuoteKind}, providers.PriorityWatchlist, g.add)
		synctest.Wait()
		if got := g.states(); !slices.Equal(got, []string{"Connecting", "Streaming"}) {
			t.Fatalf("states %v", got)
		}
		if n := f.PushData("btcusdt@ticker", tickerEvent); n != 1 {
			t.Fatalf("the ticker went to %d connections", n)
		}
		synctest.Wait()
		us := g.all()
		want := (97250.5 - 98461) / 98461 * 100
		if q := us[len(us)-1].Quote; q == nil || q.Price != 97250.5 || q.ChangePct != want || q.PrevClose != 98461 {
			t.Errorf("the quote is %+v, want a change of %v%% from 98,461 (the ticker's 24 hours say -1.23%%)", q, want)
		}
		// The next ticker has the close at once.
		f.PushData("btcusdt@ticker", strings.Replace(tickerEvent, `"c":"97250.50000000"`, `"c":"97000.00000000"`, 1))
		synctest.Wait()
		us = g.all()
		if q := us[len(us)-1].Quote; q == nil || q.Price != 97000 || q.ChangePct != (97000.0-98461)/98461*100 {
			t.Errorf("the next quote is %+v", q)
		}
		time.Sleep(3 * quoteEvery)
		synctest.Wait()
		if qa.count() != 0 {
			t.Errorf("a streamed symbol was polled %d times", qa.count())
		}
		sub.Cancel()
		synctest.Wait()
	})
}

// Rows get a key provider's slots after charts and an alert's first half, in the order they asked (PR 3's
// rule), and a row that loses its slot is polled.
func TestRowsTakeTheSlotsLeft(t *testing.T) {
	s := NewSlots(nil)
	s.Set("alpaca", 3)
	releases := []func(){
		s.Ask("alpaca", "US:AAPL", WantRow),
		s.Ask("alpaca", "US:NVDA", WantRow),
		s.Ask("alpaca", "US:SPY", WantChart),
		s.Ask("alpaca", "US:TSLA", WantRow),
	}
	if got := s.Granted("alpaca"); !slices.Equal(got, []string{"US:SPY", "US:AAPL", "US:NVDA"}) {
		t.Errorf("granted %q", got)
	}
	s.Ask("alpaca", "US:MSFT", WantChart)
	if s.Has("alpaca", "US:NVDA") {
		t.Error("a row kept its slot when a chart asked")
	}
	for _, r := range releases {
		r()
	}
}

// The hub takes a streamed quote's close from the closes it is given, which the polled quotes share: a pair's
// close is asked for once, and not again through Candles.
func TestAStreamSharesTheClosesItIsGiven(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		loads := 0
		closes := &providers.DayCloses{Load: func(ctx context.Context, sym, tf string, n int) (series.Chart, error) {
			loads++
			return dailyBars(ctx, sym, tf, n)
		}}
		closes.Fetch(t.Context(), "BINANCE:BTCUSDT", time.Now())
		candles := 0
		f, qa := hubtest.NewBinance(), &quotesAsked{}
		h := New(Options{Dial: dialOf(f), Quotes: qa.get, Closes: closes, Candles: func(context.Context, string, string, int) (series.Chart, error) {
			candles++
			return series.Chart{}, errors.New("not asked")
		}})
		defer shut(t, h)
		g := &got{}
		sub := h.Subscribe(Sub{Symbol: "BINANCE:BTCUSDT", Provider: "Binance", Kind: QuoteKind}, providers.PriorityWatchlist, g.add)
		synctest.Wait()
		f.PushData("btcusdt@ticker", tickerEvent)
		synctest.Wait()
		us := g.all()
		if q := us[len(us)-1].Quote; q == nil || q.PrevClose != 98461 {
			t.Errorf("the quote is %+v", q)
		}
		if loads != 1 || candles != 0 {
			t.Errorf("the close was asked for %d times by the closes and %d by Candles, want once and none", loads, candles)
		}
		sub.Cancel()
		synctest.Wait()
	})
}

// Tickers wait for the close only while nothing of the day's close is kept. Once the bars have failed, a
// ticker goes out at once with no change while the close is asked for again in the background, however long
// that takes, and the ticker after the close came has the change.
func TestARetriedCloseDoesntHoldTheTickers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var mu sync.Mutex
		loads := 0
		closes := &providers.DayCloses{Load: func(ctx context.Context, sym, tf string, n int) (series.Chart, error) {
			mu.Lock()
			loads++
			first := loads == 1
			mu.Unlock()
			if first {
				return series.Chart{}, errors.New("Binance is resting")
			}
			select { // the retry is slow: it answers only when the test lets it
			case <-release:
			case <-ctx.Done():
				return series.Chart{}, ctx.Err()
			}
			return dailyBars(ctx, sym, tf, n)
		}}
		f, qa := hubtest.NewBinance(), &quotesAsked{}
		h := New(Options{Dial: dialOf(f), Quotes: qa.get, Closes: closes})
		defer shut(t, h)
		g := &got{}
		sub := h.Subscribe(Sub{Symbol: "BINANCE:BTCUSDT", Provider: "Binance", Kind: QuoteKind}, providers.PriorityWatchlist, g.add)
		synctest.Wait()
		tick := func(price string) *providers.Quote {
			t.Helper()
			f.PushData("btcusdt@ticker", strings.Replace(tickerEvent, `"c":"97250.50000000"`, `"c":"`+price+`"`, 1))
			synctest.Wait()
			us := g.all()
			return us[len(us)-1].Quote
		}
		if q := tick("97250.50000000"); q == nil || q.Price != 97250.5 || !math.IsNaN(q.ChangePct) {
			t.Fatalf("after failed bars the quote is %+v, want the price and no change", q)
		}
		time.Sleep(31 * time.Second) // the failure is due to be asked for again
		synctest.Wait()
		if q := tick("97100.00000000"); q == nil || q.Price != 97100 || !math.IsNaN(q.ChangePct) {
			t.Errorf("while the close is asked for again the quote is %+v, want 97,100 at once and no change", q)
		}
		if q := tick("97000.00000000"); q == nil || q.Price != 97000 || !math.IsNaN(q.ChangePct) {
			t.Errorf("the next ticker is %+v, want 97,000 at once", q)
		}
		mu.Lock()
		if loads != 2 {
			t.Errorf("the bars were asked for %d times, want once more for the retry", loads)
		}
		mu.Unlock()
		close(release)
		synctest.Wait()
		if q := tick("96900.00000000"); q == nil || q.Price != 96900 || q.ChangePct != (96900.0-98461)/98461*100 || q.PrevClose != 98461 {
			t.Errorf("after the close came the quote is %+v, want its change from 98,461", q)
		}
		sub.Cancel()
		synctest.Wait()
	})
}

// A quote whose pre-market trade moved is a change to hand out, though the regular close and its change are the
// same: the details panel shows the trade on a line of its own.
func TestAnExtendedTradeIsAChange(t *testing.T) {
	a := providers.Quote{Price: 337.76, ChangePct: 2.75, PrevClose: 328.73, ExtPrice: 337.67, ExtChangePct: -0.03, Session: "pre"}
	b := a
	if !sameQuote(a, b) {
		t.Fatal("the same quote differs")
	}
	b.ExtPrice, b.ExtChangePct = 337.70, -0.02
	if sameQuote(a, b) {
		t.Error("a new pre-market trade is no change")
	}
	b = a
	b.Session = "post"
	if sameQuote(a, b) {
		t.Error("a new session is no change")
	}
}
