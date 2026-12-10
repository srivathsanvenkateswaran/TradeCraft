package main

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// The fixture's bars are generated, and the window says so with a symbol that is no exchange's.
func TestFixtureSymbolIsDemo(t *testing.T) {
	w := openWindow(t, "-fixture", fixtureFile)
	w.waitForLoad()
	d := w.u.chart.Data()
	if d == nil || d.Symbol != "DEMO" || d.Provider != "Generated" {
		t.Fatalf("symbol and provider: %.120v", d)
	}
}

// With -fixture the bars are the file's, and nothing in the window asks a provider for others.
func TestFixtureLoadsWithoutTheNetwork(t *testing.T) {
	w := openWindow(t, "-fixture", fixtureFile)
	w.waitForLoad()
	want, err := fixture.LoadFile(fixtureFile)
	if err != nil {
		t.Fatal(err)
	}
	d := w.u.chart.Data()
	if d == nil || d.Symbol != fixture.Symbol || d.Tf != "1h" || !slices.Equal(d.Bars, want) {
		t.Fatalf("the chart doesn't have the fixture: %.200v, error %q", d, w.u.errMsg)
	}
	if !d.Time.TimeVisible || d.Time.SecondsVisible {
		t.Errorf("time axis %+v", d.Time)
	}
	started := w.u.started
	for i := range 10 {
		w.press(key.Name(fmt.Sprint(i)), 0)
	}
	w.press("T", 0)
	w.press("K", 0)
	w.clickToolbar()
	if len(w.fetched) > 0 {
		t.Errorf("it asked a provider for %s", <-w.fetched)
	}
	if w.u.started != started || w.u.chart.Data() != d {
		t.Error("it loaded something else")
	}
}

func TestMissingFixture(t *testing.T) {
	w := openWindow(t, "-fixture", "no-such-file.csv.gz")
	w.waitForLoad()
	if w.u.errMsg == "" || w.u.chart.Data() != nil || len(w.fetched) > 0 {
		t.Errorf("error %q, data %v, %d provider calls", w.u.errMsg, w.u.chart.Data(), len(w.fetched))
	}
}

// The providers hand out the slice in their cache (httpx.Cached). Live updates to the chart don't change
// it, nor the room after its end.
func TestChartHasItsOwnBars(t *testing.T) {
	w := openWindow(t)
	w.waitForLoad()
	bars, err := fixture.LoadFile(fixtureFile)
	if err != nil {
		t.Fatal(err)
	}
	bars = bars[:1000]
	cached, next := bars[:999], bars[999]
	want := slices.Clone(bars)
	w.u.fetch = func(context.Context, string, string, int) (series.Chart, error) {
		return series.Chart{Symbol: "TEST:X", Tf: "1h", Candles: cached}, nil
	}
	w.press("3", 0)
	w.waitForLoad()
	c := w.u.chart
	if d := c.Data(); d == nil || !slices.Equal(d.Bars, cached) {
		t.Fatal("the chart doesn't have the bars")
	}
	for _, i := range []int{998, 996} {
		b := cached[i]
		b.Close++
		c.UpdateLastBar(b, nil)
	}
	next.Close++
	c.AppendBar(next, nil)
	if n := len(c.Data().Bars); n != 1000 || c.Data().Bars[998] == want[998] {
		t.Fatalf("the chart has %d bars and the old last one", n)
	}
	if !slices.Equal(bars, want) {
		t.Error("the loaded bars changed with the chart")
	}
}

// The EMA has a value for each bar that the chart type shows, from those bars, whether the type was
// there before the data or changed after it.
func TestOverlayIsOnTheDisplayBars(t *testing.T) {
	check := func(how string, c *chart.Chart, want chart.Type) {
		t.Helper()
		if c.Type() != want {
			t.Fatalf("%s: the type is %s, want %s", how, c.Type().ID(), want.ID())
		}
		bars := chart.DisplayBars(want, c.Data().Bars)
		res, err := ta.Compute("ema", bars, ta.Params{"length": 21.0})
		if err != nil {
			t.Fatal(err)
		}
		lines := c.Data().Lines
		if len(lines) != 1 || lines[0].Label != "EMA 21" || len(lines[0].Values) != len(bars) {
			t.Fatalf("%s: %s has %d lines for %d bars", how, want.ID(), len(lines), len(bars))
		}
		// NaN isn't equal to itself.
		if !slices.EqualFunc(lines[0].Values, res.Series["value"], func(a, b float64) bool { return a == b || a != a && b != b }) {
			t.Errorf("%s: %s has other values", how, want.ID())
		}
	}
	w := openWindow(t, "-fixture", fixtureFile, "-type", "renko")
	w.waitForLoad()
	check("from the start", w.u.chart, chart.Renko)
	for i := range chart.Types {
		w.press("T", 0)
		check("after T", w.u.chart, chart.Types[(int(chart.Renko)+1+i)%len(chart.Types)])
	}

	// The type changes while the bars load.
	release := make(chan struct{})
	w = openWindow(t, "-type", "kagi")
	w.waitForLoad()
	w.u.fetch = func(context.Context, string, string, int) (series.Chart, error) {
		<-release
		bars, err := fixture.LoadFile(fixtureFile)
		return series.Chart{Symbol: "TEST:X", Tf: "1h", Candles: bars}, err
	}
	w.press("3", 0)
	w.press("T", 0)
	close(release)
	w.waitForLoad()
	check("changed while loading", w.u.chart, chart.PointFigure)
}
