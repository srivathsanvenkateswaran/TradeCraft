package chart

import (
	"image"
	"math"
	"testing"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

var (
	markBlue = theme.Hex("#2962ff")
	markBand = theme.ForLinearBlend(theme.RGBA(41, 98, 255, 0.25), Dark.Bg) // testChart's theme
)

// marksOf is the axis marks of kind k the last frame drew.
func marksOf(c *Chart, k axisMarkKind) []axisMarkRec {
	var out []axisMarkRec
	for _, m := range c.draw.axisMarks {
		if m.kind == k {
			out = append(out, m)
		}
	}
	return out
}

// A selected Trendline has a label on each point's price and bar, and a band on each axis between them.
func TestSelectedDrawingMarksTheAxes(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	m.hover(m.onLine(0.5))
	f := &c.last
	prices := marksOf(c, markPriceLabel)
	if len(prices) != 2 {
		t.Fatalf("%d price labels", len(prices))
	}
	for k, p := range []float64{100, 104} {
		l := prices[k]
		mid := float64(l.box.Min.Y+l.box.Max.Y) / 2
		if l.col != markBlue || math.Abs(mid-f.ps.Y(p)*f.ratio) > 1 {
			t.Errorf("the label of %v is %+v, its middle %v, want %v", p, l, mid, f.ps.Y(p)*f.ratio)
		}
		// From 1 dp inside the axis to 4 dp before its right edge, 17 dp high (the widget's 1 to 74 of 78).
		if l.box.Min.X != f.plot.Max.X+f.px(1) || l.box.Max.X != f.size.X-f.px(4) || l.box.Dy() != f.px(17) {
			t.Errorf("the label of %v is %v; the axis from %d to %d", p, l.box, f.plot.Max.X, f.size.X)
		}
		if l.text != f.ps.Conv.PriceLabel(p) {
			t.Errorf("the label reads %q", l.text)
		}
	}
	// Beside each price label, TradingView's second piece: 3 × 17 at the axis' last 3 dp, the label's colour.
	pills := marksOf(c, markPricePill)
	if len(pills) != 2 {
		t.Fatalf("%d pills", len(pills))
	}
	for k, p := range pills {
		l := prices[k]
		if p.col != markBlue || p.box != image.Rect(f.size.X-f.px(3), l.box.Min.Y, f.size.X, l.box.Max.Y) {
			t.Errorf("pill %d is %+v beside the label %v", k, p, l.box)
		}
	}
	times := marksOf(c, markTimeLabel)
	if len(times) != 2 {
		t.Fatalf("%d time labels", len(times))
	}
	for k, i := range []int{1940, 1980} {
		l := times[k]
		mid := float64(l.box.Min.X+l.box.Max.X) / 2
		if l.col != markBlue || math.Abs(mid-f.view.X(float64(i))*f.ratio) > 2 || l.box.Min.Y != f.bottom() || l.box.Dy() != f.px(24) {
			t.Errorf("the label of bar %d is %+v", i, l)
		}
	}
	for _, k := range []axisMarkKind{markPriceBand, markTimeBand} {
		b := marksOf(c, k)
		if len(b) != 1 || b[0].col != markBand {
			t.Fatalf("band %d: %+v", k, b)
		}
	}
	pb := marksOf(c, markPriceBand)[0].box
	if pb.Min.Y != f.px(f.ps.Y(104)) || pb.Max.Y != f.px(f.ps.Y(100)) || pb.Min.X != f.plot.Max.X || pb.Max.X != f.size.X {
		t.Errorf("the price band is %v", pb)
	}
	tb := marksOf(c, markTimeBand)[0].box
	if tb.Min.X != f.px(f.view.X(1940)) || tb.Max.X != f.px(f.view.X(1980)) || tb.Min.Y != f.bottom() {
		t.Errorf("the time band is %v", tb)
	}
}

// Nothing on the axes for a drawing that isn't selected, under the pointer or not.
func TestNothingOnTheAxesUnselected(t *testing.T) {
	m := selectMouse(t)
	m.hover(m.onLine(0.5))
	if n := len(m.c.draw.axisMarks); n != 0 {
		t.Errorf("%d marks", n)
	}
}

// A mark that stays is drawn in its colour without the drawing selected; the others aren't.
func TestAStayingMarkShowsUnselected(t *testing.T) {
	t.Cleanup(drawings.Override("hline", drawings.Behaviour{Build: func(d *drawings.Drawing, sp drawings.Space, _ drawings.Look, out *drawings.Scene) {
		p := d.Points[0]
		y := sp.Y(p.Price)
		out.Lines = append(out.Lines, drawings.Line{A: drawings.Pt{X: 0, Y: y}, B: drawings.Pt{X: sp.Size().X, Y: y}, Color: red, Width: 1, Body: true})
		out.Marks = append(out.Marks, drawings.Mark{Price: p.Price, Color: red, Stay: true}, drawings.Mark{Time: p.Time, OnTime: true, Color: markBlue})
	}}))
	m := drawMouse(t)
	c := m.c
	h, ok := drawings.Decode(state.Drawing{ID: new("h"), Type: new("hline"), Points: []state.Point{{Time: new(barTime(c, 1950)), Price: new(101.0)}}})
	if !ok {
		t.Fatal("the hline doesn't decode")
	}
	c.SetDrawings([]drawings.Drawing{h}, 1)
	m.frame()
	m.frame()
	labels := c.draw.axisMarks // a label that stays has no pill
	if len(labels) != 1 || labels[0].kind != markPriceLabel || labels[0].col != red || labels[0].textCol != contrast(red) {
		t.Errorf("the marks are %+v", labels)
	}
}

// While a drawing is placed, its set points and the pointer are marked.
func TestThePreviewMarksTheAxes(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	x, y := m.at(1970, 103)
	m.hover(x, y)
	m.frame()
	if p, tm := marksOf(c, markPriceLabel), marksOf(c, markTimeLabel); len(p) != 2 || len(tm) != 2 {
		t.Errorf("%d price labels and %d time labels", len(p), len(tm))
	}
}

// A mark outside the pane has no label, and the band stops at the pane's edge.
func TestAMarkOutsideThePaneHasNoLabel(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	f := &c.last
	high := f.ps.Price(-50) // 50 dp above the pane
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), high, blue())}, 1)
	m.frame()
	c.Select("a")
	m.frame()
	if p := marksOf(c, markPriceLabel); len(p) != 1 || p[0].text != f.ps.Conv.PriceLabel(100) {
		t.Errorf("the price labels are %+v", p)
	}
	if b := marksOf(c, markPriceBand); len(b) != 1 || b[0].box.Min.Y != 0 {
		t.Errorf("the band is %+v", b)
	}
}

