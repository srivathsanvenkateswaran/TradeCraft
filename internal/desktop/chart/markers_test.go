package chart

import (
	"image/color"
	"math"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/op"

	"tradecraft/internal/desktop/theme"
)

// markerStudy is a study with only markers, as MA Cross's crosses or candle patterns are without their lines.
func markerStudy(ms ...Marker) Study { return Study{ID: "m1", Name: "Patterns", Markers: ms} }

// markerChart is a chart of type typ with n test bars and the studies, after its first frame.
func markerChart(typ Type, n int, st ...Study) *Chart {
	c := New(shaper, Dark)
	c.SetType(typ)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: testBars(n)})
	c.SetStudies(st)
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	return c
}

// The sizes from Lightweight Charts' utils.ts, worked out by hand for three spacings: a marker is
// ceiledEven(ceiledOdd(spacing within 12..30)) high, with a gap of at least 3 dp; an arrow is
// ceiledOdd(size) wide over a stem ceiledOdd(size/2) wide, a circle ceiledOdd(0.8·size) across and a square
// ceiledOdd(0.7·size), each at least as large as for a marker of 12.
var markerSizes = []struct {
	spacing                          float64
	size, margin                     int
	arrow, stem, circle, square      int
	marginTop, marginBottom, inBarOn float64 // the price scale's room
}{
	{3, 10, 3, 11, 5, 9, 9, 21, 21, 11},
	{6, 10, 3, 11, 5, 9, 9, 21, 21, 11},
	{20, 18, 3, 17, 9, 15, 13, 33, 33, 17},
}

