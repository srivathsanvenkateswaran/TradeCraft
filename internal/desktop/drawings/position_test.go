package drawings

import (
	"math"
	"strings"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The default box of Long and Short position, and a saved position's levels (measurements 25.6, 25.4).

const day = 86400

// viewBars is n daily bars from day 0, each between 50,000 and 60,000, but for the ones extra changes.
func viewBars(n int, extra func(i int, b *series.Candle)) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		bars[i] = series.Candle{Time: int64(i) * day, Open: 55000, High: 60000, Low: 50000, Close: 55000}
		if extra != nil {
			extra(i, &bars[i])
		}
	}
	return bars
}

// widgetSpace is section 25.6's pane: 1144 dp wide, 6 dp a bar, with 300 daily bars of which the last 132
// are in view (the last bar's right edge 792 dp from the pane's left edge, the rest of the pane the future).
// The bars in view reach from 40,000 to 86,562.8, a range of 46,562.8; the bars before them reach further,
// which mustn't count.
func widgetSpace() Linear {
	bars := viewBars(300, func(i int, b *series.Candle) {
		switch {
		case i < 168:
			b.High, b.Low = 150000, 1000
		case i == 200:
			b.High = 86562.8
		case i == 250:
			b.Low = 40000
		}
	})
	return Linear{Bars: bars, StepS: day, Spacing: 6, Right: 132*6 - 3, Top: 100000, PerDp: 100, W: 1144, H: 689, Min: 0.01}
}

// nearly is whether a is b to a millionth.
func nearly(a, b float64) bool { return math.Abs(a-b) <= 1e-6*math.Max(1, math.Abs(b)) }

// One click: the entry at the click, target and stop 20% of the range in view from it, risk/reward 1, and
// a box 15% of the pane wide on whole bars: 171.6 dp at 6 dp a bar is 29 bars.
func TestDefaultPosition(t *testing.T) {
	sp := widgetSpace()
	if first, last := sp.Visible(); first != 168 || last != 299 {
		t.Fatalf("the bars in view are %d to %d", first, last)
	}
	for _, entry := range []float64{65260, 20000, 47015.04} {
		at := Point{250 * day, entry}
		lv := DefaultPosition(sp, at, 1)
		if lv.Dir != 1 || lv.Entry != entry || !nearly(lv.Target-entry, 9312.56) || !nearly(entry-lv.Stop, 9312.56) || lv.RR != 1 {
			t.Errorf("a long at %v: %+v", entry, lv)
		}
		if lv.Left != 250*day || lv.Right != 279*day {
			t.Errorf("a long at %v reaches from day %v to %v, want 250 to 279", entry, lv.Left/day, lv.Right/day)
		}
		lv = DefaultPosition(sp, at, -1)
		if lv.Dir != -1 || !nearly(entry-lv.Target, 9312.56) || !nearly(lv.Stop-entry, 9312.56) || lv.RR != 1 || lv.Right != 279*day {
			t.Errorf("a short at %v: %+v", entry, lv)
		}
	}
}

// Stretching the price scale doesn't change the distance: it is a price.
func TestDefaultDistanceIgnoresTheScalesStretch(t *testing.T) {
	sp := widgetSpace()
	want := DefaultPosition(sp, Point{250 * day, 65260}, 1)
	for _, perDp := range []float64{20, 55.5, 400} {
		sp.PerDp = perDp
		if got := DefaultPosition(sp, Point{250 * day, 65260}, 1); got != want {
			t.Errorf("at %v a dp: %+v, want %+v", perDp, got, want)
		}
	}
}

// Showing more bars does: about 500 bars in view at 2.2 dp a bar, whose range is 56,562.8, give 11,312.56;
// the box is 78 bars wide (171.6 dp).
func TestDefaultDistanceFollowsTheBarsInView(t *testing.T) {
	bars := viewBars(800, func(i int, b *series.Candle) {
		switch {
		case i < 280:
			b.High, b.Low = 150000, 1000
		case i == 300:
			b.Low = 30000
		case i == 700:
			b.High = 86562.8
		}
	})
	sp := Linear{Bars: bars, StepS: day, Spacing: 2.2, Right: 1144 - 1.1, Top: 100000, PerDp: 100, W: 1144, H: 689, Min: 0.01}
	if first, last := sp.Visible(); first != 280 || last != 799 {
		t.Fatalf("the bars in view are %d to %d", first, last)
	}
	lv := DefaultPosition(sp, Point{700 * day, 60000}, 1)
	if !nearly(lv.Target-60000, 11312.56) || !nearly(60000-lv.Stop, 11312.56) || lv.Right != 778*day {
		t.Errorf("%+v", lv)
	}
}

