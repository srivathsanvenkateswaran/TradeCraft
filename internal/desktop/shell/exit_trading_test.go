//go:build !js

package shell

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// engineTrading is the shell's TradingData on the real paper engine, as the desktop wires it
// (cmd/tradecraft-desktop/wire_trading.go).
type engineTrading struct{ e *engine.Engine }

func (t engineTrading) Account(context.Context) (paper.Account, error) { return t.e.Account(), nil }
func (t engineTrading) Place(_ context.Context, o paper.Order) (paper.Account, error) {
	return t.e.Place(o)
}
func (t engineTrading) Modify(_ context.Context, id string, o paper.Order) (paper.Account, error) {
	return t.e.Modify(id, o)
}
func (t engineTrading) Cancel(_ context.Context, id string) (paper.Account, error) {
	return t.e.Cancel(id)
}
func (t engineTrading) Close(_ context.Context, sym string, qty float64) (paper.Account, error) {
	return t.e.Close(sym, qty)
}
func (t engineTrading) Reverse(_ context.Context, sym string) (paper.Account, error) {
	return t.e.Reverse(sym)
}
func (t engineTrading) Reset(_ context.Context, initial float64) (paper.Account, error) {
	return t.e.Reset(initial)
}
func (t engineTrading) SetCommission(_ context.Context, c *paper.Commission) (paper.Account, error) {
	return t.e.SetCommission(c)
}
func (t engineTrading) Changed(fn func(paper.Account, []paper.Execution)) func() {
	return t.e.OnChange(fn)
}

// stillFeed is a hub that brings no price: the engine asks its source for the last one.
type stillFeed struct{}

func (stillFeed) Subscribe(hub.Sub, providers.Priority, func(hub.Update)) func() { return func() {} }

// exitRig is a state in a folder with the real engine on it and a shell on both.
type exitRig struct {
	ts *testShell
	e  *engine.Engine
}

// openExit opens the folder's state, an engine that trades every symbol at price, and a shell.
func openExit(t *testing.T, dir string, price float64) exitRig {
	t.Helper()
	store, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := engine.NewWith(store, engine.Options{
		Feed: stillFeed{},
		Candles: func(context.Context, string, string, int) (series.Chart, error) {
			return series.Chart{Candles: []series.Candle{{Time: testStart.Unix() - 60, Open: price, High: price, Low: price, Close: price}}}, nil
		},
		Now: func() time.Time { return testStart },
	})
	ts := openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		f.tfBars = replayBars()
		c.Trading = engineTrading{e}
	})
	t.Cleanup(func() { e.Stop(); store.Close() })
	waitForAll(t, ts)
	ts.settleTrading(t)
	return exitRig{ts, e}
}