// The labels read as the axes' own: a price in percent, a time with its hour.
func TestAxisTextIsTheScalesFormat(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	c.SetMode(scale.Percent)
	m.frame()
	c.Select("a")
	m.frame()
	f := &c.last
	if p := marksOf(c, markPriceLabel); len(p) != 2 || p[0].text != f.ps.Conv.PriceLabel(100) || p[0].text[len(p[0].text)-1] != '%' {
		t.Errorf("the price labels are %+v", p)
	}
	want := scale.CrosshairTime(c.data.Bars[1940].Time+c.data.Shift, c.data.Time)
	if tm := marksOf(c, markTimeLabel); len(tm) != 2 || tm[0].text != want {
		t.Errorf("the time labels are %+v, want %q", tm, want)
	}
}

// Another time zone moves the bars' times on the axis and no drawing: a Trendline's ends stay on the same bars'
// middles, its points stay, and the selected drawing's time labels read the new zone's hours (Task D62).
func TestAZoneShiftMovesNoDrawing(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	c.Select("a")
	m.frame()
	box, _ := c.DrawingBox("a")
	points := c.draw.saved[0].Points
	c.SetShift(c.data.Shift + 5*3600 + 1800)
	m.frame()
	if got, _ := c.DrawingBox("a"); got != box {
		t.Errorf("the line moved from %v to %v", box, got)
	}
	if got := c.draw.saved[0].Points; len(got) != len(points) || got[0] != points[0] || got[1] != points[1] {
		t.Errorf("the points changed: %+v", got)
	}
	want := scale.CrosshairTime(c.data.Bars[1940].Time+c.data.Shift, c.data.Time)
	if tm := marksOf(c, markTimeLabel); len(tm) != 2 || tm[0].text != want {
		t.Errorf("the time labels are %+v, want %q", tm, want)
	}
}
