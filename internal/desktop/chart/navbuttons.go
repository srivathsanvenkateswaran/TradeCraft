package chart

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/theme"
)

// The navigation buttons at the foot of the chart (measurements 30.8, tradingview.com's controlBar): Zoom out,
// Zoom in, Scroll to the left, Scroll to the right and Reset chart view in a row while the pointer is near it,
// and Scroll to the most recent bar at the right while the last bar is off the screen. They fade in and out,
// take the pointer from the drawings and the pan, and are no undo entries. What 30.8 didn't read stays (P): the
// dark theme's fill under the pointer, a pressed fill (none), and the row's place in a pane of another width than
// 794, which keeps the first four buttons centred on the pane.

// navButton is one of the buttons.
type navButton int

const (
	navZoomOut navButton = iota
	navZoomIn
	navLeft
	navRight
	navReset
	navLatest
	navCount
)

// The buttons' names, as TradingView's tooltips have them.
var navNames = [navCount]string{"Zoom out", "Zoom in", "Scroll to the left", "Scroll to the right", "Reset chart view", "Scroll to the most recent bar"}

// navIcons are the buttons' drawings: ours, 18 dp.
var navIcons = [navCount]*icons.Icon{icons.Minus, icons.Plus, icons.ChevronLeft, icons.ChevronRight, icons.Reset, icons.ScrollLatest}

// The row's lengths in dp (30.8): the buttons from the row's left edge, the row's bottom above the pane's, the
// zones in which the row and the last-bar button show, and the fades.
const (
	navSize      = 24.0
	navRadius    = 4.0
	navIconSize  = 18.0
	navRowWidth  = 184.0
	navRowPad    = 8.0  // from the row's edge to its first and last button
	navBottom    = 32.0 // from the row's bottom to the pane's
	navLatestIn  = 20.0 // from the last-bar button to the pane's right edge
	navZoneSide  = 100.0
	navZoneAbove = 75.0
	// navZoom is the bar spacing's factor a click on Zoom in: 6 became 7.346 and then 8.993 (30.8), which
	// 1.22427 gives to the third decimal both times; "× 1.224" rounds it.
	navZoom = 1.22427
)

// navLefts is each button of the row's left edge from the row's first button's, in dp: pairs 8 dp apart, 16
// between pairs.
var navLefts = [navReset + 1]float64{0, 32, 72, 104, 144}

// The fades (30.8): the row's opacity over 0.3 s, the last-bar button's over 0.4 s.
const (
	navRowFade    = 300 * time.Millisecond
	navLatestFade = 400 * time.Millisecond
	navFrame      = time.Second / 60 // a fading frame's step
)

// navFade is an opacity that goes to 0 or 1 at a steady pace.
type navFade struct {
	on   bool      // where it goes
	from float64   // where it was when it turned
	at   time.Time // when it turned
}

// value is the opacity at now for a fade that takes d from 0 to 1.
func (f *navFade) value(now time.Time, d time.Duration) float64 {
	k := float64(now.Sub(f.at)) / float64(d)
	if f.on {
		return min(1, f.from+k)
	}
	return max(0, f.from-k)
}

// set turns the fade towards on at now, from where it is.
func (f *navFade) set(on bool, now time.Time, d time.Duration) {
	if f.on != on {
		f.from, f.on, f.at = f.value(now, d), on, now
	}
}

// navState is the buttons as they were last drawn and what the pointer does on them.
type navState struct {
	row        image.Rectangle           // in the chart's local device pixels
	rects      [navCount]image.Rectangle // each button's
	rowFade    navFade                   //
	lastFade   navFade                   //
	rowAlpha   float64                   // the row's opacity in the last frame
	lastAlpha  float64                   // the last-bar button's
	resetShown bool                      // the view isn't the default one: Reset is drawn
	hot        navButton                 // under the pointer, or navCount
	pressed    navButton                 // pressed, or navCount
	tag        byte                      // its address is the buttons' input tag
	// What the last frame drew, for tests.
	radius, icon int
	fill         color.NRGBA
}