// The whole of paper trading on the real engine: a market buy from the ticket, a limit sell with brackets,
// the limit dragged by its line, half the position closed and the rest from its line's ×, a reset; three
// bars of a replay with a trade on the replay account; and the same again after everything is opened anew
// on the same folder. A state of today's browser version reads its paper and its replayPaper.
func TestExitTrading(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, state.File), []byte(oneHourly), 0o644); err != nil {
		t.Fatal(err)
	}
	r := openExit(t, dir, 100)
	ts := r.ts
	tk := &ts.tradingOf().ticket

	// A market buy of 4, from the header's button, the panel and the ticket.
	b := ts.headerItemRect("trade")
	ts.w.Click(float32(b.Min.X+b.Dx()/2), 19)
	ts.w.Frame()
	if ts.bottomOpen() != tradingTab {
		t.Fatalf("Trade opened %q", ts.bottomOpen())
	}
	ts.buySellEvent("buy")
	tk.qty.SetText("4")
	ts.submitTicket()
	ts.settleTrading(t)
	if tk.refused != "" {
		t.Fatalf("the engine refused the market buy: %s", tk.refused)
	}
	if a := r.e.Account(); a.Positions[btc].Qty != 4 || a.Positions[btc].Avg != 100 {
		t.Fatalf("after the buy the engine's positions are %+v", a.Positions)
	}

	// A limit sell at 120 with a take profit at 110 and a stop loss at 130, from the chart's menu.
	ts.openChartMenu(chart.DrawingEvent{Label: "120", Price: 120})
	ts.cmenu.pick(ts.rowStarting(t, ts.cmenu.menu.Items, "Sell 4 "+ticker(btc)+" @ 120 limit"))
	ts.cmenu.menu.Close(&ts.host)
	if !tk.open || tk.side != paper.Sell || tk.orderType() != paper.Limit {
		t.Fatalf("the menu's row opened the ticket %v to %s a %s", tk.open, tk.side, tk.orderType())
	}
	tk.qty.SetText("2")
	tk.unit.Value = unitPrice
	tk.tpOn.Value, tk.slOn.Value = true, true
	tk.tp.SetText("110")
	tk.sl.SetText("130")
	ts.submitTicket()
	ts.settleTrading(t)
	if tk.refused != "" {
		t.Fatalf("the engine refused the limit sell: %s", tk.refused)
	}
	a := r.e.Account()
	if len(a.Orders) != 3 {
		t.Fatalf("the engine's orders are %+v, want the limit and its two brackets", a.Orders)
	}
	var limit paper.Order
	for _, o := range a.Orders {
		if !o.IsBracket {
			limit = o
		}
	}
	ts.closeTicket()
	ts.w.Frame()
	if n := len(ts.orderLines(ts.cur())); n != 4 {
		t.Fatalf("the chart has %d lines, want the position's and the three orders'", n)
	}

	// The limit dragged to 125.
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(limit.ID), Kind: "drop", Price: 125})
	ts.settleTrading(t)
	for _, o := range r.e.Account().Orders {
		if o.ID == limit.ID && *o.Price != 125 {
			t.Fatalf("after the drag the engine has the limit at %v", *o.Price)
		}
	}

	// Half the position closed, then the rest from its line's ×.
	ts.closePosition(btc, 2)
	ts.settleTrading(t)
	if q := r.e.Account().Positions[btc].Qty; q != 2 {
		t.Fatalf("after closing half the position is %v", q)
	}
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: positionLineID, Kind: "close"})
	ts.settleTrading(t)
	if _, has := r.e.Account().Positions[btc]; has {
		t.Fatalf("after the × the engine's positions are %+v", r.e.Account().Positions)
	}
	if rows := ts.historyRows(); len(rows) != 3 {
		t.Fatalf("the history has %d fills, want the buy and the two closes", len(rows))
	}

	// A reset to 50,000, asked first.
	ts.openResetDialog()
	ts.tradingOf().panel.reset.amount.SetText("50000")
	ts.confirmReset()
	ts.settleTrading(t)
	if a := r.e.Account(); a.Balance != 50000 || len(a.Orders) != 0 || len(a.History) != 0 {
		t.Fatalf("after the reset the engine's account is %+v", a)
	}

	// A buy that stays, for the reload to find.
	ts.placeOrder(paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 3}, nil)
	ts.settleTrading(t)

	// Replay: three bars, a market buy and a limit that the bars reach or leave.
	ts.startAt(0, 300)
	waitReplay(t, ts)
	bars := ts.slots[0].chart.Data().Bars
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	if !tk.replay {
		t.Fatal("in the replay the ticket isn't the replay account's")
	}
	tk.qty.SetText("5")
	tk.tpOn.Value, tk.slOn.Value = false, false
	ts.submitTicket()
	ts.settleTrading(t)
	low := min(bars[301].Low, bars[302].Low, bars[303].Low) - 10
	ts.replayPlace(paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: &low, Qty: 1}, nil)
	for range 3 {
		ts.forward(t)
		ts.w.Frame()
	}
	ra := ts.replayAccount()
	if ra.Positions[btc].Qty != 5 || ra.Positions[btc].Avg != bars[300].Close || len(ra.Orders) != 1 {
		t.Fatalf("the replay account has %+v and the orders %+v", ra.Positions, ra.Orders)
	}
	if a := r.e.Account(); a.Positions[btc].Qty != 3 || len(a.History) != 1 {
		t.Fatalf("the replay changed the live account: %+v", a)
	}
	live, replayed := r.e.Account(), *ra.Clone()

	// Everything closed and opened again on the same folder: the same accounts.
	ts.Close()
	r.e.Stop()
	ts.store.Close()
	r2 := openExit(t, dir, 100)
	again := r2.ts
	if got := again.account(); got.Positions[btc].Qty != live.Positions[btc].Qty || got.Balance != live.Balance || len(got.History) != len(live.History) {
		t.Errorf("after the reload the live account is %+v, was %+v", got, live)
	}
	if got := again.replayAccount(); got.Positions[btc].Qty != replayed.Positions[btc].Qty || got.Balance != replayed.Balance || len(got.Orders) != 1 {
		t.Errorf("after the reload the replay account is %+v, was %+v", got, replayed)
	}
	// The layout's replay is back, paused, as stage 3 saves it: its chart shows the replay account's
	// position, and the live one's once the replay is left.
	waitReplay(t, again)
	if !again.rp.has {
		t.Fatal("the reload didn't bring the replay back")
	}
	if l := lineByID(t, again.orderLines(again.cur()), positionLineID); l.Price != bars[300].Close {
		t.Errorf("after the reload the replaying chart's position line is %+v, want the replay account's at %v", l, bars[300].Close)
	}
	again.stopReplay()
	waitForAll(t, again)
	again.w.Frame()
	if l := lineByID(t, again.orderLines(again.cur()), positionLineID); l.Price != 100 {
		t.Errorf("out of the replay the chart's position line is %+v, want the live account's at 100", l)
	}

	// Today's browser version's state: its paper is the engine's and the panel's, its replayPaper the
	// replay account.
	raw, err := os.ReadFile("../../state/testdata/browser-full.json")
	if err != nil {
		t.Fatal(err)
	}
	old := t.TempDir()
	if err := os.WriteFile(filepath.Join(old, state.File), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	br := openExit(t, old, 47000)
	if a := br.ts.account(); a.FeePct != 0.05 || a.Positions[btc].Avg != 46626.52 || len(a.Orders) == 0 {
		t.Errorf("the browser's paper reads as %+v", a)
	}
	if a := br.ts.replayAccount(); a.Positions[btc].Avg != 46416.87 || len(a.History) != 1 {
		t.Errorf("the browser's replayPaper reads as %+v", a)
	}
	br.ts.openCommissionDialog()
	if d := &br.ts.tradingOf().panel.commission; d.kind.Value != 1 || d.value.Text() != "0.05" {
		t.Errorf("the browser's fee shows as kind %d, %q", d.kind.Value, d.value.Text())
	}
}
