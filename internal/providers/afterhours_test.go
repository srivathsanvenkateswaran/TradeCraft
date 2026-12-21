package providers

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

// nasdaqPreMarket is Nasdaq's watchlist reply at 07:04 New York on Monday 21 Dec 2026, pre-market: lastSalePrice
// is the pre-market trade, netChange is from Friday's regular close (337.76), previousClosePrice is Thursday's
// close (SPY's less the dividend that went ex on Friday), measured.
const nasdaqPreMarket = `{"data":[` +
	`{"symbol":"AAPL","lastSalePrice":"$337.7979","netChange":"+0.0379","percentageChange":"+0.01%","volume":"146,212,119","previousClosePrice":328.7300,"marketStatus":"Pre Market"},` +
	`{"symbol":"NVDA","lastSalePrice":"$143.77","netChange":"+2.55","percentageChange":"+1.81%","volume":"380,979,974","previousClosePrice":137.7700,"marketStatus":"Pre Market"},` +
	`{"symbol":"TSLA","lastSalePrice":"$401.40","netChange":"+8.07","percentageChange":"+2.05%","volume":"57,381,647","previousClosePrice":376.0300,"marketStatus":"Pre Market"},` +
	`{"symbol":"SPY","lastSalePrice":"$731.4459","netChange":"+4.0559","percentageChange":"+0.56%","volume":"101,760,999","previousClosePrice":716.8035,"marketStatus":"Pre Market"}]}`

func nasdaqWatchlist(body string) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.nasdaq.com" && r.URL.Path == "/api/quote/watchlist" {
			return status(r, 200, body), nil
		}
		return status(r, 404, `{}`), nil
	}
}

// withSessionCloses has the regular closes come from load for the test.
func withSessionCloses(t *testing.T, load func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)) {
	t.Helper()
	was := sessCloses
	sessCloses = &SessionCloses{Load: load}
	t.Cleanup(func() { sessCloses = was })
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// Pre-market, a US stock's quote is the regular session's: Friday's close and its change from Thursday's, as
// tradingview.com's watchlist has them at the same moment (AAPL 337.76 +9.03 +2.75%, NVDA 141.22 +2.50%, TSLA
// 393.33 +4.60%), and the pre-market trade separately, with its change from the regular close.
func TestAPreMarketQuoteIsTheRegularSessions(t *testing.T) {
	resetState()
	withSessionCloses(t, nil) // no bars: Nasdaq's own close before
	setHandler(nasdaqWatchlist(nasdaqPreMarket))
	got, err := nasdaqLiveQuotes(context.Background(), []string{"AAPL", "NVDA", "TSLA"}, "stocks")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		sym              string
		price, prev, pct float64
		ext, extPct      float64
	}{
		{"AAPL", 337.76, 328.73, 9.03 / 328.73 * 100, 337.7979, 0.0379 / 337.76 * 100},
		{"NVDA", 141.22, 137.77, 3.45 / 137.77 * 100, 143.77, 2.55 / 141.22 * 100},
		{"TSLA", 393.33, 376.03, 17.30 / 376.03 * 100, 401.40, 8.07 / 393.33 * 100},
	} {
		q := got[c.sym]
		if !near(q.Price, c.price) || !near(q.PrevClose, c.prev) || !near(q.ChangePct, c.pct) {
			t.Errorf("%s is %.4f from %.4f (%.4f%%), want the regular close %.2f from %.2f (%.4f%%)", c.sym, q.Price, q.PrevClose, q.ChangePct, c.price, c.prev, c.pct)
		}
		if !near(q.ExtPrice, c.ext) || !near(q.ExtChangePct, c.extPct) || q.Session != "pre" {
			t.Errorf("%s's pre-market is %v %v%% %q, want %v %v%% \"pre\"", c.sym, q.ExtPrice, q.ExtChangePct, q.Session, c.ext, c.extPct)
		}
		if q.Last() != q.ExtPrice {
			t.Errorf("%s's last trade is %v, want the pre-market one %v", c.sym, q.Last(), q.ExtPrice)
		}
	}
	if math.Abs(got["AAPL"].ChangePct-2.75) > 0.005 {
		t.Errorf("AAPL reads %.2f%%, TradingView 2.75%%", got["AAPL"].ChangePct)
	}
}

