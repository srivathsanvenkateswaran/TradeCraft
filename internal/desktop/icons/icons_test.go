package icons

import (
	"image/color"
	"math"
	"reflect"
	"testing"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/layouts"
)

// opsLen is how many bytes of operations ops holds.
func opsLen(ops *op.Ops) int {
	return reflect.ValueOf(&ops.Internal).Elem().FieldByName("data").Len()
}

func testContext(scale float32) layout.Context {
	return layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
}

func TestEveryIconDraws(t *testing.T) {
	if len(all) == 0 {
		t.Fatal("there are no icons")
	}
	for _, named := range all {
		for _, size := range []unit.Dp{14, 18, 28} {
			for _, scale := range []float32{1, 2} {
				gtx := testContext(scale)
				before := opsLen(gtx.Ops)
				d := named.icon.Draw(gtx, size, color.NRGBA{A: 255})
				px := int(float32(size) * scale)
				if d.Size.X != px || d.Size.Y != px {
					t.Errorf("%s at %v dp, %vx is %v, want a square of %d", named.name, size, scale, d.Size, px)
				}
				if opsLen(gtx.Ops) == before {
					t.Errorf("%s at %v dp, %vx draws nothing", named.name, size, scale)
				}
			}
		}
	}
}

// The icons the shell of stage 1b uses are all there, each from a file of its own.
func TestTheShellsIcons(t *testing.T) {
	want := map[string]*Icon{
		"Indicators": Indicators, "Settings": Settings, "Moon": Moon, "Close": Close, "Eye": Eye, "EyeOff": EyeOff,
		"ChevronDown": ChevronDown, "ChevronUp": ChevronUp, "ChevronRight": ChevronRight, "Plus": Plus, "Check": Check,
		"Calendar": Calendar, "Search": Search, "Help": Help, "Trash": Trash, "More": More, "Star": Star,
		// The chart types, one each (Task 25).
		"TypeCandles": TypeCandles, "TypeHollow": TypeHollow, "TypeBars": TypeBars, "TypeHeikin": TypeHeikin,
		"TypeLine": TypeLine, "TypeLinemarkers": TypeLinemarkers, "TypeStep": TypeStep, "TypeArea": TypeArea,
		"TypeBaseline": TypeBaseline, "TypeColumns": TypeColumns, "TypeRenko": TypeRenko,
		"TypeLinebreak": TypeLinebreak, "TypeRange": TypeRange, "TypeKagi": TypeKagi, "TypePnf": TypePnf,
		// The Indicators button and dialog (Task 41).
		"IndicatorsBar": IndicatorsBar, "Scripts": Scripts,
		// The rail's one button (Task 32).
		"Watchlist": Watchlist,
		// The watchlist's titles: the mark of the sorted one, and what goes back to the list's own order
		// (Task 34).
		"ArrowUp": ArrowUp, "Reset": Reset,
		// The Settings dialog's sections, beside the candles for Symbol (Task 49).
		"TabStatus": TabStatus, "TabCanvas": TabCanvas,
		// Settings › Data (stage 4, PR 12).
		"SettingsData": SettingsData,
		// A watchlist row's flag (stage 4, PR 13).
		"Flag": Flag,
		// Go to: the calendar's step back and the time field's clock (Task 47).
		"ChevronLeft": ChevronLeft, "Clock": Clock,
		// The header's Undo and Redo (Task D17).
		"Undo": Undo, "Redo": Redo,
		// The selected drawing's toolbar: its colour buttons, the line styles of the Style button and menu,
		// and the width menu's lines (Task D35).
		"StyleLine": StyleLine, "StyleText": StyleText, "StyleFill": StyleFill,
		"LineSolid": LineSolid, "LineDashed": LineDashed, "LineDotted": LineDotted,
		"Width1": Width1, "Width2": Width2, "Width3": Width3, "Width4": Width4, "Gear": Gear, "Bin": Bin,
		// The chart's navigation buttons beside Plus, the chevrons and Reset (Task D64).
		"Minus": Minus, "ScrollLatest": ScrollLatest,
		// The main menu's Launch at login and Proxy rows, which only the desktop app has (Task L8).
		"Login": Login, "Proxy": Proxy,
		// The hint beside each of the Layout setup menu's sync rows (Task L18).
		"Info": Info,
		// The drawing column's globe, where new drawings are kept (Task L54).
		"Globe": Globe,
		// The status line's sync button (Task L22).
		"SyncGroup": SyncGroup,
		// The window's own buttons in the desktop's tab strip on Windows, beside Close (Task L45).
		"WinMinimize": WinMinimize, "WinMaximize": WinMaximize, "WinRestore": WinRestore,
		// The header's Replay button and the replay toolbar's buttons (Task L26).
		"Replay": Replay, "ReplayPlay": ReplayPlay, "ReplayPause": ReplayPause, "ReplayForward": ReplayForward,
		"ReplayRealtime": ReplayRealtime, "ReplayStart": ReplayStart,
		// The header's Compare button (Task L30).
		"Compare": Compare,
		// The rename button of a template's row in the Indicators chevron's menu (Task L33).
		"Edit": Edit,
		// The overlay panel's head: to split view and back, and Collapse panel (stage 4's Task T25).
		"PanelSplit": PanelSplit, "PanelOverlay": PanelOverlay, "PanelCollapse": PanelCollapse,
		// The market item of the legend's status pill, one for each state (stage 4's Task T53).
		"StatusOpen": StatusOpen, "StatusPre": StatusPre, "StatusPost": StatusPost, "StatusClosed": StatusClosed,
		"StatusHoliday": StatusHoliday,
		// The header's Alert button and a drawing's Add alert, and the rail's Alerts (stage 4's Tasks T33, T34).
		"Alert": Alert, "RailAlerts": RailAlerts,
		// The rail's Object tree and indicator editor, and the header's Take a snapshot (stage 4's Tasks T47, T49, T50).
		"RailObjecttree": RailObjecttree, "RailEditor": RailEditor, "Camera": Camera,
		// Settings › Trading's side tab (stage 4's Task T39).
		"Trade": Trade,
		// The rail's Screeners (stage 4's Task T63).
		"RailScreeners": RailScreeners,
		// The rail's Calendars (stage 4's Task T66).
		"RailCalendars": RailCalendars,
	}
	for name, ic := range drawingIcons() {
		want[name] = ic
	}
	// The Layout setup menu's 47 pictures, one for each of layouts.Grids' (Task L18).
	for _, g := range layouts.Grids {
		ic := Grid(g.Picture)
		if ic == nil {
			t.Errorf("no picture of grid %s (%s)", g.ID, g.Picture)
			continue
		}
		for _, named := range all {
			if named.icon == ic {
				want[named.name] = ic
			}
		}
	}
	got := map[string]*Icon{}
	for _, named := range all {
		got[named.name] = named.icon
	}
	for name, ic := range want {
		if ic == nil || got[name] != ic {
			t.Errorf("%s is %p, and %p in the list of all icons", name, ic, got[name])
		}
	}
	if len(got) != len(want) {
		t.Errorf("there are %d icons, and the shell uses %d", len(got), len(want))
	}
}

