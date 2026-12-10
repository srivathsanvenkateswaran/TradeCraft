package drawings

import (
	"math"
	"strconv"
	"strings"
)

// A Long or Short position is saved as two points and a target: the first point is the entry's price on the
// box's left edge, the second the stop's price on its right edge, and `target` the target's price (schema
// v2). The browser draws the stop as far from the entry as the second point is, on its side, and a target it
// doesn't find as `rr` times that risk from the entry, or twice it (web/js/drawings.js positionLevels).

// Levels is a position's prices and edges.
type Levels struct {
	Dir                 float64 // 1 long, -1 short
	Entry, Stop, Target float64
	Left, Right         float64 // times
	RR                  float64 // |Target − Entry| / |Entry − Stop|, 0 without a risk
}

// LevelsOf is d's levels, as the browser reads them: the stop on its side of the entry whichever side the
// second point is on, with a risk of 1% of the entry when the second point is on it; the target saved, or
// else `rr` times the risk from the entry, or twice it without a saved rr other than 0. The box reaches from
// the earlier of the two points' times to the later. RR is the ratio of the levels, not the saved rr.
func LevelsOf(d *Drawing) Levels {
	lv := Levels{Dir: 1}
	if d.Info != nil && d.Info.ID == "short" {
		lv.Dir = -1
	}
	if len(d.Points) < 2 {
		return lv
	}
	a, b := d.Points[0], d.Points[1]
	risk := math.Abs(a.Price - b.Price)
	if risk == 0 {
		risk = math.Abs(a.Price) * 0.01
	}
	lv.Entry, lv.Stop = a.Price, a.Price-lv.Dir*risk
	if t := d.Raw.Target; t != nil && finite(*t) {
		lv.Target = *t
	} else {
		rr := 2.0
		if r := d.Raw.RR; r != nil && finite(*r) && *r != 0 {
			rr = *r
		}
		lv.Target = lv.Entry + lv.Dir*risk*rr
	}
	lv.Left, lv.Right = math.Min(a.Time, b.Time), math.Max(a.Time, b.Time)
	lv.RR = ratioOf(lv)
	return lv
}

// ratioOf is the reward to risk of lv's prices, 0 without a risk, to ten decimals: target and stop the same
// distance from an entry that isn't a round number are a ratio of 1, not 0.9999999999999998.
func ratioOf(lv Levels) float64 {
	risk := math.Abs(lv.Entry - lv.Stop)
	if !(risk > 0) {
		return 0
	}
	r := math.Round(math.Abs(lv.Target-lv.Entry)/risk*1e10) / 1e10
	if !finite(r) {
		return 0
	}
	return r
}

// The default box (measurements 25.6): target and stop each 20% of the price range of the bars in view from
// the entry, and 15% of the pane's width on whole bars.
const (
	defaultRangeShare = 0.2
	defaultWidthShare = 0.15
	minStepsAway      = 10 // (P): the least distance of the default box, in price steps
)

// DefaultPosition is the box one click at `at` gives: the entry at the click's price on its bar, which is
// the left edge; target and stop the same price distance from it, 20% of the range from the lowest low to
// the highest high of the bars wholly in view, rounded to the price step and at least ten steps; and the
// right edge 15% of the pane's width further, rounded to whole bars and at least one. The distance doesn't
// depend on how the price scale is stretched (25.6).
func DefaultPosition(sp Space, at Point, dir float64) Levels {
	step := priceStep(sp)
	lo, hi := math.Inf(1), math.Inf(-1)
	first, last := sp.Visible()
	for i := first; i <= last; i++ {
		b, ok := sp.Bar(i)
		if !ok {
			continue
		}
		if finite(b.High) {
			hi = math.Max(hi, b.High)
		}
		if finite(b.Low) {
			lo = math.Min(lo, b.Low)
		}
	}
	dist := 0.0
	if hi >= lo {
		dist = roundTo(defaultRangeShare*(hi-lo), step)
	}
	dist = math.Max(dist, minStepsAway*step)

	bars := 1.0
	if s := sp.BarSpacing(); s > 0 {
		bars = math.Max(1, math.Round(defaultWidthShare*sp.Size().X/s))
	}
	right := at.Time
	axis := sp.Axis()
	if i, ok := axis.Index(at.Time); ok {
		if t, ok := axis.Time(math.Round(i) + bars); ok {
			right = t
		}
	}
	lv := Levels{Dir: dir, Entry: at.Price, Stop: at.Price - dir*dist, Target: at.Price + dir*dist, Left: at.Time, Right: right}
	if sp.LogScale() {
		lv = aboveZero(lv, step)
	}
	lv.RR = ratioOf(lv)
	return lv
}