// atNY has the quotes' clock say the given New York time.
func atNY(t *testing.T, y int, m time.Month, d, h, mi int) time.Time {
	t.Helper()
	at := time.Date(y, m, d, h, mi, 0, 0, newYork)
	quoteNow = func() time.Time { return at }
	t.Cleanup(func() { quoteNow = time.Now })
	return at
}

// stamp is a daily bar's time for a date.
func stamp(y int, m time.Month, d int) int64 { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() }

// waitCloses waits until the closes asked for have come.
func waitCloses() {
	deadline := time.Now().Add(5 * time.Second)
	for sessCloses.Busy() > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}

// barsOf answers each symbol's daily bars from m, and counts the requests.
func barsOf(m map[string][]series.Candle, loads map[string]int) func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	var mu sync.Mutex
	return func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
		mu.Lock()
		defer mu.Unlock()
		if loads != nil {
			loads[symbol]++
		}
		bars, ok := m[symbol]
		if !ok || tf != "1D" {
			return series.Chart{}, errors.New("no bars of " + symbol)
		}
		return series.Chart{Symbol: symbol, Candles: bars}, nil
	}
}

// The watchlist's change is from the chart's own daily bars, as the 1D legend's is: SPY went ex-dividend on
// Friday, so Nasdaq's previous close (716.8035) is Thursday's less the dividend, and the change from it, +1.48%,
// is not the +1.15% (from 719.14) of tradingview.com and of the chart. The first request has no change yet
// and asks for the bars in the background; the next has the bars' change.
func TestAnExtendedQuoteChangesFromTheChartsDailyBars(t *testing.T) {
	resetState()
	atNY(t, 2026, 12, 21, 7, 4)
	loads := map[string]int{}
	withSessionCloses(t, barsOf(map[string][]series.Candle{"US:SPY": {
		{Time: stamp(2026, 12, 16), Close: 696.15}, {Time: stamp(2026, 12, 17), Close: 719.14}, {Time: stamp(2026, 12, 18), Close: 727.39}}}, loads))
	setHandler(nasdaqWatchlist(nasdaqPreMarket))
	first := GetQuotes(context.Background(), []string{"US:SPY"})["US:SPY"]
	if !near(first.Price, 727.39) || !math.IsNaN(first.ChangePct) || first.PrevClose != 0 || !near(first.ExtPrice, 731.4459) {
		t.Errorf("the first quote is %+v, want the regular close, no change yet, and the pre-market price", first)
	}
	waitCloses()
	got := GetQuotes(context.Background(), []string{"US:SPY"})["US:SPY"]
	if !near(got.Price, 727.39) || !near(got.PrevClose, 719.14) || !near(got.ChangePct, 8.25/719.14*100) {
		t.Errorf("SPY is %+v, want 727.39 +1.15%% from 719.14", got)
	}
	if !near(got.ExtPrice, 731.4459) || !near(got.ExtChangePct, 4.0559/727.39*100) || got.Session != "pre" {
		t.Errorf("SPY's pre-market is %v %v%% %q", got.ExtPrice, got.ExtChangePct, got.Session)
	}
	if loads["US:SPY"] != 1 {
		t.Errorf("SPY's bars were asked for %d times, want once", loads["US:SPY"])
	}
	// The screener's quotes read the bars that the watchlist has, and don't ask for any.
	live, _ := nasdaqLiveQuotes(context.Background(), []string{"SPY"}, "etf")
	if q := live["SPY"]; !near(q.ChangePct, 8.25/719.14*100) {
		t.Errorf("the screener's SPY is %+v, want the bars' change", q)
	}
}

