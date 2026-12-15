package chart

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// Compare series are other symbols drawn on the chart: as a line from each bar's close, 2 dp wide by default,
// solid, with no price line and with its last value's label on its price scale in its colour (measurements
// 31.5). They reuse the studies' line renderer and panes. A compare's value at a chart bar is the close of
// its last bar that opened at or before that bar's time; there is none before its first bar, and none when
// that bar is a whole bar step or more older than the chart bar, so that a stock's nights and weekends show
// gaps on a crypto chart and not a flat line (P).

// CompareScale is where a compare series is drawn.
type CompareScale uint8

const (
	ComparePercent CompareScale = iota // Same % scale: the price pane's scale shows percent, each series its own change
	ComparePrice                       // New price scale: its own scale on the pane's left
	ComparePane                        // New pane: a pane of its own under the price pane
)

// CompareSeries is a symbol compared on the chart.
type CompareSeries struct {
	Symbol string          // what the legend says
	Bars   []series.Candle // its own bars, on the chart's interval
	Color  color.NRGBA
	Width  float32 // dp; 0 is the default, 2
	Scale  CompareScale
	Hidden bool
	Err    string // a failed load, which the legend row says
}

// compareWidth is a compare's line width when Width is 0, in dp (measurements 31.5).
const compareWidth = 2

// comparePrefix starts the legend target and pane owner of a compare, before its symbol: no study's ID has it.
const comparePrefix = "\x00compare:"

// comparePaneBase is the Study.Pane number of the first compare's pane of its own: above any study's, so that
// the compares' panes come after the indicators' panes, as a new pane does on TradingView.
const comparePaneBase = 1 << 20

// cmpState is what the chart keeps of a compare.
type cmpState struct {
	vals []float64 // its value at each display bar, NaN where it has none
	dec  int       // how many decimals its prices have
	// Per frame: its base, the value at the first bar in view that has one, and for Same % scale its values
	// in the chart's own prices, which the price pane's percent scale turns into the compare's change.
	base   float64
	baseOK bool
	drawn  []float64
}

// compareAt is what the aligned values were made from.
type compareAt struct {
	data, ver uint64
	ok        bool
}

// SetCompares replaces the chart's compare series; ver changes when they do. The chart takes ownership of cs
// and their bars. With any of them on ComparePercent the price scale is in percent mode while it lasts, as
// the browser does; the mode before comes back when none is left.
func (c *Chart) SetCompares(cs []CompareSeries, ver uint64) {
	c.compares, c.cmpVer = cs, ver
	c.cmp = resize(c.cmp, len(cs))
	for k := range cs {
		dec, ok := series.Decimals(cs[k].Symbol, cs[k].Bars)
		if !ok {
			dec = 2
			if n := len(cs[k].Bars); n > 0 {
				dec = scale.Precision(cs[k].Bars[n-1].Close)
			}
		}
		c.cmp[k].dec = dec
	}
	c.cmpAt = compareAt{}
	percent := false
	for k := range cs {
		percent = percent || cs[k].Scale == ComparePercent
	}
	switch {
	case percent && !c.cmpPercent:
		c.cmpPercent, c.cmpMode = true, c.mode
		c.SetMode(scale.Percent)
	case !percent && c.cmpPercent:
		c.cmpPercent = false
		if c.mode == scale.Percent { // another one is what the user picked since
			c.SetMode(c.cmpMode)
		}
	}
	if len(cs) == 0 {
		c.leftW = 0
	}
}

// Compares is the chart's compare series, for reading only.
func (c *Chart) Compares() []CompareSeries { return c.compares }

// CompareValue is the value of the compare of symbol sym at display bar bar, in its own prices, as the last
// frame aligned it: none when it has no bar there, and for a symbol that isn't compared. In replay the display
// bars end at the cut, and so do these.
func (c *Chart) CompareValue(sym string, bar int) (float64, bool) {
	for k := range c.compares {
		if c.compares[k].Symbol != sym {
			continue
		}
		c.alignCompares()
		if vs := c.cmp[k].vals; bar >= 0 && bar < len(vs) && finite(vs[bar]) {
			return vs[bar], true
		}
	}
	return 0, false
}

