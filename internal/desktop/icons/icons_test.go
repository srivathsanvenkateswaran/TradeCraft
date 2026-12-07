package icons

import (
	"bytes"
	"image/color"
	"math"
	"os"
	"os/exec"
	"reflect"
	"testing"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// opsLen is how many bytes of operations ops holds.
func opsLen(ops *op.Ops) int {
	return reflect.ValueOf(&ops.Internal).Elem().FieldByName("data").Len()
}

func testContext(scale float32) layout.Context {
	return layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
}

// icons_gen.go is what the generator writes from src today: nobody changed a drawing without running
// go generate, or the table by hand.
func TestGeneratedFileIsCurrent(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("there is no go command to run the generator with")
	}
	cmd := exec.Command(goTool, "run", "./gen", "-out", "-")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("go run ./gen: %v\n%s", err, stderr.Bytes())
	}
	want, err := os.ReadFile("icons_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("icons_gen.go isn't what the generator writes from src: run go generate ./internal/desktop/icons")
	}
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
		"Calendar": Calendar, "Search": Search, "Help": Help, "Trash": Trash, "More": More,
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
		if !(ic.box == 24 && ic.stroke == 1.6) && !(ic.box == 28 && ic.stroke == 1) {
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
	return ic.fit(nil, px)
}

func TestStraightLinesAreOnThePixelGrid(t *testing.T) {
	// A cross whose lines are at 12, and a diagonal.
	cross := &Icon{box: 24, stroke: 1.6, verbs: "MLMLML", coords: []float32{12, 5, 12, 19, 5, 12, 19, 12, 3, 3, 8, 9}}
	frac := func(v float32) float32 { return v - float32(math.Floor(float64(v))) }
	for _, tc := range []struct {
		px     int
		width  float32
		centre bool // whether the lines are on pixel centres, and not between two pixels
	}{
		{14, 1, true},      // 0.93 px, drawn as 1
		{18, 1.2, true},    // the bar's icon at 1×
		{28, 2, false},     // 1.87 px, drawn as 2
		{27, 2, false},     // 18 dp at 1.5×: 1.8 px
		{36, 2.4, false},   // 18 dp at 2×
		{56, 4, false},     // 28 dp at 2×: 3.73 px
		{42, 3, true},      // 28 dp at 1.5×: 2.8 px
		{45, 3, true},      // 18 dp at 2.5×
		{23, 1.5333, true}, // 18 dp at 1.25×: one pixel and a fringe
		{24, 1.6, true},    // the box itself
		{25, 1.6667, true}, // a third short of 2 px
		{26, 2, false},     // 1.73 px: a little over a quarter short
		{1, 1, true},       // too small to show anything, and still drawn
		{240, 16, false},
	} {
		pts, width := fitted(cross, tc.px)
		if math.Abs(float64(width-tc.width)) > 1e-3 {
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
