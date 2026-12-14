package shell

import (
	"context"
	"image"
	"slices"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// fourCharts is a layout of two by two charts, each on its own symbol and interval.
const fourCharts = `{"layout":"4","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:ETHUSDT","tf":"4h"},` +
	`{"symbol":"US:AAPL","tf":"1D"},{"symbol":"FX:EURUSD","tf":"15m"}]}`

// gridShell is a shell on stateJSON whose charts have all loaded.
func gridShell(t *testing.T, stateJSON string) *testShell {
	t.Helper()
	ts := openTestShell(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForAll(t, ts)
	return ts
}

// waitForAll lays out frames until no chart's load is waiting, running or untaken.
func waitForAll(t *testing.T, ts *testShell) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		ts.w.Frame()
		busy := false
		for _, sl := range ts.slots {
			busy = busy || sl.loads.Busy() || ts.queue.waits(sl) || sl.chart.Data() == nil || len(sl.chart.Data().Bars) == 0
		}
		if !busy {
			ts.w.Frame()
			return
		}
		select {
		case <-ts.data.woke:
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("the charts didn't load")
		}
	}
}

// inSlot is the point at x, y of slot i's chart, each a part of its width and height without the axes.
func (ts *testShell) inSlot(i int, x, y float32) (float32, float32) {
	r := ts.slots[i].rect
	return float32(r.Min.X) + x*float32(r.Dx()-80), float32(r.Min.Y) + y*float32(r.Dy()-40)
}

// symbols is each slot's symbol.
func (ts *testShell) symbols() []string {
	var out []string
	for _, sl := range ts.slots {
		out = append(out, sl.shown.Symbol)
	}
	return out
}

func TestFourChartsFourSlots(t *testing.T) {
	ts := gridShell(t, fourCharts)
	if got := ts.symbols(); !slices.Equal(got, []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "US:AAPL", "FX:EURUSD"}) {
		t.Fatalf("the slots show %v", got)
	}
	calls := ts.data.calls()
	for _, want := range []candleCall{{"BINANCE:BTCUSDT", "1h", 3000}, {"BINANCE:ETHUSDT", "4h", 3000}, {"US:AAPL", "1D", 3000}, {"FX:EURUSD", "15m", 3000}} {
		if !slices.Contains(calls, want) {
			t.Errorf("no load of %v in %v", want, calls)
		}
	}
	for i, sl := range ts.slots {
		if d := sl.chart.Data(); d == nil || d.Symbol != sl.shown.Symbol {
			t.Errorf("slot %d's chart has %v", i, d)
		}
	}
}

func TestEachChartHasItsRectangle(t *testing.T) {
	ts := gridShell(t, fourCharts)
	r := ts.regions.chart
	g, _ := layouts.Of("4")
	want := g.Rects(layouts.Rect{X: float64(r.Min.X), Y: float64(r.Min.Y), W: float64(r.Dx()), H: float64(r.Dy())}, chartGap, nil)
	for i, sl := range ts.slots {
		if sl.rect != pixelRect(want[i]) {
			t.Errorf("slot %d at %v, want %v", i, sl.rect, pixelRect(want[i]))
		}
	}
	if a, b := ts.slots[0].rect, ts.slots[1].rect; b.Min.X-a.Max.X != chartGap || ts.slots[2].rect.Min.Y-a.Max.Y != chartGap {
		t.Errorf("the gaps aren't %d: %v %v %v", chartGap, a, b, ts.slots[2].rect)
	}
}

