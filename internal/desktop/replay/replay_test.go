package replay

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// day is 2026-01-05 00:00 UTC, a Monday.
var day = time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC).Unix()

// hourly is n hourly bars from start on.
func hourly(n int, start int64) []series.Candle {
	return every(n, start, 3600)
}

// every is n bars step seconds apart from start on, each with prices of its index.
func every(n int, start, step int64) []series.Candle {
	out := make([]series.Candle, n)
	for i := range out {
		p := float64(100 + i)
		out[i] = series.Candle{Time: start + int64(i)*step, Open: p, High: p + 1, Low: p - 1, Close: p + 0.5, Volume: 1}
	}
	return out
}

func TestNextByBars(t *testing.T) {
	bars := hourly(10, day)
	// At the end of the third bar, the next moment is the end of the fourth.
	if got, want := Next(bars, "", "1h", day+3*3600, ""), day+4*3600; got != want {
		t.Errorf("1h: next is %d, want %d", got, want)
	}
	// A stock's daily bars: Friday, then Monday. From the end of Friday's bar the next is Monday's end.
	fri := day + 4*86400
	mon := day + 7*86400
	stock := []series.Candle{{Time: fri, Close: 1}, {Time: mon, Close: 2}}
	if got, want := Next(stock, "", "1D", fri+86400, ""), mon+86400; got != want {
		t.Errorf("1D over a weekend: next is %v, want %v", time.Unix(got, 0).UTC(), time.Unix(want, 0).UTC())
	}
	// Past the last bar: one interval on.
	if got, want := Next(bars, "", "1h", day+10*3600, ""), day+11*3600; got != want {
		t.Errorf("past the bars: next is %d, want %d", got, want)
	}
}

func TestNextByStep(t *testing.T) {
	bars := every(3, day, 86400)
	at := day + 86400 // the end of the first day
	if got, want := Next(bars, "", "1D", at, "1h"), at+3600; got != want {
		t.Errorf("1D with 1h steps: next is %d, want %d", got, want)
	}
	// The last hour of a day ends with the day.
	if got, want := Next(bars, "", "1D", at+23*3600, "1h"), at+86400; got != want {
		t.Errorf("the day's last step: next is %d, want %d", got, want)
	}
	// A step as long as the bar is the bar's end.
	if got, want := Next(bars, "", "1D", at, "1D"), at+86400; got != want {
		t.Errorf("a step of the chart's interval: next is %d, want %d", got, want)
	}
}

func TestCutIsTheLastFinishedBar(t *testing.T) {
	bars := hourly(10, day)
	open, ok := Cut(bars, "", "1h", day+3*3600+1800) // within the fourth bar: the third has ended
	if !ok || open != day+2*3600 {
		t.Errorf("cut is %d %v, want the third bar's open %d", open, ok, day+2*3600)
	}
	open, ok = Cut(bars, "", "1h", day+3*3600) // at the third's end exactly
	if !ok || open != day+2*3600 {
		t.Errorf("at a bar's end, the cut is %d %v, want %d", open, ok, day+2*3600)
	}
	open, ok = Cut(bars, "", "1h", day+100*3600)
	if !ok || open != bars[9].Time {
		t.Errorf("after the bars, the cut is %d %v, want the last bar", open, ok)
	}
	// Monthly bars end with their month.
	months := []series.Candle{{Time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Unix()}, {Time: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC).Unix()}}
	open, ok = Cut(months, "", "1M", time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC).Unix())
	if !ok || open != months[0].Time {
		t.Errorf("monthly: the cut is %d %v, want January", open, ok)
	}
}

func TestCutBeforeTheFirstBar(t *testing.T) {
	bars := hourly(10, day)
	if _, ok := Cut(bars, "", "1h", day+1800); ok {
		t.Error("a moment inside the first bar has a cut")
	}
	if _, ok := Cut(nil, "", "1h", day); ok {
		t.Error("no bars have a cut")
	}
}

