package layouts

import (
	"math"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// The menu's rows, as the measurements file has them (section 31.2).
var menu = map[int]string{
	1:  "s",
	2:  "2h 2v",
	3:  "3h 3v 3s 3r 2-1 1-2",
	4:  "4 4v 4h 4s 4s-l 1-3 3-1 2-2-l 2-2-r 2-2",
	5:  "1-4 5h 5v 5s 5s-l 2-3 3-2 4-1 2-3-l 2-3-r",
	6:  "6 6h 6v 6c 2-4 4-2",
	7:  "4-3 7h 7s",
	8:  "8 8c 8h 8v",
	9:  "9s 5-4 9h 9v",
	10: "10c5 10h 10v",
	12: "12c6 12c4 12h",
	14: "14c7",
	16: "16c8 16c4",
}

func TestTheCatalogueIsTradingViews(t *testing.T) {
	if len(Grids) != 55 {
		t.Fatalf("%d grids; want TradingView's 55", len(Grids))
	}
	var want []string
	for _, count := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 14, 16} {
		for _, id := range strings.Fields(menu[count]) {
			want = append(want, id)
			if g, known := Of(id); !known || g.ID != id || g.Count != count {
				t.Errorf("%s is %s with %d charts, known %v; want %d charts", id, g.ID, g.Count, known, count)
			}
		}
	}
	var got []string
	for _, g := range Grids {
		got = append(got, g.ID)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the grids are\n%q; want the menu's order\n%q", got, want)
	}
	for _, missing := range []int{11, 13, 15} {
		for _, g := range Grids {
			if g.Count == missing {
				t.Errorf("%s has %d charts, a row the menu doesn't have", g.ID, missing)
			}
		}
	}
}

func TestFortySevenPictures(t *testing.T) {
	by := map[string][]string{}
	for _, g := range Grids {
		by[g.Picture] = append(by[g.Picture], g.ID)
	}
	if len(by) != 47 {
		t.Errorf("%d pictures; want 47", len(by))
	}
	var groups []string
	for _, ids := range by {
		if len(ids) > 1 {
			groups = append(groups, strings.Join(ids, " "))
		}
	}
	slices.Sort(groups)
	if want := []string{"14c7 16c8", "6v 8v 9v 10v", "7h 8h 9h 10h 12h"}; !slices.Equal(groups, want) {
		t.Errorf("the grids that share a picture are %q; want %q", groups, want)
	}
}

func TestEveryGridHasItsCount(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range Grids {
		if seen[g.ID] {
			t.Errorf("%s is there twice", g.ID)
		}
		seen[g.ID] = true
		rects := g.Rects(Rect{W: 1600, H: 900}, 4, nil)
		if len(rects) != g.Count || g.Count != g.Root.count() {
			t.Errorf("%s: %d charts, %d boxes", g.ID, g.Count, len(rects))
		}
		nodes := 0
		g.Root.walk(func(n Node) {
			nodes++
			if len(n.Weights) != len(n.Children) || len(n.Children) < 2 {
				t.Errorf("%s: a node with %d children and %d weights", g.ID, len(n.Children), len(n.Weights))
			}
		})
		if got := len(g.Dividers(Rect{W: 1600, H: 900}, 4, nil)); got != len(g.Weights(nil))-nodes {
			t.Errorf("%s: %d dividers for %d weights in %d nodes", g.ID, got, len(g.Weights(nil)), nodes)
		}
	}
}

