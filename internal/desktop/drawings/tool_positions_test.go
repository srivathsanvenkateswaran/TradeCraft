package drawings

import (
	"image/color"
	"math"
	"testing"

	"tradecraft/internal/series"
)

// Long position and Short position (measurements 25.4, 25.6, 30.4).

var (
	profitFill = color.NRGBA{8, 153, 129, 51}  // rgba(8, 153, 129, 0.2)
	stopFill   = color.NRGBA{242, 54, 69, 51}  // rgba(242, 54, 69, 0.2)
	profitLine = color.NRGBA{8, 153, 129, 255} // #089981
	stopLine   = color.NRGBA{242, 54, 69, 255} // #f23645
	entryGrey  = color.NRGBA{128, 128, 128, 255}
)

// rectPts is the box from x0 to x1 and y0 to y1, clockwise from the top left corner.
func rectPts(x0, y0, x1, y1 float64) []Pt {
	return []Pt{{x0, math.Min(y0, y1)}, {x1, math.Min(y0, y1)}, {x1, math.Max(y0, y1)}, {x0, math.Max(y0, y1)}}
}

// sameFill fails unless f is the box from x0 to x1 and y0 to y1 in col, a body.
func sameFill(t *testing.T, what string, f Fill, x0, y0, x1, y1 float64, col color.NRGBA) {
	t.Helper()
	if !samePoly(f.P, rectPts(x0, y0, x1, y1)) || f.Color != col || !f.Body {
		t.Errorf("%s is %+v, want %v in %v", what, f, rectPts(x0, y0, x1, y1), col)
	}
}

// sameLine fails unless l is from a to b in col, 1 dp wide, solid, a body.
func sameLine(t *testing.T, what string, l Line, a, b Pt, col color.NRGBA) {
	t.Helper()
	if l.A != a || l.B != b || l.Color != col || l.Width != 1 || l.Dash != Solid || l.Pattern != ([2]float64{}) || !l.Body {
		t.Errorf("%s is %+v, want %v to %v in %v", what, l, a, b, col)
	}
}

// A long in smallSpace: entry 150 at bar 10, stop 120 at bar 20 (its corner), target 190. The green fill is
// between the entry and the target, above; the red one between the entry and the stop. Three lines 1 dp
// wide: the entry's grey, the target's and the stop's their fill's colour at full opacity.
func TestLongScene(t *testing.T) {
	sp := smallSpace()
	d := positionOf(t, "long", small(100, 150), small(200, 180), new(190.0), nil)
	s := sceneOf(d, sp, Look{})
	if len(s.Fills) != 2 || len(s.Lines) != 3 || len(s.Labels) != 0 || len(s.Dots) != 0 {
		t.Fatalf("the scene is %+v", s)
	}
	sameFill(t, "the target's fill", s.Fills[0], 100, 150, 200, 110, profitFill)
	sameFill(t, "the stop's fill", s.Fills[1], 100, 150, 200, 180, stopFill)
	sameLine(t, "the entry", s.Lines[0], Pt{100, 150}, Pt{200, 150}, entryGrey)
	sameLine(t, "the target", s.Lines[1], Pt{100, 110}, Pt{200, 110}, profitLine)
	sameLine(t, "the stop", s.Lines[2], Pt{100, 180}, Pt{200, 180}, stopLine)
}

// A short is the same upside down: the stop's red fill above the entry, the target's green below.
func TestShortSceneIsUpsideDown(t *testing.T) {
	sp := smallSpace()
	d := positionOf(t, "short", small(100, 150), small(200, 120), new(110.0), nil)
	s := sceneOf(d, sp, Look{})
	if len(s.Fills) != 2 || len(s.Lines) != 3 {
		t.Fatalf("the scene is %+v", s)
	}
	sameFill(t, "the target's fill", s.Fills[0], 100, 150, 200, 190, profitFill)
	sameFill(t, "the stop's fill", s.Fills[1], 100, 150, 200, 120, stopFill)
	sameLine(t, "the target", s.Lines[1], Pt{100, 190}, Pt{200, 190}, profitLine)
	sameLine(t, "the stop", s.Lines[2], Pt{100, 120}, Pt{200, 120}, stopLine)
}

