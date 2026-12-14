package chart

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
)

// smallMouse is the test chart in w × h dp at 2×, with an EMA on the price pane and an RSI pane, laid out.
func smallMouse(t *testing.T, w, h int) *mouse {
	t.Helper()
	c := testChart()
	c.SetStudies([]Study{emaStudy(2000), rsiStudy(2000, 1)})
	m := &mouse{c: c, gtx: layout.Context{Constraints: layout.Exact(image.Pt(2*w, 2*h)), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}}}
	m.frame()
	m.frame()
	return m
}

// legendRects is where the legend's title and rows were drawn in the last frame.
func legendRects(c *Chart) []image.Rectangle {
	var rs []image.Rectangle
	for _, h := range c.leg.hits {
		if h.act == actRow || h.act == ActTitle || h.act == ActCollapse || h.act == actFold {
			rs = append(rs, h.r)
		}
	}
	return rs
}

// lastPriceBox is the last price's label in f, as lastPrice puts it.
func lastPriceBox(c *Chart, f *frame) image.Rectangle {
	close := c.disp.bars[f.tagIdx].Close
	w := math.Ceil(c.tagTextWidth(c.gtx(), f, f.ps.Conv.PriceLabel(close)))
	return f.priceTagBox(f.intoPlot(f.ps.Y(close), 0), 0, w)
}

// In a sixteenth of the window at 1280 × 800, and smaller, nothing the chart must show overlaps.
func TestASixteenthHasNoOverlap(t *testing.T) {
	for _, size := range [][2]int{{290, 170}, {200, 120}} {
		m := smallMouse(t, size[0], size[1])
		c := m.c
		f := &c.last
		if !c.lastOK {
			t.Fatalf("%v: nothing drawn, status %v", size, c.Status())
		}
		price, timeAxis := f.priceAxis(), f.timeAxis()
		last := lastPriceBox(c, f)
		check := func(what string, a, b image.Rectangle) {
			t.Helper()
			if a.Overlaps(b) {
				t.Errorf("%v: %s overlap: %v and %v", size, what, a, b)
			}
		}
		for _, r := range legendRects(c) {
			check("the legend and the price axis", r, price)
			check("the legend and the time axis", r, timeAxis)
			check("the legend and the last price", r, last)
			in := r.In(f.plot)
			for _, p := range f.panes {
				in = in || r.In(p.rect)
			}
			if !in {
				t.Errorf("%v: a legend row %v is outside the panes", size, r)
			}
		}
		// No text of the legend is cut by the legend's edge, in the price pane or in the RSI's.
		for _, r := range c.leg.texts {
			if r.r.Max.X > f.legendArea().Max.X {
				t.Errorf("%v: %q at %v is cut off at %d", size, r.s, r.r, f.legendArea().Max.X)
			}
		}
		if len(c.leg.texts) < 5 {
			t.Errorf("%v: %d texts", size, len(c.leg.texts))
		}
		check("the last price and the time axis", last, timeAxis)
		// A label moved into the pane can reach a pixel under it, as at any size (intoPlot goes by tagHalf).
		if !last.In(image.Rect(price.Min.X, 0, f.size.X, f.plot.Max.Y+1)) {
			t.Errorf("%v: the last price %v is outside the price axis %v", size, last, price)
		}
		// The scale buttons, with the pointer on the price axis.
		m.hover(float32(price.Min.X+price.Dx()/2), float32(price.Max.Y-10))
		for _, h := range c.modes.hits {
			check("a scale button and the time axis", h.r, timeAxis)
			for _, r := range legendRects(c) {
				check("a scale button and the legend", h.r, r)
			}
		}
	}
}

// foldChip is where the chip of the rows that don't fit, or the button that closes them, was last drawn.
func foldChip(c *Chart) (image.Rectangle, bool) { return hitOf(c, actFold, "") }