// The tables are well formed: a subpath starts with a move, the numbers go round, and nothing is
// outside the box.
func TestTablesAreWellFormed(t *testing.T) {
	for _, named := range all {
		ic := named.icon
		if !(ic.box == 24 && ic.stroke == 1.6) && !(ic.box == 28 && ic.stroke == 1) && !(ic.box == 21 && ic.stroke == 1) {
			t.Errorf("%s has the box %v and the stroke %v", named.name, ic.box, ic.stroke)
		}
		n, open := 0, false
		for i := 0; i < len(ic.verbs); i++ {
			switch ic.verbs[i] {
			case 'M':
				n, open = n+2, true
			case 'L':
				n += 2
			case 'C':
				n += 6
			case 'Z':
				open = false
				continue
			default:
				t.Fatalf("%s has the verb %c", named.name, ic.verbs[i])
			}
			if !open {
				t.Errorf("%s draws before it moves at verb %d", named.name, i)
			}
		}
		if n != len(ic.coords) {
			t.Errorf("%s has %d numbers for verbs that take %d", named.name, len(ic.coords), n)
		}
	}
}

// fitted is an icon's points in pixels at a size, and its stroke width.
func fitted(ic *Icon, px int) ([]f32.Point, float32) {
	pts, width, _ := ic.fit(nil, px)
	return pts, width
}

