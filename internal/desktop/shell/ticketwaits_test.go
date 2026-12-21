package shell

import (
	"image"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/paper"
)

const aaplOnly = `{"panes":[{"symbol":"US:AAPL","tf":"1h"}],"watchlists":{"Main":["BINANCE:BTCUSDT"]},"activeWatchlist":"Main"}`

func ticketShellAt(t *testing.T, at time.Time, quotes map[string]Quote) *testShell {
	t.Helper()
	ft := newTradingFake()
	ts := openTestShellWith(t, aaplOnly, &memPrefs{}, image.Pt(1280, 800), 1, func(fd *fakeData, c *Config) {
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
	ts := ticketShellAt(t, time.Date(2026, 12, 21, 7, 5, 0, 0, ny), map[string]Quote{"US:AAPL": aaplPreMarket})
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
