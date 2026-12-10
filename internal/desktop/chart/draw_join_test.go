package chart

import (
	"image"
	"math"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// The layer's two parts (PR 6) drawn pane by pane (PR 10), and the tools of one track in the panes of the other.

// partsIn counts the layer's line shapes of colour col inside and outside r, under the series and over them.
func partsIn(c *Chart, col string, r image.Rectangle) (inUnder, inOver, outUnder, outOver int) {
	for _, s := range shapesOf(c, shapeLine) {
		if s.col != theme.Hex(col) {
			continue
		}
		box := image.Rect(int(s.min.X), int(s.min.Y), int(math.Ceil(float64(s.max.X))), int(math.Ceil(float64(s.max.Y))))
		switch in := box.In(r.Inset(-1)); {
		case in && s.over:
			inOver++
		case in:
			inUnder++
		case s.over:
			outOver++
		default:
			outUnder++
		}
	}
	return
}

// A drawing in an indicator's pane is under that pane's studies, as one in the price pane is under the candles,
// and over them while it is selected or under the pointer. Both parts are cut off at the drawing's pane. Each
// change builds the layer once, and a frame or a pointer move that changes nothing builds nothing.
func TestAPaneDrawingIsUnderItsStudiesButTheSelected(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	const red = "#f23645"
	c.SetDrawings([]drawings.Drawing{
		trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 104, blue()),
		func() drawings.Drawing {
			d := paneTrend(t, c, "p", "rsi", 1940, 40, 1980, 60)
			d.Raw.Color = new(red)
			d, _ = drawings.Decode(d.Raw)
			return d
		}()}, 1)
	m.frame()
	pane := c.last.panes[0].rect
	if in, inOver, out, outOver := partsIn(c, red, pane); in == 0 || inOver+out+outOver != 0 {
		t.Errorf("nothing selected: the pane's drawing has %d shapes under and %d over in its pane, %d outside", in, inOver, out+outOver)
	}
	if in, inOver, out, outOver := partsIn(c, blue(), pane); out == 0 || in+inOver+outOver != 0 {
		t.Errorf("nothing selected: the price pane's drawing has %d shapes under, %d over, %d in RSI's pane", out, outOver, in+inOver)
	}

	builds := c.DrawingBuilds()
	c.Select("p")
	m.frame()
	if n := c.DrawingBuilds() - builds; n != 1 {
		t.Errorf("selecting built the layer %d times", n)
	}
	if in, inOver, out, outOver := partsIn(c, red, pane); inOver == 0 || in+out+outOver != 0 {
		t.Errorf("selected: the pane's drawing has %d shapes over and %d under in its pane, %d outside", inOver, in, out+outOver)
	}
	if _, _, out, outOver := partsIn(c, blue(), pane); out == 0 || outOver != 0 {
		t.Errorf("the other selected: the price pane's drawing has %d shapes under and %d over", out, outOver)
	}
	hs := shapesOf(c, shapeHandle)
	if len(hs) == 0 {
		t.Fatal("the selected drawing has no handles")
	}
	for _, h := range hs {
		if !h.over || h.min.Y < float32(pane.Min.Y)-8 {
			t.Errorf("a handle at %v, over %v: want over the series in RSI's pane at %v", h.min, h.over, pane)
		}
	}

	// Frames and pointer moves over nothing build nothing.
	builds = c.DrawingBuilds()
	m.frame()
	m.hover(40, 40)
	m.hover(60, 50)
	m.hover(60, float32(pane.Min.Y+4))
	if n := c.DrawingBuilds() - builds; n != 0 {
		t.Errorf("%d builds while the pointer moved over nothing", n)
	}

	// Under the pointer, not selected, it is over the series too, after one build.
	c.Select("")
	m.frame()
	x0, y0 := m.inPane(1940, 40)
	x1, y1 := m.inPane(1980, 60)
	builds = c.DrawingBuilds()
	m.hover((x0+x1)/2, (y0+y1)/2)
	if n := c.DrawingBuilds() - builds; n != 1 || c.drawIn.hoverID != "p" {
		t.Errorf("the pointer on %q built the layer %d times", c.drawIn.hoverID, n)
	}
	if _, inOver, _, _ := partsIn(c, red, pane); inOver == 0 {
		t.Error("under the pointer the pane's drawing isn't over the series")
	}
}

