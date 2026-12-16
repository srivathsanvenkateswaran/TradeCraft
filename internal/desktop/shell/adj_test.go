package shell

import (
	"context"
	"errors"
	"image"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// barsAsk is one request for bars a test's data got: what was asked and whether with extended hours.
type barsAsk struct {
	Symbol, Tf string
	Limit      int
	End        int64 // of a page before a time, else 0
	Ext        bool
}

// stockData is the data of the ADJ and extended-hours tests: each symbol's bars by interval, its dividends,
// and what was asked.
type stockData struct {
	market.Source // nil: the tests ask it for dividends only

	mu    sync.Mutex
	bars  map[string][]series.Candle // by "SYMBOL tf"; a symbol without any has those of "* tf"
	divs  map[string][]market.ChartEvent
	err   error // what Dividends answers, when set
	asks  []barsAsk
	asked []string // the symbols Dividends was asked for
}

func (d *stockData) Dividends(_ context.Context, symbol string) ([]market.ChartEvent, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked = append(d.asked, symbol)
	if d.err != nil {
		return nil, d.err
	}
	return slices.Clone(d.divs[symbol]), nil
}

func (d *stockData) barsOf(symbol, tf string) []series.Candle {
	if b, ok := d.bars[symbol+" "+tf]; ok {
		return b
	}
	return d.bars["* "+tf]
}

func (d *stockData) candles(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asks = append(d.asks, barsAsk{symbol, tf, limit, 0, series.Extended(ctx)})
	b := d.barsOf(symbol, tf)
	return slices.Clone(b[len(b)-min(limit, len(b)):]), false, nil
}

func (d *stockData) before(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asks = append(d.asks, barsAsk{symbol, tf, limit, end, series.Extended(ctx)})
	b := d.barsOf(symbol, tf)
	i, _ := slices.BinarySearchFunc(b, end, func(c series.Candle, t int64) int { return int(c.Time - t) })
	n := min(limit, i)
	return series.Chart{Symbol: symbol, Tf: tf, Provider: "Test", Candles: slices.Clone(b[i-n : i]), Reached: n == i}, nil
}

// loads is the requests for symbol's bars on tf so far, without those for the days the dividends' ratios are
// worked out from.
func (d *stockData) loads(symbol, tf string) []barsAsk {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []barsAsk
	for _, a := range d.asks {
		if a.Symbol == symbol && a.Tf == tf && a.Limit != adjDailyBars {
			out = append(out, a)
		}
	}
	return out
}

func (d *stockData) dividendAsks() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.asked)
}

// stockShell is a shell on stateJSON with d's bars, and its dividends unless noMarket, with every chart and
// compare loaded.
func stockShell(t *testing.T, stateJSON string, d *stockData, noMarket bool) *testShell {
	t.Helper()
	quiet(t)
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.answer, f.older = d.candles, d.before
		if !noMarket {
			cfg.Market = d
		}
	})
	waitCompares(t, ts)
	return ts
}

// dayBars is n daily bars that close at px, the last on the day before testStart.
func dayBars(n int, px float64) []series.Candle {
	last := testStart.Truncate(24 * time.Hour).Add(-24 * time.Hour)
	out := make([]series.Candle, n)
	for i := range out {
		t := last.Add(-time.Duration(n-1-i) * 24 * time.Hour).Unix()
		out[i] = series.Candle{Time: t, Open: px - 1, High: px + 2, Low: px - 2, Close: px, Volume: 1000}
	}
	return out
}

