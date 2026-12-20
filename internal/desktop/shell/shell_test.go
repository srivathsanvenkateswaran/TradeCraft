package shell

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
	"unsafe"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// testStart is kittest's time of a window's first frame: 2026-01-05 12:00 UTC.
var testStart = time.Date(2026, time.January, 5, 12, 0, 0, 0, time.UTC)

// testBars is n hourly bars whose last one opened at last.
func testBars(n int, last time.Time) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		t := last.Add(-time.Duration(n-1-i) * time.Hour).Unix()
		p := 100 + float64(i%20)
		bars[i] = series.Candle{Time: t, Open: p, High: p + 2, Low: p - 2, Close: p + 1, Volume: 10}
	}
	return bars
}

// openBars is 500 bars of which the last is still open at testStart, closedBars 500 that all closed an hour
// before it.
var (
	openBars   = testBars(500, testStart.Add(-30*time.Minute))
	closedBars = testBars(500, testStart.Add(-2*time.Hour))
)

// candleCall is what the shell asked fakeData.Candles for.
type candleCall struct {
	Symbol, Tf string
	Limit      int
}

// fakeData serves its bars for any symbol and records what was asked. Its methods may run on any goroutine.
type fakeData struct {
	mu      sync.Mutex
	bars    []series.Candle
	err     error
	candles []candleCall
	woke    chan struct{} // the shell's Wake
	// blocked, when set, makes Candles wait for its context to end and send why on it, then return bars.
	blocked chan error
	// answerTf, when set, is the timeframe Candles says it returned; "-" is none.
	answerTf string
	// symbolAs, when set, is the symbol Candles says it returned: the id it resolved the asked one to.
	symbolAs string
	// sources and sourcesErr are what Sources returns.
	sources    map[string]Source
	sourcesErr error
	// sourcesGate, when set, makes Sources wait until it is closed or its context ends.
	sourcesGate chan struct{}
	// provider, when set, is where Candles says the bars are from, instead of "Test".
	provider string
	// providerBy, when set, is where Candles says a symbol's bars are from, instead of provider.
	providerBy map[string]string
	// search, when set, is what Search returns; searched is what it was asked for.
	search   func(ctx context.Context, q string) ([]Symbol, error)
	searched []string
	// resolve, when set, is what Resolve returns; resolved is what it was asked for.
	resolve  func(raw string) (string, error)
	resolved []string
	// quotes, when set, is what Quotes returns; asked is what it was asked for, and quoted is sent the
	// symbols of each request when it isn't nil.
	quotes func(syms []string) (map[string]Quote, error)
	asked  [][]string
	quoted chan []string
	// answer, when set, is asked for each request's bars, and whether the symbol's first bar is among
	// them (series.Chart.Reached), instead of bars; it runs on the request's goroutine, without the lock.
	answer func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error)
	// short and limited are what Candles says of older bars (series.Chart.Short and Limited).
	short, limited bool
	// shortIf, when set, says for each request whether it is short too.
	shortIf func(limit int) bool
	// feeds is what Live returned, in order (live_test.go); with noLive it returns nil.
	feeds  []*fakeFeed
	noLive bool
	// defs, when set, is what Indicators returns, else ta.All(); listed counts the calls.
	defs   func() []ta.Def
	listed int
	// compute, when set, is what Compute does, else ta.Compute; computed is what it was asked for.
	compute  func(ctx context.Context, id string, bars []series.Candle, params map[string]any) (*ta.Result, error)
	computed []computeCall
	// tfBars, when set, is what Candles returns for a timeframe it has, instead of bars; gates makes Candles
	// for a timeframe it has wait until the channel is closed or its context ends.
	tfBars map[string][]series.Candle
	// late is what Candles says of how late its bars of a timeframe are (series.Chart.Late).
	late  map[string]int64
	fresh series.Freshness // what Candles says of how current the bars are
	// freshBy, when it has the symbol, is what Candles says of how current that symbol's bars are.
	freshBy map[string]series.Freshness
	gates   map[string]chan struct{}
	// gateEnded, when set, gets why a call that waited at a gate ended by its context.
	gateEnded chan error
	// history is each symbol's bars that CandlesBefore slices; a symbol it hasn't is ErrNoHistory. older,
	// when set, is what CandlesBefore does instead; it runs on the request's goroutine, without the lock.
	// befores is what CandlesBefore was asked for.
	history map[string][]series.Candle
	older   func(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error)
	befores []beforeCall
}