// What a few ids mean, in boxes at 1200 × 600.
func TestWhatTheIdsMean(t *testing.T) {
	box := Rect{W: 1200, H: 600}
	for id, want := range map[string][]Rect{
		"2h":    {{0, 0, 600, 600}, {600, 0, 600, 600}},                                                                                     // two columns
		"2v":    {{0, 0, 1200, 300}, {0, 300, 1200, 300}},                                                                                   // two rows
		"3r":    {{0, 0, 600, 300}, {0, 300, 600, 300}, {600, 0, 600, 600}},                                                                 // two rows left, a column right
		"2-1":   {{0, 0, 600, 300}, {600, 0, 600, 300}, {0, 300, 1200, 300}},                                                                // two on top, one below
		"1-3":   {{0, 0, 1200, 300}, {0, 300, 400, 300}, {400, 300, 400, 300}, {800, 300, 400, 300}},                                        // one over three
		"2-2-l": {{0, 0, 300, 600}, {300, 0, 300, 600}, {600, 0, 600, 300}, {600, 300, 600, 300}},                                           // two columns left, two rows right
		"2-2-r": {{0, 0, 600, 300}, {0, 300, 600, 300}, {600, 0, 300, 600}, {900, 0, 300, 600}},                                             // its mirror
		"2-2":   {{0, 0, 600, 300}, {600, 0, 600, 300}, {0, 300, 1200, 150}, {0, 450, 1200, 150}},                                           // two in the top half, two rows under them
		"6c":    {{0, 0, 600, 200}, {600, 0, 600, 200}, {0, 200, 600, 200}, {600, 200, 600, 200}, {0, 400, 600, 200}, {600, 400, 600, 200}}, // two columns by three rows
		"4s-l":  {{0, 0, 600, 200}, {0, 200, 600, 200}, {0, 400, 600, 200}, {600, 0, 600, 600}},                                             // three rows left, a column right
		"3-2":   {{0, 0, 400, 300}, {400, 0, 400, 300}, {800, 0, 400, 300}, {0, 300, 600, 300}, {600, 300, 600, 300}},
	} {
		g, _ := Of(id)
		if got := g.Rects(box, 0, nil); !sameRects(got, want) {
			t.Errorf("%s is %v; want %v", id, got, want)
		}
	}
	for id, want := range map[string][2]int{"12c4": {3, 4}, "12c6": {6, 2}, "10c5": {5, 2}, "9s": {3, 3}, "16c8": {8, 2}, "14c7": {7, 2}, "8c": {2, 4}, "6": {3, 2}} {
		g, _ := Of(id)
		rects := g.Rects(box, 0, nil)
		xs, ys := map[float64]bool{}, map[float64]bool{}
		for _, r := range rects {
			xs[math.Round(r.X)], ys[math.Round(r.Y)] = true, true
		}
		if len(xs) != want[0] || len(ys) != want[1] {
			t.Errorf("%s has %d columns and %d rows; want %d by %d", id, len(xs), len(ys), want[0], want[1])
		}
	}
}

func sameRects(a, b []Rect) bool {
	return slices.EqualFunc(a, b, func(x, y Rect) bool {
		return math.Abs(x.X-y.X) < 1e-9 && math.Abs(x.Y-y.Y) < 1e-9 && math.Abs(x.W-y.W) < 1e-9 && math.Abs(x.H-y.H) < 1e-9
	})
}

// cssGrid is the boxes of web/js/app.js's setLayout: a CSS grid with these column and row tracks, in fr,
// filled row by row, the first chart spanning two rows when span is set.
func cssGrid(w, h float64, cols, rows []float64, count int, span bool) []Rect {
	tracks := func(size float64, fr []float64) (at, each []float64) {
		sum := 0.0
		for _, f := range fr {
			sum += f
		}
		from := 0.0
		for _, f := range fr {
			at, each = append(at, from), append(each, size*f/sum)
			from += size * f / sum
		}
		return at, each
	}
	xs, ws := tracks(w, cols)
	ys, hs := tracks(h, rows)
	taken := map[[2]int]bool{}
	var out []Rect
	for i := 0; i < count; i++ {
		for r := range rows {
			placed := false
			for c := range cols {
				if taken[[2]int{r, c}] {
					continue
				}
				taken[[2]int{r, c}] = true
				box := Rect{xs[c], ys[r], ws[c], hs[r]}
				if span && i == 0 {
					taken[[2]int{r + 1, c}] = true
					box.H += hs[r+1]
				}
				out = append(out, box)
				placed = true
				break
			}
			if placed {
				break
			}
		}
	}
	return out
}

func TestTheBrowsersEightReadAsTheirGrids(t *testing.T) {
	fr := func(n int) []float64 { return slices.Repeat([]float64{1}, n) }
	for _, b := range []struct {
		id         string
		cols, rows []float64
		count      int
	}{
		{"1", fr(1), fr(1), 1},
		{"2v", fr(2), fr(1), 2}, // the browser's 2v is two columns
		{"2h", fr(1), fr(2), 2},
		{"3", []float64{2, 1}, fr(2), 3},
		{"4", fr(2), fr(2), 4},
		{"6", fr(3), fr(2), 6},
		{"8", fr(4), fr(2), 8},
		{"16", fr(4), fr(4), 16},
	} {
		id, splits := state.GridOfBrowser(b.id)
		g, known := Of(id)
		if !known || g.Count != b.count {
			t.Errorf("the browser's %s is %s with %d charts, known %v", b.id, g.ID, g.Count, known)
			continue
		}
		got := g.Rects(Rect{W: 1000, H: 600}, 0, splits)
		if want := cssGrid(1000, 600, b.cols, b.rows, b.count, b.id == "3"); !sameRects(got, want) {
			t.Errorf("the browser's %s, as %s, is\n%v; the browser draws\n%v", b.id, id, got, want)
		}
	}
}

