package chart

import (
	"slices"
	"testing"
)

// positionLine is a position's line with TradingView's two ghost tabs.
func positionLine(p float64) PriceLine {
	return PriceLine{ID: "position", Price: p, Color: alertOrange, Head: "1", Label: "+1.00 USD",
		Tabs: []LineTab{{Kind: "tp", Label: "TP", Above: true}, {Kind: "sl", Label: "SL"}}}
}

// A position's ghost tabs show while the pointer is at its box, TP over it and SL under it with their left at
// the box's, and stay while the pointer goes from the box to one of them.
func TestTheGhostTabsShowAtTheBox(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	c.SetPriceLines("orders", []PriceLine{positionLine(p)})
	m.frame()
	d := drawnLine(t, c, "orders", "position")
	if d.ntabs != 0 {
		t.Fatalf("away from the line %d tabs show", d.ntabs)
	}
	m.hover(float32(d.box.Min.X+4), float32(d.y))
	d = drawnLine(t, c, "orders", "position")
	if d.ntabs != 2 {
		t.Fatalf("on the box %d tabs show, want TP and SL", d.ntabs)
	}
	tp, ok := c.PriceLineTab("orders", "position", "tp")
	sl, ok2 := c.PriceLineTab("orders", "position", "sl")
	f := &c.last
	if !ok || !ok2 || tp.Max.Y != d.box.Min.Y-f.px(lineTabGap) || sl.Min.Y != d.box.Max.Y+f.px(lineTabGap) || tp.Min.X != d.box.Min.X || sl.Min.X != d.box.Min.X ||
		tp.Dy() != d.box.Dy() || sl.Dy() != d.box.Dy() {
		t.Errorf("TP is at %v and SL at %v beside the box %v", tp, sl, d.box)
	}
	// On the tab itself, which is off the line's row, they still show.
	m.hover(float32(tp.Min.X+3), float32(tp.Min.Y+3))
	if d := drawnLine(t, c, "orders", "position"); d.ntabs != 2 {
		t.Errorf("with the pointer on TP %d tabs show", d.ntabs)
	}
	m.hover(float32(tp.Min.X+3), float32(tp.Min.Y-40))
	if d := drawnLine(t, c, "orders", "position"); d.ntabs != 0 {
		t.Errorf("with the pointer away %d tabs show", d.ntabs)
	}
}

// A tab dragged out reports the price under the pointer with the tab's kind, and the drop; the position's line
// stays where it is, and nothing is held for it. The chart doesn't pan.
func TestDraggingAGhostTab(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	c.SetPriceLines("orders", []PriceLine{positionLine(p)})
	m.frame()
	d := drawnLine(t, c, "orders", "position")
	m.hover(float32(d.box.Min.X+4), float32(d.y))
	tp, _ := c.PriceLineTab("orders", "position", "tp")
	view := c.view
	x, y := float32(tp.Min.X+5), float32(tp.Min.Y+5)
	m.hover(x, y)
	m.press(x, y)
	m.drag(x, y-40)
	m.drag(x, y-80)
	f := &c.last
	want := snapPrice(f.ps.Price((float64(y)-80)/f.ratio), f.minMove)
	ev := c.PriceLineEvents()
	if len(ev) == 0 || ev[len(ev)-1] != (PriceLineEvent{Owner: "orders", ID: "position", Kind: "drag", Price: want, Part: "tp"}) {
		t.Fatalf("the drag reports %+v, want it to end with TP at %v", ev, want)
	}
	if got := drawnLine(t, c, "orders", "position"); got.price != p || got.ntabs != 0 {
		t.Errorf("while its tab is dragged the position's line is at %v with %d tabs, want it at %v with none", got.price, got.ntabs, p)
	}
	m.release(x, y-80)
	if ev := c.PriceLineEvents(); !slices.Equal(ev, []PriceLineEvent{{Owner: "orders", ID: "position", Kind: "drop", Price: want, Part: "tp"}}) {
		t.Errorf("the release reports %+v", ev)
	}
	m.frame()
	if got := drawnLine(t, c, "orders", "position"); got.price != p || c.view != view {
		t.Errorf("after the drop the line is at %v, want %v; the chart panned: %v", got.price, p, c.view != view)
	}
	// A press let go on the tab is nothing.
	m.hover(float32(d.box.Min.X+4), float32(d.y))
	m.hover(x, y)
	m.click(x, y)
	if ev := c.PriceLineEvents(); len(ev) != 0 {
		t.Errorf("a click on a tab reports %+v", ev)
	}
	// A drag that is taken away says so, with the tab.
	m.press(x, y)
	m.drag(x, y-60)
	c.PriceLineEvents()
	m.cancel()
	if ev := c.PriceLineEvents(); len(ev) != 1 || ev[0].Kind != "cancel" || ev[0].Part != "tp" {
		t.Errorf("a cancelled drag reports %+v", ev)
	}
}

// An order's box has TradingView's grip at its left, which makes the box wider by its cell; with the controls
// on mouse over it shows as the × does.
func TestAnOrdersGrip(t *testing.T) {
	m, p := linesMouse(t)
	c := m.c
	line := PriceLine{ID: "o1", Price: p, Color: alertOrange, Head: "1", Label: "Buy limit", Draggable: true}
	c.SetPriceLines("orders", []PriceLine{line})
	m.frame()
	bare := drawnLine(t, c, "orders", "o1").box
	line.Grip = true
	c.SetPriceLines("orders", []PriceLine{line})
	m.frame()
	f := &c.last
	if got := drawnLine(t, c, "orders", "o1").box; got.Dx() != bare.Dx()+f.px(lineGripW) || got.Max.X != bare.Max.X {
		t.Errorf("with a grip the box is %v, want %v wider at its left by %d", got, bare, f.px(lineGripW))
	}
	line.CloseOnHover = true
	c.SetPriceLines("orders", []PriceLine{line})
	m.frame()
	if got := drawnLine(t, c, "orders", "o1").box; got != bare {
		t.Errorf("away from the line the box is %v, want it without the grip, %v", got, bare)
	}
	m.hover(float32(bare.Min.X-30), float32(drawnLine(t, c, "orders", "o1").y))
	if got := drawnLine(t, c, "orders", "o1").box; got.Dx() != bare.Dx()+f.px(lineGripW) {
		t.Errorf("on the line's row the box is %v, want the grip", got)
	}
}
