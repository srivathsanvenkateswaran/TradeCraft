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
// The colours are tradingview.com's (measurements 48): Theme.SessionPre, #ff9800 at 8%, behind the bars before
// the open, and Theme.SessionPost, #2962ff at 8%, behind those after the close. It is drawn first of all,
// under the grid, from the top of a pane to its bottom in the price pane and in every indicator pane.

// SessionPart is where a bar is in its trading day.
type SessionPart uint8

const (
	InSession  SessionPart = iota // the regular session: no shade
	PreMarket                     // before the open
	PostMarket                    // after the close, or on a day without a session
)

// sessionShade is the marks and what the last body drew of them.
type sessionShade struct {
	out []SessionPart // by Data.Bars' index: where the bar is in its day
	ver uint64        // counted up when out changes, for preKey
	// drawn is the stretches the last body shaded, in device pixels from the plot's left edge and top, and
	// kinds which part each is.
	drawn []image.Rectangle
	kinds []SessionPart
}

// SetSessionShade marks the bars outside the regular session: out[i] is Data.Bars[i]'s part of its day, and a
// bar past out's end isn't marked. The marked bars get a shaded background on the chart types that show the
// symbol's own bars, one for each. nil, or nothing but InSession, shades nothing. The chart keeps a copy. The
// marks belong to the bars they were made for: call it again when the bars change. The same marks again draw
// nothing anew.
func (c *Chart) SetSessionShade(out []SessionPart) {
	s := &c.shade
	if !slices.ContainsFunc(out, func(p SessionPart) bool { return p != InSession }) {
		out = nil
	}
	if slices.Equal(s.out, out) {
		return
	}
	s.out = slices.Clone(out)
	s.ver++
}

// SessionShade is the marks SetSessionShade was last given, nil for none. It is for reading only.
func (c *Chart) SessionShade() []SessionPart { return c.shade.out }

// drawSessionShade fills the stretches of marked bars among those drawn in f, in a pane whose plot is f.plot
// and whose origin is the plot's. first is whether the pane is the price pane, whose stretches are kept for
// the tests. It must use nothing that preKey doesn't cover.
func (c *Chart) drawSessionShade(ops *op.Ops, f *frame, first bool) {
	s := &c.shade
	if first {
		s.drawn, s.kinds = s.drawn[:0], s.kinds[:0]
	}
	if len(s.out) == 0 || !c.disp.typ.perRawBar() || len(c.disp.bars) == 0 {
		return
	}
	half := f.view.Spacing / 2
	h := f.plot.Dy()
	hi := min(f.dhi, len(s.out)-1, len(c.disp.bars)-1)
	for i := max(f.dlo, 0); i <= hi; i++ {
		part := s.out[i]
		if part == InSession {
			continue
		}
		from := i
		for i < hi && s.out[i+1] == part {
			i++
		}
		r := image.Rect(f.px(f.view.X(float64(from))-half), 0, f.px(f.view.X(float64(i))+half), h)
		if first {
			s.drawn, s.kinds = append(s.drawn, r), append(s.kinds, part)
		}
		col := c.Theme.SessionPost
		if part == PreMarket {
			col = c.Theme.SessionPre
		}
		paint.FillShape(ops, col, clip.Rect(r).Op())
	}
}