// beforeCall is what the shell asked fakeData.CandlesBefore for.
type beforeCall struct {
	Symbol, Tf string
	End        int64
	Limit      int
}

func (f *fakeData) CandlesBefore(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
	f.mu.Lock()
	f.befores = append(f.befores, beforeCall{symbol, tf, end, limit})
	bars, ok := f.history[symbol]
	older, provider := f.older, f.provider
	f.mu.Unlock()
	if provider == "" {
		provider = "Test"
	}
	if older != nil {
		return older(ctx, symbol, tf, end, limit)
	}
	if !ok {
		return series.Chart{}, ErrNoHistory
	}
	i, _ := slices.BinarySearchFunc(bars, end, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
	n := min(limit, i)
	return series.Chart{Symbol: symbol, Tf: tf, Provider: provider, Candles: slices.Clone(bars[i-n : i]), Reached: n == i}, nil
}

// beforeCalls is what CandlesBefore was asked for so far.
func (f *fakeData) beforeCalls() []beforeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.befores)
}

// computeCall is what the shell asked fakeData.Compute for.
type computeCall struct {
	ID     string
	Bars   []series.Candle
	Params map[string]any
	On     ta.On
}

func (f *fakeData) Indicators(context.Context) ([]ta.Def, error) {
	f.mu.Lock()
	f.listed++
	defs := f.defs
	f.mu.Unlock()
	if defs != nil {
		return defs(), nil
	}
	return ta.All(), nil
}

func (f *fakeData) Compute(ctx context.Context, id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error) {
	f.mu.Lock()
	f.computed = append(f.computed, computeCall{id, bars, params, on})
	compute := f.compute
	f.mu.Unlock()
	if compute != nil {
		return compute(ctx, id, bars, params)
	}
	return ta.ComputeOn(id, bars, params, on)
}

// computes is what Compute was asked for so far.
func (f *fakeData) computes() []computeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.computed)
}

// setSources sets what Sources returns from now on.
func (f *fakeData) setSources(m map[string]Source, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sources, f.sourcesErr = m, err
}

func (f *fakeData) Candles(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	f.mu.Lock()
	f.candles = append(f.candles, candleCall{symbol, tf, limit})
	blocked, err, bars, provider, answer, short, limited := f.blocked, f.err, f.bars, f.provider, f.answer, f.short, f.limited
	if f.shortIf != nil {
		short = short || f.shortIf(limit)
	}
	if provider == "" {
		provider = "Test"
	}
	if f.symbolAs != "" {
		symbol = f.symbolAs
	}
	if b, ok := f.tfBars[tf]; ok {
		bars = b
	}
	gate, late, fresh := f.gates[tf], f.late[tf], f.fresh
	if by, ok := f.freshBy[symbol]; ok {
		fresh = by
	}
	if by, ok := f.providerBy[symbol]; ok {
		provider = by
	}
	switch f.answerTf {
	case "":
	case "-":
		tf = ""
	default:
		tf = f.answerTf
	}
	f.mu.Unlock()
	if blocked != nil {
		<-ctx.Done()
		blocked <- ctx.Err()
	}
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			if f.gateEnded != nil {
				f.gateEnded <- ctx.Err()
			}
			return series.Chart{}, ctx.Err()
		}
	}
	reached := false
	if answer != nil {
		bars, reached, err = answer(ctx, symbol, tf, limit)
	}
	if err != nil {
		return series.Chart{}, err
	}
	return series.Chart{Symbol: symbol, Tf: tf, Provider: provider, Candles: bars, Reached: reached, Late: late, Freshness: fresh, Short: short, Limited: limited}, nil
}