func TestMarkerPlaces(t *testing.T) {
	const n = 40
	bars := testBars(n)
	var ms []Marker
	for _, pos := range []string{"aboveBar", "belowBar", "inBar"} {
		for _, shape := range []string{"arrowUp", "arrowDown", "circle", "square"} {
			ms = append(ms, Marker{Time: bars[n-12+len(ms)].Time, Position: pos, Shape: shape, Color: theme.Hex("#2962ff")})
		}
	}
	for _, ratio := range []float32{1, 2} {
		for _, sz := range markerSizes {
			c := markerChart(Candles, n, markerStudy(ms...))
			f := frameAt(t, c, sz.spacing, 0, ratio)
			if got := markerHeight(sz.spacing); got != sz.size {
				t.Errorf("spacing %v: marker %d high, want %d", sz.spacing, got, sz.size)
			}
			if got := markerMargin(sz.spacing); got != sz.margin {
				t.Errorf("spacing %v: gap %d, want %d", sz.spacing, got, sz.margin)
			}
			for shape, want := range map[string]int{"arrowUp": sz.arrow, "arrowDown": sz.arrow, "circle": sz.circle, "square": sz.square} {
				if got := shapeSize(shape, sz.size); got != want {
					t.Errorf("spacing %v: %s is %d across, want %d", sz.spacing, shape, got, want)
				}
			}
			if got := ceiledOdd(float64(sz.size) / 2); got != sz.stem {
				t.Errorf("spacing %v: the arrow's stem is %d wide, want %d", sz.spacing, got, sz.stem)
			}
			c.layoutMarkers(f, fontSize)
			shapes := c.markState.shapes
			if len(shapes) != len(ms) {
				t.Fatalf("spacing %v: %d shapes laid out, want %d", sz.spacing, len(shapes), len(ms))
			}
			half, gap := float64(sz.size)/2, float64(sz.margin)
			odd := float32(f.lineWidth()%2) / 2
			for k, it := range shapes {
				i := n - 12 + k
				b := bars[i]
				var y float64
				switch ms[k].Position {
				case "aboveBar":
					y = f.ps.Y(b.High) - half - gap
				case "belowBar":
					y = f.ps.Y(b.Low) + half + gap
				default:
					y = f.ps.Y(b.Close)
				}
				if x := float32(centre(f, i)) + odd; it.x != x || math.Abs(float64(it.y)-y*f.ratio) > 1e-3 || it.size != sz.size || it.shape != ms[k].Shape {
					t.Errorf("ratio %v spacing %v: %s %s at (%v, %v) size %d, want (%v, %v) size %d",
						ratio, sz.spacing, ms[k].Position, ms[k].Shape, it.x, it.y, it.size, x, y*f.ratio, sz.size)
				}
			}
			// One and a half markers and two gaps above and below the prices; with only markers in the bars, half
			// of that on both sides.
			if f.ps.Above != sz.marginTop || f.ps.Below != sz.marginBottom {
				t.Errorf("spacing %v: the scale keeps %v above and %v below, want %v and %v", sz.spacing, f.ps.Above, f.ps.Below, sz.marginTop, sz.marginBottom)
			}
			if top, bottom := markerMargins(sz.spacing, false, false, true); top != sz.inBarOn || bottom != sz.inBarOn {
				t.Errorf("spacing %v: in the bars only the scale keeps %v and %v, want %v", sz.spacing, top, bottom, sz.inBarOn)
			}
			if top, bottom := markerMargins(sz.spacing, true, false, false); top != sz.marginTop || bottom != 0 {
				t.Errorf("spacing %v: above only the scale keeps %v and %v, want %v and 0", sz.spacing, top, bottom, sz.marginTop)
			}
		}
	}

	// Markers on one bar stack away from it in their order: each one is a marker and a gap further out, and
	// one with a text takes the text's height and a tenth of it on each side more.
	b := bars[n-1]
	stack := []Marker{
		{Time: b.Time, Position: "aboveBar", Shape: "arrowDown", Text: "Cross"},
		{Time: b.Time, Position: "belowBar", Shape: "arrowUp"},
		{Time: b.Time, Position: "aboveBar", Shape: "circle"},
		{Time: b.Time, Position: "belowBar", Shape: "square"},
	}
	c := markerChart(Candles, n, markerStudy(stack...))
	f := frameAt(t, c, 6, 0, 2)
	c.layoutMarkers(f, fontSize)
	sh := c.markState.shapes
	const size, gap = 10.0, 3.0
	textH := float64(fontSize)
	for k, want := range []float64{
		f.ps.Y(b.High) - size/2 - gap,
		f.ps.Y(b.Low) + size/2 + gap,
		f.ps.Y(b.High) - size/2 - (gap + textH*1.2 + size + gap),
		f.ps.Y(b.Low) + size/2 + (gap + size + gap),
	} {
		if math.Abs(float64(sh[k].y)-want*f.ratio) > 1e-3 {
			t.Errorf("stacked marker %d at y %v, want %v", k, sh[k].y, want*f.ratio)
		}
	}

	// On an inverted scale a marker above the bar sits over the low, which is at the top.
	c = markerChart(Candles, n, markerStudy(Marker{Time: b.Time, Position: "aboveBar", Shape: "circle"}))
	c.SetInverted(true)
	f = frameAt(t, c, 6, 0, 1)
	c.layoutMarkers(f, fontSize)
	if want := f.ps.Y(b.Low) - size/2 - gap; math.Abs(float64(c.markState.shapes[0].y)-want) > 1e-3 {
		t.Errorf("inverted: above the bar at %v, want %v", c.markState.shapes[0].y, want)
	}

	// On a line the markers are at the close whatever their position.
	c = markerChart(Line, n, markerStudy(Marker{Time: b.Time, Position: "aboveBar", Shape: "circle"}))
	f = frameAt(t, c, 6, 0, 1)
	c.layoutMarkers(f, fontSize)
	if want := f.ps.Y(b.Close) - size/2 - gap; math.Abs(float64(c.markState.shapes[0].y)-want) > 1e-3 {
		t.Errorf("line: above the close at %v, want %v", c.markState.shapes[0].y, want)
	}
}

// Only the markers on the bars drawn are laid out, however many there are.
func TestOnlyMarkersInViewAreLaidOut(t *testing.T) {
	const n = 2000
	bars := testBars(n)
	ms := make([]Marker, n)
	for i, b := range bars {
		ms[i] = Marker{Time: b.Time, Position: "belowBar", Shape: "arrowUp", Color: theme.Hex("#26a69a")}
	}
	c := markerChart(Candles, n, markerStudy(ms...))
	f := frameAt(t, c, 6, 0, 2)
	c.layoutMarkers(f, fontSize)
	if got, want := len(c.markState.shapes), f.dhi-f.dlo+1; got != want {
		t.Fatalf("%d shapes laid out, want the %d bars drawn", got, want)
	}
}

