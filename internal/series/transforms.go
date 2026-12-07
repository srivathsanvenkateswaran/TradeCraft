package series

import (
	"math"
	"slices"
)

// Chart-type transforms, ported line by line from web/lib/series.js so that both UIs draw
// the same bars. Products that feed an add, a subtract or a comparison are wrapped in
// float64(...), which keeps the compiler from fusing them into one FMA: V8 rounds twice.
// The min and max builtins treat NaN as Math.min and Math.max do; math.Max doesn't.
//
// A size of 0 (or NaN, which JS also treats as unset) means RecentATR(bars, 14). Each
// function returns the size it used, or 0 when there were too few bars to pick one.
//
// Departures from series.js: these give no bars, with the size that was computed. Renko and
// RangeBars do so past MaxStepBars. All four functions that take a size do so when stepSize
// finds that the bars can't be stepped through, which is
//   - a size that still isn't above zero: in series.js Renko and range bars never return
//     from it, point & figure divides by zero, and Kagi turns on every close;
//   - a size under one ulp of the largest price (the gap to the next float64), where
//     price + size can round back to price and the same two never return;
//   - a NaN or infinite price among those the function reads. An infinite one is never
//     reached; a NaN one series.js mostly skips.

// atrBars is how many bars the default box, range or reversal averages.
const atrBars = 14

// MaxStepBars is the most bars Renko and RangeBars return; if there would be more, they
// return none. A chart with more is unusable, and the default size can get there: when the
// last 14 bars are nearly flat after a large move, that move is cut into millions of steps.
// Kagi and PointFigure return at most one row per source bar, so they need no cap.
const MaxStepBars = 1_000_000

// or is JS's x || y for numbers: y when x is 0 or NaN.
func or(x, y float64) float64 {
	if x == 0 || math.IsNaN(x) {
		return y
	}
	return x
}

// stamper hands out strictly increasing times: t, or one second after the last one if
// that is later.
type stamper struct{ last int64 }

func newStamper() stamper { return stamper{last: math.MinInt64} }

func (s *stamper) stamp(t int64) int64 {
	s.last = max(t, s.last+1)
	return s.last
}

// RecentATR is the average true range of the last n bars. When that is 0 or NaN, or there
// is only one bar, it is 1% of the last close; with no bars it is 1.
func RecentATR(bars []Candle, n int) float64 {
	k := min(n, len(bars)-1)
	if k < 1 {
		if len(bars) == 0 {
			return 1
		}
		return float64(bars[0].Close * 0.01)
	}
	s := 0.0
	for i := len(bars) - k; i < len(bars); i++ {
		p, b := bars[i-1], bars[i]
		s += max(b.High-b.Low, math.Abs(b.High-p.Close), math.Abs(b.Low-p.Close))
	}
	return or(s/float64(k), float64(bars[len(bars)-1].Close*0.01))
}

// stepSize picks the size a transform steps by, RecentATR when size is unset, and reports
// whether the bars can be walked with it. Every transform reads the closes; ohlc says that
// it reads the opens, highs and lows too. The default size reads the last highs and lows.
func stepSize(bars []Candle, size float64, ohlc bool) (float64, bool) {
	atrFrom := len(bars)
	if or(size, 0) == 0 {
		size = RecentATR(bars, atrBars)
		atrFrom = max(len(bars)-atrBars, 1) // the first bar only lends its close
	}
	top := 0.0 // the largest absolute price; NaN if any price is
	for i, b := range bars {
		top = max(top, math.Abs(b.Close))
		if ohlc || i >= atrFrom {
			top = max(top, math.Abs(b.High), math.Abs(b.Low))
		}
		if ohlc {
			top = max(top, math.Abs(b.Open))
		}
	}
	// Comparing with top's ulp, not top+size with top, also covers the smaller prices: a
	// size of half an ulp can move top and leave its neighbour where it is. For a NaN or
	// infinite top the ulp is NaN and the comparison false.
	ulp := math.Nextafter(top, math.Inf(1)) - top
	return size, size > 0 && size >= ulp
}

// HeikinAshi averages each bar with the one before it.
func HeikinAshi(bars []Candle) []Candle { return HeikinAshiInto(nil, bars) }

// HeikinAshiInto is HeikinAshi made in dst's array when it is large enough. The transforms' Into forms
// let a chart that makes them again on every live update reuse the last one's memory.
func HeikinAshiInto(dst, bars []Candle) []Candle {
	out := slices.Grow(dst[:0], len(bars))[:len(bars)]
	for i, b := range bars {
		cl := (b.Open + b.High + b.Low + b.Close) / 4
		op := (b.Open + b.Close) / 2
		if i > 0 {
			op = (out[i-1].Open + out[i-1].Close) / 2
		}
		out[i] = Candle{
			Time: b.Time, Open: op, Close: cl,
			High: max(b.High, op, cl), Low: min(b.Low, op, cl),
			Volume: b.Volume,
		}
	}
	return out
}