// samePrice is whether two prices are the same but for rounding.
func samePrice(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// adjSetting is settings.adjust as the state has it, "" for none.
func (ts *testShell) setting(t *testing.T, key string) string {
	t.Helper()
	return string(ts.settingsJSON(t)[key])
}

// The pure part: each dividend's ratio is (close - amount) / close of the last bar before its ex-date, and
// every bar before that date has its prices times the ratios of the dividends after it. The bars from the last
// ex-date on are as they came, and so is every bar's volume.
func TestAdjustBackAdjustsByEachDividendsRatio(t *testing.T) {
	bars := dayBars(10, 100)
	ex1, ex2 := bars[4].Time+13*3600, bars[8].Time // a stamp within its day and one at its midnight
	divs := []market.ChartEvent{
		{Kind: market.DividendEvent, Time: ex1, Value: 2},
		{Kind: market.SplitEvent, Time: bars[6].Time, Value: 2}, // the bars come adjusted for splits
		{Kind: market.DividendEvent, Time: ex2, Value: 5},
		{Kind: market.DividendEvent, Time: bars[0].Time - 86400, Value: 1}, // before the first bar: no close to go by
	}
	got := adjust(bars, divs)
	if len(got) != len(bars) || &got[0] == &bars[0] {
		t.Fatalf("adjust gave %d bars, in place: want %d in a slice of its own", len(got), len(bars))
	}
	r1, r2 := 0.98, 0.95
	for i, b := range got {
		want := 1.0
		switch {
		case i < 4:
			want = r1 * r2
		case i < 8:
			want = r2
		}
		raw := bars[i]
		if !samePrice(b.Close, raw.Close*want) || !samePrice(b.Open, raw.Open*want) || !samePrice(b.High, raw.High*want) || !samePrice(b.Low, raw.Low*want) {
			t.Errorf("bar %d is %+v, want the prices of %+v times %v", i, b, raw, want)
		}
		if b.Volume != raw.Volume || b.Time != raw.Time {
			t.Errorf("bar %d: time %d and volume %v, want %d and %v as they came", i, b.Time, b.Volume, raw.Time, raw.Volume)
		}
	}
	if bars[0].Close != 100 {
		t.Error("adjust changed the bars it was given")
	}
	if got := adjust(bars, nil); !slices.Equal(got, bars) {
		t.Error("without dividends the bars aren't as they came")
	}
}

const divChart = `{"panes":[{"symbol":"US:DIV","tf":"1D"}]}`

// divData is US:DIV's 300 days at 100 with a dividend of 2 on the day of bar 200.
func divData() (*stockData, []series.Candle) {
	bars := dayBars(300, 100)
	return &stockData{
		bars: map[string][]series.Candle{"* 1D": bars, "* 1h": openBars, "* 5m": openBars},
		divs: map[string][]market.ChartEvent{"US:DIV": {{Kind: market.DividendEvent, Time: bars[200].Time + 14*3600 + 1800, Value: 2}}},
	}, bars
}

// A click on ADJ writes settings.adjust in one write and loads the chart again with its days adjusted: before
// the ex-date by the dividend's ratio, from it on as they came. A second click takes it back.
func TestADJTogglesAdjust(t *testing.T) {
	d, raw := divData()
	ts := stockShell(t, divChart, d, false)
	b := &ts.bottom.adj
	if b.area.On || ts.setting(t, "adjust") != "" {
		t.Fatalf("at the start ADJ is on %v and settings.adjust %q, want off and none", b.area.On, ts.setting(t, "adjust"))
	}
	if got := ts.chart.Data().Bars; !slices.Equal(got, raw) {
		t.Fatal("with ADJ off the bars aren't the source's own")
	}
	clock, adj := button(t, ts.w, clockName), button(t, ts.w, adjName)
	if adj.Min.X != clock.Max.X || adj.Max.X != ts.regions.bottom.Max.X-bottomRight || adj.Dy() != 38 {
		t.Errorf("ADJ is at %v and the clock at %v: want ADJ after the clock, %d before the bar's right edge, 38 high", adj, clock, bottomRight)
	}
	writes := 0
	cancel := ts.store.Subscribe(func(state.Change) { writes++ })
	defer cancel()
	loads := len(d.loads("US:DIV", "1D"))

	press(t, ts.w, adjName)
	waitCompares(t, ts)
	if writes != 1 || ts.setting(t, "adjust") != "true" {
		t.Fatalf("after a click: %d writes and settings.adjust %q, want one write of true", writes, ts.setting(t, "adjust"))
	}
	if n := len(d.loads("US:DIV", "1D")); n != loads+1 {
		t.Errorf("the chart was asked for %d times more, want once", n-loads)
	}
	if !b.area.On {
		t.Error("ADJ isn't drawn as on")
	}
	got := ts.chart.Data().Bars
	if len(got) != len(raw) {
		t.Fatalf("%d bars, want %d", len(got), len(raw))
	}
	for i, bar := range got {
		want := 1.0
		if i < 200 {
			want = 0.98 // (100 - 2) / 100, the close of the day before the ex-date
		}
		if !samePrice(bar.Close, raw[i].Close*want) || !samePrice(bar.High, raw[i].High*want) || bar.Volume != raw[i].Volume {
			t.Fatalf("bar %d is %+v, want %+v with its prices times %v", i, bar, raw[i], want)
		}
	}

	press(t, ts.w, adjName)
	waitCompares(t, ts)
	if writes != 2 || ts.setting(t, "adjust") != "false" || b.area.On {
		t.Errorf("after a second click: %d writes, settings.adjust %q, on %v", writes, ts.setting(t, "adjust"), b.area.On)
	}
	if got := ts.chart.Data().Bars; !slices.Equal(got, raw) {
		t.Error("with ADJ off again the bars aren't the source's own")
	}

	// Its tooltip is TradingView's.
	r := button(t, ts.w, adjName)
	ts.w.Move(600, 300)
	ts.w.Advance(time.Second)
	ts.w.Move(centre(r))
	ts.w.Advance(time.Second)
	if _, ok := ts.w.Find("Adjust data for dividends"); !ok {
		t.Error("ADJ has no tooltip \"Adjust data for dividends\"")
	}
}

// Bars within the day aren't adjusted: the setting stays what it is and the button shows it, the chart keeps
// the source's own bars and isn't loaded again by a click, and nobody is asked for dividends.
func TestADJOnlyOnDailyAndUp(t *testing.T) {
	d, _ := divData()
	ts := stockShell(t, `{"settings":{"adjust":true},"panes":[{"symbol":"US:DIV","tf":"1h"}]}`, d, false)
	if got := ts.chart.Data().Bars; !slices.Equal(got, openBars) {
		t.Fatal("hourly bars were adjusted")
	}
	if asked := d.dividendAsks(); len(asked) != 0 {
		t.Errorf("dividends were asked for an hourly chart: %v", asked)
	}
	if !ts.bottom.adj.area.On || ts.bottom.adj.off != "" {
		t.Errorf("ADJ is on %v and off because %q: want the setting shown, and the button usable", ts.bottom.adj.area.On, ts.bottom.adj.off)
	}
	// With the setting on, a week's and a month's bars are adjusted as a day's are, and nothing shorter is.
	for tf, want := range map[string]bool{"1D": true, "1W": true, "1M": true, "4h": false, "1h": false, "1m": false} {
		if got := ts.optsFor("US:DIV", tf).adj; got != want {
			t.Errorf("%s bars are adjusted %v, want %v", tf, got, want)
		}
	}
	loads := len(d.loads("US:DIV", "1h"))
	press(t, ts.w, adjName)
	waitCompares(t, ts)
	if ts.setting(t, "adjust") != "false" {
		t.Errorf("a click left settings.adjust %q", ts.setting(t, "adjust"))
	}
	if n := len(d.loads("US:DIV", "1h")); n != loads {
		t.Errorf("the hourly chart was loaded %d times more by a click on ADJ", n-loads)
	}
}

// A symbol nobody has dividends for, and a program without a source of them: ADJ is there, off whatever the
// setting says, a click writes nothing, and its tooltip says why.
func TestADJWithoutDividends(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		noMarket    bool
		why         string
	}{
		{"crypto", `{"settings":{"adjust":true},"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}]}`, false, "BINANCE:BTCUSDT has no dividends to adjust for"},
		{"no source", `{"settings":{"adjust":true},"panes":[{"symbol":"US:DIV","tf":"1D"}]}`, true, "No source of dividends is set up"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, raw := divData()
			ts := stockShell(t, tc.state, d, tc.noMarket)
			b := &ts.bottom.adj
			if b.area.On || b.off != tc.why {
				t.Fatalf("ADJ is on %v, off because %q: want off because %q", b.area.On, b.off, tc.why)
			}
			if got := ts.chart.Data().Bars; !slices.Equal(got, raw) {
				t.Error("the bars aren't the source's own")
			}
			if asked := d.dividendAsks(); len(asked) != 0 {
				t.Errorf("dividends were asked for: %v", asked)
			}
			writes := 0
			defer ts.store.Subscribe(func(state.Change) { writes++ })()
			loads := len(d.asks)
			press(t, ts.w, adjName)
			ts.settle()
			if writes != 0 || ts.setting(t, "adjust") != "true" || len(d.asks) != loads {
				t.Errorf("a click on the disabled ADJ: %d writes, settings.adjust %q, %d requests", writes, ts.setting(t, "adjust"), len(d.asks)-loads)
			}
			r := button(t, ts.w, adjName)
			ts.w.Move(600, 300)
			ts.w.Advance(time.Second)
			ts.w.Move(centre(r))
			ts.w.Advance(time.Second)
			if _, ok := ts.w.Find(tc.why); !ok {
				t.Errorf("the tooltip doesn't say %q", tc.why)
			}
		})
	}
}

