// Package chart is a native candlestick chart drawn with Gio that looks and behaves like the
// browser UI's Lightweight Charts setup (web/js/chart.js): candles, volume, overlay lines,
// both axes, grid, crosshair and legend, with pan and cursor-anchored zoom.
//
// The geometry lives in the scale subpackage, which has no Gio imports. This package turns it
// into ops: frame.go computes one frame's scales, draw.go paints them and input.go handles the
// pointer. All coordinates the chart receives or keeps are local to the chart's own area.
package chart

import (
	"image/color"
	"math"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/text"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// Theme is the dark theme of web/css/app.css and the Lightweight Charts options in web/js/chart.js.
type Theme struct {
	Bg, Text, Muted, Border, Grid, Up, Down, Crosshair, CrosshairLabel color.NRGBA
	Font                                                               font.Font
}

// Dark is the TradingView-style dark theme the browser UI uses.
var Dark = Theme{
	Bg:             Hex("#131722"),
	Text:           Hex("#d1d4dc"),
	Muted:          Hex("#787b86"),
	Border:         Hex("#2a2e39"),
	Grid:           color.NRGBA{42, 46, 57, 153}, // rgba(42,46,57,0.6)
	Up:             Hex("#089981"),
	Down:           Hex("#f23645"),
	Crosshair:      Hex("#9598a1"),
	CrosshairLabel: Hex("#131722"),
}

// Hex parses #rrggbb or #rrggbbaa.
func Hex(s string) color.NRGBA {
	s = strings.TrimPrefix(s, "#")
	var v [4]uint8
	v[3] = 255
	for i := 0; i+1 < len(s) && i < 8; i += 2 {
		var b uint8
		for _, c := range s[i : i+2] {
			b <<= 4
			switch {
			case c >= '0' && c <= '9':
				b |= uint8(c - '0')
			case c >= 'a' && c <= 'f':
				b |= uint8(c - 'a' + 10)
			case c >= 'A' && c <= 'F':
				b |= uint8(c - 'A' + 10)
			}
		}
		v[i/2] = b
	}
	return color.NRGBA{v[0], v[1], v[2], v[3]}
}

// Line is an overlay series (an indicator output) on the main pane, one value per bar, NaN
// where empty. Like the browser's overlays (lastValueVisible: pane > 0) it gets no axis tag.
type Line struct {
	Label  string
	Color  color.NRGBA
	Width  float32 // in dp
	Values []float64
}

// Data is what the chart shows.
type Data struct {
	Symbol, Tf, Provider string
	Bars                 []series.Candle
	Lines                []Line
	// Shift is added to bar times for the time axis (scale.Shift): the local UTC offset for
	// intraday charts, as web/js/chart.js does, zero for D and up.
	Shift int64
	// Time is the time axis' timeVisible and secondsVisible.
	Time scale.TimeFormat
}

// Chart is the chart widget. The zero value is not usable; call New.
type Chart struct {
	Theme Theme
	// BatchPaths draws each colour's candles and volume bars as one path. Gio then rasterises
	// the path into a stencil texture as big as its bounds (the whole plot), which costs GPU
	// memory while the chart moves. When false, each rectangle is its own pixel-aligned
	// clip.Rect, which Gio draws without a stencil pass but with more CPU.
	BatchPaths bool

	shaper *text.Shaper

	data    *Data
	times   []int64 // bar times plus Shift
	weights []scale.Weight
	marks   scale.TickMarks
	view    scale.View
	fresh   bool // reset the view on the next layout, once the plot width is known

	// Pointer state, in the chart's local device pixels.
	hover    f32.Point
	hovering bool
	dragging bool
	dragX    float32

	axisW       int     // price axis width in dp, kept across frames (see priceAxisWidth)
	ratio       float64 // device pixels per dp, from the last layout
	lastVisible int

	scratch op.Ops // for measuring text
	batch   batch
}

// New makes a chart that draws text with shaper.
func New(shaper *text.Shaper, th Theme) *Chart {
	return &Chart{Theme: th, shaper: shaper, BatchPaths: true}
}

// SetSeries shows a new symbol or timeframe: it replaces the data and resets the view to the
// latest bars, as the browser does when it loads a chart. The chart keeps d and its slices.
func (c *Chart) SetSeries(d *Data) {
	c.data = d
	c.times = c.times[:0]
	for _, b := range d.Bars {
		c.times = append(c.times, b.Time+d.Shift)
	}
	c.weights = make([]scale.Weight, len(c.times))
	scale.FillWeights(c.times, c.weights, 0)
	c.marks.SetPoints(c.weights, 0)
	c.view.N = len(d.Bars)
	c.fresh = true
}

// AppendBar adds a bar after the last one (a new bar from a live stream), with each overlay
// line's value for it. The view follows it if the last bar was on screen and otherwise stays
// where it is.
func (c *Chart) AppendBar(b series.Candle, lineValues []float64) {
	d := c.data
	if d == nil {
		return
	}
	n := len(d.Bars)
	d.Bars = append(d.Bars, b)
	for i := range d.Lines {
		v := nan
		if i < len(lineValues) {
			v = lineValues[i]
		}
		d.Lines[i].Values = append(d.Lines[i].Values, v)
	}
	c.times = append(c.times, b.Time+d.Shift)
	c.weights = append(c.weights, 0)
	scale.FillWeights(c.times, c.weights, n)
	c.marks.SetPoints(c.weights, n)
	c.view.SetBars(n + 1)
}

// UpdateLastBar replaces the last bar (the forming bar's new price) and the overlays' last
// values. The view does not move.
func (c *Chart) UpdateLastBar(b series.Candle, lineValues []float64) {
	d := c.data
	if d == nil || len(d.Bars) == 0 {
		return
	}
	n := len(d.Bars)
	if b.Time != d.Bars[n-1].Time {
		c.AppendBar(b, lineValues)
		return
	}
	d.Bars[n-1] = b
	for i := range d.Lines {
		if i < len(lineValues) && n-1 < len(d.Lines[i].Values) {
			d.Lines[i].Values[n-1] = lineValues[i]
		}
	}
}

// Data is the chart's data, nil before SetSeries.
func (c *Chart) Data() *Data { return c.data }

// SetHover puts the crosshair at pt, in the chart's local device pixels, as if the pointer
// were there (for screenshots).
func (c *Chart) SetHover(pt f32.Point) { c.hover, c.hovering = pt, true }

// Pan scrolls by dx dp (used by the benchmark).
func (c *Chart) Pan(dx float64) {
	if c.data != nil && !c.fresh {
		c.view.Pan(dx)
	}
}

// ZoomAt zooms by scale tenths of the bar spacing at plot x in dp (used by the benchmark).
func (c *Chart) ZoomAt(x, s float64) {
	if c.data != nil && !c.fresh {
		c.view.Zoom(x, s)
	}
}

// Pinch zooms for one step of a trackpad pinch that scales by factor, anchored at x in the
// chart's local device pixels. It does nothing until the chart has drawn its data.
func (c *Chart) Pinch(factor float64, x float32) {
	if c.data == nil || c.fresh || c.ratio == 0 || !(factor > 0) {
		return
	}
	c.view.Zoom(float64(x)/c.ratio, scale.WheelScale(scale.PinchDeltaY(factor)))
}

// VisibleBars is how many bars the last frame showed.
func (c *Chart) VisibleBars() int { return c.lastVisible }

// Spacing is the bar spacing in dp.
func (c *Chart) Spacing() float64 { return c.view.Spacing }

// IndexAt is the fractional bar index at x, in the chart's local device pixels, as of the
// last layout.
func (c *Chart) IndexAt(x float32) float64 {
	if c.ratio == 0 {
		return math.NaN()
	}
	return c.view.FloatIndex(float64(x) / c.ratio)
}

// PlotWidth is the plot width of the last frame, in dp.
func (c *Chart) PlotWidth() float64 { return c.view.Width }