func TestStepsDivideTheChartInterval(t *testing.T) {
	for _, c := range []struct {
		tf   string
		want []string
	}{
		{"5m", []string{"1m", "5m"}},
		{"17m", []string{"1m"}},
		{"1h", []string{"1m", "2m", "3m", "5m", "10m", "15m", "30m", "1h"}},
		{"4h", []string{"1m", "2m", "3m", "5m", "10m", "15m", "30m", "1h", "2h", "4h"}},
		{"1D", []string{"1m", "2m", "3m", "5m", "10m", "15m", "30m", "45m", "1h", "2h", "3h", "4h", "1D"}},
		{"1m", []string{"1m"}},
		{"30s", nil},
	} {
		if got := Steps(c.tf); !slices.Equal(got, c.want) {
			t.Errorf("Steps(%s) = %v, want %v", c.tf, got, c.want)
		}
	}
}

func TestStepsOnAWeeklyOrMonthlyChartAreOnly1D(t *testing.T) {
	for _, tf := range []string{"1W", "1M", "3M"} {
		if got := Steps(tf); !slices.Equal(got, []string{"1D"}) {
			t.Errorf("Steps(%s) = %v, want 1D only", tf, got)
		}
	}
}

func TestStepsWithSeveralChartsDivideEveryInterval(t *testing.T) {
	for _, c := range []struct {
		tfs  []string
		want []string
	}{
		{[]string{"5m", "1D"}, []string{"1m", "5m"}},
		{[]string{"2m", "17m"}, []string{"1m"}},
		{[]string{"1D", "1W"}, Steps("1D")},
		{[]string{"1W", "1M"}, []string{"1D"}},
		// With intraday charts in the list a weekly or monthly one counts as a day (TradingView's help pages,
		// section 33.8: the list is bounded by the smallest chart and holds what divides every chart's).
		{[]string{"5m", "1W"}, []string{"1m", "5m"}},
		{[]string{"15m", "1D", "1W"}, []string{"1m", "3m", "5m", "15m"}},
		{[]string{"1h", "1M"}, []string{"1m", "2m", "3m", "5m", "10m", "15m", "30m", "1h"}},
	} {
		if got := Steps(c.tfs...); !slices.Equal(got, c.want) {
			t.Errorf("Steps(%v) = %v, want %v", c.tfs, got, c.want)
		}
	}
}

func TestAutoStepIsTheLargestCommonInterval(t *testing.T) {
	for _, c := range []struct {
		tfs  []string
		want string
	}{
		{[]string{"17m"}, "17m"},
		{[]string{"1W"}, "1W"},
		{[]string{"1h", "4h", "1D"}, "1h"},
		{[]string{"1D", "1h", "4h"}, "1h"},
		{[]string{"5m", "1D"}, "5m"},
		{[]string{"2m", "17m"}, "1m"},
		{[]string{"1D", "1W"}, "1D"},
		{[]string{"1W", "1M"}, "1D"},
		{[]string{"4h", "4h"}, "4h"},
		{[]string{"1h", "1W"}, "1h"},
		{[]string{"4h", "1W"}, "4h"},
		{[]string{"1h", "1M"}, "1h"},
		{[]string{"15m", "1D", "1W"}, "15m"},
	} {
		if got := AutoStep(c.tfs...); got != c.want {
			t.Errorf("AutoStep(%v) = %q, want %q", c.tfs, got, c.want)
		}
	}
}

func TestStartOfBar(t *testing.T) {
	bars := hourly(10, day)
	if got, ok := StartOfBar(bars, day+3*3600+59); !ok || got != day+3*3600 {
		t.Errorf("StartOfBar inside the fourth bar = %d %v", got, ok)
	}
	if got, ok := StartOfBar(bars, day-5); !ok || got != day {
		t.Errorf("StartOfBar before the bars = %d %v, want the first bar", got, ok)
	}
	if _, ok := StartOfBar(nil, day); ok {
		t.Error("StartOfBar without bars")
	}
}