// A page of older bars is adjusted by the dividends after it too, whose closes it doesn't hold: the ratios
// come from the symbol's days, so the page meets the bars the chart has without a step.
func TestOlderBarsAreAdjustedToo(t *testing.T) {
	d, raw := divData()
	ts := stockShell(t, `{"settings":{"adjust":true},"panes":[{"symbol":"US:DIV","tf":"1D"}]}`, d, false)
	if got := ts.chart.Data().Bars[0]; !samePrice(got.Close, 98) {
		t.Fatalf("the chart's first bar closes at %v, want 98", got.Close)
	}
	// The page ends 100 days before the ex-date.
	page, err := ts.bars().CandlesBefore(context.Background(), "US:DIV", "1D", raw[100].Time, 50)
	if err != nil || len(page.Candles) != 50 {
		t.Fatalf("%d bars, %v", len(page.Candles), err)
	}
	for i, b := range page.Candles {
		if !samePrice(b.Close, 98) || b.Time != raw[50+i].Time {
			t.Fatalf("the page's bar %d is %+v, want the day of %d closing at 98", i, b, raw[50+i].Time)
		}
	}
	// A week's page, which has no day's close at all.
	var weeks []series.Candle
	for i := 0; i < len(raw); i += 7 {
		weeks = append(weeks, raw[i])
	}
	d.mu.Lock()
	d.bars["US:DIV 1W"] = weeks
	d.mu.Unlock()
	week, err := ts.bars().CandlesBefore(context.Background(), "US:DIV", "1W", raw[100].Time, 5)
	if err != nil || len(week.Candles) == 0 || !samePrice(week.Candles[0].Close, 98) {
		t.Fatalf("a week's page: %+v, %v", week.Candles, err)
	}
	// A replay's update interval on an adjusted chart: its bars are within the day, and go by the chart's.
	hraw := testBars(50, time.Unix(raw[100].Time, 0))
	d.mu.Lock()
	d.bars["US:DIV 1h"] = hraw
	d.mu.Unlock()
	hour, err := ts.barsAs("1D").CandlesBefore(context.Background(), "US:DIV", "1h", raw[100].Time, 5)
	if err != nil || len(hour.Candles) != 5 {
		t.Fatalf("the update interval's page: %d bars, %v", len(hour.Candles), err)
	}
	for i, b := range hour.Candles {
		if want := hraw[len(hraw)-6+i]; b.Time != want.Time || !samePrice(b.Close, want.Close*0.98) {
			t.Fatalf("the update interval's bar %d is %+v, want %+v with its prices times 0.98", i, b, want)
		}
	}
	// On its own an hour's page is as it came.
	plain, err := ts.bars().CandlesBefore(context.Background(), "US:DIV", "1h", raw[100].Time, 5)
	if err != nil || len(plain.Candles) != 5 || plain.Candles[4].Close != hraw[len(hraw)-2].Close {
		t.Fatalf("an hourly page of its own: %+v, %v", plain.Candles, err)
	}
	// The dividends and the days were asked for once for all of it.
	if asked := d.dividendAsks(); len(asked) != 1 {
		t.Errorf("dividends were asked for %d times, want once: %v", len(asked), asked)
	}
}