// The browser draws a position from the smaller of its two x (drawings.js), so one whose second point is left
// of its first is the same box as the other way round.
func TestABrowserPositionDrawnBackwards(t *testing.T) {
	sp := smallSpace()
	d := positionOf(t, "long", small(300, 150), small(100, 180), nil, nil)
	s := sceneOf(d, sp, Look{})
	if len(s.Fills) != 2 {
		t.Fatalf("the scene is %+v", s)
	}
	sameFill(t, "the target's fill", s.Fills[0], 100, 150, 300, 90, profitFill)
	sameFill(t, "the stop's fill", s.Fills[1], 100, 150, 300, 180, stopFill)
	sameLine(t, "the entry", s.Lines[0], Pt{100, 150}, Pt{300, 150}, entryGrey)
	if lv := LevelsOf(&d); lv.Left != small(100, 0).Time || lv.Right != small(300, 0).Time {
		t.Errorf("its edges are %v and %v", lv.Left, lv.Right)
	}
}

// Selected, the target's, the entry's and the stop's prices are marked in their colours, and both edges'
// bars; not selected, the entry's price stays.
func TestPositionMarks(t *testing.T) {
	sp := smallSpace()
	d := positionOf(t, "long", small(100, 150), small(200, 180), new(190.0), nil)
	sameMarks(t, sceneOf(d, sp, Look{Selected: true}).Marks, []Mark{
		{Price: 190, Color: profitLine},
		{Price: 150, Color: entryGrey, Stay: true},
		{Price: 120, Color: stopLine},
		{Time: 10 * 3600, OnTime: true, Color: entryGrey},
		{Time: 20 * 3600, OnTime: true, Color: entryGrey},
	})
}

// One click writes two points, the second the right edge's bar at the stop's price, the target and rr 1.
func TestPositionFinish(t *testing.T) {
	sp := widgetSpace()
	for _, tc := range []struct {
		typ string
		dir float64
	}{{"long", 1}, {"short", -1}} {
		p := start(t, tc.typ)
		if !p.Click(sp, Pt{sp.X(250 * day), sp.Y(65260)}, Magnet{}, Mods{}) {
			t.Fatalf("one click doesn't place a %s", tc.typ)
		}
		raw := finish(t, p, sp, "p")
		if len(raw.Points) != 2 || raw.RR == nil || *raw.RR != 1 || raw.Target == nil || raw.Color == nil || *raw.Color != "#808080" {
			t.Fatalf("the %s wrote %+v", tc.typ, raw)
		}
		entry, stop := *raw.Points[0].Price, *raw.Points[1].Price
		if *raw.Points[0].Time != 250*day || *raw.Points[1].Time != 279*day || !nearly(entry, 65260) ||
			!nearly(entry-stop, tc.dir*9312.56) || !nearly(*raw.Target-entry, tc.dir*9312.56) {
			t.Errorf("the %s: points %v, %v at %v and %v, target %v", tc.typ, *raw.Points[0].Time, entry, *raw.Points[1].Time, stop, *raw.Target)
		}
		if raw.Style != nil || raw.Inputs != nil {
			t.Errorf("the %s wrote a style or inputs: %+v %+v", tc.typ, raw.Style, raw.Inputs)
		}
	}
}

// fixturePositionSpace is a pane 480 dp wide at 10 dp a daily bar, whose bars all reach from 65,000 to
// 70,000: a click places a box of 7 bars with target and stop 1,000 from the entry.
func fixturePositionSpace() Linear {
	var bars []series.Candle
	for tm := int64(1718668800) - 60*day; tm <= 1718668800; tm += day {
		bars = append(bars, series.Candle{Time: tm, Open: 67000, High: 70000, Low: 65000, Close: 68000})
	}
	return Linear{Bars: bars, StepS: day, Spacing: 10, Right: 475, Top: 72000, PerDp: 0.5, W: 480, H: 30000, Min: 0.01}
}

