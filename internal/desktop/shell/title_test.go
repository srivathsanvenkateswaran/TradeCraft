package shell

import (
	"image"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// told is the titles that a shell's OnTitle was told.
type told struct {
	mu    sync.Mutex
	calls []string
}

func (o *told) on(title string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.calls = append(o.calls, title)
}

// take is the calls since the last take.
func (o *told) take() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	c := o.calls
	o.calls = nil
	return c
}

// initialShell is a shell on stateJSON whose page's address asked for sym and tf.
func initialShell(t *testing.T, stateJSON, sym, tf string) (ts *testShell, changes *atomic.Int32) {
	t.Helper()
	changes = new(atomic.Int32)
	ts = openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
		cfg.Initial.Symbol, cfg.Initial.TF = sym, tf
		cfg.State.Subscribe(func(state.Change) { changes.Add(1) })
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts, changes
}

// chartCalls is what the chart was asked to load: Candles' calls without those for the chart's compares.
func (ts *testShell) chartCalls() []candleCall {
	return slices.DeleteFunc(ts.data.calls(), func(c candleCall) bool { return slices.Contains(ts.shown.Compares, c.Symbol) })
}

// twoPanes is a state of one chart, the first pane's, with a second pane beyond the grid.
const twoPanes = `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D","type":"line","compare":["US:AAPL","US:KO"]},` +
	`{"symbol":"US:KO","tf":"1W"}]}`

func TestInitialOpensTheAddressesChart(t *testing.T) {
	ts, changes := initialShell(t, twoPanes, "US:AAPL", "240")
	if got := ts.chartCalls(); !slices.Equal(got, []candleCall{{"US:AAPL", "4h", 3000}}) {
		t.Errorf("loaded %v", got)
	}
	// The pane on screen has it, as if the symbol had been chosen, and nothing else is different.
	if got := written(t, ts)["panes"]; !isJSON(t, got, `[{"symbol":"US:AAPL","tf":"4h","type":"line","compare":["US:KO"]},{"symbol":"US:KO","tf":"1W"}]`) {
		t.Errorf("saved %v", got)
	}
	if n := changes.Load(); n != 1 {
		t.Errorf("the state changed %d times", n)
	}
}

// What the address leaves out stays as it is saved, and a symbol is taken as a typed one is.
func TestInitialWithOneOfTheTwo(t *testing.T) {
	for _, c := range []struct {
		sym, tf string
		want    candleCall
	}{
		{" aapl ", "", candleCall{"AAPL", "1D", 3000}},
		{"", "W", candleCall{"BINANCE:BTCUSDT", "1W", 3000}},
		{"BINANCE:BTCUSDT", "5", candleCall{"BINANCE:BTCUSDT", "5m", 3000}},
	} {
		ts, _ := initialShell(t, twoPanes, c.sym, c.tf)
		if got := ts.chartCalls(); !slices.Equal(got, []candleCall{c.want}) {
			t.Errorf("%q %q: loaded %v", c.sym, c.tf, got)
		}
	}
}

func TestInitialThatEqualsTheStateWritesNothing(t *testing.T) {
	for _, c := range []struct{ state, sym, tf string }{
		{twoPanes, "BINANCE:BTCUSDT", "1D"},
		{twoPanes, "binance:btcusdt", "D"},
		{twoPanes, "", ""},
		{"", "BINANCE:BTCUSDT", "1D"}, // the default chart of a state without any
		{"", "", ""},
	} {
		_, changes := initialShell(t, c.state, c.sym, c.tf)
		if n := changes.Load(); n != 0 {
			t.Errorf("%q %q: the state changed %d times", c.sym, c.tf, n)
		}
	}
}

func TestABadInitialIntervalIsIgnored(t *testing.T) {
	ts, changes := initialShell(t, twoPanes, "", "zz")
	if _, ok := ts.w.Find("The page's address has an interval that isn't one: zz"); !ok {
		t.Errorf("no toast: %v", ts.w.Texts())
	}
	if got := ts.chartCalls(); changes.Load() != 0 || !slices.Equal(got, []candleCall{{"BINANCE:BTCUSDT", "1D", 3000}}) {
		t.Errorf("%d changes, loaded %v", changes.Load(), got)
	}
	// The symbol beside it counts, and a long one is cut.
	ts, _ = initialShell(t, twoPanes, "US:AAPL", strings.Repeat("z", 150))
	if _, ok := ts.w.Find("The page's address has an interval that isn't one: " + strings.Repeat("z", 20) + "…"); !ok {
		t.Errorf("no toast: %v", ts.w.Texts())
	}
	if got := ts.chartCalls(); !slices.Equal(got, []candleCall{{"US:AAPL", "1D", 3000}}) {
		t.Errorf("loaded %v", got)
	}
}

