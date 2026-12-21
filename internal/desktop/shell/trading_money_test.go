package shell

import (
	"context"
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/paper"
)

// pmBookData is the test's Data with a bid and ask for each symbol it has one of, as GET /api/spread.
type pmBookData struct {
	*fakeData
	books map[string]paper.Price
}

func (d *pmBookData) Spread(_ context.Context, symbol string) (Spread, error) {
	b, ok := d.books[symbol]
	if !ok {
		return Spread{}, context.DeadlineExceeded
	}
	return Spread{Symbol: symbol, Bid: b.Bid, Ask: b.Ask}, nil
}

// pmMoneyShell is a shell whose account is in dollars, trades crypto at 2x and has USDT at 0.998840, holding
// the long of measurements 50.1: 1 BTCUSDT bought at the ask, 45,810.01, the bid 45,810.00.
func pmMoneyShell(t *testing.T) (*testShell, *tradingFake) {
	t.Helper()
	ft := newTradingFake()
	ft.acct.Market = paper.TermsOf
	ft.acct.SetRate("USDT", paper.Rate{Rate: 0.998840, Source: "KRAKEN:USDTUSD"})
	ft.price(btc, 45810.01)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 1}))
	ft.said()
	books := map[string]paper.Price{btc: {Bid: 45810.00, Ask: 45810.01}}
	ts := openTestShellWith(t, btcChart+`}`, &memPrefs{}, image.Pt(1600, 1000), 1, func(f *fakeData, c *Config) {
		c.Trading = ft
		c.Data = &pmBookData{fakeData: f, books: books}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.setPrice(btc, 45810.00) // the chart's last trade, beside the book: a book far from it isn't used
	ft.price(btc, 45810.01)
	ts.settleTrading(t)
	ts.openBottom(tradingTab)
	ts.w.Frame()
	ts.settleTrading(t)
	return ts, ft
}

func pmRound2(v float64) float64 { return math.Round(v*100) / 100 }

// The account's head is TradingView's just after that buy: the long valued at the bid, its margin at 2x in
// dollars, and the funds left for new positions.
func TestPmTheAccountIsInDollarsOnMargin(t *testing.T) {
	ts, _ := pmMoneyShell(t)
	if b := ts.tradingOf().books[btc]; b.Bid != 45810.00 || b.Ask != 45810.01 {
		t.Fatalf("the bid and ask weren't asked for: %+v", b)
	}
	sum := ts.accountSummary()
	if pmRound2(sum.Unrealized) != -0.01 || pmRound2(sum.Margin) != 22878.43 || pmRound2(sum.Available) != 77121.56 || sum.Balance != 100000 {
		t.Errorf("the summary is %+v, want TradingView's −0.01 unrealized, 22,878.43 margin and 77,121.56 available", sum)
	}
	ts.w.Frame()
	for _, want := range []string{"100,000.00 USD", "Account margin", "22,878.43", "Available funds", "77,121.56", "−0.01 USD", "2x"} {
		if _, ok := ts.w.Find(want); !ok {
			t.Errorf("the panel doesn't show %q", want)
		}
	}
	rows := ts.positionRows()
	if len(rows) != 1 || rows[0].Last != 45810.00 || !rows[0].Converted || rows[0].Leverage != 2 || pmRound2(rows[0].Margin) != 22878.43 {
		t.Errorf("the position's row is %+v", rows)
	}
}

// The ticket buys at the ask and sells at the bid, shows the spread between them, the margin the units take
// beside them, and the order's trade value and the available margin in dollars in its grey box.
func TestPmTheTicketHasTheBidAndAsk(t *testing.T) {
	ts, _ := pmMoneyShell(t)
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	ts.w.Frame()
	ts.settleTrading(t)
	ts.w.Frame()
	tk := &ts.tradingOf().ticket
	for _, want := range []string{"Sell", "45,810.00", "Buy", "45,810.01", "0.01", "Trade value (2x)", "45,756.87", "USD", "22,878.44 USD", "Available margin"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(tk.rect) {
			t.Errorf("the ticket doesn't show %q", want)
		}
	}
	// A limit says how far it is from the price its side trades at, in ticks: the ask for a buy, the bid for
	// a sell. The test's chart writes its prices without decimals, so a tick is 1.
	ts.openTicket(btc, paper.Buy, paper.Limit, 45800.01, "")
	ts.w.Frame()
	if got, ok := ts.w.Find("Ask − 10"); !ok || !got.In(tk.rect) {
		t.Errorf("a buy limit 10.00 under the ask doesn't say Ask − 10 (the ticket says %q)", ts.tkOffset(&tk.price))
	}
	ts.openTicket(btc, paper.Sell, paper.Limit, 45811, "")
	ts.w.Frame()
	if got, ok := ts.w.Find("Bid + 1"); !ok || !got.In(tk.rect) {
		t.Errorf("a sell limit 1.00 over the bid doesn't say Bid + 1 (the ticket says %q)", ts.tkOffset(&tk.price))
	}
}

// A fill's history row says which price it took and at what rate its P&L became dollars.
func TestPmTheHistorySaysTheRate(t *testing.T) {
	ts, ft := pmMoneyShell(t)
	ft.price(btc, 45791.05)
	must(t)(ft.Close(context.Background(), btc, 0))
	ts.settleTrading(t)
	rows := ts.historyRows()
	if len(rows) != 2 || pmRound2(rows[0].Realized) != -18.94 || !strings.Contains(rows[0].Note, "USDT at 0.998840") ||
		!strings.Contains(rows[0].Note, "at the last price") {
		t.Errorf("the history is %+v", rows)
	}
}

// At 1280 wide, beside Commission and Reset, every figure of the head shows, inside the panel.
func TestPmEveryHeadFigureShowsAt1280(t *testing.T) {
	ft := twoPositions(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openBottom(tradingTab)
	ts.w.Frame()
	chart := ts.regions.chart
	panel := image.Rect(chart.Min.X, chart.Max.Y, chart.Max.X, 800) // under the chart, as wide, to the window's foot
	for _, want := range []string{paperName, "100,000.00 USD", "Unrealized PnL", "Realized PnL", "Equity", "Account margin", "Available funds", "Margin buffer", "Positions", "Trade history"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(panel) {
			t.Errorf("the panel doesn't show %q in %v (at %v)", want, panel, got)
		}
	}
}

// A book is used while it is fresh and near the last price: an old one, or one 5% away, isn't.
func TestPmAnOldOrFarBookIsntUsed(t *testing.T) {
	ts, _ := pmMoneyShell(t)
	st := ts.tradingOf()
	if q, _ := ts.pmQuote(btc); !q.Quoted() {
		t.Fatalf("the fresh book isn't used: %+v", q)
	}
	st.bookAt[btc] = st.bookAt[btc].Add(-pmBooksLast - time.Second)
	if q, _ := ts.pmQuote(btc); q.Quoted() {
		t.Errorf("an old book is used: %+v", q)
	}
	st.books[btc], st.bookAt[btc] = paper.Price{Bid: 48100, Ask: 48100.5}, ts.cfg.Now()
	if q, _ := ts.pmQuote(btc); q.Quoted() {
		t.Errorf("a book 5%% from the last price is used: %+v", q)
	}
}

// The desktop's Replay Trading counts as the page's replay (web/test/paper-terms.test.mjs has the same
// numbers): an old 2 MES isn't added to, and a sell of 4 at 7,010 closes it and opens 2 short at 5.
func TestPmReplayCountsAsThePage(t *testing.T) {
	a := paper.Fresh(100000)
	a.FeePct, a.Market = 0.05, pmReplayTerms
	a.Positions["CME:MES1!"] = paper.Position{Qty: 2, Avg: 7000}
	if _, err := a.Place(paper.Order{Symbol: "CME:MES1!", Side: paper.Buy, Type: paper.Market, Qty: 1}, 7010, 1, paper.Execution{}.Fresh); err == nil {
		t.Error("the old 2 MES were added to")
	}
	ex, err := a.Place(paper.Order{Symbol: "CME:MES1!", Side: paper.Sell, Type: paper.Market, Qty: 4}, 7010, 2, paper.Execution{}.Fresh)
	if err != nil {
		t.Fatal(err)
	}
	fee := (2*7010 + 2*7010*5) * 0.0005
	if math.Abs(ex[0].Fee-fee) > 1e-9 || math.Abs(ex[0].Realized-(20-fee)) > 1e-9 || ex[0].PointValue != 5 {
		t.Errorf("the crossing fill: %+v", ex[0])
	}
	if p := a.Positions["CME:MES1!"]; p.Qty != -2 || p.Avg != 7010 || p.PointValue != 5 || math.Abs(a.Balance-(100000+20-fee)) > 1e-9 {
		t.Errorf("the short %+v, balance %v", p, a.Balance)
	}
}

// Before USDT's rate has come (dogfood 2026-12-21) the ticket said "no USDT rate" beside Units, and its grey
// box put the trade value in USDT over the available margin in USD. Every amount in it is in the account's
// dollars, the value a dash until the rate comes, and a line says the ticket waits for the rate.
func TestTheTicketWaitsForTheRateInOneCurrency(t *testing.T) {
	ft := newTradingFake()
	ft.acct.Market = paper.TermsOf // in dollars, BTCUSDT in USDT at 2x, with no rate for USDT yet
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	ts.w.Frame()
	ts.settleTrading(t)
	ts.w.Frame()
	tk := &ts.tradingOf().ticket
	for _, tx := range ts.w.Texts() {
		if tx.Bounds.In(tk.rect) && (tx.Text == "USDT" || strings.HasPrefix(tx.Text, "no ")) {
			t.Errorf("the ticket says %q at %v", tx.Text, tx.Bounds)
		}
	}
	for _, want := range []string{"USDT rate", tkRateWaiting, "Trade value (2x)", "USD"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(tk.rect) {
			t.Errorf("the ticket doesn't show %q", want)
		}
	}
}
