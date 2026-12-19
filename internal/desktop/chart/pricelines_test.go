package chart

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
)

// alertOrange is the colour the tests give an alert's line.
var alertOrange = theme.Hex("#ff9800")

// linesMouse is the test chart, laid out, with a mouse on it, and the price at the middle of its price pane,
// as the scale's tick has it.
func linesMouse(t *testing.T) (*mouse, float64) {
	t.Helper()
	c := testChart()
	m := newMouse(c)
	f := &c.last
	return m, snapPrice(f.ps.Price(f.plotH/2), f.minMove)
}

// drawnLine is the price line of owner and id as the last frame drew it.
func drawnLine(t *testing.T, c *Chart, owner, id string) drawnPriceLine {
	t.Helper()
	for _, d := range c.plines.drawn {
		if d.owner == owner && d.id == id {
			return d
		}
	}
	t.Fatalf("no line %s/%s was drawn; drawn: %+v", owner, id, c.plines.drawn)
	return drawnPriceLine{}
}

// A price line crosses the whole plot at its price, dashed as it was given, with its label in a box on the line
// and its price in a tag on the price scale.
func TestAPriceLineAndItsTag(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	c.SetPriceLines("alerts", []PriceLine{{ID: "a1", Price: p, Color: alertOrange, Dash: []float32{4, 4}, Label: "Alert"}})
	m.frame()
	f := &c.last
	d := drawnLine(t, c, "alerts", "a1")
	if want := f.px(f.ps.Y(p)); d.y != want {
		t.Errorf("the line is at row %d, want %d", d.y, want)
	}
	if d.span != [2]int{0, f.plot.Max.X} || d.dashes < 10 {
		t.Errorf("the line spans %v in %d dashes, want the plot's width %d in dashes", d.span, d.dashes, f.plot.Max.X)
	}
	if d.label != "Alert" || !(d.box.Min.Y < d.y && d.y < d.box.Max.Y) || !d.box.In(f.plot) {
		t.Errorf("the label %q is in %v, want it on row %d in the plot %v", d.label, d.box, d.y, f.plot)
	}
	if !d.close.Empty() {
		t.Errorf("a line without Close has an × at %v", d.close)
	}
	ax := f.priceAxis()
	if want := (scale.Conv{Fixed: true, Decimals: f.decimals}).PriceLabel(p); d.tagText != want || !d.tag.In(ax) || !(d.tag.Min.Y < d.y && d.y < d.tag.Max.Y) {
		t.Errorf("the tag %q is in %v, want %q on row %d in the axis %v", d.tagText, d.tag, want, d.y, ax)
	}
	c.SetPriceLines("alerts", []PriceLine{{ID: "a1", Price: p, Color: alertOrange, Tag: "Alert 1"}})
	m.frame()
	if d := drawnLine(t, c, "alerts", "a1"); d.tagText != "Alert 1" || d.dashes != 1 || !d.box.Empty() {
		t.Errorf("a solid line without a label, tagged %q: tag %q, %d pieces, box %v", "Alert 1", d.tagText, d.dashes, d.box)
	}
}

// Each owner's SetPriceLines replaces its own lines and leaves the others'.
func TestTwoOwnersKeepTheirLines(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	ids := func() []string {
		var s []string
		for _, d := range c.plines.drawn {
			s = append(s, d.owner+"/"+d.id)
		}
		return s
	}
	c.SetPriceLines("orders", []PriceLine{{ID: "o1", Price: p, Color: alertOrange}})
	c.SetPriceLines("alerts", []PriceLine{{ID: "a1", Price: p + 1}, {ID: "a2", Price: p - 1}})
	m.frame()
	if got, want := ids(), []string{"alerts/a1", "alerts/a2", "orders/o1"}; !slices.Equal(got, want) {
		t.Fatalf("drawn %v, want %v", got, want)
	}
	c.SetPriceLines("alerts", []PriceLine{{ID: "a3", Price: p}})
	m.frame()
	if got, want := ids(), []string{"alerts/a3", "orders/o1"}; !slices.Equal(got, want) {
		t.Errorf("after the alerts' new lines: %v, want %v", got, want)
	}
	c.SetPriceLines("orders", nil)
	m.frame()
	if got, want := ids(), []string{"alerts/a3"}; !slices.Equal(got, want) {
		t.Errorf("after the orders' none: %v, want %v", got, want)
	}
}

