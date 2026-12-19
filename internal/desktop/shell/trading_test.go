package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
)

// tradingFake is a TradingData in memory: a real paper.Account that fills at the prices the test gives it,
// as the engine does at the hub's, and keeps what it was asked.
type tradingFake struct {
	mu     sync.Mutex
	acct   *paper.Account
	prices map[string]float64
	now    int64
	calls  []string // "place …", "modify <id> …", "cancel <id>", "close <symbol> <qty>", "reverse <symbol>", "reset <initial>", "commission …"
	fail   error    // what the next change answers, once
	// gate, when set, makes Place wait until it is closed; a Place that waits past its context fails.
	gate chan struct{}
	// clock is the time the shell counts an order's time in force from: the wall's unless a test's shell
	// has another.
	clock func() time.Time
	subs  map[int]func(paper.Account, []paper.Execution)
	seq   int
}

func newTradingFake() *tradingFake {
	return &tradingFake{acct: paper.Fresh(0), prices: map[string]float64{}, now: 1_800_000_000_000}
}

func fp(v float64) *float64 { return &v }

func orderText(o paper.Order) string {
	s := fmt.Sprintf("%s %s %s %v", o.Symbol, o.Side, o.Type, o.Qty)
	if o.Price != nil {
		s += fmt.Sprintf(" @%v", *o.Price)
	}
	if o.StopPrice != nil {
		s += fmt.Sprintf(" stop %v", *o.StopPrice)
	}
	if o.Bracket.TakeProfit != nil {
		s += fmt.Sprintf(" tp %v", *o.Bracket.TakeProfit)
	}
	if o.Bracket.StopLoss != nil {
		s += fmt.Sprintf(" sl %v", *o.Bracket.StopLoss)
	}
	if o.CID != "" {
		s += " cid " + o.CID
	}
	return strings.TrimSpace(s)
}

// change makes fn's change as the engine does: on the account, then told to everybody who listens.
func (f *tradingFake) change(call string, fn func(a *paper.Account, at int64) ([]paper.Execution, error)) (paper.Account, error) {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	if err := f.fail; err != nil {
		f.fail = nil
		a := *f.acct.Clone()
		f.mu.Unlock()
		return a, err
	}
	f.now += 1000
	work := f.acct.Clone()
	ex, err := fn(work, f.now)
	if err != nil {
		a := *f.acct.Clone()
		f.mu.Unlock()
		return a, err
	}
	f.acct = work
	a := *f.acct.Clone()
	subs := make([]func(paper.Account, []paper.Execution), 0, len(f.subs))
	for _, fn := range f.subs {
		subs = append(subs, fn)
	}
	f.mu.Unlock()
	for _, fn := range subs {
		fn(*a.Clone(), slices.Clone(ex))
	}
	return a, nil
}

func (f *tradingFake) Account(context.Context) (paper.Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return *f.acct.Clone(), nil
}

func (f *tradingFake) Place(ctx context.Context, o paper.Order) (paper.Account, error) {
	f.mu.Lock()
	gate := f.gate
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			f.mu.Lock()
			f.calls = append(f.calls, "place "+orderText(o)+" (timed out)")
			f.mu.Unlock()
			return paper.Account{}, ctx.Err()
		}
	}
	return f.change("place "+orderText(o), func(a *paper.Account, at int64) ([]paper.Execution, error) {
		// The fake's clock isn't the wall's, which the ticket counts a time in force from: an expiry is as far
		// from the fake's now as it was from the wall's.
		if o.Expiry != 0 {
			now := time.Now()
			if f.clock != nil {
				now = f.clock()
			}
			o.Expiry += at - now.UnixMilli()
		}
		return a.Place(o, f.prices[o.Symbol], at, series.Freshness{})
	})
}

func (f *tradingFake) Modify(_ context.Context, id string, o paper.Order) (paper.Account, error) {
	return f.change("modify "+id+" "+orderText(o), func(a *paper.Account, at int64) ([]paper.Execution, error) {
		if err := a.Modify(id, o); err != nil {
			return nil, err
		}
		sym := ""
		for _, w := range a.Orders {
			if w.ID == id {
				sym = w.Symbol
			}
		}
		return a.Marketable(id, f.prices[sym], at, series.Freshness{}), nil
	})
}