// rowsShown is the studies whose rows the legend last drew, in their order.
func rowsShown(c *Chart) []string {
	var ids []string
	for _, h := range c.leg.hits {
		if h.act == actRow {
			ids = append(ids, h.study)
		}
	}
	return ids
}

// Where the legend's rows don't all fit in the price pane those that don't are behind a chip, "+2", after the
// last one that does. A click on it shows the rest and another one closes them; neither is reported, as the
// app would save it, and LegendCollapsed stays the user's.
func TestTheLegendFoldsInASmallChart(t *testing.T) {
	ema := func(id string) Study { s := emaStudy(2000); s.ID = id; return s }
	open := func(h int, n int) *mouse {
		c := testChart()
		st := []Study{rsiStudy(2000, 1)}
		for _, id := range []string{"a", "b", "c", "d", "e", "f", "g"}[:n] {
			st = append(st, ema(id))
		}
		c.SetStudies(st)
		m := newMouse(c)
		m.gtx.Constraints = layout.Exact(image.Pt(580, 2*h))
		m.frame()
		return m
	}
	click := func(m *mouse) {
		t.Helper()
		r, ok := foldChip(m.c)
		if !ok {
			t.Fatal("no chip")
		}
		m.hover(middle(r))
		m.click(middle(r))
		if ev := m.c.LegendEvents(); len(ev) != 0 {
			t.Errorf("a click on the chip reports %v", ev)
		}
		if m.c.LegendCollapsed {
			t.Error("the chip set LegendCollapsed, which is the user's")
		}
	}
	same := func(what string, c *Chart, want ...string) {
		t.Helper()
		if got := rowsShown(c); !slices.Equal(got, want) {
			t.Errorf("%s: rows %q, want %q", what, got, want)
		}
	}
	vol := LegendVolume

	// At 290 × 170 both rows are there over the chart, and no button under them, as on TradingView.
	m := open(170, 1)
	same("two rows at 290 × 170", m.c, vol, "a", "rsi")
	if _, ok := foldChip(m.c); ok {
		t.Error("a chip with nothing left out")
	}
	if _, ok := hitOf(m.c, ActCollapse, ""); ok {
		t.Error("a collapse button that doesn't fit")
	}

	// One more: the chip is on the second row's place and says how many are left out.
	m = open(170, 2)
	c := m.c
	same("three rows", c, vol, "rsi")
	if !legendSays(c, "+2") {
		t.Error("the chip doesn't say +2")
	}
	if r, _ := foldChip(c); r.Min != image.Pt(8, 2*(4+24)+37+48) {
		t.Errorf("the chip is at %v", r)
	}
	click(m)
	same("opened", c, "a", "b") // the rest, over the RSI pane, as all three don't fit in the chart
	if legendSays(c, "+2") {
		t.Error("opened, the chip still says +2")
	}
	click(m)
	same("closed again", c, vol, "rsi")

	// Where all of them fit over the panes below, they all show.
	m = open(210, 3)
	same("four rows at 290 × 210", m.c, vol, "a", "rsi")
	click(m)
	same("opened at 290 × 210", m.c, vol, "a", "b", "c")
	click(m)
	same("closed at 290 × 210", m.c, vol, "a", "rsi")

	// More than fit in the whole chart: the rest, part by part, and then the first ones again.
	m = open(170, 7)
	c = m.c
	seen := map[string]bool{}
	for range 10 {
		for _, id := range rowsShown(c) {
			seen[id] = true
		}
		click(m)
		if c.leg.fold == 0 {
			break
		}
	}
	for _, id := range []string{vol, "a", "b", "c", "d", "e", "f", "g"} {
		if !seen[id] {
			t.Errorf("no click shows the row of %q", id)
		}
	}
	same("around again", c, vol, "rsi")

	// With room for all of them the legend closes itself and has its button.
	click(m)
	m.gtx.Constraints = layout.Exact(image.Pt(1600, 1000))
	m.frame()
	if _, ok := hitOf(c, ActCollapse, ""); !ok || c.leg.fold != 0 || len(rowsShown(c)) != 9 {
		t.Errorf("in a large chart: rows %q, fold %d, button %v", rowsShown(c), c.leg.fold, ok)
	}

	// Too low for a row under the prices: the chip is at the end of their line, and opens the rows.
	m = open(120, 1)
	same("at 290 × 120", m.c, "rsi")
	if r, ok := foldChip(m.c); !ok || r.Max.X != m.c.last.legendArea().Max.X || r.Max.Y > m.c.last.plot.Max.Y {
		t.Errorf("at 290 × 120 the chip is at %v", r)
	}
	click(m)
	if got := rowsShown(m.c); len(got) == 0 || got[0] != vol {
		t.Errorf("opened at 290 × 120: %q", got)
	}
}