func TestMarkerText(t *testing.T) {
	const n = 40
	bars := testBars(n)
	b := bars[n-2]
	ms := []Marker{
		{Time: b.Time, Position: "aboveBar", Shape: "arrowDown", Color: theme.Hex("#ef5350"), Text: "Cross down"},
		{Time: b.Time, Position: "belowBar", Shape: "arrowUp", Color: theme.Hex("#26a69a"), Text: "Cross up"},
		{Time: b.Time, Position: "inBar", Shape: "circle", Color: theme.Hex("#2962ff"), Text: "Doji"},
		{Time: bars[n-1].Time, Position: "aboveBar", Color: theme.Hex("#2962ff"), Text: "only text"},
	}
	c := markerChart(Candles, n, markerStudy(ms...))
	f := frameAt(t, c, 6, 0, 2)
	c.layoutMarkers(f, fontSize)
	const half, gap = 5.0, 3.0
	h := float64(fontSize)
	above := f.ps.Y(b.High) - half - gap
	below := f.ps.Y(b.Low) + half + gap
	in := f.ps.Y(b.Close)
	// The text's middle: further out than the shape by a tenth of the text's height, and below the shape's gap
	// as well when it is under it.
	want := []struct {
		text string
		x, y float64
	}{
		{"Cross down", f.view.X(float64(n - 2)), above - half - h*0.6},
		{"Cross up", f.view.X(float64(n - 2)), below + half + gap + h*0.6},
		{"Doji", f.view.X(float64(n - 2)), in + half + gap + h*0.6},
		// An unknown shape draws only its text, which stacks as if it had one.
		{"only text", f.view.X(float64(n - 1)), f.ps.Y(bars[n-1].High) - half - gap - half - h*0.6},
	}
	texts := c.markState.texts
	if len(texts) != len(want) {
		t.Fatalf("%d texts, want %d", len(texts), len(want))
	}
	for k, w := range want {
		if it := texts[k]; it.text != w.text || it.tx != w.x || math.Abs(it.ty-w.y) > 1e-9 || it.col != ms[k].Color {
			t.Errorf("text %q at (%v, %v) in %v, want %q at (%v, %v) in %v", it.text, it.tx, it.ty, it.col, w.text, w.x, w.y, ms[k].Color)
		}
	}
	if len(c.markState.shapes) != 3 {
		t.Errorf("%d shapes, want 3", len(c.markState.shapes))
	}

	// The texts are drawn: the body with them isn't the body without them.
	plain := make([]Marker, len(ms))
	for i, m := range ms {
		m.Text = ""
		plain[i] = m
	}
	with, without := markerChart(Candles, n, markerStudy(ms...)), markerChart(Candles, n, markerStudy(plain...))
	if dump(&with.body).sum == dump(&without.body).sum {
		t.Error("the markers' texts aren't drawn")
	}
}

// A marker whose time isn't a bar's goes on the next bar, as Lightweight Charts' timeToIndex finds it; one
// before the first bar on the first and one after the last on the last. None is left out.
func TestMarkersOffTheBarsGoToTheNextBar(t *testing.T) {
	const n = 40
	bars := testBars(n)
	c := markerChart(Candles, n, markerStudy(
		Marker{Time: bars[0].Time - 7200, Position: "aboveBar", Shape: "circle"},
		Marker{Time: bars[5].Time + 1, Position: "aboveBar", Shape: "circle"},
		Marker{Time: bars[9].Time, Position: "aboveBar", Shape: "circle"},
		Marker{Time: bars[n-1].Time + 86400, Position: "aboveBar", Shape: "circle"},
	))
	frameAt(t, c, 6, 0, 1)
	var got []int
	for _, pm := range c.markState.marks {
		got = append(got, pm.bar)
	}
	if want := []int{0, 6, 9, n - 1}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("markers on bars %v, want %v", got, want)
	}
}

// Markers and bar colours of a hidden, failed or pending study aren't drawn, wherever its pane is; a drawn
// study's are, also from a pane under the price pane.
func TestMarkersOfStudiesThatDrawNothing(t *testing.T) {
	const n = 40
	bars := testBars(n)
	orange := theme.Hex("#ff9800")
	st := func(mod func(*Study)) Study {
		cols := make([]color.NRGBA, n)
		cols[10] = orange
		s := Study{ID: "rsi", Name: "RSI", Pane: 1, Markers: []Marker{{Time: bars[10].Time, Position: "aboveBar", Shape: "circle"}}, BarColors: cols,
			Series: []Series{{Kind: LineSeries, Values: rising(n, 40)}}}
		mod(&s)
		return s
	}
	for name, tc := range map[string]struct {
		mod  func(*Study)
		draw bool
	}{
		"drawn":   {func(*Study) {}, true},
		"hidden":  {func(s *Study) { s.Hidden = true }, false},
		"failed":  {func(s *Study) { s.Err = "no" }, false},
		"pending": {func(s *Study) { s.Pending = true }, false},
	} {
		c := markerChart(Candles, n, st(tc.mod))
		frameAt(t, c, 6, 0, 1)
		if got := len(c.markState.marks) > 0; got != tc.draw {
			t.Errorf("%s: markers placed %v", name, got)
		}
		if got := c.barCol(10) == orange; got != tc.draw {
			t.Errorf("%s: bar 10 coloured %v", name, got)
		}
	}
}