func (f *fakeData) Search(ctx context.Context, q string) ([]Symbol, error) {
	f.mu.Lock()
	f.searched = append(f.searched, q)
	search := f.search
	f.mu.Unlock()
	if search == nil {
		return nil, nil
	}
	return search(ctx, q)
}
func (f *fakeData) Resolve(_ context.Context, raw string) (string, error) {
	f.mu.Lock()
	f.resolved = append(f.resolved, raw)
	resolve := f.resolve
	f.mu.Unlock()
	if resolve == nil {
		return raw, nil
	}
	return resolve(raw)
}
func (f *fakeData) Quotes(_ context.Context, syms []string) (map[string]Quote, error) {
	f.mu.Lock()
	f.asked = append(f.asked, slices.Clone(syms))
	quotes, quoted := f.quotes, f.quoted
	f.mu.Unlock()
	if quoted != nil {
		quoted <- slices.Clone(syms)
	}
	if quotes == nil {
		return nil, nil
	}
	return quotes(syms)
}
func (f *fakeData) Sources(ctx context.Context) (map[string]Source, error) {
	f.mu.Lock()
	gate := f.sourcesGate
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sources, f.sourcesErr
}

// calls is what Candles was asked for so far.
func (f *fakeData) calls() []candleCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.candles)
}

// memPrefs is a PrefsStore in memory.
type memPrefs struct {
	mu    sync.Mutex
	b     []byte
	saves int
	err   error // what Save returns
}

func (m *memPrefs) Load() ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.b), nil
}

func (m *memPrefs) Save(b []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saves++
	if m.err != nil {
		return m.err
	}
	m.b = slices.Clone(b)
	return nil
}

func (m *memPrefs) saved() ([]byte, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.b), m.saves
}

// belowStrip is the height of the strip under the shell that testShell.below is laid out in, in px.
const belowStrip = 40

// testShell is what newTestShell made.
type testShell struct {
	*Shell
	w     *kittest.Window
	data  *fakeData
	store *state.Store
	mem   *memPrefs // the PrefsStore
	// under, when set, is laid out in every frame before the shell, under it: a test's own widgets.
	under func(gtx layout.Context)
	// atop, when set, is laid out in every frame after the shell, over it: a window of the desktop's own that a
	// golden image shows, such as the first run's.
	atop func(gtx layout.Context)
	// below, when set, is laid out in a strip of belowStrip px under the shell, which then has the rest of
	// the window: a test's own widgets, where nothing of the shell is over them.
	below func(gtx layout.Context)
	// seenQuotes is the watchlist's quotes when awaitQuotes last returned.
	seenQuotes unsafe.Pointer
	// layoutTook is how long the shell's Layout took in the last frame (perf_test.go).
	layoutTook time.Duration
	// frameTimes, when not nil, gets layoutTook of every frame (replay_perf_test.go).
	frameTimes *[]time.Duration
}

// chartTexts is the labels of the last frame over the chart: the chart area's message, when there is one.
// The header's are left out.
func (ts *testShell) chartTexts() []kittest.Text {
	var texts []kittest.Text
	for _, x := range ts.w.Texts() {
		if x.Bounds.Overlaps(ts.regions.chart) {
			texts = append(texts, x)
		}
	}
	return texts
}

// newTestShell opens a real state.Store on a temp folder holding stateJSON (none when it is ""), and a shell
// on it with an in-memory PrefsStore and a fakeData that serves openBars, in a 1280 × 800 window at 1×.
func newTestShell(t *testing.T, stateJSON string) (*Shell, *kittest.Window, *fakeData) {
	ts := openTestShell(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1)
	return ts.Shell, ts.w, ts.data
}

func openTestShell(t *testing.T, stateJSON string, prefs *memPrefs, size image.Point, scale float32) *testShell {
	t.Helper()
	return openTestShellWith(t, stateJSON, prefs, size, scale, nil)
}