// A stock that goes ex-dividend today: Nasdaq takes the dividend off Friday's close (QQQ's 676.7188 for the
// 677.90 of its daily bar), so no bar has the regular close. The change is from the last bar before today,
// as tradingview.com's is (676.72 −1.18 −0.17%, 21 Dec 2026 pre-market), not from Nasdaq's previous close,
// Thursday's 667.39 (+1.40%).
func TestAnExDividendStockChangesFromItsLastBar(t *testing.T) {
	resetState()
	atNY(t, 2026, 12, 21, 8, 30)
	withSessionCloses(t, barsOf(map[string][]series.Candle{"US:QQQ": {
		{Time: stamp(2026, 12, 17), Close: 667.39}, {Time: stamp(2026, 12, 18), Close: 677.90}}}, nil))
	setHandler(nasdaqWatchlist(`{"data":[{"symbol":"QQQ","lastSalePrice":"$679.18","netChange":"+2.4612","percentageChange":"+0.36%","volume":"1","previousClosePrice":667.3900,"marketStatus":"Pre Market"}]}`))
	GetQuotes(context.Background(), []string{"US:QQQ"})
	waitCloses()
	q := GetQuotes(context.Background(), []string{"US:QQQ"})["US:QQQ"]
	if !near(q.Price, 676.7188) || !near(q.PrevClose, 677.90) || math.Abs(q.ChangePct-(-0.174)) > 0.001 {
		t.Errorf("QQQ is %v from %v (%v%%), want 676.7188 −0.17%% from 677.90", q.Price, q.PrevClose, q.ChangePct)
	}
}

// Bars that are asked for again keep the change the quote had: QQQ's went null every 30 seconds while its bars
// were asked for again, and the rows blinked "—". Only a symbol whose bars were never asked for has no change.
func TestARetryKeepsTheChange(t *testing.T) {
	resetState()
	at := atNY(t, 2026, 12, 21, 7, 4)
	loads := map[string]int{}
	withSessionCloses(t, barsOf(map[string][]series.Candle{}, loads)) // the bars fail
	setHandler(nasdaqWatchlist(nasdaqPreMarket))
	if q := GetQuotes(context.Background(), []string{"US:AAPL"})["US:AAPL"]; !math.IsNaN(q.ChangePct) {
		t.Errorf("never asked for, AAPL has the change %v", q.ChangePct)
	}
	want := 9.03 / 328.73 * 100 // from Nasdaq's previous close, while the bars fail
	for i, after := range []time.Duration{0, sessionRetry + time.Second, 2*sessionRetry + 2*time.Second} {
		now := at.Add(after)
		quoteNow = func() time.Time { return now }
		waitCloses()
		if q := GetQuotes(context.Background(), []string{"US:AAPL"})["US:AAPL"]; !near(q.ChangePct, want) {
			t.Errorf("poll %d, %v on: AAPL's change is %v, want %v", i, after, q.ChangePct, want)
		}
	}
	waitCloses()
	if loads["US:AAPL"] < 2 {
		t.Errorf("failed bars were asked for %d times, want again after %v", loads["US:AAPL"], sessionRetry)
	}
}

// Bars are kept for the session that was the newest when they came: a low-priced stock that closes Monday where it
// closed Friday (2.15) doesn't take Friday's change from Monday-morning bars in Monday's post-market.
func TestBarsAreOfTheirSession(t *testing.T) {
	resetState()
	atNY(t, 2026, 12, 21, 7, 0)
	bars := map[string][]series.Candle{"US:LOW": {{Time: stamp(2026, 12, 17), Close: 2.10}, {Time: stamp(2026, 12, 18), Close: 2.15}}}
	loads := map[string]int{}
	withSessionCloses(t, barsOf(bars, loads))
	pre := `{"data":[{"symbol":"LOW","lastSalePrice":"$2.17","netChange":"+0.02","volume":"1","previousClosePrice":2.10,"marketStatus":"Pre Market"}]}`
	setHandler(nasdaqWatchlist(pre))
	GetQuotes(context.Background(), []string{"US:LOW"})
	waitCloses()
	if q := GetQuotes(context.Background(), []string{"US:LOW"})["US:LOW"]; !near(q.PrevClose, 2.10) {
		t.Fatalf("Monday morning LOW's close before is %v, want Thursday's 2.10", q.PrevClose)
	}
	// Monday closes at 2.15 too; the bars don't have Monday's yet.
	atNY(t, 2026, 12, 21, 17, 0)
	setHandler(nasdaqWatchlist(`{"data":[{"symbol":"LOW","lastSalePrice":"$2.16","netChange":"+0.01","volume":"1","previousClosePrice":2.15,"marketStatus":"After Hours"}]}`))
	if q := GetQuotes(context.Background(), []string{"US:LOW"})["US:LOW"]; !near(q.PrevClose, 2.15) || !near(q.ChangePct, 0) {
		t.Errorf("Monday evening LOW is %v from %v (%v%%), want 0%% from Friday's 2.15", q.Price, q.PrevClose, q.ChangePct)
	}
	waitCloses()
	if loads["US:LOW"] != 2 {
		t.Errorf("the bars were asked for %d times, want again for Monday's session", loads["US:LOW"])
	}
}