// placeNav lays the buttons out for f and moves their fades as the pointer says, asking for a frame while one
// fades. The row shows while the pointer is in its zone and the last-bar button while it is in its own and the
// last bar is off the screen.
func (c *Chart) placeNav(gtx layout.Context, f *frame) {
	n := &c.nav
	n.hot = navCount
	if !c.NavButtons {
		n.rowAlpha, n.lastAlpha = 0, 0
		return
	}
	px := f.px
	bottom := f.bottom()
	top := bottom - px(navBottom) - px(navSize)
	// The first four are centred on the pane: from Zoom out's left edge to Scroll to the right's right edge.
	first := f.plot.Dx()/2 - px((navLefts[navRight]+navSize)/2)
	size := px(navSize)
	for b := navZoomOut; b <= navReset; b++ {
		x := first + px(navLefts[b])
		n.rects[b] = image.Rect(x, top, x+size, top+size)
	}
	n.row = image.Rect(first-px(navRowPad), top, first-px(navRowPad)+px(navRowWidth), top+size)
	right := f.plot.Dx() - px(navLatestIn)
	n.rects[navLatest] = image.Rect(right-size, top, right, top+size)

	now := gtx.Now
	at := image.Pt(int(c.hover.X), int(c.hover.Y))
	inRow := c.hovering && at.In(image.Rect(n.row.Min.X-px(navZoneSide), n.row.Min.Y-px(navZoneAbove), n.row.Max.X+px(navZoneSide), f.size.Y))
	lb := n.rects[navLatest]
	inLatest := c.hovering && at.In(image.Rect(lb.Min.X-px(navZoneSide), lb.Min.Y-px(navZoneAbove), f.size.X, f.size.Y))
	n.rowFade.set(inRow, now, navRowFade)
	n.lastFade.set(inLatest && f.hi < f.last, now, navLatestFade)
	n.rowAlpha, n.lastAlpha = n.rowFade.value(now, navRowFade), n.lastFade.value(now, navLatestFade)
	if fading := func(fd *navFade, a float64) bool { return fd.on && a < 1 || !fd.on && a > 0 }; fading(&n.rowFade, n.rowAlpha) || fading(&n.lastFade, n.lastAlpha) {
		c.askFrame(gtx, now.Add(navFrame))
	}
	v := c.view
	n.resetShown = v.Spacing != scale.DefaultSpacing || v.RightOffset != scale.DefaultRightOffset || !c.auto
	if b, ok := c.navAt(c.hover); ok && c.hovering {
		n.hot = b
	}
}

// navShown is whether button b can be clicked: its row or it is drawn at all.
func (c *Chart) navShown(b navButton) bool {
	n := &c.nav
	switch {
	case !c.NavButtons:
		return false
	case b == navLatest:
		return n.lastAlpha > 0
	case b == navReset:
		return n.rowAlpha > 0 && n.resetShown
	}
	return n.rowAlpha > 0
}

// navAt is the button at pos, in the chart's local device pixels, that can be clicked there.
func (c *Chart) navAt(pos f32.Point) (navButton, bool) {
	p := image.Pt(int(pos.X), int(pos.Y))
	for b := navZoomOut; b < navCount; b++ {
		if c.navShown(b) && p.In(c.nav.rects[b]) {
			return b, true
		}
	}
	return navCount, false
}

// drawNav draws the buttons that show, at their opacity, over the panes.
func (c *Chart) drawNav(gtx layout.Context, f *frame) {
	n := &c.nav
	if !c.NavButtons || n.rowAlpha == 0 && n.lastAlpha == 0 {
		return
	}
	ops := gtx.Ops
	n.radius, n.icon, n.fill = f.px(navRadius), f.px(navIconSize), c.Theme.NavButton
	defer clip.Rect(image.Rect(0, 0, f.plot.Max.X, f.bottom())).Push(ops).Pop()
	for b := navZoomOut; b < navCount; b++ {
		alpha := n.rowAlpha
		if b == navLatest {
			alpha = n.lastAlpha
		}
		if alpha == 0 || b == navReset && !n.resetShown {
			continue
		}
		o := paint.PushOpacity(ops, float32(alpha))
		c.navButtonAt(gtx, f, b)
		o.Pop()
	}
}

