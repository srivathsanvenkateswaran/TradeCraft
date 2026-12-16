package chart

import (
	"slices"
	"testing"

	"tradecraft/internal/desktop/theme"
)

// visibleBar is the display bar at a share of the last frame's plot, from its left edge.
func visibleBar(c *Chart, share float64) int {
	f := &c.last
	return f.view.IndexAt(share * f.plotW)
}

// tradeMarks is a long trade from the bar at 0.2 of the plot to the one at 0.4, and a short one from 0.5 to
// 0.7, as a strategy's run gives them.
func tradeMarks(c *Chart) []TradeMark {
	at := func(share float64) (int64, float64) {
		i := visibleBar(c, share)
		return c.data.Bars[i].Time, c.data.Bars[i].Close
	}
	t1, p1 := at(0.2)
	t2, p2 := at(0.4)
	t3, p3 := at(0.5)
	t4, p4 := at(0.7)
	blue, red := theme.Hex("#2962ff"), theme.Hex("#f23645")
	return []TradeMark{
		{Time: t1, Price: p1, Up: true, Label: "Long", Color: blue, Pair: 1},
		{Time: t2, Price: p2, Up: false, Label: "+12.40", Color: red, Pair: 1},
		{Time: t3, Price: p3, Up: false, Label: "Short", Color: red, Pair: 2},
		{Time: t4, Price: p4, Up: true, Label: "-3.10", Color: blue, Pair: 2},
	}
}

// A long entry has an arrow up under its bar and a short one an arrow down over it, each with its label, in the
// markers' size, and a dotted line goes from each entry to its exit. Two owners keep their own marks.
func TestTradeMarksAndTheirLines(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	marks := tradeMarks(c)
	c.SetTradeMarks("strategy:Cross", marks)
	c.SetTradeMarks("executions", []TradeMark{{Time: marks[0].Time, Price: marks[0].Price, Up: true, Color: theme.Hex("#089981")}})
	m.frame()
	f := &c.last
	var own []drawnTrade
	for _, d := range c.trades.drawn {
		if d.owner == "strategy:Cross" {
			own = append(own, d)
		}
	}
	if len(own) != 4 {
		t.Fatalf("the strategy has %d marks drawn, want 4: %+v", len(own), c.trades.drawn)
	}
	size := markerHeight(f.view.Spacing)
	for k, d := range own {
		bar := &c.disp.bars[d.bar]
		if d.bar != visibleBar(c, []float64{0.2, 0.4, 0.5, 0.7}[k]) || d.up != marks[k].Up || d.label != marks[k].Label || d.size != size {
			t.Errorf("mark %d is %+v, want %+v on bar %d in size %d", k, d, marks[k], visibleBar(c, []float64{0.2, 0.4, 0.5, 0.7}[k]), size)
		}
		if d.up && !(d.y > float32(f.ps.Y(bar.Low)*f.ratio)) || !d.up && !(d.y < float32(f.ps.Y(bar.High)*f.ratio)) {
			t.Errorf("mark %d (up %v) is at y %v, the bar from %v to %v", k, d.up, d.y, f.ps.Y(bar.High)*f.ratio, f.ps.Y(bar.Low)*f.ratio)
		}
	}
	var pairs []int
	for _, l := range c.trades.lines {
		if l.owner == "strategy:Cross" {
			pairs = append(pairs, l.pair)
			if l.dots < 3 {
				t.Errorf("the line of pair %d has %d dots", l.pair, l.dots)
			}
		}
	}
	if !slices.Equal(pairs, []int{1, 2}) {
		t.Errorf("the strategy's lines are of pairs %v, want 1 and 2", pairs)
	}
	c.SetTradeMarks("executions", nil)
	m.frame()
	for _, d := range c.trades.drawn {
		if d.owner != "strategy:Cross" {
			t.Errorf("%s's marks are still drawn", d.owner)
		}
	}
	if len(c.trades.drawn) != 4 {
		t.Errorf("the strategy's marks went with the executions': %d left", len(c.trades.drawn))
	}
}

// In a replay nothing after the cut is shown: no trade mark, no line to an exit after it, no time event, and no
// values.
func TestNoMarksAfterTheReplaysCut(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	marks := tradeMarks(c)
	c.SetTradeMarks("strategy:Cross", marks)
	cut := c.data.Bars[visibleBar(c, 0.45)].Time
	c.SetTimeEvents([]TimeEvent{{Time: marks[0].Time, Kind: "earnings", Letter: "E"}, {Time: marks[3].Time, Kind: "dividends", Letter: "D"}})
	c.SetReplay(&Replay{End: cut})
	m.frame()
	m.frame()
	for _, d := range c.trades.drawn {
		if d.bar >= len(c.disp.bars) || c.disp.times[d.bar] > cut+c.data.Shift {
			t.Errorf("a mark after the cut is drawn: %+v", d)
		}
	}
	if len(c.trades.drawn) != 2 {
		t.Errorf("%d marks are drawn, want the long trade's 2", len(c.trades.drawn))
	}
	if len(c.trades.lines) != 1 || c.trades.lines[0].pair != 1 {
		t.Errorf("the lines drawn are %+v, want the long trade's alone", c.trades.lines)
	}
	if ev := c.shownTimeEvents(); len(ev) != 1 || ev[0].Letter != "E" {
		t.Errorf("the time events shown are %+v, want the earnings before the cut", ev)
	}
	if v := c.ValuesAt(marks[3].Time); v != nil {
		t.Errorf("a bar after the cut has values %+v", v)
	}
	if v := c.ValuesAt(marks[0].Time); len(v) == 0 {
		t.Errorf("a bar before the cut has no values")
	}
	if _, _, ok := c.TimeEventHover(); ok {
		t.Errorf("a time event is under the pointer before they are drawn")
	}
}

// Labels of marks on bars next to each other don't cover each other: one that would is moved further from its
// bar, past the one it would cover, as TradingView's strategy labels are.
func TestTradeMarkLabelsDontCollide(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	m.frame()
	first := visibleBar(c, 0.5)
	var marks []TradeMark
	for k := range 2 {
		b := c.data.Bars[first+k]
		marks = append(marks,
			TradeMark{Time: b.Time, Price: b.Close, Up: false, Label: "Exit long", Color: theme.Hex("#089981")},
			TradeMark{Time: b.Time, Price: b.Close, Up: true, Label: "Exit short", Color: theme.Hex("#f23645")})
	}
	c.SetTradeMarks("strategy:Cross", marks)
	m.frame()
	drawn := c.trades.drawn
	if len(drawn) != 4 {
		t.Fatalf("%d marks are drawn, want 4", len(drawn))
	}
	for i, a := range drawn {
		if a.text.Empty() {
			t.Errorf("mark %d's label %q isn't drawn", i, a.label)
		}
		for _, b := range drawn[i+1:] {
			if a.text.Overlaps(b.text) {
				t.Errorf("the label %q at %v covers %q at %v", a.label, a.text, b.label, b.text)
			}
		}
	}
}