// A closed market's figures are the post-market trade's when the net change is from the session's close, which the
// kept bars say: a stock that closed Friday where it closed Thursday (2.15) and traded at 2.20 after hours is 2.15
// with 2.20 apart, though Nasdaq's previous close is the regular close too.
func TestAClosedMarketReadsTheSessionsBar(t *testing.T) {
	resetState()
	atNY(t, 2026, 12, 19, 12, 0) // Saturday
	withSessionCloses(t, barsOf(map[string][]series.Candle{"US:LOW": {{Time: stamp(2026, 12, 17), Close: 2.15}, {Time: stamp(2026, 12, 18), Close: 2.15}}}, nil))
	setHandler(nasdaqWatchlist(`{"data":[{"symbol":"LOW","lastSalePrice":"$2.20","netChange":"+0.05","volume":"1","previousClosePrice":2.15,"marketStatus":"Closed"}]}`))
	sessCloses.Start("US:LOW", 2.15, quoteNow())
	waitCloses()
	q := GetQuotes(context.Background(), []string{"US:LOW"})["US:LOW"]
	if !near(q.Price, 2.15) || !near(q.ExtPrice, 2.20) || q.Session != "post" || !near(q.ChangePct, 0) {
		t.Errorf("LOW on Saturday is %+v, want 2.15 0%% and 2.20 after hours", q)
	}
}

// After the close the same holds, the trade after hours apart; in regular hours, and for a reply that says no
// session, the quote is as Nasdaq sends it. A "Closed" market whose net change is from the close before
// (Nasdaq's own previous close) is the regular session's figures; one whose net change is from a newer close
// carries the last post-market trade.
func TestQuoteSessions(t *testing.T) {
	for _, c := range []struct {
		name, row       string
		price, pct, ext float64
		session         string
	}{
		{"regular", `"lastSalePrice":"$337.76","netChange":"+9.03","percentageChange":"+2.75%","previousClosePrice":328.73,"marketStatus":"Market Open"`, 337.76, 9.03 / 328.73 * 100, 0, ""},
		{"no status", `"lastSalePrice":"$337.76","netChange":"+9.03","percentageChange":"+2.75%"`, 337.76, 9.03 / 328.73 * 100, 0, ""},
		{"after hours", `"lastSalePrice":"$336.85","netChange":"-0.91","percentageChange":"-0.27%","previousClosePrice":328.73,"marketStatus":"After Hours"`, 337.76, 9.03 / 328.73 * 100, 336.85, "post"},
		{"closed, post-market trade", `"lastSalePrice":"$336.85","netChange":"-0.91","percentageChange":"-0.27%","previousClosePrice":328.73,"marketStatus":"Closed"`, 337.76, 9.03 / 328.73 * 100, 336.85, "post"},
		{"closed, regular figures", `"lastSalePrice":"$337.76","netChange":"+9.03","percentageChange":"+2.75%","previousClosePrice":328.73,"marketStatus":"Closed"`, 337.76, 9.03 / 328.73 * 100, 0, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			resetState()
			withSessionCloses(t, nil)
			setHandler(nasdaqWatchlist(`{"data":[{"symbol":"AAPL","volume":"1",` + c.row + `}]}`))
			got, err := nasdaqLiveQuotes(context.Background(), []string{"AAPL"}, "stocks")
			if err != nil {
				t.Fatal(err)
			}
			q := got["AAPL"]
			if !near(q.Price, c.price) || math.Abs(q.ChangePct-c.pct) > 1e-6 || !near(q.ExtPrice, c.ext) || q.Session != c.session {
				t.Errorf("got %v %v%% ext %v %q, want %v %v%% ext %v %q", q.Price, q.ChangePct, q.ExtPrice, q.Session, c.price, c.pct, c.ext, c.session)
			}
		})
	}
}

