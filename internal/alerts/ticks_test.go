package alerts_test

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/hub"
	"tradecraft/internal/series"
	"tradecraft/internal/store"
)

// A price alert that crosses a level goes from one price to the next as they arrive, as TradingView's does
// (section 50.5 of docs/superpowers/specs/tradingview-ui-measurements.md). These tests feed it the forming
// bar's updates one by one, as Binance's stream sends them.

// minutely is n one-minute bars at close, the last one (forming) opening at at.
func minutely(n int, at int64, close float64) []series.Candle {
	out := make([]series.Candle, n)
	for i := range out {
		out[i] = series.Candle{Time: at - int64(n-1-i)*60, Open: close, High: close, Low: close, Close: close, Volume: 1}
	}
	return out
}

// ticker sends a stream's updates of the forming bar: each price is the bar's close, and the bar keeps its open
// and its high and low so far.
type ticker struct {
	t        *testing.T
	f        *feed
	now      *atomic.Int64
	symbol   string
	tf       string
	bar      series.Candle
	sentOnce bool
}

func newTicker(t *testing.T, f *feed, now *atomic.Int64, symbol, tf string, open int64, price float64) *ticker {
	return &ticker{t: t, f: f, now: now, symbol: symbol, tf: tf, bar: series.Candle{Time: open, Open: price, High: price, Low: price, Close: price, Volume: 1}}
}

// at sends price at the clock time sec.
func (k *ticker) at(sec int64, price float64) {
	k.t.Helper()
	k.now.Store(sec)
	k.bar.Close = price
	k.bar.High, k.bar.Low = max(k.bar.High, price), min(k.bar.Low, price)
	k.f.send(k.symbol, k.tf, hub.Update{Bars: []series.Candle{k.bar}})
}

// next opens the bar at open with price, at the clock time sec: the bar before closes at the price it had.
func (k *ticker) next(sec, open int64, price float64) {
	k.t.Helper()
	k.bar = series.Candle{Time: open, Open: price, High: price, Low: price, Close: price, Volume: 1}
	k.at(sec, price)
}

// prices is the prices that a's fires quote, the first first.
func prices(m *alerts.Manager, a *backtest.Object) []float64 {
	var out []float64
	for _, e := range firedFor(m, a) {
		out = append(out, backtest.Num(backtest.Prop(e, "price")))
	}
	slices.Reverse(out)
	return out
}

func wantPrices(t *testing.T, m *alerts.Manager, a *backtest.Object, want ...float64) {
	t.Helper()
	if got := prices(m, a); !slices.Equal(got, want) && !(len(got) == 0 && len(want) == 0) {
		t.Fatalf("fired at %v, want %v", got, want)
	}
}

// TradingView fired a crossing within a second of the trade that crossed (50.5): here, on the update that
// brings the price over the level, in the middle of the bar, quoting that price, and not again when the bar
// closes.
func TestACrossingFiresOnTheUpdateThatCrosses(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 100)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crosses","right":101,"trigger":"once"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "BINANCE:BTCUSDT", "1m", end, 100)
	k.at(end+10, 100.5)
	wantPrices(t, m, a)
	k.at(end+20, 101.25)
	wantPrices(t, m, a, 101.25)
	e := firedFor(m, a)[0]
	if v := backtest.String(backtest.Prop(e, "text")); !strings.HasSuffix(v, "(price 101.25)") {
		t.Errorf("text %q", v)
	}
	if v := backtest.Num(backtest.Prop(e, "barTime")); v != float64(end) {
		t.Errorf("barTime %v, want the forming bar's", v)
	}
	k.at(end+30, 102)
	k.next(end+61, end+60, 102)
	k.at(end+70, 100)
	wantPrices(t, m, a, 101.25)
}

// A crossing needs the price to go from one side of the level to the other: the close of the bar before is not
// where the forming bar starts from. The bar here opens well above the last close, and the level between them
// fires nothing until the price comes back down through it.
func TestACrossingNeedsARealCross(t *testing.T) {
	bars := minutely(400, end, 90)
	bars[len(bars)-1] = series.Candle{Time: end, Open: 100, High: 100, Low: 100, Close: 100, Volume: 1}
	f, src, now := newFeed(), newBars(bars), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":95,"trigger":"once"}`)
	alerts.WaitOpen(m)
	wantPrices(t, m, a)
	k := newTicker(t, f, now, "X", "1m", end, 100)
	k.at(end+10, 99)
	k.at(end+20, 97)
	wantPrices(t, m, a)
	k.at(end+30, 94.5)
	wantPrices(t, m, a, 94.5)
}