// alignCompares makes each compare's values at the display bars, when the bars or the compares changed.
func (c *Chart) alignCompares() {
	at := compareAt{data: c.dataVer, ver: c.cmpVer, ok: true}
	if c.cmpAt == at {
		return
	}
	c.cmpAt = at
	bars := c.disp.bars
	// In replay nothing may show a price from after the moment. With a forming bar the moment is somewhere in the
	// bar at End, so a compare bar that reaches past End has only its open; with whole bars the moment is the
	// close of the bar at End, and a compare bar that reaches past it, one of a coarser interval than the
	// chart's, has only its open too.
	inReplay, until := c.replay != nil, int64(0)
	if inReplay {
		until = c.replay.End
		if c.replay.Forming == nil {
			until += c.tf.Seconds
		}
	}
	for k := range c.compares {
		cb := c.compares[k].Bars
		st := &c.cmp[k]
		st.vals = resize(st.vals, len(bars))
		step := int64(0) // its bars' step: the least time between two of them
		for j := 1; j < len(cb); j++ {
			if d := cb[j].Time - cb[j-1].Time; d > 0 && (step == 0 || d < step) {
				step = d
			}
		}
		if step == 0 {
			step = c.tf.Seconds
		}
		j := -1
		for i := range bars {
			t := bars[i].Time
			for j+1 < len(cb) && cb[j+1].Time <= t {
				j++
			}
			v := nan
			if j >= 0 && (step <= 0 || t-cb[j].Time < step) {
				v = cb[j].Close
				if inReplay && cb[j].Time+step > until {
					v = cb[j].Open
				}
			}
			st.vals[i] = v
		}
	}
}

// drawnCompare is whether compare k is drawn: neither hidden nor failed.
func (c *Chart) drawnCompare(k int) bool {
	return !c.compares[k].Hidden && c.compares[k].Err == ""
}

// comparePane is the pane compare k is drawn in, as Study.Pane numbers them.
func (c *Chart) comparePane(k int) int {
	if c.compares[k].Scale == ComparePane {
		return comparePaneBase + k
	}
	return 0
}

// compareFrame works out each compare's base in f's view, and the values Same % scale draws. Base is the first
// value at a bar in view, the compare's own close there (measurements 31.5).
func (c *Chart) compareFrame(f *frame) {
	if len(c.compares) == 0 {
		return
	}
	c.alignCompares()
	main, mainOK := c.baseIn(f.lo, f.hi)
	for k := range c.compares {
		st := &c.cmp[k]
		st.base, st.baseOK = 0, false
		for i := max(f.lo, 0); i <= min(f.hi, len(st.vals)-1); i++ {
			if v := st.vals[i]; finite(v) {
				st.base, st.baseOK = v, v != 0
				break
			}
		}
		if c.compares[k].Scale != ComparePercent {
			continue
		}
		st.drawn = resize(st.drawn, len(st.vals))
		for i, v := range st.vals {
			st.drawn[i] = nan
			if st.baseOK && mainOK {
				st.drawn[i] = v * main / st.base
			}
		}
	}
}

// compareValues is the values of compare k as its scale has them: Same % scale's in the chart's prices,
// the others' in their own.
func (c *Chart) compareValues(k int) []float64 {
	if c.compares[k].Scale == ComparePercent {
		return c.cmp[k].drawn
	}
	return c.cmp[k].vals
}

// compareSeries is compare k as a study's line.
func (c *Chart) compareSeries(k int) Series {
	cs := &c.compares[k]
	w := cs.Width
	if w == 0 {
		w = compareWidth
	}
	return Series{Kind: LineSeries, Label: cs.Symbol, Color: cs.Color, Width: w, Values: c.compareValues(k)}
}