// aboveZero is lv with a long's stop and a short's target at least a price step above 0 (P), for a log
// scale: a fifth of a range that spans more than six times its low puts them below 0 under a low entry,
// where a log scale's price label reads a loss of hundreds of percent. A linear scale draws a level below 0
// as any other, and the box stays 1:1 there. An entry less than two steps above 0 has no room for both
// rules, and the level stays where it is, a step or more on its side of the entry.
func aboveZero(lv Levels, step float64) Levels {
	if !(lv.Entry >= 2*step) {
		return lv
	}
	below := &lv.Stop
	if lv.Dir < 0 {
		below = &lv.Target
	}
	if *below < step {
		*below = step
	}
	return lv
}

// priceStep is the space's price step, or 0.01 when it has none (P).
func priceStep(sp Space) float64 {
	if s := sp.MinMove(); s > 0 && finite(s) {
		return s
	}
	return 0.01
}

// roundTo is v to the nearest multiple of step, as the nearest float to its decimal: 9,312.56, not
// 9,312.560000000001.
func roundTo(v, step float64) float64 {
	if !(step > 0) || !finite(v) {
		return v
	}
	r := math.Round(v/step) * step
	s := strconv.FormatFloat(step, 'f', -1, 64)
	decimals := 0
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		decimals = len(s) - dot - 1
	}
	if f, err := strconv.ParseFloat(strconv.FormatFloat(r, 'f', decimals, 64), 64); err == nil {
		return f
	}
	return r
}

// writeLevels writes lv to d: the entry on the left edge, the stop on the right edge, the target, and rr as
// the ratio of the three. It is false, leaving d as it was, for a level or an edge that isn't finite.
func writeLevels(d *Drawing, lv Levels) bool {
	for _, v := range []float64{lv.Entry, lv.Stop, lv.Target, lv.Left, lv.Right} {
		if !finite(v) {
			return false
		}
	}
	if !d.SetPoints([]Point{{lv.Left, lv.Entry}, {lv.Right, lv.Stop}}) {
		return false
	}
	d.Raw.Target, d.Raw.RR = new(lv.Target), new(ratioOf(lv))
	return true
}

// SetLevels writes lv to d as writeLevels does, after keeping the stop and the target each at least a price
// step from the entry on its side (measurements 30.4: dragged past the entry, each stopped one tick from
// it), on a log scale a long's stop and a short's target above 0 (aboveZero, (P)), and the right edge at
// least a bar right of the left edge (P). The direction is d's tool's. rr is the ratio of the levels written.
// It is false, leaving d as it was, for a level or an edge that isn't finite.
func SetLevels(d *Drawing, sp Space, lv Levels) bool {
	lv.Dir = LevelsOf(d).Dir
	step := priceStep(sp)
	if lv.Dir*(lv.Entry-lv.Stop) < step {
		lv.Stop = beyond(lv.Entry, -lv.Dir*step)
	}
	if lv.Dir*(lv.Target-lv.Entry) < step {
		lv.Target = beyond(lv.Entry, lv.Dir*step)
	}
	if sp.LogScale() {
		lv = aboveZero(lv, step)
	}
	lv.Right = atLeastABarRight(sp.Axis(), lv.Left, lv.Right)
	return writeLevels(d, lv)
}

// beyond is p + by, or the next double past p that way when the sum rounds back to p: at 1e15 the doubles
// are 0.125 apart, and 1e15 − 0.01 is 1e15.
func beyond(p, by float64) float64 {
	q := p + by
	if q == p && by != 0 {
		q = math.Nextafter(p, math.Copysign(math.Inf(1), by))
	}
	return q
}

// atLeastABarRight is right, or the time of the bar after left's when right is on left's bar or before it.
func atLeastABarRight(axis Axis, left, right float64) float64 {
	l, okL := axis.Index(left)
	r, okR := axis.Index(right)
	if okL && okR && r < l+1 {
		if t, ok := axis.Time(l + 1); ok {
			return t
		}
	}
	return right
}