// openTestShellWith is openTestShell after setup, when it isn't nil, has changed the data and the shell's
// Config: the first load starts in New, so what it is to find has to be there before.
func openTestShellWith(t *testing.T, stateJSON string, prefs *memPrefs, size image.Point, scale float32, setup func(*fakeData, *Config)) *testShell {
	t.Helper()
	dir := t.TempDir()
	if stateJSON != "" {
		if err := os.WriteFile(filepath.Join(dir, state.File), []byte(stateJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return openShellOn(t, store, prefs, size, scale, setup)
}

// openShellOn is openTestShellWith on a store that is open already, as a second window's shell on the same
// state.
func openShellOn(t *testing.T, store *state.Store, prefs *memPrefs, size image.Point, scale float32, setup func(*fakeData, *Config)) *testShell {
	t.Helper()
	data := &fakeData{bars: openBars, woke: make(chan struct{}, 100)}
	ts := &testShell{data: data, store: store, mem: prefs}
	cfg := Config{
		State: store, Data: data, Prefs: prefs, GOOS: "darwin",
		// The fake's bars say nothing true of a symbol's history; history_test.go's shells learn it.
		noHistory: true,
		// The window's time stands still until a test advances it.
		Now: func() time.Time { return testStart },
		Wake: func() {
			select {
			case data.woke <- struct{}{}:
			default:
			}
		},
	}
	if setup != nil {
		setup(data, &cfg)
	}
	ts.Shell = New(cfg)
	t.Cleanup(ts.Close)
	ts.w = kittest.New(t, size, scale, func(gtx layout.Context) {
		if ts.under != nil {
			ts.under(gtx)
		}
		if ts.below != nil {
			top := gtx.Constraints.Max.Y - belowStrip
			at := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
			ts.below(gtx)
			at.Pop()
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, top))
		}
		start := time.Now()
		ts.Layout(gtx)
		ts.layoutTook = time.Since(start)
		if ts.atop != nil {
			ts.atop(gtx)
		}
		if ts.frameTimes != nil {
			*ts.frameTimes = append(*ts.frameTimes, ts.layoutTook)
		}
	})
	return ts
}

// waitForLoad waits until the shell's latest load has woken the window, and lays out the frame that wakes
// it. A wake from an earlier load that was replaced doesn't count. The load is over when nothing is
// pending before the frame: its result is then waiting, and the frame takes it.
func waitForLoad(t *testing.T, s *Shell, w *kittest.Window, f *fakeData) {
	t.Helper()
	for {
		select {
		case <-f.woke:
		case <-time.After(5 * time.Second):
			t.Fatal("the load didn't wake the window")
		}
		done := s.loads.Pending() == ""
		w.Frame()
		if done {
			return
		}
	}
}

// quiet collects what the shell logs during the test, instead of printing it.
func quiet(t *testing.T) *[]string {
	var logged []string
	old := logf
	logf = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
	t.Cleanup(func() { logf = old })
	return &logged
}

func TestShellRegions(t *testing.T) {
	for _, tc := range []struct {
		scale  float32
		size   image.Point
		header image.Rectangle
		chart  image.Rectangle
	}{
		// The chart starts after the drawing column and its gap (drawbar_test.go), and ends where the gap
		// before the side panel starts (side_test.go has the rest of the row).
		// and where the bottom bar starts (bottombar_test.go).
		{1, image.Pt(1280, 800), image.Rect(0, 0, 1280, 38), image.Rect(56, 42, 930, 761)},
		{2, image.Pt(2560, 1600), image.Rect(0, 0, 2560, 76), image.Rect(112, 84, 1860, 1522)},
	} {
		ts := openTestShell(t, "", &memPrefs{}, tc.size, tc.scale)
		if r := ts.regions; r.header != tc.header || r.chart != tc.chart {
			t.Errorf("at %v×: header %v and chart %v, want %v and %v", tc.scale, r.header, r.chart, tc.header, tc.chart)
		}
		if r := ts.regions; r.gap != image.Rect(0, tc.header.Max.Y, tc.size.X, tc.chart.Min.Y) {
			t.Errorf("at %v×: the gap is %v", tc.scale, r.gap)
		}
	}
	// A window lower than the header keeps the chart's rectangle inside it, empty.
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(400, 30), 1)
	if r := ts.regions; !r.chart.Empty() || r.header != image.Rect(0, 0, 400, 30) {
		t.Errorf("in a 400 × 30 window the header is %v and the chart %v", r.header, r.chart)
	}
	// The chart is laid out there all the same, so its Status is current.
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if st := ts.chart.Status(); st != chart.TooSmall {
		t.Errorf("in a 400 × 30 window the chart's status is %v", st)
	}
}

