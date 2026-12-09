package drawings

import (
	"math"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart/scale"
)

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(b)) }

func index(t *testing.T, a Axis, at float64) float64 {
	t.Helper()
	i, ok := a.Index(at)
	if !ok {
		t.Fatalf("Index(%v) isn't ok", at)
	}
	return i
}

// A time between two bars is on the bar that holds it, the last at or before it (measurements 30.1).
func TestIndexBetweenBars(t *testing.T) {
	a := Axis{Times: []int64{0, 3600, 7200}, Step: 3600}
	for _, c := range [][2]float64{{0, 0}, {1800, 0}, {3600, 1}, {5400, 1}, {7200, 2}} {
		if got := index(t, a, c[0]); !near(got, c[1]) {
			t.Errorf("Index(%v) = %v, want %v", c[0], got, c[1])
		}
	}
}

func TestIndexAcrossAGap(t *testing.T) {
	a := Axis{Times: []int64{0, 3600, 90000}, Step: 3600} // a weekend after the second bar
	if got := index(t, a, 46800); got != 1 {              // on the Friday bar, not half way across the weekend
		t.Errorf("Index(46800) = %v, want 1", got)
	}
}

func TestIndexPastTheEnds(t *testing.T) {
	a := Axis{Times: []int64{0, 3600, 90000}, Step: 3600}
	if got := index(t, a, -7200); !near(got, -2) {
		t.Errorf("Index(-7200) = %v, want -2", got)
	}
	if got := index(t, a, 97200); !near(got, 4) {
		t.Errorf("Index(97200) = %v, want 4", got)
	}
}

func TestTimeIsTheInverse(t *testing.T) {
	for _, a := range []Axis{
		{Times: []int64{0, 3600, 90000, 93600, 97200}, Step: 3600},
		{Times: []int64{1000, 1060}, Future: []int64{1120, 1180, 5000, 5060, 5120, 5180, 5240, 5300, 5360, 5420}, Step: 60},
	} {
		for k := range 40 {
			i := -5 + 15*float64(k)/39
			at, ok := a.Time(i)
			if !ok {
				t.Fatalf("Time(%v) isn't ok", i)
			}
			got, _ := a.Position(at)
			if math.Abs(got-i) > 1e-9 {
				t.Errorf("Position(Time(%v)) = %v", i, got)
			}
			// Index is Time's inverse for a whole index among the bars, and for any before the first bar.
			if whole := i == math.Trunc(i); whole || i < 0 {
				if got := index(t, a, at); math.Abs(got-i) > 1e-9 {
					t.Errorf("Index(Time(%v)) = %v", i, got)
				}
			}
		}
	}
}

func TestSnap(t *testing.T) {
	a := Axis{Times: []int64{0, 3600, 7200}, Step: 3600}
	for _, c := range [][2]float64{{5399, 3600}, {5401, 7200}, {97000, 97200}, {-2000, -3600}, {3600, 3600}} {
		if got := a.Snap(c[0]); got != c[1] {
			t.Errorf("Snap(%v) = %v, want %v", c[0], got, c[1])
		}
	}
}

func TestNoBars(t *testing.T) {
	for _, a := range []Axis{{Step: 3600}, {Future: []int64{5, 6}, Step: 3600}} {
		if _, ok := a.Index(100); ok {
			t.Error("Index is ok without bars")
		}
		if _, ok := a.Time(1); ok {
			t.Error("Time is ok without bars")
		}
		if got := a.Snap(123.5); got != 123.5 {
			t.Errorf("Snap(123.5) = %v without bars", got)
		}
	}
}

func TestOneBar(t *testing.T) {
	a := Axis{Times: []int64{86400 * 100}, Step: 86400}
	if got := index(t, a, 86400*100); got != 0 {
		t.Errorf("the bar's index is %v", got)
	}
	if got := index(t, a, 86400*101); !near(got, 1) {
		t.Errorf("a day later is %v", got)
	}
	if at, _ := a.Time(-1); at != 86400*99 {
		t.Errorf("Time(-1) = %v", at)
	}
}

func TestNotANumber(t *testing.T) {
	a := Axis{Times: []int64{0, 3600}, Step: 3600}
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if i, ok := a.Index(v); ok {
			t.Errorf("Index(%v) = %v, ok", v, i)
		}
		if at, ok := a.Time(v); ok {
			t.Errorf("Time(%v) = %v, ok", v, at)
		}
	}
	// A step that isn't a number of seconds: past the ends there is nothing to go by.
	for _, step := range []float64{0, -1, math.NaN()} {
		b := Axis{Times: []int64{0, 3600}, Step: step}
		if i, ok := b.Position(1800); !ok || i != 0.5 {
			t.Errorf("step %v: Position between the bars = %v, %v", step, i, ok)
		}
		if i, ok := b.Index(7200); ok {
			t.Errorf("step %v: Index past the end = %v, ok", step, i)
		}
	}
}