// One bar in view, a flat market, prices near zero, a pane too narrow for a bar: the box still has a height
// of at least ten price steps and a width of at least one bar.
func TestTheDefaultBoxIsNeverEmpty(t *testing.T) {
	flat := viewBars(50, func(_ int, b *series.Candle) { b.Open, b.High, b.Low, b.Close = 0.0005, 0.0005, 0.0005, 0.0005 })
	for name, sp := range map[string]Linear{
		"one bar in view": {Bars: viewBars(50, nil), StepS: day, Spacing: 6, Right: 3, Top: 100000, PerDp: 100, W: 6, H: 600, Min: 0.01},
		"a flat market":   {Bars: flat, StepS: day, Spacing: 6, Right: 297, Top: 0.001, PerDp: 1e-6, W: 600, H: 600, Min: 1e-8},
		"no bar in view":  {Bars: viewBars(50, nil), StepS: day, Spacing: 6, Right: -100, Top: 100000, PerDp: 100, W: 600, H: 600, Min: 0.01},
		"a step of 0":     {Bars: flat, StepS: day, Spacing: 6, Right: 297, Top: 0.001, PerDp: 1e-6, W: 600, H: 600},
	} {
		at := Point{40 * day, sp.Price(300)}
		lv := DefaultPosition(sp, at, 1)
		step := sp.Min
		if step == 0 {
			step = 0.01
		}
		if !(lv.Target-lv.Entry >= 10*step*(1-1e-9)) || !(lv.Entry-lv.Stop >= 10*step*(1-1e-9)) || lv.RR != 1 {
			t.Errorf("%s: %+v, a step of %v", name, lv, step)
		}
		if !(lv.Right >= lv.Left+day) {
			t.Errorf("%s: from %v to %v", name, lv.Left, lv.Right)
		}
		for _, v := range []float64{lv.Entry, lv.Stop, lv.Target, lv.Left, lv.Right, lv.RR} {
			if !finite(v) {
				t.Errorf("%s: %+v", name, lv)
			}
		}
	}
}

// positionOf is a saved position of the tool typ with the points and the target and rr given (nil for
// none), as the browser or the app saved it.
func positionOf(t *testing.T, typ string, entry, corner Point, target, rr *float64) Drawing {
	t.Helper()
	raw := state.Drawing{ID: new("p"), Type: new(typ), Target: target, RR: rr, Points: []state.Point{
		{Time: new(entry.Time), Price: new(entry.Price)}, {Time: new(corner.Time), Price: new(corner.Price)},
	}}
	d, ok := Decode(raw)
	if !ok {
		t.Fatalf("the %s doesn't decode", typ)
	}
	return d
}

