package drawings

import (
	"math"
	"testing"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// hours is n hour bars from 0, each closing 100 above the last.
func hours(n int) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		p := 60000 + 100*float64(i)
		bars[i] = series.Candle{Time: int64(i) * 3600, Open: p, High: p + 50, Low: p - 50, Close: p, Volume: 1000}
	}
	return bars
}

var _ Space = Linear{}

func TestLinearRoundTrips(t *testing.T) {
	sp := Linear{Bars: hours(50), StepS: 3600, Spacing: 6, Right: 700, Top: 70000, PerDp: 20, W: 800, H: 600, Min: 0.01}
	for _, p := range []float64{70000, 65432.1, 58000, 0, -12.5} {
		if got := sp.Price(sp.Y(p)); !near(got, p) {
			t.Errorf("Price(Y(%v)) = %v", p, got)
		}
	}
	for _, at := range []float64{0, 49 * 3600, 60*3600 + 900, -7200} {
		if got := sp.Time(sp.X(at)); math.Abs(got-at) > 1e-6 {
			t.Errorf("Time(X(%v)) = %v", at, got)
		}
	}
	// A time between two bars is drawn on the bar that holds it (30.1).
	if sp.X(1800) != sp.X(0) {
		t.Errorf("X(1800) is %v, the first bar's middle %v", sp.X(1800), sp.X(0))
	}
	if x := sp.X(49 * 3600); x != 700 {
		t.Errorf("the last bar's middle is at %v, want Right", x)
	}
	if x := sp.X(48 * 3600); x != 694 {
		t.Errorf("the bar before it is at %v", x)
	}
	if y := sp.Y(70000); y != 0 {
		t.Errorf("Top is at y %v", y)
	}
	if y := sp.Y(69000); y != 50 {
		t.Errorf("1,000 below Top is at y %v", y)
	}
	if sp.Size() != (Pt{800, 600}) || sp.MinMove() != 0.01 {
		t.Errorf("Size %v, MinMove %v", sp.Size(), sp.MinMove())
	}
	if b, ok := sp.Bar(3); !ok || b.Time != 3*3600 {
		t.Errorf("Bar(3) = %v, %v", b, ok)
	}
	for _, i := range []int{-1, 50} {
		if _, ok := sp.Bar(i); ok {
			t.Errorf("Bar(%d) is ok", i)
		}
	}
}

func TestLinearPriceText(t *testing.T) {
	sp := Linear{Min: 0.01}
	for _, c := range []struct {
		v    float64
		want string
	}{
		{65789.4321, "65,789.43"},
		{0.5, "0.50"},
		{-1234.5, "−1,234.50"},
		{1234567.891, "1,234,567.89"},
	} {
		if got := sp.PriceText(c.v); got != c.want {
			t.Errorf("PriceText(%v) = %q, want %q", c.v, got, c.want)
		}
	}
	if got := (Linear{Min: 1}).PriceText(65789.5); got != "65,790" {
		t.Errorf("with Min 1: %q", got)
	}
	if got := (Linear{Min: 0.00001}).PriceText(0.123456); got != "0.12346" {
		t.Errorf("with Min 0.00001: %q", got)
	}
	if got := sp.VolumeText(532380); got != "532.38 K" {
		t.Errorf("VolumeText(532380) = %q", got)
	}
}

func TestLinearWithoutBars(t *testing.T) {
	sp := Linear{StepS: 3600, Spacing: 6, Right: 700, Top: 100, PerDp: 1, W: 800, H: 600, Min: 0.01}
	if x := sp.X(0); !math.IsNaN(x) {
		t.Errorf("X without bars = %v", x)
	}
	if at := sp.Time(100); !math.IsNaN(at) {
		t.Errorf("Time without bars = %v", at)
	}
	if first, last := sp.Visible(); last >= first {
		t.Errorf("Visible without bars = %d, %d", first, last)
	}
}

func TestLinearVisible(t *testing.T) {
	// Bars 6 dp apart, the last (49) at 700 in a pane 800 wide: bar i's middle is at 700 − 6 (49 − i). Wholly in
	// view, its 3 dp either side included, are the bars from 700 − 6 (49 − i) ≥ 3, i ≥ 49 − 116.17, to the last.
	sp := Linear{Bars: hours(50), StepS: 3600, Spacing: 6, Right: 700, W: 800, H: 600}
	if first, last := sp.Visible(); first != 0 || last != 49 {
		t.Errorf("Visible = %d, %d; want 0, 49", first, last)
	}
	sp.Bars = hours(200)
	sp.Right = 700
	if first, last := sp.Visible(); first != 199-116 || last != 199 {
		t.Errorf("Visible = %d, %d; want %d, 199", first, last, 199-116)
	}
	// Panned so that the last bars are right of the pane.
	sp.Right = 900
	if first, last := sp.Visible(); first != 199-149 || last != 199-18 {
		t.Errorf("panned: Visible = %d, %d; want %d, %d", first, last, 199-149, 199-18)
	}
	// Panned past the last bar.
	sp.Right = -10
	if first, last := sp.Visible(); last >= first {
		t.Errorf("all left of the pane: Visible = %d, %d", first, last)
	}
}