func TestBarColours(t *testing.T) {
	const n, bar = 40, 10
	orange := theme.Hex("#ff9800")
	cols := make([]color.NRGBA, n)
	cols[bar] = orange
	st := Study{ID: "rsi", Name: "RSI", Pane: 1, BarColors: cols, Series: []Series{{Kind: LineSeries, Values: rising(n, 40)}}}
	// How many of rs cover bar's middle column.
	inBar := func(f *frame, rs []rect) int {
		x, k := centre(f, bar), 0
		for _, r := range rs {
			if r.x0 <= x && x < r.x1 {
				k++
			}
		}
		return k
	}
	plainArea := func(b *batch) int { return area(b.up) + area(b.down) + area(b.upBorder) + area(b.downBorder) }
	for _, typ := range []Type{Candles, HollowCandles, Bars} {
		for _, ratio := range []float32{1, 2} {
			c := markerChart(typ, n, st)
			f := frameAt(t, c, 6, 0, ratio)
			c.seriesRects(f)
			b := &c.batch
			if k := inBar(f, b.up) + inBar(f, b.down) + inBar(f, b.upBorder) + inBar(f, b.downBorder); k != 0 {
				t.Errorf("%s at %v: %d rectangles of bar %d in the up and down colours", typ.Name(), ratio, k, bar)
			}
			if len(b.colored) != 1 || b.colored[0].col != orange || inBar(f, b.colored[0].rects) == 0 {
				t.Fatalf("%s at %v: coloured groups %+v", typ.Name(), ratio, b.colored)
			}
			var got []rect
			for _, g := range append(b.colored, b.coloredBorder...) {
				got = append(got, g.rects...)
			}
			if a, o, found := overlaps(got); found {
				t.Errorf("%s at %v: %v and %v overlap", typ.Name(), ratio, a, o)
			}
			// The bar has what it would have otherwise, in another colour.
			plain := st
			plain.BarColors = nil
			ref := markerChart(typ, n, plain)
			rf := frameAt(t, ref, 6, 0, ratio)
			ref.seriesRects(rf)
			want := plainArea(&ref.batch) - plainArea(b)
			if typ == HollowCandles && testBars(n)[bar].Close >= testBars(n)[bar].Open {
				// A hollow candle that closed up is filled in the colour, as the browser's body colour fills it.
				if area(got) <= want {
					t.Errorf("hollow at %v: the coloured up candle isn't filled (%d px, hollow %d)", ratio, area(got), want)
				}
			} else if area(got) != want {
				t.Errorf("%s at %v: bar %d covers %d px in its colour, %d without", typ.Name(), ratio, bar, area(got), want)
			}
		}
	}
	// The other types don't take bar colours.
	for _, typ := range []Type{Line, Renko, HeikinAshi} {
		c := markerChart(typ, n, st)
		c.seriesRects(&c.last)
		if len(c.batch.colored) != 0 || c.barCol(bar) != (color.NRGBA{}) {
			t.Errorf("%s takes bar colours", typ.Name())
		}
	}

	// The last bar's colour is that of its price line, as the library's last value has the bar's colour.
	last := make([]color.NRGBA, n)
	last[n-1] = orange
	c := markerChart(Candles, n, Study{ID: "x", BarColors: last})
	f := frameAt(t, c, 6, 0, 1)
	if got := c.lastValueColor(f, n-1); got != orange {
		t.Errorf("the price line is %v, want %v", got, orange)
	}

	// Zoomed out several bars share a column, which has the colour of the last of them when that has one.
	all := make([]color.NRGBA, n)
	for i := range all {
		all[i] = orange
	}
	c = markerChart(Candles, n, Study{ID: "x", BarColors: all})
	f = frameAt(t, c, 0.5, 0, 1)
	c.seriesRects(f)
	if len(c.batch.up)+len(c.batch.down) != 0 || len(c.batch.colored) != 1 {
		t.Errorf("zoomed out: %d up, %d down, %d colours", len(c.batch.up), len(c.batch.down), len(c.batch.colored))
	}
}

