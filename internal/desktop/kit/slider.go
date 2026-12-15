package kit

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kept"
)

// The opacity slider of TradingView's colour popup (tradingview-ui-measurements.md, 30.3): a track 10 dp
// high with corners of 5, and a thumb of 12 with a line of 2 whose left edge is at the value's share of the
// track's width less the thumb's.
const (
	sliderHeight unit.Dp = 10
	sliderRadius unit.Dp = 5
	sliderThumb  unit.Dp = 12
	sliderLine   unit.Dp = 2 // the thumb's line
	sliderChecks unit.Dp = 4 // (P) the side of a square of the checker under the colour
	sliderEdge   unit.Dp = 4 // the radius of the line in the colour around the track
)

// The steps of the arrow keys, as a browser's range input of 0 to 100 has them: 1, and 10 with Shift (P).
const (
	sliderStep      = 0.01
	sliderShiftStep = 0.1
)

// Slider is a value from 0 to 1 on a track. The caller keeps it between frames. A press on the track puts
// the thumb under the pointer, as a browser's range input does, and a drag moves it; Left and Right step it
// while it has the keyboard, which a press gives it.
//
// With Color set it is the colour popup's opacity: a checker under a gradient from no colour to Color, with
// a line of Color around it. Without, the track is filled up to the thumb (P).
type Slider struct {
	Value float32
	Color *color.NRGBA
	Label string // its name for screen readers

	width    int // the track's width in px, as laid out last
	dragging bool
	changed  bool // since Changed was asked
	released bool // since Released was asked
	focused  bool
}

// Changed is whether the value changed since it was asked last: while the slider is dragged, and for a
// step by an arrow key.
func (s *Slider) Changed(gtx layout.Context) bool {
	s.update(gtx)
	c := s.changed
	s.changed = false
	return c
}

// Released is whether a change came to an end since it was asked last: the drag ended, or a key stepped
// the value.
func (s *Slider) Released(gtx layout.Context) bool {
	s.update(gtx)
	r := s.released
	s.released = false
	return r
}

// Dragging is whether the thumb is held.
func (s *Slider) Dragging() bool { return s.dragging }

// set puts the value at the share v, kept to 0 to 1, and notes a change.
func (s *Slider) set(v float32) {
	v = max(0, min(1, v))
	if v != s.Value {
		s.Value, s.changed = v, true
	}
}

// valueAt is the value for a pointer at x px on the track: the thumb's middle goes under the pointer.
func (s *Slider) valueAt(gtx layout.Context, x float32) float32 {
	thumb := float32(gtx.Dp(sliderThumb))
	span := float32(s.width) - thumb
	if span <= 0 {
		return 0
	}
	return (x - thumb/2) / span
}

func (s *Slider) update(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(
			pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel},
			key.FocusFilter{Target: s},
			key.Filter{Focus: s, Name: key.NameLeftArrow, Optional: key.ModShift},
			key.Filter{Focus: s, Name: key.NameRightArrow, Optional: key.ModShift},
		)
		if !ok {
			return
		}
		switch e := ev.(type) {
		case pointer.Event:
			switch e.Kind {
			case pointer.Press:
				s.dragging = true
				gtx.Execute(key.FocusCmd{Tag: s})
				s.set(s.valueAt(gtx, e.Position.X))
			case pointer.Drag:
				if s.dragging {
					s.set(s.valueAt(gtx, e.Position.X))
				}
			case pointer.Release, pointer.Cancel:
				if s.dragging {
					s.dragging, s.released = false, true
				}
			}
		case key.FocusEvent:
			s.focused = e.Focus
		case key.Event:
			if e.State != key.Press {
				continue
			}
			step := float32(sliderStep)
			if e.Modifiers.Contain(key.ModShift) {
				step = sliderShiftStep
			}
			if e.Name == key.NameLeftArrow {
				step = -step
			}
			was := s.Value
			s.set(s.Value + step)
			if s.Value != was {
				s.released = true
			}
		}
	}
}

// Layout draws the slider width dp wide and as high as its thumb, the track in the middle of that.
func (s *Slider) Layout(gtx layout.Context, th *Theme, width unit.Dp) layout.Dimensions {
	if was := s.Value; gtx.Enabled() {
		if s.update(gtx); s.Value != was {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	s.width = gtx.Dp(width)
	thumb := gtx.Dp(sliderThumb)
	size := image.Pt(s.width, thumb)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	semantic.EnabledOp(gtx.Enabled()).Add(gtx.Ops)
	if s.Label != "" {
		semantic.DescriptionOp(s.Label).Add(gtx.Ops)
	}
	if gtx.Enabled() {
		event.Op(gtx.Ops, s)
	}
	pointer.CursorPointer.Add(gtx.Ops)
	area.Pop()

	h := gtx.Dp(sliderHeight)
	track := image.Rect(0, (thumb-h)/2, s.width, (thumb-h)/2+h)
	radius := gtx.Dp(sliderRadius)
	left := int(s.Value*float32(s.width-thumb) + 0.5)
	if s.Color != nil {
		s.colourTrack(gtx, th, track, radius, *s.Color)
	} else {
		Fill(gtx, track, radius, th.TabTrack)
		Fill(gtx, image.Rect(track.Min.X, track.Min.Y, left+thumb/2, track.Max.Y), radius, th.ToggleOnBg)
	}

	// The thumb: the window's colour with a line of the text's, and a small shadow under it.
	t := image.Rect(left, 0, left+thumb, thumb)
	Fill(gtx, t.Add(image.Pt(0, gtx.Dp(1))), thumb/2, shadowOf(th))
	Fill(gtx, t, thumb/2, th.Strong)
	line := gtx.Dp(sliderLine)
	Fill(gtx, t.Inset(line), thumb/2-line, th.Bg)
	if s.focused {
		w := gtx.Dp(focusRing)
		ring(gtx.Ops, t.Inset(-w), thumb/2+w, t, thumb/2, th.Accent)
	}
	return layout.Dimensions{Size: size}
}

// shadowOf is the thumb's shadow, `0 1px 2px rgba(0, 0, 0, 0.5)`, as one fill a dp down.
func shadowOf(th *Theme) color.NRGBA {
	return color.NRGBA{A: uint8(0.5*th.ShadowAlpha*255 + 0.5)}
}

// colourTrack draws the opacity's track: the checker, the gradient over it and the line around it.
func (s *Slider) colourTrack(gtx layout.Context, th *Theme, r image.Rectangle, radius int, c color.NRGBA) {
	cl := kept.RRect(clip.UniformRRect(r, radius)).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, th.Bg, clip.Rect(r).Op())
	side := max(1, gtx.Dp(sliderChecks))
	checker := th.Border
	for y := r.Min.Y; y < r.Max.Y; y += side {
		for x := r.Min.X + ((y-r.Min.Y)/side%2)*side; x < r.Max.X; x += 2 * side {
			paint.FillShape(gtx.Ops, checker, clip.Rect(image.Rect(x, y, min(x+side, r.Max.X), min(y+side, r.Max.Y))).Op())
		}
	}
	clear := c
	clear.A = 0
	opaque := c
	opaque.A = 255
	paint.LinearGradientOp{
		Stop1: f32.Pt(float32(r.Min.X), 0), Color1: clear,
		Stop2: f32.Pt(float32(r.Max.X), 0), Color2: opaque,
	}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	cl.Pop()
	Border(gtx, r, gtx.Dp(sliderEdge), opaque)
}