func TestStraightLinesAreOnThePixelGrid(t *testing.T) {
	// A cross whose lines are at 12, and a diagonal.
	// The width is a whole number of pixels, and the lines are where that many pixels are covered fully.
	cross := &Icon{box: 24, stroke: 1.6, verbs: "MLMLML", coords: []float32{12, 5, 12, 19, 5, 12, 19, 12, 3, 3, 8, 9}}
	frac := func(v float32) float32 { return v - float32(math.Floor(float64(v))) }
	for _, tc := range []struct {
		px     int
		width  float32
		centre bool // whether the lines are on pixel centres, and not between two pixels
	}{
		{14, 1, true},  // 0.93 px
		{18, 1, true},  // the bar's icon at 1×: 1.2 px
		{28, 2, false}, // 1.87 px
		{27, 2, false}, // 18 dp at 1.5×: 1.8 px
		{36, 2, false}, // 18 dp at 2×: 2.4 px
		{56, 4, false}, // 28 dp at 2×: 3.73 px
		{42, 3, true},  // 28 dp at 1.5×: 2.8 px
		{45, 3, true},  // 18 dp at 2.5×
		{22, 1, true},  // 1.47 px: just under the tie
		{23, 2, false}, // 1.53 px: just over it
		{1, 1, true},   // too small to show anything, and still drawn
		{240, 16, false},
	} {
		pts, width := fitted(cross, tc.px)
		if width != tc.width {
			t.Errorf("at %d px the stroke is %v wide, want %v", tc.px, width, tc.width)
		}
		want := float32(0)
		if tc.centre {
			want = 0.5
		}
		// The vertical line's x and the horizontal line's y.
		if pts[0].X != pts[1].X || frac(pts[0].X) != want {
			t.Errorf("at %d px the vertical line is at x %v and %v, want a fraction of %v", tc.px, pts[0].X, pts[1].X, want)
		}
		if pts[2].Y != pts[3].Y || frac(pts[2].Y) != want {
			t.Errorf("at %d px the horizontal line is at y %v and %v, want a fraction of %v", tc.px, pts[2].Y, pts[3].Y, want)
		}
		// Nothing moves by more than half a pixel, and the lines stay as long as they were.
		scale := float32(tc.px) / 24
		for i, p := range pts {
			x, y := cross.coords[2*i]*scale, cross.coords[2*i+1]*scale
			if dx, dy := math.Abs(float64(p.X-x)), math.Abs(float64(p.Y-y)); dx > 0.5001 || dy > 0.5001 {
				t.Errorf("at %d px point %d moved from (%v, %v) to %v", tc.px, i, x, y, p)
			}
		}
		if got, want := pts[1].Y-pts[0].Y, 14*scale; math.Abs(float64(got-want)) > 1e-3 {
			t.Errorf("at %d px the vertical line is %v long, want %v", tc.px, got, want)
		}
	}
}

// A line that is neither horizontal nor vertical is where its source says when nothing straight is near
// it, and a straight piece shorter than a pixel doesn't pull anything onto the grid.
func TestOnlyStraightLinesAreMoved(t *testing.T) {
	for _, ic := range []*Icon{
		{box: 24, stroke: 1.6, verbs: "MLL", coords: []float32{6, 9, 12, 15, 18, 9}},
		{box: 24, stroke: 1.6, verbs: "MLCL", coords: []float32{3.3, 10, 3.3, 10.1, 5, 11, 7, 13, 9.1, 13, 9.2, 13}},
	} {
		pts, _ := fitted(ic, 18)
		for i, p := range pts {
			if want := f32.Pt(ic.coords[2*i]*0.75, ic.coords[2*i+1]*0.75); p != want {
				t.Errorf("%s: point %d is %v, want %v", ic.verbs, i, p, want)
			}
		}
	}
}

