package chart

import (
	"gioui.org/layout"
	"image"
	"slices"
	"testing"

	"tradecraft/internal/desktop/theme"
)

// extraHit is where the legend last drew the extra with id.
func extraHit(t *testing.T, c *Chart, id string) image.Rectangle {
	t.Helper()
	r, ok := hitOf(c, ActExtra, extraPrefix+id)
	if !ok {
		t.Fatalf("no extra %q was drawn; hits: %+v", id, c.leg.hits)
	}
	return r
}

// drawnTextOf is where the legend last drew the text s.
func drawnTextOf(t *testing.T, c *Chart, s string) image.Rectangle {
	t.Helper()
	for _, d := range c.leg.texts {
		if d.s == s {
			return d.r
		}
	}
	t.Fatalf("the legend drew no %q", s)
	return image.Rectangle{}
}

// The marks go after the title, before the values, and the buttons on a line of their own under the values, each
// owner's in the order of the owners' names whatever order they came in; a click on one reports its id. Without any the legend's
// recording is the one it was before, byte for byte.
func TestLegendExtrasAfterTheTitle(t *testing.T) {
	c, m := legendMouse()
	before := dump(&c.leg.ops).sum
	builds := c.leg.builds
	c.SetLegendExtras("status", nil, nil)
	m.frame()
	if got := dump(&c.leg.ops).sum; got != before {
		t.Errorf("an owner without extras changed the legend's recording")
	}
	plain := testChart()
	newMouse(plain)
	if got := dump(&plain.leg.ops).sum; got != before {
		t.Errorf("a chart that never had extras records another legend")
	}

	c.SetLegendExtras("trade", nil, []LegendButton{
		{ID: "sell", Text: "Sell", Sub: "101.50", Color: theme.Hex("#f23645")},
		{ID: "buy", Text: "Buy", Sub: "101.52", Color: theme.Hex("#2962ff")},
	})
	c.SetLegendExtras("status", []LegendMark{{ID: "market", Text: "Open", Tip: "Market open", Color: theme.Hex("#089981")}}, nil)
	c.SetLegendExtras("fresh", []LegendMark{{ID: "delayed", Text: "15 min delayed", Color: theme.Hex("#ff9800")}}, nil)
	m.frame()
	if c.leg.builds == builds {
		t.Fatalf("the legend wasn't drawn again for its extras")
	}
	title := drawnTextOf(t, c, legendTitle(c.data))
	open := drawnTextOf(t, c, "O")
	delayed, market := extraHit(t, c, "delayed"), extraHit(t, c, "market")
	if !(title.Max.X <= delayed.Min.X && delayed.Max.X <= market.Min.X && market.Max.X <= open.Min.X) {
		t.Errorf("title %v, marks %v and %v, values from %v: want the marks between the title and the values", title, delayed, market, open)
	}
	last := 0
	for _, d := range c.leg.texts {
		if d.r.Min.Y == open.Min.Y {
			last = max(last, d.r.Max.X)
		}
	}
	// TradingView Desktop's buttons (measurements 47.2): 4 under the values' line, 34 high, the first where the
	// title's text starts, the next 8 after it.
	sell, buy := extraHit(t, c, "sell"), extraHit(t, c, "buy")
	px := c.last.px
	if sell.Min.Y != px(4+24+4) || sell.Dy() != px(34) || sell.Min.X != title.Min.X {
		t.Errorf("Sell is at %v, the values' line at %v and the title at %v: want it 4 under the line, 34 high, at the title's left", sell, open, title)
	}
	if buy.Min.X != sell.Max.X+px(8) || buy.Min.Y != sell.Min.Y || buy.Dy() != sell.Dy() {
		t.Errorf("Buy is at %v, Sell at %v: want Buy 8 after Sell on its line", buy, sell)
	}
	if last == 0 {
		t.Error("no values were drawn")
	}
	// The price is over the name, which is in capitals.
	price, name := drawnTextOf(t, c, "101.50"), drawnTextOf(t, c, "SELL")
	if !(price.In(sell) && name.In(sell) && price.Max.Y <= name.Min.Y+px(1)) {
		t.Errorf("the price is at %v and the name at %v in %v: want the price over the name", price, name, sell)
	}

	if r, ok := c.LegendExtra("market"); !ok || r != c.outRect(market) {
		t.Errorf("LegendExtra says the mark is at %v, %v; it was drawn at %v", r, ok, market)
	}
	if _, ok := c.LegendExtra("nothing"); ok {
		t.Error("LegendExtra found an extra nobody set")
	}
	m.hover(middle(market))
	if tip := c.LegendTip(); tip != "Market open" {
		t.Errorf("the mark's tooltip is %q", tip)
	}
	m.click(middle(buy))
	if ev := c.LegendExtraEvents(); !slices.Equal(ev, []string{"buy"}) {
		t.Errorf("a click on Buy reports %v", ev)
	}
	if ev := c.LegendExtraEvents(); len(ev) != 0 {
		t.Errorf("the click is reported again: %v", ev)
	}
	if ev := c.LegendEvents(); len(ev) != 0 {
		t.Errorf("a click on an extra is a legend event too: %v", ev)
	}

	c.SetLegendExtras("trade", nil, nil)
	c.SetLegendExtras("status", nil, nil)
	c.SetLegendExtras("fresh", nil, nil)
	m.hover(5, -50) // off the chart, as the mouse was at first
	m.frame()
	if got := dump(&c.leg.ops).sum; got != before {
		t.Errorf("with the extras gone the legend isn't what it was")
	}
}

