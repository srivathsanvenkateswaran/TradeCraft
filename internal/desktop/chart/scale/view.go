// Ported from TradingView Lightweight Charts, Apache-2.0, src/model/time-scale.ts and
// src/model/chart-model.ts (updateTimeScale).

// Package scale is the chart's geometry with no drawing in it: the time scale (bar spacing and
// right offset), the price scale, tick marks and label formatting. It follows Lightweight
// Charts v5.2.1, which the browser UI uses (web/vendor), and has no Gio imports, so it is
// tested on its own.
//
// Every length here is in CSS pixels (Gio's dp), the unit Lightweight Charts works in. The
// widget multiplies by the device pixel ratio and rounds when it draws, as the library does.
package scale

import "math"

// Defaults from Lightweight Charts and web/js/chart.js.
const (
	DefaultSpacing     = 6   // timeScale.barSpacing
	MinSpacing         = 0.5 // timeScale.minBarSpacing
	DefaultRightOffset = 8   // rightOffset: 8 in web/js/chart.js
	minVisibleBars     = 2   // Constants.MinVisibleBarsCount
)

// View is the time scale: which bars are where across the plot.
//
// RightOffset is Lightweight Charts' rightOffset: how many bars of empty space lie between the
// last bar and the plot's right edge. Because it is counted from the last bar, a new bar moves
// the view along with it.
type View struct {
	Width       float64 // plot width
	Spacing     float64 // bar spacing
	RightOffset float64
	N           int // number of bars; the last one is the base index N-1
}

// NewView is the view Lightweight Charts starts with: default spacing and right offset.
func NewView(width float64, n int) View {
	v := View{Width: width, Spacing: DefaultSpacing, RightOffset: DefaultRightOffset, N: n}
	v.correct()
	return v
}

func (v View) base() float64 { return float64(v.N - 1) }

// X is the centre of bar i (indexToCoordinate). The conversion keeps Go from fusing the product
// into the difference, which would round some bars to other pixels than in JavaScript.
func (v View) X(i float64) float64 {
	return v.Width - float64((v.base()+v.RightOffset-i+0.5)*v.Spacing) - 1
}

// FloatIndex is the fractional bar index at x (coordinateToFloatIndex).
func (v View) FloatIndex(x float64) float64 {
	idx := v.base() + v.RightOffset - (v.Width-1-x)/v.Spacing
	return math.Round(idx*1e6) / 1e6
}

// IndexAt is the bar under x (coordinateToIndex): the nearest bar centre.
func (v View) IndexAt(x float64) int { return int(math.Ceil(v.FloatIndex(x))) }

// Logical is the visible logical range: right is the bar index at the right edge.
func (v View) Logical() (left, right float64) {
	right = v.base() + v.RightOffset
	return right - v.Width/v.Spacing + 1, right
}

// Strict is visibleStrictRange: every bar index that is at least partly on screen. It can
// run past the data at either end.
func (v View) Strict() (lo, hi int) {
	l, r := v.Logical()
	return int(math.Floor(l)), int(math.Ceil(r))
}

// Visible is Strict clamped to the data, the bars the price scale fits. lo > hi when none.
func (v View) Visible() (lo, hi int) {
	lo, hi = v.Strict()
	return max(lo, 0), min(hi, v.N-1)
}

// Drawn is Visible plus one bar each side, so lines run on to the plot's edges.
func (v View) Drawn() (lo, hi int) {
	lo, hi = v.Strict()
	return max(lo-1, 0), min(hi+1, v.N-1)
}

func (v View) maxSpacing() float64 { return v.Width * 0.5 }

// correct is _correctBarSpacing then _correctOffset: spacing within its limits, and at least
// two bars kept on screen at either end.
func (v *View) correct() {
	if v.Width <= 0 || v.N == 0 {
		return
	}
	v.Spacing = math.Max(MinSpacing, math.Min(v.Spacing, v.maxSpacing()))
	keep := float64(min(minVisibleBars, v.N))
	minRight := 0 - v.base() - 1 + keep // firstIndex - baseIndex - 1 + barsEstimation
	maxRight := v.Width/v.Spacing - keep
	if v.RightOffset < minRight {
		v.RightOffset = minRight
	}
	if v.RightOffset > maxRight {
		v.RightOffset = maxRight
	}
}

// SetWidth resizes the plot. The bar spacing stays (lockVisibleTimeRangeOnResize is off).
func (v *View) SetWidth(w float64) {
	v.Width = w
	v.correct()
}

// Pan moves the bars by dx: positive drags them right, showing older bars (scrollTo).
func (v *View) Pan(dx float64) {
	v.RightOffset -= dx / v.Spacing
	v.correct()
}

