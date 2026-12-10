package shell

import (
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/series"
)

// fakeFeed is a feed that a test drives by calling out itself.
type fakeFeed struct {
	symbol, provider, tf string
	out                  func(live.Update)
	done                 chan struct{}
	stop                 sync.Once
}

func (f *fakeFeed) Stop()                 { f.stop.Do(func() { close(f.done) }) }
func (f *fakeFeed) Done() <-chan struct{} { return f.done }

// stopped is whether Stop was called.
func (f *fakeFeed) stopped() bool {
	select {
	case <-f.done:
		return true
	default:
		return false
	}
}

// tick sends one socket bar.
func (f *fakeFeed) tick(b series.Candle) {
	f.out(live.Update{Bars: []series.Candle{b}, State: live.Streaming})
}

func (f *fakeData) Live(symbol, provider, tf string, out func(live.Update)) Feed {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.noLive {
		return nil
	}
	feed := &fakeFeed{symbol: symbol, provider: provider, tf: tf, out: out, done: make(chan struct{})}
	f.feeds = append(f.feeds, feed)
	return feed
}

// liveFeeds is what Live returned so far.
func (f *fakeData) liveFeeds() []*fakeFeed {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.feeds)
}

// setBars sets what Candles returns from now on.
func (f *fakeData) setBars(bars []series.Candle) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bars = bars
}

const liveSymbol = "BINANCE:BTCUSDT"