// A click at the fixture's entries writes the fixture's Long position as the app writes it, and its Short.
func TestPositionFixtures(t *testing.T) {
	sp := fixturePositionSpace()
	ds := fixture(t)
	for _, id := range []string{"v2lng0000", "v2sht0001"} {
		want := byID(t, ds, id)
		p := start(t, *want.Type)
		p.Click(sp, Pt{sp.X(*want.Points[0].Time), sp.Y(*want.Points[0].Price)}, Magnet{}, Mods{})
		sameJSON(t, written(t, finish(t, p, sp, id)), written(t, want))
	}
	// The browser's and the app's positions of the fixture read as they are saved.
	for id, want := range map[string]Levels{
		"v2lng0000": {1, 64000, 63000, 65000, 1717977600, 1718582400, 1},
		"v2lng0001": {1, 64000, 62500, 68500, 1717977600, 1718582400, 3},
		"v2sht0001": {-1, 70000, 71000, 69000, 1718064000, 1718668800, 1},
	} {
		d, ok := Decode(byID(t, ds, id))
		if !ok {
			t.Fatalf("%s doesn't decode", id)
		}
		if got := LevelsOf(&d); got != want {
			t.Errorf("%s: %+v, want %+v", id, got, want)
		}
		if s := sceneOf(d, sp, Look{}); len(s.Fills) < 2 || len(s.Lines) < 3 {
			t.Errorf("%s is drawn as %+v", id, s)
		}
	}
}

// The four handles (25.4), in the order target, entry, stop, width: a round one on the entry's left end and
// square ones on the target's and the stop's left ends (ns-resize, 30.4) and on the entry's right end
// (ew-resize). A browser position drawn backwards has its width handle on the right edge too.
func TestPositionHandles(t *testing.T) {
	sp := smallSpace()
	want := []Handle{
		{At: Pt{100, 110}, Square: true, Shape: ShapeNS},
		{At: Pt{100, 150}, Shape: ShapeDefault},
		{At: Pt{100, 180}, Square: true, Shape: ShapeNS},
		{At: Pt{200, 150}, Square: true, Shape: ShapeEW},
	}
	d := positionOf(t, "long", small(100, 150), small(200, 180), new(190.0), nil)
	if got := HandlesOf(&d, sp, nil); !slicesEqual(got, want) {
		t.Errorf("a long's handles are %+v, want %+v", got, want)
	}
	d = positionOf(t, "long", small(200, 150), small(100, 180), new(190.0), nil)
	if got := HandlesOf(&d, sp, nil); !slicesEqual(got, want) {
		t.Errorf("a long drawn backwards has handles %+v, want %+v", got, want)
	}
	d = positionOf(t, "short", small(100, 150), small(200, 120), new(110.0), nil)
	want[0].At, want[2].At = Pt{100, 190}, Pt{100, 120}
	if got := HandlesOf(&d, sp, nil); !slicesEqual(got, want) {
		t.Errorf("a short's handles are %+v, want %+v", got, want)
	}
}