// A draggable line follows the pointer from its press on: each move reports "drag" with the price under the
// pointer, snapped to the scale's tick, and the release "drop" with the last one. The chart doesn't pan meanwhile.
// A line that can't be dragged leaves the drag to the plot.
func TestDraggingAPriceLine(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	c.SetPriceLines("orders", []PriceLine{{ID: "o1", Price: p, Label: "Buy 1", Draggable: true}, {ID: "o2", Price: p - 6}})
	m.frame()
	f := &c.last
	d := drawnLine(t, c, "orders", "o1")
	view := c.view
	x := float32(f.plot.Dx()) / 3
	m.press(x, float32(d.y))
	m.drag(x, float32(d.y)+30)
	m.drag(x, float32(d.y)+61)
	want := snapPrice(f.ps.Price((float64(d.y)+61)/f.ratio), f.minMove)
	ev := c.PriceLineEvents()
	if len(ev) == 0 || ev[len(ev)-1] != (PriceLineEvent{Owner: "orders", ID: "o1", Kind: "drag", Price: want}) {
		t.Fatalf("the drag reports %+v, want it to end with a drag to %v", ev, want)
	}
	if r := want / f.minMove; math.Abs(r-math.Round(r)) > 1e-6 {
		t.Errorf("%v isn't on the tick %v", want, f.minMove)
	}
	if ev := c.PriceLineEvents(); len(ev) != 0 {
		t.Errorf("the events are reported again: %+v", ev)
	}
	if got := drawnLine(t, c, "orders", "o1"); got.price != want {
		t.Errorf("while dragged the line is at %v, want %v", got.price, want)
	}
	m.release(x, float32(d.y)+61)
	if ev := c.PriceLineEvents(); !slices.Equal(ev, []PriceLineEvent{{Owner: "orders", ID: "o1", Kind: "drop", Price: want}}) {
		t.Errorf("the release reports %+v, want a drop at %v", ev, want)
	}
	if c.view != view {
		t.Errorf("the chart panned under the dragged line")
	}
	// Until its owner sets its lines again the line stays where it was dropped.
	m.frame()
	if got := drawnLine(t, c, "orders", "o1"); got.price != want {
		t.Errorf("after the drop the line is at %v, want %v", got.price, want)
	}

	o2 := drawnLine(t, c, "orders", "o2")
	m.press(x, float32(o2.y))
	m.drag(x+100, float32(o2.y)+40)
	m.release(x+100, float32(o2.y)+40)
	if ev := c.PriceLineEvents(); len(ev) != 0 || c.view == view {
		t.Errorf("a line that can't be dragged reports %+v; the chart panned: %v", ev, c.view != view)
	}
}