// The chart doesn't read its shortcuts: the shell does (keys.go), and never while a text field has the
// keyboard.
// A top corner of the chart is rounded where the page colour is beside it, and square at the window's
// edge, as tradingview.com's regions are: its toolbar's corner at the window's left edge and its rail's at
// the right edge are square, the chart's corners between the gaps are round.
func TestCornersAtTheWindowsEdgeAreSquare(t *testing.T) {
	for _, tc := range []struct {
		chart       image.Rectangle
		left, right bool
	}{
		{image.Rect(0, 42, 1280, 800), false, false}, // PR 3: the chart is as wide as the window
		{image.Rect(56, 42, 930, 761), true, true},   // tradingview.com's, between the toolbar and the panel
		{image.Rect(0, 42, 930, 761), false, true},   // PR 5: a side panel and no toolbar
	} {
		if left, right := roundedCorners(tc.chart, 1280); left != tc.left || right != tc.right {
			t.Errorf("the chart at %v has round corners left %v, right %v", tc.chart, left, right)
		}
	}
}

func TestTheShellTakesTheChartsShortcuts(t *testing.T) {
	s, w, data := newTestShell(t, "")
	waitForLoad(t, s, w, data)
	if s.chart.Shortcuts {
		t.Fatal("the chart reads its own shortcuts")
	}
}

// clockFrames is how many frames the bottom bar's clock asks for while the window's time goes on by d and
// the chart isn't live: one at each whole minute.
func clockFrames(w *kittest.Window, d time.Duration) int {
	now := w.Now()
	return int(now.Add(d).Truncate(time.Minute).Sub(now.Truncate(time.Minute)) / time.Minute)
}

// isClockTick is whether at is when the clock of a chart that isn't live asks for its next frame: the next
// whole minute.
func isClockTick(w *kittest.Window, at time.Time) bool {
	return at.Equal(w.Now().Truncate(time.Minute).Add(time.Minute))
}

// The shell asks for no frame of its own but the clock's: once the bars are on screen and nothing happens,
// the only frame that is due is at the next second, which the chart's countdown and the clock both ask
// for, and when the last bar has closed the clock's at the next minute.
func TestIdleShellAsksForNoFrames(t *testing.T) {
	for _, tc := range []struct {
		name      string
		bars      []series.Candle
		countdown bool
	}{
		{"open", openBars, true},
		{"closed", closedBars, false},
	} {
		ts := openTestShell(t, "{"+btcEMAAndRSI+"}", &memPrefs{}, image.Pt(1280, 800), 1)
		ts.data.mu.Lock()
		ts.data.bars = tc.bars
		ts.data.mu.Unlock()
		// The load started in New may have had the open bars; this one has the case's, which are hourly.
		ts.load(defaultSymbol, "1h", defaultBars)
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		waitForStudies(t, ts) // the indicators' run asks for frames while it is out
		for i := range 5 {
			ts.w.Frame()
			at, due := ts.w.Wakeup()
			tick := ts.w.Now().Truncate(time.Second).Add(time.Second)
			switch {
			case !due:
				t.Errorf("%s, frame %d: no frame is due, not the clock's either", tc.name, i)
			case !tc.countdown:
				if !isClockTick(ts.w, at) {
					t.Errorf("%s, frame %d: a frame is due at %v, not at the clock's next minute", tc.name, i, at)
				}
			case !at.Equal(tick):
				t.Errorf("%s, frame %d: a frame is due at %v, not at the countdown's tick %v", tc.name, i, at, tick)
			}
		}
		// Idle for ten minutes, the window draws the clock's frames and no others.
		if !tc.countdown {
			frames, clock := ts.w.Frames(), clockFrames(ts.w, 10*time.Minute)
			ts.w.Advance(10 * time.Minute)
			if got := ts.w.Frames() - frames; got != clock {
				t.Errorf("%s: %d frames in ten idle minutes, want the clock's %d", tc.name, got, clock)
			}
		}
	}
}

