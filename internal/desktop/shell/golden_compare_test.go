//go:build golden

package shell

import (
	"context"
	"math"
	"slices"
	"testing"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// goldenCompareBars is the chart's bars as another symbol's: the same times, with prices that move on their own
// way, so that each compare is a line of its own.
func goldenCompareBars(bars []series.Candle, level, wave float64) []series.Candle {
	out := slices.Clone(bars)
	for i := range out {
		k := level * (1 + 0.15*math.Sin(float64(i)/70*wave))
		out[i].Open, out[i].High, out[i].Low, out[i].Close = out[i].Open*k, out[i].High*k, out[i].Low*k, out[i].Close*k
	}
	return out
}

// goldenCompareData gives each compared symbol its own bars and any other the fixture's.
func goldenCompareData(f *fakeData) {
	bars := f.bars
	m := map[string][]series.Candle{
		"BINANCE:ETHUSDT": goldenCompareBars(bars, 0.03, 1),
		"US:AAPL":         goldenCompareBars(bars, 0.004, 1.6),
		"FX:EURUSD":       goldenCompareBars(bars, 0.00002, 0.7),
	}
	f.answer = func(_ context.Context, sym, _ string, limit int) ([]series.Candle, bool, error) {
		b, ok := m[sym]
		if !ok {
			b = bars
		}
		return slices.Clone(b[len(b)-min(limit, len(b)):]), false, nil
	}
	f.history = map[string][]series.Candle{}
}

func init() {
	search := func(f *fakeData) {
		goldenCompareData(f)
		f.search = func(_ context.Context, q string) ([]Symbol, error) {
			if q == "ETH" {
				return ethResults, nil
			}
			return nil, nil
		}
	}
	goldenPoses["compare-empty"] = goldenScene{
		data: search,
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.addCompare(ts.cur(), "US:AAPL", chart.ComparePercent)
			press(t, ts.w, "Compare symbols")
			ts.w.Frame()
			row := ts.search.dialog.Rect()
			ts.w.Move(float32(row.Min.X)+300*s, float32(row.Min.Y)+(searchFieldTop+searchFieldH+searchFieldBottom+searchListGap+compareHeadH+searchRowH*3/2)*s)
			ts.w.Frame()
		},
	}
	goldenPoses["compare-dialog"] = goldenScene{
		data: search,
		pose: func(t *testing.T, ts *testShell, s float32) {
			press(t, ts.w, "Compare symbols")
			ts.w.Frame()
			ts.w.Type("eth")
			ts.awaitSearch(t)
			row := ts.search.dialog.Rect()
			ts.w.Move(float32(row.Min.X)+300*s, float32(row.Min.Y)+(searchFieldTop+searchFieldH+searchFieldBottom+searchListGap+searchListTop+searchRowH*3/2)*s)
			ts.w.Frame()
		},
	}
	goldenPoses["compare-three"] = goldenScene{
		data: goldenCompareData,
		pane: `,"compare":["BINANCE:ETHUSDT","US:AAPL","FX:EURUSD"],` +
			`"compareOpts":{"BINANCE:ETHUSDT":{"color":"#3179f5"},"US:AAPL":{"color":"#00c853","scale":"price"},"FX:EURUSD":{"color":"#ff9800","scale":"pane"}}`,
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.update(func(st *state.State) {
				on := true
				st.Settings.Look = &state.Look{SymbolLabels: &on}
			})
			waitCompares(t, ts)
			ts.w.Move(ts.inSlot(0, 0.5, 1.3)) // off the chart: no crosshair
			ts.w.Frame()
		},
	}
}
