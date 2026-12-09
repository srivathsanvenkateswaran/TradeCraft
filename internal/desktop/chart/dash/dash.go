// Package dash splits strokes into dash quads. Gio has no dash API, so the
// chart draws each "on" piece of a dashed line as its own quad. The package
// imports nothing from gioui.org.
//
// The presets are the chart's dotted and dashed lines, in device px for a
// line w device px wide. Those measured on tradingview.com say so.
package dash

import "math"

// Pattern lists on, off, on, off ... lengths in device px. nil is solid. An
// odd-length pattern repeats with on and off swapped, as canvas setLineDash
// does. A pattern whose period is not finite and positive, or that holds a
// negative or non-finite entry, is drawn solid.
type Pattern []float64

// PriceLine is the last-price line: dotted one pixel in four, as measured.
// At device pixel ratio 2 tradingview.com's canvas sets a dash of [2, 6] on
// a line 2 wide.
func PriceLine(w float64) Pattern { return Pattern{w, 3 * w} }

// BaselineMiddle is the line in the middle of a Baseline chart: dotted one
// pixel in five, as measured.
func BaselineMiddle(w float64) Pattern { return Pattern{w, 4 * w} }

// Level is an indicator's level line, as the RSI's 30 and 70: dotted one pixel in four, as measured on
// tradingview.com (a dash of [2, 6] on a line 2 wide at ratio 2). The browser version draws them with
// Lightweight Charts' Dashed, [2w, 2w].
func Level(w float64) Pattern { return Pattern{w, 3 * w} }

// Crosshair is the crosshair's lines: dashes and gaps 6 widths long. The
// measurements give their colour and width but not their dashes.
func Crosshair(w float64) Pattern { return Pattern{6 * w, 6 * w} }

// Dashed is a drawing's dashed line: dashes 5 widths long with gaps of 6, TradingView's at every width
// (measurements 30.2: 5 6, 10 12, 15 18, 20 24 at widths 1 to 4). Its dashes have butt ends.
func Dashed(w float64) Pattern { return Pattern{5 * w, 6 * w} }

// Dotted is a drawing's dotted line: dots one width long with gaps of 3, TradingView's at every width
// (30.2: 1 3, 2 6, 3 9, 4 12). Its dots have butt ends.
func Dotted(w float64) Pattern { return Pattern{w, 3 * w} }

// Pt is a point in device px.
type Pt struct{ X, Y float64 }

// Seg is a straight piece of stroke from A to B.
type Seg struct{ A, B Pt }

// maxDashes bounds how many pattern entries one Split call walks. A finer
// pattern than that over the given length is drawn solid.
const maxDashes = 1 << 20

// Period returns the length of one full cycle, counting an odd-length pattern
// twice, and whether the pattern can be walked at all.
func (p Pattern) Period() (float64, bool) {
	if len(p) == 0 {
		return 0, false
	}
	sum := 0.0
	for _, e := range p {
		if math.IsNaN(e) || math.IsInf(e, 0) || e < 0 {
			return 0, false
		}
		sum += e
	}
	if len(p)%2 == 1 {
		sum *= 2
	}
	if math.IsInf(sum, 0) || !(sum > 0) {
		return 0, false
	}
	return sum, true
}

// Split cuts a→b into its "on" pieces, starting phase px into the pattern, and
// appends them to dst. It returns the phase at b so a polyline continues its
// pattern across vertices. A solid pattern returns a→b whole and leaves phase
// alone; so does a pattern too fine to expand (more than 2^20 entries over
// the segment's length). A non-finite endpoint or a zero-length segment adds nothing and
// leaves phase alone.
func Split(dst []Seg, a, b Pt, p Pattern, phase float64) ([]Seg, float64) {
	dx, dy := b.X-a.X, b.Y-a.Y
	length := math.Hypot(dx, dy)
	if math.IsNaN(length) || math.IsInf(length, 0) || length == 0 {
		return dst, phase
	}
	period, ok := p.Period()
	if !ok || length/period*float64(len(p)) > maxDashes {
		return append(dst, Seg{a, b}), phase
	}

	n := len(p)
	if n%2 == 1 {
		n *= 2
	}
	at := func(i int) float64 { return p[i%len(p)] }

	start := phase
	if math.IsNaN(start) || math.IsInf(start, 0) {
		start = 0
	}
	start = math.Mod(start, period)
	if start < 0 {
		start += period
	}
	if start >= period {
		start = 0
	}

	// Find the pattern entry that holds start.
	idx := 0
	off := start
	for idx < n && off >= at(idx) {
		off -= at(idx)
		idx++
	}
	if idx == n {
		idx, off = 0, 0
	}
	rem := at(idx) - off

	t := 0.0
	for t < length {
		step := math.Min(rem, length-t)
		if idx%2 == 0 && step > 0 {
			s := Seg{a, b}
			if t > 0 {
				f := t / length
				s.A = Pt{a.X + dx*f, a.Y + dy*f}
			}
			if t+step < length {
				f := (t + step) / length
				s.B = Pt{a.X + dx*f, a.Y + dy*f}
			}
			dst = append(dst, s)
		}
		t += step
		rem -= step
		if rem <= 0 {
			idx++
			if idx == n {
				idx = 0
			}
			rem = at(idx)
		}
	}

	// Reduce both terms first so start+length cannot overflow.
	out := math.Mod(start, period) + math.Mod(length, period)
	if out >= period {
		out -= period
	}
	if out < 0 || out >= period {
		out = 0
	}
	return dst, out
}

// Quad is the stroke of s with butt ends: four corners, counter-clockwise in
// a y-up frame (clockwise on screen). A zero-length segment gives four equal
// corners.
func Quad(s Seg, width float64) [4]Pt {
	dx, dy := s.B.X-s.A.X, s.B.Y-s.A.Y
	l := math.Hypot(dx, dy)
	var nx, ny float64
	if l > 0 {
		h := width / 2 / l
		nx, ny = dy*h, -dx*h
	}
	return [4]Pt{
		{s.A.X + nx, s.A.Y + ny},
		{s.B.X + nx, s.B.Y + ny},
		{s.B.X - nx, s.B.Y - ny},
		{s.A.X - nx, s.A.Y - ny},
	}
}
