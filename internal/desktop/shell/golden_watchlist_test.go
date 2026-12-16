//go:build golden

package shell

import (
	"context"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// wlGoldenMarket is the details' market for the scenes, its headlines' ages counted from now.
func wlGoldenMarket(now time.Time) *detailsMarket {
	m := newDetailsMarket()
	for sym, p := range m.news {
		for i := range p.Items {
			p.Items[i].Time = now.Add(p.Items[i].Time.Sub(testStart))
		}
		m.news[sym] = p
	}
	return m
}

// wlGoldenDetails is a scene of the details of symbol, which pose may scroll.
func wlGoldenDetails(symbol string, pose func(t *testing.T, ts *testShell)) goldenScene {
	return goldenScene{
		state: goldenLists,
		data: func(f *fakeData) {
			days := seasonalsDays()
			f.answer = func(_ context.Context, sym, tf string, limit int) ([]series.Candle, bool, error) {
				if tf == "1D" && limit == detailsDays {
					return slices.Clone(days), false, nil
				}
				return slices.Clone(f.bars[len(f.bars)-min(limit, len(f.bars)):]), false, nil
			}
		},
		config: func(cfg *Config) {
			cfg.Market = wlGoldenMarket(cfg.Now())
			cfg.OpenURL = func(string) {}
		},
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.setQuotes(goldenQuotes)
			if symbol != goldenSymbol {
				ts.setSymbol(symbol)
				waitForLoad(t, ts.Shell, ts.w, ts.data)
			}
			ts.settleDetails(t)
			if pose != nil {
				pose(t, ts)
			}
			ts.settleDetails(t)
			ts.w.Move(1, 1)
			ts.w.Frame()
		},
	}
}

// wlGoldenSectioned is the sections' scene's lists.
const wlGoldenSectioned = `,"watchlists":{"Main":["US:SPY","###Tech","US:AAPL","US:NVDA","###Crypto","BINANCE:BTCUSDT","BINANCE:ETHUSDT"],"Swing":["US:TSLA"]},"activeWatchlist":"Main"`

func init() {
	goldenPoses["watchlist-details"] = wlGoldenDetails("US:AAPL", nil)
	goldenPoses["watchlist-details-btc"] = wlGoldenDetails(goldenSymbol, func(t *testing.T, ts *testShell) {
		ts.scrollDetailsTo(t, detailsMoreNews)
		r := ts.detailsText(t, "Bitcoin holds above 97,000")
		ts.w.Move(centre(r))
	})
	goldenPoses["watchlist-seasonals"] = wlGoldenDetails("US:AAPL", func(t *testing.T, ts *testShell) {
		ts.scrollDetailsTo(t, "Seasonals")
		ts.settleDetails(t)
		ts.watchlist.details.monthly = true
		ts.scrollDetailsTo(t, "Dec")
	})
	goldenPoses["watchlist-flags"] = goldenScene{state: goldenLists, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.setQuotes(goldenQuotes)
		ts.setFlag([]string{"BINANCE:ETHUSDT"}, "red")
		ts.setFlag([]string{"US:NVDA"}, "green")
		ts.setFlag([]string{"US:SPY"}, "blue")
		ts.w.Frame()
		for _, tk := range []string{"AAPL", "NVDA"} {
			r := ts.rowOf(t, tk)
			ts.w.ClickWith(float32(r.Min.X)+40*s, float32(r.Min.Y)+10*s, key.ModCommand) // the tests' shell is on a Mac (GOOS darwin): ⌘
			ts.w.Frame()
		}
		ts.w.Move(1, 1)
	}}
	goldenPoses["watchlist-row-menu"] = goldenScene{state: goldenLists, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.setQuotes(goldenQuotes)
		ts.setFlag([]string{"US:AAPL"}, "orange")
		ts.w.Frame()
		r := ts.rowOf(t, "AAPL")
		ts.w.RightClick(float32(r.Min.X)+60*s, float32(r.Min.Y)+15*s)
		ts.w.Frame()
		m := &ts.watchlist.rowMenu.menu
		i := slices.IndexFunc(m.Items, func(it kit.MenuItem) bool { return it.Label == "Flag colour" })
		row, _ := findIn(ts.w, m.Rect(), m.Items[i].Label)
		ts.w.Move(centre(row))
		ts.w.Advance(time.Second)
	}}
	goldenPoses["watchlist-sections"] = goldenScene{state: wlGoldenSectioned, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.setQuotes(goldenQuotes)
		h := ts.wlHeadingRow(t, "Crypto")
		ts.w.Click(float32(h.Min.X)+60*s, float32(h.Min.Y)+10*s)
		ts.w.Frame()
		h = ts.wlHeadingRow(t, "Tech")
		ts.w.Move(float32(h.Min.X)+120*s, float32(h.Min.Y)+10*s)
	}}
}

var _ = market.Details{}
