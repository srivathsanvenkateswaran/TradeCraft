package shell

import (
	"image"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/paper"
	"tradecraft/internal/series"
)

const aaplOnly = `{"panes":[{"symbol":"US:AAPL","tf":"1h"}],"watchlists":{"Main":["BINANCE:BTCUSDT"]},"activeWatchlist":"Main"}`

func ticketShellAt(t *testing.T, at time.Time, quotes map[string]Quote) *testShell {
	t.Helper()
	return ticketShellWith(t, at, aaplOnly, nil, quotes)
}

// ticketShellWith is ticketShellAt with layout's charts, which show bars when it isn't nil.
func ticketShellWith(t *testing.T, at time.Time, layout string, bars []series.Candle, quotes map[string]Quote) *testShell {
	t.Helper()
	ft := newTradingFake()
	ts := openTestShellWith(t, layout, &memPrefs{}, image.Pt(1280, 800), 1, func(fd *fakeData, c *Config) {
		if bars != nil {
			fd.bars = bars
		}
		c.Trading = ft
		c.Now = func() time.Time { return at }
		fd.quotes = func(syms []string) (map[string]Quote, error) {
			out := map[string]Quote{}
			for _, s := range syms {
				if q, ok := quotes[s]; ok {
					out[s] = q
				}
			}
			return out, nil
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleTrading(t)
	return ts
}

// On a weekend a US stock's ticket says that its order waits for the next session, as TradingView's paper
// account holds it; on a weekday's regular hours it says nothing of the kind.
func TestTheTicketSaysAClosedMarketsOrderWaits(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	ts := ticketShellAt(t, time.Date(2026, 12, 19, 12, 0, 0, 0, ny), nil)
	ts.openTicket("US:AAPL", paper.Buy, paper.Market, 0, "")
	ts.w.Frame()
	if got := ts.ticketWaits(); got != ticketWaitsMarket {
		t.Fatalf("the ticket says %q, want %q", got, ticketWaitsMarket)
	}
	drawn := false
	for _, x := range ts.w.Texts() {
		drawn = drawn || strings.HasPrefix(x.Text, "The market is closed:") && x.Bounds.In(ts.tradingOf().ticket.rect)
	}
	if !drawn {
		t.Errorf("the ticket doesn't show that the order waits")
	}
	ts.openTicket("US:AAPL", paper.Buy, paper.Limit, 300, "")
	ts.w.Frame()
	if got := ts.ticketWaits(); got != ticketWaitsOrder {
		t.Errorf("a limit's ticket says %q, want %q", got, ticketWaitsOrder)
	}
	ts.openTicket("BINANCE:BTCUSDT", paper.Buy, paper.Market, 0, "")
	if got := ts.ticketWaits(); got != "" {
		t.Errorf("a crypto ticket says %q on a weekend", got)
	}

	open := ticketShellAt(t, time.Date(2026, 12, 21, 11, 0, 0, 0, ny), nil)
	open.openTicket("US:AAPL", paper.Buy, paper.Market, 0, "")
	if got := open.ticketWaits(); got != "" {
		t.Errorf("in regular hours the ticket says %q", got)
	}
}

// In the pre-market the ticket's price is the pre-market trade that the order fills at, also for a stock in no
// watchlist on a chart without extended hours: the ticket asks for its quote.
func TestAPreMarketTicketHasTheExtendedTrade(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	q := aaplPreMarket
	q.Fresh = nasdaqLive
	ts := ticketShellAt(t, time.Date(2026, 12, 21, 7, 5, 0, 0, ny), map[string]Quote{"US:AAPL": q})
	ts.setPrice("US:AAPL", aaplPreMarket.Price) // the chart's regular session ends on Friday's close
	ts.openTicket("US:AAPL", paper.Buy, paper.Market, 0, "")
	end := time.Now().Add(5 * time.Second)
	for {
		ts.w.Frame()
		ts.settleTrading(t)
		if p, _ := ts.tradingPrice("US:AAPL"); p == 337.67 {
			break
		}
		if time.Now().After(end) {
			p, ok := ts.tradingPrice("US:AAPL")
			t.Fatalf("the ticket's price is %v (%v), want the pre-market trade 337.67", p, ok)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := ts.ticketWaits(); got != "" {
		t.Errorf("a pre-market ticket says %q", got)
	}
	if first, second := ts.submitWords(); !strings.Contains(first+second, "MARKET") {
		t.Errorf("the button says %q %q", first, second)
	}
}

// At 09:30, before the chart has a bar of the session, the ticket's price is the quote's trade, which the engine
// fills at (engine.priceOf), not Friday's close that the chart ends on; with Nasdaq still in its pre-market,
// the pre-market trade.
func TestATicketAtTheOpenHasTheSessionsTrade(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	at := time.Date(2026, 12, 21, 9, 30, 10, 0, ny)
	for _, c := range []struct {
		q    Quote
		want float64
	}{
		{Quote{Price: 337.76, ExtPrice: 345, Session: "pre", Fresh: nasdaqLive}, 345},
		{Quote{Price: 339.05, Fresh: nasdaqLive}, 339.05},
	} {
		ts := ticketShellAt(t, at, map[string]Quote{"US:AAPL": c.q})
		ts.setPrice("US:AAPL", 337.76) // the chart's last bar, Friday's close
		ts.openTicket("US:AAPL", paper.Buy, paper.Market, 0, "")
		end := time.Now().Add(5 * time.Second)
		for {
			ts.w.Frame()
			ts.settleTrading(t)
			if p, _ := ts.tradingPrice("US:AAPL"); p == c.want {
				break
			}
			if time.Now().After(end) {
				p, _ := ts.tradingPrice("US:AAPL")
				t.Fatalf("with %+v the ticket's price is %v, want %v", c.q, p, c.want)
			}
			time.Sleep(5 * time.Millisecond)
		}
		if got := ts.ticketWaits(); got != "" {
			t.Errorf("with %+v the ticket says %q", c.q, got)
		}
	}
}

// In the pre-market with no trade from Nasdaq yet the market order waits, and the ticket says so.
func TestAPreMarketTicketWithNoTradeSaysItWaits(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	ts := ticketShellAt(t, time.Date(2026, 12, 21, 4, 1, 0, 0, ny), map[string]Quote{"US:AAPL": {Price: 337.76}})
	ts.openTicket("US:AAPL", paper.Buy, paper.Market, 0, "")
	end := time.Now().Add(5 * time.Second)
	for ts.ticketWaits() != ticketWaitsTrade {
		if time.Now().After(end) {
			t.Fatalf("the ticket says %q, want %q", ts.ticketWaits(), ticketWaitsTrade)
		}
		ts.w.Frame()
		ts.settleTrading(t)
		time.Sleep(5 * time.Millisecond)
	}
}

var nasdaqLive = series.Freshness{Kind: series.Live, Source: "Nasdaq"}

// At the open with a quote of another source than Nasdaq, whose trade the engine doesn't ask for, the ticket
// has the quote's price and says the order may wait.
func TestATicketAtTheOpenWithAnotherSourcesQuoteMayWait(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	q := Quote{Price: 339.05, Fresh: series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Yahoo"}}
	ts := ticketShellAt(t, time.Date(2026, 12, 21, 9, 30, 10, 0, ny), map[string]Quote{"US:AAPL": q})
	ts.setPrice("US:AAPL", 337.76)
	ts.openTicket("US:AAPL", paper.Buy, paper.Market, 0, "")
	end := time.Now().Add(5 * time.Second)
	for ts.ticketWaits() != ticketMayWait {
		if time.Now().After(end) {
			t.Fatalf("the ticket says %q, want %q", ts.ticketWaits(), ticketMayWait)
		}
		ts.w.Frame()
		ts.settleTrading(t)
		time.Sleep(5 * time.Millisecond)
	}
}

// A daily chart whose last bar is today's tells that the session has traded: the ticket goes by the live price,
// not the quote. One whose last bar is Friday's says it hasn't yet. Without a chart that tells, the session's
// first minutes are taken to have no trade, and the rest of it to have one.
func TestBeforeTheFirstBarByADailyChartOrTheClock(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	at := time.Date(2026, 12, 21, 11, 0, 0, 0, ny)
	daily := `{"panes":[{"symbol":"US:AAPL","tf":"1D"}],"watchlists":{"Main":["BINANCE:BTCUSDT"]},"activeWatchlist":"Main"}`
	friday := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC).Unix()
	monday := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC).Unix()
	today := []series.Candle{{Time: friday, Open: 1, High: 1, Low: 1, Close: 337.76}, {Time: monday, Open: 340, High: 342, Low: 339, Close: 341}}
	if ts := ticketShellWith(t, at, daily, today, nil); ts.beforeFirstBar("US:AAPL") {
		t.Errorf("a daily chart with today's bar is taken to have no trade yet")
	}
	if ts := ticketShellWith(t, at, daily, today[:1], nil); !ts.beforeFirstBar("US:AAPL") {
		t.Errorf("a daily chart that ends on Friday is taken to have traded today")
	}
	weekly := `{"panes":[{"symbol":"US:AAPL","tf":"1W"}],"watchlists":{"Main":["BINANCE:BTCUSDT"]},"activeWatchlist":"Main"}`
	if ts := ticketShellWith(t, at, weekly, today[:1], nil); ts.beforeFirstBar("US:AAPL") {
		t.Errorf("at 11:00 with a weekly chart the session is taken to have no trade yet")
	}
	if ts := ticketShellWith(t, time.Date(2026, 12, 21, 9, 30, 30, 0, ny), weekly, today[:1], nil); !ts.beforeFirstBar("US:AAPL") {
		t.Errorf("at 09:30:30 with a weekly chart the session is taken to have traded")
	}
}