// atLeastABarLeft is left, or the time of the bar before right's when left is on right's bar or after it.
func atLeastABarLeft(axis Axis, left, right float64) float64 {
	l, okL := axis.Index(left)
	r, okR := axis.Index(right)
	if okL && okR && l > r-1 {
		if t, ok := axis.Time(r - 1); ok {
			return t
		}
	}
	return left
}

// Account is a position's inputs with the dialog's defaults for what isn't saved.
type Account struct {
	Size, LotSize, Risk, Leverage float64
	RiskIsMoney                   bool // Risk is money, not a percent of Size
	QtyDecimals                   int
}

// The Inputs tab's defaults (25.4): Account size 1000, Lot size 1, Risk 25 %. The quantity is printed with
// three decimals while QTY precision is "Default" (25.6: "Qty: 0.027", 30.4: "161.183"). The leverage is
// 10,000 (P): the field's default wasn't read, and 10,000 is what 30.4's capped "Qty: 161.183" at an entry
// of 62,041.16 gives (1000 · 10,000 / 62,041.16); 25.6's 0.027 at 65,260 needs a leverage above 1.75.
// 10,000 is also the square of a 0.01-tick symbol's price scale, so the factor may not be the Leverage field
// at all: reading the field's default and repeating 30.4's one-tick stop on a symbol with another tick size
// (FX at 0.00001) is still open.
const (
	defaultAccountSize = 1000
	defaultLotSize     = 1
	defaultRisk        = 25
	defaultLeverage    = 10000
	defaultQtyDecimals = 3
)

// AccountOf is d's inputs with the defaults for what isn't saved or isn't finite. A quantity precision of 0
// or less is "Default", as the dialog reads an absent one.
func AccountOf(d *Drawing) Account {
	a := Account{Size: defaultAccountSize, LotSize: defaultLotSize, Risk: defaultRisk, Leverage: defaultLeverage,
		QtyDecimals: defaultQtyDecimals}
	in := d.Raw.Inputs
	if in == nil {
		return a
	}
	read := func(dst *float64, v *float64) {
		if v != nil && finite(*v) {
			*dst = *v
		}
	}
	read(&a.Size, in.AccountSize)
	read(&a.LotSize, in.LotSize)
	read(&a.Risk, in.Risk)
	read(&a.Leverage, in.Leverage)
	a.RiskIsMoney = in.RiskUnit != nil && *in.RiskUnit == "money"
	if p := in.QtyPrecision; p != nil && finite(*p) && *p >= 1 {
		a.QtyDecimals = int(math.Min(math.Round(*p), 16))
	}
	return a
}

// Sums is what the labels print.
type Sums struct {
	TargetDistance, StopDistance float64
	TargetPercent, StopPercent   float64 // of the entry
	TargetTicks, StopTicks       int64
	RiskMoney, Qty               float64
	AmountAtTarget, AmountAtStop float64
	PnL                          float64 // a price distance, less than 0 for a loss
	Closed, Gain                 bool
	From, To                     int // the bars of the trace; To < From without one
}

