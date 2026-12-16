//go:build golden

package shell

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// goldenStock is the data of the ADJ and extended-hours scenes: the fixture's prices as a US stock's days,
// with a dividend every 60 days, and as its 5 minute bars from 04:00 to 20:00 New York on each weekday.
func goldenStock(f *fakeData) *stockData {
	days := slices.Clone(f.bars)
	last := time.Unix(days[len(days)-1].Time, 0).UTC().Truncate(24 * time.Hour)
	for i := range days {
		days[i].Time = last.AddDate(0, 0, i-len(days)+1).Unix()
	}
	var divs []market.ChartEvent
	for i := 60; i < len(days); i += 60 {
		divs = append(divs, market.ChartEvent{Kind: market.DividendEvent, Time: days[i].Time, Value: days[i-1].Close * 0.04})
	}
	// The sessions of the weekdays up to the fixture's last day, 192 bars each, the newest prices last.
	minutes := slices.Clone(f.bars)
	day := last
	for i := len(minutes) - 1; i >= 0; {
		if wd := day.Weekday(); wd != time.Saturday && wd != time.Sunday {
			open := time.Date(day.Year(), day.Month(), day.Day(), 4, 0, 0, 0, newYorkForGolden)
			for k := 191; k >= 0 && i >= 0; k, i = k-1, i-1 {
				minutes[i].Time = open.Add(time.Duration(k) * 5 * time.Minute).Unix()
			}
		}
		day = day.AddDate(0, 0, -1)
	}
	d := &stockData{
		bars: map[string][]series.Candle{"* 1D": days, "* 5m": minutes, "* 1h": f.bars},
		divs: map[string][]market.ChartEvent{"US:AAPL": divs},
	}
	f.answer = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
		if symbol != "US:AAPL" {
			return slices.Clone(f.bars[len(f.bars)-min(limit, len(f.bars)):]), false, nil
		}
		return d.candles(ctx, symbol, tf, limit)
	}
	return d
}

// newYorkForGolden is New York's winter time, which the scenes' days are in.
var newYorkForGolden = time.FixedZone("EST", -5*3600)

func init() {
	// The data is made when the scene's shell is, and its dividends are the Config's market source.
	var stock *stockData
	data := func(f *fakeData) { stock = goldenStock(f) }
	config := func(cfg *Config) { cfg.Market = stock }
	offChart := func(ts *testShell) {
		ts.w.Move(ts.inSlot(0, 0.5, 1.3)) // off the chart: no crosshair
		ts.w.Frame()
	}
	goldenPoses["adj-on"] = goldenScene{
		data: data, config: config,
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.setSymbol("US:AAPL")
			ts.setTf("1D")
			waitCompares(t, ts)
			ts.setAdjust(true)
			waitCompares(t, ts)
			offChart(ts)
		},
	}
	goldenPoses["adj-no-dividends"] = goldenScene{
		data: data, config: config,
		pose: func(t *testing.T, ts *testShell, s float32) { offChart(ts) },
	}
	goldenPoses["adj-menu"] = goldenScene{
		data: data, config: config,
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.setSymbol("US:AAPL")
			ts.setTf("1D")
			waitCompares(t, ts)
			press(t, ts.w, adjOffName)
			ts.w.Frame()
		},
	}
	goldenPoses["session-menu"] = goldenScene{
		data: data, config: config,
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.setSymbol("US:AAPL")
			ts.setTf("5m")
			waitCompares(t, ts)
			press(t, ts.w, sessRegularName)
			ts.w.Frame()
		},
	}
	goldenPoses["adj-failed"] = goldenScene{
		data: func(f *fakeData) {
			data(f)
			stock.err = triedErr{errors.New("No source of split-adjusted dividends answered"),
				[]series.Tried{{Source: "Yahoo", ID: "yahoo", Why: "too many requests"}}}
		},
		config: config,
		pose: func(t *testing.T, ts *testShell, s float32) {
			quiet(t)
			ts.setSymbol("US:AAPL")
			ts.setTf("1D")
			waitCompares(t, ts)
			ts.setAdjust(true)
			waitCompares(t, ts)
			r := button(t, ts.w, adjOffName)
			ts.w.Move(centre(r))
			ts.w.Advance(time.Second)
		},
	}
	goldenPoses["extended-hours"] = goldenScene{
		data: data, config: config,
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.setSymbol("US:AAPL")
			ts.setTf("5m")
			waitCompares(t, ts)
			ts.setExtended(true)
			waitCompares(t, ts)
			offChart(ts)
		},
	}
	goldenPoses["settings-extended"] = goldenScene{
		pose: func(t *testing.T, ts *testShell, s float32) {
			press(t, ts.w, settingsName)
			ts.w.Frame()
			ts.section(t, "Symbol")
			press(t, ts.w, extendedName)
			ts.w.Frame()
		},
	}
}