// A fill over the series is painted again over the candles inside it (PR 6's tint). An indicator's pane has no
// candles: a selected Rectangle there is one fill, whatever candles are at the same place in the price pane's
// own coordinates.
func TestAFillOverAnIndicatorPaneTintsNothing(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	rect := func(pane string, p0, p1 float64) drawings.Drawing {
		raw := state.Drawing{ID: new("r"), Type: new("rect"), Color: new("#9c27b0"),
			Points: []state.Point{{Time: new(barTime(c, 1900)), Price: new(p0)}, {Time: new(barTime(c, 1960)), Price: new(p1)}}}
		if pane != "" {
			raw.Pane = &pane
		}
		d, ok := drawings.Decode(raw)
		if !ok {
			t.Fatal("no Rectangle")
		}
		return d
	}
	fills := func() int { return len(shapesOf(c, shapeFill)) }
	c.SetDrawings([]drawings.Drawing{rect("", 90, 120)}, 1)
	c.Select("r")
	m.frame()
	if fills() < 2 {
		t.Fatalf("a selected Rectangle over the candles has %d fills: the test's box has no candle in it", fills())
	}
	c.SetDrawings([]drawings.Drawing{rect("rsi", 20, 80)}, 2)
	c.Select("r")
	m.frame()
	if n := fills(); n != 1 {
		t.Errorf("a selected Rectangle in RSI's pane has %d fills, want its own alone", n)
	}
}

// PR 6's re-review, N1, in an indicator's pane: the frame that places a drawing whose last click lands on
// another one there builds the layer once, with that one drawn over the series.
func TestAPlacementInAPaneBuildsTheLayerOnce(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{paneTrend(t, c, "p", "rsi", 1940, 40, 1980, 60)}, 1)
	m.frame()
	c.ArmTool("trend")
	x, y := m.inPane(1930, 30)
	m.click(x, y)
	x, y = m.inPane(1960, 50) // on p
	m.sendMods(pointer.Press, pointer.ButtonPrimary, x, y, 0)
	builds := c.DrawingBuilds()
	m.sendMods(pointer.Release, 0, x, y, key.Modifiers(0))
	if n := c.DrawingBuilds() - builds; n != 1 {
		t.Errorf("the frame of the release built the layer %d times", n)
	}
	if k := (layerKey{c.bodyKey, c.draw.ver, c.draw.seq}); !c.draw.ok || c.draw.key != k {
		t.Error("the frame's layer isn't the one for what it shows")
	}
	builds = c.DrawingBuilds()
	m.frame()
	if c.DrawingBuilds() != builds {
		t.Error("the next frame built the layer again")
	}
}

// A fixed measure goes at the next press anywhere on the chart (24.6), also one that the crosshair's plus button
// or a right-click menu takes (PR 6's Measure under PR 10's controls).
func TestAFixedMeasureGoesAtAPressOnAControl(t *testing.T) {
	m := plusMouse(t)
	c := m.c
	measure := func() {
		c.ArmTool("tool:measure")
		m.pressAt(1900, 101)
		m.pressAt(1950, 103)
		if !c.MeasureShown() || c.Measuring() {
			t.Fatalf("no fixed measure: shown %v, armed %v", c.MeasureShown(), c.Measuring())
		}
	}
	plus := func() (float32, float32) {
		m.hover(400, 300)
		b := c.plus.box
		return float32(b.Min.X+b.Max.X) / 2, float32(b.Min.Y+b.Max.Y) / 2
	}
	measure()
	x, y := plus()
	m.hover(x, y)
	c.DrawingEvents()
	m.click(x, y)
	if c.MeasureShown() {
		t.Error("a press on the plus button left the fixed measure")
	}
	if evs := c.DrawingEvents(); len(evs) != 1 || evs[0].Act != PlusClicked {
		t.Errorf("the press on the plus button gave %+v", evs)
	}
	measure()
	m.send(pointer.Press, pointer.ButtonSecondary, 400, 300)
	m.send(pointer.Release, 0, 400, 300)
	if c.MeasureShown() {
		t.Error("a right press left the fixed measure")
	}
}