// A press in a chart that isn't active makes it active, in one update, and the header shows its symbol.
func TestAPressActivates(t *testing.T) {
	ts := gridShell(t, fourCharts)
	n := ts.changes(t)
	ts.w.Click(ts.inSlot(3, 0.5, 0.5))
	ts.w.Frame()
	if ts.active != 3 || ts.cur() != ts.slots[3] || *n != 1 {
		t.Fatalf("active %d after a click on the fourth chart, %d updates", ts.active, *n)
	}
	if ts.openLayoutNow().Active != 3 {
		t.Errorf("the layout's active is %d", ts.openLayoutNow().Active)
	}
	if _, ok := ts.w.FindButton("EURUSD"); !ok {
		t.Error("the header doesn't show EURUSD")
	}
	// A press in the active one writes nothing.
	ts.w.Click(ts.inSlot(3, 0.4, 0.5))
	ts.w.Frame()
	if *n != 1 {
		t.Errorf("%d updates after a press in the active chart", *n)
	}
}

// The header's interval acts on the active chart's pane alone.
func TestTheHeaderActsOnTheActiveChart(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.activate(ts.slots[2])
	ts.pickTf("1W")
	o := ts.openLayoutNow()
	tfs := []string{}
	for _, p := range o.Panes {
		tfs = append(tfs, *p.TF)
	}
	if !slices.Equal(tfs, []string{"1h", "4h", "1W", "15m"}) {
		t.Errorf("the panes' intervals are %v", tfs)
	}
}

// gate is a fakeData answer that holds every load until it is released, and counts those in flight.
type gate struct {
	mu       sync.Mutex
	running  int
	most     int
	started  []string
	release  chan struct{}
	answered int
}

func newGate() *gate { return &gate{release: make(chan struct{})} }

func (g *gate) answer(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
	g.mu.Lock()
	g.running++
	g.most = max(g.most, g.running)
	g.started = append(g.started, symbol)
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.running--
		g.answered++
		g.mu.Unlock()
	}()
	select {
	case <-g.release:
		return openBars, false, nil
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
}

func (g *gate) state() (running, most int, started []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.running, g.most, slices.Clone(g.started)
}

// sixteen is a layout of four by four charts, each on its own symbol, the tenth active.
func sixteen() string {
	js := `{"layout":"16","active":9,"panes":[`
	for i := range 16 {
		if i > 0 {
			js += ","
		}
		js += `{"symbol":"X:S` + string(rune('A'+i)) + `"}`
	}
	return js + "]}"
}

// waitFor lays out frames until cond holds.
func waitFor(t *testing.T, ts *testShell, what string, cond func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !cond() {
		ts.w.Frame()
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Millisecond):
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func TestAtMostFourLoadsAtOnce(t *testing.T) {
	g := newGate()
	ts := openTestShellWith(t, sixteen(), &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) { f.answer = g.answer })
	waitFor(t, ts, "four loads", func() bool { r, _, _ := g.state(); return r == maxLoads })
	ts.w.Frame()
	time.Sleep(20 * time.Millisecond)
	running, most, started := g.state()
	if len(ts.slots) != 16 || running != 4 || most != 4 || len(started) != 4 {
		t.Fatalf("%d slots, %d running, most %d, started %v", len(ts.slots), running, most, started)
	}
	if !slices.Contains(started, "X:SJ") {
		t.Errorf("the active chart's load isn't among the first four: %v", started)
	}
	for i, sl := range ts.slots {
		if !sl.loading && !ts.queue.waits(sl) && sl.loads.Pending() == "" {
			t.Errorf("slot %d is neither loading nor waiting", i)
		}
	}
	close(g.release)
	waitForAll(t, ts)
	_, most, started = g.state()
	if most > maxLoads || len(started) != 16 {
		t.Errorf("most %d at once, %d loads", most, len(started))
	}
}

// The grid shrinks from 16 to 1 while 12 loads wait and 4 run: they are dropped, and none lands on the chart
// that is left.
func TestALoadForARemovedChartIsDropped(t *testing.T) {
	g := newGate()
	ts := openTestShellWith(t, sixteen(), &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) { f.answer = g.answer })
	waitFor(t, ts, "four loads", func() bool { r, _, _ := g.state(); return r == maxLoads })
	first := ts.slots[0]
	ts.setGrid("s")
	if len(ts.slots) != 1 || ts.slots[0] != first || ts.active != 0 {
		t.Fatalf("%d slots, active %d", len(ts.slots), ts.active)
	}
	close(g.release)
	waitForAll(t, ts)
	time.Sleep(20 * time.Millisecond)
	ts.w.Frame()
	if d := first.chart.Data(); d == nil || d.Symbol != "X:SA" {
		t.Errorf("the chart that is left shows %v", d)
	}
	_, _, started := g.state()
	if len(started) > 4+1 { // the four that ran, and the first chart's own if it hadn't started
		t.Errorf("loads of gone charts started: %v", started)
	}
}

