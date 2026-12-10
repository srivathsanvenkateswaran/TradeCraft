// Package layouts is what a window needs to know of chart layouts without drawing anything: TradingView's
// grids with the box of each chart, and the rules for reading and writing one layout of the saved state
// by its id. It imports no Gio, so the page and the desktop's tabs can share it.
package layouts

import (
	"math"
	"strconv"
)

// A grid is a tree: a node splits its box into rows or columns by weights, and a leaf is one chart.
type Node struct {
	Cols     bool   // the children side by side; else one above the other
	Children []Node // none for a chart
	Weights  []float64
}

// Grid is one of the grids of the Layout setup menu.
type Grid struct {
	ID      string // TradingView's id
	Count   int    // how many charts
	Picture string // the menu's icon; 6v, 8v, 9v and 10v share one, 7h, 8h, 9h, 10h and 12h one, 14c7 and 16c8 one
	Root    Node
}

// The three icons that several grids share, named after the first grid that has each: five rows, six
// columns, and six columns by two rows.
const (
	pictureRows = "6v"
	pictureCols = "7h"
	pictureWide = "14c7"
)

func chart() Node { return Node{} }

func charts(n int) []Node { return make([]Node, n) }

func split(cols bool, children []Node) Node {
	w := make([]float64, len(children))
	for i := range w {
		w[i] = 1
	}
	return Node{Cols: cols, Children: children, Weights: w}
}

func cols(children ...Node) Node { return split(true, children) }
func rows(children ...Node) Node { return split(false, children) }

// table is rows of as many charts each, top to bottom: table(2, 3) is two charts over three.
func table(perRow ...int) Node {
	out := make([]Node, len(perRow))
	for i, n := range perRow {
		out[i] = cols(charts(n)...)
	}
	return rows(out...)
}

// repeat is n rows of per charts.
func repeat(n, per int) Node {
	perRow := make([]int, n)
	for i := range perRow {
		perRow[i] = per
	}
	return table(perRow...)
}

// Grids is TradingView's 55 grids in its menu's order, with its ids: a row of the menu per chart count,
// 1 to 10, 12, 14 and 16. In an id, a-b is a row of a charts over a row of b, and -l and -r say which side
// the columns are on. A split that the menu's picture doesn't show is equal.
var Grids = []Grid{
	grid("s", chart()),

	grid("2h", cols(charts(2)...)),
	grid("2v", rows(charts(2)...)),

	grid("3h", cols(charts(3)...)),
	grid("3v", rows(charts(3)...)),
	grid("3s", cols(chart(), rows(charts(2)...))),
	grid("3r", cols(rows(charts(2)...), chart())),
	grid("2-1", rows(cols(charts(2)...), chart())),
	grid("1-2", rows(chart(), cols(charts(2)...))),

	grid("4", repeat(2, 2)),
	grid("4v", rows(charts(4)...)),
	grid("4h", cols(charts(4)...)),
	grid("4s", cols(chart(), rows(charts(3)...))),
	grid("4s-l", cols(rows(charts(3)...), chart())),
	grid("1-3", rows(chart(), cols(charts(3)...))),
	grid("3-1", rows(cols(charts(3)...), chart())),
	grid("2-2-l", cols(cols(charts(2)...), rows(charts(2)...))),
	grid("2-2-r", cols(rows(charts(2)...), cols(charts(2)...))),
	grid("2-2", rows(cols(charts(2)...), rows(charts(2)...))),

	grid("1-4", rows(chart(), cols(charts(4)...))),
	grid("5h", cols(charts(5)...)),
	grid("5v", rows(charts(5)...)),
	grid("5s", cols(chart(), rows(charts(4)...))),
	grid("5s-l", cols(rows(charts(4)...), chart())),
	grid("2-3", table(2, 3)),
	grid("3-2", table(3, 2)),
	grid("4-1", rows(cols(charts(4)...), chart())),
	grid("2-3-l", cols(cols(charts(2)...), rows(charts(3)...))),
	grid("2-3-r", cols(rows(charts(3)...), cols(charts(2)...))),

	grid("6", repeat(2, 3)),
	grid("6h", cols(charts(6)...)),
	pictured("6v", pictureRows, rows(charts(6)...)),
	grid("6c", repeat(3, 2)),
	grid("2-4", table(2, 4)),
	grid("4-2", table(4, 2)),

	grid("4-3", table(4, 3)),
	pictured("7h", pictureCols, cols(charts(7)...)),
	grid("7s", cols(chart(), rows(charts(6)...))),

	grid("8", repeat(2, 4)),
	grid("8c", repeat(4, 2)),
	pictured("8h", pictureCols, cols(charts(8)...)),
	pictured("8v", pictureRows, rows(charts(8)...)),

	grid("9s", repeat(3, 3)),
	grid("5-4", table(5, 4)),
	pictured("9h", pictureCols, cols(charts(9)...)),
	pictured("9v", pictureRows, rows(charts(9)...)),

	grid("10c5", repeat(2, 5)),
	pictured("10h", pictureCols, cols(charts(10)...)),
	pictured("10v", pictureRows, rows(charts(10)...)),

	grid("12c6", repeat(2, 6)),
	grid("12c4", repeat(4, 3)),
	pictured("12h", pictureCols, cols(charts(12)...)),

	pictured("14c7", pictureWide, repeat(2, 7)),

	pictured("16c8", pictureWide, repeat(2, 8)),
	grid("16c4", repeat(4, 4)),
}

