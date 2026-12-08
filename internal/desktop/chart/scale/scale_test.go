package scale

import (
	"math"
	"slices"
	"testing"
	"time"
)

// The golden pages set timeVisible, as web/js/chart.js does for intraday charts.
var intradayFmt = TimeFormat{TimeVisible: true}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestZoomKeepsBarUnderCursor(t *testing.T) {
	v := View{Width: 1000, Spacing: 12, RightOffset: 8, N: 200}
	for _, x := range []float64{1, 250, 999} {
		w := v
		before := w.FloatIndex(x)
		w.Zoom(x, 1)
		if !near(w.Spacing, 12*1.1) {
			t.Fatalf("spacing %v, want 13.2", w.Spacing)
		}
		if math.Abs(w.FloatIndex(x)-before) > 1e-5 {
			t.Fatalf("x=%v: index %v before zoom, %v after", x, before, w.FloatIndex(x))
		}
	}
	// Zooming in stops at half the plot width; zooming out at 0.5 px per bar.
	w := v
	for range 100 {
		w.Zoom(500, 1)
	}
	if w.Spacing != 500 {
		t.Fatalf("max spacing %v", w.Spacing)
	}
	for range 200 {
		w.Zoom(500, -1)
	}
	if w.Spacing != MinSpacing {
		t.Fatalf("min spacing %v", w.Spacing)
	}
}

// The numbers are tradingview.com's (measurements file, section 27).
func TestZoomRightAsMeasured(t *testing.T) {
	start := View{Width: 794, Spacing: 10, RightOffset: -100, N: 2000}
	for _, tc := range []struct{ dx, dy, spacing, offset float64 }{
		{0, -50, 10.5, -100},
		{0, 50, 9.5, -100},
		{0, -200, 11, -100},
		{30, 0, 10, -97.6},
		{30, -50, 10.5, -97.714286},
		{15, -50, 10.5, -100},
		{20, -50, 10.5, -98.47619},
		{50, 10, 10, -96},
		{50, 20, 9.8, -95.918367},
	} {
		v := start
		dx, dy := WheelDirection(tc.dx, tc.dy)
		v.ZoomRight(WheelScale(dy))
		v.Pan(WheelPan(dx))
		if math.Abs(v.Spacing-tc.spacing) > 1e-6 || math.Abs(v.RightOffset-tc.offset) > 1e-6 {
			t.Errorf("a wheel event of (%v, %v): spacing %v and right offset %v, want %v and %v", tc.dx, tc.dy, v.Spacing, v.RightOffset, tc.spacing, tc.offset)
		}
	}
	v := start
	v.RightOffset = 10 // with the last bar in view
	if v.ZoomRight(0.5); !near(v.Spacing, 10.5) || v.RightOffset != 10 {
		t.Errorf("with the last bar in view: %+v", v)
	}
	var empty View
	if empty.ZoomRight(1); empty != (View{}) {
		t.Errorf("without bars: %+v", empty)
	}
}

func TestWheelScaleMatchesLightweightCharts(t *testing.T) {
	cases := map[float64]float64{-100: 1, -250: 1, -30: 0.3, 4: -0.04, 100: -1, 0: 0}
	for dy, want := range cases {
		if got := WheelScale(dy); !near(got, want) {
			t.Errorf("WheelScale(%v) = %v, want %v", dy, got, want)
		}
	}
	// A pinch that doubles the scale is the wheel event Chrome sends for it: about -69 px.
	if got := WheelScale(PinchDeltaY(2)); !near(got, 100*math.Log(2)/100) {
		t.Errorf("pinch x2 -> scale %v", got)
	}
}

func TestPanAndVisibleRanges(t *testing.T) {
	v := View{Width: 600, Spacing: 10, RightOffset: 0, N: 100}
	// The last bar's centre is half a bar and a pixel in from the right edge.
	if x := v.X(99); !near(x, 600-5-1) {
		t.Fatalf("X(99) = %v", x)
	}
	if i := v.IndexAt(v.X(42) + 4.9); i != 42 {
		t.Fatalf("IndexAt near bar 42 = %d", i)
	}
	if lo, hi := v.Strict(); lo != 40 || hi != 99 {
		t.Fatalf("strict %d..%d", lo, hi)
	}
	if lo, hi := v.Drawn(); lo != 39 || hi != 99 {
		t.Fatalf("drawn %d..%d", lo, hi)
	}
	v.Pan(100) // drag right by 10 bars
	if !near(v.RightOffset, -10) {
		t.Fatalf("right offset after pan %v", v.RightOffset)
	}
	v.Pan(1e6) // can't drag the data off screen: two bars stay
	if lo, hi := v.Visible(); lo != 0 || hi != 1 {
		t.Fatalf("after dragging far right, visible %d..%d", lo, hi)
	}
	v.Pan(-1e6)
	if lo, hi := v.Visible(); lo != 98 || hi != 99 {
		t.Fatalf("after dragging far left, visible %d..%d", lo, hi)
	}
}