// legendSays is whether the legend last drew a text that is s.
func legendSays(c *Chart, s string) bool {
	return slices.ContainsFunc(c.leg.texts, func(t drawnText) bool { return t.s == s })
}

// What a narrow chart has no room for is left out whole: the open, high and low first, then the change, and the
// title is cut off with "…".
func TestTheFirstLinesInANarrowChart(t *testing.T) {
	c := testChart()
	c.data.Symbol = "TEST:LONGSYMBOLNAME"
	c.SetSeries(c.data)
	m := newMouse(c)
	last := c.data.Bars[1999]
	price := func(v float64) string { return scale.Conv{Fixed: true, Decimals: 2}.PriceLabel(v) }
	change := scale.Conv{Fixed: true, Decimals: 2}.FormatChange(c.data.Bars[1998].Close, last.Close)
	at := func(w int) func(string) bool {
		m.gtx.Constraints = layout.Exact(image.Pt(2*w, 400))
		m.frame()
		return func(s string) bool { return legendSays(c, s) }
	}
	has := at(500)
	if !has(price(last.High)) || !has(change) {
		t.Error("at 500 dp the prices aren't all there")
	}
	has = at(250)
	if has("O") || has("H") || has("L") || has(price(last.High)) || !has("C") || !has(price(last.Close)) || !has(change) {
		t.Error("at 250 dp the line isn't the close and its change")
	}
	has = at(170)
	if has("O") || has(change) || !has(price(last.Close)) || !has("…") {
		t.Error("at 170 dp the line isn't the close and …")
	}
	if title := c.leg.texts[0].s; !strings.HasPrefix(title, "LONG") || !strings.HasSuffix(title, "…") {
		t.Errorf("at 170 dp the title is %q", title)
	}
}

func TestAChartOfZeroSizeDrawsNothing(t *testing.T) {
	for _, sz := range []image.Point{{}, {1, 1}, {0, 400}, {400, 0}} {
		c := testChart()
		c.SetStudies([]Study{rsiStudy(2000, 1)})
		c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Scale: ComparePrice}}, 1)
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(sz), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}}
		c.Layout(gtx)
		c.Layout(gtx)
		if c.lastOK || c.Status() != TooSmall {
			t.Errorf("%v: drawn %v, status %v", sz, c.lastOK, c.Status())
		}
		if len(c.leg.hits) > 0 || c.leftPx != 0 {
			t.Errorf("%v: %d legend targets, left axis %d px", sz, len(c.leg.hits), c.leftPx)
		}
	}
}

// lowChart is the test chart in w × h dp with n EMAs on the price pane, and an RSI pane if rsi.
func lowChart(w, h, n int, rsi bool) *mouse {
	c := testChart()
	var st []Study
	if rsi {
		st = append(st, rsiStudy(2000, 1))
	}
	for _, id := range []string{"a", "b", "c", "d"}[:n] {
		s := emaStudy(2000)
		s.ID = id
		st = append(st, s)
	}
	c.SetStudies(st)
	m := newMouse(c)
	m.gtx.Constraints = layout.Exact(image.Pt(2*w, 2*h))
	m.frame()
	return m
}