// A saved position's levels: the target is `target` when it is saved, else rr times the risk from the
// entry, or twice the risk without rr (the browser's positionLevels). A short's stop is above its entry.
func TestLevelsOf(t *testing.T) {
	entry, corner := Point{10 * 3600, 100}, Point{30 * 3600, 90}
	for _, tc := range []struct {
		name       string
		typ        string
		corner     Point
		target, rr *float64
		want       Levels
	}{
		{"a long with target", "long", corner, new(130.0), new(3.0), Levels{1, 100, 90, 130, 10 * 3600, 30 * 3600, 3}},
		{"a long with rr alone", "long", corner, nil, new(3.5), Levels{1, 100, 90, 135, 10 * 3600, 30 * 3600, 3.5}},
		{"a long with neither", "long", corner, nil, nil, Levels{1, 100, 90, 120, 10 * 3600, 30 * 3600, 2}},
		{"a target whose rr is stale", "long", corner, new(115.0), new(3.0), Levels{1, 100, 90, 115, 10 * 3600, 30 * 3600, 1.5}},
		{"a short", "short", Point{30 * 3600, 110}, nil, nil, Levels{-1, 100, 110, 80, 10 * 3600, 30 * 3600, 2}},
		{"a short with target", "short", Point{30 * 3600, 110}, new(75.0), nil, Levels{-1, 100, 110, 75, 10 * 3600, 30 * 3600, 2.5}},
		// The browser takes a risk of 1% of the entry when the stop is on it (positionLevels).
		{"a stop on the entry", "long", Point{30 * 3600, 100}, nil, nil, Levels{1, 100, 99, 102, 10 * 3600, 30 * 3600, 2}},
		// An rr of 0 is the browser's `d.rr || 2`.
		{"an rr of 0", "long", corner, nil, new(0.0), Levels{1, 100, 90, 120, 10 * 3600, 30 * 3600, 2}},
	} {
		d := positionOf(t, tc.typ, entry, tc.corner, tc.target, tc.rr)
		got := LevelsOf(&d)
		if got.Dir != tc.want.Dir || !nearly(got.Entry, tc.want.Entry) || !nearly(got.Stop, tc.want.Stop) ||
			!nearly(got.Target, tc.want.Target) || got.Left != tc.want.Left || got.Right != tc.want.Right || !nearly(got.RR, tc.want.RR) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// The browser draws the stop entry − dir · |entry − points[1].price|, whichever side the second point is
// on. A long whose second point is above the entry reads its stop as far below it.
func TestLevelsPutAWrongSideStopRight(t *testing.T) {
	d := positionOf(t, "long", Point{10 * 3600, 100}, Point{30 * 3600, 108}, nil, nil)
	if lv := LevelsOf(&d); lv.Stop != 92 || lv.Target != 116 {
		t.Errorf("a long with its second point above: %+v", lv)
	}
	d = positionOf(t, "short", Point{10 * 3600, 100}, Point{30 * 3600, 95}, new(90.0), nil)
	if lv := LevelsOf(&d); lv.Stop != 105 || lv.Target != 90 || lv.RR != 2 {
		t.Errorf("a short with its second point below: %+v", lv)
	}
}

// The account's defaults are the dialog's (25.4): Account size 1000, Lot size 1, Risk 25 %, the quantity with
// three decimals, and a leverage of 10,000, which 30.4's capped quantity implies (TestQtyIsCappedByLeverage).
func TestAccountDefaults(t *testing.T) {
	d := positionOf(t, "long", Point{0, 100}, Point{day, 90}, nil, nil)
	if a := AccountOf(&d); a != (Account{Size: 1000, LotSize: 1, Risk: 25, Leverage: 10000, QtyDecimals: 3}) {
		t.Errorf("%+v", a)
	}
}

// Saved inputs replace the defaults one by one; a "Default" quantity precision (0, or none) is three
// decimals.
func TestAccountReadsInputs(t *testing.T) {
	d, _ := Decode(byID(t, fixture(t), "v2lng0001"))
	if a := AccountOf(&d); a != (Account{Size: 1000, LotSize: 1, Risk: 1, Leverage: 1, QtyDecimals: 2}) {
		t.Errorf("the fixture's long: %+v", a)
	}
	d = positionOf(t, "long", Point{0, 100}, Point{day, 90}, nil, nil)
	d.Raw.Inputs = &state.Inputs{Risk: new(100.0), RiskUnit: new("money"), LotSize: new(2.0), QtyPrecision: new(0.0)}
	if a := AccountOf(&d); a != (Account{Size: 1000, LotSize: 2, Risk: 100, Leverage: 10000, RiskIsMoney: true, QtyDecimals: 3}) {
		t.Errorf("risk in money: %+v", a)
	}
}

// pnlSpace is 25.6's pane over 300 daily bars that all sit on `at` (open, high, low and close), but for
// what bars changes; the last is bar 299.
func pnlSpace(at float64, bars map[int]series.Candle) (Linear, Look) {
	sp := widgetSpace()
	sp.Bars = viewBars(300, func(i int, b *series.Candle) {
		b.Open, b.High, b.Low, b.Close = at, at, at, at
		if c, ok := bars[i]; ok {
			c.Time = b.Time
			*b = c
		}
	})
	return sp, Look{LastIndex: 299, LastClose: sp.Bars[299].Close}
}

// widgetLong is a long from bar `from` to bar `to` with target and stop 9,312.56 from the entry.
func widgetLong(t *testing.T, typ string, entry float64, from, to int) Drawing {
	t.Helper()
	dir := 1.0
	if typ == "short" {
		dir = -1
	}
	return positionOf(t, typ, Point{float64(from) * day, entry}, Point{float64(to) * day, entry - dir*9312.56},
		new(entry+dir*9312.56), new(1.0))
}

// candle is a bar with these prices.
func candle(open, high, low, close float64) series.Candle {
	return series.Candle{Open: open, High: high, Low: low, Close: close}
}

// The labels' sums (25.6): an entry of 65,260 with target and stop 9,312.56 from it is 14.270% of the entry
// and 931,256 steps of 0.01; 25% of 1000 is 250 at risk, which buys 250 / 9,312.56 units; the account is
// 1250 after a win and 750 after a loss.
func TestSums(t *testing.T) {
	sp, look := pnlSpace(65260, nil)
	d := widgetLong(t, "long", 65260, 250, 279)
	s := SumsOf(sp, LevelsOf(&d), AccountOf(&d), look)
	if !nearly(s.TargetDistance, 9312.56) || !nearly(s.StopDistance, 9312.56) || !nearly(s.TargetPercent, 9312.56/65260*100) ||
		!nearly(s.StopPercent, 9312.56/65260*100) || s.TargetTicks != 931256 || s.StopTicks != 931256 || s.RiskMoney != 250 ||
		!nearly(s.Qty, 250/9312.56) || !nearly(s.AmountAtTarget, 1250) || !nearly(s.AmountAtStop, 750) {
		t.Errorf("%+v", s)
	}
}

// With the risk in money it is the risk itself; the lot size divides the quantity and the amounts stay.
func TestSumsWithMoneyRisk(t *testing.T) {
	sp, look := pnlSpace(65260, nil)
	d := widgetLong(t, "long", 65260, 250, 279)
	a := Account{Size: 1000, LotSize: 2, Risk: 100, Leverage: 1, RiskIsMoney: true, QtyDecimals: 3}
	s := SumsOf(sp, LevelsOf(&d), a, look)
	if s.RiskMoney != 100 || !nearly(s.Qty, 100/9312.56/2) || !nearly(s.AmountAtTarget, 1100) || !nearly(s.AmountAtStop, 900) {
		t.Errorf("%+v", s)
	}
}

// No sum divides by zero: a risk of 0, an account of 0, a stop one step from the entry, a lot size of 0, an
// entry of 0. Every number is finite and every label prints one.
func TestSumsNeverDivideByZero(t *testing.T) {
	sp, look := pnlSpace(65260, nil)
	base := Account{Size: 1000, LotSize: 1, Risk: 25, Leverage: 1, QtyDecimals: 3}
	accounts := map[string]Account{"a risk of 0": base, "an account of 0": base, "a lot size of 0": base, "money of 0": base}
	a := accounts["a risk of 0"]
	a.Risk = 0
	accounts["a risk of 0"] = a
	a = base
	a.Size = 0
	accounts["an account of 0"] = a
	a = base
	a.LotSize = 0
	accounts["a lot size of 0"] = a
	a = base
	a.Risk, a.RiskIsMoney = 0, true
	accounts["money of 0"] = a
	levels := map[string]Levels{
		"the default":        {1, 65260, 55947.44, 74572.56, 250 * day, 279 * day, 1},
		"a stop a step away": {1, 65260, 65259.99, 74572.56, 250 * day, 279 * day, 931256},
		"an entry of 0":      {1, 0, -0.01, 0.01, 250 * day, 279 * day, 1},
		"all on one price":   {1, 100, 100, 100, 250 * day, 279 * day, 0},
		"a short on one bar": {-1, 100, 100.01, 99.99, 250 * day, 250 * day, 1},
	}
	for an, a := range accounts {
		for ln, lv := range levels {
			s := SumsOf(sp, lv, a, look)
			for _, v := range []float64{s.TargetDistance, s.StopDistance, s.TargetPercent, s.StopPercent, s.RiskMoney, s.Qty,
				s.AmountAtTarget, s.AmountAtStop, s.PnL} {
				if !finite(v) {
					t.Errorf("%s, %s: %+v", an, ln, s)
					break
				}
			}
			for _, line := range s.lines(sp, lv, a) {
				if strings.Contains(line, "NaN") || strings.Contains(line, "Inf") || strings.Contains(line, "—") {
					t.Errorf("%s, %s: %q", an, ln, line)
				}
			}
		}
	}
}

// Section 30.4: the box's right edge after the last bar, the result is the last close less the entry,
// 48,361.75 − 47,015.04: "Open PnL: 1,346.71".
func TestOpenPnL(t *testing.T) {
	sp, look := pnlSpace(47015.04, map[int]series.Candle{299: candle(47015.04, 48400, 47000, 48361.75)})
	d := widgetLong(t, "long", 47015.04, 290, 319)
	lv := LevelsOf(&d)
	s := SumsOf(sp, lv, AccountOf(&d), look)
	if !nearly(s.PnL, 1346.71) || !s.Gain || s.Closed || s.From != 290 || s.To != 299 {
		t.Errorf("%+v", s)
	}
	if got := s.lines(sp, lv, AccountOf(&d))[2]; got != "Open PnL: 1,346.71, Qty: 0.027" {
		t.Errorf("the middle label reads %q", got)
	}
}

// Section 30.4: with the right edge on bar 169, before the last bar, that bar's close counts, though the
// target was reached at bar 188, after the box: "Open PnL: 782.48". (The section gives bar 169's close as
// 62,824, which less the entry 62,041.16 is 782.84; the label read 782.48, which is a close of 62,823.64.
// The test keeps the label's number.)
func TestOpenPnLAtTheRightEdge(t *testing.T) {
	sp, look := pnlSpace(62041.16, map[int]series.Candle{
		169: candle(62041.16, 62900, 62000, 62823.64),
		188: candle(70000, 72000, 69000, 71500),
	})
	d := widgetLong(t, "long", 62041.16, 150, 169)
	lv := LevelsOf(&d)
	s := SumsOf(sp, lv, AccountOf(&d), look)
	if !nearly(s.PnL, 782.48) || s.Closed || !s.Gain || s.From != 150 || s.To != 169 {
		t.Errorf("%+v", s)
	}
	if got := s.lines(sp, lv, AccountOf(&d))[2]; got != "Open PnL: 782.48, Qty: 0.027" {
		t.Errorf("the middle label reads %q", got)
	}
}

// A bar inside the box whose high reaches the target closes the position there: the result is the
// target's distance and the trace ends on that bar. The bar that reaches the entry counts too (P): one that
// holds the entry and passes the target closes the position on itself.
func TestClosedAtTheTarget(t *testing.T) {
	sp, look := pnlSpace(65260, map[int]series.Candle{260: candle(65260, 75000, 65000, 74000), 270: candle(65260, 65260, 50000, 51000)})
	d := widgetLong(t, "long", 65260, 250, 279)
	lv := LevelsOf(&d)
	s := SumsOf(sp, lv, AccountOf(&d), look)
	if !s.Closed || !s.Gain || !nearly(s.PnL, 9312.56) || s.To != 260 || s.From != 250 {
		t.Errorf("%+v", s)
	}
	if got := s.lines(sp, lv, AccountOf(&d))[2]; got != "Closed PnL: 9,312.56, Qty: 0.027" {
		t.Errorf("the middle label reads %q", got)
	}
	sp, look = pnlSpace(65260, map[int]series.Candle{250: candle(65260, 75000, 65000, 74000), 279: candle(65260, 66000, 65000, 66000)})
	if s := SumsOf(sp, lv, AccountOf(&d), look); !s.Closed || !s.Gain || s.From != 250 || s.To != 250 {
		t.Errorf("a high past the target on the bar that reaches the entry: %+v", s)
	}
}

// A bar whose low reaches the stop closes it at a loss: "Closed PnL: −9,312.56", and the ratio stays 1.
func TestClosedAtTheStop(t *testing.T) {
	sp, look := pnlSpace(65260, map[int]series.Candle{265: candle(65260, 65300, 55000, 56000)})
	d := widgetLong(t, "long", 65260, 250, 279)
	lv := LevelsOf(&d)
	s := SumsOf(sp, lv, AccountOf(&d), look)
	if !s.Closed || s.Gain || !nearly(s.PnL, -9312.56) || s.To != 265 {
		t.Errorf("%+v", s)
	}
	lines := s.lines(sp, lv, AccountOf(&d))
	if lines[2] != "Closed PnL: −9,312.56, Qty: 0.027" || lines[3] != "Risk/reward ratio: 1" {
		t.Errorf("the middle label reads %q", lines[2:])
	}
}

// One bar that reaches both the target and the stop closes the position at the stop (P).
func TestTheStopWinsInOneBar(t *testing.T) {
	sp, look := pnlSpace(65260, map[int]series.Candle{260: candle(65260, 75000, 55000, 65260)})
	d := widgetLong(t, "long", 65260, 250, 279)
	if s := SumsOf(sp, LevelsOf(&d), AccountOf(&d), look); !s.Closed || s.Gain || !nearly(s.PnL, -9312.56) || s.To != 260 {
		t.Errorf("%+v", s)
	}
}

// A short gains as the price falls: its target is reached by a low, its stop by a high.
func TestAShortsGainIsAFall(t *testing.T) {
	sp, look := pnlSpace(65260, map[int]series.Candle{279: candle(65260, 65260, 60000, 60000)})
	d := widgetLong(t, "short", 65260, 250, 279)
	if s := SumsOf(sp, LevelsOf(&d), AccountOf(&d), look); s.Closed || !s.Gain || !nearly(s.PnL, 5260) {
		t.Errorf("open: %+v", s)
	}
	sp, look = pnlSpace(65260, map[int]series.Candle{260: candle(65260, 65260, 55000, 56000)})
	if s := SumsOf(sp, LevelsOf(&d), AccountOf(&d), look); !s.Closed || !s.Gain || !nearly(s.PnL, 9312.56) || s.To != 260 {
		t.Errorf("at the target: %+v", s)
	}
	sp, look = pnlSpace(65260, map[int]series.Candle{260: candle(65260, 75000, 65000, 74000)})
	if s := SumsOf(sp, LevelsOf(&d), AccountOf(&d), look); !s.Closed || s.Gain || !nearly(s.PnL, -9312.56) {
		t.Errorf("at the stop: %+v", s)
	}
}

// TradingView's quantity is the smaller of what the risk buys and what the leverage allows (its leverage
// post, measurements 30.4): Qty = min(Risk / (StopDistance · Lot), Size · Leverage / Entry / Lot), and the
// amount at the stop is Size − Qty · Lot · StopDistance. Section 30.4: the stop a tick under an entry of
// 62,041.16 read "Qty: 161.183" (1000 · 10,000 / 62,041.16) and "Amount: 998.39"; 25.6's 9,312.56 stop at
// 65,260 read "Qty: 0.027", which the cap leaves alone. With the dialog's Leverage at 1 the cap is
// 1000 / 65,260 units, and the amounts follow it.
func TestQtyIsCappedByLeverage(t *testing.T) {
	sp, look := pnlSpace(62041.16, nil)
	d := positionOf(t, "long", Point{250 * day, 62041.16}, Point{279 * day, 62041.15}, new(62041.16+9312.56), nil)
	lv, acc := LevelsOf(&d), AccountOf(&d)
	s := SumsOf(sp, lv, acc, look)
	if !nearly(s.Qty, 1e7/62041.16) || !nearly(s.AmountAtStop, 1000-1e7/62041.16*0.01) {
		t.Errorf("a stop a tick away: %+v", s)
	}
	lines := s.lines(sp, lv, acc)
	if lines[1] != "Stop: 0.01 (0.000%) 1, Amount: 998.39" || !strings.HasSuffix(lines[2], "Qty: 161.183") {
		t.Errorf("a stop a tick away reads %q", lines)
	}

	sp, look = pnlSpace(65260, nil)
	d = widgetLong(t, "long", 65260, 250, 279)
	if s := SumsOf(sp, LevelsOf(&d), AccountOf(&d), look); !nearly(s.Qty, 250/9312.56) || !nearly(s.AmountAtStop, 750) {
		t.Errorf("25.6's box: %+v", s)
	}
	d.Raw.Inputs = &state.Inputs{Leverage: new(1.0)}
	qty := 1000.0 / 65260
	s = SumsOf(sp, LevelsOf(&d), AccountOf(&d), look)
	if !nearly(s.Qty, qty) || !nearly(s.AmountAtStop, 1000-qty*9312.56) || !nearly(s.AmountAtTarget, 1000+qty*9312.56) {
		t.Errorf("a leverage of 1: %+v", s)
	}
	if got := s.lines(sp, LevelsOf(&d), AccountOf(&d)); got[1] != "Stop: 9,312.56 (14.270%) 931,256, Amount: 857.3" {
		t.Errorf("a leverage of 1 reads %q", got[1])
	}
}

// logBTC is a log scale over 60 daily bars from 3,000 to 100,000, 600 dp high.
func logBTC() Linear {
	bars := viewBars(60, func(i int, b *series.Candle) {
		p := 3000 * math.Pow(100000.0/3000, float64(i)/59)
		b.Open, b.High, b.Low, b.Close = p, p, p, p
	})
	return Linear{Bars: bars, StepS: day, Spacing: 10, Right: 595, Top: 120000, PerDp: math.Log10(120000.0/2500) / 600,
		W: 600, H: 600, Min: 0.01, Log: true}
}

// On a 3,000 to 100,000 log chart a fifth of the range is 19,400, more than a low entry: a long's stop and a
// short's target stay a price step above 0 (P), where a log scale has a sensible place for them, and a level
// set below 0 in the dialog does too. A linear scale has no such rule (TestALinearBoxCanGoBelowZero).
func TestPositionsStayAboveZero(t *testing.T) {
	sp := logBTC()
	at := Point{30 * day, 4000}
	long := DefaultPosition(sp, at, 1)
	if long.Stop != 0.01 || !nearly(long.Target, 4000+19400) {
		t.Errorf("a long at 4,000: %+v", long)
	}
	short := DefaultPosition(sp, at, -1)
	if short.Target != 0.01 || !nearly(short.Stop, 4000+19400) {
		t.Errorf("a short at 4,000: %+v", short)
	}
	for _, typ := range []string{"long", "short"} {
		p := start(t, typ)
		p.Click(sp, Pt{sp.X(at.Time), sp.Y(at.Price)}, Magnet{}, Mods{})
		d, ok := Decode(finish(t, p, sp, "p"))
		if !ok {
			t.Fatalf("the %s doesn't decode", typ)
		}
		// The level at 0.01 is 2,500 dp under the pane: its zone reaches the pane's bottom, its line is cut away.
		if s := sceneOf(d, sp, Look{Selected: true}); len(s.Fills) != 2 || len(s.Lines) != 2 {
			t.Errorf("the %s's scene is %+v", typ, s)
		}
		for i, h := range HandlesOf(&d, sp, nil) {
			if h.Off || !finitePt(h.At) {
				t.Errorf("the %s's handle %d is %+v", typ, i, h)
			}
		}
	}
	d := positionOf(t, "long", Point{30 * day, 4000}, Point{40 * day, 3000}, new(5000.0), nil)
	if !SetLevelKey(&d, sp, "points.1.price", -500) || *d.Raw.Points[1].Price != 0.01 {
		t.Errorf("a stop set below 0 is at %v", *d.Raw.Points[1].Price)
	}
	d = positionOf(t, "short", Point{30 * day, 4000}, Point{40 * day, 5000}, new(3000.0), nil)
	if !SetLevelKey(&d, sp, "stopLevel", 1) || !SetLevelKey(&d, sp, "target", -1) || *d.Raw.Target != 0.01 {
		t.Errorf("a short's target set below 0 is at %v", *d.Raw.Target)
	}
}

// The trace starts on the bar where the price first reached the entry (25.6: "from the bar where price first
// left the entry", (P) for a box whose first bars don't reach it): bars before it count for nothing, not even
// one that went past the stop. A box the price never reached has no trace and reads "Open PnL: 0".
func TestTheTraceStartsWherePriceReachedTheEntry(t *testing.T) {
	below := candle(60000, 64000, 50000, 60000) // past the stop, but under the entry
	sp, look := pnlSpace(60000, map[int]series.Candle{
		250: below, 255: below,
		260: candle(64000, 65500, 63000, 65400),
		261: candle(65400, 65500, 65300, 65300),
		279: candle(65300, 66000, 65200, 66000),
	})
	for i := 262; i < 279; i++ {
		sp.Bars[i].Open, sp.Bars[i].High, sp.Bars[i].Low, sp.Bars[i].Close = 65300, 65400, 65200, 65300
	}
	d := widgetLong(t, "long", 65260, 250, 279)
	lv, acc := LevelsOf(&d), AccountOf(&d)
	if s := SumsOf(sp, lv, acc, look); s.From != 260 || s.To != 279 || s.Closed || !nearly(s.PnL, 740) {
		t.Errorf("reached at bar 260: %+v", s)
	}
	sp, look = pnlSpace(60000, nil)
	s := SumsOf(sp, lv, acc, look)
	if s.To >= s.From || s.PnL != 0 || s.Closed {
		t.Errorf("never reached: %+v", s)
	}
	if got := s.lines(sp, lv, acc)[2]; got != "Open PnL: 0, Qty: 0.027" {
		t.Errorf("never reached reads %q", got)
	}
	if sc := sceneOf(d, sp, look); len(sc.Fills) != 2 || len(sc.Lines) != 3 {
		t.Errorf("never reached: %d fills and %d lines", len(sc.Fills), len(sc.Lines))
	}
}

// On a linear scale the default box stays 1:1 below 0: a stock that rose from 1 to 50 in view, a long at 5,
// has its stop at 5 − 9.8 = −4.8, as a linear scale draws it; a short's target likewise. A stop set below 0
// in the dialog stays there.
func TestALinearBoxCanGoBelowZero(t *testing.T) {
	bars := viewBars(50, func(i int, b *series.Candle) {
		p := 1 + 49*float64(i)/49
		b.Open, b.High, b.Low, b.Close = p, p, p, p
	})
	sp := Linear{Bars: bars, StepS: day, Spacing: 10, Right: 495, Top: 60, PerDp: 0.1, W: 500, H: 700, Min: 0.01}
	if sp.LogScale() {
		t.Fatal("a linear space says it is log")
	}
	at := Point{30 * day, 5}
	if lv := DefaultPosition(sp, at, 1); !nearly(lv.Stop, -4.8) || !nearly(lv.Target, 14.8) || lv.RR != 1 {
		t.Errorf("a long at 5: %+v", lv)
	}
	if lv := DefaultPosition(sp, at, -1); !nearly(lv.Target, -4.8) || lv.RR != 1 {
		t.Errorf("a short at 5: %+v", lv)
	}
	d := positionOf(t, "long", at, Point{40 * day, 3}, new(7.0), nil)
	if !SetLevelKey(&d, sp, "points.1.price", -500) || *d.Raw.Points[1].Price != -500 {
		t.Errorf("a stop set to −500 is at %v", *d.Raw.Points[1].Price)
	}
	sp.Log, sp.Top, sp.PerDp = true, 60, math.Log10(60/0.9)/700
	if !sp.LogScale() {
		t.Fatal("a log space says it isn't")
	}
	if lv := DefaultPosition(sp, at, 1); lv.Stop != 0.01 {
		t.Errorf("on a log scale, a long at 5: %+v", lv)
	}
}

// A gap through the entry reaches it (P): a long's bars under the entry until bar 255 opens above it. The
// trace starts on that bar, and that bar is checked against the target and the stop too (P): a gap past the
// target closes the position there.
func TestAGapThroughTheEntryReachesIt(t *testing.T) {
	under := candle(63000, 64000, 62000, 63500)
	bars := map[int]series.Candle{279: candle(65300, 66000, 65200, 66000)}
	for i := 250; i < 255; i++ {
		bars[i] = under
	}
	bars[255] = candle(65500, 66000, 65400, 65800)
	sp, look := pnlSpace(65300, bars)
	d := widgetLong(t, "long", 65260, 250, 279)
	lv, acc := LevelsOf(&d), AccountOf(&d)
	if s := SumsOf(sp, lv, acc, look); s.From != 255 || s.To != 279 || s.Closed || !nearly(s.PnL, 740) {
		t.Errorf("a gap up through the entry: %+v", s)
	}
	bars[255] = candle(75000, 76000, 74800, 75500)
	sp, look = pnlSpace(65300, bars)
	if s := SumsOf(sp, lv, acc, look); !s.Closed || !s.Gain || s.From != 255 || s.To != 255 {
		t.Errorf("a gap up past the target: %+v", s)
	}
	// A short whose bars gap down through its entry, and whose stop the reaching bar's high passes.
	short := widgetLong(t, "short", 65260, 250, 279)
	over := candle(67000, 68000, 66000, 67500)
	bars = map[int]series.Candle{250: over, 251: over, 252: candle(66000, 75000, 64000, 64500)}
	sp, look = pnlSpace(64500, bars)
	if s := SumsOf(sp, LevelsOf(&short), acc, look); !s.Closed || s.Gain || s.From != 252 || s.To != 252 {
		t.Errorf("a short's reaching bar past its stop: %+v", s)
	}
}