func TestResetShowsTheLast160Bars(t *testing.T) {
	v := View{Width: 1014, N: 3000}
	v.Reset()
	if !near(v.Spacing, 6) || !near(v.RightOffset, 9) {
		t.Fatalf("spacing %v, right offset %v", v.Spacing, v.RightOffset)
	}
	if lo, hi := v.Visible(); lo != 2840 || hi != 2999 {
		t.Fatalf("visible %d..%d", lo, hi)
	}
}

func TestNewBarFollowsOnlyWhenLastBarShows(t *testing.T) {
	v := NewView(600, 100)
	ro := v.RightOffset
	v.SetBars(101)
	if v.RightOffset != ro {
		t.Fatalf("last bar on screen: right offset %v -> %v, want it kept so the view follows", ro, v.RightOffset)
	}
	v.Pan(2000) // look at older bars
	lo, hi := v.Visible()
	v.SetBars(103)
	if lo2, hi2 := v.Visible(); lo2 != lo || hi2 != hi {
		t.Fatalf("history view moved on new bars: %d..%d -> %d..%d", lo, hi, lo2, hi2)
	}
}

func TestPriceScaleMargins(t *testing.T) {
	s := NewPriceScale(1000, 100, 170, 0.01)
	if !near(s.Y(170), 1000-1-100-699) || !near(s.Y(100), 1000-1-100) {
		t.Fatalf("hi at %v, lo at %v", s.Y(170), s.Y(100))
	}
	if !near(s.Price(s.Y(123.4)), 123.4) {
		t.Fatal("Price is not the inverse of Y")
	}
}

// done runs f and fails if it doesn't return within a second (the old tick loop never did).
func done(t *testing.T, name string, f func()) {
	t.Helper()
	ch := make(chan struct{})
	go func() { f(); close(ch) }()
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatalf("%s: still running after 1s", name)
	}
}

func TestTicksOnDegenerateData(t *testing.T) {
	p := 0.91337
	cases := []struct {
		name   string
		lo, hi float64
	}{
		{"flat bars", p, p},
		{"flat bars with an EMA a few ulps off", p, math.Nextafter(math.Nextafter(math.Nextafter(p, 2), 2), 2)},
		{"single bar", 64000, 64010},
		{"big flat", 1e15, 1e15 + 0.125},
		{"NaN", math.NaN(), math.NaN()},
		{"Inf", math.Inf(-1), math.Inf(1)},
		{"low Inf", math.Inf(-1), 5},
		{"empty (lo > hi)", math.Inf(1), math.Inf(-1)},
	}
	for _, c := range cases {
		done(t, c.name, func() {
			s := NewPriceScale(600, c.lo, c.hi, 1e-5)
			if !(s.Max > s.Min) || math.IsInf(s.Max-s.Min, 0) {
				t.Errorf("%s: scale %v..%v", c.name, s.Min, s.Max)
			}
			ticks := s.Ticks(FontSize, 1e-5)
			if len(ticks) > 60 {
				t.Errorf("%s: %d ticks", c.name, len(ticks))
			}
			for _, tk := range ticks {
				if math.IsNaN(tk.Y) || tk.Y < 0 || tk.Y > 599 {
					t.Errorf("%s: tick %v at y %v", c.name, tk.Price, tk.Y)
				}
			}
		})
	}
	// Flat bars sit mid-pane with ticks around them, five price steps either side.
	s := NewPriceScale(600, p, p, 1e-5)
	if !near(s.Max-s.Min, 1e-4) || len(s.Ticks(FontSize, 1e-5)) == 0 {
		t.Fatalf("flat scale %v..%v, ticks %v", s.Min, s.Max, s.Ticks(FontSize, 1e-5))
	}
	// Ticks never step below the float spacing, even with no minimum move.
	big := PriceScale{H: 600, Min: 1e15, Max: math.Nextafter(1e15, 2e15), MarginTop: MarginTop, MarginBot: MarginBottom}
	done(t, "ulp range", func() {
		if ticks := big.Ticks(FontSize, 0); len(ticks) > 1 {
			t.Fatalf("ticks on a one-ulp range: %v", ticks)
		}
	})
}

