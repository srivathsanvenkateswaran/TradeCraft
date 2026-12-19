package shell

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
)

// What the order ticket and the account panel draw that the kit has no widget for (measurements 50.3): the
// ticket's small underlined tabs and the panel's pills with counts.

// The ticket's tabs: 14/18 labels, the chosen one underlined in the text's colour.
const (
	tkTabsHeight unit.Dp = 30
	tkTabsGap    unit.Dp = 16
	tkTabsLine   unit.Dp = 2
)

// tkTabs is a row of small underlined tabs, one of which is selected.
type tkTabs struct {
	Labels   []string
	Selected int

	areas   []*kit.Area
	changed bool
}

func (t *tkTabs) update(gtx layout.Context) {
	if !gtx.Enabled() {
		return
	}
	for i, a := range t.areas[:min(len(t.areas), len(t.Labels))] {
		for a.Clicked(gtx) {
			if i != t.Selected {
				t.Selected, t.changed = i, true
			}
		}
	}
}

// Changed is whether another tab was selected since it was asked last.
func (t *tkTabs) Changed(gtx layout.Context) bool {
	t.update(gtx)
	c := t.changed
	t.changed = false
	return c
}

// Layout draws the tabs over a line as wide as gtx.Constraints.Max.X.
func (t *tkTabs) Layout(gtx layout.Context, th *kit.Theme) layout.Dimensions {
	for len(t.areas) < len(t.Labels) {
		t.areas = append(t.areas, &kit.Area{})
	}
	if was := t.Selected; gtx.Enabled() {
		if t.update(gtx); t.Selected != was {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(tkTabsHeight))
	line := gtx.Dp(tkTabsLine)
	kit.Fill(gtx, image.Rect(0, size.Y-max(1, gtx.Dp(1)), size.X, size.Y), 0, th.Border)
	x := 0
	for i, label := range t.Labels {
		a := t.areas[i]
		a.Label, a.On = label, i == t.Selected
		ts := th.Measure(gtx, label, kit.Roomy)
		col := th.Muted
		if a.On || a.Hovered() {
			col = th.Text
		}
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		lt := op.Offset(image.Pt(0, (size.Y-line-ts.Y)/2)).Push(gtx.Ops)
		lg := gtx
		lg.Constraints = layout.Constraints{Max: ts}
		th.Label(lg, label, kit.Roomy, col)
		lt.Pop()
		if a.On {
			kit.Fill(gtx, image.Rect(0, size.Y-line, ts.X, size.Y), 0, th.Text)
		}
		a.Layout(gtx, th, image.Pt(ts.X, size.Y), 2)
		at.Pop()
		x += ts.X + gtx.Dp(tkTabsGap)
	}
	return layout.Dimensions{Size: size}
}

// The account panel's tabs: pills 28 high, the chosen one in the inverted fill, each with a count where
// it has one ("Positions 1").
const (
	tkPillHeight unit.Dp = 28
	tkPillPad    unit.Dp = 12
	tkPillGap    unit.Dp = 4
)

// tkPills is the account panel's row of pills.
type tkPills struct {
	Labels   []string
	Counts   []int // beside each label; a negative one isn't shown
	Selected int

	areas   []*kit.Area
	changed bool
}

func (t *tkPills) update(gtx layout.Context) {
	if !gtx.Enabled() {
		return
	}
	for i, a := range t.areas[:min(len(t.areas), len(t.Labels))] {
		for a.Clicked(gtx) {
			if i != t.Selected {
				t.Selected, t.changed = i, true
			}
		}
	}
}

// Changed is whether another pill was chosen since it was asked last.
func (t *tkPills) Changed(gtx layout.Context) bool {
	t.update(gtx)
	c := t.changed
	t.changed = false
	return c
}

// Layout draws the pills from the left; those that have no room in gtx.Constraints.Max.X are cut off.
func (t *tkPills) Layout(gtx layout.Context, th *kit.Theme) layout.Dimensions {
	for len(t.areas) < len(t.Labels) {
		t.areas = append(t.areas, &kit.Area{})
	}
	if was := t.Selected; gtx.Enabled() {
		if t.update(gtx); t.Selected != was {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	h, pad := gtx.Dp(tkPillHeight), gtx.Dp(tkPillPad)
	size := image.Pt(gtx.Constraints.Max.X, h)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	x := 0
	for i, label := range t.Labels {
		a := t.areas[i]
		a.Label, a.On = label, i == t.Selected
		count := ""
		if i < len(t.Counts) && t.Counts[i] >= 0 {
			count = strconv.Itoa(t.Counts[i])
		}
		ls := th.Measure(gtx, label, kit.Roomy)
		cs := image.Point{}
		if count != "" {
			cs = th.Measure(gtx, count, kit.Roomy)
			cs.X += gtx.Dp(6)
		}
		w := ls.X + cs.X + 2*pad
		box := image.Rect(0, 0, w, h)
		ink, dim := th.Text, th.Muted
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		switch {
		case a.On:
			kit.Fill(gtx, box, h/2, th.ToggleOnBg)
			ink, dim = th.ToggleOnText, th.ToggleOnText
		case a.Hovered():
			kit.Fill(gtx, box, h/2, th.Hover)
		}
		lt := op.Offset(image.Pt(pad, (h-ls.Y)/2)).Push(gtx.Ops)
		lg := gtx
		lg.Constraints = layout.Constraints{Max: ls}
		th.Label(lg, label, kit.Roomy, ink)
		lt.Pop()
		if count != "" {
			ct := op.Offset(image.Pt(pad+ls.X+gtx.Dp(6), (h-ls.Y)/2)).Push(gtx.Ops)
			lg.Constraints = layout.Constraints{Max: cs}
			th.Label(lg, count, kit.Roomy, dim)
			ct.Pop()
		}
		a.Layout(gtx, th, box.Size(), tkPillHeight/2)
		at.Pop()
		x += w + gtx.Dp(tkPillGap)
	}
	return layout.Dimensions{Size: size}
}

// tkFillIn fills r, clipped to the rounded rectangle bounds: one half of a block with round corners.
func tkFillIn(gtx layout.Context, bounds image.Rectangle, radius int, r image.Rectangle, col color.NRGBA) {
	cl := clip.UniformRRect(bounds, radius).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, col, clip.Rect(r).Op())
	cl.Pop()
}

// tkTint is col at a part of its strength over under: the pale fill of the ticket's chosen side.
func tkTint(col, under color.NRGBA, part float64) color.NRGBA {
	mix := func(a, b uint8) uint8 { return uint8(float64(a)*part + float64(b)*(1-part) + 0.5) }
	return color.NRGBA{R: mix(col.R, under.R), G: mix(col.G, under.G), B: mix(col.B, under.B), A: 255}
}

// tkText draws text at (x, y) in a style and a colour and returns its size.
func tkText(gtx layout.Context, th *kit.Theme, x, y int, text string, st kit.TextStyle, col color.NRGBA) image.Point {
	sz := th.Measure(gtx, text, st)
	at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: sz}
	th.Label(g, text, st, col)
	at.Pop()
	return sz
}

// tkTextRight draws text with its right end at x.
func tkTextRight(gtx layout.Context, th *kit.Theme, x, y int, text string, st kit.TextStyle, col color.NRGBA) image.Point {
	return tkText(gtx, th, x-th.Measure(gtx, text, st).X, y, text, st, col)
}

// tkSideways shows content that is wider than its room, moved sideways by the wheel (a trackpad's two
// fingers, or Shift and the wheel), as TradingView's account tables are when the panel is narrow.
type tkSideways struct {
	off, most int
}

// Hidden is how much of the content is out of view at the right, in px, as of the last Layout.
func (w *tkSideways) Hidden() int { return w.most - w.off }

// Layout draws content at least width px wide in gtx.Constraints.Max, moved by what the wheel asked.
func (w *tkSideways) Layout(gtx layout.Context, width int, content func(gtx layout.Context)) {
	size := gtx.Constraints.Max
	w.most = max(0, width-size.X)
	w.off = min(max(w.off, 0), w.most)
	if gtx.Enabled() {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: w, Kinds: pointer.Scroll,
				ScrollX: pointer.ScrollRange{Min: -w.off, Max: w.most - w.off}})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
				w.off = min(max(w.off+int(math.Round(float64(e.Scroll.X))), 0), w.most)
			}
		}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	if w.most > 0 {
		event.Op(gtx.Ops, w)
	}
	cg := gtx
	cg.Constraints = layout.Constraints{Max: image.Pt(max(width, size.X), size.Y)}
	defer op.Offset(image.Pt(-w.off, 0)).Push(gtx.Ops).Pop()
	content(cg)
}
