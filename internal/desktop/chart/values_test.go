package chart

import (
	"testing"
)

// ValuesAt has, for the bar at a time, the values the legend shows when the crosshair is on that bar, in the
// legend's order and its words: the series' prices and change, the compare's, the volume's, then each study's,
// the price pane's before an indicator pane's.
func TestValuesAtIsTheLegends(t *testing.T) {
	c := testChart()
	ema := emaStudy(2000)
	c.SetStudies([]Study{ema, rsiStudy(2000, 1)})
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Color: msftBlue, Scale: ComparePercent}}, 1)
	m := newMouse(c)
	m.frame()
	f := &c.last
	i := visibleBar(c, 0.6)
	m.hover(float32(f.px(f.view.X(float64(i)))), float32(f.plot.Dy()/2))
	if f.hover != i {
		t.Fatalf("the crosshair is on bar %d, want %d", f.hover, i)
	}
	got := c.ValuesAt(c.data.Bars[i].Time)
	want := []struct {
		pane int
		name string
	}{{0, "Open"}, {0, "High"}, {0, "Low"}, {0, "Close"}, {0, "Change"}, {0, "MSFT"}, {0, "Vol"}, {0, "EMA"}, {1, "RSI"}}
	if len(got) != len(want) {
		t.Fatalf("ValuesAt is %+v, want %d values", got, len(want))
	}
	for k, w := range want {
		if got[k].Pane != w.pane || got[k].Name != w.name || got[k].Value == "" {
			t.Errorf("value %d is %+v, want %s in pane %d", k, got[k], w.name, w.pane)
		}
	}
	// Each value is a text the legend drew, in the same order.
	n := 0
	for _, d := range c.leg.texts {
		if n < len(got) && d.s == got[n].Value {
			n++
		}
	}
	if n != len(got) {
		t.Errorf("the legend drew %d of the values in order; the first it didn't is %+v", n, got[n])
	}
	if got[7].Color != withAlpha(ema.Series[0].Color, 255) {
		t.Errorf("the EMA's value has colour %v, want its line's", got[7].Color)
	}
	if v := c.ValuesAt(c.data.Bars[0].Time - 3600); v != nil {
		t.Errorf("a time before the first bar has values %+v", v)
	}
}

// Each value says what it is of, so that the data window can put a head over each source: "" the series, a
// compare's symbol, "volume", a study's ID. BarTime is the bar the legend shows: under the chart's own
// crosshair in whichever pane, else under a synced one, else none; LastBarTime is the last bar's.
func TestValuesHaveTheirSourceAndTheBarToShow(t *testing.T) {
	c := testChart()
	ema, rsi := emaStudy(2000), rsiStudy(2000, 1)
	ema.ID, rsi.ID = "e1", "r1"
	c.SetStudies([]Study{ema, rsi})
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Color: msftBlue, Scale: ComparePercent}}, 1)
	m := newMouse(c)
	m.frame()
	last := c.data.Bars[len(c.data.Bars)-1].Time
	if got, ok := c.LastBarTime(); !ok || got != last {
		t.Fatalf("LastBarTime is %d %v, want %d", got, ok, last)
	}
	if _, ok := c.BarTime(); ok {
		t.Fatal("without a crosshair BarTime has a bar")
	}
	var sources []string
	for _, v := range c.ValuesAt(last) {
		sources = append(sources, v.Source)
	}
	want := []string{"", "", "", "", "", "NASDAQ:MSFT", "volume", "e1", "r1"}
	if len(sources) != len(want) {
		t.Fatalf("the sources are %q, want %q", sources, want)
	}
	for i := range want {
		if sources[i] != want[i] {
			t.Fatalf("the sources are %q, want %q", sources, want)
		}
	}
	// A synced crosshair's bar counts while the chart's own pointer is off.
	i := visibleBar(c, 0.4)
	c.ShowCrosshairAt(c.data.Bars[i].Time+60, 0, false)
	m.frame()
	if got, ok := c.BarTime(); !ok || got != c.data.Bars[i].Time {
		t.Errorf("with a synced crosshair BarTime is %d %v, want %d", got, ok, c.data.Bars[i].Time)
	}
	// The chart's own crosshair wins, also in the indicator's pane.
	f := &c.last
	k := visibleBar(c, 0.6)
	m.hover(m.inPane(k, 50))
	if f.hoverPane == 0 {
		t.Fatalf("the pointer at the plot's foot is in pane %d, want the indicator's", f.hoverPane)
	}
	if got, ok := c.BarTime(); !ok || got != c.data.Bars[k].Time {
		t.Errorf("with the pointer in the indicator's pane BarTime is %d %v, want %d", got, ok, c.data.Bars[k].Time)
	}
}
