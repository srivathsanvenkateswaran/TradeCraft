package shell

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/series"
)

// columnGap is the middle of the gap between slots i and j side by side, at a height of the first.
func (ts *testShell) columnGap(i, j int) (float32, float32) {
	a, b := ts.slots[i].rect, ts.slots[j].rect
	return float32(a.Max.X+b.Min.X) / 2, float32(a.Min.Y + a.Dy()/2)
}

// rowGap is the middle of the gap between slots i and j one above the other.
func (ts *testShell) rowGap(i, j int) (float32, float32) {
	a, b := ts.slots[i].rect, ts.slots[j].rect
	return float32(a.Min.X + a.Dx()/2), float32(a.Max.Y+b.Min.Y) / 2
}

// dragWith drags from x0, y0 to x1, y1 with the keys mods held.
func (ts *testShell) dragWith(x0, y0, x1, y1 float32, mods key.Modifiers) {
	ts.w.Move(x0, y0)
	press := ts.w.PointerEvent(pointer.Press, x0, y0, pointer.ButtonPrimary)
	press.Modifiers = mods
	ts.w.Send(press)
	for i := 1; i <= 4; i++ {
		p := float32(i) / 4
		e := ts.w.PointerEvent(pointer.Move, x0+(x1-x0)*p, y0+(y1-y0)*p, pointer.ButtonPrimary)
		e.Modifiers = mods
		ts.w.Send(e)
	}
	release := ts.w.PointerEvent(pointer.Release, x1, y1, 0)
	release.Modifiers = mods
	ts.w.Send(release)
	ts.w.Frame()
}

func TestTheSplitterCursor(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.w.Move(ts.columnGap(0, 1))
	ts.w.Frame()
	if c := ts.w.Cursor(); c != pointer.CursorColResize {
		t.Errorf("between columns the cursor is %v", c)
	}
	ts.w.Move(ts.rowGap(0, 2))
	ts.w.Frame()
	if c := ts.w.Cursor(); c != pointer.CursorRowResize {
		t.Errorf("between rows the cursor is %v", c)
	}
}

// A drag moves the boundary while it goes and writes the splits once, at the release.
func TestDraggingASplitterWritesOnceOnRelease(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{},{}]}`)
	n := ts.changes(t)
	before := ts.slots[0].rect
	x, y := ts.columnGap(0, 1)
	ts.w.Move(x, y)
	ts.w.Pointer(pointer.Press, x, y, pointer.ButtonPrimary)
	ts.w.Pointer(pointer.Move, x-100, y, pointer.ButtonPrimary)
	ts.w.Frame()
	if *n != 0 || ts.slots[0].rect.Dx() != before.Dx()-100 {
		t.Fatalf("while dragging: %d updates, the first chart %v (was %v)", *n, ts.slots[0].rect, before)
	}
	ts.w.Pointer(pointer.Release, x-100, y, 0)
	ts.w.Frame()
	if *n != 1 || len(ts.openLayoutNow().Splits) != 2 {
		t.Errorf("after the release: %d updates, splits %v", *n, ts.openLayoutNow().Splits)
	}
	if ts.slots[0].rect.Dx() != before.Dx()-100 {
		t.Errorf("after the release the first chart is %v", ts.slots[0].rect)
	}
}

// No chart gets narrower than 120 dp.
func TestASplitterStopsAtTheMinimum(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{},{}]}`)
	x, y := ts.columnGap(0, 1)
	ts.w.Drag(x, y, 0, y, 4)
	ts.w.Frame()
	if w := ts.slots[0].rect.Dx(); w != minChartW {
		t.Errorf("the first chart is %d wide", w)
	}
}