// What is between two straight lines stays between them, in the same order and proportion, and a
// closed shape stays closed: a rectangle with round corners keeps its corners on its sides.
func TestMovedLinesTakeTheirNeighboursAlong(t *testing.T) {
	// A rectangle from (4, 5) to (20, 20) with corners of 2, as the generator writes it, and a line inside.
	const k = 0.8954 // 2 less what a quarter circle's control point is from its corner
	box := &Icon{box: 24, stroke: 1.6, verbs: "MLCLCLCLCZML", coords: []float32{
		6, 5, 18, 5, 18 + 2 - k, 5, 20, 5 + k, 20, 7,
		20, 18, 20, 20 - k, 20 - k, 20, 18, 20,
		6, 20, 4 + k, 20, 4, 20 - k, 4, 18,
		4, 7, 4, 5 + k, 4 + k, 5, 6, 5,
		9, 12.5, 15, 12.5,
	}}
	for _, px := range []int{14, 18, 21, 27, 28, 36, 56} {
		pts, _ := fitted(box, px)
		if pts[0] != pts[16] {
			t.Errorf("at %d px the rectangle starts at %v and ends at %v", px, pts[0], pts[16])
		}
		// The top: both ends, and the control point of the corner after it.
		if pts[0].Y != pts[1].Y || pts[1].Y != pts[2].Y {
			t.Errorf("at %d px the top is at y %v, %v and its corner's control point at %v", px, pts[0].Y, pts[1].Y, pts[2].Y)
		}
		// The right side: the corner's end, the side's end and both control points next to them.
		if pts[3].X != pts[4].X || pts[4].X != pts[5].X || pts[5].X != pts[6].X {
			t.Errorf("at %d px the right side is at x %v %v %v %v", px, pts[3].X, pts[4].X, pts[5].X, pts[6].X)
		}
		// Every coordinate keeps its order.
		for i := range pts {
			for j := range pts {
				if box.coords[2*i] < box.coords[2*j] && pts[i].X >= pts[j].X {
					t.Errorf("at %d px x %v is at %v and x %v at %v", px, box.coords[2*i], pts[i].X, box.coords[2*j], pts[j].X)
				}
				if box.coords[2*i+1] < box.coords[2*j+1] && pts[i].Y >= pts[j].Y {
					t.Errorf("at %d px y %v is at %v and y %v at %v", px, box.coords[2*i+1], pts[i].Y, box.coords[2*j+1], pts[j].Y)
				}
			}
		}
	}
}

// Lines less than a pixel apart aren't put on the same pixel.
func TestCloseLinesStayApart(t *testing.T) {
	rails := &Icon{box: 24, stroke: 1.6, verbs: "MLMLML", coords: []float32{4, 10, 20, 10, 4, 10.5, 20, 10.5, 4, 11, 20, 11}}
	for _, px := range []int{14, 18, 28, 36} {
		pts, _ := fitted(rails, px)
		if !(pts[0].Y < pts[2].Y && pts[2].Y < pts[4].Y) {
			t.Errorf("at %d px the lines are at y %v, %v and %v", px, pts[0].Y, pts[2].Y, pts[4].Y)
		}
	}
}

func TestDrawOfNoSize(t *testing.T) {
	gtx := testContext(1)
	if d := Close.Draw(gtx, 0, color.NRGBA{A: 255}); d.Size.X != 0 || d.Size.Y != 0 || opsLen(gtx.Ops) != 0 {
		t.Errorf("an icon of 0 dp is %v", d.Size)
	}
}

