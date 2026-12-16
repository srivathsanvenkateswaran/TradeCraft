package chart

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/dash"
)

// TradeMark is a trade on a bar of the price pane: a strategy's entry or exit, or an execution of the account. A
// buy (Up) is an arrow up under its bar and a sell an arrow down over it, in the size the indicators' markers have
// at the bar spacing, with Label beyond the arrow. Marks of one owner with the same Pair, other than 0, are joined
// in the order of their times by a dotted line from each one's price to the next one's: an entry to its exit.
type TradeMark struct {
	Time  int64 // a bar's time; a mark between two bars goes on the earlier one
	Price float64
	Up    bool
	Label string
	Color color.NRGBA
	Pair  int // a line to its exit
}

// tradeState is the chart's trade marks by owner, and what the last body drew of them.
type tradeState struct {
	owners []string // in order, which is the order they are drawn in
	marks  map[string][]TradeMark
	ver    uint64 // goes up with every change; the body's key has it, as the marks are drawn with the series

	drawn  []drawnTrade // as the last body drew them, for tests
	lines  []drawnPair
	items  []markItem
	itemOf []int // the drawn trade of each of items
	order  []int
	placed []image.Rectangle  // the labels drawn so far, in the order of their middles
	side   map[[2]int]float64 // how far the marks on a bar's side reach already, by bar and side
	segs   []dash.Seg
}

// drawnTrade is a trade mark as the body drew it.
type drawnTrade struct {
	owner     string
	bar, size int
	up        bool
	y         float32 // the arrow's middle, device px
	label     string
	text      image.Rectangle // where the label was drawn, device px; empty when it wasn't
}

// drawnPair is a line between two marks of a pair as the body drew it.
type drawnPair struct {
	owner      string
	pair, dots int
	a, b       f32.Point
}

// SetTradeMarks replaces the trade marks of owner ("strategy:<name>", "executions") and leaves the other owners'.
// The owners' marks are drawn in the order of their names, a later one's over an earlier one's. The marks are drawn
// with the series, so a change draws the body again.
func (c *Chart) SetTradeMarks(owner string, marks []TradeMark) {
	s := &c.trades
	if len(marks) == 0 && s.marks[owner] == nil {
		return
	}
	if s.marks == nil {
		s.marks = map[string][]TradeMark{}
	}
	if have, ok := s.marks[owner]; ok && slices.Equal(have, marks) {
		return // the same marks: the body stays
	}
	s.ver++
	if len(marks) == 0 {
		delete(s.marks, owner)
		if i, ok := slices.BinarySearch(s.owners, owner); ok {
			s.owners = slices.Delete(s.owners, i, i+1)
		}
		return
	}
	s.marks[owner] = slices.Clone(marks)
	if i, ok := slices.BinarySearch(s.owners, owner); !ok {
		s.owners = slices.Insert(s.owners, i, owner)
	}
}

// TradeMarks is owner's trade marks as SetTradeMarks last got them, for reading only.
func (c *Chart) TradeMarks(owner string) []TradeMark { return c.trades.marks[owner] }

// barOf is the display bar that a mark at t is on: the last one that opened at or before t, or -1 before the first.
func (c *Chart) barOf(t int64) int {
	if c.data == nil {
		return -1
	}
	i, ok := slices.BinarySearch(c.disp.times, t+c.data.Shift)
	if !ok {
		i--
	}
	return i
}