// A layout's splits lay the grid out: the browser's 3 is 3s with its columns 2 : 1.
func TestSplitsAreRead(t *testing.T) {
	ts := gridShell(t, `{"layout":"3","panes":[{},{},{}]}`)
	a, b := ts.slots[0].rect.Dx(), ts.slots[1].rect.Dx()
	if math.Abs(float64(a)/float64(b)-2) > 0.05 {
		t.Errorf("the columns are %d and %d wide", a, b)
	}
}

// ⌥↵ fills the grid's place with the active chart; again brings the grid back.
func TestMaximizeFillsTheGrid(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.activate(ts.slots[2])
	ts.w.Press(key.NameReturn, key.ModAlt)
	ts.w.Frame()
	if ts.maximized != ts.slots[2] || ts.slots[2].rect != ts.regions.chart {
		t.Fatalf("maximized %v at %v, the region %v", ts.maximized != nil, ts.slots[2].rect, ts.regions.chart)
	}
	if !ts.slots[0].rect.Empty() {
		t.Errorf("a hidden chart has %v", ts.slots[0].rect)
	}
	if _, ok := ts.frameRect(); ok {
		t.Error("a maximized chart has the frame")
	}
}

func TestOptionClickMaximizes(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ox, oy := ts.inSlot(1, 0.5, 0.5)
	ts.w.ClickWith(ox, oy, key.ModAlt)
	ts.w.Frame()
	if ts.maximized != ts.slots[1] || ts.active != 1 {
		t.Fatalf("⌥-click: maximized %v, active %d", ts.maximized != nil, ts.active)
	}
	ox, oy = ts.inSlot(1, 0.5, 0.5)
	ts.w.ClickWith(ox, oy, key.ModAlt)
	ts.w.Frame()
	if ts.maximized != nil {
		t.Error("a second ⌥-click didn't bring the grid back")
	}
}

func TestMaximizeAgainRestores(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.w.Press(key.NameReturn, key.ModAlt)
	ts.w.Press(key.NameReturn, key.ModAlt)
	ts.w.Frame()
	if ts.maximized != nil || ts.slots[1].rect.Empty() {
		t.Errorf("⌥↵ twice: maximized %v", ts.maximized != nil)
	}
	ts.w.Press(key.NameReturn, key.ModAlt)
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.maximized != nil {
		t.Error("Esc didn't bring the grid back")
	}
}

func TestTabMovesToTheNextChart(t *testing.T) {
	ts := gridShell(t, fourCharts)
	for _, want := range []int{1, 2, 3, 0} {
		ts.w.Press(key.NameTab, 0)
		ts.w.Frame()
		if ts.active != want {
			t.Fatalf("Tab: active %d, want %d", ts.active, want)
		}
	}
}

func TestShiftTabToThePrevious(t *testing.T) {
	ts := gridShell(t, fourCharts)
	for _, want := range []int{3, 2} {
		ts.w.Press(key.NameTab, key.ModShift)
		ts.w.Frame()
		if ts.active != want {
			t.Fatalf("⇧Tab: active %d, want %d", ts.active, want)
		}
	}
}

// Tab in a field is the field's: the active chart stays.
func TestTabInAFieldStaysTheFields(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.header.onSymbol()
	ts.w.Frame()
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if ts.active != 0 {
		t.Errorf("Tab in symbol search made chart %d active", ts.active)
	}
}