func TestOfAnUnknownId(t *testing.T) {
	for id, want := range map[string]string{"5x": "1-4", "zz": "s", "": "s", "12x": "12c6", "7": "4-3", "16": "16c8", "11": "s", "99": "s", "x5": "s", "2": "2h"} {
		if g, known := Of(id); g.ID != want || known {
			t.Errorf("Of(%q) is %s, known %v; want %s, not known", id, g.ID, known, want)
		}
	}
}

func TestRectsTileTheBoxWithGaps(t *testing.T) {
	box, gap := Rect{X: 10, Y: 20, W: 1283, H: 757}, 4.0
	for _, g := range Grids {
		for _, splits := range [][]float64{nil, uneven(len(g.Weights(nil)))} {
			rects := g.Rects(box, gap, splits)
			area := 0.0
			for i, r := range rects {
				if r.W <= 0 || r.H <= 0 || r.X < box.X-1e-6 || r.Y < box.Y-1e-6 || r.X+r.W > box.X+box.W+1e-6 || r.Y+r.H > box.Y+box.H+1e-6 {
					t.Errorf("%s: chart %d is %v, not inside %v", g.ID, i, r, box)
				}
				area += r.W * r.H
				for j, o := range rects[:i] {
					// Apart by the gap or more on one axis.
					dx := math.Max(r.X-(o.X+o.W), o.X-(r.X+r.W))
					dy := math.Max(r.Y-(o.Y+o.H), o.Y-(r.Y+r.H))
					if dx < gap-1e-6 && dy < gap-1e-6 {
						t.Errorf("%s: charts %d and %d are closer than the gap: %v %v", g.ID, j, i, o, r)
					}
				}
			}
			// With the dividers the charts fill the box, but for the crossings of gaps.
			for _, d := range g.Dividers(box, gap, splits) {
				area += d.Rect.W * d.Rect.H
			}
			if area > box.W*box.H+1e-6 || area < box.W*box.H*0.97 {
				t.Errorf("%s: the charts and gaps cover %v of %v", g.ID, area, box.W*box.H)
			}
		}
	}
}

// uneven is n weights that differ.
func uneven(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = 1 + float64(i%3)/2
	}
	return out
}

func TestDividersAreTheGaps(t *testing.T) {
	g, _ := Of("3s")
	box := Rect{W: 1004, H: 604}
	got := g.Dividers(box, 4, nil)
	want := []Divider{
		{Rect: Rect{500, 0, 4, 604}, Cols: true, Node: 0, At: 0},
		{Rect: Rect{504, 300, 500, 4}, Cols: false, Node: 1, At: 0},
	}
	if !slices.Equal(got, want) {
		t.Errorf("the dividers of 3s are %+v; want %+v", got, want)
	}
	// Every divider lies between two charts that touch it, on its axis.
	for _, g := range Grids {
		rects := g.Rects(box, 4, nil)
		for _, d := range g.Dividers(box, 4, nil) {
			before, after := false, false
			for _, r := range rects {
				if d.Cols {
					before = before || math.Abs(r.X+r.W-d.Rect.X) < 1e-6
					after = after || math.Abs(r.X-(d.Rect.X+d.Rect.W)) < 1e-6
				} else {
					before = before || math.Abs(r.Y+r.H-d.Rect.Y) < 1e-6
					after = after || math.Abs(r.Y-(d.Rect.Y+d.Rect.H)) < 1e-6
				}
			}
			if !before || !after || (d.Cols && d.Rect.W != 4) || (!d.Cols && d.Rect.H != 4) {
				t.Errorf("%s: the divider %+v has no chart on both sides", g.ID, d)
			}
		}
	}
}

func TestSplitsThatDontFitAreIgnored(t *testing.T) {
	g, _ := Of("3s")
	if got := g.Weights(nil); !slices.Equal(got, []float64{1, 1, 1, 1}) {
		t.Errorf("the weights of 3s are %v", got)
	}
	if got := g.Weights([]float64{2, 1, 1, 3}); !slices.Equal(got, []float64{2, 1, 1, 3}) {
		t.Errorf("splits that fit give %v", got)
	}
	for _, bad := range [][]float64{{2, 1}, {2, 1, 1, 1, 1}, {2, 0, 1, 1}, {2, -1, 1, 1}, {2, math.NaN(), 1, 1}, {2, math.Inf(1), 1, 1}, {}} {
		if got := g.Weights(bad); !slices.Equal(got, []float64{1, 1, 1, 1}) {
			t.Errorf("the splits %v give %v", bad, got)
		}
		if got, want := g.Rects(Rect{W: 900, H: 600}, 0, bad), g.Rects(Rect{W: 900, H: 600}, 0, nil); !sameRects(got, want) {
			t.Errorf("the splits %v give %v", bad, got)
		}
	}
	// The caller's splits aren't the grid's to change.
	mine := []float64{2, 1, 1, 3}
	g.Weights(mine)[0] = 9
	if mine[0] != 2 {
		t.Error("Weights gave the caller's splits away")
	}
	// The weights are in proportion: the browser's 3 is its columns 2 : 1.
	if got := g.Rects(Rect{W: 900, H: 600}, 0, []float64{2, 1, 1, 1}); got[0].W != 600 || got[1].W != 300 || got[2].H != 300 {
		t.Errorf("3s with the columns 2 : 1 is %v", got)
	}
}