func (f *tradingFake) Cancel(_ context.Context, id string) (paper.Account, error) {
	return f.change("cancel "+id, func(a *paper.Account, _ int64) ([]paper.Execution, error) { return nil, a.Cancel(id) })
}

func (f *tradingFake) Close(_ context.Context, symbol string, qty float64) (paper.Account, error) {
	return f.change(fmt.Sprintf("close %s %v", symbol, qty), func(a *paper.Account, at int64) ([]paper.Execution, error) {
		return a.ClosePosition(symbol, qty, f.prices[symbol], at, series.Freshness{})
	})
}

func (f *tradingFake) Reverse(_ context.Context, symbol string) (paper.Account, error) {
	return f.change("reverse "+symbol, func(a *paper.Account, at int64) ([]paper.Execution, error) {
		return a.Reverse(symbol, f.prices[symbol], at, series.Freshness{})
	})
}

func (f *tradingFake) Reset(_ context.Context, initial float64) (paper.Account, error) {
	return f.change(fmt.Sprintf("reset %v", initial), func(a *paper.Account, _ int64) ([]paper.Execution, error) {
		a.Reset(initial)
		return nil, nil
	})
}

func (f *tradingFake) SetCommission(_ context.Context, c *paper.Commission) (paper.Account, error) {
	call := "commission none"
	if c != nil {
		call = fmt.Sprintf("commission %s %v", c.Kind, c.Value)
	}
	return f.change(call, func(a *paper.Account, _ int64) ([]paper.Execution, error) {
		a.Commission = c
		return nil, nil
	})
}

func (f *tradingFake) Changed(fn func(paper.Account, []paper.Execution)) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.subs == nil {
		f.subs = map[int]func(paper.Account, []paper.Execution){}
	}
	f.seq++
	n := f.seq
	f.subs[n] = fn
	return func() {
		f.mu.Lock()
		delete(f.subs, n)
		f.mu.Unlock()
	}
}

// said is the changes asked for so far, and forgets them.
func (f *tradingFake) said() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.calls
	f.calls = nil
	return out
}

// price sets a symbol's last price.
func (f *tradingFake) price(sym string, px float64) {
	f.mu.Lock()
	f.prices[sym] = px
	f.mu.Unlock()
}

// must is a change that the test's fixture needs to go through.
func must(t *testing.T) func(paper.Account, error) paper.Account {
	return func(a paper.Account, err error) paper.Account {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
}

// aapl is a symbol that no chart and no watchlist of the tests has.
const aapl = "LSE:OFFCHART"

// tradeShell is a shell on stateJSON with ft as its paper account, its first chart loaded. The chart's
// symbol trades at its last close.
func tradeShell(t *testing.T, stateJSON string, ft *tradingFake) *testShell {
	t.Helper()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Trading = ft })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ft.mu.Lock()
	ft.clock = ts.cfg.Now
	ft.mu.Unlock()
	ft.price(ts.shown.Symbol, ts.lastClose())
	ts.settleTrading(t)
	return ts
}

// settleTrading waits for what the shell asked of its account and lays out the frames that take the
// answers.
func (ts *testShell) settleTrading(t *testing.T) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for {
		for ts.tradingOf().pending.Load() > 0 {
			if time.Now().After(end) {
				t.Fatal("the account's answers didn't come")
			}
			time.Sleep(time.Millisecond)
		}
		ts.w.Frame()
		if ts.tradingOf().pending.Load() == 0 {
			ts.w.Frame()
			return
		}
	}
}

// twoPositions is an account long 2 of the chart's symbol at 100 and short 5 US:AAPL at 200, with a
// working limit to sell 1 of the chart's symbol at 150.
func twoPositions(t *testing.T) *tradingFake {
	t.Helper()
	ft := newTradingFake()
	ft.price(btc, 100)
	ft.price(aapl, 200)
	ctx := context.Background()
	must(t)(ft.Place(ctx, paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 2}))
	must(t)(ft.Place(ctx, paper.Order{Symbol: aapl, Side: paper.Sell, Type: paper.Market, Qty: 5}))
	must(t)(ft.Place(ctx, paper.Order{Symbol: btc, Side: paper.Sell, Type: paper.Limit, Price: fp(150), Qty: 1}))
	ft.said()
	return ft
}

