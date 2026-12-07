package kit

import (
	"image"
	"image/color"
	"runtime"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// Tip is what a tooltip says about a button or a menu's row.
type Tip struct {
	Name string    // "Indicators"
	Keys Shortcut  // printed after the name
	Hint string    // a key hint that isn't one shortcut, such as "or just start typing"
	Desc string    // what it is for in plain words, below the name, on as many lines as it needs
	Side Placement // Below, in the middle of what it is for; Above; RightOf for the left toolbar
}

// IsZero is whether there is nothing to show.
func (t Tip) IsZero() bool { return t == Tip{} }

// The tooltip's times and lengths, measured on TradingView (tv-measured.md) unless marked (P), proposed.
const (
	tipDelay      = 500 * time.Millisecond // the pointer rests that long before the tip shows
	tipFrame      = time.Second / 60       // between the frames of the fade
	tipFadeFrames = 9                      // 150 ms
	tipWarm       = 300 * time.Millisecond // (P) after a tip was showing, the next one shows at once

	tipGap      unit.Dp = 4   // from what it is for
	tipPadX     unit.Dp = 8   // left and right of the text
	tipPadY     unit.Dp = 3   // above and below it: 24 dp high with one line
	tipRadius   unit.Dp = 2   //
	tipKeysGap  unit.Dp = 8   // (P) between the name and the keys
	tipMaxWidth unit.Dp = 240 // (P) of the description's lines
	tipMargin   unit.Dp = 4   // (P) from the window's edge at least
	tipSoft             = 0.7 // (P) of the text's colour, for the keys and the description
)

type tipPhase uint8

const (
	tipNone    tipPhase = iota
	tipWaiting          // the pointer rests on from
	tipShown            // fading in, or there
	tipHidden           // a press, the wheel or a key hid it; the pointer is still on from
	tipLeaving          // the pointer has left; fading out
)

// tooltip is the host's one tooltip.
type tooltip struct {
	from   Anchor // what it is for
	beside *Popup // it goes beside this popup, level with from: a row of a menu
	tip    Tip
	keys   string // tip.Keys and tip.Hint as they are printed

	phase   tipPhase
	since   time.Time // the pointer came onto from
	start   time.Time // of the fade, in or out
	instant bool      // shown without the fade
	level   float32   // how much of it showed when it began to fade out
	seen    bool      // Hover was called since the last Layout
	hide    bool      // HideTip was

	hangs   image.Rectangle // where what it is beside was last
	located bool            // hangs is of this showing of the tip
	window  image.Point     // the window's size then
	last    time.Time       // when a tip showed last
	hasLast bool
}

// goos is the system whose key names the host prints.
func (h *Host) goos() string {
	if h.GOOS != "" {
		return h.GOOS
	}
	return runtime.GOOS
}

// Hover tells the host that the pointer is over a, which has tip. What has a tooltip calls it in every
// frame while the pointer is over it, before the host is laid out. The tooltip shows after the pointer
// has been there for half a second, or at once when another tooltip was showing just before, and goes
// when Hover isn't called any more.
func (h *Host) Hover(gtx layout.Context, a Anchor, tip Tip) { h.hover(gtx, a, nil, tip) }

// hover is Hover for a tip that goes beside a popup, level with a.
func (h *Host) hover(gtx layout.Context, a Anchor, beside *Popup, tip Tip) {
	if a == nil || tip.IsZero() {
		return
	}
	t := &h.tips
	t.seen = true
	if t.from != a || t.phase == tipLeaving || t.phase == tipNone {
		// The pointer came. After another tip, this one is there at once.
		warm := t.phase == tipShown || t.phase == tipLeaving || t.hasLast && gtx.Now.Sub(t.last) <= tipWarm
		t.from, t.since, t.tip, t.keys, t.located = a, gtx.Now, Tip{}, "", false
		t.phase = tipWaiting
		if warm {
			t.phase, t.start, t.instant = tipShown, gtx.Now, true
		}
	}
	t.beside = beside
	if t.tip != tip {
		t.tip, t.keys = tip, tip.Keys.Label(h.goos())
		if tip.Hint != "" {
			if t.keys != "" {
				t.keys += " "
			}
			t.keys += tip.Hint
		}
	}
}

// HideTip hides the tooltip until the pointer comes onto something again. The host calls it for a press
// and for the wheel. It can't see the keys that others read, so what reads keys calls it for them.
func (h *Host) HideTip() { h.tips.hide = true }

// opacity is how much of the tip shows now, 0 to 1.
func (t *tooltip) opacity(now time.Time) float32 {
	frames := float32(now.Sub(t.start)/tipFrame+1) / tipFadeFrames
	switch {
	case t.phase == tipShown && t.instant:
		return 1
	case t.phase == tipShown:
		return min(1, frames)
	case t.phase == tipLeaving:
		return t.level * max(0, 1-frames)
	}
	return 0
}

// layoutTip draws the tooltip above everything, and asks for the frame at which it is due while it waits
// and for the next one while it fades.
func (h *Host) layoutTip(gtx layout.Context, th *Theme) {
	t := &h.tips
	now := gtx.Now
	showing := t.phase == tipShown || t.phase == tipLeaving
	switch {
	case t.hide && t.seen && t.phase != tipLeaving:
		t.phase = tipHidden
	case t.hide || !t.seen && t.phase != tipShown && t.phase != tipLeaving:
		t.phase = tipNone
	case !t.seen && t.phase == tipShown:
		t.level = t.opacity(now)
		t.phase, t.start = tipLeaving, now
	}
	t.hide, t.seen = false, false
	if t.phase == tipWaiting {
		if due := t.since.Add(tipDelay); now.Before(due) {
			gtx.Execute(op.InvalidateCmd{At: due})
		} else {
			t.phase, t.start, t.instant = tipShown, now, false
		}
	}
	opacity := t.opacity(now)
	if t.phase == tipLeaving && opacity <= 0 {
		t.phase = tipNone
	}
	if t.phase != tipShown && t.phase != tipLeaving {
		if showing {
			t.last, t.hasLast = now, true
		}
		if t.phase == tipNone {
			t.from, t.beside = nil, nil
		}
		return
	}
	t.last, t.hasLast = now, true
	if opacity < 1 {
		gtx.Execute(op.InvalidateCmd{At: now.Add(tipFrame)})
	}

	// While it fades out it stays where it was: what it was for may be gone. While it shows, what it is for
	// is looked for once, and again in a window of another size. The lookup reads the whole frame, which a
	// chart with live prices draws again and again; and what moves away from under the pointer is left by
	// it, which hides the tip.
	window := gtx.Constraints.Max
	if t.phase == tipShown && (!t.located || t.window != window) {
		if r, ok := h.locate(gtx, t.from); ok {
			if t.beside != nil {
				r.Min.X, r.Max.X = t.beside.rect.Min.X, t.beside.rect.Max.X
			}
			t.hangs, t.located, t.window = r, true, window
		}
	}
	margin := gtx.Dp(tipMargin)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, window.X-2*margin), max(0, window.Y-2*margin))}
	m := op.Record(gtx.Ops)
	size := th.tipCard(cgtx, t.tip, t.keys, opacity).Size
	card := m.Stop()

	side := t.tip.Side
	if t.beside != nil {
		side = RightOf
	}
	// In the middle of what it is for, along the side it is on.
	hangs := t.hangs
	switch side {
	case RightOf:
		hangs.Min.Y = (t.hangs.Min.Y + t.hangs.Max.Y - size.Y) / 2
	case Above:
		hangs.Min.X = (t.hangs.Min.X + t.hangs.Max.X - size.X) / 2
	default:
		side = Below
		hangs.Min.X = (t.hangs.Min.X + t.hangs.Max.X - size.X) / 2
	}
	at := place(side, hangs, size, window, margin, gtx.Dp(tipGap))

	m = op.Record(gtx.Ops)
	off := op.Offset(at).Push(gtx.Ops)
	card.Add(gtx.Ops)
	off.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// faded is c with opacity of its alpha.
