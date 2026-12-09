package chart

import (
	"crypto/sha256"
	"encoding/binary"
	"hash"
	"image"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"unsafe"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/theme"
)

// opsDump is what an op list holds, including the lists its calls reach: the glyph paths of
// Gio's shaper each have their own. Gio has no public way to read ops back, so this reads the
// list's fields.
type opsDump struct {
	sum   [sha256.Size]byte      // of all op data and strings, the same for lists that draw the same
	lists map[unsafe.Pointer]int // the lists reached; holding them keeps their addresses unique
	other int                    // references that are neither lists, strings nor images, such as event tags
}

func dump(o *op.Ops) opsDump {
	d := opsDump{lists: map[unsafe.Pointer]int{}}
	h := sha256.New()
	d.add(h, reflect.ValueOf(&o.Internal))
	h.Sum(d.sum[:0])
	return d
}

func (d *opsDump) add(h hash.Hash, list reflect.Value) {
	num := func(n int) { h.Write(binary.LittleEndian.AppendUint64(nil, uint64(n))) }
	if i, ok := d.lists[list.UnsafePointer()]; ok {
		num(i)
		return
	}
	d.lists[list.UnsafePointer()] = len(d.lists)
	data, refs := list.Elem().FieldByName("data").Bytes(), list.Elem().FieldByName("refs")
	num(len(data))
	h.Write(data)
	num(refs.Len())
	for i := 0; i < refs.Len(); i++ {
		switch ref := refs.Index(i).Elem(); {
		case ref.Type() == list.Type():
			d.add(h, ref)
		case ref.Type() == reflect.TypeFor[*string]():
			num(ref.Elem().Len())
			h.Write([]byte(ref.Elem().String()))
		case ref.Type() == reflect.TypeFor[*image.RGBA]():
			// An image op's pixels, then its handle, which tells Gio's texture cache that it is the same.
			img := (*image.RGBA)(ref.UnsafePointer())
			num(img.Rect.Dx())
			num(img.Rect.Dy())
			h.Write(img.Pix)
			i++
		default:
			d.other++
		}
	}
}

func (d opsDump) reaches(o *op.Ops) bool {
	_, ok := d.lists[unsafe.Pointer(&o.Internal)]
	return ok
}

// constant is n values of v.
func constant(n int, v float64) []float64 { return slices.Repeat([]float64{v}, n) }

func TestHoverReusesTheBody(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	b, s := c.bodyBuilds, c.scaleBuilds
	body := dump(&c.body)
	if b != 1 || s != 1 {
		t.Fatalf("the first frame built the body %d times and the scales %d times", b, s)
	}
	for x := float32(100); x < 1000; x += 100 {
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(x, 300)})
		layoutFrame(c, &r, &ops)
		if !dump(&ops).reaches(&c.body) {
			t.Fatal("the frame doesn't draw the body")
		}
	}
	if c.bodyBuilds != b || c.scaleBuilds != s {
		t.Fatalf("hover rebuilt: body %d→%d scales %d→%d", b, c.bodyBuilds, s, c.scaleBuilds)
	}
	if dump(&c.body).sum != body.sum {
		t.Fatal("hovering changed the body's ops")
	}
	if body.other != 0 {
		t.Fatalf("the body has %d event tags; input belongs outside it", body.other)
	}
}

