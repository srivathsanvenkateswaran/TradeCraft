package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/theme"
)

// Lengths of a switch, in dp: TradingView's (tradingview-ui-measurements.md, 1.5).
const (
	switchWidth  unit.Dp = 38
	switchHeight unit.Dp = 20
	switchThumb  unit.Dp = 14
	switchInset  unit.Dp = 3 // from the track's edge to the thumb
)

// Switch is TradingView's toggle: a track of 38 × 20 dp with a thumb that is at its right while it is on.
// The caller keeps it between frames. A menu's row has one with MenuItem.Trailing.
//
// A click flips it, and so do Enter and Space when Tab has given it the focus, which it shows with a
// ring. TradingView's thumb takes a quarter of a second to move; this one is there at once.
type Switch struct {
	On       bool
	Label    string // its name for screen readers, which isn't drawn
	Disabled bool
	Tip      Tip

	area    Area
	changed bool
}

// update flips the switch for each click.
func (s *Switch) update(gtx layout.Context) {
	s.area.Disabled = s.Disabled
	for s.area.Clicked(gtx) {
		s.On, s.changed = !s.On, true
	}
}

// Changed is whether the switch was flipped since it was asked last. On is the new state. It may be asked
// with a context without events for a switch that is laid out with them, as a Button's Clicked.
func (s *Switch) Changed(gtx layout.Context) bool {
	s.update(gtx)
	changed := s.changed
	s.changed = false
	return changed
}

// Layout draws the switch, 38 × 20 dp.
func (s *Switch) Layout(gtx layout.Context, th *Theme) layout.Dimensions {
	// A click that is found here wasn't there for a Changed before this Layout: that of a caller who asks
	// with a context without events. It hears of it in the next frame.
	if was := s.On; gtx.Enabled() {
		if s.update(gtx); s.On != was {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	a := &s.area
	a.Label, a.Tip, a.Disabled, a.On = s.Label, s.Tip, s.Disabled, s.On
	size := drawSwitch(gtx, th, s.On, s.Disabled, th.Bg)
	return a.Layout(gtx, th, size, switchHeight/2)
}

// drawSwitch draws a switch at the origin and returns its size. under is what a disabled one's pale
// colours are over.
func drawSwitch(gtx layout.Context, th *Theme, on, disabled bool, under color.NRGBA) image.Point {
	size := image.Pt(gtx.Dp(switchWidth), gtx.Dp(switchHeight))
	track, thumb := th.SwitchOff, th.SwitchThumb
	if on {
		track = th.ToggleOnBg
	}
	if disabled { // (P): TradingView's wasn't seen
		track = theme.ForLinearBlend(theme.RGBA(track.R, track.G, track.B, disabledAlpha), under)
	}
	Fill(gtx, image.Rectangle{Max: size}, size.Y/2, track)
	side, inset := gtx.Dp(switchThumb), gtx.Dp(switchInset)
	at := image.Pt(inset, inset)
	if on {
		at.X = size.X - inset - side
	}
	Fill(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}, (side+1)/2, thumb)
	return size
}