// An alert made while the price is past the level from the minute's open fires on the next price, as
// TradingView's did twice (50.5: made at 45,617.43 with the bar open at 45,617.80 and the price at 45,613.43,
// it fired 1.3 s later without a trade at the level). On a longer interval the minute's open isn't known, and
// the first price is where it starts.
func TestANewAlertStartsFromTheMinutesOpen(t *testing.T) {
	bars := minutely(400, end, 100)
	bars[len(bars)-1].Close = 104
	f, src, now := newFeed(), newBars(bars), clock(end+30)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":102,"trigger":"once"}`)
	alerts.WaitOpen(m)
	wantPrices(t, m, a, 104)

	hours := hourly(400, end, 100)
	hours[len(hours)-1].Close = 104
	f2, src2, now2 := newFeed(), newBars(hours), clock(end+30)
	m2 := streamed(t, f2, src2, now2)
	b := add(t, m2, `{"symbol":"X","tf":"1h","left":"close","op":"crosses","right":102,"trigger":"once"}`)
	alerts.WaitOpen(m2)
	k := newTicker(t, f2, now2, "X", "1h", end, 100)
	k.bar.Close = 104
	k.at(end+40, 104.5)
	wantPrices(t, m2, b)
	k.at(end+50, 101.5)
	wantPrices(t, m2, b, 101.5)
}

// Every Time fires once in a clock minute at most: TradingView fired the first crossing of each minute and
// none of the others in it, and two minutes' first crossings 12 s apart both fired (50.5).
func TestEveryTimeFiresOnceAClockMinute(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 99)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"oncePerMinute"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 99)
	k.at(end+10, 101) // the minute's first crossing
	k.at(end+20, 99)  // crossings in the same minute fire nothing
	k.at(end+30, 101)
	wantPrices(t, m, a, 101)
	k.at(end+54, 99.5)
	wantPrices(t, m, a, 101)
	k.next(end+60, end+60, 99.5)
	k.at(end+66, 100.5) // the next minute's first, 12 s after the last crossing
	wantPrices(t, m, a, 101, 100.5)
	k.at(end+70, 99)
	k.at(end+80, 101)
	wantPrices(t, m, a, 101, 100.5)
}

// The bar a crossing fired in is not judged again when it closes, bar against bar: its close against the close
// before it would be the same crossing, and would fire it twice in a new minute.
func TestTheBarDoesntFireAgainWhenItCloses(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 99)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crossesAbove","right":100,"trigger":"oncePerMinute"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 99)
	k.at(end+30, 100.75)
	k.at(end+59, 100.5)
	k.next(end+61, end+60, 100.5) // the close of the bar it fired in, and the next bar's first price
	k.at(end+75, 101)
	k.next(end+121, end+120, 101.5)
	wantPrices(t, m, a, 100.75)
}

// A poll gives several bars at once: the closing price of the bar before counts as a price too.
func TestAPollsLastBarsArePricesInTurn(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 99)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crossesAbove","right":100,"trigger":"once"}`)
	alerts.WaitOpen(m)
	now.Store(end + 70)
	f.send("X", "1m", hub.Update{Poll: true, Bars: []series.Candle{bar(end, 100.5), bar(end+60, 99.5)}})
	wantPrices(t, m, a, 100.5)
	if v := backtest.Num(backtest.Prop(firedFor(m, a)[0], "barTime")); v != float64(end) {
		t.Errorf("fired on the bar at %v, want the one the price crossed in", v)
	}
}

// After the stream was down, the first price is compared with the last one seen before: no fire when the price
// is where it was, one when it crossed meanwhile.
func TestAReconnectFiresOnlyOnARealCross(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 101)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"oncePerMinute"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 101)
	k.at(end+10, 101.5)
	now.Store(end + 200)
	src.set("X", minutely(400, end+180, 101.5))
	f.send("X", "1m", hub.Update{Gap: true, Bars: []series.Candle{bar(end+180, 101.5)}})
	wantPrices(t, m, a)
	now.Store(end + 400)
	down := minutely(400, end+360, 101.5)
	down[len(down)-3].Close = 98 // a bar that closed while the stream was down
	src.set("X", down)
	f.send("X", "1m", hub.Update{Gap: true, Bars: []series.Candle{bar(end+360, 101.5)}})
	wantPrices(t, m, a, 98)
}

// When the app starts again, an alert starts from the close of the bar it was checked to: the price where it
// was fires nothing on the first update, and a crossing while the app was down fires, quoting the close of the
// bar it crossed in.
func TestARestartFiresOnlyOnARealCross(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 101)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"oncePerMinute"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 101)
	k.next(end+61, end+60, 101) // checked to the bar at end
	m.Stop()

	src.set("X", minutely(400, end+120, 101))
	m2 := onFeed(t, newFeed(), src, clock(end+125))
	alerts.WaitOpen(m2)
	wantPrices(t, m2, a)
	m2.Stop()

	down := minutely(400, end+180, 101)
	down[len(down)-2].Close = 99.5
	src.set("X", down)
	m3 := onFeed(t, newFeed(), src, clock(end+185))
	alerts.WaitOpen(m3)
	wantPrices(t, m3, a, 99.5) // and back over at the forming bar's price, in the same minute: once

}

