package shell

import (
	"errors"
	"image"
	"testing"
	"time"
)

// syncedAt is which charts draw a synced crosshair, and which of them with a horizontal line.
func (ts *testShell) syncedAt() (on, withPrice []bool) {
	for _, sl := range ts.slots {
		_, wp, ok := sl.chart.SyncedCrosshair()
		on, withPrice = append(on, ok), append(withPrice, ok && wp)
	}
	return on, withPrice
}

// movePointer puts the pointer on slot i and lays out the frame that shows the others'.
func (ts *testShell) movePointer(i int, x, y float32) {
	ts.w.Move(ts.inSlot(i, x, y))
	ts.w.Frame()
	ts.w.Frame()
}

func equalBools(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCrosshairSyncShowsTheTimeElsewhere(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.movePointer(1, 0.5, 0.5)
	on, _ := ts.syncedAt()
	if !equalBools(on, []bool{true, false, true, true}) {
		t.Errorf("synced crosshairs on %v", on)
	}
	bar, _, _ := ts.slots[0].chart.SyncedCrosshair()
	if own, _, ok := ts.slots[1].chart.CrosshairAt(); !ok || own == 0 {
		t.Fatalf("the source has no crosshair")
	} else if d := ts.slots[0].chart.Data(); d.Bars[bar].Time != own {
		t.Errorf("the others' bar is at %d, the source's is %d", d.Bars[bar].Time, own)
	}
}

// A layout whose sync doesn't say has crosshair sync on.
func TestCrosshairSyncIsOnByDefault(t *testing.T) {
	ts := gridShell(t, fourCharts)
	if !ts.grid.Sync.Crosshair {
		t.Fatal("crosshair sync is off")
	}
	ts.movePointer(3, 0.3, 0.4)
	on, _ := ts.syncedAt()
	if !equalBools(on, []bool{true, true, true, false}) {
		t.Errorf("synced crosshairs on %v", on)
	}
}

// The horizontal line shows only on a chart of the source's symbol.
func TestCrosshairPriceOnlyOnTheSameSymbol(t *testing.T) {
	ts := gridShell(t, `{"layout":"4","panes":[{"symbol":"X:A"},{"symbol":"X:B"},{"symbol":"X:A","tf":"4h"},{"symbol":"X:C"}]}`)
	ts.movePointer(0, 0.5, 0.5)
	_, wp := ts.syncedAt()
	if !equalBools(wp, []bool{false, false, true, false}) {
		t.Errorf("horizontal lines on %v", wp)
	}
}

func TestCrosshairSyncOffShowsNothing(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("crosshair", false)
	ts.movePointer(1, 0.5, 0.5)
	if on, _ := ts.syncedAt(); equalBools(on, []bool{true, true, true, true}) || anyOf(on) {
		t.Errorf("synced crosshairs on %v", on)
	}
}

func anyOf(b []bool) bool {
	for _, v := range b {
		if v {
			return true
		}
	}
	return false
}

func TestLeavingTheChartsHidesThem(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.movePointer(1, 0.5, 0.5)
	if on, _ := ts.syncedAt(); !anyOf(on) {
		t.Fatal("none shown")
	}
	ts.w.Move(5, 5) // the header
	ts.w.Frame()
	ts.w.Frame()
	if on, _ := ts.syncedAt(); anyOf(on) {
		t.Errorf("synced crosshairs on %v after the pointer left", on)
	}
}

// A synced crosshair is overlay only: no chart builds its body while the pointer moves over one of sixteen.
func TestASyncedCrosshairRebuildsNoBody(t *testing.T) {
	ts := sixteenShell(t, image.Pt(1280, 800), 1)
	builds := make([]int, len(ts.slots))
	for i, sl := range ts.slots {
		builds[i] = sl.chart.BodyBuilds()
	}
	for i := range 30 {
		ts.w.Move(ts.inSlot(5, 0.1+float32(i)*0.02, 0.4))
		ts.w.Frame()
		ts.w.Frame()
	}
	// Each chart has its own slice of the fixture, by the order in which the loads came in, which differs from run
	// to run: the pointer's time comes before the first bar of some, and those show nothing.
	at, _, ok := ts.slots[5].chart.CrosshairAt()
	if !ok {
		t.Fatal("the chart under the pointer has no crosshair")
	}
	on, _ := ts.syncedAt()
	shown := 0
	for i, sl := range ts.slots {
		if want := i != 5 && sl.chart.Data().Bars[0].Time <= at; on[i] != want {
			t.Errorf("chart %d shows the crosshair: %v, want %v", i, on[i], want)
		}
		if on[i] {
			shown++
		}
	}
	if shown == 0 {
		t.Fatal("no chart shows the crosshair")
	}
	for i, sl := range ts.slots {
		if got := sl.chart.BodyBuilds() - builds[i]; got != 0 {
			t.Errorf("chart %d built its body %d times", i, got)
		}
	}
}

// A pointer that stands still asks for no frame once the others show its time.
func TestNoFrameWhenNothingMoved(t *testing.T) {
	idle := func(sync bool) int {
		ts := sixteenShell(t, image.Pt(1280, 800), 1)
		ts.setSyncFlag("crosshair", sync)
		ts.movePointer(1, 0.5, 0.5)
		ts.w.Frame()
		frames := ts.w.Frames()
		ts.w.Advance(5 * time.Second)
		return ts.w.Frames() - frames
	}
	// What a pointer standing in a chart asks for by itself is the baseline.
	if with, without := idle(true), idle(false); with != without {
		t.Errorf("%d frames in five idle seconds with crosshair sync, %d without", with, without)
	}
}

// A chart whose load hasn't ended shows no synced crosshair.
func TestCrosshairSkipsALoadingChart(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.slots[2].loadErr = errors.New("no bars")
	ts.movePointer(1, 0.5, 0.5)
	if on, _ := ts.syncedAt(); on[2] {
		t.Errorf("a loading chart shows the crosshair: %v", on)
	}
}