// Everything that changes what the body shows builds it again, once, and the body on screen is
// then what a chart with no cache would draw.
func TestBodyRebuildsOnChange(t *testing.T) {
	const n = 60 // few enough bars that the time axis shows hours
	line := func(v float64, w float32) []Overlay {
		return []Overlay{{Label: "EMA", Color: theme.Hex("#2962ff"), Width: w, Values: constant(n, v)}}
	}
	series := func(edit func(d *Data)) func(c *Chart, gtx *layout.Context) {
		return func(c *Chart, _ *layout.Context) {
			d := *c.data
			edit(&d)
			c.SetSeries(&d)
		}
	}
	for _, tc := range []struct {
		name   string
		change func(c *Chart, gtx *layout.Context)
		same   bool // the ops can come out as they were
	}{
		{name: "Pan", change: func(c *Chart, _ *layout.Context) { c.Pan(30) }},
		{name: "ZoomAt", change: func(c *Chart, _ *layout.Context) { c.ZoomAt(300, 1) }},
		{name: "SetLogicalRange", change: func(c *Chart, _ *layout.Context) { c.SetLogicalRange(100, 400) }},
		{name: "Pinch", change: func(c *Chart, _ *layout.Context) { c.Pinch(1.2) }},
		{name: "SetType", change: func(c *Chart, _ *layout.Context) { c.SetType(HeikinAshi) }},
		{name: "Theme", change: func(c *Chart, _ *layout.Context) { c.Theme = Light }},
		{name: "Theme.Up", change: func(c *Chart, _ *layout.Context) { c.Theme.Up = theme.Hex("#ffffff") }},
		{name: "Theme.VolumeUp", change: func(c *Chart, _ *layout.Context) { c.Theme.VolumeUp.A = 0xff }},
		{name: "Theme.Font", change: func(c *Chart, _ *layout.Context) { c.Theme.Font = font.Font{Typeface: "none"} }, same: true},
		{name: "ShowVolume", change: func(c *Chart, _ *layout.Context) { c.ShowVolume = false }},
		{name: "BatchPaths", change: func(c *Chart, _ *layout.Context) { c.BatchPaths = !c.BatchPaths }},
		{name: "AppendBar", change: func(c *Chart, _ *layout.Context) {
			b := c.data.Bars[n-1]
			b.Time += 3600
			c.AppendBar(b, []float64{105})
		}},
		{name: "UpdateLastBar", change: func(c *Chart, _ *layout.Context) {
			b := c.data.Bars[n-1]
			b.Close += 0.3
			c.UpdateLastBar(b, []float64{105})
		}},
		{name: "SetSeries", change: series(func(d *Data) { d.Bars = testBars(n - 10) })},
		{name: "SetSeries with the same data", change: series(func(*Data) {}), same: true},
		{name: "SetSeries with another shift", change: series(func(d *Data) { d.Shift = 19800 })},
		{name: "SetSeries with another time format", change: series(func(d *Data) { d.Time.TimeVisible = false })},
		{name: "SetLines with other values", change: func(c *Chart, _ *layout.Context) { c.SetLines(line(107, 1)) }},
		{name: "SetLines with another width", change: func(c *Chart, _ *layout.Context) { c.SetLines(line(105, 3)) }},
		{name: "SetLines with none", change: func(c *Chart, _ *layout.Context) { c.SetLines(nil) }},
		{name: "display scale", change: func(_ *Chart, gtx *layout.Context) { gtx.Metric.PxPerDp = 1.5 }},
		{name: "text scale", change: func(_ *Chart, gtx *layout.Context) { gtx.Metric.PxPerSp = 2.5 }},
		{name: "locale", change: func(_ *Chart, gtx *layout.Context) {
			gtx.Locale = system.Locale{Language: "ar", Direction: system.RTL}
		}, same: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testChart()
			d := *c.data
			d.Bars, d.Lines = testBars(n), line(105, 1)
			c.SetSeries(&d)
			gtx := testContext()
			var r input.Router
			var ops op.Ops
			layoutIn(c, &r, &ops, gtx)
			before, b, s := dump(&c.body), c.bodyBuilds, c.scaleBuilds
			tc.change(c, &gtx)
			layoutIn(c, &r, &ops, gtx)
			after := dump(&c.body)
			if c.bodyBuilds != b+1 || c.scaleBuilds != s+1 {
				t.Fatalf("body built %d times and scales %d times, want once", c.bodyBuilds-b, c.scaleBuilds-s)
			}
			if !tc.same && after.sum == before.sum {
				t.Fatal("the body's ops didn't change")
			}
			layoutIn(c, &r, &ops, gtx)
			if c.bodyBuilds != b+1 || c.scaleBuilds != s+1 {
				t.Fatal("the next frame built it again")
			}
			c.bodyOK, c.lastOK = false, false
			layoutIn(c, &r, &ops, gtx)
			if dump(&c.body).sum != after.sum {
				t.Fatal("the cached body isn't what a new one draws")
			}
		})
	}
}

