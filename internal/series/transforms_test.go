package series

import (
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"
)

// closesOnly makes hourly bars that open, trade and close at one price.
func closesOnly(closes ...float64) []Candle {
	out := make([]Candle, len(closes))
	for i, c := range closes {
		out[i] = Candle{Time: int64(i * 3600), Open: c, High: c, Low: c, Close: c, Volume: 1}
	}
	return out
}

func wantCandles(t *testing.T, got, want []Candle) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d bars, want %d\n got %+v\nwant %+v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bar %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestRecentATR(t *testing.T) {
	bars := []Candle{
		{High: 12, Low: 8, Close: 10},
		{High: 15, Low: 13, Close: 14}, // gap up: 15-10 = 5
		{High: 14, Low: 11, Close: 12}, // 14-11 = 3
	}
	cases := []struct {
		name string
		bars []Candle
		n    int
		want float64
	}{
		{"both ranges", bars, 14, 4},
		{"last one only", bars, 1, 3},
		{"no bars", nil, 14, 1},
		{"one bar", closesOnly(200), 14, 2},
		{"flat bars fall back to 1% of the close", closesOnly(200, 200, 200), 14, 2},
		{"NaN falls back too", []Candle{{Close: 10}, {High: math.NaN(), Low: 1, Close: 200}}, 14, 2},
	}
	for _, c := range cases {
		if got := RecentATR(c.bars, c.n); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestHeikinAshiFirstBars(t *testing.T) {
	got := HeikinAshi([]Candle{
		{Time: 0, Open: 10, High: 12, Low: 9, Close: 11, Volume: 5},
		{Time: 3600, Open: 11, High: 13, Low: 10, Close: 12, Volume: 6},
	})
	wantCandles(t, got, []Candle{
		{Time: 0, Open: 10.5, High: 12, Low: 9, Close: 10.5, Volume: 5},
		{Time: 3600, Open: 10.5, High: 13, Low: 10, Close: 11.5, Volume: 6},
	})
}

func TestRenkoReversalNeedsTwoBoxes(t *testing.T) {
	closes := []float64{10, 11, 12, 11.5, 10.9, 9.9}
	up := []Candle{
		{Time: 3600, Open: 10, High: 11, Low: 10, Close: 11},
		{Time: 7200, Open: 11, High: 12, Low: 11, Close: 12},
	}
	got, box := Renko(closesOnly(closes[:5]...), 1)
	if box != 1 {
		t.Errorf("box %v", box)
	}
	wantCandles(t, got, up)
	got, _ = Renko(closesOnly(closes...), 1)
	wantCandles(t, got, append(up, Candle{Time: 18000, Open: 11, High: 11, Low: 10, Close: 10}))

	// Several bricks from one bar get the bar's time, then one second more each.
	got, _ = Renko(closesOnly(10, 13), 1)
	wantCandles(t, got, []Candle{
		{Time: 3600, Open: 10, High: 11, Low: 10, Close: 11},
		{Time: 3601, Open: 11, High: 12, Low: 11, Close: 12},
		{Time: 3602, Open: 12, High: 13, Low: 12, Close: 13},
	})
}

func TestLineBreakThreeLines(t *testing.T) {
	bars := closesOnly(10, 11, 12, 13, 10.5, 9.9)
	bars[0].Open = 9
	// Lines 9-10, 10-11, 11-12, 12-13: the low of the last three is 10, so 10.5 draws nothing.
	up := []Candle{
		{Time: 0, Open: 9, High: 10, Low: 9, Close: 10},
		{Time: 3600, Open: 10, High: 11, Low: 10, Close: 11},
		{Time: 7200, Open: 11, High: 12, Low: 11, Close: 12},
		{Time: 10800, Open: 12, High: 13, Low: 12, Close: 13},
	}
	wantCandles(t, LineBreak(bars[:5], 3), up)
	wantCandles(t, LineBreak(bars, 3), append(up, Candle{Time: 18000, Open: 12, High: 12, Low: 9.9, Close: 9.9}))
}

func TestRangeBarsSplitLongBars(t *testing.T) {
	got, size := RangeBars([]Candle{{Time: 3600, Open: 100, High: 130, Low: 100, Close: 130, Volume: 7}}, 10)
	if size != 10 {
		t.Errorf("size %v", size)
	}
	// The source bar's volume goes to the bar still forming at its close.
	wantCandles(t, got, []Candle{
		{Time: 3600, Open: 100, High: 110, Low: 100, Close: 110},
		{Time: 3601, Open: 110, High: 120, Low: 110, Close: 120},
		{Time: 3602, Open: 120, High: 130, Low: 120, Close: 130},
		{Time: 3603, Open: 130, High: 130, Low: 130, Close: 130, Volume: 7},
	})
	for i, b := range got[:3] {
		if b.High-b.Low != 10 {
			t.Errorf("bar %d spans %v", i, b.High-b.Low)
		}
	}

	// A bar that closes at its open is walked low first, like an up bar.
	got, _ = RangeBars([]Candle{{Time: 3600, Open: 100, High: 105, Low: 95, Close: 100, Volume: 7}}, 8)
	wantCandles(t, got, []Candle{
		{Time: 3600, Open: 100, High: 103, Low: 95, Close: 103},
		{Time: 3601, Open: 103, High: 105, Low: 100, Close: 100, Volume: 7},
	})
}

func TestKagiYinYang(t *testing.T) {
	got, size := Kagi(closesOnly(10, 12, 11, 13, 9), 1)
	if size != 1 {
		t.Errorf("reversal %v", size)
	}
	want := []KagiPoint{
		{0, 10, true},
		{3600, 12, true},
		{7200, 11, true},
		{10800, 13, true},
		{14400, 9, false}, // below the last low, 11
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}

	// Touching the last low or high changes nothing; passing it does.
	for _, c := range []struct {
		closes []float64
		yang   bool
	}{
		{[]float64{10, 12, 11, 13, 11}, true},
		{[]float64{10, 12, 11, 13, 9, 13}, false},
		{[]float64{10, 12, 11, 13, 9, 14}, true},
	} {
		got, _ := Kagi(closesOnly(c.closes...), 1)
		if last := got[len(got)-1]; len(got) != len(c.closes) || last.Yang != c.yang {
			t.Errorf("%v: %d points, the last %+v, want yang %v", c.closes, len(got), last, c.yang)
		}
	}
}

func TestPointFigureColumns(t *testing.T) {
	closes := []float64{10, 12, 14, 12, 11}
	x := PFColumn{Time: 3600, Up: true, Lo: 10, Hi: 14, Boxes: 5}
	got, box := PointFigure(closesOnly(closes[:4]...), 1, 3) // a two-box drop is not a reversal
	if box != 1 || !reflect.DeepEqual(got, []PFColumn{x}) {
		t.Errorf("box %v, columns %+v", box, got)
	}
	got, _ = PointFigure(closesOnly(closes...), 1, 3)
	want := []PFColumn{x, {Time: 14400, Up: false, Lo: 11, Hi: 13, Boxes: 3}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	wantCandles(t, PFCandles(got), []Candle{
		{Time: 3600, Open: 10, High: 14, Low: 10, Close: 14},
		{Time: 14400, Open: 13, High: 13, Low: 11, Close: 11},
	})
}

// series.js never returns from a zero box in Renko and range bars, and divides by zero in
// point & figure. Here a size that isn't above zero gives no bars.
func TestTransformsZeroBox(t *testing.T) {
	flat := make([]Candle, 50) // all zero prices
	for i := range flat {
		flat[i].Time = int64(i * 3600)
	}
	moving := closesOnly(10, 14, 9, 15)
	for _, c := range []struct {
		name string
		bars []Candle
		size float64
	}{{"zero prices", flat, 0}, {"negative size", moving, -1}} {
		if b, _ := Renko(c.bars, c.size); len(b) != 0 {
			t.Errorf("%s: renko %d", c.name, len(b))
		}
		if b, _ := RangeBars(c.bars, c.size); len(b) != 0 {
			t.Errorf("%s: range %d", c.name, len(b))
		}
		if p, _ := Kagi(c.bars, c.size); len(p) != 0 {
			t.Errorf("%s: kagi %d", c.name, len(p))
		}
		if p, _ := PointFigure(c.bars, c.size, 3); len(p) != 0 {
			t.Errorf("%s: pnf %d", c.name, len(p))
		}
	}
	// NaN is falsy in JS, so it means the default size, as 0 does.
	want, wantBox := Renko(moving, 0)
	got, box := Renko(moving, math.NaN())
	if box != wantBox || !reflect.DeepEqual(got, want) {
		t.Errorf("NaN box: %v %+v, want %v %+v", box, got, wantBox, want)
	}
}

// sized runs the four transforms that step by a size and gives each one's row count.
var sized = []struct {
	name string
	run  func(bars []Candle, size float64) (int, float64)
}{
	{"renko", func(b []Candle, s float64) (int, float64) { r, s := Renko(b, s); return len(r), s }},
	{"range", func(b []Candle, s float64) (int, float64) { r, s := RangeBars(b, s); return len(r), s }},
	{"kagi", func(b []Candle, s float64) (int, float64) { r, s := Kagi(b, s); return len(r), s }},
	{"pnf", func(b []Candle, s float64) (int, float64) { r, s := PointFigure(b, s, 3); return len(r), s }},
}

// within returns f's results, or panics if it takes over a second. An endless transform
// also appends without end, so the whole test binary has to stop, not just this test.
func within(name string, f func() (int, float64)) (n int, size float64) {
	done := make(chan struct{})
	go func() {
		n, size = f()
		close(done)
	}()
	select {
	case <-done:
		return n, size
	case <-time.After(time.Second):
		panic(fmt.Sprintf("%s did not return within a second", name))
	}
}

// Sizes and prices that can't be stepped through give no bars, and the size comes back.
func TestTransformsUnusableSteps(t *testing.T) {
	next := math.Nextafter(100, 200)
	ulp := next - 100
	nearlyFlat := closesOnly(100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, next, 100, 100)
	if box := RecentATR(nearlyFlat, 14); !(box > 0 && box < ulp) {
		t.Fatalf("the nearly flat bars have an ATR of %v, want it between 0 and %v", box, ulp)
	}
	infHigh := closesOnly(100, 103, 99)
	infHigh[2].High = math.Inf(1)
	nanLow := closesOnly(100, 103, 99)
	nanLow[2].Low = math.NaN()

	for _, c := range []struct {
		name string
		bars []Candle
		size float64
	}{
		{"1e-15 at 100", closesOnly(100, 101, 99), 1e-15},
		{"+Inf price", closesOnly(100, math.Inf(1), 100), 1},
		{"-Inf price", closesOnly(100, math.Inf(-1), 100), 1},
		{"NaN close", closesOnly(100, math.NaN(), 103, 99), 1},
		{"NaN first close", closesOnly(math.NaN(), 100, 103, 99), 1},
		{"default box under one ulp", nearlyFlat, 0},
		{"+Inf high in the default box", infHigh, 0},
		{"NaN low in the default box", nanLow, 0},
		// 128 - 1e-14 is below 128, but 128 + 1e-14 is 128.
		{"stuck only upwards", closesOnly(128, 128), 1e-14},
		// Half an ulp moves next either way (ties go to even) but not 100.
		{"stuck below the largest price", closesOnly(100, next), ulp / 2},
	} {
		want := c.size
		if want == 0 {
			want = RecentATR(c.bars, 14)
		}
		for _, f := range sized {
			name := f.name + ", " + c.name
			n, size := within(name, func() (int, float64) { return f.run(c.bars, c.size) })
			if n != 0 || size != want {
				t.Errorf("%s: %d rows and size %v, want none and %v", name, n, size, want)
			}
		}
	}

	// One ulp is enough to step by.
	for _, f := range sized[:2] {
		if n, _ := within(f.name+", one ulp", func() (int, float64) { return f.run(closesOnly(100, next), ulp) }); n == 0 {
			t.Errorf("%s: no bars for a size of one ulp", f.name)
		}
	}
	// The first bar's high isn't part of any true range.
	firstHigh := closesOnly(100, 110, 109) // ATR 5.5, one brick
	firstHigh[0].High = math.NaN()
	if b, _ := Renko(firstHigh, 0); len(b) == 0 {
		t.Error("renko: no bricks for a NaN high on the first bar, which it doesn't read")
	}
	// With a size given, only range bars read the highs and lows.
	for _, f := range sized {
		n, _ := f.run(infHigh, 1)
		if (n == 0) != (f.name == "range") {
			t.Errorf("%s: %d rows for an infinite high with a size of 1", f.name, n)
		}
	}
}

// A box that is tiny next to the price range gives no bars once there would be too many.
func TestTransformsBarCap(t *testing.T) {
	// A fall from 60,000 to 40,000, then 14 bars within 0.0001: the default box is about
	// 0.0001, so the fall alone is some 200 million bars.
	closes := []float64{60000, 40000}
	for i := range 14 {
		closes = append(closes, 40000+0.0001*float64(i%2))
	}
	quiet := closesOnly(closes...)
	for _, f := range sized[:2] {
		n, size := within(f.name+", quiet after a fall", func() (int, float64) { return f.run(quiet, 0) })
		if n != 0 || size != RecentATR(quiet, 14) || !(size > 0 && size < 0.00011) {
			t.Errorf("%s: %d bars and size %v, want none and the ATR", f.name, n, size)
		}
	}

	// The cap itself is allowed, one more is not. Range bars count the one still forming.
	for _, c := range []struct {
		to         float64
		renko, rng int
	}{
		{MaxStepBars - 1, MaxStepBars - 1, MaxStepBars},
		{MaxStepBars, MaxStepBars, 0},
		{MaxStepBars + 1, 0, 0},
	} {
		bars := closesOnly(0, c.to)
		r, _ := Renko(bars, 1)
		rb, _ := RangeBars(bars, 1)
		if len(r) != c.renko || len(rb) != c.rng {
			t.Errorf("0 to %v by 1: %d bricks and %d range bars, want %d and %d", c.to, len(r), len(rb), c.renko, c.rng)
		}
	}
}

func TestTransformsShortInput(t *testing.T) {
	bars := closesOnly(100, 103)
	// Lengths from series.js with a size of 1 (line break: 3 lines, P&F: 3-box reversal).
	for n, want := range []struct{ ha, renko, line, rng, kagi, pnf int }{
		{0, 0, 0, 0, 0, 0},
		{1, 0, 1, 1, 0, 0},
		{2, 3, 2, 4, 2, 1},
	} {
		in := bars[:n]
		got := want
		got.ha = len(HeikinAshi(in))
		r, _ := Renko(in, 1)
		got.renko = len(r)
		got.line = len(LineBreak(in, 3))
		rb, _ := RangeBars(in, 1)
		got.rng = len(rb)
		k, _ := Kagi(in, 1)
		got.kagi = len(k)
		p, _ := PointFigure(in, 1, 3)
		got.pnf = len(p)
		if got != want {
			t.Errorf("%d bars: %+v, want %+v", n, got, want)
		}
	}
}
