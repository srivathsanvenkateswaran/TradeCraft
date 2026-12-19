//go:build golden

package shell

import (
	"context"
	"math"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/paper"
)

func init() {
	// The account trades on the app's terms, BTCUSDT in USDT at 2x, with USDT at the rate TradingView gave
	// on 2026-12-17 (measurements 50.6), so that the scenes show its dollars and margin.
	withTrading := func(cfg *Config) {
		ft := newTradingFake()
		ft.acct.Market = paper.TermsOf
		ft.acct.SetRate("USDT", paper.Rate{Rate: 0.998880, Source: "KRAKEN:USDTUSD"})
		cfg.Trading, cfg.Notifier = ft, &fakeNotifier{}
	}
	// account is the scene's account: long 0.5 of the chart's symbol from a market order 2% over the last
	// price, with a take profit 6% over the last price and a stop loss just under it, a working limit to buy
	// 0.25 more 1% under it, and a short of 40 of a symbol that no chart shows. Every line is on the scale.
	account := func(t *testing.T, ts *testShell) {
		ft := ts.Shell.cfg.Trading.(*tradingFake)
		last := ts.lastClose()
		round := func(v float64) *float64 { v = math.Round(v/50) * 50; return &v }
		ctx := context.Background()
		ft.price(goldenSymbol, *round(last * 1.02))
		ft.price("NASDAQ:MSFT", 410)
		must(t)(ft.Place(ctx, paper.Order{Symbol: goldenSymbol, Side: paper.Buy, Type: paper.Market, Qty: 0.5,
			Bracket: paper.Bracket{TakeProfit: round(last * 1.06), StopLoss: round(last * 0.995)}}))
		ft.price(goldenSymbol, last)
		must(t)(ft.Place(ctx, paper.Order{Symbol: goldenSymbol, Side: paper.Buy, Type: paper.Limit, Price: round(last * 0.99), Qty: 0.25}))
		must(t)(ft.Place(ctx, paper.Order{Symbol: "NASDAQ:MSFT", Side: paper.Sell, Type: paper.Market, Qty: 40}))
		ts.setPrice("NASDAQ:MSFT", 402.5)
		ts.settleTrading(t)
		ts.w.Advance(alOrderTime + time.Second) // the fills' toasts have gone
		ts.w.Frame()
	}
	maps := map[string]goldenScene{
		"trading-panel": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			account(t, ts)
			ts.openBottom(tradingTab)
			ts.w.Frame()
			ts.w.Frame()
		}},
		"order-ticket": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			ts.settleTrading(t)
			ts.openTicket(goldenSymbol, paper.Buy, paper.Limit, math.Round(ts.lastClose()*0.98/50)*50, "")
			tk := &ts.tradingOf().ticket
			tk.qty.SetText("0.5")
			tk.tpOn.Value, tk.slOn.Value = true, true
			tk.unit.Value = unitPercent
			tk.tp.SetText("5")
			tk.sl.SetText("2")
			ts.w.Frame()
			ts.w.Frame()
		}},
		"order-lines": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			account(t, ts)
			ts.w.Move(ts.inSlot(0, 0.5, 1.2)) // off the chart
			ts.w.Frame()
			ts.w.Frame()
		}},
		"order-toast": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			ft := ts.Shell.cfg.Trading.(*tradingFake)
			ft.price(goldenSymbol, ts.lastClose())
			ts.settleTrading(t)
			must(t)(ft.Place(context.Background(), paper.Order{Symbol: goldenSymbol, Side: paper.Buy, Type: paper.Market, Qty: 1}))
			ts.settleTrading(t)
			must(t)(ft.Place(context.Background(), paper.Order{Symbol: goldenSymbol, Side: paper.Sell, Type: paper.Market, Qty: 0.25}))
			ts.settleTrading(t)
			ts.w.Frame()
			ts.w.Frame()
		}},
		"close-position": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			account(t, ts)
			ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: positionLineID, Kind: "close"})
			ts.w.Frame()
			d := &ts.tradingOf().ol.confirm
			d.partial.Value, d.focusQty = true, true
			d.qty.SetText("0.25")
			ts.w.Frame()
			ts.w.Frame()
		}},
		"order-dragged": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			account(t, ts)
			ft := ts.Shell.cfg.Trading.(*tradingFake)
			id := ft.orderID("")
			o, _ := ts.olOrder(id, false)
			ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "drop", Price: *o.Price - 100})
			ts.w.Frame()
			// The pointer on the position's row: its × and ⇅ show.
			box, ok := ts.chart.PriceLineBox(orderLinesOwner, positionLineID)
			if !ok {
				t.Fatal("the position's line isn't on the chart")
			}
			at := ts.cur().rect.Min.Add(box.Min)
			ts.w.Move(float32(at.X+box.Dx()/2), float32(at.Y+box.Dy()/2))
			ts.w.Frame()
			ts.w.Frame()
		}},
		"settings-trading": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			ts.settleTrading(t)
			ts.openSettingsOn("trading")
			ts.w.Frame()
		}},
		"replay-trading": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			ts.settleTrading(t)
			d := ts.slots[0].chart.Data()
			ts.replayFrom(replay.End(d.Bars[len(d.Bars)-60].Time, d.Tf), 0)
			waitReplay(t, ts)
			ts.replayPlace(paper.Order{Symbol: goldenSymbol, Side: paper.Buy, Type: paper.Market, Qty: 0.5}, nil)
			ts.forward(t)
			ts.forward(t)
			ts.openBottom(replayTab)
			ts.w.Move(ts.inSlot(0, 0.5, 1.2))
			ts.w.Frame()
			ts.w.Frame()
			ts.w.Advance(alOrderTime + time.Second) // the fill's toast has gone
			ts.w.Frame()
		}},
	}
	for name, scene := range maps {
		goldenPoses[name] = scene
	}
}