func TestBodyRebuildsOnScaleAndSize(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	sums := map[[sha256.Size]byte]bool{dump(&c.body).sum: true}
	step := func(name string, gtx layout.Context) {
		t.Helper()
		b := c.bodyBuilds
		layoutIn(c, &r, &ops, gtx)
		if c.bodyBuilds != b+1 {
			t.Fatalf("%s: body built %d times, want once", name, c.bodyBuilds-b)
		}
		sum := dump(&c.body).sum
		if sums[sum] {
			t.Fatalf("%s: the body is one from before", name)
		}
		sums[sum] = true
	}
	gtx := testContext()
	gtx.Metric.PxPerDp, gtx.Metric.PxPerSp = 1, 1
	step("1×", gtx)
	gtx.Constraints = layout.Exact(image.Pt(1200, 800))
	step("1200×800", gtx)

	// With no room for a plot there is only the background, as in a chart without data.
	small := gtx
	small.Constraints = layout.Exact(image.Pt(15, 15))
	b := c.bodyBuilds
	layoutIn(c, &r, &ops, small)
	var emptyOps op.Ops
	layoutIn(New(shaper, Dark), new(input.Router), &emptyOps, small)
	if got := dump(&ops); c.bodyBuilds != b || got.reaches(&c.body) || got.sum != dump(&emptyOps).sum {
		t.Fatalf("15×15 px draws more than the background (body built %d times)", c.bodyBuilds-b)
	}
	layoutIn(c, &r, &ops, gtx)
	if !dump(&ops).reaches(&c.body) {
		t.Fatal("no body after the chart got its size back")
	}
}

func TestOverlayFollowsHoverWithoutRebuild(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	move := func(x, y float32) (opsDump, int, float64) {
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(x, y)})
		layoutFrame(c, &r, &ops)
		fresh, ok := c.compute(c.gtx())
		if !ok || c.last.hover != fresh.hover || c.last.hoverY != fresh.hoverY {
			t.Fatalf("at %v,%v the reused frame hovers bar %d at %v, a new one bar %d at %v", x, y, c.last.hover, c.last.hoverY, fresh.hover, fresh.hoverY)
		}
		return dump(&ops), c.last.hover, c.last.hoverY
	}
	layoutFrame(c, &r, &ops)
	off, b := dump(&ops), c.bodyBuilds
	if c.last.hover != -1 {
		t.Fatalf("hovering bar %d without a pointer", c.last.hover)
	}
	d1, i1, _ := move(500, 300)
	d2, i2, y2 := move(900, 400)
	if i1 < 0 || i2 <= i1 || y2 != 200 {
		t.Fatalf("hovered bars %d then %d, y %v", i1, i2, y2)
	}
	if d1.sum == off.sum || d2.sum == d1.sum {
		t.Fatal("the overlay doesn't follow the pointer")
	}
	if _, i, _ := move(1590, 400); i != -1 {
		t.Fatalf("over the price axis the crosshair is on bar %d", i)
	}
	r.Queue(pointer.Event{Kind: pointer.Cancel})
	layoutFrame(c, &r, &ops)
	if c.last.hover != -1 || dump(&ops).sum != off.sum {
		t.Fatal("the crosshair stays after the pointer left")
	}
	if c.bodyBuilds != b {
		t.Fatalf("hovering built the body %d times", c.bodyBuilds-b)
	}
}