// A day's bar is at 00:00 UTC; an hour's at the start of its hour.
var day0 = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC).Unix()

func TestADayPointOnAnHourChart(t *testing.T) {
	// A market open 14:00 to 20:00 UTC: hour bars 14:00 to 19:00 on two days. A point saved on the day
	// chart at the second day's 00:00 is on the bar that holds its time, the first day's 19:00 (30.1).
	var times []int64
	for d := range int64(2) {
		for h := int64(14); h < 20; h++ {
			times = append(times, day0+d*86400+h*3600)
		}
	}
	a := Axis{Times: times, Step: 3600}
	if got := index(t, a, float64(day0+86400)); got != 5 {
		t.Errorf("Index = %v, want 5", got)
	}
	// On a chart of every hour the same point is on its hour's bar.
	var all []int64
	for h := range int64(48) {
		all = append(all, day0+h*3600)
	}
	if got := index(t, Axis{Times: all, Step: 3600}, float64(day0+86400)); got != 24 {
		t.Errorf("on every hour: %v, want 24", got)
	}
}

func TestAnHourPointOnADayChart(t *testing.T) {
	a := Axis{Times: []int64{day0, day0 + 86400, day0 + 2*86400}, Step: 86400}
	// 06:00, 12:00, 18:00 and 23:00 of a day are all on that day's bar, as 30.1's two Trendlines.
	for _, h := range []int64{6, 12, 18, 23} {
		if got := index(t, a, float64(day0+86400+h*3600)); got != 1 {
			t.Errorf("%02d:00 on the second day is %v, want 1", h, got)
		}
	}
	// Snapped, it is the day's bar, the nearest.
	if got := a.Snap(float64(day0 + 86400 + 10*3600)); got != float64(day0+86400) {
		t.Errorf("Snap = %v", got)
	}
}

// The chart gives the bars to come the times of last week's (stage 1c, chart/future.go), and its time axis and
// crosshair print those. A point there is saved with the time the axis shows, and comes back to the same place.
func TestTheBarsToComeHaveTheChartsTimes(t *testing.T) {
	// A week of a market open 14:00 to 20:00 on weekdays, the last bar a Friday's 19:00.
	monday := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC).Unix()
	var times []int64
	for d := range int64(5) {
		for h := int64(14); h < 20; h++ {
			times = append(times, monday+d*86400+h*3600)
		}
	}
	future := scale.Future(nil, times, scale.Bars{Sec: 3600}, 20)
	a := Axis{Times: times, Future: future, Step: 3600}
	last := float64(len(times) - 1)
	for k, ft := range future {
		at, ok := a.Time(last + float64(k+1))
		if !ok || at != float64(ft) {
			t.Errorf("Time(last + %d) = %v, want the chart's %v", k+1, at, ft)
		}
		if got := index(t, a, float64(ft)); got != last+float64(k+1) {
			t.Errorf("Index(%v) = %v, want %v", ft, got, last+float64(k+1))
		}
		if got := a.Snap(float64(ft) + 1000); got != float64(ft) {
			t.Errorf("Snap(%v + 1000) = %v", ft, got)
		}
	}
	// The first bar to come is Monday's 14:00, not Friday's 20:00.
	if future[0] != monday+7*86400+14*3600 {
		t.Fatalf("scale.Future's first bar is %v", time.Unix(future[0], 0).UTC())
	}
	// Past them, a step a bar from the last bar, as without them.
	end := float64(future[len(future)-1])
	if got, want := index(t, a, end+7200), last+(end+7200-float64(times[len(times)-1]))/3600; got != want {
		t.Errorf("past the bars to come: %v, want %v", got, want)
	}
	// Without them, a step a bar from the last bar, as the browser does.
	if got := index(t, Axis{Times: times, Step: 3600}, float64(future[0])); got != last+float64(future[0]-times[len(times)-1])/3600 {
		t.Errorf("without the bars to come: %v", got)
	}
}

// A point's index doesn't depend on how many bars to come the chart made: the same with any Future that
// reaches its time, and the browser's with any that doesn't.
func TestFuturesLengthDoesntMoveAPoint(t *testing.T) {
	monday := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC).Unix()
	var times []int64
	for d := range int64(5) {
		for h := int64(14); h < 20; h++ {
			times = append(times, monday+d*86400+h*3600)
		}
	}
	long := scale.Future(nil, times, scale.Bars{Sec: 3600}, 200)
	at := float64(long[150])
	reach := Axis{Times: times, Future: long, Step: 3600}
	browser := Axis{Times: times, Step: 3600}
	for _, n := range []int{151, 160, 200} {
		a := Axis{Times: times, Future: long[:n], Step: 3600}
		if got, want := index(t, a, at), index(t, reach, at); got != want {
			t.Errorf("%d bars to come: %v, with 200: %v", n, got, want)
		}
	}
	for _, n := range []int{0, 1, 64, 150} {
		a := Axis{Times: times, Future: long[:n], Step: 3600}
		if got, want := index(t, a, at), index(t, browser, at); got != want {
			t.Errorf("%d bars to come: %v, without any: %v", n, got, want)
		}
		// Time is Index's inverse there too.
		if back, _ := a.Time(index(t, a, at)); back != at {
			t.Errorf("%d bars to come: Time(Index(t)) = %v, want %v", n, back, at)
		}
	}
	// Time keeps going forwards across the indices Index leaves out.
	a := Axis{Times: times, Future: long[:64], Step: 3600}
	prev := math.Inf(-1)
	for i := 0.0; i < 500; i += 0.5 {
		at, _ := a.Time(i)
		if at < prev {
			t.Fatalf("Time(%v) = %v is before Time(%v) = %v", i, at, i-0.5, prev)
		}
		prev = at
	}
}