// A page shows its loading screen until the first load has ended: the message starts then, and has its whole time.
func TestABadInitialIntervalIsToldWithTheFirstChart(t *testing.T) {
	gate := make(chan struct{})
	ts := openTestShellWith(t, twoPanes, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.gates = map[string]chan struct{}{"1D": gate}
		cfg.Initial.TF = "zz"
	})
	const says = "The page's address has an interval that isn't one: zz"
	ts.w.Advance(4 * time.Second)
	if _, ok := ts.w.Find(says); ok {
		t.Error("the message is there before the chart")
	}
	close(gate)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	for _, c := range []struct {
		after time.Duration
		shown bool
	}{{0, true}, {3 * time.Second, true}, {2 * time.Second, false}} {
		ts.w.Advance(c.after)
		ts.w.Frame()
		if _, ok := ts.w.Find(says); ok != c.shown {
			t.Errorf("%v later the message is there: %v", c.after, ok)
		}
	}
	ts.setTf("4h") // another load doesn't say it again
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if _, ok := ts.w.Find(says); ok {
		t.Error("the message is back")
	}
}

// pageShell is a shell with an OnTitle and one live chart of BINANCE:BTCUSDT on 1h, and the chart's feed. Its
// clock is the window's. visible is its Config.Visible.
func pageShell(t *testing.T) (ts *testShell, feed *fakeFeed, o *told, visible *atomic.Bool) {
	t.Helper()
	quiet(t)
	o, visible = &told{}, new(atomic.Bool)
	visible.Store(true)
	ts = openTestShellWith(t, `{"panes":[{"symbol":"`+liveSymbol+`","tf":"1h"}]}`, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
		cfg.Web, cfg.OnTitle, cfg.Visible = true, o.on, visible.Load
		cfg.quoteTicker = newFakeTicker().make
		cfg.Now = func() time.Time {
			if ts == nil || ts.w == nil {
				return testStart
			}
			return ts.w.Now()
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	// The rows' request has its answer, so that the quotes that a test sets count.
	for end := time.Now().Add(5 * time.Second); !ts.watchlist.feed.fresh(liveSymbol); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no quotes came")
		}
		ts.w.Frame()
	}
	feeds := ts.data.liveFeeds()
	return ts, feeds[len(feeds)-1], o, visible
}

// hold has the data answer no load of the interval tf until the test closes the channel.
func hold(ts *testShell, tf string) chan struct{} {
	gate := make(chan struct{})
	ts.data.mu.Lock()
	defer ts.data.mu.Unlock()
	ts.data.gates = map[string]chan struct{}{tf: gate}
	return gate
}

func TestTheTitleFollowsTheChart(t *testing.T) {
	ts, feed, o, _ := pageShell(t)
	bar := lastBar(ts)
	// New tells of the symbol, and the first price doesn't wait.
	if got := o.take(); !slices.Equal(got, []string{"BTCUSDT", titleOf(liveSymbol, 0, bar.Close, math.NaN())}) {
		t.Errorf("New and the load told %q", got)
	}
	ts.w.Advance(titleEvery)
	ts.w.Frame()
	if got := o.take(); len(got) != 0 {
		t.Errorf("nothing changed, and it told %q", got)
	}
	// The first of ten prices within a second is told at once, and the last when the second is over.
	for i := range 10 {
		feed.tick(moved(bar, bar.Close+float64(i+1)))
		ts.w.Frame()
		ts.w.Advance(50 * time.Millisecond)
	}
	if got := o.take(); !slices.Equal(got, []string{titleOf(liveSymbol, 0, bar.Close+1, math.NaN())}) {
		t.Errorf("ten prices told %q", got)
	}
	ts.w.Advance(titleEvery)
	if got := o.take(); !slices.Equal(got, []string{titleOf(liveSymbol, 0, bar.Close+10, math.NaN())}) {
		t.Errorf("the end of the second told %q", got)
	}
	// Another symbol is told once, right away and without the old one's price, however little time has
	// passed; its own price comes with its bars.
	gate := hold(ts, "1h")
	ts.setSymbol("US:KO")
	ts.w.Frame()
	if got := o.take(); !slices.Equal(got, []string{"KO"}) {
		t.Errorf("another symbol told %q", got)
	}
	close(gate)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := o.take(); len(got) != 1 || !strings.HasPrefix(got[0], "KO ") {
		t.Errorf("its bars told %q", got)
	}
	// Another interval keeps the price, and the title.
	ts.setTf("4h")
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := o.take(); len(got) != 0 {
		t.Errorf("another interval told %q", got)
	}
	// A change made elsewhere is told as well.
	defer close(hold(ts, "1D"))
	patch(t, ts, "panes", `[{"symbol":"US:AAPL","tf":"1D"}]`)
	ts.w.Frame()
	if got := o.take(); !slices.Equal(got, []string{"AAPL"}) {
		t.Errorf("a change from elsewhere told %q", got)
	}
}

