// Package nativewin is what the desktop's windows need of the system beyond Gio v0.10.3: the title bar as
// room the app draws its tab strip in, and a window's frame read and set on the display it is on. It is
// desktop only: the shell never imports it (the wasm import rule).
//
// On macOS the window keeps its traffic lights over the app's own content, as TradingView Desktop's
// Electron window does (titleBarStyle "hidden" with a trafficLightPosition; measurements file, section
// 22.2). On Windows the window has no system frame and the strip draws the minimise, maximise and close
// buttons. On Linux the system's title bar stays and the strip is a row under it: Wayland lets no app place
// its window, and X11 isn't tried.
package nativewin

import "gioui.org/app"

// Insets is the room the system keeps in the window's top strip: the traffic lights on a Mac, nothing on
// Windows (the app draws its own buttons in Right), and on Linux nothing either, since the system's title
// bar stays above the content.
type Insets struct {
	Left, Right, Top float32 // dp
	// SystemBar is whether the system's title bar stays over the content (Linux): the strip then moves no
	// window and draws no window buttons.
	SystemBar bool
	// Captions is whether the strip draws the minimise, maximise and close buttons itself, in Right (Windows).
	Captions bool
}

// Rect is a window's or a display's frame in points, x to the right and y down from the main display's top
// left corner. On Windows the unit is the virtual screen's pixel.
type Rect struct{ X, Y, W, H int }

// Empty is whether r has no area.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// What TradingView Desktop's bundle gives its window (measurements file, section 22.2).
const (
	// StripHeight is the height of the title bar's strip: its --window-header-height.
	StripHeight = 34
	// LightsWidth is the room of the traffic lights on a Mac: its --darwin-controls-width.
	LightsWidth = 76
	// LightsX and LightsY are where the first traffic light is, from the window's top left: its
	// trafficLightPosition.
	LightsX, LightsY = 11, 10
	// CaptionWidth is the width of one of the strip's own window buttons on Windows: its .action-button.
	CaptionWidth = 50
)

// Options are the window options Install needs: on macOS and Windows the window is made without the
// system's decorations, which Install then replaces with what the strip needs.
func Options() []app.Option { return options() }

// visibleStrip is how much of a window's top strip must be on a display for the window to count as on it: a
// piece big enough to see and drag.
const visibleStripW, visibleStripH = 120, StripHeight

// Place is where a window saved at r opens on displays, the main one first: at r while a piece of its top
// strip is on one of them; else on the main display at its saved size, clamped to that display and centred
// in it. ok is false without displays (Linux), where a window comes back at its size only.
func Place(r Rect, displays []Rect) (placed Rect, ok bool) {
	if len(displays) == 0 {
		return r, false
	}
	if r.Empty() {
		return r, false
	}
	// A frame's units: points on a Mac, pixels on Windows.
	px := PxPerDp()
	stripW, stripH := int(visibleStripW*px+0.5), int(visibleStripH*px+0.5)
	strip := Rect{r.X, r.Y, r.W, stripH}
	for _, d := range displays {
		if w, h := overlap(strip, d); w >= min(stripW, r.W) && h >= stripH {
			return r, true
		}
	}
	m := displays[0]
	r.W, r.H = min(r.W, m.W), min(r.H, m.H)
	r.X, r.Y = m.X+(m.W-r.W)/2, m.Y+(m.H-r.H)/2
	return r, true
}

// overlap is the size of what a and b share.
func overlap(a, b Rect) (w, h int) {
	w = min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
	h = min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
	return max(w, 0), max(h, 0)
}