// The drawings the shell uses keep every straight line on the grid at the sizes it draws them: none
// has two lines so close that they would land on one pixel, which leaves one of them blurred and the
// icon lopsided.
//
// A drawing in the 24 box is drawn at 14 and 18 dp and, in a menu, at 28. One in the 28 box is drawn at
// 28 dp only, a unit of it to a dp, and may have lines a unit apart: a candle's solid body, Kagi's thick
// line.
func TestEveryLineOfTheIconsIsPlaced(t *testing.T) {
	for _, named := range all {
		sizes := []int{14, 18, 21, 27, 28, 36, 42, 56}
		switch named.icon.box {
		case 28:
			sizes = []int{28, 35, 42, 49, 56, 84}
		case 21: // the grid pictures, at 21 dp only
			sizes = []int{21, 32, 42, 63}
		}
		for _, px := range sizes {
			if _, _, unplaced := named.icon.fit(nil, px); unplaced != 0 {
				t.Errorf("%s at %d px: %d of its straight lines have no pixels of their own", named.name, px, unplaced)
			}
		}
	}
}

// contours are the pieces of a stroke.
type contours [][]f32.Point

// covers is whether p is inside one of the pieces.
func (c contours) covers(p f32.Point) bool {
	for _, poly := range c {
		in := false
		for i, a := range poly {
			b := poly[(i+1)%len(poly)]
			if (a.Y > p.Y) != (b.Y > p.Y) && p.X < a.X+(p.Y-a.Y)*(b.X-a.X)/(b.Y-a.Y) {
				in = !in
			}
		}
		if in {
			return true
		}
	}
	return false
}

// area is twice the area of a piece, above 0 one way round and below it the other.
func area(poly []f32.Point) float64 {
	sum := 0.0
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		sum += float64(a.X)*float64(b.Y) - float64(b.X)*float64(a.Y)
	}
	return sum
}

// centreLines is an icon's lines at a size as straight pieces, a closed one with the piece that closes it.
func centreLines(ic *Icon, px int) (lines [][]f32.Point, width float32) {
	pts, width := fitted(ic, px)
	var line []f32.Point
	i := 0
	for v := 0; v < len(ic.verbs); v++ {
		switch ic.verbs[v] {
		case 'M':
			if len(line) > 1 {
				lines = append(lines, line)
			}
			line = []f32.Point{pts[i]}
			i++
		case 'L':
			line = appendPoint(line, pts[i])
			i++
		case 'C':
			line = flatten(line, pts[i], pts[i+1], pts[i+2])
			i += 3
		case 'Z':
			lines = append(lines, append(line, line[0]))
			line = line[:1:1]
		}
	}
	if len(line) > 1 {
		lines = append(lines, line)
	}
	return lines, width
}

// distance is how far p is from the nearest of the lines.
func distance(lines [][]f32.Point, p f32.Point) float64 {
	best := math.Inf(1)
	for _, line := range lines {
		for i := 0; i+1 < len(line); i++ {
			a, b := line[i], line[i+1]
			dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
			t := 0.0
			if l := dx*dx + dy*dy; l > 0 {
				t = min(1, max(0, (float64(p.X-a.X)*dx+float64(p.Y-a.Y)*dy)/l))
			}
			best = min(best, math.Hypot(float64(p.X-a.X)-t*dx, float64(p.Y-a.Y)-t*dy))
		}
	}
	return best
}