// Bars with the same time, as a chart type can make: the last of them, but the first at the start, as the
// browser's logicalOf.
func TestIndexOfBarsWithOneTime(t *testing.T) {
	a := Axis{Times: []int64{0, 100, 100, 100, 200, 200}, Step: 100}
	for _, c := range [][3]float64{{100, 3, 3}, {150, 3.5, 3}, {200, 5, 5}, {50, 0.5, 0}} {
		if got, _ := a.Position(c[0]); got != c[1] {
			t.Errorf("Position(%v) = %v, want %v", c[0], got, c[1])
		}
		if got := index(t, a, c[0]); got != c[2] {
			t.Errorf("Index(%v) = %v, want %v", c[0], got, c[2])
		}
	}
	if got := index(t, Axis{Times: []int64{100, 100, 200}, Step: 100}, 100); got != 0 {
		t.Errorf("at the first bar: %v", got)
	}
}

// monotone fails the test where Index goes backwards between from and to, sampled every `every` seconds.
func monotone(t *testing.T, name string, a Axis, from, to, every float64) {
	t.Helper()
	prev := math.Inf(-1)
	for at := from; at <= to; at += every {
		i := index(t, a, at)
		if i < prev {
			t.Fatalf("%s: Index(%v) = %v is left of Index(%v) = %v", name, at, i, at-every, prev)
		}
		prev = i
	}
}

// Past the bars to come, a time is a timeframe's step a bar from the last bar: bars to come are never closer
// together than that, so a time past their end is right of it. The last two bars' distance can be a weekend
// or a holiday, three or four days on a daily chart, which put the first day past them left of bars it comes
// after.
func TestIndexPastTheBarsToComeGoesOn(t *testing.T) {
	const day = 86400
	monday := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC).Unix()
	weekdays := func(from int64, n int) []int64 {
		var out []int64
		for d := from; len(out) < n; d += day {
			if wd := time.Unix(d, 0).UTC().Weekday(); wd != time.Saturday && wd != time.Sunday {
				out = append(out, d)
			}
		}
		return out
	}
	// Daily bars ending Friday and Monday: the last two bars are a weekend apart.
	weekend := weekdays(monday, 11)
	// Daily bars ending Thursday and Tuesday: Friday was a holiday and the weekend followed.
	holiday := append(weekdays(monday, 4), monday+8*day)
	for _, c := range []struct {
		name  string
		times []int64
	}{{"over a weekend", weekend}, {"over a holiday", holiday}} {
		n := len(c.times)
		future := weekdays(c.times[n-1]+day, 20)
		a := Axis{Times: c.times, Future: future, Step: float64(c.times[n-1] - c.times[n-2]), Frame: day}
		end := float64(future[len(future)-1])
		if got := index(t, a, end+day); got < float64(n-1+len(future)) {
			t.Errorf("%s: a day past the bars to come is at %v, left of their end at %d", c.name, got, n-1+len(future))
		}
		monotone(t, c.name, a, float64(c.times[0])-5*day, end+60*day, 3600)
		for _, at := range []float64{end + day, end + 10*day + 3600} {
			if back, _ := a.Time(index(t, a, at)); back != at {
				t.Errorf("%s: Time(Index(%v)) = %v", c.name, at, back)
			}
		}
		// Without the bars to come, as the browser: by Step.
		b := Axis{Times: c.times, Step: a.Step, Frame: day}
		if got, want := index(t, b, end+day), float64(n-1)+(end+day-float64(c.times[n-1]))/a.Step; got != want {
			t.Errorf("%s without bars to come: %v, want %v", c.name, got, want)
		}
	}
	// Months are 28 to 31 days and a month's timeframe counts 30: just past a February the step from the last
	// bar falls short of the bars to come, and those times stay at their end.
	jan := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	months := Axis{Times: []int64{jan - 31*day, jan}, Future: []int64{jan + 31*day, jan + 59*day}, Step: 31 * day, Frame: 30 * day}
	monotone(t, "monthly", months, float64(jan-40*day), float64(jan+120*day), 3600)
}