// An axis width that compute left for the next frame is applied then, even when nothing else
// changed.
func TestNextFrameAppliesANewAxisWidth(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	b := c.bodyBuilds
	c.axisW += axisShrink - 2
	layoutFrame(c, &r, &ops)
	if c.last.axisW != float64(c.axisW) || c.bodyBuilds != b+1 {
		t.Fatalf("drawn with an axis of %v dp, not %d; body built %d times", c.last.axisW, c.axisW, c.bodyBuilds-b)
	}
}

// The body keeps the glyph paths it was recorded with after the shaper has dropped them from its
// cache of the last 1000 strings.
func TestBodyOutlivesTheShaperCache(t *testing.T) {
	own := text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection()))
	c := testChart()
	c.shaper = own
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	b, body := c.bodyBuilds, dump(&c.body)
	if len(body.lists) < 10 {
		t.Fatalf("the body has %d op lists, no labels?", len(body.lists))
	}
	for i := range 3000 {
		c.measure(c.gtx(), "other "+strconv.Itoa(i), font.Normal)
		if i%500 == 0 {
			c.scratch.Reset()
			runtime.GC()
		}
	}
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(500, 300)})
	layoutFrame(c, &r, &ops)
	if c.bodyBuilds != b || !dump(&ops).reaches(&c.body) {
		t.Fatalf("not a replay: body built %d times", c.bodyBuilds-b)
	}
	if dump(&c.body).sum != body.sum {
		t.Fatal("the body changed when the shaper's cache moved on")
	}
	// The cache did move on: a new body has the same ops, but with newly shaped paths.
	c.bodyOK = false
	layoutFrame(c, &r, &ops)
	again := dump(&c.body)
	if again.sum != body.sum {
		t.Fatal("a new body differs from the replayed one")
	}
	for l := range again.lists {
		if _, ok := body.lists[l]; ok && l != unsafe.Pointer(&c.body.Internal) {
			t.Fatal("a label's path was still in the shaper's cache; the test proves nothing")
		}
	}
}

func TestSetLines(t *testing.T) {
	c := New(shaper, Dark)
	c.SetLines([]Overlay{{Values: []float64{1}}}) // no data: nothing to put them on
	c = testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	b, hi, view := c.bodyBuilds, c.last.ps.Max, c.view
	c.SetLines([]Overlay{{Label: "far", Width: 1, Values: constant(2000, 1000)}})
	layoutFrame(c, &r, &ops)
	if c.bodyBuilds != b+1 || c.last.ps.Max <= hi || c.last.ps.Max < 1000 {
		t.Fatalf("body built %d times, scale up to %v", c.bodyBuilds-b, c.last.ps.Max)
	}
	if c.view.RightOffset != view.RightOffset || c.view.Spacing != view.Spacing {
		t.Fatalf("new lines moved the view: %+v -> %+v", view, c.view)
	}
	if len(c.Data().Lines) != 1 || c.Data().Lines[0].Label != "far" {
		t.Fatalf("lines %+v", c.Data().Lines)
	}
}

func TestDashes(t *testing.T) {
	c := testChart()
	for _, tc := range []struct {
		name string
		got  []rect
		want []rect
	}{
		{"price line at 2×", c.dashedH(nil, 0, 18, 5, 2, dash.PriceLine(2)), []rect{{0, 5, 2, 7}, {8, 5, 10, 7}, {16, 5, 18, 7}}},
		{"baseline middle at 1×", c.dashedH(nil, 0, 12, 5, 1, dash.BaselineMiddle(1)), []rect{{0, 5, 1, 6}, {5, 5, 6, 6}, {10, 5, 11, 6}}},
		{"crosshair at 1×", c.dashedV(nil, 7, 3, 20, 1, dash.Crosshair(1)), []rect{{7, 3, 8, 9}, {7, 15, 8, 20}}},
		{"solid", c.dashedH(nil, 2, 9, 5, 1, nil), []rect{{2, 5, 9, 6}}},
		{"empty", c.dashedV(nil, 7, 4, 4, 1, dash.PriceLine(1)), nil},
		{"appended", c.dashedH([]rect{{1, 2, 3, 4}}, 0, 2, 0, 1, dash.Crosshair(1)), []rect{{1, 2, 3, 4}, {0, 0, 2, 1}}},
	} {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, tc.got, tc.want)
		}
	}
	// Every dash of a line as wide as a large window starts and ends on its own pixel.
	rs := c.dashedH(nil, 0, 5000, 0, 2, dash.Crosshair(2))
	for i, r := range rs {
		if want := (rect{24 * i, 0, min(24*i+12, 5000), 2}); r != want {
			t.Fatalf("dash %d is %v, want %v", i, r, want)
		}
	}
	if len(rs) != 209 {
		t.Fatalf("%d dashes", len(rs))
	}
}