// A chart whose dividends can't be had from a source of split-adjusted amounts is shown as it traded, and ADJ
// says so and stays off for it: it isn't lit, its tooltip names the sources asked in plain words (not the
// error's own text), and nothing is worked out from other amounts. A click asks again, and with an answer the
// chart is adjusted and ADJ is lit.
func TestADJStaysOffWhenDividendsCantBeLoaded(t *testing.T) {
	d, raw := divData()
	d.err = triedErr{errors.New("No source of split-adjusted dividends answered: query1.finance.yahoo.com returned HTTP 429"),
		[]series.Tried{{Source: "Yahoo", ID: "yahoo", Why: "too many requests"}}}
	ts := stockShell(t, `{"settings":{"adjust":true},"panes":[{"symbol":"US:DIV","tf":"1D"}]}`, d, false)
	ts.w.Frame()
	if title, detail, _ := ts.message(); title != "" {
		t.Fatalf("the chart failed to load: %q, %q", title, detail)
	}
	if got := ts.chart.Data().Bars; !slices.Equal(got, raw) {
		t.Fatal("the bars aren't as they traded")
	}
	b := &ts.bottom.adj
	if b.area.On {
		t.Error("ADJ is lit over bars that aren't adjusted")
	}
	r := button(t, ts.w, adjName)
	ts.w.Move(600, 300)
	ts.w.Advance(time.Second)
	ts.w.Move(centre(r))
	ts.w.Advance(time.Second)
	var tip strings.Builder
	for _, x := range ts.w.Texts() {
		tip.WriteString(x.Text + " ")
	}
	if !strings.Contains(tip.String(), "Yahoo (too many requests)") || !strings.Contains(tip.String(), "couldn't be loaded") {
		t.Errorf("the tooltip doesn't say the dividends couldn't be loaded from Yahoo, in plain words: %s", tip.String())
	}
	if strings.Contains(tip.String(), "query1.finance.yahoo.com") {
		t.Error("the tooltip has the error's own text")
	}
	// Older bars stay as they traded too, without asking again.
	asked := len(d.dividendAsks())
	page, err := ts.bars().CandlesBefore(context.Background(), "US:DIV", "1D", raw[100].Time, 50)
	if err != nil || len(page.Candles) != 50 || page.Candles[0].Close != raw[50].Close {
		t.Errorf("an older page: %d bars, %v", len(page.Candles), err)
	}
	if n := len(d.dividendAsks()); n != asked {
		t.Errorf("the older page asked for the dividends again (%d asks, %d before)", n, asked)
	}
	// A click asks again; the setting stays on.
	d.mu.Lock()
	d.err = nil
	d.mu.Unlock()
	press(t, ts.w, adjName)
	ts.settle()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if !b.area.On || ts.setting(t, "adjust") != "true" {
		t.Errorf("after a click that got the dividends ADJ is lit %v, settings.adjust %q", b.area.On, ts.setting(t, "adjust"))
	}
	if got := ts.chart.Data().Bars[0]; !samePrice(got.Close, 98) {
		t.Errorf("after the click the first bar closes at %v, want 98", got.Close)
	}
}

