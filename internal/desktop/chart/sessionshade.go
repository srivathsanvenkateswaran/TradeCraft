package chart

import (
	"image"
	"slices"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// The shade behind the bars outside the regular session: the pre- and post-market bars of a chart loaded with
// TradingView's "Extended trading hours". The chart knows no exchange's hours, so its user says which bars
// they are (SetSessionShade).
//
// The colour is Theme.SessionShade, the tokens' Hover: no value was measured for it (the measurements file's
// "Not seen" list), so it is a proposal, the quietest fill the themes have that still shows on their
// backgrounds. It is drawn first of all, under the grid, from the top of a pane to its bottom in the price
// pane and in every indicator pane.

// sessionShade is the marks and what the last body drew of them.
type sessionShade struct {
	out []bool // by Data.Bars' index: the bar is outside the regular session
	ver uint64 // counted up when out changes, for preKey
	// drawn is the stretches the last body shaded, in device pixels from the plot's left edge and top.
	drawn []image.Rectangle
}

// SetSessionShade marks the bars outside the regular session: out[i] is true for Data.Bars[i], and a bar past
// out's end isn't marked. The marked bars get a shaded background on the chart types that show the symbol's
// own bars, one for each. nil, or no true at all, shades nothing. The chart keeps a copy. The marks belong to
// the bars they were made for: call it again when the bars change. The same marks again draw nothing anew.
func (c *Chart) SetSessionShade(out []bool) {
	s := &c.shade
	if !slices.Contains(out, true) {
		out = nil
	}
	if slices.Equal(s.out, out) {
		return
	}
	s.out = slices.Clone(out)
	s.ver++
}

// SessionShade is the marks SetSessionShade was last given, nil for none. It is for reading only.
func (c *Chart) SessionShade() []bool { return c.shade.out }

// drawSessionShade fills the stretches of marked bars among those drawn in f, in a pane whose plot is f.plot
// and whose origin is the plot's. first is whether the pane is the price pane, whose stretches are kept for
// the tests. It must use nothing that preKey doesn't cover.
func (c *Chart) drawSessionShade(ops *op.Ops, f *frame, first bool) {
	s := &c.shade
	if first {
		s.drawn = s.drawn[:0]
	}
	if len(s.out) == 0 || !c.disp.typ.perRawBar() || len(c.disp.bars) == 0 {
		return
	}
	half := f.view.Spacing / 2
	h := f.plot.Dy()
	hi := min(f.dhi, len(s.out)-1, len(c.disp.bars)-1)
	for i := max(f.dlo, 0); i <= hi; i++ {
		if !s.out[i] {
			continue
		}
		from := i
		for i < hi && s.out[i+1] {
			i++
		}
		r := image.Rect(f.px(f.view.X(float64(from))-half), 0, f.px(f.view.X(float64(i))+half), h)
		if first {
			s.drawn = append(s.drawn, r)
		}
		paint.FillShape(ops, c.Theme.SessionShade, clip.Rect(r).Op())
	}
}
