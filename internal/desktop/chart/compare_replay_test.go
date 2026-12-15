package chart

import (
	"testing"
	"time"
)

// A compare's bar that is still forming at the replay's moment shows its open, the price it had when the bar
// began, and not the close it had after the moment.
func TestACompareInAFormingBarShowsNoLaterPrice(t *testing.T) {
	c := testChart()
	cb := cmpBars(2000)
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cb, Color: msftBlue}}, 1)
	k := 1960
	f := c.data.Bars[k]
	c.SetReplay(&Replay{End: f.Time, Forming: &f})
	m := newMouse(c)
	m.frame()
	got, ok := c.CompareValue("NASDAQ:MSFT", len(c.disp.bars)-1)
	if !ok || got != cb[k].Open {
		t.Errorf("the compare's value at the forming bar is %v (%v), want its open %v, not its close %v", got, ok, cb[k].Open, cb[k].Close)
	}
	if v, ok := c.CompareValue("NASDAQ:MSFT", len(c.disp.bars)-2); !ok || v != cb[k-1].Close {
		t.Errorf("the whole bar before it is %v (%v), want its close %v", v, ok, cb[k-1].Close)
	}
	// Whole bars of a replay: the bar at the cut is whole, with its close.
	c.SetReplay(&Replay{End: f.Time})
	m.frame()
	if v, ok := c.CompareValue("NASDAQ:MSFT", len(c.disp.bars)-1); !ok || v != cb[k].Close {
		t.Errorf("at a whole bar: %v (%v), want its close %v", v, ok, cb[k].Close)
	}
	if _, ok := c.CompareValue("NASDAQ:NONE", 0); ok {
		t.Error("a value for a symbol that isn't compared")
	}
}

// With symbol labels on, the last price's label has the symbol's name in the row where the countdown would
// be, and the chart asks for no frame at the next second.
func TestTheNameChipTakesTheCountdownsPlace(t *testing.T) {
	c := testChart()
	c.SetClock(func() time.Time { return time.Unix(c.data.Bars[len(c.data.Bars)-1].Time+1800, 0) })
	m := newMouse(c)
	m.frame()
	if _, ok := c.countdown(&c.last); !ok {
		t.Fatal("no countdown on a bar that is open")
	}
	c.SymbolLabels = true
	m.frame()
	s, ok := c.countdown(&c.last)
	if !ok || s != "X" {
		t.Errorf("with labels on the second row is %q (%v), want the symbol's name X", s, ok)
	}
	if c.Counting() {
		t.Error("the chart counts down while the name is shown")
	}
	c.SymbolLabels = false
	m.frame()
	if s, ok := c.countdown(&c.last); !ok || s == "X" || !c.Counting() {
		t.Errorf("without labels: %q %v, counting %v", s, ok, c.Counting())
	}
}
