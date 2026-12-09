package chart

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
)

// The crosshair goes on right of the last bar, with the times of the bars to come, and the legend has the last
// bar's prices there, as on tradingview.com.
func TestTheCrosshairRightOfTheLastBar(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	last := c.data.Bars[1999].Time
	for _, by := range []int{-1, 0, 1, 7} {
		c.SetHover(f32.Pt(float32(c.view.X(float64(1999+by))*2), 300))
		layoutFrame(c, &r, &ops)
		f := &c.last
		if f.cross != 1999+by || f.hover != min(1999, 1999+by) {
			t.Fatalf("%d bars after the last one the crosshair is on %d and the legend on %d", by, f.cross, f.hover)
		}
		label := scale.CrosshairTime(last+int64(by)*3600, c.data.Time)
		if !showsAxisText(c, &ops, label) {
			t.Errorf("%d bars after the last one the time isn't %q", by, label)
		}
	}
	// Scrolled until there are two bars left, it goes on to the plot's edge.
	c.Pan(-1e6)
	layoutFrame(c, &r, &ops)
	c.SetHover(f32.Pt(float32(c.last.plot.Max.X-1), 300))
	layoutFrame(c, &r, &ops)
	if f := &c.last; f.cross != c.view.IndexAt(f.plotW-0.5) || f.cross < 2090 {
		t.Errorf("at the plot's edge the crosshair is on %d, want %d", f.cross, c.view.IndexAt(f.plotW-0.5))
	}
	checkMarks(t, c)
	labels := 0
	for _, l := range c.last.labels {
		if l.Index > 1999 {
			labels++
		}
	}
	if labels < 3 {
		t.Errorf("%d labels after the last bar: %v", labels, c.last.labels)
	}
}

// A new bar takes the place of the first one to come, and the labels stay on their times.
func TestNewBarsAndTheBarsToCome(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	at := map[int]string{}
	for _, l := range c.last.labels {
		at[l.Index] = l.Text
	}
	b := c.data.Bars[1999]
	for range 5 {
		b.Time += int64(time.Hour / time.Second)
		c.AppendBar(b, nil)
		layoutFrame(c, &r, &ops)
		checkMarks(t, c)
	}
	same := 0
	for _, l := range c.last.labels {
		if s, ok := at[l.Index]; ok {
			if same++; s != l.Text {
				t.Errorf("bar %d's label was %q and is %q", l.Index, s, l.Text)
			}
		}
	}
	if same < 3 {
		t.Errorf("%d labels are where they were", same)
	}
}

// Where a bar ends with the price and not with the time, nothing is known of those to come.
func TestNoBarsToComeWithoutAnInterval(t *testing.T) {
	for name, c := range map[string]*Chart{"Renko": testChart(), "no interval": testChart()} {
		if name == "Renko" {
			c.SetType(Renko)
		} else {
			d := *c.data
			d.Tf = ""
			c.ReplaceSeries(&d)
		}
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		c.SetHover(f32.Pt(float32(c.last.plot.Max.X-1), 300))
		layoutFrame(c, &r, &ops)
		if f := &c.last; f.cross != f.last || f.hover != f.last || len(c.future) != 0 {
			t.Errorf("%s: the crosshair is on %d of %d, with %d bars to come", name, f.cross, f.last, len(c.future))
		}
		for _, l := range c.last.labels {
			if l.Index > c.last.last {
				t.Errorf("%s: a label on bar %d of %d", name, l.Index, c.last.last)
			}
		}
	}
}