func TestDragKeepsTheMinimum(t *testing.T) {
	g, _ := Of("3s")
	box, gap, least := Rect{W: 1004, H: 604}, 4.0, Rect{W: 120, H: 80}
	ds := g.Dividers(box, gap, nil)
	// A small move trades the space between the two neighbours.
	splits := g.Drag(box, gap, nil, ds[0], 100, least)
	if got := g.Rects(box, gap, splits); got[0].W != 600 || got[1].W != 400 || got[1].X != 604 || got[2].H != 300 {
		t.Errorf("after 100 to the right: %v", got)
	}
	// A move too far stops where a chart would get smaller than the least.
	splits = g.Drag(box, gap, splits, g.Dividers(box, gap, splits)[0], 5000, least)
	if got := g.Rects(box, gap, splits); math.Abs(got[1].W-120) > 1e-6 || math.Abs(got[0].W-880) > 1e-6 {
		t.Errorf("after a move too far to the right: %v", got)
	}
	splits = g.Drag(box, gap, splits, g.Dividers(box, gap, splits)[0], -5000, least)
	if got := g.Rects(box, gap, splits); math.Abs(got[0].W-120) > 1e-6 {
		t.Errorf("after a move too far to the left: %v", got)
	}
	// The rows of the right column, and what the columns' move left them.
	splits = g.Drag(box, gap, splits, g.Dividers(box, gap, splits)[1], -1000, least)
	got := g.Rects(box, gap, splits)
	if math.Abs(got[1].H-80) > 1e-6 || math.Abs(got[2].H-520) > 1e-6 || math.Abs(got[0].W-120) > 1e-6 {
		t.Errorf("after the rows' divider went up too far: %v", got)
	}
	// A column that holds uneven rows needs room for its smallest one.
	g, _ = Of("2-3")
	box = Rect{W: 1000, H: 600}
	splits = g.Drag(box, 0, nil, g.Dividers(box, 0, nil)[2], -300, Rect{W: 100, H: 50}) // the bottom row's first divider
	rects := g.Rects(box, 0, splits)
	if math.Abs(rects[2].W-100) > 1e-6 {
		t.Errorf("the bottom row is %v", rects[2:])
	}
	splits = g.Drag(box, 0, splits, g.Dividers(box, 0, splits)[0], 1000, Rect{W: 100, H: 50}) // the rows' divider, down
	rects = g.Rects(box, 0, splits)
	if math.Abs(rects[2].H-50) > 1e-6 || math.Abs(rects[0].H-550) > 1e-6 {
		t.Errorf("after the rows' divider went down too far: %v", rects)
	}
	// In every grid, whichever divider goes however far, no chart is smaller than the least that fits.
	box = Rect{W: 1920, H: 1080}
	least = Rect{W: 100, H: 60}
	for _, g := range Grids {
		var splits []float64
		for i := range g.Dividers(box, gap, nil) {
			for _, delta := range []float64{-4000, 4000, -37.5} {
				splits = g.Drag(box, gap, splits, g.Dividers(box, gap, splits)[i], delta, least)
				for _, r := range g.Rects(box, gap, splits) {
					if r.W < least.W-1e-6 || r.H < least.H-1e-6 || math.IsNaN(r.W) || math.IsNaN(r.H) {
						t.Fatalf("%s: after divider %d went %v a chart is %v", g.ID, i, delta, r)
					}
				}
			}
		}
	}
	// A divider that isn't the grid's changes nothing.
	g, _ = Of("2h")
	if got := g.Drag(box, gap, nil, Divider{Node: 3, At: 0}, 50, least); !slices.Equal(got, []float64{1, 1}) {
		t.Errorf("a divider of another grid gave %v", got)
	}
	if got := g.Drag(box, gap, nil, Divider{Node: 0, At: 1}, 50, least); !slices.Equal(got, []float64{1, 1}) {
		t.Errorf("a boundary the node doesn't have gave %v", got)
	}
}