// However low the chart is, what opens the legend can be closed again: each click leaves a control that is all
// there, until the last one closes the legend. On the way every row shows, whole.
func TestTheOpenLegendClosesInALowChart(t *testing.T) {
	for _, size := range [][2]int{{400, 130}, {400, 110}, {400, 100}, {400, 90}, {400, 80}, {250, 100}, {290, 120}, {200, 120}} {
		for _, rsi := range []bool{false, true} {
			m := lowChart(size[0], size[1], 3, rsi)
			c := m.c
			f := &c.last
			if _, ok := foldChip(c); !ok {
				t.Errorf("%v, RSI %v: no chip", size, rsi)
				continue
			}
			seen := map[string]bool{}
			clicks := 0
			for clicks < 10 {
				r, ok := foldChip(c)
				if !ok || r.Dy() < f.px(toggleH) || r.Dx() < f.px(toggleW)/2 || r.Max.X > f.legendArea().Max.X {
					t.Errorf("%v, RSI %v, after %d clicks: the control is at %v (%v)", size, rsi, clicks, r, ok)
					break
				}
				for _, x := range c.leg.texts {
					if x.s != "" && x.s[0] != '+' && x.r.Overlaps(r) {
						t.Errorf("%v, RSI %v, after %d clicks: %q at %v is under the control at %v", size, rsi, clicks, x.s, x.r, r)
					}
				}
				m.click(middle(r))
				clicks++
				if c.leg.fold == 0 {
					break
				}
				for _, h := range c.leg.hits {
					if h.act == actRow && h.r.Dy() >= f.px(legendRowH-rowSlack) {
						seen[h.study] = true
					}
				}
			}
			if c.leg.fold != 0 {
				t.Errorf("%v, RSI %v: still open after %d clicks", size, rsi, clicks)
			}
			for _, id := range []string{LegendVolume, "a", "b", "c"} {
				if !seen[id] && !slices.Contains(rowsShown(c), id) {
					t.Errorf("%v, RSI %v: the row of %q never shows whole", size, rsi, id)
				}
			}
		}
	}
	// Too low for any row: the chip counts them and opens nothing.
	m := lowChart(400, 65, 2, false)
	if r, ok := foldChip(m.c); ok {
		m.click(middle(r))
		if m.c.leg.fold != 0 {
			t.Error("at 400 × 65 the chip opens a legend without room for a row")
		}
	}
}

// The chip is on the prices' line, beside the title or under it.
func TestTheChipIsInTheMiddleOfTheLastLine(t *testing.T) {
	for _, typ := range []Type{Line, Candles} {
		m := lowChart(400, 80, 2, typ == Line) // the RSI's pane leaves no room under the title either
		c := m.c
		c.SetType(typ)
		m.frame()
		if beside := c.leg.texts[1].r.Min.Y < c.leg.texts[0].r.Max.Y; beside != (typ == Line) {
			t.Fatalf("%v: the prices beside the title: %v", typ, beside)
		}
		r, ok := foldChip(c)
		line := c.leg.texts[1].r // the first of the prices
		if !ok || max(r.Min.Y+r.Max.Y-line.Min.Y-line.Max.Y, line.Min.Y+line.Max.Y-r.Min.Y-r.Max.Y) > 4 {
			t.Errorf("%v: the chip is at %v (%v), the prices at %v", typ, r, ok, line)
		}
	}
}

// A chart with nothing to draw draws its legend in every frame, and keeps one frame's record of it.
func TestTheStaticLegendKeepsOneFrame(t *testing.T) {
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h"})
	c.Loading = true
	m := newMouse(c)
	n := len(c.leg.texts)
	if n == 0 {
		t.Fatal("the legend has no texts")
	}
	for range 200 {
		m.frame()
	}
	if got := len(c.leg.texts); got != n {
		t.Errorf("%d texts after 200 frames, %d after one", got, n)
	}
}