func TestTickSpan(t *testing.T) {
	cases := []struct {
		high, low, maxSpan, minMove, want float64
	}{
		{110000, 60000, 2300, 0.01, 2500}, // 2.5×10^k is one of Lightweight Charts' steps
		{1000, 950, 3.5, 0.01, 4},         // so is 4×10^k
		{1000, 950, 6, 0.01, 10},
		{1.2, 0.8, 0.03, 1e-4, 0.05}, // below one: 1, 0.5, 0.2, 0.1, 0.05 ...
		{1.2, 0.8, 0.013, 1e-4, 0.02},
		{100.004, 100, 0.0001, 0.01, 0.01}, // never finer than the price step
	}
	for _, c := range cases {
		if got := TickSpan(c.high, c.low, c.maxSpan, c.minMove); !near(got, c.want) {
			t.Errorf("TickSpan(%v, %v, %v, %v) = %v, want %v", c.high, c.low, c.maxSpan, c.minMove, got, c.want)
		}
	}
}

func TestTicksHaveDistinctLabels(t *testing.T) {
	// A tight range at a high price: the step is the price step, so no two labels repeat.
	s := NewPriceScale(800, 97000.01, 97000.09, 0.01)
	ticks := s.Ticks(FontSize, 0.01)
	seen := map[string]bool{}
	for _, tk := range ticks {
		l := FormatPrice(tk.Price)
		if seen[l] {
			t.Fatalf("label %q twice in %v", l, ticks)
		}
		seen[l] = true
	}
	if len(ticks) < 3 {
		t.Fatalf("ticks %v", ticks)
	}
}

func TestFormatPrice(t *testing.T) {
	cases := map[float64]string{
		97123.456: "97,123.46", 123456.5: "123,456.50", 42.1: "42.10", 42: "42.00",
		1.23456: "1.2346", 0.0123456: "0.012346", -1500: "-1,500.00", 0.91337: "0.91337",
		1234567: "1.23M", -2.5e9: "-2.50B", 3e12: "3.00T", 999999.99: "999,999.99",
	}
	for v, want := range cases {
		if got := FormatPrice(v); got != want {
			t.Errorf("FormatPrice(%v) = %q, want %q", v, got, want)
		}
	}
	if got := FormatVolume(-12345); got != "−12.35 K" {
		t.Errorf("FormatVolume(-12345) = %q", got)
	}
	if a, b, c := FormatValue(-1500), FormatValue(-2.5e9), FormatValue(42.1); a != "−1,500.00" || b != "−2.50B" || c != "42.10" {
		t.Errorf("FormatValue gives %q, %q and %q", a, b, c)
	}
	if FormatPrice(math.NaN()) != "—" || FormatPct(-1.234) != "-1.23%" || FormatPct(0.5) != "+0.50%" {
		t.Fatal("NaN or pct format")
	}
}

func TestCrosshairTimeAndShift(t *testing.T) {
	ts := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC).Unix()
	if s := CrosshairTime(ts, intradayFmt); s != "Sun 06 Dec '26   00:00" {
		t.Fatalf("crosshair label %q", s)
	}
	if s := CrosshairTime(ts, TimeFormat{}); s != "Sun 06 Dec '26" {
		t.Fatalf("daily crosshair label %q", s)
	}
	if s := FormatMark(ts+3600, Hour1, TimeFormat{}); s != "6" {
		t.Fatalf("an hour mark on a chart without times: %q", s)
	}
	ist := time.FixedZone("IST", 19800)
	if Shift(true, time.Now().In(ist)) != 19800 || Shift(false, time.Now().In(ist)) != 0 {
		t.Fatal("shift")
	}
}

