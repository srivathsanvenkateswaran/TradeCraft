package providers

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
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

// The watchlist's change is from the chart's own daily bars, as the 1D legend's is: SPY went ex-dividend on
// Friday, so Nasdaq's previous close (716.8035) is Thursday's less the dividend, and the change from it, +1.48%,
// is not the +1.15% (from 719.14) of tradingview.com and of the chart. The first request has no change yet
// and asks for the bars in the background; the next has the bars' change.
func TestAnExtendedQuoteChangesFromTheChartsDailyBars(t *testing.T) {
	resetState()
	loads := 0
	withSessionCloses(t, func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
		if symbol != "US:SPY" || tf != "1D" { // the reply's other rows
			return series.Chart{}, errors.New("unexpected " + symbol + " " + tf)
		}
		loads++
		return series.Chart{Symbol: symbol, Candles: []series.Candle{{Time: 1765929600, Close: 696.15}, {Time: 1766016000, Close: 719.14}, {Time: 1766102400, Close: 727.39}}}, nil
	})
	setHandler(nasdaqWatchlist(nasdaqPreMarket))
	first := GetQuotes(context.Background(), []string{"US:SPY"})["US:SPY"]
	if !near(first.Price, 727.39) || !math.IsNaN(first.ChangePct) || first.PrevClose != 0 || !near(first.ExtPrice, 731.4459) {
		t.Errorf("the first quote is %+v, want the regular close, no change yet, and the pre-market price", first)
	}
	deadline := time.Now().Add(5 * time.Second)
	for sessCloses.Busy() > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	got := GetQuotes(context.Background(), []string{"US:SPY"})["US:SPY"]
	if !near(got.Price, 727.39) || !near(got.PrevClose, 719.14) || !near(got.ChangePct, 8.25/719.14*100) {
		t.Errorf("SPY is %+v, want 727.39 +1.15%% from 719.14", got)
	}
	if !near(got.ExtPrice, 731.4459) || !near(got.ExtChangePct, 4.0559/727.39*100) || got.Session != "pre" {
		t.Errorf("SPY's pre-market is %v %v%% %q", got.ExtPrice, got.ExtChangePct, got.Session)
	}
	if loads != 1 {
		t.Errorf("SPY's bars were asked for %d times, want once", loads)
	}
	// The screener's quotes read the bars that the watchlist has, and don't ask for any.
	live, _ := nasdaqLiveQuotes(context.Background(), []string{"SPY"}, "etf")
	if q := live["SPY"]; !near(q.ChangePct, 8.25/719.14*100) {
		t.Errorf("the screener's SPY is %+v, want the bars' change", q)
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
