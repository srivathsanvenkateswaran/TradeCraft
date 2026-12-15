package shell

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/series"
)

func TestKeepOlder(t *testing.T) {
	old := testBars(500, testStart)
	tail := func(n int) []series.Candle { return slices.Clone(old[len(old)-n:]) }
	scaled := func(bars []series.Candle, by float64) []series.Candle {
		for i := range bars {
			bars[i].Open, bars[i].High, bars[i].Low, bars[i].Close = bars[i].Open*by, bars[i].High*by, bars[i].Low*by, bars[i].Close*by
		}
		return bars
	}
	newer := append(tail(7), series.Candle{Time: testStart.Add(time.Hour).Unix(), Open: 1, High: 1, Low: 1, Close: 1})
	forming := tail(7)
	forming[6].Close *= 1.03 // the bar that is forming moved since the chart's copy
	apart := testBars(7, testStart.Add(48*time.Hour))
	offset := tail(7)
	for i := range offset {
		offset[i].Time += 60
	}
	onlyForming := tail(1)
	oneOff := tail(7)
	oneOff[2].Close *= 1.2
	premarket := append([]series.Candle{{Time: old[493].Time - 1800, Open: 101, High: 101, Low: 101, Close: 101}}, tail(7)...)
	for _, c := range []struct {
		name   string
		symbol string
		got    []series.Candle
		want   int  // bars after it
		joined bool // the older bars are in front
		why    bool // a reason is given for not joining
	}{
		{"today's bars of another source of the same stock", "US:AAPL", tail(7), 500, true, false},
		{"with a bar the chart didn't have", "US:AAPL", newer, 501, true, false},
		{"the forming bar differs", "US:AAPL", forming, 500, true, false},
		{"a rounding apart", "US:AAPL", scaled(tail(7), 1.0004), 500, true, false},
		{"a first minute's price apart", "US:AAPL", scaled(tail(7), 0.99), 500, true, false},
		{"a split between the two", "US:AAPL", scaled(tail(7), 0.5), 7, false, true},
		{"a three for two split", "US:AAPL", scaled(tail(7), 2.0/3), 7, false, true},
		{"no bar at the same time", "US:AAPL", offset, 500, true, false}, // the chart's bar that reaches into the answer's first goes
		{"no bar at the same time, and a split", "US:AAPL", scaled(slices.Clone(offset), 0.5), 7, false, true},
		{"only the forming bar at the same time", "US:AAPL", onlyForming, 500, true, false},
		{"only the forming bar, at half the price", "US:AAPL", scaled(tail(1), 0.5), 1, false, true},
		{"one bar in seven is off", "US:AAPL", oneOff, 500, true, false},
		{"a bar that starts inside the chart's last older one", "US:AAPL", premarket, 500, true, false},
		{"bars that don't reach the chart's", "US:AAPL", apart, 7, false, true}, // two days on: trading hours lie between
		{"as many bars as the chart has", "US:AAPL", slices.Clone(old), 500, false, false},
		{"more bars than the chart has", "US:AAPL", testBars(600, testStart), 600, false, false},
		{"an exchange that another may stand in for", "BINANCE:BTCUSDT", tail(7), 7, false, false},
		{"an Indian stock", "NSE:RELIANCE", tail(7), 7, false, false},
	} {
		got, why := keepOlder(c.symbol, 3600, old, c.got)
		joined := len(got) > 0 && got[0].Time == old[0].Time && len(got) > len(c.got)
		if len(got) != c.want || joined != c.joined || (why != "") != c.why {
			t.Errorf("%s: %d bars, joined %v, reason %q; want %d, %v", c.name, len(got), joined, why, c.want, c.joined)
		}
		if c.joined {
			if !slices.IsSortedFunc(got, func(a, b series.Candle) int { return int(a.Time - b.Time) }) || !slices.Equal(got[len(got)-len(c.got):], c.got) {
				t.Errorf("%s: the joined bars aren't the older ones and then the answer's", c.name)
			}
			if i := len(got) - len(c.got); got[i].Time < got[i-1].Time+3600 {
				t.Errorf("%s: at the seam the bars at %d and %d cover the same time", c.name, got[i-1].Time, got[i].Time)
			}
		}
	}
	if got, why := keepOlder("US:AAPL", 3600, nil, tail(3)); len(got) != 3 || why != "" {
		t.Errorf("without older bars: %d, %q", len(got), why)
	}
}

