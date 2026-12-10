package chart

import (
	"image/color"
	"math"
	"testing"

	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
)

var red = theme.Hex("#ff0000")

// sceneChart is a chart with one drawing, whose scene is what add adds, laid out at ratio.
func sceneChart(t *testing.T, ratio float32, add func(out *drawings.Scene)) *Chart {
	t.Helper()
	sceneTool(t, add)
	c := testChart()
	var r input.Router
	layoutAt(c, &r, 1600, 1000, ratio)
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1900), 100, barTime(c, 1990), 105, blue())}, 1)
	layoutAt(c, &r, 1600, 1000, ratio)
	return c
}

// A line w dp wide is max(1, round(w · ratio)) device pixels wide, on whole rows when it is flat, and its round
// ends reach half that past each end.
func TestALineIsItsWidthInPixels(t *testing.T) {
	for _, tc := range []struct {
		ratio float32
		w     float64
		px    float32
	}{{1, 2, 2}, {2, 2, 4}, {1, 1, 1}, {2, 1, 2}, {1.5, 1, 2}, {1, 0.2, 1}, {2, 3, 6}} {
		c := sceneChart(t, tc.ratio, func(out *drawings.Scene) {
			out.Lines = append(out.Lines, drawings.Line{A: drawings.Pt{X: 100, Y: 200.3}, B: drawings.Pt{X: 300, Y: 200.3}, Color: red, Width: tc.w})
		})
		l := shapesOf(c, shapeLine)
		if len(l) != 1 {
			t.Fatalf("%d lines", len(l))
		}
		if h := l[0].max.Y - l[0].min.Y; h != tc.px {
			t.Errorf("%v dp at %v×: %v px high, want %v", tc.w, tc.ratio, h, tc.px)
		}
		if l[0].min.Y != float32(math.Floor(float64(l[0].min.Y))) {
			t.Errorf("%v dp at %v×: the line's top is at %v, not on a row", tc.w, tc.ratio, l[0].min.Y)
		}
	}
}

func TestRoundEnds(t *testing.T) {
	for _, ratio := range []float32{1, 2} {
		c := sceneChart(t, ratio, func(out *drawings.Scene) {
			out.Lines = append(out.Lines, drawings.Line{A: drawings.Pt{X: 100, Y: 200}, B: drawings.Pt{X: 300, Y: 260}, Color: red, Width: 2})
		})
		l := shapesOf(c, shapeLine)[0]
		half := float64(ratio) // a 2 dp line, half of it
		near := func(got float32, want float64) bool { return math.Abs(float64(got)-want) < 0.05 }
		r := float64(ratio)
		if !near(l.min.X, 100*r-half) || !near(l.max.X, 300*r+half) || !near(l.min.Y, 200*r-half) || !near(l.max.Y, 260*r+half) {
			t.Errorf("at %v×: the line's bounds are %v to %v", ratio, l.min, l.max)
		}
	}
}

// A dashed line has dashes 5 widths long, 6 apart; a dotted one dots one width long, 3 apart.
func TestDashedAndDotted(t *testing.T) {
	segs, _ := dash.Split(nil, dash.Pt{}, dash.Pt{X: 100}, dash.Dashed(1), 0)
	fives := 0
	for _, s := range segs {
		if math.Abs(s.B.X-s.A.X-5) < 1e-9 {
			fives++
		}
	}
	if fives != 9 {
		t.Errorf("%d dashes of 5 in 100", fives)
	}
	for _, tc := range []struct {
		dash   drawings.Dash
		pieces int
	}{{drawings.Dashed, 10}, {drawings.Dotted, 25}} {
		// Slanted: quads of a path. Flat: rectangles.
		for _, b := range []drawings.Pt{{X: 160, Y: 280}, {X: 200, Y: 200}} {
			c := sceneChart(t, 1, func(out *drawings.Scene) {
				out.Lines = append(out.Lines, drawings.Line{A: drawings.Pt{X: 100, Y: 200}, B: b, Color: red, Width: 1, Dash: tc.dash})
			})
			d := shapesOf(c, shapeDashes)
			if len(d) != 1 || d[0].contours != tc.pieces {
				t.Errorf("dash %d to %v: %+v, want %d pieces", tc.dash, b, d, tc.pieces)
			}
		}
	}
}