// Every request for bars in the shell goes through Shell.bars, which puts the two settings on it: a path that
// asked Config.Data itself would show unadjusted bars beside adjusted ones.
func TestEveryBarsPathTakesTheOptions(t *testing.T) {
	direct := regexp.MustCompile(`cfg\.Data\.(Candles|CandlesBefore|Live)\(|ask\(s\.cfg\.Data,|data, now :?= s\.cfg\.Data\b`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		// extended.go and adj.go are where the options are applied. history.go's probe asks for a symbol's first
		// bars to learn how far back it goes: their dates, not their prices.
		if strings.HasSuffix(name, "_test.go") || name == "extended.go" || name == "adj.go" || name == "history.go" {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if direct.MatchString(line) {
				t.Errorf("%s:%d asks Config.Data for bars itself: %s", name, i+1, strings.TrimSpace(line))
			}
		}
	}
}

// errNoAnswer is what the tests' markets that don't answer the details say: the pane shows it.
var errNoAnswer = errors.New("The data source can't answer this.")

// The ADJ tests' market has no details and no news: the pane says so.
func (*stockData) Details(context.Context, string) (market.Details, error) {
	return market.Details{}, errNoAnswer
}

func (*stockData) News(context.Context, market.NewsQuery) (market.NewsPage, error) {
	return market.NewsPage{}, errNoAnswer
}