// A symbol that the data resolves to another id is told as that, and one without bars has no price.
func TestTheTitleOfASymbolThatResolvesOrDoesnt(t *testing.T) {
	ts, _, o, _ := pageShell(t)
	o.take()
	ts.data.mu.Lock()
	ts.data.symbolAs = "US:AAPL"
	ts.data.mu.Unlock()
	ts.setSymbol("AAPL")
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Advance(2 * titleEvery)
	if got := o.take(); len(got) == 0 || !strings.HasPrefix(got[len(got)-1], "AAPL 1") {
		t.Errorf("a symbol that resolves told %q", got)
	}
	ts.data.mu.Lock()
	ts.data.symbolAs, ts.data.err = "", os.ErrNotExist
	ts.data.mu.Unlock()
	ts.setSymbol("NOPE:XYZ")
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Advance(2 * titleEvery)
	if got := o.take(); !slices.Equal(got, []string{"XYZ"}) {
		t.Errorf("a symbol that doesn't resolve told %q", got)
	}
}

// The window draws no frames while it can't be seen, and the title follows the price all the same.
func TestTheTitleGoesOnInAHiddenPage(t *testing.T) {
	ts, feed, o, visible := pageShell(t)
	bar := lastBar(ts)
	ts.setQuotes(map[string]Quote{liveSymbol: {Price: bar.Close, ChangePct: 0}})
	ts.w.Advance(2 * titleEvery)
	ts.w.Frame()
	o.take()
	frames := ts.w.Frames()
	feed.tick(moved(bar, bar.Close*1.01))
	if got := o.take(); len(got) != 0 {
		t.Errorf("a price without a frame in a page that is shown told %q", got)
	}
	visible.Store(false)
	feed.tick(moved(bar, bar.Close*1.02))
	if got := o.take(); len(got) != 1 || !strings.HasSuffix(got[0], " ▲ +2% TradeCraft") {
		t.Errorf("a price in a hidden page told %q", got)
	}
	feed.tick(moved(bar, bar.Close*1.03)) // within the second
	feed.out(live.Update{State: live.Polling})
	feed.tick(moved(bar, math.NaN()))
	if got := o.take(); len(got) != 0 || ts.w.Frames() != frames {
		t.Errorf("told %q, and %d frames", got, ts.w.Frames()-frames)
	}
	ts.setSymbol("US:KO") // which stops the feed
	ts.w.Frame()
	o.take()
	feed.tick(moved(bar, bar.Close*2))
	if got := o.take(); len(got) != 0 {
		t.Errorf("the feed of the chart before told %q", got)
	}
}