// /api/quotes has the extended-hours trade in fields of its own, and none without one.
func TestQuoteJSONHasTheExtendedTrade(t *testing.T) {
	b, _ := json.Marshal(Quote{Price: 337.76, ChangePct: 2.75, PrevClose: 328.73, Volume: 1, ExtPrice: 337.67, ExtChangePct: -0.0266, Session: "pre"})
	if s := string(b); !strings.Contains(s, `"price":337.76`) || !strings.Contains(s, `"extPrice":337.67`) || !strings.Contains(s, `"extChangePct":-0.0266`) || !strings.Contains(s, `"session":"pre"`) {
		t.Errorf("got %s", s)
	}
	b, _ = json.Marshal(Quote{Price: 1, ChangePct: 2, Volume: 3})
	if s := string(b); strings.Contains(s, "ext") || strings.Contains(s, "session") {
		t.Errorf("a regular quote has extended fields: %s", s)
	}
}

// A caller that asks once (the CLI's and the MCP server's quote, a new process each time) gets the change: the
// bars that the first answer asked for are waited for. It printed "-" every time in pre-market.
func TestAOneShotQuoteHasTheChange(t *testing.T) {
	resetState()
	atNY(t, 2026, 12, 21, 7, 4)
	withSessionCloses(t, barsOf(map[string][]series.Candle{"US:SPY": {
		{Time: stamp(2026, 12, 17), Close: 719.14}, {Time: stamp(2026, 12, 18), Close: 727.39}}}, nil))
	setHandler(nasdaqWatchlist(nasdaqPreMarket))
	q := GetQuotesOnce(context.Background(), []string{"US:SPY"})["US:SPY"]
	if !near(q.ChangePct, 8.25/719.14*100) || !near(q.ExtPrice, 731.4459) {
		t.Errorf("a one-shot SPY is %+v, want +1.15%% and the pre-market trade", q)
	}
}

// A paper order's trade outside the 1m bars is Nasdaq's only when Nasdaq's status names the session the tables
// say the market is in: at 04:00 a "Closed" reply's after-hours print is Friday's, 56 hours old.
func TestASessionTradeIsOfTheSessionNasdaqNames(t *testing.T) {
	for _, c := range []struct {
		status string
		want   sessions.State
		price  float64 // 0: none
	}{
		{"Pre Market", sessions.PreMarket, 2.20},
		{"Closed", sessions.PreMarket, 0},
		{"Closed", sessions.PostMarket, 0}, // the post-market that the figures make of "Closed" isn't Nasdaq's word
		{"After Hours", sessions.PostMarket, 2.20},
		{"After Hours", sessions.PreMarket, 0},
		{"Market Open", sessions.Open, 2.20},
		{"Pre Market", sessions.Open, 2.20}, // the open's first seconds
		{"Market Open", sessions.PreMarket, 0},
		{"", sessions.Open, 0},
	} {
		resetState()
		atNY(t, 2026, 12, 21, 7, 0)
		withSessionCloses(t, barsOf(map[string][]series.Candle{"US:LOW": {{Time: stamp(2026, 12, 17), Close: 2.10}, {Time: stamp(2026, 12, 18), Close: 2.15}}}, nil))
		setHandler(nasdaqWatchlist(`{"data":[{"symbol":"LOW","lastSalePrice":"$2.20","netChange":"+0.05","volume":"1","previousClosePrice":2.10,"marketStatus":"` + c.status + `"}]}`))
		p, err := SessionTrade(context.Background(), "US:LOW", c.want)
		if c.price == 0 && err == nil || c.price > 0 && (err != nil || !near(p, c.price)) {
			t.Errorf("status %q in %s: %v, %v; want %v", c.status, c.want, p, err, c.price)
		}
	}
}

func TestQuoteJSONHasTheEnginesMarket(t *testing.T) {
	b, _ := json.Marshal(Quote{Price: 1, Market: "pre"})
	if !strings.Contains(string(b), `"market":"pre"`) {
		t.Errorf("%s", b)
	}
	if b, _ := json.Marshal(Quote{Price: 1}); strings.Contains(string(b), "market") {
		t.Errorf("a quote with no market: %s", b)
	}
}
