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