// SumsOf is lv's sums with the account a in sp (measurements 25.6, 30.4). The risk in money is Risk percent
// of Size, or Risk itself in money. Qty is TradingView's (its post "Leverage in Long and Short Position
// tools", measurements 30.4): the smaller of what the risk buys, RiskMoney / (StopDistance · LotSize), and
// what the leverage allows, Size · Leverage / Entry / LotSize, with a point value of 1. The amounts are the
// account after Qty lots lose the stop's distance and after they win the target's. A sum that would divide
// by zero is 0.
//
// The result counts only the bars from the left edge's bar to the right edge's, and the last bar st has
// (Look.LastIndex) when the right edge is past it. The trace starts on the first of them whose low and high
// hold the entry, or that gapped through it from the bar before, where the price reached it (25.6: "from the
// bar where price first left the entry"; (P) for the gap and for the bars before it, which count for
// nothing). It runs to the first bar from there on, that one included (P), whose high (low, for a short)
// reached the target or whose low (high) reached the stop: the position is closed there at that level's
// distance, and a bar that reached both closes at the stop (P). Without one it is open, and the result is
// the close of the trace's last bar less the entry, the other way round for a short. A position whose left
// edge is past the last bar, or whose entry the price never reached, has no trace (To < From) and a result
// of 0.
func SumsOf(sp Space, lv Levels, a Account, st Look) Sums {
	s := Sums{TargetDistance: math.Abs(lv.Target - lv.Entry), StopDistance: math.Abs(lv.Entry - lv.Stop)}
	if e := math.Abs(lv.Entry); e > 0 {
		s.TargetPercent, s.StopPercent = s.TargetDistance/e*100, s.StopDistance/e*100
	}
	step := priceStep(sp)
	s.TargetTicks, s.StopTicks = int64(math.Round(s.TargetDistance/step)), int64(math.Round(s.StopDistance/step))
	s.RiskMoney = a.Size * a.Risk / 100
	if a.RiskIsMoney {
		s.RiskMoney = a.Risk
	}
	byRisk := s.RiskMoney / (s.StopDistance * a.LotSize)
	byLeverage := a.Size * a.Leverage / math.Abs(lv.Entry) / a.LotSize
	s.Qty = finiteOr0(math.Min(byRisk, byLeverage))
	s.AmountAtStop = finiteOr0(a.Size - s.Qty*a.LotSize*s.StopDistance)
	s.AmountAtTarget = finiteOr0(a.Size + s.Qty*a.LotSize*s.TargetDistance)

	s.From, s.To = -1, -2
	axis := sp.Axis()
	l, okL := axis.Index(lv.Left)
	r, okR := axis.Index(lv.Right)
	if !okL || !okR || st.LastIndex < 0 || int(l) > st.LastIndex {
		s.Gain = true
		return s
	}
	end := min(int(r), st.LastIndex)
	from, side := -1, 0 // side: 1 while the bars are above the entry, -1 while under it
	for i := max(int(l), 0); i <= end && from < 0; i++ {
		b, ok := sp.Bar(i)
		if !ok || !finite(b.Low) || !finite(b.High) {
			continue
		}
		now := 0
		switch {
		case b.Low > lv.Entry:
			now = 1
		case b.High < lv.Entry:
			now = -1
		}
		if now == 0 || side != 0 && now != side { // it holds the entry, or gapped through it
			from = i
		}
		side = now
	}
	if from < 0 { // the price never reached the entry inside the box
		s.Gain = true
		return s
	}
	s.From = from
	for i := s.From; i <= end; i++ {
		b, ok := sp.Bar(i)
		if !ok {
			continue
		}
		won := finite(b.High) && b.High >= lv.Target
		stopped := finite(b.Low) && b.Low <= lv.Stop
		if lv.Dir < 0 {
			won, stopped = finite(b.Low) && b.Low <= lv.Target, finite(b.High) && b.High >= lv.Stop
		}
		if stopped || won {
			s.Closed, s.Gain, s.To = true, !stopped, i
			s.PnL = s.TargetDistance
			if stopped {
				s.PnL = -s.StopDistance
			}
			return s
		}
	}
	s.To = end
	if b, ok := sp.Bar(end); ok && finite(b.Close) {
		s.PnL = lv.Dir * (b.Close - lv.Entry)
	}
	s.Gain = s.PnL >= 0
	return s
}

func finiteOr0(v float64) float64 {
	if !finite(v) {
		return 0
	}
	return v
}

// lines is what the labels print: the target's, the stop's, and the result's two (25.6): "Target: 9,312.56
// (14.270%) 931,256, Amount: 1250", "Stop: …", "Open PnL: 1,346.71, Qty: 0.027" or "Closed PnL: −9,312.56,
// Qty: 0.027", and "Risk/reward ratio: 1". A position with no trace yet reads "Open PnL: 0" (P).
func (s Sums) lines(sp Space, lv Levels, a Account) []string {
	level := func(name string, dist, pct float64, ticks int64, amount float64) string {
		return name + ": " + sp.PriceText(dist) + " (" + strconv.FormatFloat(pct, 'f', 3, 64) + "%) " + groupThousands(strconv.FormatInt(ticks, 10)) +
			", Amount: " + amountText(amount)
	}
	result := "Open PnL: "
	if s.Closed {
		result = "Closed PnL: "
	}
	if s.To < s.From {
		result += "0"
	} else {
		result += sp.PriceText(s.PnL)
	}
	return []string{
		level("Target", s.TargetDistance, s.TargetPercent, s.TargetTicks, s.AmountAtTarget),
		level("Stop", s.StopDistance, s.StopPercent, s.StopTicks, s.AmountAtStop),
		result + ", Qty: " + strconv.FormatFloat(s.Qty, 'f', a.QtyDecimals, 64),
		"Risk/reward ratio: " + trimmed(lv.RR, 2),
	}
}