// A double click on a splitter takes the splits away in one update: the grid is equal again.
func TestDoubleClickOnASplitterResetsTheGrid(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{},{}]}`)
	x, y := ts.columnGap(0, 1)
	ts.w.Drag(x, y, x-150, y, 4)
	ts.w.Frame()
	if ts.openLayoutNow().Splits == nil {
		t.Fatal("the drag wrote no splits")
	}
	n := ts.changes(t)
	x, y = ts.columnGap(0, 1)
	ts.w.Click(x, y)
	ts.w.Click(x, y)
	ts.w.Frame()
	if *n != 1 || ts.openLayoutNow().Splits != nil {
		t.Errorf("%d updates, splits %v", *n, ts.openLayoutNow().Splits)
	}
	if d := ts.slots[0].rect.Dx() - ts.slots[1].rect.Dx(); d < -1 || d > 1 {
		t.Errorf("the columns are %v and %v", ts.slots[0].rect, ts.slots[1].rect)
	}
}

// ⇧ + drag moves every splitter in line: in two by two, both rows' column splitters.
func TestShiftDragMovesTheSplittersInLine(t *testing.T) {
	ts := gridShell(t, fourCharts)
	x, y := ts.columnGap(0, 1)
	ts.dragWith(x, y, x-100, y, key.ModShift)
	if a, c := ts.slots[0].rect, ts.slots[2].rect; a.Max.X != c.Max.X || c.Dx() >= ts.slots[3].rect.Dx() {
		t.Errorf("the top left chart is %v, the bottom left %v", a, c)
	}
	// Without ⇧ the bottom row stays.
	x, y = ts.columnGap(0, 1)
	ts.w.Drag(x, y, x+40, y, 4)
	ts.w.Frame()
	if ts.slots[0].rect.Max.X == ts.slots[2].rect.Max.X {
		t.Error("a drag without ⇧ moved the bottom row too")
	}
}

// The others keep their view while a chart is maximized.
func TestTheOthersKeepTheirViewWhileHidden(t *testing.T) {
	ts := gridShell(t, fourCharts)
	c := ts.slots[1].chart
	spacing, offset := c.Spacing(), c.RightOffset()
	ts.toggleMaximize(ts.slots[0])
	ts.w.Frame()
	ts.w.Frame()
	ts.toggleMaximize(ts.slots[0])
	ts.w.Frame()
	if c.Spacing() != spacing || c.RightOffset() != offset {
		t.Errorf("after the restore: spacing %v, offset %v; before %v, %v", c.Spacing(), c.RightOffset(), spacing, offset)
	}
}

// Maximize isn't written: the active chart maximized writes nothing.
func TestMaximizeIsntWritten(t *testing.T) {
	ts := gridShell(t, fourCharts)
	n := ts.changes(t)
	ts.w.Press(key.NameReturn, key.ModAlt)
	ts.w.Frame()
	ts.w.Press(key.NameReturn, key.ModAlt)
	ts.w.Frame()
	if *n != 0 {
		t.Errorf("%d updates", *n)
	}
}

// A live update on a hidden chart asks for no frame; it is shown once the grid is back.
func TestHiddenChartsAskForNoFrames(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.toggleMaximize(ts.slots[0])
	ts.w.Frame()
	var feed *fakeFeed
	for _, f := range ts.data.liveFeeds() {
		if f.symbol == "BINANCE:ETHUSDT" && !f.stopped() {
			feed = f
		}
	}
	if feed == nil {
		t.Fatal("no feed for the second chart")
	}
	// The wakes of what the frames before started (a run of the indicators, the sources' check) come first:
	// the window is quiet once none has come for a while, which in a page takes longer.
	for quiet := false; !quiet; {
		select {
		case <-ts.data.woke:
			ts.w.Frame()
		case <-time.After(300 * time.Millisecond):
			quiet = true
		}
	}
	last := openBars[len(openBars)-1]
	feed.tick(series.Candle{Time: last.Time, Open: last.Open, High: last.High + 5, Low: last.Low, Close: last.Close + 5})
	select {
	case <-ts.data.woke:
		t.Error("the hidden chart's update asked for a frame")
	case <-time.After(50 * time.Millisecond):
	}
	ts.toggleMaximize(ts.slots[0])
	select {
	case <-ts.data.woke:
	case <-time.After(time.Second):
		t.Error("bringing the grid back asked for no frame")
	}
	ts.w.Frame()
	if d := ts.slots[1].chart.Data(); d.Bars[len(d.Bars)-1].Close != last.Close+5 {
		t.Error("the update didn't reach the chart once shown")
	}
	_ = image.Point{}
}