// navButtonAt draws button b: its shadow, the rounded box and the icon.
func (c *Chart) navButtonAt(gtx layout.Context, f *frame, b navButton) {
	n, th := &c.nav, &c.Theme
	r := n.rects[b]
	ops := gtx.Ops
	// The shadow, 0 2px 4px at NavShadow (P: a few rounded rectangles, not a blur).
	down := f.px(2)
	for i := f.px(2); i >= 1; i-- {
		a := th.NavShadow * float64(f.px(2)-i+1) / float64(f.px(2)+1) / 2
		sr := r.Add(image.Pt(0, down)).Inset(-i)
		paint.FillShape(ops, theme.ForLinearBlend(theme.RGBA(0, 0, 0, a), th.Bg), clip.UniformRRect(sr, n.radius+i).Op(ops))
	}
	fill := th.NavButton
	if n.hot == b {
		fill = th.NavButtonHover
	}
	paint.FillShape(ops, fill, clip.UniformRRect(r, n.radius).Op(ops))
	at := op.Offset(r.Min.Add(image.Pt((r.Dx()-n.icon)/2, (r.Dy()-n.icon)/2))).Push(ops)
	navIcons[b].Draw(gtx, unit.Dp(navIconSize), th.NavIcon)
	at.Pop()
}

// NavTip is the name of the button under the pointer and where it is, in the chart's local device pixels, for
// the app's tooltip, as ScaleTip is for the axis's buttons.
func (c *Chart) NavTip() (string, image.Rectangle, bool) {
	n := &c.nav
	if n.hot >= navCount || !c.hovering {
		return "", image.Rectangle{}, false
	}
	return navNames[n.hot], n.rects[n.hot], true
}

// addNavInput registers the buttons that can be clicked, above the panes, with the arrow for their pointer.
func (c *Chart) addNavInput(gtx layout.Context) {
	for b := navZoomOut; b < navCount; b++ {
		if !c.navShown(b) {
			continue
		}
		a := clip.Rect(c.nav.rects[b]).Push(gtx.Ops)
		event.Op(gtx.Ops, &c.nav.tag)
		pointer.CursorDefault.Add(gtx.Ops)
		a.Pop()
	}
}

// handleNav reads the buttons' events: a press and a release on the same button is a click.
func (c *Chart) handleNav(gtx layout.Context) {
	n := &c.nav
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &n.tag, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			n.pressed = navCount
			if b, ok := c.navAt(e.Position); ok && startsDrag(e) {
				n.pressed = b
			}
		case pointer.Release:
			if b, ok := c.navAt(e.Position); ok && b == n.pressed {
				c.clickNav(b)
			}
			n.pressed = navCount
		case pointer.Cancel:
			n.pressed = navCount
		}
	}
}

// clickNav does what button b is for (30.8). Nothing of it is reported: none is an undo entry.
func (c *Chart) clickNav(b navButton) {
	if !c.ready() {
		return
	}
	v := &c.view
	switch b {
	case navZoomIn:
		v.ZoomRight(10 * (navZoom - 1)) // the spacing times navZoom, the right offset kept
	case navZoomOut:
		v.ZoomRight(10 * (1/navZoom - 1))
	case navLeft:
		v.Pan(v.Spacing) // one bar: the right offset one less
	case navRight:
		v.Pan(-v.Spacing)
	case navReset:
		c.ResetView()
	case navLatest:
		v.RightOffset = scale.DefaultRightOffset
		v.SetWidth(v.Width)
	}
	c.hold = hold{}
}