func TestWeights(t *testing.T) {
	at := func(y int, mo time.Month, d, h, mi int) int64 {
		return time.Date(y, mo, d, h, mi, 0, 0, time.UTC).Unix()
	}
	cases := []struct {
		cur, prev int64
		want      Weight
	}{
		{at(2026, 1, 1, 0, 0), at(2025, 12, 31, 23, 0), Year},
		{at(2026, 2, 1, 0, 0), at(2026, 1, 31, 0, 0), Month},
		{at(2026, 2, 2, 0, 0), at(2026, 2, 1, 23, 0), Day},
		{at(2026, 2, 2, 12, 0), at(2026, 2, 2, 11, 0), Hour12},
		{at(2026, 2, 2, 9, 0), at(2026, 2, 2, 8, 0), Hour3},
		{at(2026, 2, 2, 7, 0), at(2026, 2, 2, 6, 59), Hour1},
		{at(2026, 2, 2, 7, 30), at(2026, 2, 2, 7, 29), Minute30},
		{at(2026, 2, 2, 7, 15), at(2026, 2, 2, 7, 14), Minute5},
		{at(2026, 2, 2, 7, 16), at(2026, 2, 2, 7, 15), Minute1},
	}
	for _, c := range cases {
		if got := WeightOf(c.cur, c.prev); got != c.want {
			t.Errorf("%v after %v: weight %d, want %d", time.Unix(c.cur, 0).UTC(), time.Unix(c.prev, 0).UTC(), got, c.want)
		}
	}
}

func hourly(n int, start int64) []int64 {
	ts := make([]int64, n)
	for i := range ts {
		ts[i] = start + int64(i)*3600
	}
	return ts
}

func TestTimeLabelsStayPutWhilePanning(t *testing.T) {
	ts := hourly(3000, time.Date(2026, 3, 1, 5, 0, 0, 0, time.UTC).Unix())
	w := make([]Weight, len(ts))
	FillWeights(ts, w, 0)
	var tm TickMarks
	tm.SetPoints(w, 0)
	v := NewView(1000, len(ts))
	set := func(ls []TimeLabel) map[int]string {
		m := map[int]string{}
		for _, l := range ls {
			m[l.Index] = l.Text
		}
		return m
	}
	a := set(Labels(v, &tm, ts, FontSize, intradayFmt))
	for step := range 40 {
		v.Pan(7.3) // pan by a fraction of a bar at a time
		b := set(Labels(v, &tm, ts, FontSize, intradayFmt))
		for i, s := range b {
			if old, ok := a[i]; ok && old != s {
				t.Fatalf("step %d: bar %d relabelled %q -> %q", step, i, old, s)
			}
		}
		lo, hi := v.Strict()
		for i := range a {
			if _, ok := b[i]; !ok && i >= lo+1 && i <= hi-1 {
				t.Fatalf("step %d: label on bar %d vanished while still on screen", step, i)
			}
		}
		a = b
	}
}

func TestTimeLabelsBoldTheBiggestBoundary(t *testing.T) {
	ts := hourly(3000, time.Date(2026, 3, 1, 5, 0, 0, 0, time.UTC).Unix())
	w := make([]Weight, len(ts))
	FillWeights(ts, w, 0)
	var tm TickMarks
	tm.SetPoints(w, 0)
	v := NewView(1000, len(ts))
	ls := Labels(v, &tm, ts, FontSize, intradayFmt)
	if len(ls) < 5 {
		t.Fatalf("labels %v", ls)
	}
	top := LessThanSecond
	for _, l := range ls {
		top = max(top, l.Weight)
	}
	if top < Day {
		t.Fatalf("no day or month boundary on screen: %v", ls)
	}
	for _, l := range ls {
		if l.Bold != (l.Weight == top) {
			t.Fatalf("%+v: only the biggest boundary on screen (%d) is bold", l, top)
		}
	}
	// Only hours on screen: 12:00 outweighs 09:00, but every hour is bold together.
	ts = hourly(8, time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC).Unix())
	w = make([]Weight, len(ts))
	FillWeights(ts, w, 0)
	tm = TickMarks{}
	tm.SetPoints(w, 0)
	v = View{Width: 1000, Spacing: 100, RightOffset: 1, N: len(ts)}
	ls = Labels(v, &tm, ts, FontSize, intradayFmt)
	if len(ls) != 8 {
		t.Fatalf("labels %v", ls)
	}
	for _, l := range ls {
		if !l.Bold {
			t.Fatalf("%+v: every hour label should be bold together", l)
		}
	}
}