func grid(id string, root Node) Grid { return pictured(id, id, root) }

func pictured(id, picture string, root Node) Grid {
	return Grid{ID: id, Count: root.count(), Picture: picture, Root: root}
}

func (n Node) count() int {
	if len(n.Children) == 0 {
		return 1
	}
	total := 0
	for _, c := range n.Children {
		total += c.count()
	}
	return total
}

// Of is the grid with id. An id it doesn't know is the first grid of its chart count when it starts with
// one ("5x" is 1-4, the first grid of five), else "s"; known is false then. The browser's ids come through
// state.GridOfBrowser first.
func Of(id string) (g Grid, known bool) {
	for _, g := range Grids {
		if g.ID == id {
			return g, true
		}
	}
	digits := 0
	for digits < len(id) && id[digits] >= '0' && id[digits] <= '9' {
		digits++
	}
	if n, err := strconv.Atoi(id[:digits]); err == nil {
		for _, g := range Grids {
			if g.Count == n {
				return g, false
			}
		}
	}
	return Grids[0], false
}

// Weights is the grid's weights, depth first: a node's, then those of each of its children in turn. splits
// are used instead where they fit: as many, each a number above zero.
func (g Grid) Weights(splits []float64) []float64 {
	var own []float64
	g.Root.walk(func(n Node) { own = append(own, n.Weights...) })
	if len(splits) != len(own) {
		return own
	}
	for _, w := range splits {
		if !(w > 0) || math.IsInf(w, 0) {
			return own
		}
	}
	return append([]float64{}, splits...)
}

// walk calls fn for every node that splits, depth first.
func (n Node) walk(fn func(Node)) {
	if len(n.Children) == 0 {
		return
	}
	fn(n)
	for _, c := range n.Children {
		c.walk(fn)
	}
}

// Rect is a box in whatever unit the caller lays out in.
type Rect struct{ X, Y, W, H float64 }

// Divider is the gap between two neighbours of one node, where a splitter is.
type Divider struct {
	Rect     Rect // the gap between two boxes, the splitter's place
	Cols     bool // a vertical gap between columns
	Node, At int  // which node's weights, counted depth first among the nodes that split, and which boundary
}

// A layout is the boxes of a grid in a box: each chart's, each divider's, and for each node that splits
// its own box and where its weights start.
type layout struct {
	rects    []Rect
	dividers []Divider
	nodes    []placed
}

type placed struct {
	node Node
	box  Rect
	at   int // of its first weight in Weights
}