// A shape is in the path of each strip that it is in, and in no other.
func TestFillStrips(t *testing.T) {
	const w = stripWidth
	f := &frame{plot: image.Rect(0, 0, 3*w+10, 50)}
	for _, tc := range []struct {
		name   string
		shapes [][2]float32
		reach  float32
		want   [][]int // by strip, without the empty ones
	}{
		{name: "none"},
		{name: "outside the plot", shapes: [][2]float32{{-9, 0}, {3*w + 10, 3*w + 20}}},
		{name: "inside a strip", shapes: [][2]float32{{-3, 3}, {3, 9}, {w, w + 5}, {3*w + 5, 3*w + 20}}, want: [][]int{{0, 1}, {2}, {3}}},
		{name: "up to an edge", shapes: [][2]float32{{w - 5, w}, {w, w + 5}}, want: [][]int{{0}, {1}}},
		{name: "over an edge", shapes: [][2]float32{{w - 5, w + 0.5}, {w - 0.5, w + 5}, {2*w + 1, 2*w + 2}}, want: [][]int{{0, 1}, {0, 1}, {2}}},
		{name: "over a whole strip", shapes: [][2]float32{{5, 2*w + 5}, {w + 1, w + 2}}, want: [][]int{{0}, {0, 1}, {0}}},
		{name: "one further left than the one before", shapes: [][2]float32{{w + 2, w + 9}, {w - 1, w + 6}}, reach: 3, want: [][]int{{1}, {0, 1}}},
	} {
		var ops op.Ops
		var got, want []int
		fillStrips(&ops, f, len(tc.shapes), tc.reach, func(i int) (x0, x1 float32) { return tc.shapes[i][0], tc.shapes[i][1] }, func(p *clip.Path, i int, left, right float32) {
			if s := tc.shapes[i]; s[0] >= right || s[1] <= left || int(left)%w != 0 || right <= left {
				t.Errorf("%s: shape %d is in the strip from %v to %v", tc.name, i, left, right)
			}
			if p.Pos() == (f32.Point{}) { // the first of a path
				got = append(got, -1)
			}
			got = append(got, i)
			addPolygon(p, []f32.Point{{X: 1, Y: 1}, {X: 2, Y: 1}, {X: 2, Y: 2}})
		}, solid(50, Dark.Up))
		for _, strip := range tc.want {
			want = append(append(want, -1), strip...)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", tc.name, got, want)
		}
		if len(tc.want) == 0 && len(opsData(&ops)) != 0 {
			t.Errorf("%s: draws something", tc.name)
		}
	}
}

// Quads draw the same as the polygons with their corners.
func TestFillQuads(t *testing.T) {
	var quads, pieces op.Ops
	f := &frame{plot: image.Rect(0, 0, 200, 50)}
	fillQuads(&quads, f, [][4]dash.Pt{{{X: 1, Y: 2}, {X: 5, Y: 2}, {X: 5, Y: 4}, {X: 1, Y: 4}}, {{X: 7, Y: 2}, {X: 9, Y: 2}, {X: 9, Y: 4}, {X: 7, Y: 4}}}, 0, Dark.Up)
	fillPieces(&pieces, f, [][]f32.Point{{{X: 1, Y: 2}, {X: 5, Y: 2}, {X: 5, Y: 4}, {X: 1, Y: 4}}, {{X: 7, Y: 2}, {X: 9, Y: 2}, {X: 9, Y: 4}, {X: 7, Y: 4}}}, 0, solid(50, Dark.Up))
	if dump(&quads).sum != dump(&pieces).sum {
		t.Fatal("the paths differ")
	}
}