// The feeds of the charts the grid no longer has stop.
func TestShrinkingStopsTheGoneFeeds(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.data.mu.Lock()
	feeds := slices.Clone(ts.data.feeds)
	ts.data.mu.Unlock()
	if len(feeds) != 4 {
		t.Fatalf("%d feeds", len(feeds))
	}
	ts.setGrid("2h")
	for _, f := range feeds {
		gone := f.symbol != "BINANCE:BTCUSDT" && f.symbol != "BINANCE:ETHUSDT"
		if f.stopped() != gone {
			t.Errorf("%s's feed stopped %v", f.symbol, f.stopped())
		}
	}
}

// The fifth of eight is active and the grid becomes four: the fourth is, the last that is left.
func TestShrinkingTheGridKeepsTheActiveChart(t *testing.T) {
	js := `{"layout":"8","active":4,"panes":[{"symbol":"X:A"},{"symbol":"X:B"},{"symbol":"X:C"},{"symbol":"X:D"},` +
		`{"symbol":"X:E"},{"symbol":"X:F"},{"symbol":"X:G"},{"symbol":"X:H"}]}`
	ts := gridShell(t, js)
	if ts.active != 4 {
		t.Fatalf("active %d", ts.active)
	}
	ts.setGrid("4")
	ts.w.Frame()
	if ts.active != 3 || ts.cur().shown.Symbol != "X:D" || ts.openLayoutNow().Active != 3 {
		t.Errorf("active %d on %s, the layout's %d", ts.active, ts.cur().shown.Symbol, ts.openLayoutNow().Active)
	}
	if _, ok := ts.w.FindButton("D"); !ok {
		t.Error("the header doesn't show the fourth chart's symbol")
	}
}

// Growing the grid writes the new panes: the active chart's symbol and interval and the first's indicators.
func TestAGrowingGridWritesTheNewPanes(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","active":1,"panes":[{"symbol":"X:A","tf":"1h","type":"line","indicators":[{"uid":"r","id":"rsi"}]},{"symbol":"X:B","tf":"4h"}]}`)
	ts.setGrid("4")
	waitForAll(t, ts)
	o := ts.openLayoutNow()
	if len(o.Panes) != 4 || len(ts.slots) != 4 {
		t.Fatalf("%d panes, %d slots", len(o.Panes), len(ts.slots))
	}
	for _, p := range o.Panes[2:] {
		if *p.Symbol != "X:B" || *p.TF != "4h" || len(p.Indicators) != 1 || p.Type != nil {
			t.Errorf("a new pane is %v %v with %v, type %v", *p.Symbol, *p.TF, ids(p.Indicators), p.Type)
		}
	}
	if got := ts.symbols(); !slices.Equal(got, []string{"X:A", "X:B", "X:B", "X:B"}) {
		t.Errorf("the slots show %v", got)
	}
}

// The panes beyond a smaller grid stay in the layout, and come back with a larger one.
func TestPanesBeyondTheGridStayInTheFile(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setGrid("2h")
	if o := ts.openLayoutNow(); len(o.Panes) != 4 || len(ts.slots) != 2 {
		t.Fatalf("%d panes, %d slots", len(o.Panes), len(ts.slots))
	}
	ts.setGrid("4")
	waitForAll(t, ts)
	if got := ts.symbols(); !slices.Equal(got, []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "US:AAPL", "FX:EURUSD"}) {
		t.Errorf("the slots show %v", got)
	}
}