// compareSpan widens lo..hi to the values in f's view of the compares drawn on pane with its scale: Same %
// scale's on the price pane, and a compare's own pane. A compare on a price scale of its own has its own range.
func (c *Chart) compareSpan(f *frame, pane int, lo, hi float64) (float64, float64) {
	_, right := f.view.Strict()
	for k := range c.compares {
		if !c.drawnCompare(k) || c.comparePane(k) != pane || c.compares[k].Scale == ComparePrice {
			continue
		}
		vs := c.compareValues(k)
		n := f.values(len(vs))
		for _, v := range vs[min(max(f.lo, 0), n):min(right+1, n)] {
			if finite(v) {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
		}
	}
	return lo, hi
}

// leftScale fits the scale of the compares on a price scale of their own to their values in f's view: one
// scale on the left for all of them (P: TradingView gives each its own). It is false without one that has
// values there.
func (c *Chart) leftScale(f *frame) bool {
	f.left, f.leftTicks = scale.PriceScale{}, nil
	lo, hi := math.Inf(1), math.Inf(-1)
	_, right := f.view.Strict()
	dec := -1
	for k := range c.compares {
		if !c.drawnCompare(k) || c.compares[k].Scale != ComparePrice {
			continue
		}
		if dec < 0 {
			dec = c.cmp[k].dec
		}
		vs := c.cmp[k].vals
		n := f.values(len(vs))
		for _, v := range vs[min(max(f.lo, 0), n):min(right+1, n)] {
			if finite(v) {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
		}
	}
	if lo > hi {
		return false
	}
	minMove := scale.MinMove(dec)
	f.left = scale.NewPriceScaleIn(f.plotH, lo, hi, minMove, scale.Conv{Fixed: true, Decimals: dec}, false)
	m := c.margins()
	f.left.MarginTop, f.left.MarginBot = m.Top, m.Bottom
	f.leftTicks = f.left.Ticks(fontSize, minMove)
	return true
}

// hasLeftScale is whether a compare is on a price scale of its own, which the left axis is for.
func (c *Chart) hasLeftScale() bool {
	for k := range c.compares {
		if c.compares[k].Scale == ComparePrice {
			return true
		}
	}
	return false
}

// drawCompares draws the compares on pane, after its studies: Same % scale's with the price pane's scale, a
// new price scale's with the left one, a new pane's with its pane's.
func (c *Chart) drawCompares(ops *op.Ops, f *frame, pane int) {
	for k := range c.compares {
		if !c.drawnCompare(k) || c.comparePane(k) != pane {
			continue
		}
		s := c.compareSeries(k)
		g := f
		if c.compares[k].Scale == ComparePrice {
			if f.left == (scale.PriceScale{}) {
				continue
			}
			h := *f
			h.ps = f.left
			g = &h
		}
		c.studyLine(ops, g, &s)
		c.batch.compareLines++
	}
}

// compareTags appends a tag with the last value in view of each compare drawn on pane with the scale ps, which
// is h dp high: in its colour, and with its symbol's name before the value when SymbolLabels is on (P). p is
// the pane for a compare in its own pane, nil on the price pane. The left scale's tags are leftTags'.
func (c *Chart) compareTags(f *frame, pane int, h float64, ps *scale.PriceScale, p *paneFrame, dst []axisTag) []axisTag {
	for k := range c.compares {
		if !c.drawnCompare(k) || c.comparePane(k) != pane || c.compares[k].Scale == ComparePrice {
			continue
		}
		dst = c.compareTag(f, k, h, ps, p, dst)
	}
	return dst
}

// compareTag appends compare k's tag, if it has a value in view.
func (c *Chart) compareTag(f *frame, k int, h float64, ps *scale.PriceScale, p *paneFrame, dst []axisTag) []axisTag {
	vs := c.compareValues(k)
	for at := min(f.hi, f.values(len(vs))-1); at >= f.lo; at-- {
		v := vs[at]
		if !finite(v) {
			continue
		}
		if py := ps.Y(v); py > -tagHalf && py < h+tagHalf {
			label := ps.Conv.ValueLabel(v)
			if p != nil {
				label = scale.FormatFixed(v, c.cmp[k].dec)
			}
			if c.SymbolLabels {
				label = compareName(c.compares[k].Symbol) + " " + label
			}
			dst = append(dst, axisTag{y: intoPane(py, h), label: label, col: c.compares[k].Color, at: py})
		}
		break
	}
	return dst
}

// compareName and compareExchange are a symbol's name and its exchange: "MSFT" and "NASDAQ" of "NASDAQ:MSFT".
// TradeCraft has no descriptions of symbols, so the name is the ticker.
func compareName(symbol string) string {
	if _, name, ok := strings.Cut(symbol, ":"); ok {
		return name
	}
	return symbol
}

func compareExchange(symbol string) string {
	if exch, _, ok := strings.Cut(symbol, ":"); ok {
		return exch
	}
	return ""
}

// formatChange is a compare's change as its legend row writes it: two decimals, a percent sign, U+2212 for a
// minus and no plus (measurements 31.6).
func formatChange(v float64) string {
	s := strconv.FormatFloat(math.Abs(v), 'f', 2, 64)
	if v < 0 && s != "0.00" {
		s = "−" + s
	}
	return s + "%"
}

// compareParts appends what compare k's legend row says at display bar bar: its name and exchange in the
// legend's colour, then in its own colour its change from its 0% to that bar on Same % scale, and on a scale or
// in a pane of its own its price and the change from its value before (measurements 31.6). pointed is whether a
// pointer is on the bar: then the row has "—" where the compare has no value, and otherwise its last one up to
// bar. A failed compare has its error.
func (c *Chart) compareParts(dst []legendPart, k, bar int, pointed bool) []legendPart {
	th := &c.Theme
	cs := &c.compares[k]
	part := func(str string, col color.NRGBA) legendPart {
		return legendPart{text: str, col: col, size: legendText, weight: font.Normal}
	}
	col := th.Legend
	if cs.Hidden {
		col = th.LegendOff
	}
	dst = append(dst, part(compareName(cs.Symbol), col))
	if ex := compareExchange(cs.Symbol); ex != "" {
		dst = append(dst, part(ex, col))
	}
	if cs.Err != "" {
		return append(dst, part(cs.Err, th.Down))
	}
	if cs.Hidden {
		return dst
	}
	value := func(s string) {
		p := part(s, withAlpha(cs.Color, 255))
		p.perBar = true
		dst = append(dst, p)
	}
	st := &c.cmp[k]
	at := min(bar, len(st.vals)-1)
	if !pointed {
		at = lastFinite(st.vals, at)
	}
	switch {
	case at < 0 || !finite(st.vals[at]):
		value("—")
	case cs.Scale != ComparePercent:
		conv := scale.Conv{Fixed: true, Decimals: st.dec}
		value(conv.PriceLabel(st.vals[at]))
		if p := lastFinite(st.vals, at-1); p >= 0 {
			if change := conv.FormatChange(st.vals[p], st.vals[at]); change != "" {
				value(change)
			}
		}
	case !st.baseOK:
		value("—")
	default:
		value(formatChange((st.vals[at] - st.base) / st.base * 100))
	}
	return dst
}

// lastFinite is the last of vs up to i that is a number, or -1.
func lastFinite(vs []float64, i int) int {
	for i >= 0 && !finite(vs[i]) {
		i--
	}
	return i
}

// compareOf is the index of the compare of a legend target's study, or -1.
func (c *Chart) compareOf(study string) int {
	sym, ok := strings.CutPrefix(study, comparePrefix)
	if !ok {
		return -1
	}
	for k := range c.compares {
		if c.compares[k].Symbol == sym {
			return k
		}
	}
	return -1
}