// Markers and bar colours are part of the cached body: new ones draw it again, and the same ones don't change it.
func TestMarkersAreInTheBody(t *testing.T) {
	const n = 40
	bars := testBars(n)
	var r input.Router
	var ops op.Ops
	c := markerChart(Candles, n)
	layoutFrame(c, &r, &ops)
	before, builds := dump(&c.body).sum, c.bodyBuilds
	c.SetStudies([]Study{markerStudy(Marker{Time: bars[n-3].Time, Position: "belowBar", Shape: "arrowUp", Color: theme.Hex("#26a69a")})})
	layoutFrame(c, &r, &ops)
	if c.bodyBuilds != builds+1 || dump(&c.body).sum == before {
		t.Fatal("new markers don't draw the body again")
	}
	withMarker, builds := dump(&c.body).sum, c.bodyBuilds
	layoutFrame(c, &r, &ops)
	if c.bodyBuilds != builds {
		t.Error("the same frame drew the body again")
	}
	cols := make([]color.NRGBA, n)
	cols[n-3] = theme.Hex("#ff9800")
	c.SetStudies([]Study{{ID: "x", BarColors: cols}})
	layoutFrame(c, &r, &ops)
	if dump(&c.body).sum == withMarker || dump(&c.body).sum == before {
		t.Error("bar colours don't change the body")
	}
	// A live bar puts the markers on the bars again.
	c.SetStudies([]Study{markerStudy(Marker{Time: bars[n-1].Time + 3600, Position: "belowBar", Shape: "arrowUp"})})
	layoutFrame(c, &r, &ops)
	if got := c.markState.marks[0].bar; got != n-1 {
		t.Fatalf("a marker after the last bar is on bar %d", got)
	}
	nb := bars[n-1]
	nb.Time += 3600
	c.AppendBar(nb, nil)
	layoutFrame(c, &r, &ops)
	if got := c.markState.marks[0].bar; got != n {
		t.Errorf("after a new bar at its time the marker is on bar %d, want %d", got, n)
	}
}

// The shapes have the library's corners, and all go round the same way, so that two of one colour that
// overlap in a path are both filled.
func TestMarkerShapes(t *testing.T) {
	const r = 2
	for _, sz := range markerSizes {
		up := markItem{x: 100.5, y: 50, size: sz.size, shape: "arrowUp"}
		down, square := up, up
		down.shape, square.shape = "arrowDown", "square"
		var a, b, c [7]f32.Point
		pu, pd, ps := markerPolygon(&up, r, &a), markerPolygon(&down, r, &b), markerPolygon(&square, r, &c)
		ha, hb := float32(sz.arrow-1)/2*r, float32(sz.stem-1)/2*r
		// drawArrow's points for an arrow up; down is the same mirrored.
		want := []f32.Point{{X: 100.5 - ha, Y: 50}, {X: 100.5, Y: 50 - ha}, {X: 100.5 + ha, Y: 50}, {X: 100.5 + hb, Y: 50},
			{X: 100.5 + hb, Y: 50 + ha}, {X: 100.5 - hb, Y: 50 + ha}, {X: 100.5 - hb, Y: 50}}
		if !slices.Equal(pu, want) {
			t.Errorf("spacing %v: arrow up %v, want %v", sz.spacing, pu, want)
		}
		for k := range want {
			want[k].Y = 100 - want[k].Y
		}
		slices.Reverse(want)
		if !slices.Equal(pd, want) {
			t.Errorf("spacing %v: arrow down %v, want %v", sz.spacing, pd, want)
		}
		half, side := float32(sz.square-1)*r/2, float32(sz.square)*r
		if want := []f32.Point{{X: 100.5 - half, Y: 50 - half}, {X: 100.5 - half + side, Y: 50 - half}, {X: 100.5 - half + side, Y: 50 - half + side}, {X: 100.5 - half, Y: 50 - half + side}}; !slices.Equal(ps, want) {
			t.Errorf("spacing %v: square %v, want %v", sz.spacing, ps, want)
		}
		for name, pts := range map[string][]f32.Point{"arrowUp": pu, "arrowDown": pd, "square": ps} {
			if area := shoelace(pts); area <= 0 {
				t.Errorf("spacing %v: %s goes round the other way (%v)", sz.spacing, name, area)
			}
		}
	}
	// circle, which the circle marker is, goes round clockwise on screen too: its first arc goes from the
	// right of the circle down.
	if octagon[0][1].X <= 0 || octagon[0][1].Y <= 0 || octagon[7][1].X <= 0 {
		t.Errorf("the octagon starts at %v", octagon[0])
	}
}