// brick is a bar with no wicks and no volume.
func brick(t int64, op, cl float64) Candle {
	return Candle{Time: t, Open: op, Close: cl, High: max(op, cl), Low: min(op, cl)}
}

// Renko builds bricks of one box from closes. A turn needs two boxes. It returns the
// bricks and the box size.
func Renko(bars []Candle, box float64) ([]Candle, float64) { return RenkoInto(nil, bars, box) }

// RenkoInto is Renko made in dst's array (see HeikinAshiInto).
func RenkoInto(dst, bars []Candle, box float64) ([]Candle, float64) {
	if len(bars) < 2 {
		return nil, 0
	}
	box, ok := stepSize(bars, box, false)
	if !ok {
		return nil, box
	}
	out := dst[:0]
	times := newStamper()
	base, dir := bars[0].Close, 0
	push := func(t int64, op, cl float64) {
		out = append(out, brick(times.stamp(t), op, cl))
		base = cl
	}
	for _, b := range bars {
		for {
			up, down := 1.0, 1.0
			if dir == -1 {
				up = 2
			}
			if dir == 1 {
				down = 2
			}
			if b.Close >= base+float64(box*up) {
				op := base
				if dir == -1 {
					op = base + box
				}
				push(b.Time, op, op+box)
				dir = 1
			} else if b.Close <= base-float64(box*down) {
				op := base
				if dir == 1 {
					op = base - box
				}
				push(b.Time, op, op-box)
				dir = -1
			} else {
				break
			}
			if len(out) > MaxStepBars {
				return nil, box
			}
		}
	}
	return out, box
}

// LineBreak draws a new line when the close passes the last line, or, against the trend,
// the extreme of the last lines lines (usually 3).
func LineBreak(bars []Candle, lines int) []Candle { return LineBreakInto(nil, bars, lines) }

// LineBreakInto is LineBreak made in dst's array (see HeikinAshiInto).
func LineBreakInto(dst, bars []Candle, lines int) []Candle {
	out := dst[:0]
	times := newStamper()
	for _, b := range bars {
		if len(out) == 0 {
			out = append(out, brick(times.stamp(b.Time), b.Open, b.Close))
			continue
		}
		hi, lo := math.Inf(-1), math.Inf(1)
		for _, x := range lastLines(out, lines) {
			hi, lo = max(hi, x.High), min(lo, x.Low)
		}
		last := out[len(out)-1]
		var op float64
		if last.Close > last.Open {
			if b.Close > last.Close {
				op = last.Close
			} else if b.Close < lo {
				op = last.Open
			} else {
				continue
			}
		} else {
			if b.Close > hi {
				op = last.Open
			} else if b.Close < last.Close {
				op = last.Close
			} else {
				continue
			}
		}
		out = append(out, brick(times.stamp(b.Time), op, b.Close))
	}
	return out
}

// lastLines is JS's out.slice(-n): the last n lines, all of them for 0, and all but the
// first -n for a negative n.
func lastLines(out []Candle, n int) []Candle {
	if n > 0 {
		return out[max(len(out)-n, 0):]
	}
	return out[min(-n, len(out)):]
}

// RangeBars starts a new bar each time price has covered size. Each source bar is walked
// open, low, high, close, or open, high, low, close when it closed down. The last bar is
// the one still forming. It returns the bars and the range.
func RangeBars(bars []Candle, size float64) ([]Candle, float64) {
	return RangeBarsInto(nil, bars, size)
}

// RangeBarsInto is RangeBars made in dst's array (see HeikinAshiInto).
func RangeBarsInto(dst, bars []Candle, size float64) ([]Candle, float64) {
	if len(bars) == 0 {
		return nil, 0
	}
	size, ok := stepSize(bars, size, true)
	if !ok {
		return nil, size
	}
	out := dst[:0]
	times := newStamper()
	start := func(t int64, p float64) Candle {
		return Candle{Time: t, Open: p, High: p, Low: p, Close: p}
	}
	cur := start(bars[0].Time, bars[0].Open)
	emit := func() {
		cur.Time = times.stamp(cur.Time)
		out = append(out, cur)
	}
	// feed moves the forming bar to price. It stops when there are too many bars.
	feed := func(price float64, t int64) {
		for len(out) <= MaxStepBars {
			if price > cur.High && price-cur.Low >= size {
				top := cur.Low + size
				cur.High, cur.Close = top, top
				emit()
				cur = start(t, top)
			} else if price < cur.Low && cur.High-price >= size {
				bot := cur.High - size
				cur.Low, cur.Close = bot, bot
				emit()
				cur = start(t, bot)
			} else {
				cur.High, cur.Low, cur.Close = max(cur.High, price), min(cur.Low, price), price
				return
			}
		}
	}
	for _, b := range bars {
		path := [4]float64{b.Open, b.High, b.Low, b.Close}
		if b.Close >= b.Open {
			path = [4]float64{b.Open, b.Low, b.High, b.Close}
		}
		for _, p := range path {
			feed(p, b.Time)
		}
		if len(out) > MaxStepBars {
			return nil, size
		}
		cur.Volume += or(b.Volume, 0)
	}
	emit()
	if len(out) > MaxStepBars {
		return nil, size
	}
	return out, size
}