// Linear is the chart's time and price scales in their linear mode: what Space.X and Y of the chart (PR 2) are
// made of, from chart/scale as stage 1c left it.
func TestLinearIsTheChartsScales(t *testing.T) {
	bars := hours(300)
	times := make([]int64, len(bars))
	for i, b := range bars {
		times[i] = b.Time
	}
	future := scale.Future(nil, times, scale.Bars{Sec: 3600}, 40)
	v := scale.NewView(1144, len(bars)) // the widget's pane, 25
	ps := scale.NewPriceScale(689, 60000, 89900, 0.01)
	n := float64(len(bars) - 1)
	sp := Linear{Bars: bars, Future: future, StepS: 3600, Spacing: v.Spacing, Right: v.X(n),
		Top: ps.Price(0), PerDp: ps.Price(0) - ps.Price(1), W: v.Width, H: ps.H, Min: 0.01}

	all := append(append([]int64(nil), times...), future...)
	for i, at := range all {
		if x, want := sp.X(float64(at)), v.X(float64(i)); math.Abs(x-want) > 1e-9 {
			t.Errorf("bar %d: X = %v, the chart's %v", i, x, want)
		}
	}
	// Lightweight Charts' coordinateToFloatIndex, View.FloatIndex, is half a bar less than the index whose X is
	// x: it gives i − 0.5 at bar i's middle. The chart takes the bar under x as its ceiling, the nearest middle.
	// Time is X's inverse through Position, and the nearest whole index is the chart's bar.
	for x := 0.0; x < v.Width; x += 37.3 {
		i, _ := sp.Axis().Position(sp.Time(x))
		if want := v.FloatIndex(x) + 0.5; math.Abs(i-want) > 1e-6 {
			t.Errorf("x %v: index %v, the chart's %v", x, i, want)
		}
		if got, want := int(math.Round(i)), v.IndexAt(x); got != want {
			t.Errorf("x %v: bar %d, the chart's %d", x, got, want)
		}
	}
	for _, p := range []float64{60000, 61234.56, 75000, 89900, 95000} {
		if y, want := sp.Y(p), ps.Y(p); math.Abs(y-want) > 1e-6 {
			t.Errorf("Y(%v) = %v, the chart's %v", p, y, want)
		}
	}
	// The price axis writes a symbol's prices with its decimals (scale.Conv's Fixed).
	for _, p := range []float64{65789.4321, -1234.5, 0.004, 999999.999} {
		if got, want := sp.PriceText(p), scale.FormatFixed(p, 2); got != want {
			t.Errorf("PriceText(%v) = %q, the axis's %q", p, got, want)
		}
	}
	for _, vol := range []float64{0, 533, 999.6, 3700, 31080, 532380, 1.5e6, 2.25e12, -4200} {
		if got, want := sp.VolumeText(vol), scale.FormatVolume(vol); got != want {
			t.Errorf("VolumeText(%v) = %q, the legend's %q", vol, got, want)
		}
	}
}

func TestBarSpacing(t *testing.T) {
	var sp Space = Linear{Bars: hours(5), StepS: 3600, Spacing: 7.5, Right: 700}
	if got := sp.BarSpacing(); got != 7.5 {
		t.Errorf("BarSpacing = %v", got)
	}
	if got := sp.X(4*3600) - sp.X(3*3600); got != sp.BarSpacing() {
		t.Errorf("two bars are %v apart", got)
	}
}

func TestLinearLog(t *testing.T) {
	sp := Linear{Bars: hours(5), StepS: 3600, Spacing: 6, Right: 700, Top: 100000, PerDp: 0.01, W: 800, H: 600, Log: true}
	for _, y := range []float64{0, 1, 123.4, 599} {
		if got := sp.Y(sp.Price(y)); math.Abs(got-y) > 1e-9 {
			t.Errorf("Y(Price(%v)) = %v", y, got)
		}
	}
	// Ten times the price is a hundred dp higher, wherever it is.
	if a, b := sp.Y(1000)-sp.Y(10000), sp.Y(10)-sp.Y(100); math.Abs(a-100) > 1e-9 || math.Abs(b-100) > 1e-9 {
		t.Errorf("a decade is %v and %v dp", a, b)
	}
	for _, p := range []float64{0, -5} {
		if y := sp.Y(p); finite(y) {
			t.Errorf("Y(%v) = %v on a log scale", p, y)
		}
	}
}

func TestLinearInverted(t *testing.T) {
	sp := Linear{Top: 70000, PerDp: 20, W: 800, H: 600, Inverted: true}
	if y := sp.Y(70000); y != 600 {
		t.Errorf("Top is at y %v, want the bottom", y)
	}
	if sp.Y(69000) <= sp.Y(68000) {
		t.Error("a higher price isn't lower on screen")
	}
	for _, y := range []float64{0, 50, 599} {
		if got := sp.Y(sp.Price(y)); math.Abs(got-y) > 1e-9 {
			t.Errorf("Y(Price(%v)) = %v", y, got)
		}
	}
	log := Linear{Top: 100000, PerDp: 0.01, H: 600, Log: true, Inverted: true}
	if y := log.Y(10000); math.Abs(y-500) > 1e-9 {
		t.Errorf("inverted log: Y(10000) = %v, want 500", y)
	}
}
