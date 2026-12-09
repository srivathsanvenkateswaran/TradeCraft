package drawings

import (
	"math"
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