// The interval box opened on one chart goes on writing to it after another has become active.
func TestTheDialogKeepsItsChart(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.w.Type("5")
	ts.w.Press("5", 0)
	ts.w.Frame()
	if !ts.host.IsOpen(&ts.box.popup) {
		t.Fatal("the interval box isn't open")
	}
	ts.activate(ts.slots[1])
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	o := ts.openLayoutNow()
	if *o.Panes[0].TF != "5m" || *o.Panes[1].TF != "4h" {
		t.Errorf("the panes' intervals are %s and %s", *o.Panes[0].TF, *o.Panes[1].TF)
	}
}

// A Trendline placed on one chart of BTCUSDT is on the other chart of BTCUSDT in the same frame.
func TestADrawingOnOneChartShowsOnAnotherOfTheSameSymbol(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:BTCUSDT","tf":"4h"}]}`)
	ts.w.Press("T", key.ModAlt)
	ts.w.Click(ts.inSlot(0, 0.3, 0.6))
	ts.w.Click(ts.inSlot(0, 0.6, 0.3))
	ts.w.Frame()
	ds := ts.savedDrawings("BINANCE:BTCUSDT")
	if len(ds) != 1 {
		t.Fatalf("%d drawings", len(ds))
	}
	id := *ds[0].ID
	if !slices.ContainsFunc(ts.slots[1].shown.Drawings, func(d state.Drawing) bool { return *d.ID == id }) {
		t.Error("the second chart doesn't have the drawing")
	}
	ts.w.Frame()
	if _, ok := ts.slots[1].chart.DrawingBox(id); !ok {
		t.Error("the second chart doesn't draw it")
	}
}

// A drawing tool armed in the column works in whichever chart is pressed.
func TestAnArmedToolWorksInAnotherChart(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.w.Press("T", key.ModAlt)
	ts.w.Click(ts.inSlot(1, 0.3, 0.6))
	ts.w.Click(ts.inSlot(1, 0.6, 0.3))
	ts.w.Frame()
	if ts.active != 1 || len(ts.savedDrawings("BINANCE:ETHUSDT")) != 1 || len(ts.savedDrawings("BINANCE:BTCUSDT")) != 0 {
		t.Errorf("active %d; ETHUSDT has %d drawings, BTCUSDT %d", ts.active, len(ts.savedDrawings("BINANCE:ETHUSDT")), len(ts.savedDrawings("BINANCE:BTCUSDT")))
	}
}

// One stack for the window: undo takes back the second chart's zoom, then the first's.
func TestOneUndoStackForTheWindow(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:ETHUSDT","tf":"1h"}]}`)
	ts.viewEditOn(0)
	ts.viewEditOn(1)
	if ts.undos.Len() != 2 {
		t.Fatalf("%d entries", ts.undos.Len())
	}
	ts.undo()
	ts.w.Frame()
	if ts.slots[1].chart.Inverted() || !ts.slots[0].chart.Inverted() {
		t.Errorf("after one undo: inverted %v %v", ts.slots[0].chart.Inverted(), ts.slots[1].chart.Inverted())
	}
	ts.undo()
	ts.w.Frame()
	if ts.slots[0].chart.Inverted() || ts.slots[1].chart.Inverted() {
		t.Errorf("after two: inverted %v %v", ts.slots[0].chart.Inverted(), ts.slots[1].chart.Inverted())
	}
}

// viewEditOn inverts slot i's scale as ⌥I does, an undo entry of that chart.
func (ts *testShell) viewEditOn(i int) {
	ts.within(ts.slots[i], func() { ts.run(cmdInvert) })
	ts.w.Frame()
}