// A dashed line's place in its pattern is kept in float64 however far on it is.
func TestAFarDashedLineKeepsItsPhase(t *testing.T) {
	c := sceneChart(t, 2, func(out *drawings.Scene) {
		out.Lines = append(out.Lines, drawings.Line{A: drawings.Pt{X: 100, Y: 100}, B: drawings.Pt{X: 160, Y: 180}, Color: red, Width: 2, Dash: drawings.Dashed, Phase: 1e9 + 3})
	})
	near := sceneChart(t, 2, func(out *drawings.Scene) {
		out.Lines = append(out.Lines, drawings.Line{A: drawings.Pt{X: 100, Y: 100}, B: drawings.Pt{X: 160, Y: 180}, Color: red, Width: 2, Dash: drawings.Dashed, Phase: math.Mod(1e9*2+6, 44) / 2})
	})
	a, b := shapesOf(c, shapeDashes), shapesOf(near, shapeDashes)
	if len(a) != 1 || len(b) != 1 || a[0] != b[0] {
		t.Errorf("phase 1e9 + 3: %+v; the same within its period: %+v", a, b)
	}
}

// However far a line reaches past the pane, every path of it is inside the pane.
func TestAFarLineIsClippedToThePane(t *testing.T) {
	for _, ratio := range []float32{1, 2} {
		c := sceneChart(t, ratio, func(out *drawings.Scene) {
			out.Lines = append(out.Lines,
				drawings.Line{A: drawings.Pt{X: -1e6, Y: -1e6}, B: drawings.Pt{X: 1e6, Y: 1e6}, Color: red, Width: 4},
				drawings.Line{A: drawings.Pt{X: -1e6, Y: 0.5}, B: drawings.Pt{X: 1e6, Y: 0.5}, Color: red, Width: 4},
				drawings.Line{A: drawings.Pt{X: 1, Y: -1e6}, B: drawings.Pt{X: 1, Y: 1e6}, Color: red, Width: 4, Dash: drawings.Dotted},
				drawings.Line{A: drawings.Pt{X: -1e6, Y: 300}, B: drawings.Pt{X: 1e6, Y: 280}, Color: red, Width: 3, Dash: drawings.Dashed, Head: 14},
			)
			out.Dots = append(out.Dots, drawings.Dot{At: drawings.Pt{X: 0, Y: 0}, R: 4, Color: red, Ring: red})
			out.Fills = append(out.Fills, drawings.Fill{P: []drawings.Pt{{X: -50, Y: -50}, {X: 5000, Y: -50}, {X: 5000, Y: 5000}}, Color: red})
		})
		f := &c.last
		if len(c.draw.shapes) < 6 {
			t.Fatalf("%d shapes", len(c.draw.shapes))
		}
		for _, s := range c.draw.shapes {
			if !inPlot(s, f.plot) {
				t.Errorf("at %v×: a shape (%d) from %v to %v is outside the pane %v", ratio, s.kind, s.min, s.max, f.plot)
			}
		}
	}
}

// A scene's fills are under its lines, whatever order the tool added them in.
func TestFillThenLines(t *testing.T) {
	c := sceneChart(t, 1, func(out *drawings.Scene) {
		out.Lines = append(out.Lines, drawings.Line{A: drawings.Pt{X: 100, Y: 100}, B: drawings.Pt{X: 200, Y: 100}, Color: red, Width: 2})
		out.Fills = append(out.Fills, drawings.Fill{P: []drawings.Pt{{X: 100, Y: 100}, {X: 200, Y: 100}, {X: 200, Y: 200}, {X: 100, Y: 200}}, Color: withAlpha(red, 51)})
		out.Dots = append(out.Dots, drawings.Dot{At: drawings.Pt{X: 100, Y: 100}, R: 2, Color: red, Ring: color.NRGBA{A: 255}})
		out.Labels = append(out.Labels, drawings.Label{At: drawings.Pt{X: 150, Y: 150}, Lines: []string{"x"}, Color: red, Size: 12, Box: true, BoxFill: red})
	})
	var kinds []shapeKind
	for _, s := range c.draw.shapes {
		if len(kinds) == 0 || kinds[len(kinds)-1] != s.kind {
			kinds = append(kinds, s.kind)
		}
	}
	want := []shapeKind{shapeFill, shapeLine, shapeDot, shapeBox, shapeText}
	if len(kinds) != len(want) {
		t.Fatalf("the shapes are %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("the shapes are %v, want %v", kinds, want)
		}
	}
}