func (g Grid) lay(box Rect, gap float64, splits []float64) layout {
	var l layout
	weights := g.Weights(splits)
	next := 0
	var place func(n Node, box Rect)
	place = func(n Node, box Rect) {
		if len(n.Children) == 0 {
			l.rects = append(l.rects, box)
			return
		}
		at, index := next, len(l.nodes)
		next += len(n.Children)
		l.nodes = append(l.nodes, placed{n, box, at})
		w := weights[at:next]
		sum := 0.0
		for _, x := range w {
			sum += x
		}
		size := box.H
		if n.Cols {
			size = box.W
		}
		free := max(0, size-gap*float64(len(w)-1))
		from := 0.0
		for i, c := range n.Children {
			extent := free * w[i] / sum
			child, between := box, box
			if n.Cols {
				child.X, child.W = box.X+from, extent
				between.X, between.W = child.X+extent, gap
			} else {
				child.Y, child.H = box.Y+from, extent
				between.Y, between.H = child.Y+extent, gap
			}
			if i < len(n.Children)-1 {
				l.dividers = append(l.dividers, Divider{Rect: between, Cols: n.Cols, Node: index, At: i})
			}
			place(c, child)
			from += extent + gap
		}
	}
	place(g.Root, box)
	return l
}

// Rects is each chart's box inside box, in chart order, with gap between neighbours.
func (g Grid) Rects(box Rect, gap float64, splits []float64) []Rect {
	return g.lay(box, gap, splits).rects
}

// Dividers is the gaps between neighbours, depth first: the places of the splitters.
func (g Grid) Dividers(box Rect, gap float64, splits []float64) []Divider {
	return g.lay(box, gap, splits).dividers
}

// Drag moves divider d by delta (in box units, to the right or down) and returns the new splits. The two
// neighbours of the divider trade the space, and no chart gets smaller than min: the divider stops where
// one would. A divider that the grid doesn't have changes nothing.
func (g Grid) Drag(box Rect, gap float64, splits []float64, d Divider, delta float64, min Rect) []float64 {
	weights := g.Weights(splits)
	l := g.lay(box, gap, splits)
	if d.Node < 0 || d.Node >= len(l.nodes) {
		return weights
	}
	p := l.nodes[d.Node]
	n := len(p.node.Children)
	if d.At < 0 || d.At >= n-1 {
		return weights
	}
	w := weights[p.at : p.at+n]
	sum := 0.0
	for _, x := range w {
		sum += x
	}
	size := p.box.H
	if p.node.Cols {
		size = p.box.W
	}
	free := size - gap*float64(n-1)
	if !(free > 0) {
		return weights
	}
	// What each of the two has, and the least it needs for its charts.
	next := p.at + n // where the weights of the node's first child start
	starts := make([]int, n)
	for i, c := range p.node.Children {
		starts[i] = next
		c.walk(func(x Node) { next += len(x.Weights) })
	}
	need := func(i int) float64 {
		at := starts[i]
		return least(p.node.Children[i], p.node.Cols, gap, min, weights, &at)
	}
	a, b := free*w[d.At]/sum, free*w[d.At+1]/sum
	lo, hi := -math.Max(0, a-need(d.At)), math.Max(0, b-need(d.At+1))
	delta = math.Max(lo, math.Min(hi, delta))
	weights[p.at+d.At] = (a + delta) / free * sum
	weights[p.at+d.At+1] = (b - delta) / free * sum
	return weights
}

// least is the smallest extent of n, across its columns when wide and down its rows else, at which none of
// its charts is smaller than min. at is where n's weights start, and is moved past those of n and its
// children.
func least(n Node, wide bool, gap float64, min Rect, weights []float64, at *int) float64 {
	if len(n.Children) == 0 {
		if wide {
			return min.W
		}
		return min.H
	}
	w := weights[*at : *at+len(n.Children)]
	*at += len(n.Children)
	sum := 0.0
	for _, x := range w {
		sum += x
	}
	most := 0.0
	for i, c := range n.Children {
		need := least(c, wide, gap, min, weights, at)
		if n.Cols == wide {
			need = need * sum / w[i] // the whole of n, for this child's share to be that
		}
		most = math.Max(most, need)
	}
	if n.Cols == wide {
		most += gap * float64(len(n.Children)-1)
	}
	return most
}