// Two charts of one symbol: undo of the second's invert, with the first active, turns the second back.
func TestUndoOfAScaleChangeActsOnItsChart(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT"},{"symbol":"BINANCE:BTCUSDT"}]}`)
	ts.activate(ts.slots[1])
	ts.w.Press("I", key.ModAlt)
	ts.w.Frame()
	if !ts.slots[1].chart.Inverted() || ts.slots[0].chart.Inverted() {
		t.Fatal("⌥I didn't invert the second chart alone")
	}
	ts.activate(ts.slots[0])
	ts.undo()
	ts.w.Frame()
	if ts.slots[1].chart.Inverted() || ts.slots[0].chart.Inverted() {
		t.Errorf("after ⌘Z inverted %v %v", ts.slots[0].chart.Inverted(), ts.slots[1].chart.Inverted())
	}
	o := ts.openLayoutNow()
	if o.Panes[1].Inverted != nil && *o.Panes[1].Inverted {
		t.Error("the second pane is still inverted in the file")
	}
}

// dragPaneLine drags the line between slot i's price pane and the pane under it up by 60 px.
func (ts *testShell) dragPaneLine(t *testing.T, i int) {
	t.Helper()
	r := ts.slots[i].rect
	x := float32(r.Min.X + 100)
	var line float32
	for y := r.Min.Y + 60; y < r.Max.Y; y++ {
		ts.w.Move(x, float32(y))
		if ts.w.Cursor().String() == "RowResize" {
			line = float32(y)
			break
		}
	}
	if line == 0 {
		t.Fatalf("no line between slot %d's panes", i)
	}
	ts.w.Drag(x, line, x, line-60, 4)
	ts.w.Frame()
}

const twoRSIs = `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","indicators":[{"uid":"r1","id":"rsi","params":{}}]},` +
	`{"symbol":"BINANCE:BTCUSDT","indicators":[{"uid":"r2","id":"rsi","params":{}}]}]}`

// Each chart keeps its own pane heights, through a symbol change of the other; undo of a drag acts on its chart.
func TestEachChartKeepsItsPaneHeights(t *testing.T) {
	ts := gridShell(t, twoRSIs)
	waitFor(t, ts, "the studies", func() bool {
		return len(ts.slots[0].chart.PaneWeights()) == 2 && len(ts.slots[1].chart.PaneWeights()) == 2
	})
	first := ts.slots[0].chart.PaneWeights()
	ts.dragPaneLine(t, 1)
	second := ts.slots[1].chart.PaneWeights()
	if slices.Equal(second, first) || !slices.Equal(ts.slots[0].chart.PaneWeights(), first) {
		t.Fatalf("after a drag in the second: %v and %v", ts.slots[0].chart.PaneWeights(), second)
	}
	ts.within(ts.slots[0], func() { ts.setSymbol("BINANCE:ETHUSDT") })
	waitForAll(t, ts)
	if !slices.Equal(ts.slots[1].chart.PaneWeights(), second) {
		t.Errorf("the second's heights went with the first's symbol: %v", ts.slots[1].chart.PaneWeights())
	}
}

// ⌘Z of a pane height dragged on the second chart, with the first active, puts the second's back.
func TestUndoOfAPaneHeightActsOnItsChart(t *testing.T) {
	ts := gridShell(t, twoRSIs)
	waitFor(t, ts, "the studies", func() bool {
		return len(ts.slots[0].chart.PaneWeights()) == 2 && len(ts.slots[1].chart.PaneWeights()) == 2
	})
	first, before := ts.slots[0].chart.PaneWeights(), ts.slots[1].chart.PaneWeights()
	ts.dragPaneLine(t, 1)
	ts.activate(ts.slots[0])
	ts.undo()
	ts.w.Frame()
	if !slices.Equal(ts.slots[1].chart.PaneWeights(), before) || !slices.Equal(ts.slots[0].chart.PaneWeights(), first) {
		t.Errorf("after ⌘Z: %v and %v, want %v and %v", ts.slots[0].chart.PaneWeights(), ts.slots[1].chart.PaneWeights(), first, before)
	}
}