// The legend counts its marks and buttons in what fits: in a narrow chart the buttons end before the
// plot's right edge, with the values going under the title when both don't fit beside it, and the marks
// take their room from the title, which is cut short for them.
func TestLegendExtrasFitANarrowChart(t *testing.T) {
	ids := []string{"sell", "buy", "market", "delayed"}
	full := map[string]image.Point{}
	// Down to a chart of 300 dp (the test's window is at 2×): under that two buttons and a value don't fit
	// the plot at all, and the last of them is cut at the pane's edge.
	for width := 1200; width >= 600; width -= 40 {
		c := testChart()
		m := newMouse(c)
		m.gtx.Constraints = layout.Exact(image.Pt(width, 500))
		c.SetLegendExtras("trade", nil, []LegendButton{
			{ID: "sell", Text: "Sell", Sub: "101.50", Color: theme.Hex("#f23645")},
			{ID: "buy", Text: "Buy", Sub: "101.52", Color: theme.Hex("#2962ff")},
		})
		c.SetLegendExtras("status", []LegendMark{{ID: "market", Text: "Open", Color: theme.Hex("#089981")},
			{ID: "delayed", Text: "15 min delayed", Color: theme.Hex("#ff9800")}}, nil)
		m.frame()
		for _, id := range ids {
			// A hit is what of the mark or button is in the pane: cut short, it is narrower than in a wide chart.
			r, ok := hitOf(c, ActExtra, extraPrefix+id)
			if width == 1200 {
				full[id] = r.Size()
				continue
			}
			if !ok || r.Size() != full[id] {
				t.Errorf("at %d wide %s is %v (drawn %v), want all of its %v", width, id, r, ok, full[id])
			}
		}
	}
}

// The same marks set again change nothing: the body isn't built for them.
func TestTheSameTradeMarksBuildNoBody(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	marks := tradeMarks(c)
	c.SetTradeMarks("strategy", marks)
	m.frame()
	builds := c.BodyBuilds()
	c.SetTradeMarks("strategy", slices.Clone(marks))
	c.SetTradeMarks("none", nil)
	m.frame()
	if got := c.BodyBuilds() - builds; got != 0 {
		t.Errorf("the same marks built the body %d times", got)
	}
	c.SetTradeMarks("strategy", marks[:1])
	m.frame()
	if c.BodyBuilds() == builds {
		t.Error("other marks didn't build the body")
	}
}

// The rows under the symbol's start 4 under the buttons, as TradingView Desktop's do (measurements 47.2), and
// without buttons where they always did.
func TestLegendRowsStartUnderTheButtons(t *testing.T) {
	c, m := legendMouse(emaStudy(2000))
	m.frame()
	plain, ok := hitOf(c, actRow, "e1")
	if !ok {
		t.Fatal("the study has no row")
	}
	c.SetLegendExtras("trade", nil, []LegendButton{
		{ID: "sell", Text: "Sell", Sub: "101.50", Color: theme.Hex("#f23645")},
		{ID: "buy", Text: "Buy", Sub: "101.52", Color: theme.Hex("#2962ff")},
	})
	m.frame()
	row, ok := hitOf(c, actRow, "e1")
	sell := extraHit(t, c, "sell")
	px := c.last.px
	if !ok || row.Min.Y-plain.Min.Y != px(4+34+4) {
		t.Errorf("the study's row is at %v with the buttons (Sell %v) and at %v without: want it %d lower", row, sell, plain, px(42))
	}
}

