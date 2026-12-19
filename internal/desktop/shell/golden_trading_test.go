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
	// roundTrip is account with its long closed 1% over the last price and its short covered under its entry.
	roundTrip := func(t *testing.T, ts *testShell) {
		account(t, ts)
		ft := ts.Shell.cfg.Trading.(*tradingFake)
		ctx := context.Background()
		ft.price(goldenSymbol, math.Round(ts.lastClose()*1.03/50)*50)
		must(t)(ft.Close(ctx, goldenSymbol, 0))
		ft.price("NASDAQ:MSFT", 402.5)
		must(t)(ft.Close(ctx, "NASDAQ:MSFT", 0))
		ts.settleTrading(t)
		ts.w.Advance(10 * time.Second)
		ts.w.Frame()
	}
	maps := map[string]goldenScene{
		"trading-panel": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			account(t, ts)
			ts.openBottom(tradingTab)
			ts.w.Frame()
			ts.w.Frame()
		}},
		// The same account after a round trip: the long closed above its entry, in USDT at the day's rate.
		"trading-trade-history": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			roundTrip(t, ts)
			ts.openBottom(tradingTab)
			ts.showTradingTab(tkTabTrades)
			ts.w.Frame()
			ts.w.Frame()
		}},
		"trading-balance-history": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			roundTrip(t, ts)
			ts.openBottom(tradingTab)
			ts.showTradingTab(tkTabBalance)
			ts.w.Frame()
			ts.w.Frame()
		}},
		"order-ticket": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			ts.settleTrading(t)
			ts.openTicket(goldenSymbol, paper.Buy, paper.Limit, math.Round(ts.lastClose()*0.98/50)*50, "")
			tk := &ts.tradingOf().ticket
			tk.qty.SetText("0.5")
			tk.tpOn.On, tk.slOn.On = true, true
			ts.tkExitDefault(true)
			ts.tkExitDefault(false)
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
		// The same round trip in the Activity log, in TradingView's sentences, and in Analytics.
		"trading-activity-log": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			roundTrip(t, ts)
			ts.openBottom(tradingTab)
			ts.showTradingTab(trTabActivity)
			ts.w.Frame()
			ts.w.Frame()
		}},
		"trading-analytics": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			roundTrip(t, ts)
			ft := ts.Shell.cfg.Trading.(*tradingFake)
			ctx := context.Background()
			// Two more trades of the chart's symbol, a loss and a win, so that the curve has a shape.
			last := ts.lastClose()
			for _, px := range [][2]float64{{last, last * 0.99}, {last * 0.99, last * 1.005}} {
				ft.price(goldenSymbol, math.Round(px[0]/50)*50)
				must(t)(ft.Place(ctx, paper.Order{Symbol: goldenSymbol, Side: paper.Buy, Type: paper.Market, Qty: 0.5}))
				ft.price(goldenSymbol, math.Round(px[1]/50)*50)
				must(t)(ft.Close(ctx, goldenSymbol, 0))
			}
			ts.settleTrading(t)
			ts.w.Advance(10 * time.Second)
			ts.openBottom(tradingTab)
			ts.setBottomHeight(520) // room for the curve under the figures
			ts.showTradingTab(trTabAnalytics)
			ts.w.Frame()
			ts.w.Frame()
		}},
		// A stop loss dragged out of the position's line and dropped: its line, the ✓ and the ↶ on the
		// position's, and the position's form in the ticket.
		"position-form": {config: withTrading, pose: func(t *testing.T, ts *testShell, s float32) {
			ft := ts.Shell.cfg.Trading.(*tradingFake)
			last := ts.lastClose()
			ft.price(goldenSymbol, last)
			must(t)(ft.Place(context.Background(), paper.Order{Symbol: goldenSymbol, Side: paper.Buy, Type: paper.Market, Qty: 0.5}))
			ts.settleTrading(t)
			ts.w.Advance(alOrderTime + time.Second)
			ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: positionLineID, Kind: "drop", Part: trKindSL, Price: math.Round(last*0.997/50) * 50})
			ts.w.Frame()
			ts.w.Frame()
			// The pointer on the position's box: the TP tab that is left shows.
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