func TestWindowSizeIsRemembered(t *testing.T) {
	prefs := &memPrefs{}
	ts := openTestShell(t, "", prefs, image.Pt(1280, 800), 1)
	if _, _, ok := ts.WindowSize(); ok {
		t.Fatal("a size before anything was saved")
	}
	ts.SetWindow(image.Pt(1100, 700), "windowed")
	ts.Close()
	ts = openTestShell(t, "", prefs, image.Pt(1280, 800), 1)
	if size, mode, ok := ts.WindowSize(); !ok || size != image.Pt(1100, 700) || mode != "windowed" {
		t.Fatalf("WindowSize is %v %q %v, want 1100×700 windowed", size, mode, ok)
	}

	// Maximized keeps the last windowed size, to come back to.
	ts.SetWindow(image.Pt(1512, 945), "maximized")
	ts.Close()
	ts = openTestShell(t, "", prefs, image.Pt(1280, 800), 1)
	if size, mode, ok := ts.WindowSize(); !ok || size != image.Pt(1100, 700) || mode != "maximized" {
		t.Fatalf("after maximizing WindowSize is %v %q %v, want 1100×700 maximized", size, mode, ok)
	}
}

func TestPinchOverTheChartZooms(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(2560, 1600), 2)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	before := ts.chart.Spacing()
	ts.Pinch(1.25, 600, 40) // in the header
	ts.w.Frame()
	if ts.chart.Spacing() != before {
		t.Fatal("a pinch over the header zoomed the chart")
	}
	select {
	case <-ts.data.woke:
	default:
		t.Error("Pinch didn't wake the window")
	}
	r, offset := ts.regions.chart, ts.chart.RightOffset()
	ts.Pinch(1.25, float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
	if ts.chart.Spacing() <= before {
		t.Fatalf("a pinch over the chart left the spacing at %v (was %v)", ts.chart.Spacing(), before)
	}
	if got := ts.chart.RightOffset(); got != offset {
		t.Errorf("the pinch moved the plot's right edge from %v to %v", offset, got)
	}
}