// Yahoo rests and Nasdaq answers for a US stock, with today's bars only: the chart keeps the bars it had
// before them, and its place. For a symbol of an exchange that another exchange stands in for, the answer
// replaces the chart, as before.
func TestAUSChartKeepsItsHistoryWhenAnotherSourceAnswers(t *testing.T) {
	for _, c := range []struct {
		symbol string
		want   int
	}{{"US:AAPL", 500}, {"BINANCE:BTCUSDT", 7}} {
		quiet(t)
		ts := openTestShellWith(t, `{"panes":[{"symbol":"`+c.symbol+`","tf":"1h"}]}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
			f.bars = openBars
		})
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		waitForSources(t, ts)
		f := lastFeed(ts)
		first, last := ts.chart.Data().Bars[0], lastBar(ts)
		today := slices.Clone(openBars[len(openBars)-7:])
		today[6] = moved(today[6], 4242)
		ts.data.setProvider("Nasdaq")
		ts.data.setBars(today)
		f.out(live.Update{Bars: today[2:], State: live.Polling, Poll: true, Source: "Nasdaq"})
		ts.w.Frame()
		waitForReload(t, ts)
		d := ts.chart.Data()
		if d.Provider != "Nasdaq" || len(d.Bars) != c.want || lastBar(ts).Close != 4242 {
			t.Errorf("%s: %d bars from %s, the last closes at %v; want %d", c.symbol, len(d.Bars), d.Provider, lastBar(ts).Close, c.want)
		}
		if c.want == 500 && (d.Bars[0] != first || d.Bars[498].Time >= last.Time) {
			t.Errorf("%s: the bars don't start where they did", c.symbol)
		}
	}
}

// The same for a compare of a US stock.
func TestAUSCompareKeepsItsHistoryWhenAnotherSourceAnswers(t *testing.T) {
	ts := compareShell(t, `{"panes":[{"symbol":"X:A","tf":"1h","compare":["US:AAPL"]}]}`, nil, nil)
	quiet(t)
	f := ts.feedOf("US:AAPL")
	before := compareOf(t, ts, "US:AAPL").Bars
	if len(before) != 500 {
		t.Fatalf("the compare has %d bars", len(before))
	}
	today := slices.Clone(openBars[len(openBars)-7:])
	today[6] = moved(today[6], 4242)
	ts.data.mu.Lock()
	ts.data.provider = "Nasdaq"
	ts.data.answer = bySymbol(map[string][]series.Candle{"US:AAPL": today})
	ts.data.mu.Unlock()
	f.out(live.Update{Bars: today[2:], State: live.Polling, Poll: true, Source: "Nasdaq"})
	ts.w.Frame()
	waitCompares(t, ts)
	someFrames(ts, 2)
	got := compareOf(t, ts, "US:AAPL").Bars
	if len(got) != 500 || got[0] != before[0] || got[499].Close != 4242 {
		t.Errorf("the compare has %d bars, the last closes at %v", len(got), got[len(got)-1].Close)
	}
	if next := ts.feedOf("US:AAPL"); next == f || next.provider != "Nasdaq" {
		t.Error("the compare's feed doesn't follow the source that answered")
	}
}

// usBars reads bars of Yahoo and Nasdaq as they were on 2026-12-15, 22 and 28 minutes after the US open:
// for each chart, Yahoo's bars as [time, open, high, low, close] and Nasdaq's answer at the same moment.
func usBars(t *testing.T, path string) map[string][2][]series.Candle {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var small map[string]struct{ Yahoo, Nasdaq [][5]float64 }
	out := map[string][2][]series.Candle{}
	if json.Unmarshal(b, &small) == nil {
		bars := func(rows [][5]float64) (out []series.Candle) {
			for _, r := range rows {
				out = append(out, series.Candle{Time: int64(r[0]), Open: r[1], High: r[2], Low: r[3], Close: r[4]})
			}
			return
		}
		for k, v := range small {
			out[k] = [2][]series.Candle{bars(v.Yahoo), bars(v.Nasdaq)}
		}
		return out
	}
	var whole map[string][2][]series.Candle // the reviewer's files: every bar, as the server sends them
	if err := json.Unmarshal(b, &whole); err != nil {
		t.Fatal(err)
	}
	return whole
}

// Real bars: every chart keeps its history when Nasdaq answers for Yahoo, and the seam has neither a bar
// twice nor two bars that cover the same time. The excerpt in testdata has the charts that lost their
// history under the first rule: an hour's bars start at half past at Yahoo and at the hour at Nasdaq, and
// Nasdaq's forming bar opens at its first minute's price. TRADECRAFT_US_BARS names files with whole sets.
func TestKeepOlderOnRealBars(t *testing.T) {
	paths := []string{"testdata/us-bars.json"}
	if more := os.Getenv("TRADECRAFT_US_BARS"); more != "" {
		paths = strings.Split(more, ",")
	}
	for _, path := range paths {
		for name, v := range usBars(t, path) {
			yahoo, nasdaq := v[0], v[1]
			tf := series.MustParseTf(name[strings.LastIndex(name, " ")+1:])
			got, why := keepOlder("US:AAPL", tf.Seconds, yahoo, nasdaq)
			if why != "" || len(got) <= len(nasdaq) || got[0] != yahoo[0] {
				t.Errorf("%s %s: %d of Yahoo's bars and %d of Nasdaq's became %d: %s", path, name, len(yahoo), len(nasdaq), len(got), why)
				continue
			}
			if !slices.Equal(got[len(got)-len(nasdaq):], nasdaq) {
				t.Errorf("%s %s: the chart doesn't end with Nasdaq's bars", path, name)
			}
			for i := 1; i < len(got); i++ {
				if got[i].Time < got[i-1].Time+tf.Seconds {
					t.Errorf("%s %s: the bars at %s and %s cover the same time", path, name,
						time.Unix(got[i-1].Time, 0).UTC().Format("15:04"), time.Unix(got[i].Time, 0).UTC().Format("15:04"))
				}
			}
		}
	}
}

// A chart that was joined says Nasdaq. The next reload, which Nasdaq answers with today's bars again (a tab
// that was hidden and is shown), keeps the history too: the same source's answer replaces the chart only
// when it is no shorter.
func TestAJoinedChartKeepsItsHistoryAtTheNextReload(t *testing.T) {
	old := testBars(500, testStart)
	today := slices.Clone(old[493:])
	if got, joined := keepOlderOf("US:AAPL", "1h", "Nasdaq", "Nasdaq", old, today); !joined || len(got) != 500 {
		t.Errorf("Nasdaq's shorter answer for a chart that says Nasdaq: %d bars, joined %v", len(got), joined)
	}
	if got, joined := keepOlderOf("US:AAPL", "1h", "Yahoo", "Yahoo", old, testBars(600, testStart)); joined || len(got) != 600 {
		t.Errorf("the same source's longer answer: %d bars, joined %v", len(got), joined)
	}
	if got, joined := keepOlderOf("US:AAPL", "1h", "Yahoo", "Yahoo", old, slices.Clone(old)); joined || len(got) != 500 {
		t.Errorf("the same source's answer of the same length: %d bars, joined %v", len(got), joined)
	}
}

// A compare that was joined with Nasdaq's bars pages back: its older bars are the first source's, and that
// source's pages continue them.
func TestAJoinedComparePagesBack(t *testing.T) {
	var open atomic.Bool
	ts := compareShell(t, `{"panes":[{"symbol":"X:A","tf":"1h","compare":["US:AAPL"]}]}`, map[string][]series.Candle{"US:AAPL": openBars[200:]}, func(f *fakeData) {
		f.older = func(_ context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
			if !open.Load() {
				return series.Chart{}, errors.New("the source is busy")
			}
			i, _ := slices.BinarySearchFunc(openBars, end, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
			n := min(limit, i)
			return series.Chart{Symbol: symbol, Tf: tf, Provider: "Test", Candles: slices.Clone(openBars[i-n : i]), Reached: n == i}, nil
		}
	})
	quiet(t)
	if n := len(compareOf(t, ts, "US:AAPL").Bars); n != 300 {
		t.Fatalf("the compare starts with %d bars", n)
	}
	f := ts.feedOf("US:AAPL")
	today := slices.Clone(openBars[len(openBars)-7:])
	ts.data.mu.Lock()
	ts.data.provider = "Nasdaq"
	ts.data.answer = bySymbol(map[string][]series.Candle{"US:AAPL": today})
	ts.data.mu.Unlock()
	f.out(live.Update{Bars: today[2:], State: live.Polling, Poll: true, Source: "Nasdaq"})
	ts.w.Frame()
	waitCompares(t, ts)
	someFrames(ts, 2)
	if n := len(compareOf(t, ts, "US:AAPL").Bars); n != 300 {
		t.Fatalf("joined with Nasdaq's bars the compare has %d bars", n)
	}
	open.Store(true)
	deadline := time.Now().Add(5 * time.Second)
	for len(compareOf(t, ts, "US:AAPL").Bars) < 500 && time.Now().Before(deadline) {
		ts.w.Advance(time.Minute)
		ts.w.Frame()
		waitCompares(t, ts)
	}
	if n := len(compareOf(t, ts, "US:AAPL").Bars); n != 500 {
		t.Errorf("after its older bars could be had the compare has %d bars, want the chart's 500", n)
	}
}

// A chart whose last bar ended yesterday's session, after a night hidden or with Yahoo resting at the
// open, gets today's first bars from Nasdaq: no bar is in both, and none was missed, so the history stays.
// It goes when trading hours lie between the two, when the day isn't in the calendar's tables, and when
// the price jumped overnight as a split does; why then says which, for the log.
func TestKeepOlderOverANight(t *testing.T) {
	at := func(s string) int64 {
		tm, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return tm.Unix()
	}
	// n bars of step seconds, the last of which starts at last, around price.
	run := func(last string, step int64, n int, price float64) []series.Candle {
		out := make([]series.Candle, n)
		for i := range out {
			p := price + float64(i%3)*0.1
			out[i] = series.Candle{Time: at(last) - int64(n-1-i)*step, Open: p, High: p + 0.2, Low: p - 0.2, Close: p}
		}
		return out
	}
	// New York is five hours behind UTC in December: its session is 14:30 to 21:00 UTC. 14 and 15 December
	// 2026 are a Monday and a Tuesday, the 11th a Friday.
	for _, c := range []struct {
		name   string
		symbol string
		step   int64
		old    []series.Candle
		got    []series.Candle
		joined bool
		why    bool
	}{
		{"the session's last 5m bar, then the next day's first", "US:AAPL", 300, run("2026-12-14 20:55", 300, 400, 340), run("2026-12-15 14:30", 300, 5, 342), true, false},
		{"hourly, half past at one source and on the hour at the other", "US:AAPL", 3600, run("2026-12-14 20:30", 3600, 7, 340), run("2026-12-15 14:00", 3600, 3, 342), true, false},
		{"an answer that starts before the open", "US:AAPL", 300, run("2026-12-14 20:55", 300, 400, 340), run("2026-12-15 13:00", 300, 70, 342), true, false},
		{"over a weekend", "US:AAPL", 300, run("2026-12-11 20:55", 300, 400, 340), run("2026-12-14 14:30", 300, 5, 342), true, false},
		{"a chart that stopped two hours before the close", "US:AAPL", 300, run("2026-12-14 18:55", 300, 400, 340), run("2026-12-15 14:30", 300, 5, 342), false, true},
		// A thinly traded stock's first bar of the day comes minutes after the open, or an hour: nothing
		// traded before it, and TradingView keeps such a chart's history too. The answer is the session
		// from its start, so the time from the open to its first bar is no time the chart missed.
		{"an answer that starts an hour after the open", "US:AAPL", 300, run("2026-12-14 20:55", 300, 400, 340), run("2026-12-15 15:30", 300, 5, 342), true, false},
		{"an answer that starts with the session's last bar", "US:AAPL", 300, run("2026-12-14 20:55", 300, 400, 340), run("2026-12-15 20:55", 300, 1, 342), true, false},
		{"a late first bar after a chart that stopped early", "US:AAPL", 300, run("2026-12-14 18:55", 300, 400, 340), run("2026-12-15 15:30", 300, 5, 342), false, true},
		{"a late first bar with a whole day between", "US:AAPL", 300, run("2026-12-11 20:55", 300, 400, 340), run("2026-12-15 15:30", 300, 5, 342), false, true},
		{"a late first bar on the chart's own day", "US:AAPL", 300, run("2026-12-15 15:00", 300, 400, 340), run("2026-12-15 16:30", 300, 5, 342), false, true},
		{"a whole day between", "US:AAPL", 300, run("2026-12-11 20:55", 300, 400, 340), run("2026-12-15 14:30", 300, 5, 342), false, true},
		{"a split overnight", "US:AAPL", 300, run("2026-12-14 20:55", 300, 400, 340), run("2026-12-15 14:30", 300, 5, 170), false, true},
		{"a third more overnight", "US:AAPL", 300, run("2026-12-14 20:55", 300, 400, 340), run("2026-12-15 14:30", 300, 5, 450), false, true},
		{"a fifth more overnight", "US:AAPL", 300, run("2026-12-14 20:55", 300, 400, 340), run("2026-12-15 14:30", 300, 5, 408), true, false},
		{"an Indian stock", "NSE:RELIANCE", 300, run("2026-12-14 09:55", 300, 400, 340), run("2026-12-15 03:45", 300, 5, 342), false, false},
		{"daily bars", "US:AAPL", 86400, run("2026-12-14 00:00", 86400, 40, 340), run("2026-12-15 00:00", 86400, 1, 342), false, false},
		{"an interval that isn't known", "US:AAPL", 0, run("2026-12-14 20:55", 300, 400, 340), run("2026-12-15 14:30", 300, 5, 342), false, false},
	} {
		// The answer's bars run on from its first, which is where the name says it starts.
		first := c.got[0].Time + (c.got[len(c.got)-1].Time - c.got[0].Time)
		for i := range c.got {
			c.got[i].Time = first + int64(i)*c.step
		}
		got, why := keepOlder(c.symbol, c.step, c.old, c.got)
		joined := len(got) == len(c.old)+len(c.got)
		if joined != c.joined || (why != "") != c.why || (!joined && len(got) != len(c.got)) {
			t.Errorf("%s: %d bars of %d and %d, reason %q; want joined %v", c.name, len(got), len(c.old), len(c.got), why, c.joined)
		}
	}
}

// nightBars is n bars of step seconds around price, the first of which starts at first ("2006-01-02 15:04",
// UTC) when forward, and the last of which starts there otherwise.
func nightBars(t *testing.T, at string, forward bool, step int64, n int, price float64) []series.Candle {
	t.Helper()
	tm, err := time.Parse("2006-01-02 15:04", at)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]series.Candle, n)
	for i := range out {
		p := price + float64(i%3)*0.1
		back := int64(n - 1 - i)
		if forward {
			back = -int64(i)
		}
		out[i] = series.Candle{Time: tm.Unix() - back*step, Open: p, High: p + 0.2, Low: p - 0.2, Close: p}
	}
	return out
}

// A bar of the chart's that starts before the answer's first and reaches into it goes when the two are
// joined without a bar in both, as it does when they share bars: an hour's bar that began at half past
// one, before the open, under an answer that starts on the hour, and a four-hour bar across the open.
func TestKeepOlderOverANightCoversNoTimeTwice(t *testing.T) {
	for _, c := range []struct {
		name     string
		step     int64
		old, got []series.Candle
		want     int
	}{
		{"an hour's bar that reaches into the answer's first", 3600,
			nightBars(t, "2026-12-15 13:30", false, 3600, 7, 340), nightBars(t, "2026-12-15 14:00", true, 3600, 3, 342), 6 + 3},
		{"a four-hour bar across the open", 4 * 3600,
			nightBars(t, "2026-12-15 12:00", false, 4*3600, 7, 340), nightBars(t, "2026-12-15 14:30", true, 4*3600, 2, 342), 6 + 2},
		{"a bar that ends where the answer starts", 300,
			nightBars(t, "2026-12-15 14:30", false, 300, 400, 340), nightBars(t, "2026-12-15 14:35", true, 300, 5, 342), 400 + 5},
	} {
		bars, why := keepOlder("US:AAPL", c.step, c.old, c.got)
		if len(bars) != c.want || why != "" {
			t.Errorf("%s: %d bars of %d and %d, reason %q; want %d", c.name, len(bars), len(c.old), len(c.got), why, c.want)
		}
		for i := 1; i < len(bars); i++ {
			if bars[i-1].Time+c.step > bars[i].Time {
				t.Errorf("%s: the bar at %s reaches into the one at %s", c.name,
					time.Unix(bars[i-1].Time, 0).UTC().Format("15:04"), time.Unix(bars[i].Time, 0).UTC().Format("15:04"))
			}
		}
	}
}

// The night between two sessions is the exchange's calendar's: a holiday and an early close are nights
// like any other, and a year the tables don't have joins nothing.
func TestKeepOlderOverANightGoesByTheCalendar(t *testing.T) {
	for _, c := range []struct {
		name        string
		last, first string
		joined      bool // otherwise the answer alone, with a reason for the log
	}{
		// Thanksgiving is Thursday 26 November 2026, and the Friday after it closes at 13:00 (18:00 UTC).
		{"a holiday between", "2026-11-25 20:55", "2026-11-27 14:30", true},
		{"from an early close over the weekend", "2026-11-27 17:55", "2026-11-30 14:30", true},
		{"a chart that ended at 13:00 on a whole day", "2026-11-24 17:55", "2026-11-25 14:30", false},
		{"a holiday and the day after it between", "2026-11-25 20:55", "2026-11-30 14:30", false},
		{"a first bar an hour into the day after a holiday", "2026-11-25 20:55", "2026-11-27 15:30", true},
		{"a first bar in the last minutes of an early close", "2026-11-25 20:55", "2026-11-27 17:55", true},
		// New York is four hours behind UTC in summer.
		{"a summer night", "2026-07-14 19:55", "2026-07-15 13:30", true},
		{"a summer chart that stopped an hour early", "2026-07-14 18:55", "2026-07-15 13:30", false},
		{"a year the tables don't have", "2031-12-15 20:55", "2031-12-16 14:30", false},
	} {
		old, got := nightBars(t, c.last, false, 300, 400, 340), nightBars(t, c.first, true, 300, 5, 342)
		bars, why := keepOlder("US:AAPL", 300, old, got)
		if joined := len(bars) == len(old)+len(got); joined != c.joined || (why == "") != joined || (!joined && len(bars) != len(got)) {
			t.Errorf("%s: %d bars of %d and %d, reason %q; want joined %v", c.name, len(bars), len(old), len(got), why, c.joined)
		}
	}
}

// A chart that was joined yesterday says the second source, whose answer the next morning is short again
// and shares no bar with it: it keeps its history. A jump as a split makes is said in the log.
func TestAJoinedChartKeepsItsHistoryOverANight(t *testing.T) {
	old := nightBars(t, "2026-12-14 20:55", false, 300, 400, 340)
	if got, joined := keepOlderOf("US:AAPL", "5m", "Nasdaq", "Nasdaq", old, nightBars(t, "2026-12-15 14:30", true, 300, 5, 342)); !joined || len(got) != 405 {
		t.Errorf("the next morning's answer left %d bars, joined %v; want 405", len(got), joined)
	}
	if got, joined := keepOlderOf("US:AAPL", "5m", "Yahoo", "Nasdaq", old, nightBars(t, "2026-12-15 14:30", true, 300, 5, 342)); !joined || len(got) != 405 {
		t.Errorf("another source's answer the next morning left %d bars, joined %v; want 405", len(got), joined)
	}
	var said []string
	was := logf
	logf = func(format string, a ...any) { said = append(said, fmt.Sprintf(format, a...)) }
	t.Cleanup(func() { logf = was })
	if got, joined := keepOlderOf("US:AAPL", "5m", "Yahoo", "Nasdaq", old, nightBars(t, "2026-12-15 14:30", true, 300, 5, 170)); joined || len(got) != 5 {
		t.Errorf("after a split overnight the chart has %d bars, joined %v; want the answer's 5", len(got), joined)
	}
	if len(said) != 1 || !strings.Contains(said[0], "50% from the last session's close") {
		t.Errorf("the log says %q, want one line with the jump", said)
	}
}