// drawTradeMarks draws the trade marks on the bars drawn in f, and the lines of their pairs, after the series'
// markers (drawBody). Nothing after a replay's cut is drawn: no mark, and no line to one. It must use nothing that
// preKey doesn't cover.
func (c *Chart) drawTradeMarks(gtx layout.Context, f *frame) {
	s := &c.trades
	s.drawn, s.lines = s.drawn[:0], s.lines[:0]
	if len(s.owners) == 0 || len(c.disp.bars) == 0 {
		return
	}
	ops := gtx.Ops
	lw := f.lineWidth()
	size := markerHeight(f.view.Spacing)
	half := float64(size) / 2
	margin := float64(markerMargin(f.view.Spacing))
	textH := float64(fontSize)
	odd := float32(lw%2) / 2
	clear(s.side)
	s.placed = s.placed[:0]
	if s.side == nil {
		s.side = map[[2]int]float64{}
	}
	for _, owner := range s.owners {
		marks := s.marks[owner]
		// The lines first, under the arrows: each pair's marks in the order of their times.
		s.order = s.order[:0]
		for k := range marks {
			if marks[k].Pair != 0 && !c.afterCut(marks[k].Time) && c.barOf(marks[k].Time) >= 0 {
				s.order = append(s.order, k)
			}
		}
		slices.SortStableFunc(s.order, func(a, b int) int {
			return cmp.Or(cmp.Compare(marks[a].Pair, marks[b].Pair), cmp.Compare(marks[a].Time, marks[b].Time))
		})
		for n := 1; n < len(s.order); n++ {
			from, to := &marks[s.order[n-1]], &marks[s.order[n]]
			if from.Pair != to.Pair || !finite(from.Price) || !finite(to.Price) {
				continue
			}
			pt := func(m *TradeMark) f32.Point {
				x := float32(f.px(f.view.X(float64(c.barOf(m.Time))))) + odd
				return f32.Pt(x, float32(f.ps.Y(m.Price)*f.ratio))
			}
			a, b := pt(from), pt(to)
			s.lines = append(s.lines, drawnPair{owner: owner, pair: from.Pair, a: a, b: b, dots: c.dottedLine(ops, a, b, float64(lw), c.markColor(from.Color))})
		}

		// Then the arrows and their labels, stacked away from the bar as markers are.
		s.items, s.itemOf = s.items[:0], s.itemOf[:0]
		for k := range marks {
			m := &marks[k]
			bar := c.barOf(m.Time)
			if c.afterCut(m.Time) || bar < f.dlo || bar > f.dhi {
				continue
			}
			pos, sign := "belowBar", 1.0
			if !m.Up {
				pos, sign = "aboveBar", -1
			}
			price := c.markerPrice(bar, pos)
			if !finite(price) {
				continue
			}
			key := [2]int{bar, int(sign)}
			off := s.side[key]
			if off == 0 {
				off = margin
			}
			x := f.view.X(float64(bar))
			y := f.ps.Y(price) + sign*(half+off)
			it := markItem{x: float32(f.px(x)) + odd, y: float32(y * f.ratio), size: size, shape: "arrowUp", col: c.markColor(m.Color), text: m.Label, tx: x}
			if !m.Up {
				it.shape = "arrowDown"
			}
			off += float64(size) + margin
			if m.Label != "" {
				// As a marker's text: under an arrow below the bar a gap further, over one above it right on it.
				it.ty = y + sign*(half+textH*(0.5+markTextMargin))
				if m.Up {
					it.ty += margin
				}
				off += textH * (1 + 2*markTextMargin)
			}
			s.side[key] = off
			s.items = append(s.items, it)
			s.itemOf = append(s.itemOf, len(s.drawn))
			s.drawn = append(s.drawn, drawnTrade{owner: owner, bar: bar, size: size, up: m.Up, y: it.y, label: m.Label})
		}
		r := float32(f.ratio)
		for _, it := range s.items {
			var p clip.Path
			p.Begin(ops)
			addMarkerShape(&p, &it, r)
			paint.FillShape(ops, c.Theme.onBg(it.col), clip.Outline{Path: p.End()}.Op())
		}
		w := c.Theme.SmallWeight
		middle := c.metrics(gtx, "0", w).middle * axisFontPx(gtx)
		// The labels from left to right, each one that would cover one drawn already moved away from its bar
		// by a line at a time, at most labelSteps lines; one that has no room even then isn't drawn.
		step := int(math.Round(textH * (1 + 2*markTextMargin) * f.ratio))
		s.order = s.order[:0]
		for k := range s.items {
			if s.items[k].text != "" {
				s.order = append(s.order, k)
			}
		}
		slices.SortStableFunc(s.order, func(a, b int) int { return cmp.Compare(s.items[a].tx, s.items[b].tx) })
		widest := 0
		for _, k := range s.order {
			it := &s.items[k]
			rec := op.Record(ops)
			d := c.label(gtx, ops, it.text, fontSize, it.col, w)
			call := rec.Stop()
			x := int(math.Round(it.tx*f.ratio - float64(d.Size.X)/2))
			base := int(math.Round(it.ty*f.ratio + middle))
			r := image.Rectangle{Min: image.Pt(x, base-(d.Size.Y-d.Baseline))}
			r.Max = r.Min.Add(d.Size)
			away := image.Pt(0, step)
			if it.shape == "arrowDown" {
				away.Y = -step
			}
			free := false
			for range labelSteps + 1 {
				if free = !s.covers(r, widest); free {
					break
				}
				r = r.Add(away)
			}
			if !free {
				continue
			}
			drawAt(ops, call, r.Min)
			s.placed = append(s.placed, r)
			widest = max(widest, r.Dx())
			s.drawn[s.itemOf[k]].text = r
		}
	}
}

// labelSteps is how many lines further from its bar a trade mark's label may go to cover no other one.
const labelSteps = 3

// covers is whether r overlaps a label drawn already, none of which is wider than widest and none of which
// has its middle right of r's.
func (s *tradeState) covers(r image.Rectangle, widest int) bool {
	middle := func(r image.Rectangle) int { return (r.Min.X + r.Max.X) / 2 }
	for i := len(s.placed) - 1; i >= 0; i-- {
		p := s.placed[i]
		if middle(p)+widest+1 < middle(r) {
			return false // this one and those before it end left of r
		}
		if p.Overlaps(r) {
			return true
		}
	}
	return false
}

// markColor is a mark's colour, the chart's text colour for none, as a marker's is.
func (c *Chart) markColor(col color.NRGBA) color.NRGBA {
	if col == (color.NRGBA{}) {
		return c.Theme.Text
	}
	return col
}

// dottedLine draws a dotted line w device px wide from a to b, dots as long as the line is wide with gaps three
// times that, TradingView's dotted line (measurements 30.2), and returns how many dots it has.
func (c *Chart) dottedLine(ops *op.Ops, a, b f32.Point, w float64, col color.NRGBA) int {
	s := &c.trades
	s.segs, _ = dash.Split(s.segs[:0], dash.Pt{X: float64(a.X), Y: float64(a.Y)}, dash.Pt{X: float64(b.X), Y: float64(b.Y)}, dash.Dotted(w), 0)
	if len(s.segs) == 0 {
		return 0
	}
	var p clip.Path
	p.Begin(ops)
	for _, sg := range s.segs {
		q := dash.Quad(sg, w)
		var pts [4]f32.Point
		for k, pt := range q {
			pts[k] = f32.Pt(float32(pt.X), float32(pt.Y))
		}
		addPolygon(&p, pts[:])
	}
	paint.FillShape(ops, c.Theme.onBg(col), clip.Outline{Path: p.End()}.Op())
	return len(s.segs)
}