func TestCloseLeavesTheStateOpen(t *testing.T) {
	ts := openTestShell(t, `{"layout":"1"}`, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.Close()
	ts.store.Update("test", func(st *state.State) { s := "2h"; st.Layout = &s })
	if err := ts.store.Flush(); err != nil {
		t.Fatalf("after Close the store doesn't write: %v", err)
	}
	var got string
	ts.store.View(func(st *state.State) { got = *st.Layout })
	if got != "2h" {
		t.Errorf("layout is %q", got)
	}
}

// Close cancels the load in flight: its result never reaches the chart.
func TestCloseCancelsTheLoad(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	blocked := make(chan error, 1)
	ts.data.mu.Lock()
	ts.data.blocked = blocked
	ts.data.mu.Unlock()
	ts.load(defaultSymbol, "1h", defaultBars) // replaces the first load, whose result is dropped
	for len(ts.data.calls()) < 2 {
		time.Sleep(time.Millisecond)
	}
	ts.Close()
	select {
	case err := <-blocked:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("the load ended with %v, want cancelled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close didn't cancel the load")
	}
	if p := ts.loads.Pending(); p != "" {
		t.Errorf("a load is pending after Close: %q", p)
	}
	time.Sleep(10 * time.Millisecond) // for the load's goroutine to hand in what it got
	ts.w.Frame()
	// The chart shows the asked-for title while it loads, but no bars of the cancelled load.
	if d := ts.chart.Data(); d != nil && d.Tf == "1h" && len(d.Bars) > 0 {
		t.Error("the cancelled load reached the chart")
	}
}

// Under a modal popup a pinch over the chart changes nothing: it comes from the native hook, not through
// the router, which gives nothing under the popup any events.
func TestPinchUnderAModalIsDropped(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(2560, 1600), 2)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	dialog := &kit.Popup{Place: kit.Centered, Modal: true, Content: func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(200), gtx.Dp(100))}
	}}
	ts.host.Open(dialog)
	ts.w.Frame()
	if !ts.host.Modal() {
		t.Fatal("the dialog isn't open")
	}
	before := ts.chart.Spacing()
	r := ts.regions.chart
	ts.Pinch(1.25, float32(r.Min.X+r.Max.X)/2, float32(r.Max.Y-40))
	ts.w.Frame()
	if ts.chart.Spacing() != before {
		t.Errorf("a pinch under the dialog zoomed the chart from %v to %v", before, ts.chart.Spacing())
	}
	// Nor does it wait for the dialog to close.
	ts.host.Close(dialog)
	ts.w.Frame()
	ts.w.Frame()
	if ts.chart.Spacing() != before {
		t.Error("the pinch was applied after the dialog closed")
	}
}

// A pinch over a card that floats on the chart, or over a menu, is the popup's, which does nothing with it.
// Beside them, and where they were once they have closed, it zooms the chart.
func TestPinchOverAPopupIsDropped(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(2560, 1600), 2)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	pinch := func(x, y int) (zoomed bool) {
		t.Helper()
		if !image.Pt(x, y).In(ts.regions.chart) {
			t.Fatalf("(%d, %d) isn't over the chart at %v", x, y, ts.regions.chart)
		}
		before := ts.chart.Spacing()
		ts.Pinch(1.25, float32(x), float32(y))
		ts.w.Frame()
		return ts.chart.Spacing() != before
	}
	ts.openChartSettings()
	ts.w.Frame()
	card := ts.chartSettings.dialog.Rect()
	x, y := (card.Min.X+card.Max.X)/2, (card.Min.Y+card.Max.Y)/2
	if pinch(x, y) {
		t.Error("a pinch over the Settings card zoomed the chart under it")
	}
	if !pinch(x, card.Max.Y+40) {
		t.Error("a pinch under the card's bottom edge left the chart as it was")
	}
	ts.chartSettings.dialog.Close(&ts.host)
	ts.w.Frame()
	if !pinch(x, y) {
		t.Error("a pinch where the card was left the chart as it was")
	}

	ts.toggleMainMenu()
	ts.w.Frame()
	menu := ts.mainMenu.menu.Rect()
	if x, y := (menu.Min.X+menu.Max.X)/2, menu.Max.Y-10; pinch(x, y) {
		t.Error("a pinch over the main menu zoomed the chart under it")
	}
}