// Zoom is TimeScale.zoom: scale is in tenths of the current spacing, positive zooms in, and
// the bar under x stays put. x is clamped to the plot as zoomTime does.
func (v *View) Zoom(x, scale float64) {
	if v.N == 0 || scale == 0 || v.Width <= 0 {
		return
	}
	x = math.Max(1, math.Min(x, v.Width))
	at := v.FloatIndex(x)
	v.Spacing += scale * (v.Spacing / 10)
	v.correct()
	v.RightOffset += at - v.FloatIndex(x)
	v.correct()
}

// ZoomRight is Zoom with the plot's right edge staying put instead of the bar at a point: RightOffset is
// kept, as with Lightweight Charts' rightBarStaysOnScroll, and as tradingview.com's wheel and pinch zoom.
func (v *View) ZoomRight(scale float64) {
	if v.N == 0 || scale == 0 || v.Width <= 0 {
		return
	}
	v.Spacing += scale * (v.Spacing / 10)
	v.correct()
}

// leastPart is how much of the other direction of a wheel event the smaller one has to be to count. On
// tradingview.com it is between 0.3 and 0.4.
const leastPart = 1.0 / 3

// WheelDirection is the distances of a wheel event that count: both, or only the larger one when the other
// is small beside it, so that a scroll along one axis with a finger that isn't quite straight does one thing.
// The desktop app's events on Windows and X11 have one direction each, and nothing is left out of them.
func WheelDirection(deltaX, deltaY float64) (dx, dy float64) {
	switch x, y := math.Abs(deltaX), math.Abs(deltaY); {
	case x < leastPart*y:
		return 0, deltaY
	case y < leastPart*x:
		return deltaX, 0
	}
	return deltaX, deltaY
}

// WheelScale is the zoom scale of one wheel event, from Lightweight Charts' _onMousewheel:
// deltaY in CSS pixels (positive scrolls down, zooming out), at most one tenth per event.
func WheelScale(deltaY float64) float64 {
	d := -deltaY / 100
	if d == 0 {
		return 0
	}
	return math.Copysign(math.Min(1, math.Abs(d)), d)
}

// WheelPan is how far a horizontal wheel delta (CSS pixels, positive towards newer bars) pans:
// scrollChart(deltaX/100 * -80), so Pan(-0.8 * deltaX).
func WheelPan(deltaX float64) float64 { return -0.8 * deltaX }

// PinchDeltaY is the wheel event Chrome sends for one step of a trackpad pinch that scales the
// page by scale (ctrl+wheel, deltaY = -100·ln(scale)). Lightweight Charts treats it as a wheel.
func PinchDeltaY(scale float64) float64 { return -100 * math.Log(scale) }

// SetLogicalRange shows bars from..to across the plot (setVisibleLogicalRange): the spacing
// fits to-from+1 bars and the right edge sits at bar to.
func (v *View) SetLogicalRange(from, to float64) {
	if v.Width <= 0 || to < from {
		return
	}
	v.Spacing = v.Width / (to - from + 1)
	v.RightOffset = to - v.base()
	v.correct()
}

// Stretch is TimeScale.scaleTo: the spacing at the start of a drag along the time axis, scaled by
// how far the pointer is from the right edge now against at x0. The right edge stays put, so
// RightOffset is kept. A pointer on or past the right edge, now or at the start, is ignored.
func (v *View) Stretch(start View, x0, x float64) {
	if v.Width <= 0 {
		return
	}
	from := math.Max(0, math.Min(v.Width-x0, v.Width))
	to := math.Max(0, math.Min(v.Width-x, v.Width))
	if from == 0 || to == 0 {
		return
	}
	v.Spacing = start.Spacing * to / from
	v.RightOffset = start.RightOffset
	v.correct()
}

// RestoreDefault is TimeScale.restoreDefault: the default spacing and right offset.
func (v *View) RestoreDefault() {
	v.Spacing = DefaultSpacing
	v.RightOffset = DefaultRightOffset
	v.correct()
}

// Reset is the view web/js/chart.js sets when it renders a new chart: the last 160 bars with
// 8 bars of space after them.
func (v *View) Reset() {
	v.SetLogicalRange(math.Max(0, float64(v.N-160)), float64(v.N+8))
}

// SetBars tells the view there are now n bars, after bars were appended or the data
// replaced. As updateTimeScale does, the view follows new bars when the last bar was on
// screen (shiftVisibleRangeOnNewBar) and otherwise stays where it is.
func (v *View) SetBars(n int) {
	if added := n - v.N; added > 0 && v.N > 0 && v.Width > 0 {
		lo, hi := v.Strict()
		if last := v.N - 1; last < lo || last > hi {
			v.RightOffset -= float64(added)
		}
	}
	v.N = n
	v.correct()
}