// Each of the grid's two images is made again only when its own length changes: the row image with the
// plot's width, the column image with its height.
func TestGridImagesFollowTheirOwnLength(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	gtx := testContext()
	layoutIn(c, &r, &ops, gtx)
	row, col := c.grid.row.img, c.grid.col.img
	gtx.Constraints = layout.Exact(image.Pt(1600, 900))
	layoutIn(c, &r, &ops, gtx)
	if c.grid.row.img != row || c.grid.col.img == col || c.grid.col.img.Size().Y != c.last.plot.Dy() {
		t.Fatalf("a lower plot: the row image is new %v, the column image is new %v and %d high in a plot %d high",
			c.grid.row.img != row, c.grid.col.img != col, c.grid.col.img.Size().Y, c.last.plot.Dy())
	}
	row, col = c.grid.row.img, c.grid.col.img
	gtx.Constraints = layout.Exact(image.Pt(1400, 900))
	layoutIn(c, &r, &ops, gtx)
	if c.grid.col.img != col || c.grid.row.img == row || c.grid.row.img.Size().X != c.last.plot.Dx() {
		t.Fatalf("a narrower plot: the column image is new %v, the row image is new %v and %d wide in a plot %d wide",
			c.grid.col.img != col, c.grid.row.img != row, c.grid.row.img.Size().X, c.last.plot.Dx())
	}
}

// The grid is drawn with the same ops in both drawings: its crossings too are a clip.Rect each, so that
// BatchPaths doesn't make a path whose stencil is as large as the plot for a few pixels.
func TestGridIsTheSameInBothDrawings(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	c.SetLogicalRange(500, 899) // whose lines meet at dots
	layoutFrame(c, &r, &ops)
	c.SetLogicalRange(500, 899)
	layoutFrame(c, &r, &ops)
	f := c.last
	var sums [2][sha256.Size]byte
	for i, batch := range []bool{false, true} {
		c.BatchPaths = batch
		var o op.Ops
		c.drawGrid(&o, &f)
		sums[i] = dump(&o).sum
	}
	crossings := 0
	for _, rs := range c.batch.gridCross {
		crossings += len(rs)
	}
	if crossings == 0 {
		t.Fatal("the grid has no crossings to draw")
	}
	if sums[0] != sums[1] {
		t.Fatal("the grid's ops differ with BatchPaths")
	}
}

// The grid's images are made again only when the plot's size, the line width or the colours change, not
// when the chart pans.
func TestGridImagesAreKeptWhilePanning(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	first := c.grid.row.img
	for range 5 {
		c.Pan(7)
		layoutFrame(c, &r, &ops)
	}
	if c.bodyBuilds < 6 || c.grid.row.img != first {
		t.Fatalf("after %d bodies the images are new: %v", c.bodyBuilds, c.grid.row.img != first)
	}
	c.Theme = Light
	layoutFrame(c, &r, &ops)
	if c.grid.row.img == first {
		t.Fatal("the light theme has the dark theme's images")
	}
	gtx := testContext()
	gtx.Constraints = layout.Exact(image.Pt(1200, 1000))
	before := c.grid.row.img
	layoutIn(c, &r, &ops, gtx)
	if c.grid.row.img == before || c.grid.row.img.Size().X != c.last.plot.Dx() {
		t.Fatalf("the row image is %d wide in a plot %d wide", c.grid.row.img.Size().X, c.last.plot.Dx())
	}
}
