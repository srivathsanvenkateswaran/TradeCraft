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

// The marks go after the title, before the values, and the buttons after the values, each owner's in the order of
// the owners' names whatever order they came in; a click on one reports its id. Without any the legend's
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
		{ID: "sell", Text: "101.50", Sub: "Sell", Fill: theme.Hex("#f23645")},
		{ID: "buy", Text: "101.52", Sub: "Buy", Fill: theme.Hex("#2962ff")},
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
	sell, buy := extraHit(t, c, "sell"), extraHit(t, c, "buy")
	if !(last <= sell.Min.X && sell.Max.X <= buy.Min.X) {
		t.Errorf("the values end at %d, Sell is at %v and Buy at %v: want the buttons after the values, Sell first", last, sell, buy)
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
			{ID: "sell", Text: "101.50", Sub: "Sell", Fill: theme.Hex("#f23645")},
			{ID: "buy", Text: "101.52", Sub: "Buy", Fill: theme.Hex("#2962ff")},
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

// An owner takes the clicks on its own extras, by the prefix of their ids, and leaves the others' to theirs.
func TestAnOwnerTakesOnlyItsClicks(t *testing.T) {
	c := testChart()
	c.extras.events = []string{"trading:buy", "status:market", "trading:sell"}
	if got := c.TakeLegendExtraEvents("trading:"); !slices.Equal(got, []string{"trading:buy", "trading:sell"}) {
		t.Errorf("trading took %q", got)
	}
	if got := c.TakeLegendExtraEvents("status:"); !slices.Equal(got, []string{"status:market"}) {
		t.Errorf("status took %q", got)
	}
	if got := c.LegendExtraEvents(); len(got) != 0 {
		t.Errorf("left %q", got)
	}
}