// shoelace is twice the polygon's area, positive when it goes clockwise on screen (y down).
func shoelace(pts []f32.Point) float32 {
	a := float32(0)
	for i, p := range pts {
		q := pts[(i+1)%len(pts)]
		a += p.X*q.Y - q.X*p.Y
	}
	return a
}

// A tick that only changes the forming bar's prices can't move a marker or a bar colour, so it doesn't place
// them again; nor does a new bar, which only moves the markers after the old last bar onto it. New studies do.
func TestALiveTickDoesntPlaceTheMarkersAgain(t *testing.T) {
	const n = 40
	for _, typ := range []Type{Candles, HeikinAshi} {
		bars := testBars(n)
		cols := make([]color.NRGBA, n)
		cols[n-1] = theme.Hex("#ff9800")
		st := markerStudy(
			Marker{Time: bars[n-1].Time, Position: "aboveBar", Shape: "circle"},
			Marker{Time: bars[n-1].Time + 3600, Position: "belowBar", Shape: "circle"},
		)
		st.BarColors = cols
		c := markerChart(typ, n, st)
		var r input.Router
		var ops op.Ops
		builds := c.markState.builds
		last := bars[n-1]
		last.Close += 0.25
		c.UpdateLastBar(last, nil)
		layoutFrame(c, &r, &ops)
		if c.markState.builds != builds {
			t.Errorf("%s: a tick placed the markers again", typ.Name())
		}
		if typ == Candles && c.barCol(n-1) != cols[n-1] {
			t.Errorf("%s: after a tick the last bar is %v", typ.Name(), c.barCol(n-1))
		}
		next := last
		next.Time += 3600
		c.AppendBar(next, nil)
		layoutFrame(c, &r, &ops)
		if c.markState.builds != builds {
			t.Errorf("%s: a new bar placed every marker again", typ.Name())
		}
		if got := []int{c.markState.marks[0].bar, c.markState.marks[1].bar}; got[0] != n-1 || got[1] != n {
			t.Errorf("%s: after a new bar the markers are on bars %v, want %d and %d", typ.Name(), got, n-1, n)
		}
		c.SetStudies([]Study{st})
		layoutFrame(c, &r, &ops)
		if c.markState.builds == builds {
			t.Errorf("%s: new studies didn't place the markers", typ.Name())
		}
	}
}

// Markers are stacked in the order of their times, as the browser sorts them, so a marker between two bars
// comes before one at the time of the bar it goes on, whichever study it is from.
func TestMarkersStackInTheOrderOfTheirTimes(t *testing.T) {
	const n = 40
	bars := testBars(n)
	red, blue := theme.Hex("#ef5350"), theme.Hex("#2962ff")
	c := markerChart(Candles, n,
		markerStudy(Marker{Time: bars[10].Time, Position: "aboveBar", Shape: "circle", Color: red}),
		markerStudy(Marker{Time: bars[9].Time + 60, Position: "aboveBar", Shape: "circle", Color: blue}),
	)
	f := frameAt(t, c, 6, 30, 1)
	c.layoutMarkers(f, fontSize)
	sh := c.markState.shapes
	if len(sh) != 2 || sh[0].col != blue || sh[1].col != red || !(sh[1].y < sh[0].y) {
		t.Fatalf("stacked %+v, want the blue one nearest the bar and the red one above it", sh)
	}
}