// The × in a line's box reports "close", a click elsewhere on the box or on the line "click", and a press let go
// elsewhere nothing.
func TestTheCloseButton(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	c.SetPriceLines("alerts", []PriceLine{{ID: "a1", Price: p, Label: "Alert", Close: true, Draggable: true}})
	m.frame()
	d := drawnLine(t, c, "alerts", "a1")
	if d.close.Empty() || !d.close.In(d.box) || d.close.Max.X != d.box.Max.X {
		t.Fatalf("the × is at %v, want it at the right end of the box %v", d.close, d.box)
	}
	m.click(middle(d.close))
	if ev := c.PriceLineEvents(); !slices.Equal(ev, []PriceLineEvent{{Owner: "alerts", ID: "a1", Kind: "close", Price: p}}) {
		t.Errorf("a click on the × reports %+v", ev)
	}
	m.click(float32(d.box.Min.X+4), float32(d.y))
	if ev := c.PriceLineEvents(); !slices.Equal(ev, []PriceLineEvent{{Owner: "alerts", ID: "a1", Kind: "click", Price: p}}) {
		t.Errorf("a click on the box reports %+v", ev)
	}
	m.click(float32(c.last.plot.Dx())/4, float32(d.y))
	if ev := c.PriceLineEvents(); !slices.Equal(ev, []PriceLineEvent{{Owner: "alerts", ID: "a1", Kind: "click", Price: p}}) {
		t.Errorf("a click on the line reports %+v", ev)
	}
	m.press(middle(d.close))
	m.release(float32(c.last.plot.Dx())/4, float32(d.y)-200)
	if ev := c.PriceLineEvents(); len(ev) != 0 {
		t.Errorf("a press on the × let go elsewhere reports %+v", ev)
	}
	if !c.PressTaken() {
		t.Errorf("a press on a line isn't the chart's own")
	}
}

// The lines are drawn over the body, which a change of them, or a drag, doesn't draw again.
func TestAPriceLineChangeRebuildsNoBody(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	n := c.BodyBuilds()
	c.SetPriceLines("alerts", []PriceLine{{ID: "a1", Price: p, Label: "Alert", Draggable: true}})
	m.frame()
	c.SetPriceLines("alerts", []PriceLine{{ID: "a1", Price: p + 2, Label: "Alert", Draggable: true}})
	m.frame()
	d := drawnLine(t, c, "alerts", "a1")
	m.press(100, float32(d.y))
	m.drag(100, float32(d.y)+50)
	m.release(100, float32(d.y)+50)
	if got := c.BodyBuilds(); got != n {
		t.Errorf("the body was built %d times more", got-n)
	}
}

// On a percent scale, which a compare puts the chart in, a line is where its price is on that scale, and its tag
// still says the price.
func TestAPriceLineOnAPercentScale(t *testing.T) {
	m := compareMouse(t, ComparePercent)
	c := m.c
	f := &c.last
	if f.ps.Conv.Mode != scale.Percent {
		t.Fatalf("the chart is in mode %v", f.ps.Conv.Mode)
	}
	p := snapPrice(f.ps.Price(f.plotH/3), f.minMove)
	c.SetPriceLines("alerts", []PriceLine{{ID: "a1", Price: p, Label: "Alert"}})
	m.frame()
	d := drawnLine(t, c, "alerts", "a1")
	if want := f.px(f.ps.Y(p)); d.y != want {
		t.Errorf("the line is at row %d, want %d", d.y, want)
	}
	if want := (scale.Conv{Fixed: true, Decimals: f.decimals}).PriceLabel(p); d.tagText != want || strings.Contains(d.tagText, "%") {
		t.Errorf("the tag says %q, want the price %q", d.tagText, want)
	}
}

// A short line starts at its box and ends at the plot's right edge, and a box can sit at the plot's left or in
// its middle: TradingView's "Extended price lines" switched off, and its "Order and position alignment".
func TestAShortLineAndItsBoxsPlace(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	c.SetPriceLines("orders", []PriceLine{{ID: "o1", Price: p, Label: "Buy 1 Limit", Short: true}})
	m.frame()
	f := &c.last
	d := drawnLine(t, c, "orders", "o1")
	if d.span != [2]int{d.box.Min.X, f.plot.Max.X} || d.hit.Min.X != d.box.Min.X {
		t.Errorf("a short line spans %v and is taken from %d, want from its box at %d to the plot's edge %d", d.span, d.hit.Min.X, d.box.Min.X, f.plot.Max.X)
	}
	right := d.box
	c.SetPriceLines("orders", []PriceLine{{ID: "o1", Price: p, Label: "Buy 1 Limit", Align: AlignLeft}})
	m.frame()
	left := drawnLine(t, c, "orders", "o1")
	if left.box.Min.X != f.px(priceLineBoxRight) || left.box.Dx() != right.Dx() || left.span != [2]int{0, f.plot.Max.X} {
		t.Errorf("at the left the box is %v and the line spans %v", left.box, left.span)
	}
	c.SetPriceLines("orders", []PriceLine{{ID: "o1", Price: p, Label: "Buy 1 Limit", Align: AlignCenter}})
	m.frame()
	mid := drawnLine(t, c, "orders", "o1")
	if got, want := (mid.box.Min.X+mid.box.Max.X)/2, f.plot.Max.X/2; got < want-1 || got > want+1 {
		t.Errorf("in the middle the box is %v, its middle at %d, want %d", mid.box, got, want)
	}
}