// liveShell is a shell whose chart of liveSymbol on 1h, of chart type typ ("" for candles), has loaded
// bars, and the feed that Data gave it. The data sources' answer has been shown, and nothing is waiting to
// wake the window. The bars are the first load's, the one New starts: a second load would cancel it, and a
// cancelled load still calls Candles, on its own goroutine, at any later line of the test.
func liveShell(t *testing.T, typ string, bars []series.Candle) (*testShell, *fakeFeed) {
	t.Helper()
	quiet(t)
	pane := `{"symbol":"` + liveSymbol + `","tf":"1h"`
	if typ != "" {
		pane += `,"type":"` + typ + `"`
	}
	ts := openTestShellWith(t, `{"panes":[`+pane+`}]}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.bars = bars
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForSources(t, ts)
	feeds := ts.data.liveFeeds()
	if len(feeds) == 0 || len(ts.chart.Data().Bars) != len(bars) {
		t.Fatalf("%d feeds, %d bars on the chart", len(feeds), len(ts.chart.Data().Bars))
	}
	drainWakes(ts)
	return ts, feeds[len(feeds)-1]
}

// lastBar is the chart's last raw bar.
func lastBar(ts *testShell) series.Candle {
	d := ts.chart.Data()
	return d.Bars[len(d.Bars)-1]
}

// wakes is how many frames were asked for since the last call.
func wakes(ts *testShell) int {
	n := len(ts.data.woke)
	drainWakes(ts)
	return n
}

// waitForReload waits until a reload has ended and lays out the frame that takes it.
func waitForReload(t *testing.T, ts *testShell) {
	t.Helper()
	for {
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Second):
			t.Fatal("the reload didn't wake the window")
		}
		done := ts.live.reloads.Pending() == ""
		ts.w.Frame()
		if done {
			return
		}
	}
}

// moved is b with another close, a high and low that fit it, and the volume up.
func moved(b series.Candle, close float64) series.Candle {
	b.Close, b.High, b.Low, b.Volume = close, max(b.High, close), min(b.Low, close), b.Volume+1
	return b
}

func TestAFeedStartsAfterTheLoad(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	if f.symbol != liveSymbol || f.provider != "Test" || f.tf != "1h" {
		t.Errorf("Live got %q, %q, %q", f.symbol, f.provider, f.tf)
	}
	n := len(ts.data.liveFeeds())

	// A failed load and an empty one start none.
	ts.data.mu.Lock()
	ts.data.err = errors.New("no such symbol")
	ts.data.mu.Unlock()
	ts.load(liveSymbol, "4h", defaultBars)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if !f.stopped() {
		t.Error("the feed wasn't stopped when the next load started")
	}
	ts.data.mu.Lock()
	ts.data.err = nil
	ts.data.mu.Unlock()
	ts.data.setBars(nil)
	ts.load(liveSymbol, "1h", defaultBars)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := len(ts.data.liveFeeds()); got != n {
		t.Errorf("%d feeds after a failed and an empty load, want %d", got, n)
	}
}

func TestNoFeedIsFine(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.data.mu.Lock()
	ts.data.noLive = true
	ts.data.mu.Unlock()
	ts.load(liveSymbol, "1h", defaultBars)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if len(ts.chart.Data().Bars) != len(openBars) || ts.live.feed != nil {
		t.Fatalf("%d bars, feed %v", len(ts.chart.Data().Bars), ts.live.feed)
	}
	ts.load(liveSymbol, "4h", defaultBars)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.Close()
}

func TestATickUpdatesTheLastBar(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	n := len(ts.chart.Data().Bars)
	b := moved(lastBar(ts), 150)
	f.tick(b)
	if got := wakes(ts); got != 1 {
		t.Fatalf("a tick asked for %d frames", got)
	}
	ts.w.Frame()
	if got := lastBar(ts); got != b || len(ts.chart.Data().Bars) != n {
		t.Fatalf("the last bar is %+v of %d, want %+v of %d", got, len(ts.chart.Data().Bars), b, n)
	}
	if got := wakes(ts); got != 0 {
		t.Fatalf("applying the tick asked for %d more frames", got)
	}
}

func TestANewBarIsAppended(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	n := len(ts.chart.Data().Bars)
	b := lastBar(ts)
	b.Time += 3600
	b = moved(b, 99)
	f.tick(b)
	ts.w.Frame()
	if got := lastBar(ts); got != b || len(ts.chart.Data().Bars) != n+1 {
		t.Fatalf("the last bar is %+v of %d, want %+v of %d", got, len(ts.chart.Data().Bars), b, n+1)
	}
}

// A socket that sends the bar it sent last again, as Binance does every 2 seconds when nothing was traded,
// asks for no frame and leaves nothing to apply. After a poll the same bar is taken again: the poll's bars
// may be older.
func TestARepeatedTickAsksForNoFrame(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	// Each change of the feed's state below asks the data sources how they are, and the answer wakes the
	// window on its own goroutine, at any later line. Here no answer comes, so every wake is the feed's.
	ts.data.mu.Lock()
	ts.data.sourcesGate = make(chan struct{})
	ts.data.mu.Unlock()
	b := moved(lastBar(ts), 150)
	f.tick(b)
	ts.w.Frame()
	drainWakes(ts)
	queued := func() int {
		ts.live.mu.Lock()
		defer ts.live.mu.Unlock()
		return len(ts.live.queue)
	}
	frames := ts.w.Frames()
	for range 5 {
		f.tick(b)
	}
	if got := wakes(ts); got != 0 || queued() != 0 || ts.w.Frames() != frames {
		t.Fatalf("the same bar again asked for %d frames and left %d updates", got, queued())
	}
	// The same bar in another state is the state's change.
	f.out(live.Update{Bars: []series.Candle{b}, State: live.Polling})
	if got := wakes(ts); got != 1 || queued() != 1 {
		t.Fatalf("the bar in another state asked for %d frames and left %d updates", got, queued())
	}
	ts.w.Frame()
	f.tick(b)
	ts.w.Frame()
	drainWakes(ts)
	old := lastBar(ts)
	old.Close--
	f.out(live.Update{Bars: []series.Candle{old}, State: live.Streaming, Poll: true})
	ts.w.Frame()
	if lastBar(ts) != old {
		t.Fatalf("the poll's bar isn't on the chart: %+v", lastBar(ts))
	}
	drainWakes(ts)
	f.tick(b)
	if got := wakes(ts); got != 1 {
		t.Fatalf("the bar after a poll asked for %d frames", got)
	}
	ts.w.Frame()
	if lastBar(ts) != b {
		t.Fatalf("the last bar is %+v, want %+v", lastBar(ts), b)
	}
	// Another bar asks for a frame as before.
	b = moved(b, 151)
	f.tick(b)
	if got := wakes(ts); got != 1 {
		t.Fatalf("a new price asked for %d frames", got)
	}
	ts.w.Frame()
	if lastBar(ts) != b {
		t.Fatalf("the last bar is %+v, want %+v", lastBar(ts), b)
	}
}

// A feed that brings nothing costs nothing: no frame is asked for, and none is drawn but the bottom bar's
// clock's, one a minute.
func TestAQuietFeedAsksForNoFrames(t *testing.T) {
	ts, _ := liveShell(t, "", closedBars)
	frames := ts.w.Frames()
	clock := clockFrames(ts.w, 10*time.Minute)
	ts.w.Advance(10 * time.Minute)
	if at, due := ts.w.Wakeup(); due && !isClockTick(ts.w, at) || wakes(ts) != 0 || ts.w.Frames() != frames+clock {
		t.Fatalf("a frame is due at %v (%v); %d frames were drawn, of which %d the clock's", at, due, ts.w.Frames()-frames, clock)
	}
}

// Ticks that come between two frames are applied in one: the bars are drawn again once.
func TestTicksOutsideAFrameAreCoalesced(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	b := lastBar(ts)
	for i := range 5 {
		b = moved(b, 100+float64(i))
		f.tick(b)
	}
	if got := wakes(ts); got != 1 {
		t.Fatalf("five ticks asked for %d frames", got)
	}
	builds := ts.chart.BodyBuilds()
	ts.w.Frame()
	if got := ts.chart.BodyBuilds() - builds; got != 1 || lastBar(ts) != b {
		t.Fatalf("the bars were drawn %d times; the last bar is %+v, want %+v", got, lastBar(ts), b)
	}
}

// Renko is rebuilt from all raw bars on every update, so it takes live bars at most once a second: three
// ticks in 300 ms are applied in one frame, 1 s after the first.
func TestRebuiltTypesTakeTicksOnceASecond(t *testing.T) {
	ts, f := liveShell(t, "renko", openBars)
	was := lastBar(ts)
	builds := ts.chart.BodyBuilds()
	b := moved(was, 130)
	f.tick(b)
	if got := wakes(ts); got != 1 {
		t.Fatalf("the first tick asked for %d frames", got)
	}
	ts.w.Frame()
	for _, c := range []float64{140, 150} {
		ts.w.Advance(100 * time.Millisecond)
		b = moved(b, c)
		f.tick(b)
		ts.w.Advance(50 * time.Millisecond)
	}
	if got := wakes(ts); got != 0 {
		t.Errorf("the ticks after the first asked for %d frames", got)
	}
	ts.w.Advance(999*time.Millisecond - 300*time.Millisecond)
	if lastBar(ts) != was || ts.chart.BodyBuilds() != builds {
		t.Fatalf("the ticks were applied %v after the first", ts.w.Now().Sub(testStart))
	}
	ts.w.Advance(time.Millisecond)
	if lastBar(ts) != b {
		t.Fatalf("1 s after the first tick, the last bar is %+v", lastBar(ts))
	}
	// The bricks are made on a goroutine (Ruling 1b-V), which asks for the frame that shows them, unless a
	// frame at the same moment (the countdown's) has already taken them.
	if ts.chart.BodyBuilds() == builds {
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Second):
			t.Fatal("the rebuild didn't ask for a frame")
		}
		ts.w.Frame()
	}
	if got := ts.chart.BodyBuilds() - builds; got != 1 {
		t.Fatalf("after the rebuild the bars were drawn %d times", got)
	}
	drainWakes(ts)
	// Candles take each tick in its own frame.
	ts.setType(0)
	ts.w.Frame()
	b = moved(b, 160)
	f.tick(b)
	ts.w.Frame()
	if lastBar(ts) != b {
		t.Fatal("candles didn't take the tick at once")
	}
}

// Bars that come after a gap (the machine slept, or the network dropped) load the chart again instead of
// drawing a jump, at most once in 30 s.
func TestAGapReloadsTheSeries(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	logged := quiet(t)
	T := lastBar(ts).Time
	calls := len(ts.data.calls())
	hour := int64(3600)
	at := func(k int64) time.Time { return time.Unix(T+k*hour, 0) }

	ts.data.setBars(testBars(500, at(5)))
	tick := moved(series.Candle{Time: T + 5*hour, Open: 120, High: 120, Low: 120, Close: 120}, 121)
	f.tick(tick)
	ts.w.Frame()
	first := ts.live.reloaded
	if !first.Equal(ts.w.Now()) {
		t.Fatal("the gap didn't load the chart again")
	}
	if lastBar(ts).Time != T {
		t.Fatal("the bar after the gap was drawn before the reload")
	}
	waitForReload(t, ts)
	// The reload's Candles call runs on its goroutine, which has ended now.
	if got := ts.data.calls(); len(got) != calls+1 || got[calls] != (candleCall{liveSymbol, "1h", defaultBars}) {
		t.Fatalf("asked for %v", got[calls:])
	}
	bars := ts.chart.Data().Bars
	for k := int64(1); k <= 5; k++ {
		if _, ok := slices.BinarySearchFunc(bars, T+k*hour, func(b series.Candle, t int64) int { return int(b.Time - t) }); !ok {
			t.Fatalf("no bar at %v after the reload", at(k))
		}
	}
	if lastBar(ts) != tick {
		t.Fatalf("the last bar is %+v, not the tick that came after the gap %+v", lastBar(ts), tick)
	}
	// The tick's state was taken once, when it came, not again when it went on the reloaded bars.
	if n := len(slices.DeleteFunc(slices.Clone(*logged), func(l string) bool { return !strings.HasSuffix(l, ": Streaming") })); n != 1 {
		t.Fatalf("Streaming was logged %d times: %q", n, *logged)
	}

	// Another gap 5 s later waits: the bar isn't drawn, and the chart is loaded again 30 s after the first.
	ts.data.setBars(testBars(500, at(10)))
	ts.w.Advance(5 * time.Second)
	later := moved(series.Candle{Time: T + 10*hour, Open: 130, High: 130, Low: 130, Close: 130}, 131)
	f.tick(later)
	ts.w.Frame()
	if !ts.live.reloaded.Equal(first) {
		t.Fatal("a second gap 5 s later loaded the chart again")
	}
	if lastBar(ts) != tick {
		t.Fatal("the bar after the second gap was drawn")
	}
	drainWakes(ts)
	ts.w.Advance(25*time.Second - time.Millisecond)
	if !ts.live.reloaded.Equal(first) {
		t.Fatal("the chart was loaded again before 30 s had passed")
	}
	ts.w.Advance(time.Millisecond)
	if !ts.live.reloaded.Equal(first.Add(reloadEvery)) {
		t.Fatalf("30 s after the first reload, the last one started at %v", ts.live.reloaded)
	}
	waitForReload(t, ts)
	if got := len(ts.data.calls()); got != calls+2 {
		t.Fatalf("%d loads", got-calls)
	}
	if lastBar(ts) != later {
		t.Fatalf("the last bar is %+v, want %+v", lastBar(ts), later)
	}
}

// A socket that drops and opens again in a later bar: the feed's poll after the open gives the bar that was
// forming at the drop its close, and the bars missed meanwhile, without loading the chart again.
func TestAReconnectGivesTheBarBeforeLastItsClose(t *testing.T) {
	const hour = int64(3600)
	for _, missed := range []int64{0, 3} { // bars that opened and closed while the socket was down
		ts, f := liveShell(t, "", openBars)
		T := lastBar(ts).Time
		calls := len(ts.data.calls())
		stale := moved(lastBar(ts), 111) // the last tick before the drop
		f.tick(stale)
		ts.w.Frame()

		f.out(live.Update{State: live.Connecting})
		f.out(live.Update{State: live.Streaming})
		// What the feed's poll brings, as its Candles(…, 5) returns it: the last five bars, the last forming.
		var polled []series.Candle
		for k := missed - 3; k <= missed+1; k++ {
			p := 140 + float64(k)
			polled = append(polled, series.Candle{Time: T + k*hour, Open: p, High: p + 2, Low: p - 2, Close: p + 1, Volume: 5})
		}
		f.out(live.Update{Bars: polled, State: live.Streaming, Poll: true})
		next := moved(polled[4], 150.5)
		f.tick(next)
		ts.w.Frame()

		if ts.live.reloads.Pending() != "" || !ts.live.reloaded.IsZero() || len(ts.data.calls()) != calls {
			t.Fatalf("%d bars missed: the chart was loaded again", missed)
		}
		d := ts.chart.Data().Bars
		if got, want := d[len(d)-int(missed)-2:], append(slices.Clone(polled[3-missed:4]), next); !slices.Equal(got, want) {
			t.Fatalf("%d bars missed: the last bars are %+v, want %+v", missed, got, want)
		}
	}
}

// A window that draws no frames, minimized, while a socket ticks: what waits for the next frame is one
// update per bar, not one per tick, and that frame draws the last price.
func TestTicksWithoutFramesKeepOneUpdatePerBar(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	n := len(ts.chart.Data().Bars)
	b := lastBar(ts)
	next := b
	next.Time += 3600
	var last series.Candle
	for i := range 200_000 {
		bar := b
		if i >= 100_000 {
			bar = next
		}
		last = moved(bar, 100+float64(i%97))
		f.tick(last)
		if i == 150_000 { // a poll isn't merged with a tick, nor a tick with it
			f.out(live.Update{Bars: []series.Candle{last}, State: live.Streaming, Poll: true})
		}
	}
	ts.live.mu.Lock()
	queued := len(ts.live.queue)
	ts.live.mu.Unlock()
	if queued != 4 {
		t.Fatalf("%d updates wait after 200,000 ticks on two bars and a poll, want 4", queued)
	}
	if got := wakes(ts); got != 1 {
		t.Fatalf("the ticks asked for %d frames", got)
	}
	ts.w.Frame()
	if got := lastBar(ts); got != last || len(ts.chart.Data().Bars) != n+1 {
		t.Fatalf("the last bar is %+v of %d, want %+v of %d", got, len(ts.chart.Data().Bars), last, n+1)
	}
}

// While the reload that bars found missing keeps failing, the ticks that came after the gap wait in
// missing, one per bar, however many come; the reload that works draws the last.
func TestMissingKeepsOneUpdatePerBar(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	T := lastBar(ts).Time
	ts.data.mu.Lock()
	ts.data.err = errors.New("offline")
	ts.data.mu.Unlock()
	after := series.Candle{Time: T + 5*3600, Open: 120, High: 120, Low: 120, Close: 120}
	var last series.Candle
	for i := range 200_000 {
		last = moved(after, 120+float64(i%97))
		f.tick(last)
		if i%200 == 199 { // a frame every 200 ticks
			ts.w.Frame()
			if i == 199 {
				waitForReload(t, ts) // the first reload fails
			}
		}
	}
	if len(ts.live.missing) != 1 {
		t.Fatalf("missing holds %d updates after 200,000 ticks of one bar", len(ts.live.missing))
	}
	if lastBar(ts).Time != T {
		t.Fatal("a bar after the gap was drawn")
	}
	ts.data.mu.Lock()
	ts.data.err = nil
	ts.data.mu.Unlock()
	ts.data.setBars(testBars(500, time.Unix(T+5*3600, 0)))
	ts.w.Advance(reloadEvery)
	waitForReload(t, ts)
	if lastBar(ts) != last {
		t.Fatalf("the last bar is %+v, want the last tick %+v", lastBar(ts), last)
	}
}

// A poll whose oldest bar is after the chart's last one has missed bars too.
func TestGap(t *testing.T) {
	hour := series.MustParseTf("1h")
	month := series.MustParseTf("1M")
	jan := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC).Unix()
	mar := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC).Unix()
	bar := func(t int64) series.Candle { return series.Candle{Time: t} }
	sock := func(t int64) live.Update { return live.Update{Bars: []series.Candle{bar(t)}, State: live.Streaming} }
	poll := func(ts ...int64) live.Update {
		u := live.Update{State: live.Polling, Poll: true}
		for _, t := range ts {
			u.Bars = append(u.Bars, bar(t))
		}
		return u
	}
	second := series.MustParseTf("1s")
	const T = 1_700_000_000
	brokenFirst := poll(T, T+3600)
	brokenFirst.Bars[0].Close = math.NaN()
	reopened := poll(T-3600, T, T+3600, T+7200, T+10800) // the poll after a socket opens
	reopened.State = live.Streaming
	for _, tc := range []struct {
		name string
		u    live.Update
		tf   series.TF
		want bool
	}{
		{"the same bar", sock(T), hour, false},
		{"the next bar", sock(T + 3600), hour, false},
		{"one bar missing", sock(T + 7200), hour, true},
		{"February after January", sock(time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC).Unix()), month, false},
		{"March after January", live.Update{Bars: []series.Candle{bar(mar)}, State: live.Streaming}, month, true},
		{"a second skipped", sock(T + 2), second, false},
		{"two seconds skipped", sock(T + 3), second, true},
		{"a poll that reaches back", poll(T-7200, T-3600, T, T+3600, T+7200), hour, false},
		{"a poll from the next bar on", poll(T+3600, T+7200), hour, true},
		{"a poll that reaches back with a broken first bar", brokenFirst, hour, false},
		{"the poll after a socket opened, over bars the socket missed", reopened, hour, false},
	} {
		last := int64(T)
		if tc.tf == month {
			last = jan
		}
		kept, _ := cleanBars(slices.Clone(tc.u.Bars))
		if got := gap(tc.u.Poll, tc.u.Bars[0].Time, kept, last, tc.tf); got != tc.want {
			t.Errorf("%s: gap is %v", tc.name, got)
		}
	}
}

func TestBrokenTicksAreDropped(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	was, builds := lastBar(ts), ts.chart.BodyBuilds()
	f.tick(moved(was, math.NaN()))
	ts.w.Frame()
	if lastBar(ts) != was || ts.chart.BodyBuilds() != builds {
		t.Fatalf("a NaN close changed the chart: %+v", lastBar(ts))
	}
	if _, ok := ts.price(liveSymbol); ok {
		t.Error("a NaN close gave the symbol a price")
	}
	// Nor does a broken bar after a gap load the chart again.
	calls := len(ts.data.calls())
	far := moved(was, math.NaN())
	far.Time += 5 * 3600
	f.tick(far)
	ts.w.Frame()
	if got := len(ts.data.calls()); got != calls || len(ts.live.missing) != 0 {
		t.Errorf("a broken bar after a gap: %d loads, %d updates kept", got-calls, len(ts.live.missing))
	}
}

func TestChangingTheSymbolStopsTheFeed(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	patch(t, ts, "panes", `[{"symbol":"BINANCE:ETHUSDT","tf":"1h"}]`)
	ts.w.Frame()
	select {
	case <-f.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the feed wasn't stopped")
	}
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	// The load that ended asked the data sources how they are, and that answer wakes the window on its
	// own goroutine. It is in flight until waitForSources has seen it, and its wake is not the feed's.
	waitForSources(t, ts)
	// What the old feed sends now goes nowhere.
	was := lastBar(ts)
	drainWakes(ts)
	f.tick(moved(was, 300))
	if n := wakes(ts); n != 0 {
		t.Errorf("the stopped feed's tick woke the window %d times", n)
	}
	ts.w.Frame()
	if got := lastBar(ts); got != was {
		t.Errorf("the stopped feed's tick reached the chart: %+v, was %+v", got, was)
	}
	feeds := ts.data.liveFeeds()
	if g := feeds[len(feeds)-1]; g == f || g.symbol != "BINANCE:ETHUSDT" {
		t.Fatalf("the new chart's feed is for %q", g.symbol)
	}
	ts.Close()
	if !feeds[len(feeds)-1].stopped() {
		t.Error("Close didn't stop the feed")
	}
}

func TestPriceOfTheChartsSymbol(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	if _, ok := ts.price(liveSymbol); ok {
		t.Error("a price before the feed brought one")
	}
	calls := 0
	ts.onBars(func() { calls++ })
	f.tick(moved(lastBar(ts), 123.5))
	ts.w.Frame()
	if p, ok := ts.price(liveSymbol); !ok || p != 123.5 {
		t.Errorf("price %v, %v", p, ok)
	}
	if _, ok := ts.price("BINANCE:ETHUSDT"); ok {
		t.Error("another symbol has a price")
	}
	if calls != 1 {
		t.Errorf("onBars was called %d times", calls)
	}
}

// The data sources' dot turns Up when the socket streams, and when a poll brings its first bars.
// The dot is the data sources' answer, asked again at each change of the feed's state. Only the first
// poll after the feed started polling turns a red dot green on its own; an open socket doesn't.
func TestTheDotFollowsTheFeed(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	set := func(st sourceStatus) { ts.header.sources, ts.header.hasSource = st, true }
	level := func() sourceLevel { return ts.header.status().level }
	// change sends u and checks whether it started a check of the sources, then shows its answer.
	change := func(u live.Update, check bool) {
		t.Helper()
		gate := make(chan struct{}) // holds the check, so that it is seen under way
		ts.data.mu.Lock()
		ts.data.sourcesGate = gate
		ts.data.mu.Unlock()
		f.out(u)
		ts.w.Frame()
		if started := ts.header.checks.Pending() != ""; started != check {
			t.Fatalf("%v: a check started: %v, want %v", u.State, started, check)
		}
		close(gate)
		waitForSources(t, ts)
	}
	ts.data.setSources(nil, errors.New("offline"))
	set(sourceStatus{sourcesDown, "down"})
	change(live.Update{State: live.Connecting}, false) // the feed's first state: the load has just asked
	if level() != sourcesDown {
		t.Fatal("Connecting turned the dot Up")
	}
	change(live.Update{State: live.Streaming}, true)
	if level() != sourcesDown {
		t.Fatal("Streaming turned the dot Up")
	}
	change(live.Update{State: live.Streaming, Bars: []series.Candle{moved(lastBar(ts), 150)}}, false)
	change(live.Update{State: live.Polling}, true)
	if level() != sourcesDown {
		t.Fatal("Polling without bars turned the dot Up")
	}
	change(live.Update{State: live.Polling, Poll: true, Bars: []series.Candle{lastBar(ts)}}, false)
	if level() != sourcesOK {
		t.Fatal("the first poll didn't turn the dot Up")
	}
	set(sourceStatus{sourcesDown, "down"})
	change(live.Update{State: live.Polling, Poll: true, Bars: []series.Candle{moved(lastBar(ts), 160)}}, false)
	if level() != sourcesDown {
		t.Fatal("a second poll turned the dot Up")
	}

	// A check's answer is what the dot shows, and Failing stays when a poll brings bars.
	ts.data.setSources(map[string]Source{"binance": {OK: true}, "yahoo": {Error: "timeout"}}, nil)
	change(live.Update{State: live.Connecting}, true)
	if level() != sourcesFailing {
		t.Fatalf("the dot is %v after a check that found a source failing", level())
	}
	change(live.Update{State: live.Polling}, true)
	change(live.Update{State: live.Polling, Poll: true, Bars: []series.Candle{moved(lastBar(ts), 170)}}, false)
	if level() != sourcesFailing {
		t.Fatal("a poll hid failing sources")
	}
}

// A poll of a quiet market brings the bars the chart has: nothing is drawn and nothing is told.
func TestIdenticalPollsDrawNothing(t *testing.T) {
	for _, typ := range []string{"", "renko"} {
		ts, f := liveShell(t, typ, openBars)
		calls := 0
		ts.onBars(func() { calls++ })
		d := ts.chart.Data()
		same := slices.Clone(d.Bars[len(d.Bars)-5:])
		builds := ts.chart.BodyBuilds()
		for range 3 {
			f.out(live.Update{Bars: same, State: live.Polling})
			ts.w.Advance(3 * time.Second)
			ts.w.Frame()
		}
		if ts.chart.BodyBuilds() != builds || calls != 0 {
			t.Errorf("%q: identical polls drew the bars %d times and called onBars %d times", typ, ts.chart.BodyBuilds()-builds, calls)
		}
	}
}

// A feed started while one is running stops that one first.
func TestStartingAFeedStopsTheOldOne(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	ts.startFeed(ts.chart.Data())
	if !f.stopped() {
		t.Fatal("the old feed wasn't stopped")
	}
	if feeds := ts.data.liveFeeds(); len(feeds) < 2 || feeds[len(feeds)-1].stopped() {
		t.Fatal("no new feed runs")
	}
}

// Close during a rebuild of Renko's bricks waits for it: nothing asks for a frame once Close has returned.
func TestCloseDuringARebuild(t *testing.T) {
	ts, f := liveShell(t, "renko", openBars)
	f.tick(moved(lastBar(ts), 180))
	ts.w.Frame()
	ts.w.Advance(time.Second) // the frame that takes the tick starts the rebuild
	ts.Close()
	drainWakes(ts)
	select {
	case <-ts.data.woke:
		t.Fatal("a frame was asked for after Close")
	case <-time.After(100 * time.Millisecond):
	}
	if !f.stopped() {
		t.Fatal("Close didn't stop the feed")
	}
}

// A reload that was started before the time zone changed brings bars shifted for the old zone. They are
// shown in the zone the chart has now.
func TestAReloadTakesTheZoneOfNow(t *testing.T) {
	ist := time.FixedZone("", 5*3600+1800)
	ts := clockShell(t, hourly, ist, closedBars, image.Pt(1280, 800), 1)
	if shift := ts.chart.Data().Shift; shift != 19800 {
		t.Fatalf("the chart's shift is %d, want 19800", shift)
	}
	// The reload's bars, fetched while the chart was in local time.
	l, err := ts.fetch(context.Background(), ts.shown.Symbol, "1h", defaultBars, false)
	if err != nil || l.data.Shift != 19800 {
		t.Fatalf("the fetch: shift %d, %v", l.data.Shift, err)
	}
	ts.setUTC(true)
	ts.w.Frame()
	if shift := ts.chart.Data().Shift; shift != 0 {
		t.Fatalf("in UTC the chart's shift is %d", shift)
	}
	if !ts.applyReload(loader.Result[*loaded]{Val: l}) {
		t.Fatal("the reload wasn't applied")
	}
	ts.w.Frame()
	if shift := ts.chart.Data().Shift; shift != 0 {
		t.Errorf("after the reload the chart's shift is %d, want UTC's 0", shift)
	}
}

// When the local zone's offset changes while the app runs, as at a change to daylight saving time, the
// chart's bars move with the clock, without a load.
func TestTheChartFollowsTheClocksOffset(t *testing.T) {
	quiet(t)
	zone := time.FixedZone("", -5*3600)
	ts := openTestShellWith(t, hourly, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.bars = closedBars
		cfg.Now = func() time.Time { return testStart.In(zone) }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if shift := ts.chart.Data().Shift; shift != -5*3600 {
		t.Fatalf("the chart's shift is %d, want -18000", shift)
	}
	ts.w.Drag(400, 300, 480, 300, 4)
	spacing, offset, loads := ts.chart.Spacing(), ts.chart.RightOffset(), len(ts.data.calls())
	zone = time.FixedZone("", -4*3600)
	ts.w.Frame()
	if got := ts.clockText(t); got != "08:00 UTC-4" {
		t.Errorf("the clock says %q, want 08:00 UTC-4", got)
	}
	if shift := ts.chart.Data().Shift; shift != -4*3600 {
		t.Errorf("the chart's shift is %d, want -14400", shift)
	}
	if n := len(ts.data.calls()); n != loads || ts.chart.Spacing() != spacing || ts.chart.RightOffset() != offset {
		t.Errorf("%d more loads, the view at %v and %v, was %v and %v", n-loads, ts.chart.Spacing(), ts.chart.RightOffset(), spacing, offset)
	}
	// A daily chart has no shift in any zone, and in UTC the offset doesn't count.
	ts.setUTC(true)
	ts.w.Frame()
	zone = time.FixedZone("", 3600)
	ts.w.Frame()
	if shift := ts.chart.Data().Shift; shift != 0 {
		t.Errorf("in UTC the chart's shift is %d", shift)
	}
}
