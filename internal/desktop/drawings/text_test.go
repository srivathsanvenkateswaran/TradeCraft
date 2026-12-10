package drawings

import (
	"image/color"
	"math"
	"testing"

	"tradecraft/internal/state"
)

// Text on lines, rectangles, channels and ranges (Task D57; measurements 25.1, 25.4, 30.5).

// withText is d with the text s.
func withText(t *testing.T, d Drawing, s string) Drawing {
	t.Helper()
	if !d.Edit(func(raw *state.Drawing) { raw.Text = &s }) {
		t.Fatal("the text doesn't decode")
	}
	return d
}

// editables is the Editable labels of s.
func editables(s Scene) []Label {
	var out []Label
	for _, l := range s.Labels {
		if l.Editable {
			out = append(out, l)
		}
	}
	return out
}

// A selected line under the pointer shows "Add text" at half its text colour's opacity over its middle, a Hint;
// selected alone, under the pointer alone, or with a text, it doesn't.
func TestTheHintShowsOnASelectedHoveredLine(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "trend", nil, small(100, 200), small(300, 200))
	s := sceneOf(d, sp, Look{Selected: true, Hover: true})
	ls := editables(s)
	if len(ls) != 1 {
		t.Fatalf("the labels are %+v", s.Labels)
	}
	l := ls[0]
	if !l.Hint || len(l.Lines) != 1 || l.Lines[0] != "Add text" || l.Color != (color.NRGBA{0x29, 0x62, 0xff, 0x7f}) || l.Size != 14 {
		t.Errorf("the hint is %+v", l)
	}
	// Its bottom 4 dp above the line (lineTextGap, P), so that a press on the line is the line's.
	if l.At != (Pt{200, 196}) || l.H != AlignMiddle || l.V != AlignEnd {
		t.Errorf("the hint is at %v, %d %d", l.At, l.H, l.V)
	}
	for _, lk := range []Look{{Selected: true}, {Hover: true}, {}} {
		if ls := editables(sceneOf(d, sp, lk)); len(ls) != 0 {
			t.Errorf("%+v: %+v", lk, ls)
		}
	}
	if ls := editables(sceneOf(withText(t, d, "breakout"), sp, Look{Selected: true, Hover: true})); len(ls) != 1 || ls[0].Hint || ls[0].Lines[0] != "breakout" {
		t.Errorf("with a text: %+v", ls)
	}
}

// The hint and the text of a Horizontal line are 12 sp, centred over the line's part in the pane.
func TestHintSizeOnAHorizontalLine(t *testing.T) {
	sp := smallSpace()
	l := editables(sceneOf(drawingOf(t, "hline", nil, small(100, 200)), sp, Look{Selected: true, Hover: true}))
	if len(l) != 1 || l[0].Size != 12 || l[0].At != (Pt{200, 196}) {
		t.Errorf("a Horizontal line's hint is %+v", l)
	}
	l = editables(sceneOf(drawingOf(t, "hray", nil, small(100, 200)), sp, Look{Selected: true, Hover: true}))
	if len(l) != 1 || l[0].Size != 12 || l[0].At != (Pt{250, 196}) {
		t.Errorf("a Horizontal ray's hint is %+v", l)
	}
}

// The text of a line rising at 30° is turned −30° on screen, centred above the middle of its two points.
func TestLineTextIsTurnedWithTheLine(t *testing.T) {
	a := Pt{100, 200}
	b := Pt{100 + 100*math.Cos(math.Pi/6), 200 - 100*math.Sin(math.Pi/6)}
	sp := Linear{Bars: hours(5000), StepS: 3600, Spacing: 1, Right: 4999, Top: 300, PerDp: 1, W: 400, H: 300, Min: 0.01}
	pt := func(p Pt) Point { return Point{sp.Time(p.X), sp.Price(p.Y)} }
	d := withText(t, drawingOf(t, "trend", nil, pt(a), pt(b)), "breakout")
	ls := editables(sceneOf(d, sp, Look{}))
	if len(ls) != 1 {
		t.Fatalf("the labels are %+v", ls)
	}
	l := ls[0]
	// 4 dp from the middle, at right angles to the line and above it.
	mid := Pt{(a.X + b.X) / 2, (a.Y + b.Y) / 2}
	up := Pt{-math.Sin(math.Pi / 6), -math.Cos(math.Pi / 6)}
	want := Pt{mid.X + 4*up.X, mid.Y + 4*up.Y}
	if math.Abs(l.Angle+math.Pi/6) > 0.01 || math.Hypot(l.At.X-want.X, l.At.Y-want.Y) > 0.6 || l.V != AlignEnd || l.H != AlignMiddle || !l.Body {
		t.Errorf("the text is at %v turned %v°, %d %d", l.At, l.Angle*180/math.Pi, l.H, l.V)
	}
}