// A line whose × shows on hover has it only while the pointer is on the line's row: TradingView's "Trading
// controls: Visible on mouse over".
func TestTheCloseButtonOnHover(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	c.SetPriceLines("orders", []PriceLine{{ID: "o1", Price: p, Label: "Buy 1 Limit", Close: true, CloseOnHover: true}})
	m.hover(200, 5)
	m.frame()
	d := drawnLine(t, c, "orders", "o1")
	if !d.close.Empty() {
		t.Fatalf("away from the line the × is at %v", d.close)
	}
	away := d.box.Dx()
	m.hover(200, float32(d.y))
	m.frame()
	d = drawnLine(t, c, "orders", "o1")
	if d.close.Empty() || d.box.Dx() <= away {
		t.Fatalf("on the line's row the × is at %v in a box %d wide, %d without it", d.close, d.box.Dx(), away)
	}
	m.click(middle(d.close))
	if ev := c.PriceLineEvents(); len(ev) != 1 || ev[0].Kind != "close" {
		t.Errorf("a click on it told %+v", ev)
	}
}

// An alert's line is tradingview.com's (measurements 50.2 and 50.9): no label and no tag on the axis until the
// pointer is on its row, then a box 20 high in the middle of the plot with a bin at its right end, which
// reports "close", and the price as a tag on the axis.
func TestAnAlertsLineShowsItsLabelUnderThePointer(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	c.SetPriceLines("alerts", []PriceLine{{ID: "a1", Price: p, Color: theme.Hex("#dbdbdb"), Dash: []float32{5, 6}, Label: "BTCUSDT Crossing 46,020.00", Draggable: true, Alert: true}})
	m.hover(float32(c.last.plot.Dx())/4, 10)
	d := drawnLine(t, c, "alerts", "a1")
	f := &c.last
	if !d.alert || d.hovered || !d.box.Empty() || !d.tag.Empty() || d.span != [2]int{0, f.plot.Max.X} || d.dashes < 10 {
		t.Fatalf("away from the pointer the line is %+v: want no box and no tag, dashed across the plot", d)
	}
	m.hover(float32(f.plot.Dx())/4, float32(d.y))
	d = drawnLine(t, c, "alerts", "a1")
	if !d.hovered || d.box.Dy() != f.px(20) || !d.box.In(f.plot) || !(d.box.Min.Y < d.y && d.y < d.box.Max.Y) {
		t.Fatalf("under the pointer the label's box is %v on row %d", d.box, d.y)
	}
	if mid := (d.box.Min.X + d.box.Max.X) / 2; mid < f.plot.Dx()/2-1 || mid > f.plot.Dx()/2+1 {
		t.Errorf("the box %v isn't in the middle of the plot, %d wide", d.box, f.plot.Dx())
	}
	if d.close.Empty() || !d.close.In(d.box) || d.close.Dx() != f.px(25) || d.tag.Empty() {
		t.Errorf("the bin's part is %v in the box %v, and the axis' tag %v", d.close, d.box, d.tag)
	}
	m.click(middle(d.close))
	if ev := c.PriceLineEvents(); !slices.Equal(ev, []PriceLineEvent{{Owner: "alerts", ID: "a1", Kind: "close", Price: p}}) {
		t.Errorf("a click on the bin reports %+v", ev)
	}
}