func TestTickMarksAppendMatchesRebuild(t *testing.T) {
	ts := hourly(500, time.Date(2026, 3, 1, 5, 0, 0, 0, time.UTC).Unix())
	w := make([]Weight, len(ts))
	FillWeights(ts[:400], w, 0)
	var inc TickMarks
	inc.SetPoints(w[:400], 0)
	FillWeights(ts, w, 400)
	inc.SetPoints(w, 400)
	var full TickMarks
	full.SetPoints(w, 0)
	if a, b := inc.Build(6, 75), full.Build(6, 75); !slices.Equal(a, b) {
		t.Fatalf("incremental marks differ:\n%v\n%v", a, b)
	}
}

func TestCandleWidths(t *testing.T) {
	cases := []struct {
		spacing, ratio float64
		body, wick     int
	}{
		{6, 2, 10, 2}, {6, 1, 5, 1}, {3, 2, 6, 2}, {1, 2, 2, 2}, {0.5, 2, 2, 2}, {0.5, 1, 1, 1}, {20, 2, 32, 2}, {6, 1.5, 7, 1},
	}
	for _, c := range cases {
		b, w := CandleWidths(c.spacing, c.ratio)
		if b != c.body || w != c.wick {
			t.Errorf("CandleWidths(%v, %v) = %d, %d; want %d, %d", c.spacing, c.ratio, b, w, c.body, c.wick)
		}
	}
}

func TestHistogramColumnsLeaveEvenGaps(t *testing.T) {
	v := View{Width: 800, Spacing: 6.3, RightOffset: 0, N: 100}
	var xs []float64
	for i := 50; i < 100; i++ {
		xs = append(xs, v.X(float64(i)))
	}
	cols := HistogramColumns(xs, v.Spacing, 2, nil)
	for i := 1; i < len(cols); i++ {
		if gap := cols[i].Left - cols[i-1].Right - 1; gap != 2 {
			t.Fatalf("gap %d between columns %d and %d: %v %v", gap, i-1, i, cols[i-1], cols[i])
		}
	}
}

// A bar whose centre is halfway between two pixels goes to the same one as in the browser. The
// values are JavaScript's. On arm64 Go may fuse a product and a difference into one operation,
// and the result then ends on the other side of the half.
func TestXHasNoFusedRounding(t *testing.T) {
	v := View{Width: 924, Spacing: 2.2, RightOffset: 8, N: 50000}
	for i, want := range map[int]float64{49600: 26.499999999999886, 49770: 400.5, 49990: 884.5} {
		if got := v.X(float64(i)); got != want {
			t.Errorf("X(%d) = %v, want %v", i, got, want)
		}
	}
}

// The wanted values are Math.round's.
func TestRound(t *testing.T) {
	for v, want := range map[float64]int{
		0: 0, 0.5: 1, 1.5: 2, 2.4: 2, -0.4: 0, -0.5: 0, -0.6: -1, -1.5: -1, -3.5: -3, -3.6: -4,
		0.49999999999999994: 0, // adding 0.5 to this makes it 1
	} {
		if got := Round(v); got != want {
			t.Errorf("Round(%v) = %d, want %d", v, got, want)
		}
	}
}

// A volume column sits on its candle's pixels also where its centre is halfway between two pixels
// left of the plot: the bar at -3.5 is centred on -3 in the browser.
func TestHistogramColumnsRoundHalvesAsTheBrowser(t *testing.T) {
	for _, tc := range []struct {
		xs             []float64
		spacing, ratio float64
		want           []Column
	}{
		{[]float64{-3.5, 4.5, 12.5}, 8, 1, []Column{{-6, 0}, {2, 8}, {10, 16}}},
		{[]float64{-1.75, 2.25, 6.25}, 4, 2, []Column{{-6, -1}, {2, 7}, {10, 15}}},
		// The columns are 2 wide here, the last step evens them out.
		{[]float64{-2.5, 0.5, 3.5}, 3, 1, []Column{{-3, -2}, {0, 1}, {3, 4}}},
	} {
		if got := HistogramColumns(tc.xs, tc.spacing, tc.ratio, nil); !slices.Equal(got, tc.want) {
			t.Errorf("centres %v at %g×: %v, want %v", tc.xs, tc.ratio, got, tc.want)
		}
	}
}