// Zoom in on the second chart, activate the first, ⌘Z: the second's view is back, the first's as it was.
func TestUndoOfAZoomActsOnItsChart(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT"},{"symbol":"BINANCE:BTCUSDT"}]}`)
	ts.activate(ts.slots[1])
	ts.w.Frame()
	ts.w.Frame()
	first, before := ts.slots[0].chart.View(), ts.slots[1].chart.View()
	ts.useTool("tool:zoomin")
	ts.w.Click(ts.inSlot(1, 0.3, 0.6))
	ts.w.Click(ts.inSlot(1, 0.6, 0.3))
	ts.settle()
	if ts.slots[1].chart.View() == before {
		t.Fatal("the zoom didn't change the second chart's view")
	}
	ts.activate(ts.slots[0])
	ts.undo()
	ts.settle()
	if got := ts.slots[1].chart.View(); got.To != before.To || ts.slots[1].chart.Spacing() == 0 {
		t.Errorf("the second chart's view is %+v, want %+v", got, before)
	}
	if got := ts.slots[0].chart.View(); got.To != first.To {
		t.Errorf("the first chart's view moved: %+v", got)
	}
}

// A view or scale entry whose chart is gone is dropped, and the one before it is undone.
func TestAViewEntryOfAGoneSlotIsDropped(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT"},{"symbol":"BINANCE:ETHUSDT"}]}`)
	ts.viewEditOn(0)
	gone := ts.slots[1]
	ts.pushUndo(undoEntry{Label: "zoom", Slot: gone.id, View: &viewChange{Before: gone.chart.View(), After: gone.chart.View(), Zooms: 1}})
	ts.setGrid("s")
	ts.undo()
	ts.w.Frame()
	if ts.slots[0].chart.Inverted() || ts.undos.Len() != 0 {
		t.Errorf("the first chart is inverted %v, %d entries left", ts.slots[0].chart.Inverted(), ts.undos.Len())
	}
}

func TestAScaleEntryOfAGoneSlotIsDropped(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT"},{"symbol":"BINANCE:ETHUSDT"}]}`)
	ts.viewEditOn(0)
	ts.viewEditOn(1)
	ts.setGrid("s")
	ts.undo()
	ts.w.Frame()
	if ts.slots[0].chart.Inverted() || ts.undos.Len() != 0 {
		t.Errorf("the first chart is inverted %v, %d entries left", ts.slots[0].chart.Inverted(), ts.undos.Len())
	}
}

// A load's result for another slot than the one whose loader has it is dropped.
func TestAResultIsMatchedBySlotID(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT"},{"symbol":"BINANCE:ETHUSDT"}]}`)
	sl := ts.slots[1]
	was := sl.chart.Data()
	sl.loads.Start("odd", func(context.Context) (*loaded, error) {
		return &loaded{slot: 9999, asked: "X:ODD", data: &chart.Data{Symbol: "X:ODD", Tf: "1h", Bars: openBars}}, nil
	})
	waitFor(t, ts, "the odd result", func() bool { return sl.loads.Pending() == "" })
	ts.w.Frame()
	if sl.chart.Data() != was {
		t.Errorf("the second chart took a result for slot 9999: %v", sl.chart.Data().Symbol)
	}
}

// The frame shows on the active chart only while there are several.
func TestTheActiveFrameOnlyWithMoreThanOneChart(t *testing.T) {
	ts := gridShell(t, fourCharts)
	if r, ok := ts.frameRect(); !ok || r != ts.slots[0].rect {
		t.Errorf("with four charts the frame is %v %v", r, ok)
	}
	ts.setGrid("s")
	ts.w.Frame()
	if _, ok := ts.frameRect(); ok {
		t.Error("one chart has a frame")
	}
}

// An id this build doesn't know with a count shows that many charts, and writes nothing.
func TestAnOddGridShowsItsCount(t *testing.T) {
	ts := openTestShell(t, `{"layout":"5x","panes":[{},{},{},{},{}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	n := ts.changes(t)
	waitForAll(t, ts)
	if len(ts.slots) != 5 || *n != 0 {
		t.Errorf("%d slots, %d updates", len(ts.slots), *n)
	}
}