func slicesEqual[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// smallLong is a long in smallSpace: entry 150 at bar 10, stop 120 at bar 20, target 190, rr 4/3.
func smallLong(t *testing.T) Drawing {
	t.Helper()
	return positionOf(t, "long", small(100, 150), small(200, 180), new(190.0), new(4.0/3))
}

// checkLevels fails unless d's saved points, target and rr are these.
func checkLevels(t *testing.T, what string, d Drawing, entry, stop Point, target, rr float64) {
	t.Helper()
	if len(d.Points) != 2 || d.Points[0] != entry || d.Points[1] != stop || d.Raw.Target == nil || !nearly(*d.Raw.Target, target) ||
		d.Raw.RR == nil || !nearly(*d.Raw.RR, rr) {
		var tg, r any = d.Raw.Target, d.Raw.RR
		if d.Raw.Target != nil {
			tg = *d.Raw.Target
		}
		if d.Raw.RR != nil {
			r = *d.Raw.RR
		}
		t.Errorf("%s: points %v, target %v, rr %v; want %v %v, %v, %v", what, d.Points, tg, r, entry, stop, target, rr)
	}
}

// The target's handle changes the target alone; the ratio follows.
func TestDragTheTarget(t *testing.T) {
	sp := smallSpace()
	d := smallLong(t)
	DragHandle(&d, sp, 0, Pt{104, 80}, Magnet{}, Mods{})
	checkLevels(t, "dragged up", d, small(100, 150), small(200, 180), 220, 70.0/30)
	// The magnet moves it: the strong magnet takes bar 10's high, 60,000 + 1,000 + 50 in hours(), which is
	// far above; a price near a bar's close snaps to it.
	sp.Bars = hours(50)
	for i := range sp.Bars {
		sp.Bars[i].Open, sp.Bars[i].High, sp.Bars[i].Low, sp.Bars[i].Close = 200, 230, 140, 210
	}
	d = smallLong(t)
	DragHandle(&d, sp, 0, Pt{100, 88}, Magnet{On: true, Mode: MagnetStrong}, Mods{})
	checkLevels(t, "with the magnet", d, small(100, 150), small(200, 180), 210, 2)
}

// The stop's handle moves the second point's price; the ratio follows.
func TestDragTheStop(t *testing.T) {
	sp := smallSpace()
	d := smallLong(t)
	DragHandle(&d, sp, 2, Pt{96, 200}, Magnet{}, Mods{})
	checkLevels(t, "dragged down", d, small(100, 150), small(200, 200), 190, 0.8)
}

// A long's stop dragged 50 dp above the entry stops one price step below it (30.4: `stopLevel` 1); a
// short's one step above.
func TestTheStopStaysOnItsSide(t *testing.T) {
	sp := smallSpace()
	d := smallLong(t)
	DragHandle(&d, sp, 2, Pt{100, 100}, Magnet{}, Mods{})
	checkLevels(t, "a long's", d, small(100, 150), Point{20 * 3600, 149.99}, 190, 4000)
	d = positionOf(t, "short", small(100, 150), small(200, 120), new(110.0), nil)
	DragHandle(&d, sp, 2, Pt{100, 200}, Magnet{}, Mods{})
	checkLevels(t, "a short's", d, small(100, 150), Point{20 * 3600, 150.01}, 110, 4000)
}

// A long's target dragged below the entry stops one step above it (30.4: `profitLevel` 1), and the ratio
// is all but 0.
func TestTheTargetStaysOnItsSide(t *testing.T) {
	sp := smallSpace()
	d := smallLong(t)
	DragHandle(&d, sp, 0, Pt{100, 250}, Magnet{}, Mods{})
	checkLevels(t, "a long's", d, small(100, 150), small(200, 180), 150.01, 0.01/30)
	d = positionOf(t, "short", small(100, 150), small(200, 120), new(110.0), nil)
	DragHandle(&d, sp, 0, Pt{100, 20}, Magnet{}, Mods{})
	checkLevels(t, "a short's", d, small(100, 150), small(200, 120), 149.99, 0.01/30)
}

// The width's handle moves the right edge's bar alone, and never to the left edge or left of it.
func TestDragTheWidth(t *testing.T) {
	sp := smallSpace()
	d := smallLong(t)
	DragHandle(&d, sp, 3, Pt{302, 40}, Magnet{}, Mods{})
	checkLevels(t, "dragged right", d, small(100, 150), small(300, 180), 190, 4.0/3)
	for _, x := range []float64{100, 50} {
		d = smallLong(t)
		DragHandle(&d, sp, 3, Pt{x, 150}, Magnet{}, Mods{})
		checkLevels(t, "dragged onto the left edge or past it", d, small(100, 150), small(110, 180), 190, 4.0/3)
	}
}

// The entry's handle moves the entry's price and the left edge's bar; target and stop keep their prices and
// the ratio follows. The entry stays one step inside the target and the stop, and one bar left of the right
// edge (P).
func TestDragTheEntry(t *testing.T) {
	sp := smallSpace()
	d := smallLong(t)
	DragHandle(&d, sp, 1, Pt{50, 140}, Magnet{}, Mods{})
	checkLevels(t, "dragged", d, small(50, 140), small(200, 180), 190, 30.0/40)
	d = smallLong(t)
	DragHandle(&d, sp, 1, Pt{100, 50}, Magnet{}, Mods{})
	checkLevels(t, "past the target", d, Point{10 * 3600, 189.99}, small(200, 180), 190, 0.01/69.99)
	d = smallLong(t)
	DragHandle(&d, sp, 1, Pt{100, 250}, Magnet{}, Mods{})
	checkLevels(t, "past the stop", d, Point{10 * 3600, 120.01}, small(200, 180), 190, 69.99/0.01)
	d = smallLong(t)
	DragHandle(&d, sp, 1, Pt{250, 150}, Magnet{}, Mods{})
	checkLevels(t, "past the right edge", d, small(190, 150), small(200, 180), 190, 4.0/3)
}

// A body drag moves every level by the entry's change of price and both edges by the same bars, the target
// too (25.1), and keeps the ratio.
func TestMovingAPositionMovesItsTarget(t *testing.T) {
	sp := smallSpace()
	d := smallLong(t)
	Move(&d, sp, Pt{150, 160}, Pt{171, 150})
	checkLevels(t, "moved", d, small(120, 140), small(220, 170), 200, 4.0/3)
}

// A position the browser made has no target; its first edit in the app writes the target it was drawn
// with, and rr stays.
func TestTheFirstEditOfABrowserPositionWritesTarget(t *testing.T) {
	sp := smallSpace()
	d := positionOf(t, "long", small(100, 150), small(200, 180), nil, new(3.5))
	Move(&d, sp, Pt{150, 160}, Pt{150, 150})
	checkLevels(t, "moved", d, small(100, 140), small(200, 170), 160+3.5*30, 3.5)
	d = positionOf(t, "short", small(100, 150), small(200, 120), nil, nil)
	DragHandle(&d, sp, 3, Pt{250, 150}, Magnet{}, Mods{})
	checkLevels(t, "a short's width", d, small(100, 150), small(250, 120), 90, 2)
}

// SetLevels writes the points, the target and rr, the ratio of the levels, and clamps as a drag does.
func TestSetLevelsWritesRR(t *testing.T) {
	sp := smallSpace()
	d := smallLong(t)
	if !SetLevels(&d, sp, Levels{Dir: 1, Entry: 160, Stop: 150, Target: 200, Left: 15 * 3600, Right: 30 * 3600}) {
		t.Fatal("SetLevels isn't ok")
	}
	checkLevels(t, "set", d, Point{15 * 3600, 160}, Point{30 * 3600, 150}, 200, 4)
	if !SetLevels(&d, sp, Levels{Dir: 1, Entry: 160, Stop: 170, Target: 100, Left: 15 * 3600, Right: 10 * 3600}) {
		t.Fatal("SetLevels isn't ok")
	}
	checkLevels(t, "clamped", d, Point{15 * 3600, 160}, Point{16 * 3600, 159.99}, 160.01, 1)
	before := d
	if SetLevels(&d, sp, Levels{Dir: 1, Entry: math.NaN(), Stop: 150, Target: 200, Left: 15 * 3600, Right: 30 * 3600}) {
		t.Error("SetLevels of a price that isn't a number is ok")
	}
	if d.Points[0] != before.Points[0] || *d.Raw.Target != *before.Raw.Target {
		t.Errorf("a refused SetLevels changed the drawing: %v", d.Points)
	}
}
