package shell

import (
	"image"
	"slices"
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
	oneOff, oneOffOfMany := tail(7), tail(20)
	oneOff[2].Close *= 1.05
	oneOffOfMany[2].Close *= 1.05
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
		{"a split between the two", "US:AAPL", scaled(tail(7), 0.5), 7, false, true},
		{"adjusted prices", "US:AAPL", scaled(tail(7), 0.99), 7, false, true},
		{"no bar at the same time", "US:AAPL", offset, 7, false, true},
		{"only the forming bar at the same time, with its open", "US:AAPL", onlyForming, 500, true, false},
		{"only the forming bar, with another open", "US:AAPL", scaled(tail(1), 0.5), 1, false, true},
		{"one bar in seven is off", "US:AAPL", oneOff, 7, false, true},
		{"one bar in twenty is off", "US:AAPL", oneOffOfMany, 500, true, false},
		{"bars that don't reach the chart's", "US:AAPL", apart, 7, false, false},
		{"as many bars as the chart has", "US:AAPL", slices.Clone(old), 500, false, false},
		{"more bars than the chart has", "US:AAPL", testBars(600, testStart), 600, false, false},
		{"an exchange that another may stand in for", "BINANCE:BTCUSDT", tail(7), 7, false, false},
		{"an Indian stock", "NSE:RELIANCE", tail(7), 7, false, false},
	} {
		got, why := keepOlder(c.symbol, old, c.got)
		joined := len(got) > 0 && got[0].Time == old[0].Time && len(got) > len(c.got)
		if len(got) != c.want || joined != c.joined || (why != "") != c.why {
			t.Errorf("%s: %d bars, joined %v, reason %q; want %d, %v", c.name, len(got), joined, why, c.want, c.joined)
		}
		if c.joined {
			if !slices.IsSortedFunc(got, func(a, b series.Candle) int { return int(a.Time - b.Time) }) || !slices.Equal(got[len(got)-len(c.got):], c.got) {
				t.Errorf("%s: the joined bars aren't the older ones and then the answer's", c.name)
			}
		}
	}
	if got, why := keepOlder("US:AAPL", nil, tail(3)); len(got) != 3 || why != "" {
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
