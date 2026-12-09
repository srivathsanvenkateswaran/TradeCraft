package drawings

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"tradecraft/internal/series"
)

// days is n daily bars from day 0 at 00:00 UTC, with the volume vol(i).
func days(n int, vol func(i int) float64) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		bars[i] = series.Candle{Time: int64(i) * 86400, Open: 60000, High: 61000, Low: 59000, Close: 60500, Volume: vol(i)}
	}
	return bars
}

// daySpace is a pane over bars of a day each, 10 dp apart, prices 100 a dp down from 80,000.
func daySpace(bars []series.Candle) Linear {
	return Linear{Bars: bars, StepS: 86400, Spacing: 10, Right: 10 * float64(len(bars)-1), Top: 80000, PerDp: 100,
		W: 1000, H: 800, Min: 0.01}
}

// From 59,500 to 71,884.16 over 33 daily bars: the change, its percent and its price steps, the bars and the
// time between them, and the volume of the bars from the first point's to the second's, both counted.
func TestStatsOf(t *testing.T) {
	bars := days(60, func(i int) float64 { return 1000 + float64(i) })
	sp := daySpace(bars)
	a, b := Point{5 * 86400, 59500}, Point{38 * 86400, 71884.16}
	s := StatsOf(sp, a, b)
	vol := 0.0
	for i := 5; i <= 38; i++ {
		vol += 1000 + float64(i)
	}
	if !near(s.Change, 12384.16) || !near(s.Percent, 12384.16/59500*100) || s.Ticks != 1238416 || s.Bars != 33 ||
		s.Seconds != 2851200 || s.Volume != vol || !s.HasVolume {
		t.Errorf("the stats are %+v; want the volume %v", s, vol)
	}
	// The other way round, every number is the other way.
	r := StatsOf(sp, b, a)
	if !near(r.Change, -12384.16) || r.Ticks != -1238416 || r.Bars != -33 || r.Seconds != -2851200 || r.Volume != vol {
		t.Errorf("the stats the other way are %+v", r)
	}
}

// The price line: the change as the price axis writes a price, the percent with two decimals and the change
// in price steps with thousands separators; downward each with U+2212 (measurements 25.4, 30.4).
func TestPriceLine(t *testing.T) {
	sp := smallSpace()
	if got := (Stats{Change: 12384.16, Percent: 20.82, Ticks: 1238416}).PriceLine(sp); got != "12,384.16 (20.82%) 1,238,416" {
		t.Errorf("upward: %q", got)
	}
	if got := (Stats{Change: -30272.97, Percent: -26.82, Ticks: -3027297}).PriceLine(sp); got != "−30,272.97 (−26.82%) −3,027,297" {
		t.Errorf("downward: %q", got)
	}
	if got := (Stats{Change: 0.5, Percent: 0.004, Ticks: 50}).PriceLine(sp); got != "0.50 (0.00%) 50" {
		t.Errorf("small: %q", got)
	}
}

// The time line: the bars, then the calendar time between the points in days and hours, a part of zero left
// out, never weeks or years; leftward both with an ASCII hyphen; both points on one bar, nothing after the
// comma (measurements 30.4). Minutes are (P).
func TestTimeLine(t *testing.T) {
	h, d := 3600.0, 86400.0
	for _, c := range []struct {
		bars int
		secs float64
		want string
	}{
		{33, 33 * d, "33 bars, 33d"},
		{26, 26 * h, "26 bars, 1d 2h"},
		{49, 49 * h, "49 bars, 2d 1h"},
		{150, 150 * h, "150 bars, 6d 6h"},
		{24, 24 * h, "24 bars, 1d"},
		{5, 5 * h, "5 bars, 5h"},
		{1, h, "1 bars, 1h"},
		{400, 400 * d, "400 bars, 400d"},
		{-5, -5 * h, "-5 bars, -5h"},
		{-30, -30 * d, "-30 bars, -30d"},
		{11, 5.5 * h, "11 bars, 5h 30m"},
		{3, 45 * 60, "3 bars, 45m"},
		// Seconds charts (P): no range under an hour was measured.
		{20, 20, "20 bars, 20s"},
		{30, 30, "30 bars, 30s"},
		{90, 90, "90 bars, 1m 30s"},
		{10, 300, "10 bars, 5m"},
		{-15, -45, "-15 bars, -45s"},
		{181, 3*h + 90, "181 bars, 3h 1m 30s"},
		{0, 0, "0 bars, "},
	} {
		if got := (Stats{Bars: c.bars, Seconds: c.secs}).TimeLine(); got != c.want {
			t.Errorf("%d bars over %v s: %q, want %q", c.bars, c.secs, got, c.want)
		}
	}
	// 30 daily bars of a market that closes at weekends: 42 days, not 30.
	var bars []series.Candle
	for day := int64(0); len(bars) < 40; day++ {
		if wd := (day + 4) % 7; wd != 0 && wd != 6 { // day 0 is a Thursday, 1 Jan 1970
			bars = append(bars, series.Candle{Time: day * 86400, Close: 1})
		}
	}
	sp := daySpace(bars)
	sp.StepS = 86400
	if got := StatsOf(sp, Point{float64(bars[1].Time), 1}, Point{float64(bars[31].Time), 1}).TimeLine(); got != "30 bars, 42d" {
		t.Errorf("30 weekdays: %q", got)
	}
}

