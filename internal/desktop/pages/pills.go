package pages

import (
	"image"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// The pills' lengths in dp (measurements 32.6 and 32.11: 34 high, 16px/24px; their padding and the gap
// between two are proposals, P).
const (
	PillHeight = 34
	pillPad    = 12
	pillGap    = 8
)

// Pills is a row of pills, one of which is selected: the Calendars panel's tabs (radius 17), News Flow's
// filters and the financials page's switches (radius 8). The selected one is TradingView's inverted fill
// (#222222 with white, #f2f2f2 with black in the dark theme), the others the hover fill (32.6). Its owner
// keeps it between frames.
type Pills struct {
	Labels   []string
	Selected int
	Radius   unit.Dp // 0 is 8

	areas []kit.Area
}

// Changed is whether a click selected another pill since it was asked last.
func (p *Pills) Changed(gtx layout.Context) bool {
	changed := false
	for i := range p.areas {
		if p.areas[i].Clicked(gtx) && i < len(p.Labels) && i != p.Selected {
			p.Selected, changed = i, true
		}
	}
	return changed
}

// Layout draws the pills from the origin, as many as fit in the constraints' Max, and returns their size.
func (p *Pills) Layout(gtx layout.Context, th *kit.Theme) layout.Dimensions {
	for len(p.areas) < len(p.Labels) {
		p.areas = append(p.areas, kit.Area{})
	}
	dp := gtx.Dp
	radius := p.Radius
	if radius == 0 {
		radius = 8
	}
	h, x := dp(PillHeight), 0
	textH := th.Measure(gtx, "", kit.Large).Y
	for i, label := range p.Labels {
		a := &p.areas[i]
		a.Label, a.On = label, i == p.Selected
		w := th.Measure(gtx, label, kit.Large).X + 2*dp(pillPad)
		if x+w > gtx.Constraints.Max.X && i > 0 {
			break
		}
		box := image.Rect(x, 0, x+w, h)
		fill, col := th.Hover, th.Text
		switch {
		case a.On:
			fill, col = th.ToggleOnBg, th.ToggleOnText
		case a.Hovered():
			fill = th.Border
		}
		kit.Fill(gtx, box, dp(radius), fill)
		t := op.Offset(image.Pt(x+dp(pillPad), (h-textH)/2)).Push(gtx.Ops)
		th.Label(gtx, label, kit.Large, col)
		t.Pop()
		t = op.Offset(box.Min).Push(gtx.Ops)
		a.Layout(gtx, th, box.Size(), radius)
		t.Pop()
		x += w + dp(pillGap)
	}
	return layout.Dimensions{Size: image.Pt(max(0, x-dp(pillGap)), h)}
}

// Unlinked is m for a place that can't open Settings › Data, a page in a tab of its own: without the link to
// the key, and with where the key goes said after the reason, in our words.
func Unlinked(m market.Missing) market.Missing {
	if m.Provider != "" {
		m.Why += " " + KeyLink(m.Provider) + " › Data, on the chart."
		m.Provider = ""
	}
	return m
}

// WatchSymbols is the symbols of the watchlist the state shows, without its sections; none without a view.
func WatchSymbols(view func(fn func(*state.State))) []string {
	var out []string
	if view != nil {
		view(func(st *state.State) {
			list, _ := watch.Lists(st).Get(watch.Active(st))
			out = state.Symbols(list)
		})
	}
	return out
}

// Money is a large figure with its letter and two decimals, as the calendars and the statements write one:
// 124.30B, 2.94T, 56.10M, 12.30K, and a smaller one with two decimals. A fall has U+2212.
func Money(v float64) string {
	sign := ""
	if v < 0 {
		sign, v = "−", -v
	}
	unit := ""
	switch {
	case v >= 1e12:
		v, unit = v/1e12, "T"
	case v >= 1e9:
		v, unit = v/1e9, "B"
	case v >= 1e6:
		v, unit = v/1e6, "M"
	case v >= 1e3:
		v, unit = v/1e3, "K"
	}
	return sign + strconv.FormatFloat(v, 'f', 2, 64) + unit
}