// On a pane too narrow for them the buttons end before the chip of the rows that don't fit: a button that
// doesn't fit before it whole is left out, as a price that doesn't fit is (fitPrices), never drawn under the
// chip or cut at the pane's edge. TradingView Desktop's legend at such a width couldn't be seen (P).
func TestLegendButtonsStayClearOfTheChip(t *testing.T) {
	wide := smallMouse(t, 900, 600)
	wide.c.SetLegendExtras("trade", nil, []LegendButton{
		{ID: "sell", Text: "Sell", Sub: "101.50", Color: theme.Hex("#f23645")},
		{ID: "buy", Text: "Buy", Sub: "101.52", Color: theme.Hex("#2962ff")},
	})
	wide.frame()
	full := map[string]image.Point{"sell": extraHit(t, wide.c, "sell").Size(), "buy": extraHit(t, wide.c, "buy").Size()}
	sawChip, sawDropped := false, false
	for _, size := range [][2]int{{290, 170}, {240, 150}, {200, 120}, {160, 120}, {120, 100}} {
		m := smallMouse(t, size[0], size[1])
		c := m.c
		c.SetLegendExtras("trade", nil, []LegendButton{
			{ID: "sell", Text: "Sell", Sub: "101.50", Color: theme.Hex("#f23645")},
			{ID: "buy", Text: "Buy", Sub: "101.52", Color: theme.Hex("#2962ff")},
		})
		m.frame()
		chip, chipOK := foldChip(c)
		sawChip = sawChip || chipOK
		area := c.last.legendArea()
		for _, id := range []string{"sell", "buy"} {
			r, ok := hitOf(c, ActExtra, extraPrefix+id)
			if !ok {
				sawDropped = true
				continue
			}
			if r.Size() != full[id] {
				t.Errorf("%v: %s is cut to %v, want all of %v or none", size, id, r, full[id])
			}
			if chipOK && r.Overlaps(chip) {
				t.Errorf("%v: %s at %v runs under the chip at %v", size, id, r, chip)
			}
			if r.Max.X > area.Max.X {
				t.Errorf("%v: %s at %v is past the legend's edge %d", size, id, r, area.Max.X)
			}
		}
	}
	if !sawChip || !sawDropped {
		t.Errorf("the sizes tried never had a chip (%v) or a button left out (%v)", sawChip, sawDropped)
	}
}

// Under the pointer tradingview.com's Sell and Buy keep their texts' colour and get a tinted fill and a darker
// line (measurements 48): Sell #ffebec / #331f20 with a line of #cc2f3c, Buy #e3effd / #132042 with #1e53e5.
func TestALegendButtonUnderThePointerIsTinted(t *testing.T) {
	sell := LegendButton{ID: "sell", Text: "Sell", Color: theme.Hex("#f23645"), Over: theme.Hex("#331f20"), OverLight: theme.Hex("#ffebec"), OverLine: theme.Hex("#cc2f3c")}
	for _, c := range []struct {
		th               theme.Tokens
		over             bool
		text, fill, line string
	}{
		{theme.Dark, false, "#f23645", "#000000", "#f23645"},
		{theme.Light, false, "#f23645", "#ffffff", "#f23645"},
		{theme.Dark, true, "#f23645", "#331f20", "#cc2f3c"},
		{theme.Light, true, "#f23645", "#ffebec", "#cc2f3c"},
	} {
		text, fill, line := sell.look(c.th, c.over)
		if text != theme.Hex(c.text) || fill != theme.Hex(c.fill) || line != theme.Hex(c.line) {
			t.Errorf("%s, under the pointer %v: text %v on %v with a line of %v, want %s on %s with %s", c.th.Name, c.over, text, fill, line, c.text, c.fill, c.line)
		}
	}
	// A button that names no colours for it keeps its look under the pointer.
	plain := LegendButton{ID: "x", Color: theme.Hex("#2962ff")}
	if text, fill, line := plain.look(theme.Dark, true); text != plain.Color || fill != theme.Dark.Bg || line != plain.Color {
		t.Errorf("a button without colours for the pointer is %v on %v with %v", text, fill, line)
	}
}

// A button's Before is drawn between it and the one before it, as tradingview.com's spread between Sell and
// Buy (measured 2026-12-21): 8 after the first button, the text in the legend's colour in the middle of the
// line's height, 8 before the second.
func TestTheSpreadIsBetweenTheButtons(t *testing.T) {
	c, m := legendMouse()
	c.SetLegendExtras("trade", nil, []LegendButton{
		{ID: "sell", Text: "Sell", Sub: "101.50", Color: theme.Hex("#f23645")},
		{ID: "buy", Text: "Buy", Sub: "101.52", Before: "0.02", Color: theme.Hex("#2962ff")},
	})
	m.frame()
	sell, buy := extraHit(t, c, "sell"), extraHit(t, c, "buy")
	spread := drawnTextOf(t, c, "0.02")
	px := c.last.px
	if spread.Min.X != sell.Max.X+px(8) || buy.Min.X != spread.Max.X+px(8) {
		t.Errorf("Sell ends at %d, the spread is %v and Buy starts at %d: want 8 at each side", sell.Max.X, spread, buy.Min.X)
	}
	if mid, want := (spread.Min.Y+spread.Max.Y)/2, (sell.Min.Y+sell.Max.Y)/2; mid < want-1 || mid > want+1 {
		t.Errorf("the spread's middle is at %d, the buttons' at %d", mid, want)
	}
}