// "Vol " and the volume as the legend writes it, with a narrow no-break space before the K (30.4).
func TestVolumeLine(t *testing.T) {
	sp := smallSpace()
	for _, c := range []struct {
		v    float64
		want string
	}{{28390, "Vol 28.39 K"}, {532380, "Vol 532.38 K"}, {1.5e6, "Vol 1.5 M"}, {640, "Vol 640"}} {
		if got := (Stats{Volume: c.v, HasVolume: true}).VolumeLine(sp); got != c.want {
			t.Errorf("%v: %q, want %q", c.v, got, c.want)
		}
	}
}

// Without volume the line stays and reads "Vol 0" (30.4, on FX_IDC:EURUSD), and a Date range's label keeps
// its two lines.
func TestAVolumeOfZero(t *testing.T) {
	bars := days(20, func(i int) float64 {
		if i%2 == 0 {
			return math.NaN()
		}
		return 0
	})
	sp := daySpace(bars)
	s := StatsOf(sp, Point{2 * 86400, 60000}, Point{12 * 86400, 61000})
	if s.Volume != 0 || s.HasVolume {
		t.Errorf("the stats are %+v", s)
	}
	if got := s.VolumeLine(sp); got != "Vol 0" {
		t.Errorf("the volume line is %q", got)
	}
	d := drawingOf(t, "daterange", nil, Point{2 * 86400, 60000}, Point{12 * 86400, 61000})
	sc := sceneOf(d, sp, Look{})
	if len(sc.Labels) != 1 || len(sc.Labels[0].Lines) != 2 || sc.Labels[0].Lines[1] != "Vol 0" {
		t.Errorf("the labels are %+v", sc.Labels)
	}
}

// Both points one: no change, no percent, no bars, no time, and nothing that isn't a number.
func TestARangeOfNothing(t *testing.T) {
	sp := smallSpace()
	p := small(100, 150)
	s := StatsOf(sp, p, p)
	if s.Change != 0 || s.Percent != 0 || s.Ticks != 0 || s.Bars != 0 || s.Seconds != 0 {
		t.Errorf("the stats are %+v", s)
	}
	if got := s.TimeLine(); got != "0 bars, " {
		t.Errorf("the time line is %q", got)
	}
	if got := s.PriceLine(sp); got != "0.00 (0.00%) 0" {
		t.Errorf("the price line is %q", got)
	}
	for _, typ := range []string{"pricerange", "daterange", "measure"} {
		sc := sceneOf(drawingOf(t, typ, nil, p, p), sp, Look{})
		noNaN(t, &sc)
		if len(sc.Labels) != 1 {
			t.Errorf("%s: %d labels", typ, len(sc.Labels))
		}
	}
}

// The second point five bars past the last: five more bars counted, from the times, and the volume of the
// bars there are.
func TestARangeBeyondTheBars(t *testing.T) {
	bars := days(20, func(int) float64 { return 10 })
	sp := daySpace(bars)
	s := StatsOf(sp, Point{15 * 86400, 60000}, Point{24 * 86400, 61000})
	if s.Bars != 9 || s.Seconds != 9*86400 || s.Volume != 50 {
		t.Errorf("the stats are %+v; want 9 bars and the volume of bars 15 to 19", s)
	}
}