// checkStroke checks what Draw fills for an icon at a size against what a stroke is: every point
// nearer the icon's lines than half the width, and none further away. That holds along the lines, in
// the bends, at the round ends and where a line turns back. The pieces all go round the same way, which
// the fill needs where they overlap (see strokeLine).
func checkStroke(t *testing.T, name string, ic *Icon, px int) {
	t.Helper()
	var got contours
	outlineIcon(outline{record: (*[][]f32.Point)(&got)}, ic, px)
	lines, width := centreLines(ic, px)
	if len(got) == 0 || len(lines) == 0 {
		t.Errorf("%s at %d px draws nothing", name, px)
		return
	}
	for _, poly := range got {
		if len(poly) < 3 || area(poly) <= 0 {
			t.Errorf("%s at %d px: a piece of %d points goes round with the area %v", name, px, len(poly), area(poly)/2)
			return
		}
	}
	half := float64(width) / 2
	const slack = 0.08 // the round parts are straight pieces up to roundness inside the circle
	bad := 0
	step := float32(px) / 97 // not a divisor of anything, so the points aren't on the lines' edges
	for y := -float32(width); y < float32(px)+width && bad < 5; y += step {
		for x := -float32(width); x < float32(px)+width && bad < 5; x += step {
			p := f32.Pt(x, y)
			d := distance(lines, p)
			switch in := got.covers(p); {
			case d < half-slack && !in:
				bad++
				t.Errorf("%s at %d px: %v is %.3f from a line of the width %v and isn't filled", name, px, p, d, width)
			case d > half+slack && in:
				bad++
				t.Errorf("%s at %d px: %v is %.3f from the lines of the width %v and is filled", name, px, p, d, width)
			}
		}
	}
}

func TestTheStrokeIsWhatIsNearTheLines(t *testing.T) {
	for _, named := range all {
		for _, px := range []int{14, 18, 28, 36, 56, 240} {
			checkStroke(t, named.name, named.icon, px)
		}
	}
}

// A line that goes back the way it came has a round end where it turns, whatever its slope: an arrow
// whose head is one subpath, out along a barb and back.
func TestALineThatTurnsBackHasARoundEnd(t *testing.T) {
	n := 0
	for x := float32(2); x <= 8; x++ {
		for y := float32(2); y <= 8; y++ {
			// Down the shaft from (14, 5) to (14, 23), up the left barb and back, up the right one.
			arrow := &Icon{box: 28, stroke: 1, verbs: "MLLLL", coords: []float32{14, 5, 14, 23, 14 - x, 23 - y, 14, 23, 14 + x, 23 - y}}
			for _, px := range []int{28, 42, 56, 280} {
				checkStroke(t, "an arrow", arrow, px)
				n++
			}
		}
	}
	for _, ic := range []*Icon{
		{box: 24, stroke: 1.6, verbs: "MLZ", coords: []float32{5, 5, 9, 10}},                   // there and back by closing
		{box: 24, stroke: 1.6, verbs: "MLLL", coords: []float32{4, 12, 20, 12, 4, 12, 20, 12}}, // twice
		{box: 24, stroke: 1.6, verbs: "MLL", coords: []float32{3, 3, 20, 21, 11.5, 12}},        // back along a part
		{box: 24, stroke: 1.6, verbs: "MLL", coords: []float32{12, 4, 12, 20, 12.001, 4}},      // very nearly back
		{box: 24, stroke: 1.6, verbs: "MCL", coords: []float32{4, 20, 4, 10, 10, 4, 20, 4, 12, 4}},
	} {
		for _, px := range []int{14, 18, 28, 36, 56, 97} {
			checkStroke(t, ic.verbs, ic, px)
			n++
		}
	}
	if n < 200 {
		t.Fatalf("%d cases", n)
	}
}

// Draw makes no garbage: an icon is drawn again in every frame.
func TestDrawDoesNotAllocate(t *testing.T) {
	gtx := testContext(2)
	for _, named := range all {
		named.icon.Draw(gtx, 28, color.NRGBA{A: 255}) // grow the ops once
	}
	for _, named := range all {
		if n := testing.AllocsPerRun(20, func() {
			gtx.Ops.Reset()
			named.icon.Draw(gtx, 28, color.NRGBA{A: 255})
		}); n != 0 {
			t.Errorf("%s: %v allocations for each Draw", named.name, n)
		}
	}
}

// BenchmarkDraw is what the icons of a frame cost to build: all of them once, at the bar's size at 2×.
func BenchmarkDraw(b *testing.B) {
	gtx := testContext(2)
	b.ReportAllocs()
	for b.Loop() {
		gtx.Ops.Reset()
		for _, named := range all {
			named.icon.Draw(gtx, 18, color.NRGBA{A: 255})
		}
	}
	b.ReportMetric(float64(opsLen(gtx.Ops))/float64(len(all)), "bytes/icon")
}