// A browser's pinch is a wheel event with Ctrl, and a touch screen's is two fingers. Both come through the
// router, and over a card, a menu or a modal dialog they change nothing in the chart under it.
func TestCtrlWheelAndFingersOverAPopup(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(2560, 1600), 2)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	finger := func(kind pointer.Kind, id pointer.ID, x, y int) {
		ts.w.Send(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: id, Position: f32.Pt(float32(x), float32(y))})
	}
	check := func(where string, x, y int, want bool) {
		t.Helper()
		if !image.Pt(x, y).In(ts.regions.chart) {
			t.Fatalf("%s: (%d, %d) isn't over the chart at %v", where, x, y, ts.regions.chart)
		}
		before := ts.chart.Spacing()
		ts.w.Send(pointer.Event{Kind: pointer.Scroll, Modifiers: key.ModCtrl, Position: f32.Pt(float32(x), float32(y)), Scroll: f32.Pt(0, -60)})
		if got := ts.chart.Spacing() != before; got != want {
			t.Errorf("%s: Ctrl with the wheel zoomed the chart: %v, want %v", where, got, want)
		}
		before = ts.chart.Spacing()
		finger(pointer.Press, 0, x-20, y)
		finger(pointer.Press, 1, x+20, y)
		finger(pointer.Move, 1, x+40, y)
		finger(pointer.Release, 0, x-20, y)
		finger(pointer.Release, 1, x+40, y)
		if got := ts.chart.Spacing() != before; got != want {
			t.Errorf("%s: two fingers zoomed the chart: %v, want %v", where, got, want)
		}
	}
	r := ts.regions.chart
	check("on the chart", (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2, true)

	ts.openChartSettings()
	ts.w.Frame()
	card := ts.chartSettings.dialog.Rect()
	// On the card's head, where nothing takes a press.
	check("on the Settings card", (card.Min.X+card.Max.X)/2, card.Min.Y+40, false)
	check("in the middle of it", (card.Min.X+card.Max.X)/2, (card.Min.Y+card.Max.Y)/2, false)
	ts.chartSettings.dialog.Close(&ts.host)
	ts.w.Frame()

	dialog := &kit.Popup{Place: kit.Centered, Modal: true, Content: func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(200), gtx.Dp(100))}
	}}
	ts.host.Open(dialog)
	ts.w.Frame()
	check("on a modal dialog", 1280, 800, false)
	ts.host.Open(dialog) // the press beside it below would close it
	ts.w.Frame()
	check("beside a modal dialog", r.Min.X+100, r.Max.Y-200, false)
	ts.host.Close(dialog)
	ts.w.Frame()

	ts.toggleMainMenu()
	ts.w.Frame()
	menu := ts.mainMenu.menu.Rect()
	check("on the main menu", (menu.Min.X+menu.Max.X)/2, menu.Max.Y-10, false)
}

// The chart's timeframe is what Data says it returned, or the one asked for when that is empty or isn't one.
func TestTheLoadsTimeframe(t *testing.T) {
	for answer, want := range map[string]string{"-": "4h", "bogus": "4h", "1D": "1D"} {
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
		ts.data.mu.Lock()
		ts.data.answerTf = answer
		ts.data.mu.Unlock()
		ts.load(defaultSymbol, "4h", defaultBars)
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		d := ts.chart.Data()
		if d.Tf != want {
			t.Errorf("answer %q: the chart's tf is %q, want %q", answer, d.Tf, want)
		}
		if intraday := want != "1D"; d.Time.TimeVisible != intraday {
			t.Errorf("answer %q: the time axis shows times: %v", answer, d.Time.TimeVisible)
		}
	}
}

// The error of a load that fails is kept for the chart area to show (Task 22).
func TestAFailedLoadKeepsItsError(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.data.mu.Lock()
	ts.data.err = errors.New("offline")
	ts.data.mu.Unlock()
	ts.load(defaultSymbol, "1h", defaultBars)
	for ts.loadErr == nil {
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Second):
			t.Fatal("the error was lost")
		}
		ts.w.Frame()
	}
}

// The first load asks for the chart the browser opens with.
func TestFirstLoad(t *testing.T) {
	s, w, data := newTestShell(t, "")
	waitForLoad(t, s, w, data)
	if got := data.calls(); len(got) == 0 || got[0] != (candleCall{"BINANCE:BTCUSDT", "1D", 3000}) {
		t.Errorf("asked for %v", got)
	}
	// The chart has its own copy of the bars.
	d := s.chart.Data()
	if len(d.Bars) != len(openBars) || &d.Bars[0] == &openBars[0] {
		t.Error("the chart shares the data's bars")
	}
}