// A range from a price of 0 has no percent, rather than an infinite one.
func TestARangeFromAPriceOfZero(t *testing.T) {
	sp := smallSpace()
	s := StatsOf(sp, small(100, 300), small(200, 100))
	if s.Percent != 0 || s.Change != 200 {
		t.Errorf("the stats are %+v", s)
	}
	if got := s.PriceLine(sp); got != "200.00 (0.00%) 20,000" {
		t.Errorf("the price line is %q", got)
	}
}

// A change of more price steps than an int64 holds is written whole: 10^12 at a step of 10^-8.
func TestHugePriceSteps(t *testing.T) {
	sp := smallSpace()
	sp.Min = 1e-8
	s := StatsOf(sp, Point{0, 0}, Point{3600, 1e12})
	if s.Ticks != 1e20 {
		t.Errorf("%v steps", s.Ticks)
	}
	got := s.PriceLine(sp)
	if want := " 100,000,000,000,000,000,000"; !strings.HasSuffix(got, want) {
		t.Errorf("the price line is %q, want it to end in %q", got, want)
	}
	if down := (Stats{Change: -1e12, Ticks: -1e20}).PriceLine(sp); !strings.HasSuffix(down, " −100,000,000,000,000,000,000") {
		t.Errorf("downward: %q", down)
	}
}

// A change smaller than a price step has no sign, and is a rise: each part of the price line takes its sign
// from its own rounded number, and a Measure of it is blue with its label above.
func TestAChangeUnderAStep(t *testing.T) {
	sp := smallSpace()
	for _, c := range []struct {
		s    Stats
		want string
	}{
		{Stats{Change: -0.001, Percent: -0.001, Ticks: 0}, "0.00 (0.00%) 0"},
		{Stats{Change: -0.01, Percent: -0.001, Ticks: -1}, "−0.01 (0.00%) −1"},
		{Stats{Change: -0.004, Percent: -0.5, Ticks: 0}, "0.00 (−0.50%) 0"},
	} {
		if got := c.s.PriceLine(sp); got != c.want {
			t.Errorf("%+v: %q, want %q", c.s, got, c.want)
		}
	}
	a, b := Point{100 / 10 * 3600, 100}, Point{250 / 10 * 3600, 99.999}
	if got := StatsOf(sp, a, b).PriceLine(sp); got != "0.00 (0.00%) 0" {
		t.Errorf("100 to 99.999: %q", got)
	}
	d := Drawing{Info: infoOf(t, "tool:measure"), Points: []Point{a, b}}
	s := sceneOf(d, sp, Look{})
	if s.Fills[0].Color != (color.NRGBA{41, 98, 255, 51}) || s.Labels[0].V != AlignEnd {
		t.Errorf("100 to 99.999 measures %v with its label %v", s.Fills[0].Color, s.Labels[0].V)
	}
}

func infoOf(t *testing.T, id string) *Info {
	t.Helper()
	info, ok := InfoOf(id)
	if !ok {
		t.Fatalf("no %s", id)
	}
	return info
}

// countingSpace is a Space that counts the bars read.
type countingSpace struct {
	Linear
	reads *int
}

func (c countingSpace) Bar(i int) (series.Candle, bool) { *c.reads++; return c.Linear.Bar(i) }

// A Price range reads no bars when it is built: it shows no volume. A Date range reads those it spans.
func TestAPriceRangeSumsNoVolume(t *testing.T) {
	reads := 0
	sp := countingSpace{daySpace(days(60, func(int) float64 { return 1 })), &reads}
	a, b := Point{5 * 86400, 60000}, Point{38 * 86400, 61000}
	sceneOf(drawingOf(t, "pricerange", nil, a, b), sp, Look{})
	if reads != 0 {
		t.Errorf("a Price range read %d bars", reads)
	}
	sceneOf(drawingOf(t, "daterange", nil, a, b), sp, Look{})
	if reads != 34 {
		t.Errorf("a Date range read %d bars, want the 34 it spans", reads)
	}
}