// Of two alerts' lines a few pixels apart only the nearer one to the pointer shows its label, and a press on
// its bin or its box is its own even where another line's band reaches: an order's line 3 px under an alert
// isn't dragged by a press on the alert's bin.
func TestAnAlertsBoxWinsOverALineNearIt(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	f := &c.last
	step := f.ps.Price(f.plotH/2) - f.ps.Price(f.plotH/2+3) // 3 dp of price
	c.SetPriceLines("alerts", []PriceLine{
		{ID: "a1", Price: p, Label: "BTCUSDT Crossing 100.00", Draggable: true, Alert: true},
		{ID: "a2", Price: p + 2*step, Label: "BTCUSDT Crossing 101.00", Draggable: true, Alert: true},
	})
	c.SetPriceLines("orders", []PriceLine{{ID: "o1", Price: p - step, Label: "Buy 1", Draggable: true}})
	m.frame()
	y := drawnLine(t, c, "alerts", "a1").y
	m.hover(float32(f.plot.Dx())/4, float32(y+f.px(1)))
	a1, a2, o1 := drawnLine(t, c, "alerts", "a1"), drawnLine(t, c, "alerts", "a2"), drawnLine(t, c, "orders", "o1")
	if !a1.hovered || a2.hovered || a1.box.Empty() || !a2.box.Empty() {
		t.Fatalf("with the pointer 1 from a1 and 5 from a2: a1 hovered %v with box %v, a2 hovered %v with box %v", a1.hovered, a1.box, a2.hovered, a2.box)
	}
	// The order's band covers the lower rows of the alert's bin.
	at := image.Pt((a1.close.Min.X+a1.close.Max.X)/2, o1.y)
	if !at.In(a1.close) || !at.In(o1.hit) {
		t.Fatalf("the point %v isn't on both the bin %v and the order's band %v", at, a1.close, o1.hit)
	}
	m.click(float32(at.X), float32(at.Y))
	if ev := c.PriceLineEvents(); len(ev) != 1 || ev[0].Owner != "alerts" || ev[0].ID != "a1" || ev[0].Kind != "close" {
		t.Errorf("a click on the alert's bin over the order's band reports %+v", ev)
	}
	at.X = a1.box.Min.X + f.px(10)
	m.press(float32(at.X), float32(at.Y))
	m.drag(float32(at.X), float32(at.Y-f.px(40)))
	m.release(float32(at.X), float32(at.Y-f.px(40)))
	for _, e := range c.PriceLineEvents() {
		if e.Owner != "alerts" || e.ID != "a1" {
			t.Errorf("a drag from the alert's box moved %+v", e)
		}
	}
}

// A drag that ends without a release, because the pointer was taken away, reports "cancel" and puts the line
// back at its price. A press that didn't move reports nothing.
func TestACancelledDragOfAPriceLine(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	c.SetPriceLines("orders", []PriceLine{{ID: "o1", Price: p, Label: "Buy 1", Draggable: true}})
	m.frame()
	d := drawnLine(t, c, "orders", "o1")
	x := float32(c.last.plot.Dx()) / 3
	m.press(x, float32(d.y))
	c.priceLineCancel()
	if ev := c.PriceLineEvents(); len(ev) != 0 {
		t.Fatalf("a cancelled press reports %+v", ev)
	}
	m.press(x, float32(d.y))
	m.drag(x, float32(d.y)+40)
	c.PriceLineEvents()
	c.priceLineCancel()
	if ev := c.PriceLineEvents(); !slices.Equal(ev, []PriceLineEvent{{Owner: "orders", ID: "o1", Kind: "cancel", Price: p}}) {
		t.Fatalf("the cancelled drag reports %+v, want one cancel at %v", ev, p)
	}
	m.frame()
	if got := drawnLine(t, c, "orders", "o1"); got.price != p {
		t.Errorf("after the cancel the line is at %v, want its own %v", got.price, p)
	}
}