// Measurements 2: Trade is an outlined pill 60.8 × 28, 5 under the header's top, right of Settings.
func TestTheTradeButton(t *testing.T) {
	ts := tradeShell(t, btcChart+`}`, newTradingFake())
	r := ts.headerItemRect("trade")
	pill := ts.tradingOf().pill
	if pill.Dy() != 28 || math.Abs(float64(pill.Dx())-60.8) > 2 || pill.Min.Y != 5 {
		t.Fatalf("the pill is at %v, want about 60.8 × 28 at y 5", pill)
	}
	if !pill.In(r) || r.Dy() != 38 {
		t.Errorf("the pill %v isn't in the button's box %v", pill, r)
	}
	if got, ok := ts.w.Find(tradeLabel); !ok || !got.In(pill) {
		t.Errorf("its label is at %v", got)
	}
	if set, ok := ts.w.FindButton("Settings"); !ok || r.Min.X < set.Max.X || r.Max.X > ts.header.dotRect.Min.X {
		t.Errorf("Trade is at %v: want it between Settings (%v) and the sources' dot (%v)", r, set, ts.header.dotRect)
	}
	// A shell without a paper account has no button.
	plain := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	plain.w.Frame()
	if !plain.headerItemRect("trade").Empty() {
		t.Error("a shell without trading has the Trade button")
	}
}

// The button opens the bottom panel on the Trading panel, with the paper account there at once: TradeCraft
// has no other broker to choose (P). A second click closes it.
func TestTradeOpensThePanel(t *testing.T) {
	ts := tradeShell(t, btcChart+`}`, twoPositions(t))
	if ts.bottomOpen() != "" {
		t.Fatalf("the panel is open on %q before anything opened it", ts.bottomOpen())
	}
	r := ts.headerItemRect("trade")
	ts.w.Click(float32(r.Min.X+r.Dx()/2), 19)
	ts.w.Frame()
	if ts.bottomOpen() != tradingTab || ts.regions.panel.Empty() {
		t.Fatalf("after the click the panel shows %q at %v", ts.bottomOpen(), ts.regions.panel)
	}
	for _, want := range []string{"Trading Panel", paperName, "Positions", "Orders", "Order history", "Balance history", "Trade history", "Equity", "Margin buffer"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(ts.regions.panel) {
			t.Errorf("the panel doesn't show %q (at %v)", want, got)
		}
	}
	ts.w.Click(float32(r.Min.X+r.Dx()/2), 19)
	ts.w.Frame()
	if ts.bottomOpen() != "" {
		t.Errorf("a second click left the panel on %q", ts.bottomOpen())
	}
}