// A label's box is as wide as its widest line and its padding, or MinWidth, and as high as its lines at
// LineGap and its padding; Rect is that box.
func TestLabelBox(t *testing.T) {
	lines := []string{"Short", "A longer line of text"}
	for _, minW := range []float64{100, 400} {
		c := sceneChart(t, 2, func(out *drawings.Scene) {
			out.Labels = append(out.Labels, drawings.Label{
				At: drawings.Pt{X: 300, Y: 200}, Lines: lines, H: drawings.AlignStart, V: drawings.AlignStart, Align: drawings.AlignMiddle,
				Color: red, Size: 12, Box: true, BoxFill: red, PadX: 9, PadY: 6.5, LineGap: 20, MinWidth: minW,
			})
		})
		gtx := c.gtx()
		widest := 0.0
		for _, s := range lines {
			widest = max(widest, float64(c.label(gtx, new(op.Ops), s, 12, red, font.Normal).Size.X)/2)
		}
		wantW, wantH := max(minW, widest+18), 2*6.5+12+20
		r := c.draw.scenes[0].Labels[0].Rect
		gotW, gotH := r[1].X-r[0].X, r[3].Y-r[0].Y
		if math.Abs(gotW-wantW) > 0.5 || math.Abs(gotH-wantH) > 0.5 || r[0] != (drawings.Pt{X: 300, Y: 200}) {
			t.Errorf("MinWidth %v: Rect is %v, want %v × %v at 300, 200", minW, r, wantW, wantH)
		}
		box := shapesOf(c, shapeBox)
		if len(box) != 1 || math.Abs(float64(box[0].max.X-box[0].min.X)-2*wantW) > 1 {
			t.Errorf("MinWidth %v: the box is %+v", minW, box)
		}
		if n := len(shapesOf(c, shapeText)); n != 2 {
			t.Errorf("%d lines of text", n)
		}
	}
}

// A label turned about its point keeps that point where it was.
func TestARotatedLabelKeepsItsAnchor(t *testing.T) {
	at := drawings.Pt{X: 300, Y: 200}
	c := sceneChart(t, 2, func(out *drawings.Scene) {
		out.Labels = append(out.Labels, drawings.Label{
			At: at, Lines: []string{"Turned"}, H: drawings.AlignMiddle, V: drawings.AlignEnd, Align: drawings.AlignMiddle,
			Color: red, Size: 14, Box: true, BoxFill: red, PadX: 4, PadY: 4, Angle: -math.Pi / 6,
		})
	})
	r := c.draw.scenes[0].Labels[0].Rect
	// At is the middle of the box's bottom side: of corners 2 and 3.
	mid := drawings.Pt{X: (r[2].X + r[3].X) / 2, Y: (r[2].Y + r[3].Y) / 2}
	if math.Abs(mid.X-at.X) > 0.01 || math.Abs(mid.Y-at.Y) > 0.01 {
		t.Errorf("the bottom side's middle is %v, want %v", mid, at)
	}
	if a := math.Atan2(r[1].Y-r[0].Y, r[1].X-r[0].X); math.Abs(a+math.Pi/6) > 1e-9 {
		t.Errorf("the top side is at %v rad", a)
	}
}

// The renderer cuts a line to the pane itself before it splits it into dashes, so a line that didn't come
// through drawings.Build makes no more dashes than the pane holds.
func TestTheRendererCutsALineBeforeItsDashes(t *testing.T) {
	c := sceneChart(t, 2, func(out *drawings.Scene) {})
	f := &c.last
	sc := sceneCtx{c: c, gtx: c.gtx(), ratio: f.ratio, pw: float32(f.plot.Dx()), ph: float32(f.plot.Dy())}
	sc.line(&drawings.Line{A: drawings.Pt{X: -1e6, Y: 100}, B: drawings.Pt{X: 1e6, Y: 100}, Color: red, Width: 1, Dash: drawings.Dotted})
	if n, most := len(c.draw.sd.segs), f.plot.Dx()/8+2; n > most {
		t.Errorf("%d dashes for a pane %d px wide", n, f.plot.Dx())
	}
}

// A dashed or dotted line has butt ends: its first and last dashes end at the line's ends, where a solid line
// has its round ends half its width further (measurements 30.2).
func TestDashedLinesHaveButtEnds(t *testing.T) {
	for _, d := range []drawings.Dash{drawings.Dashed, drawings.Dotted} {
		for _, b := range []drawings.Pt{{X: 300, Y: 200}, {X: 300, Y: 260}} { // flat, and slanted
			c := sceneChart(t, 2, func(out *drawings.Scene) {
				out.Lines = append(out.Lines, drawings.Line{A: drawings.Pt{X: 100, Y: 200}, B: b, Color: red, Width: 3, Dash: d})
			})
			s := shapesOf(c, shapeDashes)
			if len(s) != 1 {
				t.Fatalf("dash %d: %+v", d, s)
			}
			// The dashes start at A, with no cap before it; a slanted quad reaches only its half width across.
			half := float32(3) // half of 3 dp at 2×
			if s[0].min.X < 200-0.01-half*float32(b.Y-200)/float32(math.Hypot(200, float64(b.Y-200))) || s[0].min.X > 200+0.01 {
				t.Errorf("dash %d to %v: the first dash starts at x %v, want 200", d, b, s[0].min.X)
			}
		}
	}
}