// amountText is an amount of the account with up to two decimals and no trailing zeros, without thousands
// separators, as TradingView prints it ("Amount: 1250", "Amount: 998.39"), with U+2212 below zero.
func amountText(v float64) string { return withMinus(trimmed(v, 2)) }

// trimmed is v with up to n decimals and no trailing zeros: "1", "1.33", "2.5".
func trimmed(v float64, n int) string {
	t := strconv.FormatFloat(v, 'f', n, 64)
	if strings.IndexByte(t, '.') >= 0 {
		t = strings.TrimRight(strings.TrimRight(t, "0"), ".")
	}
	if t == "-0" {
		t = "0"
	}
	return t
}

// isPosition is whether the tool is Long or Short position.
func isPosition(id string) bool { return id == "long" || id == "short" }

// The keys of the Inputs tab's levels (25.4): "points.0.price" is Entry price; "target" and "profitLevel"
// are PROFIT LEVEL's Price and Ticks, and "points.1.price" and "stopLevel" STOP LEVEL's: the target and the
// stop in price, and their distances from the entry in price steps (TradingView's `profitLevel` and
// `stopLevel`, 30.4). Ticks and Price are the same level two ways. Only the prices and rr are saved.

// LevelKeyValue is the value of a level key of a position as it is drawn: a browser's position without a
// target reads the target it is drawn with, and a stop saved on the wrong side the stop it is drawn with.
// It is false for another key or tool.
func LevelKeyValue(d *Drawing, sp Space, key string) (float64, bool) {
	if d.Info == nil || !isPosition(d.Info.ID) || len(d.Points) < 2 {
		return 0, false
	}
	lv := LevelsOf(d)
	step := priceStep(sp)
	switch key {
	case "points.0.price":
		return lv.Entry, true
	case "target":
		return lv.Target, true
	case "points.1.price":
		return lv.Stop, true
	case "profitLevel":
		return math.Round(math.Abs(lv.Target-lv.Entry) / step), true
	case "stopLevel":
		return math.Round(math.Abs(lv.Entry-lv.Stop) / step), true
	}
	return 0, false
}

// SetLevelKey sets a level key of a position to v through SetLevels, clamped as a drag is: the target and
// the stop each a step from the entry on its side. Ticks are taken from the entry on the level's side. A new
// entry takes the target and the stop with it, as TradingView keeps them in ticks from the entry (30.4's
// `profitLevel` and `stopLevel`); the entry's drag keeps their prices instead. rr is written with it. It is false, leaving d as it was, for another key or
// tool and for a v that isn't finite.
func SetLevelKey(d *Drawing, sp Space, key string, v float64) bool {
	if d.Info == nil || !isPosition(d.Info.ID) || len(d.Points) < 2 || !finite(v) {
		return false
	}
	lv := LevelsOf(d)
	step := priceStep(sp)
	switch key {
	case "points.0.price":
		delta := v - lv.Entry
		lv.Entry, lv.Stop, lv.Target = v, lv.Stop+delta, lv.Target+delta
	case "target":
		lv.Target = v
	case "points.1.price":
		lv.Stop = v
	case "profitLevel":
		lv.Target = lv.Entry + lv.Dir*roundTo(v*step, step)
	case "stopLevel":
		lv.Stop = lv.Entry - lv.Dir*roundTo(v*step, step)
	default:
		return false
	}
	return SetLevels(d, sp, lv)
}

// entryBetween is the price p kept a step inside lv's target and stop.
func entryBetween(lv Levels, p, step float64) float64 {
	lo, hi := math.Min(lv.Stop, lv.Target)+step, math.Max(lv.Stop, lv.Target)-step
	return math.Max(lo, math.Min(hi, p))
}