// A line drawn right to left has its text read left to right.
func TestLineTextIsNeverUpsideDown(t *testing.T) {
	sp := smallSpace()
	for _, tc := range []struct{ a, b Point }{
		{small(300, 200), small(100, 100)},
		{small(300, 100), small(100, 200)},
		{small(300, 150), small(100, 150)},
	} {
		l := editables(sceneOf(withText(t, drawingOf(t, "trend", nil, tc.a, tc.b), "x"), sp, Look{}))[0]
		if l.Angle <= -math.Pi/2 || l.Angle > math.Pi/2 {
			t.Errorf("from %v to %v: turned %v°", tc.a, tc.b, l.Angle*180/math.Pi)
		}
	}
	if got := upright(math.Pi); got != 0 {
		t.Errorf("upright(π) is %v", got)
	}
}

// A Rectangle's text is in its middle, centred both ways, in its text colour #9c27b0; its hint too.
func TestRectTextIsInTheMiddle(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "rect", nil, small(100, 100), small(300, 200))
	d.Raw.Color = new("#9c27b0")
	d, _ = Decode(d.Raw)
	l := editables(sceneOf(withText(t, d, "zone"), sp, Look{}))
	if len(l) != 1 || l[0].At != (Pt{200, 150}) || l[0].H != AlignMiddle || l[0].V != AlignMiddle || l[0].Color != rectPurple || l[0].Angle != 0 {
		t.Errorf("the text is %+v", l)
	}
	if h := editables(sceneOf(d, sp, Look{Selected: true, Hover: true})); len(h) != 1 || !h[0].Hint || h[0].Color.A != 0x7f {
		t.Errorf("the hint is %+v", h)
	}
}

// A channel's text is along its upper line, from that line's left end, its middle 11 dp above it, whether the
// third point is below the first line or above it (30.5).
func TestChannelText(t *testing.T) {
	sp := smallSpace()
	for _, tc := range []struct {
		third Point
		upper float64 // the upper line's y at its left end
	}{{small(100, 250), 200}, {small(100, 120), 120}} {
		d := withText(t, drawingOf(t, "channel", nil, small(100, 200), small(300, 200), tc.third), "range")
		l := editables(sceneOf(d, sp, Look{}))
		if len(l) != 1 {
			t.Fatalf("the labels are %+v", l)
		}
		if l[0].At != (Pt{100, tc.upper - 4}) || l[0].H != AlignStart || l[0].V != AlignEnd || l[0].Align != AlignStart || l[0].Size != 14 {
			t.Errorf("third at %v: the text is %+v", tc.third, l[0])
		}
		if mid := l[0].At.Y - l[0].Size/2; mid != tc.upper-11 {
			t.Errorf("third at %v: the text's middle is at %v", tc.third, mid)
		}
	}
}

// A Vertical line's text is turned a quarter, beside the line at the middle of the pane's height.
func TestVLineText(t *testing.T) {
	sp := smallSpace()
	l := editables(sceneOf(withText(t, drawingOf(t, "vline", nil, small(100, 200)), "event"), sp, Look{}))
	if len(l) != 1 || l[0].At != (Pt{96, 150}) || l[0].Angle != -math.Pi/2 || l[0].H != AlignMiddle {
		t.Errorf("the text is %+v", l)
	}
	if l := editables(sceneOf(withText(t, drawingOf(t, "crossline", nil, small(100, 200)), "x"), sp, Look{})); len(l) != 0 {
		t.Errorf("a Crossline has text %+v", l)
	}
}

// A Price range's and a Date range's text is in the middle of the box, centred, 12 sp, in the text colour,
// selected or not; they have no hint (30.5).
func TestARangesTextIsInTheMiddle(t *testing.T) {
	sp := smallSpace()
	for _, typ := range []string{"pricerange", "daterange"} {
		d := withText(t, drawingOf(t, typ, nil, small(100, 100), small(300, 200)), "move")
		for _, lk := range []Look{{}, {Selected: true}} {
			l := editables(sceneOf(d, sp, lk))
			if len(l) != 1 || l[0].At != (Pt{200, 150}) || l[0].H != AlignMiddle || l[0].V != AlignMiddle || l[0].Size != 12 || l[0].Color != browserBlue {
				t.Errorf("%s, %+v: %+v", typ, lk, l)
			}
		}
		empty := drawingOf(t, typ, nil, small(100, 100), small(300, 200))
		if l := editables(sceneOf(empty, sp, Look{Selected: true, Hover: true})); len(l) != 0 {
			t.Errorf("%s has a hint", typ)
		}
	}
}

// A locked line shows no "Add text": it can't be changed, and a press on it pans the chart.
func TestALockedLineHasNoHint(t *testing.T) {
	d := drawingOf(t, "trend", nil, small(100, 200), small(300, 200))
	if ls := editables(sceneOf(d, smallSpace(), Look{Selected: true, Hover: true, Locked: true})); len(ls) != 0 {
		t.Errorf("a locked line's labels: %+v", ls)
	}
}