// Binance sends a bar every 2 seconds, traded or not. A price that came too soon after the last title, in a
// hidden page or just before it was hidden, is told when the same bar comes again.
func TestAHiddenPagesLastPriceIsTold(t *testing.T) {
	ts, feed, o, visible := pageShell(t)
	bar := lastBar(ts)
	ts.w.Advance(2 * titleEvery)
	o.take()
	untold := func(close float64) {
		t.Helper()
		feed.tick(moved(bar, close))
		if got := o.take(); len(got) != 0 {
			t.Errorf("%v came too soon or without a frame, and told %q", close, got)
		}
	}
	untold(121) // asks for a frame, and the tab is hidden before there is one
	visible.Store(false)
	feed.tick(moved(bar, 121))
	if got := o.take(); !slices.Equal(got, []string{titleOf(liveSymbol, 0, 121, math.NaN())}) {
		t.Errorf("the price from before told %q", got)
	}
	untold(170)                                                             // within the second
	ts.Shell.cfg.Now = func() time.Time { return testStart.Add(time.Hour) } // no frame
	frames := ts.w.Frames()
	for range 3 {
		feed.tick(moved(bar, 170))
	}
	if got := o.take(); !slices.Equal(got, []string{titleOf(liveSymbol, 0, 170, math.NaN())}) || ts.w.Frames() != frames {
		t.Errorf("the same bar three times told %q", got)
	}
}

// After a market's close the quote goes on, with its change counted from the close, and the chart's bars stay:
// the title has the quote's price and change, not the close with that change.
func TestTheTitleAfterTheClose(t *testing.T) {
	ts, feed, o, visible := pageShell(t)
	bar := lastBar(ts)
	ts.setQuotes(map[string]Quote{liveSymbol: {Price: bar.Close * 0.99, ChangePct: -1}})
	ts.w.Advance(2 * titleEvery)
	ts.w.Frame()
	want := titleOf(liveSymbol, 0, bar.Close*0.99, bar.Close)
	if got := o.take(); len(got) == 0 || got[len(got)-1] != want || !strings.HasSuffix(want, " ▼ −1% TradeCraft") {
		t.Errorf("told %q, want %q", got, want)
	}
	// A poll that brings the same bars again changes nothing, also in a hidden page.
	poll := live.Update{Bars: []series.Candle{bar}, State: live.Polling, Poll: true}
	for _, shown := range []bool{true, false} {
		visible.Store(shown)
		ts.w.Advance(2 * titleEvery)
		feed.out(poll)
		if shown {
			ts.w.Frame()
		}
		if got := o.take(); len(got) != 0 {
			t.Errorf("shown %v: a poll without news told %q", shown, got)
		}
	}
}