// KagiPoint is one turning point of a Kagi line. Yang is the state of the line that ends
// here: true (thick, green) after it broke the previous high, false (thin, red) after it
// broke the previous low.
type KagiPoint struct {
	Time  int64
	Value float64
	Yang  bool
}

// Kagi finds the turning points of the close, where a turn needs a move of reversal. It
// returns the points and the reversal.
func Kagi(bars []Candle, reversal float64) ([]KagiPoint, float64) {
	if len(bars) < 2 {
		return nil, 0
	}
	reversal, ok := stepSize(bars, reversal, false)
	if !ok {
		return nil, reversal
	}
	var pts []KagiPoint
	times := newStamper()
	dir, extreme, extremeTime, yang := 0, bars[0].Close, bars[0].Time, true
	lastHigh, lastLow := math.Inf(1), math.Inf(-1)
	push := func(t int64, v float64) {
		pts = append(pts, KagiPoint{Time: times.stamp(t), Value: v, Yang: yang})
	}
	push(bars[0].Time, bars[0].Close)
	for _, b := range bars[1:] {
		c := b.Close
		switch {
		case dir >= 0 && c > extreme:
			extreme, extremeTime, dir = c, b.Time, 1
			if c > lastHigh {
				yang = true
			}
		case dir <= 0 && c < extreme:
			extreme, extremeTime, dir = c, b.Time, -1
			if c < lastLow {
				yang = false
			}
		case dir == 1 && extreme-c >= reversal:
			push(extremeTime, extreme)
			lastHigh = extreme
			extreme, extremeTime, dir = c, b.Time, -1
			if c < lastLow {
				yang = false
			}
		case dir == -1 && c-extreme >= reversal:
			push(extremeTime, extreme)
			lastLow = extreme
			extreme, extremeTime, dir = c, b.Time, 1
			if c > lastHigh {
				yang = true
			}
		}
	}
	push(extremeTime, extreme)
	return pts, reversal
}

// PFColumn is one point & figure column: Xs from Lo up to Hi, or Os from Hi down to Lo.
// Boxes counts both ends.
type PFColumn struct {
	Time   int64
	Up     bool
	Lo, Hi float64
	Boxes  int
}

// PointFigure builds point & figure columns from closes. A turn needs reversal boxes
// (usually 3). It returns the columns and the box size.
func PointFigure(bars []Candle, box float64, reversal int) ([]PFColumn, float64) {
	if len(bars) < 2 {
		return nil, 0
	}
	box, ok := stepSize(bars, box, false)
	if !ok {
		return nil, box
	}
	fl := func(v float64) float64 { return float64(math.Floor(v/box+1e-9) * box) }
	ce := func(v float64) float64 { return float64(math.Ceil(v/box-1e-9) * box) }
	turn := float64(float64(reversal) * box)
	base := fl(bars[0].Close)
	var cols []PFColumn
	for _, b := range bars {
		c := b.Close
		if len(cols) == 0 {
			if c >= base+box {
				cols = append(cols, PFColumn{Up: true, Lo: base, Hi: fl(c), Time: b.Time})
			} else if c <= base-box {
				cols = append(cols, PFColumn{Hi: base, Lo: ce(c), Time: b.Time})
			}
			continue
		}
		col := &cols[len(cols)-1]
		if col.Up {
			if c >= col.Hi+box {
				col.Hi = fl(c)
			} else if c <= col.Hi-turn {
				cols = append(cols, PFColumn{Hi: col.Hi - box, Lo: ce(c), Time: b.Time})
			}
		} else if c <= col.Lo-box {
			col.Lo = ce(c)
		} else if c >= col.Lo+turn {
			cols = append(cols, PFColumn{Up: true, Lo: col.Lo + box, Hi: fl(c), Time: b.Time})
		}
	}
	times := newStamper()
	for i := range cols {
		k := &cols[i]
		k.Time = times.stamp(k.Time)
		k.Boxes = int(math.Floor((k.Hi-k.Lo)/box+0.5)) + 1 // Math.round; math.Round differs on negative halves
	}
	return cols, box
}

// PFCandles gives each column as one candle spanning it: X columns close at the top, O
// columns at the bottom.
func PFCandles(cols []PFColumn) []Candle {
	out := make([]Candle, len(cols))
	for i, k := range cols {
		out[i] = Candle{Time: k.Time, Open: k.Hi, Close: k.Lo, High: k.Hi, Low: k.Lo}
		if k.Up {
			out[i].Open, out[i].Close = k.Lo, k.Hi
		}
	}
	return out
}