func faded(c color.NRGBA, opacity float32) color.NRGBA {
	c.A = uint8(float32(c.A)*opacity + 0.5)
	return c
}

// mixed is part of c over the opaque bg, as a browser shows it.
func mixed(c, bg color.NRGBA, part float32) color.NRGBA {
	mix := func(c, bg uint8) uint8 { return uint8(float32(c)*part + float32(bg)*(1-part) + 0.5) }
	return color.NRGBA{R: mix(c.R, bg.R), G: mix(c.G, bg.G), B: mix(c.B, bg.B), A: 255}
}

// tipCard draws a tooltip at the origin: the name with the keys after it, and the description below.
func (th *Theme) tipCard(gtx layout.Context, tip Tip, keys string, opacity float32) layout.Dimensions {
	padX, padY := gtx.Dp(tipPadX), gtx.Dp(tipPadY)
	text := faded(th.TooltipText, opacity)
	soft := faded(mixed(th.TooltipText, th.TooltipBg, tipSoft), opacity)
	room := max(0, gtx.Constraints.Max.X-2*padX)

	// The text is drawn into a macro, to know how large the card is before its fill is drawn.
	m := op.Record(gtx.Ops)
	size := image.Point{}
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(room, 1<<20)}
	if tip.Name != "" {
		size = th.Label(lgtx, tip.Name, Body, text).Size
	}
	if keys != "" {
		x := size.X
		if x > 0 {
			x += gtx.Dp(tipKeysGap)
		}
		lgtx.Constraints.Max.X = max(0, room-x)
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		d := th.Label(lgtx, keys, Body, soft)
		at.Pop()
		size = image.Pt(x+d.Size.X, max(size.Y, d.Size.Y))
	}
	if tip.Desc != "" {
		lgtx.Constraints.Max.X = min(room, max(size.X, gtx.Dp(tipMaxWidth)))
		at := op.Offset(image.Pt(0, size.Y)).Push(gtx.Ops)
		d := th.Wrapped(lgtx, tip.Desc, Small, soft)
		at.Pop()
		size = image.Pt(max(size.X, d.Size.X), size.Y+d.Size.Y)
	}
	content := m.Stop()

	size = size.Add(image.Pt(2*padX, 2*padY))
	Fill(gtx, image.Rectangle{Max: size}, gtx.Dp(tipRadius), faded(th.TooltipBg, opacity))
	at := op.Offset(image.Pt(padX, padY)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	at.Pop()
	return layout.Dimensions{Size: size}
}
