//go:build golden

package shell

import (
	"errors"
	"image"
	"testing"
	"time"

	"tradecraft/internal/series"
)

func init() {
	// The data answers the chart's symbol as CME:NQ1!, ten minutes late. At the scenes' moment, 21:20 UTC on a
	// Wednesday, CME is in its daily break.
	goldenPoses["fresh-legend"] = goldenScene{crop: image.Pt(900, 130),
		data: func(f *fakeData) { f.symbolAs, f.fresh = "CME:NQ1!", cmeDelayed },
		pose: func(t *testing.T, ts *testShell, _ float32) {
			ts.w.Frame()
			ts.w.Frame()
		}}
	goldenPoses["fresh-watchlist"] = goldenScene{
		state: `,"watchlists":{"Main":["CME:NQ1!","FX:XAUUSD","BINANCE:BTCUSDT"]},"activeWatchlist":"Main"`,
		data: func(f *fakeData) {
			f.quotes = func([]string) (map[string]Quote, error) {
				return map[string]Quote{
					"CME:NQ1!":        {Price: 21000.25, ChangePct: 0.5, Fresh: cmeDelayed},
					"FX:XAUUSD":       {Price: 2650.4, ChangePct: -0.2, Fresh: series.Freshness{Kind: series.StandIn, Source: "Binance", Reason: "Binance's PAXGUSDT stands in for XAUUSD"}},
					"BINANCE:BTCUSDT": {Price: 64000, ChangePct: 1, Fresh: series.Freshness{Kind: series.Live, Source: "Binance"}},
				}, nil
			}
		},
		pose: func(t *testing.T, ts *testShell, _ float32) {
			ts.awaitQuotes(t)
			ts.w.Frame()
		}}
	goldenPoses["fresh-failed-load"] = goldenScene{pose: failedLoadPose(false)}
	goldenPoses["fresh-failed-load-paired"] = goldenScene{pose: failedLoadPose(true)}
}

// failedLoadPose is the chart's card for NSE:XYZ that no source could load; paired, as a browser on another
// machine has it, where keys aren't added.
func failedLoadPose(paired bool) func(*testing.T, *testShell, float32) {
	return func(t *testing.T, ts *testShell, _ float32) {
		quiet(t)
		ts.data.mu.Lock()
		ts.data.err = triedErr{errors.New("No source could load this chart."), []series.Tried{
			{Source: "Upstox", ID: "upstox", Why: "not set", NoKey: true, KeyOnHost: paired},
			{Source: "Angel One", ID: "angelone", Why: "not set", NoKey: true, KeyOnHost: paired},
			{Source: "Yahoo", ID: "yahoo", Why: "no such symbol"}}}
		ts.data.mu.Unlock()
		ts.load("NSE:XYZ", "1D", defaultBars)
		for end := time.Now().Add(5 * time.Second); ts.loadErr == nil; time.Sleep(time.Millisecond) {
			ts.w.Frame()
			if time.Now().After(end) {
				t.Fatal("the load didn't fail")
			}
		}
		ts.w.Frame()
	}
}