// titleShell is a shell of a page whose chart, with its first bars on screen, is of sym, and whose list is
// US:KO and US:PEP. reply answers the requests for quotes, each of which goes to data.quoted. Without web it has
// no OnTitle.
func titleShell(t *testing.T, sym string, web bool, reply func(syms []string) (map[string]Quote, error)) (*testShell, *told, *fakeTicker) {
	t.Helper()
	quiet(t)
	o, ft := &told{}, newFakeTicker()
	ts := openTestShellWith(t, `{"panes":[{"symbol":"`+sym+`","tf":"1h"}],"watchlists":{"Main":["US:KO","US:PEP"]}}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		cfg.quoteTicker = ft.make
		f.quoted, f.quotes = make(chan []string, 64), reply
		if web {
			cfg.OnTitle = o.on
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts, o, ft
}

// requests is the next n requests for quotes, each as its symbols, in the order of their text. The test fails
// when there is another one.
func (ts *testShell) requests(t *testing.T, n int) (out []string) {
	t.Helper()
	for range n {
		out = append(out, strings.Join(ts.asked(t), " "))
	}
	slices.Sort(out)
	ts.w.Frame()
	ts.noRequest(t, "after those that were expected")
	return out
}

// choose shows sym on the chart and waits for its load.
func (ts *testShell) choose(t *testing.T, sym string) {
	t.Helper()
	ts.setSymbol(sym)
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
}

// awaitTitle lays out frames until the title ends in end.
func awaitTitle(t *testing.T, ts *testShell, o *told, end string) {
	t.Helper()
	last := ""
	for deadline := time.Now().Add(5 * time.Second); !strings.HasSuffix(last, end) || last == ""; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the title is %q, want one that ends in %q", last, end)
		}
		ts.w.Advance(titleEvery)
		ts.w.Frame()
		if got := o.take(); len(got) > 0 {
			last = got[len(got)-1]
		}
	}
}

// The day's change in the title is the quote's of the chart's symbol. It is asked for by itself when the
// symbol isn't among the rows on screen or the panel is closed, and only with the rows when it is. Without an
// OnTitle only the rows are asked for.
func TestTheTitlesQuote(t *testing.T) {
	reply := fixedQuotes(map[string]Quote{"US:XOM": quote(100, -1.5), "US:KO": quote(50, 2), "US:PEP": quote(60, 1)})
	ts, o, _ := titleShell(t, "US:XOM", true, reply)
	if got := ts.requests(t, 2); !slices.Equal(got, []string{"US:KO US:PEP", "US:XOM"}) {
		t.Errorf("asked for %q", got)
	}
	awaitTitle(t, ts, o, " ▼ −1.5% TradeCraft")
	press(t, ts.w, railName) // closes the panel
	ts.noRequest(t, "with the panel closed, while the title's own goes on")

	ts, o, _ = titleShell(t, "US:KO", true, reply)
	if got := ts.requests(t, 1); !slices.Equal(got, []string{"US:KO US:PEP"}) {
		t.Errorf("with the symbol among the rows: asked for %q", got)
	}
	awaitTitle(t, ts, o, " ▲ +2% TradeCraft")
	for _, want := range []string{"US:KO", "US:KO US:PEP"} { // the panel closes, and opens again
		press(t, ts.w, railName)
		if got := ts.requests(t, 1); !slices.Equal(got, []string{want}) {
			t.Errorf("asked for %q, want %q", got, want)
		}
	}

	ts, _, _ = titleShell(t, "US:XOM", false, reply)
	if got := ts.requests(t, 1); !slices.Equal(got, []string{"US:KO US:PEP"}) {
		t.Errorf("without a title: asked for %q", got)
	}
	press(t, ts.w, railName)
	ts.noRequest(t, "without a title or a panel")
}

// A chart without bars has no change in its title, and its symbol may be one for which a source refuses the
// whole request.
func TestNoQuoteForAChartWithoutBars(t *testing.T) {
	ts, _, _ := titleShell(t, "US:XOM", true, fixedQuotes(nil))
	for range 2 {
		ts.asked(t)
	}
	ts.data.mu.Lock()
	ts.data.err = os.ErrNotExist
	ts.data.mu.Unlock()
	ts.choose(t, "BINANCE:XYZXYZ")
	ts.w.Frame()
	ts.noRequest(t, "after a load that failed")
}

// Neither a hang nor an error of the chart symbol's quote reaches the rows, and one that hangs doesn't hold up
// the next symbol's.
func TestTheTitlesQuoteLeavesTheRowsAlone(t *testing.T) {
	hang := make(chan struct{})
	defer close(hang)
	var ko atomic.Int64
	ko.Store(50)
	ts, o, ft := titleShell(t, "US:XOM", true, func(syms []string) (map[string]Quote, error) {
		switch {
		case slices.Contains(syms, "US:XOM"):
			<-hang
		case slices.Contains(syms, "US:BAD"):
			return nil, os.ErrNotExist
		}
		return fixedQuotes(map[string]Quote{"US:KO": quote(float64(ko.Load()), 2), "US:PEP": quote(60, 1), "US:CVX": quote(70, 3)})(syms)
	})
	row := func(want string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; {
			ft.tick(time.Millisecond) // whichever goroutine takes it, if one doesn't hang
			ts.w.Frame()
			got := ts.rowTexts(t, "KO")
			if len(got) > 1 && got[1] == want {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("the row says %q, want %s", got, want)
			}
		}
	}
	row("50.00")
	ko.Store(51)
	row("51.00")
	// Its bars are there before the next frame, which so never sees a chart without them.
	ts.setSymbol("US:CVX")
	for end := time.Now().Add(5 * time.Second); ts.loads.Pending() != "" && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	awaitTitle(t, ts, o, " ▲ +3% TradeCraft")
	ts.choose(t, "US:BAD")
	ko.Store(52)
	row("52.00")
}

// A symbol that comes back on the chart has the price of its new bars, not the one that the feed or a quote had
// when it was there before. A quote counts again once a request has brought it, also when it is the same, and
// then with its price: after a market's close its change isn't the bars'.
func TestTheTitleOfASymbolThatComesBack(t *testing.T) {
	var fails atomic.Bool
	ts, o, ft := titleShell(t, "US:KO", true, func(syms []string) (map[string]Quote, error) {
		if fails.Load() {
			return nil, os.ErrNotExist
		}
		return fixedQuotes(map[string]Quote{"US:KO": quote(240, 2), "US:PEP": quote(60, 1)})(syms)
	})
	close := lastBar(ts).Close
	awaitTitle(t, ts, o, "KO 240.00 ▲ +2% TradeCraft")
	ts.choose(t, "US:XOM") // of which there is no quote
	awaitTitle(t, ts, o, titleOf("US:XOM", 2, close, math.NaN()))
	feeds := ts.data.liveFeeds()
	feeds[len(feeds)-1].tick(moved(lastBar(ts), 300))
	awaitTitle(t, ts, o, "XOM 300.00 TradeCraft")

	// The rows' request fails, so the quote that KO's row still has may be old.
	fails.Store(true)
	for end := time.Now().Add(5 * time.Second); ts.watchlist.feed.fresh("US:KO"); ts.w.Frame() {
		ft.tick(time.Millisecond)
		if time.Now().After(end) {
			t.Fatal("the quote of a request that failed counts")
		}
	}
	o.take()
	ts.choose(t, "US:KO")
	awaitTitle(t, ts, o, titleOf("US:KO", 2, close, math.NaN()))
	// The same quote again asks for a frame, and the title has it.
	fails.Store(false)
	drainWakes(ts)
	for end := time.Now().Add(5 * time.Second); len(ts.data.woke) == 0; {
		ft.tick(time.Millisecond)
		if time.Now().After(end) {
			t.Fatal("the same quote after a failure asked for no frame")
		}
	}
	awaitTitle(t, ts, o, "KO 240.00 ▲ +2% TradeCraft")

	// Another interval of the same symbol keeps the quote's price, and so does a bar with the same close.
	ts.setTf("4h")
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	bar := lastBar(ts)
	bar.Volume++
	feeds = ts.data.liveFeeds()
	feeds[len(feeds)-1].tick(bar)
	ts.w.Frame()
	ts.w.Advance(2 * titleEvery)
	if got := o.take(); len(got) != 0 {
		t.Errorf("another interval told %q", got)
	}

	// A symbol in no list comes back too, with its own request.
	ts.choose(t, "US:XOM")
	awaitTitle(t, ts, o, titleOf("US:XOM", 2, close, math.NaN()))
}

// The quotes that the window had before it was hidden aren't fresh when it is shown again, until a request has
// brought them.
func TestQuotesFromBeforeTheWindowWasHiddenArentFresh(t *testing.T) {
	var visible atomic.Bool
	visible.Store(true)
	ft, woke := newFakeTicker(), make(chan struct{}, 10)
	f := quoteFeed{data: &fakeData{quotes: fixedQuotes(map[string]Quote{"A": quote(1, 1)})}, wake: func() { woke <- struct{}{} }, ticker: ft.make, visible: visible.Load, title: true}
	t.Cleanup(f.stop)
	check := func(when string, want bool) {
		t.Helper()
		f.take()
		if f.fresh("A") != want {
			t.Errorf("%s: fresh %v", when, !want)
		}
	}
	awake := func(what string) {
		t.Helper()
		select {
		case <-woke:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s asked for no frame", what)
		}
	}
	f.show([]string{"A"}, []string{"A"}, nil)
	awake("the first answer")
	check("after it", true)
	visible.Store(false)
	for range 2 { // the second is taken once the first has been dealt with
		ft.tick(5 * time.Second)
	}
	check("hidden", false)
	visible.Store(true)
	f.show([]string{"A"}, []string{"A"}, nil)
	awake("the same quote again")
	check("shown again", true)
}

func TestTitleOf(t *testing.T) {
	none := math.NaN()
	for _, c := range []struct {
		symbol       string
		decimals     int
		last, before float64
		want         string
	}{
		{"BINANCE:BTCUSDT", 2, 47447.47, 47428.5, "BTCUSDT 47,447.47 ▲ +0.04% TradeCraft"},
		{"BINANCE:ETHUSDT", 2, 1433.74, 1442.97, "ETHUSDT 1,433.74 ▼ −0.64% TradeCraft"},
		{"BINANCE:BTCUSDT", 2, 100.4, 100, "BTCUSDT 100.40 ▲ +0.4% TradeCraft"}, // no 0 at the end of a change
		{"BINANCE:BTCUSDT", 2, 103, 100, "BTCUSDT 103.00 ▲ +3% TradeCraft"},
		{"US:KO", 2, 97.05, 97.05, "KO 97.05 0% TradeCraft"},
		{"US:KO", 2, 97.0501, 97.05, "KO 97.05 0% TradeCraft"}, // rounds to nothing: no arrow
		{"US:KO", 2, 97.0499, 97.05, "KO 97.05 0% TradeCraft"},
		{"US:KO", 2, 97.05, none, "KO 97.05 TradeCraft"},
		{"US:KO", 2, 97.05, 0, "KO 97.05 TradeCraft"},
		{"US:KO", 2, none, 96, "KO"},
		{"US:KO", 2, none, none, "KO"},
		{"SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT", 2, 33.1, none, "BTCUSDT/ETHUSDT 33.10 TradeCraft"},
		{"BITSTAMP:BTCUSD", 0, 47414, none, "BTCUSD 47,414 TradeCraft"},
		{"BINANCE:DOGEUSDT", 5, 0.3141, none, "DOGEUSDT 0.31410 TradeCraft"},
		{"SPREAD:US:A - US:B", 2, -3.5, none, "A-B −3.50 TradeCraft"},
	} {
		if got := titleOf(c.symbol, c.decimals, c.last, c.before); got != c.want {
			t.Errorf("%s %v %v: %q, want %q", c.symbol, c.last, c.before, got, c.want)
		}
	}
}

// The title has the price as the chart's axis has it, with the decimals that the bars have, also in a hidden page.
func TestTheTitlesDecimalsAreTheCharts(t *testing.T) {
	o, visible := &told{}, new(atomic.Bool)
	visible.Store(true)
	quiet(t)
	ts := openTestShellWith(t, `{"panes":[{"symbol":"BITSTAMP:BTCUSD","tf":"1h"}]}`, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
		cfg.Web, cfg.OnTitle, cfg.Visible = true, o.on, visible.Load
		cfg.quoteTicker = newFakeTicker().make
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data) // whose prices are whole
	awaitTitle(t, ts, o, "BTCUSD "+strconv.Itoa(int(lastBar(ts).Close))+" TradeCraft")
	ts.w.Advance(2 * titleEvery)
	visible.Store(false)
	ts.Shell.cfg.Now = func() time.Time { return testStart.Add(time.Hour) }
	feeds := ts.data.liveFeeds()
	feeds[len(feeds)-1].tick(moved(lastBar(ts), 47414))
	if got := o.take(); !slices.Equal(got, []string{"BTCUSD 47,414 TradeCraft"}) {
		t.Errorf("the hidden page told %q", got)
	}
}

func TestClassicVersionEntry(t *testing.T) {
	for _, web := range []bool{true, false} {
		var opened []string
		ts := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
			cfg.Web, cfg.OpenURL = web, func(u string) { opened = append(opened, u) }
		})
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		press(t, ts.w, "Main menu")
		if _, ok := ts.w.FindButton("Classic version"); ok != web {
			t.Errorf("web %v: the entry is there: %v", web, ok)
		}
		if web {
			press(t, ts.w, "Classic version")
			if !slices.Equal(opened, []string{"/"}) {
				t.Errorf("it opened %v", opened)
			}
			press(t, ts.w, "Main menu")
		}
		// The theme's row does what it did, wherever it is.
		was := ts.shown.Theme
		press(t, ts.w, "Dark theme")
		if ts.shown.Theme == was {
			t.Errorf("web %v: the theme's row did nothing", web)
		}
	}
}

// OnTab is told the title's parts when the title changes: the symbol, the price, the change and its direction
// (35.5).
func TestTabTitleOf(t *testing.T) {
	p := tabTitleOf("NSE:NIFTY", 2, 24538.2, 24800)
	if p.Symbol != "NIFTY" || p.Price != "24,538.20" || p.Change != "1.06%" || p.Dir != -1 {
		t.Errorf("a falling chart gives %+v", p)
	}
	if p = tabTitleOf("X:ONE", 0, 12, 10); p.Dir != 1 || p.Change != "20%" {
		t.Errorf("a rising one gives %+v", p)
	}
	if p = tabTitleOf("X:ONE", 0, math.NaN(), 10); p.Symbol != "ONE" || p.Price != "" || p.Change != "" {
		t.Errorf("without a price: %+v", p)
	}
	if p = tabTitleOf("X:ONE", 0, 10, 10); p.Change != "0%" || p.Dir != 0 {
		t.Errorf("an unchanged price: %+v", p)
	}
}