func TestFirstAvailable(t *testing.T) {
	bars := hourly(500, day)
	if got, ok := FirstAvailable(bars); !ok || got != bars[100].Time {
		t.Errorf("FirstAvailable = %d %v, want the 101st bar", got, ok)
	}
	if got, ok := FirstAvailable(bars[:50]); !ok || got != bars[49].Time {
		t.Errorf("FirstAvailable of 50 bars = %d %v, want the last", got, ok)
	}
	if _, ok := FirstAvailable(nil); ok {
		t.Error("FirstAvailable without bars")
	}
}

func TestRandomIsInItsRange(t *testing.T) {
	bars := hourly(500, day)
	r := rand.New(rand.NewPCG(1, 2))
	seen := map[int64]bool{}
	for range 4000 {
		got, ok := Random(bars, r)
		// The 100th bar is bars[99], the 100th from the end bars[400]: both are in the range.
		if !ok || got < bars[99].Time || got > bars[400].Time {
			t.Fatalf("Random = %d %v, out of the 100th to the 100th from the end", got, ok)
		}
		seen[got] = true
	}
	if len(seen) < 280 || !seen[bars[99].Time] || !seen[bars[400].Time] {
		t.Errorf("Random picked %d different bars of 302, the ends %v %v", len(seen), seen[bars[99].Time], seen[bars[400].Time])
	}
	if got, ok := Random(bars[:20], r); !ok || got != bars[19].Time {
		t.Errorf("Random of 20 bars = %d %v", got, ok)
	}
}

func TestSpeedsAreTradingViews(t *testing.T) {
	want := []float64{0.1, 0.3, 0.5, 1, 3, 5, 10}
	if got := Speeds(); !slices.Equal(got, want) {
		t.Errorf("Speeds = %v, want %v", got, want)
	}
	if DefaultSpeed != 1 {
		t.Errorf("DefaultSpeed = %v", DefaultSpeed)
	}
}

func TestEnd(t *testing.T) {
	if got := End(day, "4h"); got != day+4*3600 {
		t.Errorf("End 4h = %d", got)
	}
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	if got, want := End(jan, "1M"), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC).Unix(); got != want {
		t.Errorf("End 1M = %d, want %d", got, want)
	}
	if got, want := End(jan, "3M"), time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC).Unix(); got != want {
		t.Errorf("End 3M = %d, want %d", got, want)
	}
}

// AAPL's 3D bar of 11 Dec 2026 holds the sessions of 11, 14 and 15 Dec: it ends at 16 Dec, not at 14 Dec, and a
// step from the bar before goes there in one. BTCUSDT's 3D bars are calendar days.
func TestAStocksThreeDaysEndAfterTheirSessions(t *testing.T) {
	d := func(day int) int64 { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC).Unix() }
	bars := []series.Candle{{Time: d(8)}, {Time: d(11)}, {Time: d(16)}}
	if got := EndAt(bars, 1, "US:AAPL", "3D"); got != d(16) {
		t.Errorf("EndAt = %v, want 16 Dec", time.Unix(got, 0).UTC())
	}
	if got := Next(bars, "US:AAPL", "3D", d(11), ""); got != d(16) {
		t.Errorf("Next from 11 Dec = %v, want 16 Dec", time.Unix(got, 0).UTC())
	}
	for _, at := range []int64{d(14), d(15) + 21*3600} {
		if k, _ := CutIndex(bars, "US:AAPL", "3D", at); k != 0 {
			t.Errorf("at %v the cut is bar %d, want the 8 Dec bar", time.Unix(at, 0).UTC(), k)
		}
	}
	if got := EndAt(bars, 1, "BINANCE:BTCUSDT", "3D"); got != d(14) {
		t.Errorf("BTCUSDT's EndAt = %v, want 14 Dec", time.Unix(got, 0).UTC())
	}
}