// The summary is the account's: the balance is what is realized, the equity adds what the positions gain
// or lose at their last prices.
func TestTheAccountSummary(t *testing.T) {
	ft := twoPositions(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	last := ts.lastClose()
	ts.setPrice(aapl, 190)
	sum := ts.accountSummary()
	unreal := 2*(last-100) + (-5)*(190-200)
	if sum.Balance != 100000 || math.Abs(sum.Unrealized-unreal) > 1e-9 || math.Abs(sum.Equity-(100000+unreal)) > 1e-9 || sum.Realized != 0 {
		t.Fatalf("the summary is %+v, want a balance of 100000 and %v unrealized", sum, unreal)
	}
	// Closing the short at 190 realizes its 50.
	ft.price(aapl, 190)
	must(t)(ft.Close(context.Background(), aapl, 0))
	ts.settleTrading(t)
	if sum := ts.accountSummary(); sum.Balance != 100050 || sum.Realized != 50 {
		t.Errorf("after the close the summary is %+v", sum)
	}
	ts.openBottom(tradingTab)
	ts.w.Frame()
	if _, ok := ts.w.Find("100,050.00 USD"); !ok {
		t.Error("the panel doesn't show the balance 100,050.00")
	}
}

// Positions: a row per position with its side, quantity, average price, last price and P&L; the row's
// close button is one Close.
func TestThePositionsTab(t *testing.T) {
	ft := twoPositions(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openBottom(tradingTab)
	ts.w.Frame()
	p := &ts.tradingOf().panel
	if got := colTitles(p.positions.Cols); !slices.Equal(got, []string{"Symbol", "Side", "Quantity", "Avg fill price", "Take profit", "Stop loss", "Last price", "Unrealized PnL", "Unrealized PnL %",
		"Trade value", "Market value", "Leverage", "Margin", ""}) {
		t.Fatalf("the columns are %q", got)
	}
	rows := ts.positionRows()
	if len(rows) != 2 || rows[0].Symbol != btc || rows[0].Side != "Long" || rows[0].Qty != 2 || rows[1].Symbol != aapl || rows[1].Side != "Short" || rows[1].Qty != 5 {
		t.Fatalf("the rows are %+v", rows)
	}
	b, ok := ts.w.FindButton("Close position " + ticker(aapl))
	if !ok {
		t.Fatal("the short's row has no close button")
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.olPress(t, olConfirmLabel)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "close "+aapl+" 0" {
		t.Fatalf("the close button asked %q", calls)
	}
	if rows := ts.positionRows(); len(rows) != 1 || rows[0].Symbol != btc {
		t.Errorf("after the close the rows are %+v", rows)
	}
}

func colTitles(cols []kit.Col) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Title
	}
	return out
}

// Orders: a row per working order; cancel is one Cancel, and modify opens the ticket on the order.
func TestTheOrdersTab(t *testing.T) {
	ft := twoPositions(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openBottom(tradingTab)
	ts.showTradingTab(tabOrders)
	ts.w.Frame()
	rows := ts.orderRows()
	if len(rows) != 1 || rows[0].Symbol != btc || rows[0].Type != paper.Limit || *rows[0].Price != 150 {
		t.Fatalf("the rows are %+v", rows)
	}
	id := rows[0].ID
	b, ok := ts.w.FindButton("Modify order " + id)
	if !ok {
		t.Fatal("the order's row has no modify button")
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.w.Frame()
	if tk := &ts.tradingOf().ticket; !tk.open || tk.modify != id || tk.symbol != btc || tk.price.Text() != ts.priceText(btc, 150) {
		t.Fatalf("modify opened the ticket %+v on %q at %q", tk.open, tk.modify, tk.price.Text())
	}
	ts.closeTicket()
	ts.w.Frame()
	b, ok = ts.w.FindButton("Cancel order " + id)
	if !ok {
		t.Fatal("the order's row has no cancel button")
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.olPress(t, olConfirmLabel)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "cancel "+id {
		t.Fatalf("the cancel button asked %q", calls)
	}
	if rows := ts.orderRows(); len(rows) != 0 {
		t.Errorf("after the cancel the rows are %+v", rows)
	}
}

// History: newest first; a fill on delayed data says delayed, and one on the bars after a gap says so.
func TestTheHistoryTab(t *testing.T) {
	ft := newTradingFake()
	ft.acct.History = []paper.Execution{
		{Time: 1_800_000_003_000, Symbol: btc, Side: paper.Buy, Qty: 1, Price: 100, Note: ""},
		{Time: 1_800_000_002_000, Symbol: btc, Side: paper.Sell, Qty: 1, Price: 101, Realized: 1, Note: "take profit", AfterGap: true},
		// Two months earlier: further back than a 32-bit difference of milliseconds holds, as in a page.
		{Time: 1_800_000_001_000 - 60*86_400_000, Symbol: aapl, Side: paper.Buy, Qty: 3, Price: 200, Fee: 0.6, Fresh: series.Freshness{Kind: series.Delayed}},
	}
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.setBottomHeight(460) // three of TradingView's rows of 48 under the head and the tabs
	ts.openBottom(tradingTab)
	ts.showTradingTab(tabHistory)
	ts.w.Frame()
	for _, want := range []string{"Sell", "0.60", "Filled", "Take Profit", "Market"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(ts.regions.panel) {
			t.Errorf("the tab doesn't show %q", want)
		}
	}
	// The notes are the last column, right of what a panel this wide shows of the table: moved into view.
	side := &ts.tradingOf().panel.side[tabHistory]
	side.off = side.most
	ts.w.Frame()
	rows := ts.historyRows()
	if len(rows) != 3 {
		t.Fatalf("%d rows", len(rows))
	}
	if rows[0].Note != "" || rows[1].Note != "take profit, after a gap" || rows[2].Note != "delayed" {
		t.Errorf("the notes are %q, %q, %q", rows[0].Note, rows[1].Note, rows[2].Note)
	}
	for _, want := range []string{"take profit, after a gap", "delayed"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(ts.regions.panel) {
			t.Errorf("the tab doesn't show %q", want)
		}
	}
}

// Reset asks first, in a dialog with the starting balance, 100,000 (P), and is one Reset.
func TestResetAsksFirst(t *testing.T) {
	ft := twoPositions(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openBottom(tradingTab)
	ts.w.Frame()
	b, ok := ts.w.FindButton(resetLabel)
	if !ok {
		t.Fatal("the panel has no Reset button")
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.w.Frame()
	d := &ts.tradingOf().panel.reset
	if !d.dialog.IsOpen(&ts.host) || d.amount.Text() != "100000" {
		t.Fatalf("the click opened %v with %q", d.dialog.IsOpen(&ts.host), d.amount.Text())
	}
	if calls := ft.said(); len(calls) != 0 {
		t.Fatalf("before the answer the shell asked %q", calls)
	}
	d.amount.SetText("25000")
	b, ok = ts.w.FindButton("Reset")
	if !ok {
		t.Fatal("the dialog has no Reset button")
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "reset 25000" {
		t.Fatalf("the dialog's button asked %q", calls)
	}
	if a := ts.account(); a.Balance != 25000 || len(a.Positions) != 0 || d.dialog.IsOpen(&ts.host) {
		t.Errorf("after the reset the account has %v in its balance and %d positions; the dialog open %v", a.Balance, len(a.Positions), d.dialog.IsOpen(&ts.host))
	}
	// A refusal (a paired browser's reset) is said, and the dialog stays.
	ts.openResetDialog()
	ts.w.Frame()
	ft.fail = errors.New("Only the computer that runs TradeCraft can reset the paper account")
	ts.confirmReset()
	ts.settleTrading(t)
	if !d.dialog.IsOpen(&ts.host) || !strings.Contains(d.refused, "Only the computer") {
		t.Errorf("after a refusal the dialog is open %v and says %q", d.dialog.IsOpen(&ts.host), d.refused)
	}
}

// Commission Settings (P until TM2): none at first, a percent, a fixed amount an order, an amount a
// contract. An account of today's browser version shows its feePct as a percent.
func TestCommissionSettings(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openCommissionDialog()
	ts.w.Frame()
	d := &ts.tradingOf().panel.commission
	if !d.dialog.IsOpen(&ts.host) || !slices.Equal(d.kind.Options, []string{"None", "Percent of the order's value", "Fixed per order", "Per contract"}) || d.kind.Value != 0 {
		t.Fatalf("the dialog is open %v with %q on %d", d.dialog.IsOpen(&ts.host), d.kind.Options, d.kind.Value)
	}
	d.kind.Value = 2
	d.value.SetText("1.5")
	ts.confirmCommission()
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "commission fixed 1.5" {
		t.Fatalf("Save asked %q", calls)
	}
	ts.openCommissionDialog()
	if d.kind.Value != 2 || d.value.Text() != "1.5" {
		t.Errorf("opened again it shows %d and %q", d.kind.Value, d.value.Text())
	}
	d.kind.Value = 0
	ts.confirmCommission()
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "commission percent 0" {
		t.Errorf("None asked %q", calls)
	}

	old := newTradingFake()
	old.acct.FeePct = 0.05
	ts2 := tradeShell(t, btcChart+`}`, old)
	ts2.openCommissionDialog()
	if d := &ts2.tradingOf().panel.commission; d.kind.Value != 1 || d.value.Text() != "0.05" {
		t.Errorf("an account with feePct 0.05 shows %d and %q", d.kind.Value, d.value.Text())
	}
}

// A position on a symbol that no chart shows is listed, with its P&L from a quote while the panel shows.
func TestAPositionOffTheChartsIsListed(t *testing.T) {
	ft := twoPositions(t)
	ts := openTestShellWith(t, btcChart+`}`, &memPrefs{}, image.Pt(1280, 800), 1, func(d *fakeData, c *Config) {
		c.Trading = ft
		d.quotes = func(syms []string) (map[string]Quote, error) {
			out := map[string]Quote{}
			for _, s := range syms {
				if s == aapl {
					out[s] = Quote{Price: 180}
				}
			}
			return out, nil
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleTrading(t)
	if _, ok := ts.tradingPrice(aapl); ok {
		t.Fatal("before the panel shows, the shell has a price for a symbol off its charts")
	}
	ts.openBottom(tradingTab)
	ts.settleTrading(t)
	rows := ts.positionRows()
	if len(rows) != 2 || rows[1].Symbol != aapl || !rows[1].HasLast || rows[1].Last != 180 || rows[1].PnL != 100 {
		t.Fatalf("the short off the charts is %+v, want it at 180 with a P&L of 100", rows)
	}
	for _, sl := range ts.slots {
		for _, l := range ts.orderLines(sl) {
			if strings.Contains(l.ID, aapl) {
				t.Errorf("a chart of %s draws the line %+v", sl.shown.Symbol, l)
			}
		}
	}
}

// The account is the process's: what another surface changes shows in this shell with the one event, in
// its panel and on its chart, and in another tab's shell on the same account.
func TestAnotherSurfacesChangeShows(t *testing.T) {
	ft := twoPositions(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	other := tradeShell(t, btcChart+`}`, ft)
	ts.openBottom(tradingTab)
	ts.w.Frame()
	if n := len(ts.orderLines(ts.cur())); n < 2 {
		t.Fatalf("the chart has %d lines, want the position's and the order's", n)
	}
	// The page closes the position and cancels the order.
	ctx := context.Background()
	must(t)(ft.Close(ctx, btc, 0))
	for _, o := range ft.acct.Orders {
		must(t)(ft.Cancel(ctx, o.ID))
	}
	for _, sh := range []*testShell{ts, other} {
		sh.settleTrading(t)
		if rows := sh.positionRows(); len(rows) != 1 || rows[0].Symbol != aapl {
			t.Errorf("after the other surface's close the rows are %+v", rows)
		}
		if lines := sh.orderLines(sh.cur()); len(lines) != 0 {
			t.Errorf("and the chart still has the lines %+v", lines)
		}
	}
}

// A hidden tab keeps the account up to date, but asks for no frame and no quotes.
func TestAHiddenTabsPanelAsksNoQuotes(t *testing.T) {
	ft := twoPositions(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openBottom(tradingTab)
	ts.settleTrading(t)
	ts.SetHidden(true)
	drainWakes(ts)
	ts.data.mu.Lock()
	asked := len(ts.data.asked)
	ts.data.mu.Unlock()
	must(t)(ft.Close(context.Background(), btc, 1))
	time.Sleep(20 * time.Millisecond)
	if len(ts.data.woke) != 0 {
		t.Error("a change of the account woke a hidden tab's window")
	}
	ts.w.Advance(time.Minute)
	ts.data.mu.Lock()
	now := len(ts.data.asked)
	ts.data.mu.Unlock()
	if now != asked {
		t.Errorf("a hidden tab asked for quotes %d times", now-asked)
	}
	ts.SetHidden(false)
	ts.settleTrading(t)
	if rows := ts.positionRows(); len(rows) != 2 || rows[0].Qty != 1 {
		t.Errorf("shown again the rows are %+v, want the long at 1", rows)
	}
}