// An edit starts the alert again, as TradingView's restarts it: the new level is judged from the minute's open.
func TestAnEditStartsTheAlertAgain(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 101)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"once"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 101)
	k.at(end+10, 101.5)
	now.Store(end + 15)
	if _, err := m.Update(id(a), obj(t, `{"right":102}`)); err != nil {
		t.Fatal(err)
	}
	k.at(end+20, 101.75)
	wantPrices(t, m, a)
	k.at(end+30, 102.25)
	wantPrices(t, m, a, 102.25)
}

// Entering and exiting a channel go price by price too.
func TestAChannelIsEnteredOnTheUpdate(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 120)), clock(end+5)
	m := streamed(t, f, src, now)
	in := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"enteringChannel","right":110,"right2":100,"trigger":"once"}`)
	out := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"exitingChannel","right":100,"right2":110,"trigger":"once"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 120)
	k.at(end+10, 111)
	wantPrices(t, m, in)
	k.at(end+20, 109)
	wantPrices(t, m, in, 109)
	k.at(end+30, 99)
	wantPrices(t, m, out, 99)
}

// An alert on an indicator is judged as before, on its forming bar against the bar before, as TradingView's
// Once Per Bar is (an indicator's crossing in Pine compares with the bar before): it isn't a price alert.
func TestAnIndicatorAlertIsJudgedBarByBar(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 100)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crossesAbove","right":"sma.value","indicators":{"sma":{"id":"sma","params":{"period":5}}},"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 100)
	k.at(end+10, 101)
	wantPrices(t, m, a, 101)
	k.at(end+20, 99)
	k.at(end+30, 102)
	wantPrices(t, m, a, 101)
}

// A tick is checked against the alerts of its own symbol only, and a price alert's check works out no
// indicator: many alerts on many symbols cost an update only its symbol's few comparisons.
func TestAnUpdateChecksOnlyItsSymbolsAlerts(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 100)), clock(end+5)
	m := streamed(t, f, src, now)
	const symbols, each = 40, 5
	for s := range symbols {
		for n := range each {
			add(t, m, fmt.Sprintf(`{"symbol":"S%d","tf":"1m","left":"close","op":"crosses","right":%d,"trigger":"oncePerMinute"}`, s, 101+n))
		}
	}
	alerts.WaitOpen(m)
	before := alerts.Judged(m)
	k := newTicker(t, f, now, "S7", "1m", end, 100)
	for i := range 100 {
		k.at(end+10, 100+float64(i%3)/10)
	}
	if n := alerts.Judged(m) - before; n != 100*each {
		t.Errorf("%d alerts judged for 100 updates of one symbol, want %d", n, 100*each)
	}
}

// A price at the level exactly is on neither side: touching it and going back is no crossing, and going on
// through it is one.
func TestTouchingTheLevelIsNoCrossing(t *testing.T) {
	for _, c := range []struct {
		op     string
		prices []float64
		want   []float64
	}{
		{"crossesAbove", []float64{101, 100, 101}, nil},
		{"crossesBelow", []float64{99, 100, 99.5}, nil},
		{"crosses", []float64{101, 100, 101, 100, 99}, []float64{99}},
		{"crossesAbove", []float64{99, 100, 101}, []float64{101}},
	} {
		open := 102.0
		if c.op != "crossesAbove" || c.prices[0] < 100 {
			open = c.prices[0]
		}
		if c.op == "crossesBelow" {
			open = 98
		}
		f, src, now := newFeed(), newBars(minutely(400, end, open)), clock(end+5)
		m := streamed(t, f, src, now)
		a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"`+c.op+`","right":100,"trigger":"oncePerMinute"}`)
		alerts.WaitOpen(m)
		k := newTicker(t, f, now, "X", "1m", end, open)
		for i, p := range c.prices {
			k.at(end+10+int64(i), p)
		}
		t.Run(c.op, func(t *testing.T) { wantPrices(t, m, a, c.want...) })
	}
	// An alert made with the minute's open at the level waits for the first side.
	f, src, now := newFeed(), newBars(minutely(400, end, 100)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"once"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 100)
	k.at(end+10, 99.5)
	wantPrices(t, m, a)
	k.at(end+20, 100.5)
	wantPrices(t, m, a, 100.5)
}

// A manual check (POST /api/alerts/check) while the stream checks the alert leaves it to the stream: the poll's
// close isn't written over the price the stream saw.
func TestAManualCheckLeavesAStreamedAlertAlone(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 100)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":110,"trigger":"oncePerMinute"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 100)
	k.at(end+10, 120)
	now.Store(end + 65)
	evaluate(t, m) // the source still says 100
	k.next(end+70, end+60, 120)
	wantPrices(t, m, a, 120)
}

