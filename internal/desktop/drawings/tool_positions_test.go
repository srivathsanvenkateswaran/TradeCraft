package drawings

import (
	"image/color"
	"math"
	"reflect"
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
// bars in 25.3's #2962ff, the band's colour (P); not selected, the entry's price stays.
func TestPositionMarks(t *testing.T) {
	sp := smallSpace()
	d := positionOf(t, "long", small(100, 150), small(200, 180), new(190.0), nil)
	sameMarks(t, sceneOf(d, sp, Look{Selected: true}).Marks, []Mark{
		{Price: 190, Color: profitLine},
		{Price: 150, Color: entryGrey, Stay: true},
		{Price: 120, Color: stopLine},
		{Time: 10 * 3600, OnTime: true, Color: browserBlue},
		{Time: 20 * 3600, OnTime: true, Color: browserBlue},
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

// positionLabel is a label of a position as 25.6 measured it: 12 sp white text on a box of radius 4, 9 dp
// wider than its text, 4 dp above and below each line, centred on the box at x, its near side 14 dp from
// the line at y: above it with up, under it without.
func positionLabel(x, y float64, up bool, fill color.NRGBA, lines ...string) Label {
	l := Label{At: Pt{x, y + 14}, Lines: lines, H: AlignMiddle, V: AlignStart, Align: AlignMiddle, Color: white, Size: 12,
		Box: true, BoxFill: fill, Radius: 4, PadX: 4.5, PadY: 4, LineGap: 12, Body: true}
	if up {
		l.At.Y, l.V = y-14, AlignEnd
	}
	return l
}

// sameLabels fails unless got is want, each a label.
func sameLabels(t *testing.T, what string, got, want []Label) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d labels, want %d: %+v", what, len(got), len(want), got)
	}
	for i := range want {
		g, w := got[i], want[i]
		if !slicesEqual(g.Lines, w.Lines) {
			t.Errorf("%s: label %d reads %q, want %q", what, i, g.Lines, w.Lines)
		}
		g.Lines, w.Lines = nil, nil
		if math.Abs(g.At.X-w.At.X) > 1e-6 || math.Abs(g.At.Y-w.At.Y) > 1e-6 {
			t.Errorf("%s: label %d is at %v, want %v", what, i, g.At, w.At)
		}
		g.At = w.At
		if !reflect.DeepEqual(g, w) {
			t.Errorf("%s: label %d is %+v, want %+v", what, i, g, w)
		}
	}
}

// Selected, a position has three labels (25.6): the target's 14 dp beyond its line, the stop's 14 dp beyond
// its, and the result's two lines, in green 14 dp on the target's side of the entry while it is a gain and in
// red on the stop's side while it is a loss, with a white line round it.
func TestPositionLabels(t *testing.T) {
	const x, ye, yt, ys = 582, 347.4, 254.2744, 440.5256 // in widgetSpace: bars 250 and 279, 65,260 and 9,312.56 either way
	target := "Target: 9,312.56 (14.270%) 931,256, Amount: 1250"
	stop := "Stop: 9,312.56 (14.270%) 931,256, Amount: 750"
	gain := positionLabel(x, ye, true, profitLine, "Open PnL: 740.00, Qty: 0.027", "Risk/reward ratio: 1")
	gain.BoxLine = white
	loss := positionLabel(x, ye, false, stopLine, "Open PnL: −1,260.00, Qty: 0.027", "Risk/reward ratio: 1")
	loss.BoxLine = white

	sp, look := pnlSpace(65260, map[int]series.Candle{279: candle(65260, 66000, 65000, 66000)})
	look.Selected = true
	d := widgetLong(t, "long", 65260, 250, 279)
	sameLabels(t, "a long's gain", sceneOf(d, sp, look).Labels, []Label{
		positionLabel(x, yt, true, profitLine, target), positionLabel(x, ys, false, stopLine, stop), gain,
	})
	sp, _ = pnlSpace(65260, map[int]series.Candle{279: candle(65260, 65300, 64000, 64000)})
	sameLabels(t, "a long's loss", sceneOf(d, sp, look).Labels, []Label{
		positionLabel(x, yt, true, profitLine, target), positionLabel(x, ys, false, stopLine, stop), loss,
	})

	// A short: the target's label under its line, the stop's above, a gain under the entry.
	sp, _ = pnlSpace(65260, map[int]series.Candle{279: candle(65260, 65300, 64520, 64520)})
	short := widgetLong(t, "short", 65260, 250, 279)
	sgain := positionLabel(x, ye, false, profitLine, "Open PnL: 740.00, Qty: 0.027", "Risk/reward ratio: 1")
	sgain.BoxLine = white
	sameLabels(t, "a short's gain", sceneOf(short, sp, look).Labels, []Label{
		positionLabel(x, ys, false, profitLine, target), positionLabel(x, yt, true, stopLine, stop), sgain,
	})

	// The ratio has up to two decimals without trailing zeros; a target a step from the entry is 0.
	for rr, want := range map[float64]string{2.5: "Risk/reward ratio: 2.5", 4.0 / 3: "Risk/reward ratio: 1.33", 0.01 / 9312.56: "Risk/reward ratio: 0"} {
		d := positionOf(t, "long", Point{250 * day, 65260}, Point{279 * day, 65260 - 9312.56}, new(65260+rr*9312.56), nil)
		if l := sceneOf(d, sp, look).Labels; len(l) != 3 || l[2].Lines[1] != want {
			t.Errorf("rr %v: %+v", rr, l)
		}
	}
}

// Without the selection or the pointer on it a position has no labels ("Always show stats" isn't built).
func TestNoLabelsUnlessSelectedOrHovered(t *testing.T) {
	sp, look := pnlSpace(65260, nil)
	d := widgetLong(t, "long", 65260, 250, 279)
	if n := len(sceneOf(d, sp, look).Labels); n != 0 {
		t.Errorf("%d labels", n)
	}
	look.Hover = true
	if n := len(sceneOf(d, sp, look).Labels); n != 3 {
		t.Errorf("under the pointer: %d labels", n)
	}
}

// The way since the entry (25.6): over the bars of the trace the zone between the entry and the last price
// once more, in the colour of the side it is on, and a dashed line 1 dp in the entry's grey, dash 5 and gap 6,
// from the entry at the left edge's bar to the last price, with a head of 7 dp. Selected or not.
func TestTheTrace(t *testing.T) {
	const x0, ye = 495, 347.4
	trace := func(t *testing.T, what string, s Scene, x1, y1 float64, col color.NRGBA) {
		t.Helper()
		if len(s.Fills) != 3 || len(s.Lines) != 4 {
			t.Fatalf("%s: %d fills and %d lines", what, len(s.Fills), len(s.Lines))
		}
		f := s.Fills[2]
		if !samePoly(f.P, rectPts(x0, ye, x1, y1)) || f.Color != col || f.Body {
			t.Errorf("%s: the trace's fill is %+v", what, f)
		}
		l := s.Lines[3]
		if !nearPt(l.A, Pt{x0, ye}) || !nearPt(l.B, Pt{x1, y1}) || l.Color != entryGrey || l.Width != 1 || l.Pattern != [2]float64{5, 6} ||
			l.Head != 7 || l.Body {
			t.Errorf("%s: the trace's line is %+v", what, l)
		}
	}
	d := widgetLong(t, "long", 65260, 250, 279)
	sp, look := pnlSpace(65260, map[int]series.Candle{279: candle(65260, 66000, 65000, 66000)})
	trace(t, "open", sceneOf(d, sp, look), 669, 340, profitFill)
	sp, look = pnlSpace(65260, map[int]series.Candle{260: candle(65260, 75000, 65000, 74000)})
	trace(t, "closed at the target", sceneOf(d, sp, look), 555, 254.2744, profitFill)
	sp, look = pnlSpace(65260, map[int]series.Candle{265: candle(65260, 65300, 55000, 56000)})
	look.Selected = true
	trace(t, "closed at the stop", sceneOf(d, sp, look), 585, 440.5256, stopFill)
}

// A position right of the last bar has no trace and no result yet: "Open PnL: 0" (P).
func TestNoTraceBeforeTheEntryBar(t *testing.T) {
	sp, look := pnlSpace(65260, nil)
	look.Selected = true
	d := widgetLong(t, "long", 65260, 310, 339)
	s := sceneOf(d, sp, look)
	if len(s.Fills) != 2 || len(s.Lines) != 3 {
		t.Errorf("%d fills and %d lines", len(s.Fills), len(s.Lines))
	}
	if len(s.Labels) != 3 || s.Labels[2].Lines[0] != "Open PnL: 0, Qty: 0.027" {
		t.Errorf("the labels are %+v", s.Labels)
	}
	if sums := SumsOf(sp, LevelsOf(&d), AccountOf(&d), look); sums.PnL != 0 || sums.Closed || sums.To >= sums.From {
		t.Errorf("%+v", sums)
	}
}

// The selected position's toolbar (25.2) left of Settings: Text color, Profit background color and Stop
// background color. "Create limit order" isn't built.
func TestPositionToolbar(t *testing.T) {
	want := []Control{
		{TextColor, "Text color", "style.textColor"},
		{TargetColor, "Profit background color", "style.targetColor"},
		{StopColor, "Stop background color", "style.stopColor"},
	}
	for _, id := range []string{"long", "short"} {
		if got := behaviourOf(id).Toolbar; !slicesEqual(got, want) {
			t.Errorf("%s: %+v", id, got)
		}
	}
}

// The dialog (25.4): Inputs and Style, no Coordinates. Inputs has Account size, Lot size, Risk with its
// unit, Entry price, Leverage, PROFIT LEVEL's Ticks and Price, STOP LEVEL's Ticks and Price, and QTY
// precision; the account's currency isn't built. Style has Lines, Stop color, Target color and Text with its
// size; Price labels, Stats, Compact stats mode and Always show stats aren't built.
func TestPositionSettings(t *testing.T) {
	type row struct {
		kind   RowKind
		label  string
		key    string
		option string // the first option, "" for none
	}
	want := map[string][]row{
		"Inputs": {
			{RowNumber, "Account size", "inputs.accountSize", ""},
			{RowNumber, "Lot size", "inputs.lotSize", ""},
			{RowNumber, "Risk", "inputs.risk", "%"},
			{RowNumber, "Entry price", "points.0.price", ""},
			{RowNumber, "Leverage", "inputs.leverage", ""},
			{RowHeader, "PROFIT LEVEL", "", ""},
			{RowNumber, "Ticks", "profitLevel", ""},
			{RowNumber, "Price", "target", ""},
			{RowHeader, "STOP LEVEL", "", ""},
			{RowNumber, "Ticks", "stopLevel", ""},
			{RowNumber, "Price", "points.1.price", ""},
			{RowSelect, "QTY precision", "inputs.qtyPrecision", "Default"},
		},
		"Style": {
			{RowColor, "Lines", "color", ""},
			{RowColor, "Stop color", "style.stopColor", ""},
			{RowColor, "Target color", "style.targetColor", ""},
			{RowTextColor, "Text", "style.textColor", "8"}, // with the font sizes
		},
	}
	for _, id := range []string{"long", "short"} {
		tabs := behaviourOf(id).Settings
		if len(tabs) != 2 || tabs[0].Name != "Inputs" || tabs[1].Name != "Style" {
			t.Fatalf("%s: the tabs are %+v", id, tabs)
		}
		for _, tab := range tabs {
			w := want[tab.Name]
			if len(tab.Rows) != len(w) {
				t.Errorf("%s: %s has %d rows: %+v", id, tab.Name, len(tab.Rows), tab.Rows)
				continue
			}
			for i, r := range tab.Rows {
				first := ""
				if len(r.Options) > 0 {
					first = r.Options[0]
				}
				if got := (row{r.Kind, r.Label, r.Key, first}); got != w[i] {
					t.Errorf("%s: %s's row %d is %+v, want %+v", id, tab.Name, i, got, w[i])
				}
			}
		}
	}
	if opts := behaviourOf("long").Settings[0].Rows[2].Options; len(opts) != 2 || opts[1] != "Money" {
		t.Errorf("Risk's units are %q", opts)
	}
	if opts := behaviourOf("long").Settings[0].Rows[11].Options; len(opts) != 9 || opts[1] != "1" || opts[8] != "8" {
		t.Errorf("QTY precision's options are %q", opts)
	}
}

// The Inputs tab's levels read as the position is drawn: a browser's long without a target reads the
// target it is drawn with, and a stop saved on the wrong side the stop it is drawn with; the ticks are the
// distances in price steps. KeyValue gives the target and the stop without a space.
func TestReadingAPositionsLevelKeys(t *testing.T) {
	sp := smallSpace()
	d := positionOf(t, "long", small(100, 150), small(200, 140), nil, new(3.0))
	for key, want := range map[string]float64{"points.0.price": 150, "target": 180, "points.1.price": 140, "profitLevel": 3000, "stopLevel": 1000} {
		if got, ok := LevelKeyValue(&d, sp, key); !ok || !nearly(got, want) {
			t.Errorf("%s reads %v, %v; want %v", key, got, ok, want)
		}
	}
	for key, want := range map[string]float64{"target": 180, "points.1.price": 140} {
		if got, ok := KeyValue(&d, key); !ok || got != want {
			t.Errorf("KeyValue of %s is %v, %v; want %v", key, got, ok, want)
		}
	}
	if _, ok := LevelKeyValue(&d, sp, "inputs.risk"); ok {
		t.Error("inputs.risk is a level key")
	}
	trend := drawingOf(t, "trend", nil, small(100, 150), small(200, 140))
	if _, ok := LevelKeyValue(&trend, sp, "target"); ok {
		t.Error("a Trendline has a target")
	}
	if _, ok := KeyValue(&trend, "target"); ok {
		t.Error("a Trendline has a target to KeyValue")
	}
}

// A level set in the dialog goes through SetLevels: Ticks and Price set the same level, clamped as a drag
// is, and rr follows. Ticks 100,000 with a step of 0.01 is 1,000 from the entry.
func TestWritingAPositionsLevelKeys(t *testing.T) {
	sp := smallSpace()
	for _, tc := range []struct {
		key           string
		v             float64
		entry, stop   float64
		target, ratio float64
	}{
		{"profitLevel", 100000, 150, 120, 1150, 1000.0 / 30},
		{"target", 210, 150, 120, 210, 2},
		{"target", 100, 150, 120, 150.01, 0.01 / 30},
		{"stopLevel", 1000, 150, 140, 190, 4},
		{"points.1.price", 130, 150, 130, 190, 2},
		{"points.1.price", 170, 150, 149.99, 190, 4000},
		{"stopLevel", -5, 150, 149.99, 190, 4000},
		// The entry takes the stop and the target with it: TradingView keeps them in ticks (30.4's
		// `stopLevel` and `profitLevel`).
		{"points.0.price", 160, 160, 130, 200, 4.0 / 3},
		{"points.0.price", 300, 300, 270, 340, 4.0 / 3},
	} {
		d := smallLong(t)
		if !SetLevelKey(&d, sp, tc.key, tc.v) {
			t.Errorf("%s = %v isn't ok", tc.key, tc.v)
			continue
		}
		checkLevels(t, tc.key, d, Point{10 * 3600, tc.entry}, Point{20 * 3600, tc.stop}, tc.target, tc.ratio)
	}
	d := smallLong(t)
	for _, bad := range []struct {
		key string
		v   float64
	}{{"inputs.risk", 5}, {"target", math.NaN()}, {"profitLevel", math.Inf(1)}, {"color", 1}} {
		if SetLevelKey(&d, sp, bad.key, bad.v) {
			t.Errorf("%s = %v is ok", bad.key, bad.v)
		}
	}
	checkLevels(t, "after the refused writes", d, small(100, 150), small(200, 180), 190, 4.0/3)
}

// At 1e15 the doubles are 0.125 apart, so entry − 0.01 is the entry itself. A stop or target clamped there
// still ends on its side, the next double, and the browser's 1% fallback for a stop on the entry doesn't
// apply.
func TestTheClampHoldsAtHugePrices(t *testing.T) {
	sp := smallSpace()
	const entry = 1e15
	for _, typ := range []string{"long", "short"} {
		dir := 1.0
		if typ == "short" {
			dir = -1
		}
		d := positionOf(t, typ, Point{10 * 3600, entry}, Point{20 * 3600, entry - dir*1e6}, new(entry+dir*1e6), nil)
		if !SetLevelKey(&d, sp, "points.1.price", entry+dir*1e6) || !SetLevelKey(&d, sp, "target", entry-dir*1e6) {
			t.Fatalf("the %s's writes aren't ok", typ)
		}
		stop, target := *d.Raw.Points[1].Price, *d.Raw.Target
		if !(dir*(entry-stop) > 0) || !(dir*(target-entry) > 0) || *d.Raw.RR == 0 {
			t.Errorf("the %s: stop %v, target %v, rr %v", typ, stop, target, *d.Raw.RR)
		}
		if lv := LevelsOf(&d); lv.Stop != stop {
			t.Errorf("the %s reads its stop as %v, saved %v", typ, lv.Stop, stop)
		}
	}
}

// A drag that leaves every level and edge where it was writes nothing, also for a browser position without a
// target, whose first real edit writes one: a body moved by nothing, the width's handle on its own bar, the
// entry's on its own price.
func TestANoOpDragWritesNothing(t *testing.T) {
	sp := smallSpace()
	for name, edit := range map[string]func(d *Drawing){
		"a move by nothing":          func(d *Drawing) { Move(d, sp, Pt{150, 160}, Pt{150, 160}) },
		"the width on its own bar":   func(d *Drawing) { DragHandle(d, sp, 3, Pt{202, 150}, Magnet{}, Mods{}) },
		"the entry on its own price": func(d *Drawing) { DragHandle(d, sp, 1, Pt{98, 150}, Magnet{}, Mods{}) },
	} {
		d := positionOf(t, "long", small(100, 150), small(200, 180), nil, new(3.5))
		before := string(written(t, d.Raw))
		edit(&d)
		if got := string(written(t, d.Raw)); got != before {
			t.Errorf("%s wrote %s", name, got)
		}
	}
}

// barCounter is a Space that counts the bars read.
type barCounter struct {
	Linear
	n *int
}

func (b barCounter) Bar(i int) (series.Candle, bool) {
	*b.n++
	return b.Linear.Bar(i)
}

// A position's sums walk its box's bars once for a version of the bars (Look.Data): a rebuild of the same
// position on the same bars, as each frame of a pan is, reads none. New bars, a new level or another last
// bar walk them again; a Look without a version (0) always does.
func TestTheSumsAreKeptWhileTheBarsAre(t *testing.T) {
	n := 0
	sp, look := pnlSpace(65260, map[int]series.Candle{279: candle(65260, 66000, 65000, 66000)})
	bc := barCounter{sp, &n}
	d := widgetLong(t, "long", 65260, 250, 279)
	reads := func(look Look) int {
		n = 0
		sceneOf(d, bc, look) // sceneOf builds a copy, as the chart's frames build the same drawing
		var s Scene
		Build(&d, bc, look, &s)
		return n
	}
	look.Data = 7
	if r := reads(look); r == 0 {
		t.Fatal("the first build read no bars")
	}
	if r := reads(look); r != 0 {
		t.Errorf("a rebuild on the same bars read %d bars", r)
	}
	look.Data = 8
	if r := reads(look); r == 0 {
		t.Error("new bars weren't read")
	}
	look.LastIndex = 270
	if r := reads(look); r == 0 {
		t.Error("another last bar didn't walk the box again")
	}
	look.Data = 0
	if r1, r2 := reads(look), reads(look); r1 == 0 || r2 == 0 {
		t.Errorf("without a version: %d and %d bars", r1, r2)
	}
	look.Data = 9
	reads(look)
	if !SetLevelKey(&d, sp, "target", 70000) {
		t.Fatal("SetLevelKey isn't ok")
	}
	if r := reads(look); r == 0 {
		t.Error("a new target didn't walk the box again")
	}
}