// While the price scale is manual the room for the markers stays as autoscale left it, as Lightweight Charts
// works it out only when it fits the scale: zooming or new markers don't squeeze the range.
func TestMarkerRoomStaysWhileTheScaleIsManual(t *testing.T) {
	const n = 400
	bars := testBars(n)
	c := markerChart(Candles, n, markerStudy(Marker{Time: bars[n-5].Time, Position: "aboveBar", Shape: "circle"}))
	f := frameAt(t, c, 6, 0, 1)
	if f.ps.Above != 21 || f.ps.Below != 0 {
		t.Fatalf("autoscale keeps %v and %v", f.ps.Above, f.ps.Below)
	}
	c.SetAutoScale(false)
	if f := frameAt(t, c, 20, 0, 1); f.ps.Above != 21 || f.ps.Below != 0 {
		t.Errorf("manual at spacing 20: %v and %v, want 21 and 0 as before", f.ps.Above, f.ps.Below)
	}
	c.SetStudies([]Study{markerStudy(Marker{Time: bars[n-5].Time, Position: "belowBar", Shape: "circle"})})
	if f := frameAt(t, c, 20, 0, 1); f.ps.Above != 21 || f.ps.Below != 0 {
		t.Errorf("manual with other markers: %v and %v, want 21 and 0 as before", f.ps.Above, f.ps.Below)
	}
	c.SetAutoScale(true)
	if f := frameAt(t, c, 20, 0, 1); f.ps.Above != 0 || f.ps.Below != 33 {
		t.Errorf("autoscale again: %v and %v, want 0 and 33", f.ps.Above, f.ps.Below)
	}
}

// The legend's values and the crosshair's dot keep the type's colours on a bar a study colours, as the
// browser's legend colours its values by the change; the price line and its tag take the bar's colour.
func TestBarColoursLeaveTheLegendAlone(t *testing.T) {
	const n = 40
	orange := theme.Hex("#ff9800")
	cols := make([]color.NRGBA, n)
	cols[n-1] = orange
	c := markerChart(Candles, n, Study{ID: "x", BarColors: cols})
	f := frameAt(t, c, 6, 0, 1)
	want := c.Theme.Up
	if !c.disp.up(n - 1) {
		want = c.Theme.Down
	}
	if got := c.barColor(f, n-1); got != want {
		t.Errorf("the legend's colour for the bar is %v, want %v", got, want)
	}
	if got := c.lastValueColor(f, n-1); got != orange {
		t.Errorf("the price line is %v, want %v", got, orange)
	}
}

// What a shape covers across, which fillStrips cuts the strips by, is all of the drawn shape: the square is
// off centre, half a marker pixel more to the right.
func TestMarkerExtentCoversTheShape(t *testing.T) {
	for _, r := range []float32{1, 2} {
		for _, sz := range markerSizes {
			for _, shape := range []string{"arrowUp", "arrowDown", "circle", "square"} {
				it := markItem{x: 128.5, y: 50, size: sz.size, shape: shape}
				x0, x1 := markerExtent(&it, r)
				lo, hi := it.x, it.x
				if shape == "circle" {
					rad := float32(sz.circle-1) / 2 * r
					lo, hi = it.x-rad, it.x+rad
				} else {
					var buf [7]f32.Point
					for _, p := range markerPolygon(&it, r, &buf) {
						lo, hi = min(lo, p.X), max(hi, p.X)
					}
				}
				if x0 != lo || x1 != hi {
					t.Errorf("%s at %v, spacing %v: across %v to %v, drawn %v to %v", shape, r, sz.spacing, x0, x1, lo, hi)
				}
			}
		}
	}
}

// A change of display bars' times that isn't a new bar after the last places every marker again: Renko's
// last brick made anew from a moved close, and another chart type. placeMarks' shortcut, which places only
// the markers on the old last bar, is for new bars after it alone.
func TestMovedBarsPlaceTheMarkersAgain(t *testing.T) {
	const n = 400
	bars := testBars(n)
	c := markerChart(Renko, n, markerStudy(Marker{Time: bars[n/2].Time, Position: "aboveBar", Shape: "circle"}))
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	builds, times := c.markState.builds, slices.Clone(c.disp.times)
	last := c.data.Bars[n-1]
	last.Close -= 3 * c.disp.box // the last bricks turn
	last.Low = min(last.Low, last.Close)
	c.UpdateLastBar(last, nil)
	layoutFrame(c, &r, &ops)
	same := 0
	for same < min(len(times), len(c.disp.times)) && times[same] == c.disp.times[same] {
		same++
	}
	if same >= len(times) {
		t.Fatal("the tick didn't change a brick's time; the test proves nothing")
	}
	if c.markState.builds != builds+1 {
		t.Errorf("bricks that moved placed the markers %d times, want once", c.markState.builds-builds)
	}
	c.SetType(Candles)
	layoutFrame(c, &r, &ops)
	if c.markState.builds != builds+2 {
		t.Errorf("another type placed the markers %d times, want once", c.markState.builds-builds-1)
	}
}