// After a gap longer than the bars kept, the last price seen is days old: it isn't compared with the oldest
// bar, which would fire on a crossing long past.
func TestALongGapDoesntCompareAnOldPrice(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 101)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"oncePerMinute"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 101)
	k.at(end+10, 101.5)
	later := end + 3*24*3600
	now.Store(later + 5)
	src.set("X", minutely(400, later, 99))
	f.send("X", "1m", hub.Update{Gap: true, Bars: []series.Candle{bar(later, 99)}})
	wantPrices(t, m, a)
}

// After the app was down longer than the bars reach, the alert starts from the oldest of them, so a crossing
// still among them fires.
func TestARestartLongerThanTheBarsStillFires(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 101)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"oncePerMinute"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 101)
	k.next(end+61, end+60, 101)
	m.Stop()

	later := end + 1000*60 // 1,000 minutes on: the 400 bars begin after the one it was checked to
	down := minutely(400, later, 101)
	down[len(down)-5].Close = 99
	src.set("X", down)
	m2 := onFeed(t, newFeed(), src, clock(later+5))
	alerts.WaitOpen(m2)
	wantPrices(t, m2, a, 99)
}

// Bars from another source make the alert start again from the close of its checked bar, not from the other
// source's last price.
func TestAnotherSourcesBarsAreNotComparedWithTheLastPrice(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 101)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"oncePerMinute"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 101)
	k.next(end+61, end+60, 101)
	k.at(end+70, 101.5)
	now.Store(end + 80)
	src.set("X", minutely(400, end+60, 99)) // the other source has the symbol at 99 all along
	f.send("X", "1m", hub.Update{Poll: true, Source: "other", Bars: []series.Candle{bar(end+60, 99)}})
	wantPrices(t, m, a)
}

// Renaming an alert or changing its message doesn't start it again: the price it saw stays.
func TestARenameKeepsThePrice(t *testing.T) {
	f, src, now := newFeed(), newBars(hourly(400, end, 101)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1h","left":"close","op":"crosses","right":100,"trigger":"once"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1h", end, 101)
	k.at(end+10, 101.5)
	if _, err := m.Update(id(a), obj(t, `{"name":"BTC 100","message":"through 100"}`)); err != nil {
		t.Fatal(err)
	}
	k.at(end+20, 99)
	wantPrices(t, m, a, 99)
}

// Once Per Minute on an indicator alert keeps 60 s from the last fire: the clock minute is measured for price
// alerts only.
func TestAnIndicatorsOncePerMinuteKeeps60Seconds(t *testing.T) {
	f, src, now := newFeed(), newBars(minutely(400, end, 100)), clock(end+5)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":">","right":"sma.value","indicators":{"sma":{"id":"sma","params":{"period":5}}},"trigger":"oncePerMinute"}`)
	alerts.WaitOpen(m)
	k := newTicker(t, f, now, "X", "1m", end, 100)
	k.at(end+50, 101)
	k.next(end+70, end+60, 101.5)
	wantPrices(t, m, a, 101)
	k.at(end+111, 102)
	wantPrices(t, m, a, 101, 102)
}

// BenchmarkAnUpdateOfManyPriceAlerts is one update of a symbol that 500 price alerts watch, with 50 other
// symbols' alerts beside them.
func BenchmarkAnUpdateOfManyPriceAlerts(b *testing.B) {
	old := store.DataDir
	store.DataDir = b.TempDir()
	b.Cleanup(func() { store.DataDir = old })
	f, src, now := newFeed(), newBars(minutely(400, end, 100)), clock(end+5)
	m := alerts.New()
	m.Candles = src.candles
	m.Now = func() time.Time { return time.Unix(now.Load(), 0) }
	m.UseFeed(f)
	defer m.Stop()
	price := func(symbol string, level int) {
		if _, err := m.Add(backtest.NewObject("symbol", symbol, "tf", "1m", "left", "close", "op", "crosses", "right", float64(level), "trigger", "oncePerMinute")); err != nil {
			b.Fatal(err)
		}
	}
	for s := range 50 {
		for n := range 10 {
			price(fmt.Sprintf("S%d", s), 1000+n)
		}
	}
	for n := range 500 {
		price("X", 1000+n)
	}
	alerts.WaitOpen(m)
	bar := series.Candle{Time: end, Open: 100, High: 101, Low: 99, Close: 100, Volume: 1}
	b.ResetTimer()
	for i := range b.N {
		bar.Close = 100 + float64(i%7)/10
		f.send("X", "1m", hub.Update{Bars: []series.Candle{bar}})
	}
}