// DrawFilled is Draw with the inside of the closed subpaths: more is drawn than the stroke, at the same
// size, and for an icon without a closed subpath only the stroke.
func TestDrawFilled(t *testing.T) {
	col := color.NRGBA{A: 255}
	ops := func(draw func(gtx layout.Context) layout.Dimensions) (int, layout.Dimensions) {
		gtx := testContext(2)
		d := draw(gtx)
		return opsLen(gtx.Ops), d
	}
	stroked, size := ops(func(gtx layout.Context) layout.Dimensions { return Star.Draw(gtx, 18, col) })
	filled, filledSize := ops(func(gtx layout.Context) layout.Dimensions { return Star.DrawFilled(gtx, 18, col) })
	if filledSize != size || size.Size.X != 36 || size.Size.Y != 36 {
		t.Errorf("the filled star is %v, the stroked one %v", filledSize.Size, size.Size)
	}
	if filled <= stroked {
		t.Errorf("the filled star has %d bytes of ops, the stroked one %d", filled, stroked)
	}
	if _, d := ops(func(gtx layout.Context) layout.Dimensions { return Star.DrawFilled(gtx, 0, col) }); d.Size.X != 0 || d.Size.Y != 0 {
		t.Errorf("a filled star of no size is %v", d.Size)
	}
}

// drawingIcons is the drawing column's (Task D20): the cursors, the seventeen tools, Measure and Zoom, and the
// toggles. Hide and Remove have Eye, EyeOff and Trash.
func drawingIcons() map[string]*Icon {
	return map[string]*Icon{
		"CursorCross": CursorCross, "CursorDot": CursorDot, "CursorArrow": CursorArrow, "CursorHline": CursorHline,
		"CursorVline": CursorVline, "Eraser": Eraser,
		"ToolTrend": ToolTrend, "ToolRay": ToolRay, "ToolExtended": ToolExtended, "ToolHline": ToolHline,
		"ToolHray": ToolHray, "ToolVline": ToolVline, "ToolCrossline": ToolCrossline, "ToolChannel": ToolChannel,
		"ToolFib": ToolFib, "ToolLong": ToolLong, "ToolShort": ToolShort, "ToolPricerange": ToolPricerange,
		"ToolDaterange": ToolDaterange, "ToolDatepricerange": ToolDatepricerange, "ToolRect": ToolRect,
		"ToolText": ToolText, "ToolNote": ToolNote,
		"Measure": Measure, "ZoomIn": ZoomIn, "ZoomOut": ZoomOut,
		"Magnet": Magnet, "MagnetStrong": MagnetStrong, "KeepDrawing": KeepDrawing, "Lock": Lock, "LockOpen": LockOpen,
	}
}

// The drawing column's 31 icons are drawn in the 28 box with a stroke of 1, as the measured column's are (24.1,
// and the drawing-tools spec's section 5).
func TestDrawingIconsExist(t *testing.T) {
	icons := drawingIcons()
	if len(icons) != 31 {
		t.Fatalf("%d drawing icons, want 31", len(icons))
	}
	for name, ic := range icons {
		if ic == nil || ic.box != 28 || ic.stroke != 1 {
			t.Errorf("%s isn't in the 28 box with a stroke of 1", name)
		}
	}
}

// Undo and Redo are a glyph of about 19 × 19 in their 28 box (measurements 2, the common button facts).
func TestUndoAndRedoAreTheMeasuredSize(t *testing.T) {
	for name, ic := range map[string]*Icon{"Undo": Undo, "Redo": Redo} {
		x0, y0, x1, y1 := float32(ic.box), float32(ic.box), float32(0), float32(0)
		for i := 0; i+1 < len(ic.coords); i += 2 {
			x, y := ic.coords[i], ic.coords[i+1]
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
		}
		if w, h := x1-x0, y1-y0; w < 17 || w > 20 || h < 16 || h > 20 {
			t.Errorf("%s is %v × %v", name, w, h)
		}
	}
}
