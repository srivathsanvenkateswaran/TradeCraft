package chart

import (
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// heldRebuilds counts the rebuilds' goroutines, and holds each until release is called for it, or until
// the test ends.
type heldRebuilds struct {
	started atomic.Int32
	gate    chan struct{}
	free    chan struct{} // closed when the test ends, so that Close in a cleanup doesn't wait for ever
	once    sync.Once
}

// freeHeld lets every held rebuild go; asyncChart's cleanup calls it before Close. Nil when none are held.
var freeHeld func()

func holdRebuilds(t *testing.T) *heldRebuilds {
	h := &heldRebuilds{gate: make(chan struct{}, 100), free: make(chan struct{})}
	rebuildStarted = func() {
		h.started.Add(1)
		select {
		case <-h.gate:
		case <-h.free:
		}
	}
	freeHeld = func() { h.once.Do(func() { close(h.free) }) }
	t.Cleanup(func() { freeHeld(); rebuildStarted, freeHeld = nil, nil })
	return h
}

func (h *heldRebuilds) release() { h.gate <- struct{}{} }

// asyncChart is a chart of typ with 5,000 fixture bars that has drawn a frame, rebuilds on a goroutine, and
// counts its wakes on woke.
func asyncChart(t *testing.T, typ Type) (c *Chart, frame func(), woke chan struct{}) {
	c, frame = typeChart(typ, fixtureBars(t, 5000))
	woke = make(chan struct{}, 10)
	c.Wake = func() {
		select {
		case woke <- struct{}{}:
		default:
		}
	}
	t.Cleanup(func() {
		if freeHeld != nil { // a test that failed may have left one held
			freeHeld()
		}
		c.Close()
	})
	return c, frame, woke
}

func waitWake(t *testing.T, woke chan struct{}) {
	t.Helper()
	select {
	case <-woke:
	case <-time.After(5 * time.Second):
		t.Fatal("no Wake")
	}
}

// noWake is that Wake isn't called within 50 ms.
func noWake(t *testing.T, woke chan struct{}) {
	t.Helper()
	select {
	case <-woke:
		t.Fatal("Wake was called")
	case <-time.After(50 * time.Millisecond):
	}
}

// moveLast is the last raw bar with its close moved by k boxes.
func moveLast(c *Chart, k float64) series.Candle {
	b := c.data.Bars[len(c.data.Bars)-1]
	b.Close += k * c.disp.box
	b.High, b.Low = max(b.High, b.Close), min(b.Low, b.Close)
	return b
}

// An update leaves the display on screen as it is; the goroutine's rebuild is shown at the frame its Wake
// asks for, and is what a rebuild on the UI thread makes. Then nothing asks for a frame.
func TestRebuildsRunOnAGoroutine(t *testing.T) {
	for _, typ := range []Type{HeikinAshi, Renko, LineBreak, RangeBars, Kagi, PointFigure} {
		t.Run(typ.ID(), func(t *testing.T) {
			h := holdRebuilds(t)
			c, frame, woke := asyncChart(t, typ)
			times, builds := c.disp.times, c.bodyBuilds
			b := moveLast(c, 3)
			c.UpdateLastBar(b, nil)
			frame() // starts the rebuild, which waits for release
			if &c.disp.times[0] != &times[0] || c.bodyBuilds != builds {
				t.Fatal("the update changed the display on the UI thread")
			}
			h.release()
			waitWake(t, woke)
			frame()
			want := buildDisplay(typ, c.data.Bars, c.data.Shift)
			if !slices.Equal(c.disp.times, want.times) || !slices.Equal(c.disp.bars, want.bars) || c.bodyBuilds != builds+1 {
				t.Fatalf("the shown display isn't the rebuilt one: %d bars, want %d; drawn %d times", len(c.disp.bars), len(want.bars), c.bodyBuilds-builds)
			}
			w := make([]scale.Weight, len(want.times))
			scale.FillWeights(want.times, w, 0)
			if !slices.Equal(c.weights[:len(w)], w) {
				t.Fatal("the weights aren't the rebuilt display's")
			}
			frame()
			noWake(t, woke)
			if c.bodyBuilds != builds+1 {
				t.Fatal("a frame with nothing new drew the bars again")
			}
		})
	}
}

// The updates before a frame go into one rebuild, from the latest bars. At most one runs: updates while
// it runs start the next at the frame that shows it.
func TestOneRebuildAtATime(t *testing.T) {
	h := holdRebuilds(t)
	c, frame, woke := asyncChart(t, Renko)
	for k := range 3 {
		c.UpdateLastBar(moveLast(c, float64(k+1)), nil)
	}
	frame()
	waitStarted(t, h, 1)
	c.UpdateLastBar(moveLast(c, -2), nil)
	frame()
	c.UpdateLastBar(moveLast(c, -1), nil)
	frame()
	if n := h.started.Load(); n != 1 {
		t.Fatalf("%d rebuilds started while the first ran", n)
	}
	h.release()
	waitWake(t, woke)
	frame() // shows the first, starts the next
	waitStarted(t, h, 2)
	h.release()
	waitWake(t, woke)
	frame()
	want := buildDisplay(Renko, c.data.Bars, c.data.Shift)
	if !slices.Equal(c.disp.bars, want.bars) {
		t.Fatal("the display isn't made from the latest bars")
	}
	frame()
	noWake(t, woke)
	if n := h.started.Load(); n != 2 {
		t.Fatalf("%d rebuilds started", n)
	}
}

// waitStarted waits until n rebuilds have started.
func waitStarted(t *testing.T, h *heldRebuilds, n int32) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); h.started.Load() < n; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d rebuilds started", h.started.Load(), n)
		}
	}
}

// A rebuild that started before a change of type or of series is dropped: its result never shows, and
// it asks for no frame.
func TestAStaleRebuildIsDropped(t *testing.T) {
	for _, change := range []string{"type", "series", "replaced series"} {
		t.Run(change, func(t *testing.T) {
			h := holdRebuilds(t)
			c, frame, woke := asyncChart(t, Renko)
			c.UpdateLastBar(moveLast(c, 5), nil)
			frame()
			waitStarted(t, h, 1)
			switch change {
			case "type":
				c.SetType(Candles)
			case "series":
				c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "1h", Bars: testBars(300)})
			case "replaced series":
				c.ReplaceSeries(&Data{Symbol: fixture.Symbol, Tf: fixture.Tf, Bars: fixtureBars(t, 4000), Shift: 19800})
			}
			frame()
			want := slices.Clone(c.disp.times)
			h.release()
			c.rebuilds.wg.Wait()
			if change == "replaced series" {
				waitWake(t, woke) // the dropped one asks for the frame that starts the replaced series' own
			}
			frame()
			if change != "replaced series" {
				noWake(t, woke)
				if !slices.Equal(c.disp.times, want) || c.rebuilds.done != nil {
					t.Fatal("the stale rebuild was shown")
				}
				return
			}
			// The replaced series' own rebuild comes next, and is the one shown.
			waitStarted(t, h, 2)
			h.release()
			waitWake(t, woke)
			frame()
			if got := buildDisplay(Renko, c.data.Bars, c.data.Shift); !slices.Equal(c.disp.times, got.times) {
				t.Fatal("the display isn't the replaced series'")
			}
		})
	}
}

// Close during a rebuild waits for its goroutine and leaves Wake uncalled; later updates start none.
func TestCloseDuringARebuild(t *testing.T) {
	h := holdRebuilds(t)
	c, frame, woke := asyncChart(t, Kagi)
	c.UpdateLastBar(moveLast(c, 4), nil)
	frame()
	waitStarted(t, h, 1)
	closed := make(chan struct{})
	go func() {
		c.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("Close returned while the rebuild ran")
	case <-time.After(50 * time.Millisecond):
	}
	h.release()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close didn't return")
	}
	if c.rebuilds.running || c.rebuilds.done != nil {
		t.Fatal("the rebuild is still there after Close")
	}
	c.UpdateLastBar(moveLast(c, 1), nil)
	frame()
	noWake(t, woke)
	if n := h.started.Load(); n != 1 {
		t.Fatalf("%d rebuilds started", n)
	}
	c.Close() // again: nothing
}

// rebuildAlloc is how many bytes one live update of 50,000 bars as typ allocates through its rebuild on a
// goroutine: the update, the Layout that starts the rebuild, and the one that shows it. Drawing isn't in it.
func rebuildAlloc(t *testing.T, typ Type) uint64 {
	c := New(shaper, Dark)
	c.SetType(typ)
	c.SetSeries(&Data{Symbol: fixture.Symbol, Tf: fixture.Tf, Bars: fixtureBars(t, 50000), Time: scale.TimeFormat{TimeVisible: true}})
	woke := make(chan struct{}, 1)
	c.Wake = func() { woke <- struct{}{} }
	defer c.Close()
	b := c.data.Bars[len(c.data.Bars)-1]
	update := func() {
		b.Close *= 1.0001
		b.High = max(b.High, b.Close)
		c.UpdateLastBar(b, nil)
		c.takeRebuild()
		waitWake(t, woke)
		c.takeRebuild()
	}
	for range 3 { // the first rebuilds have no display of their own to reuse yet
		update()
	}
	const n = 50
	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	for range n {
		update()
	}
	runtime.ReadMemStats(&m1)
	return (m1.TotalAlloc - m0.TotalAlloc) / n
}

// A live update on a type rebuilt on a goroutine makes the display again into the slices of the display
// it replaces, instead of allocating them anew: Heikin Ashi allocated 5.3 MB per update over 50,000 bars.
func TestRebuildsReuseTheDisplaysSlices(t *testing.T) {
	for _, typ := range []Type{HeikinAshi, Renko, LineBreak, RangeBars, Kagi, PointFigure} {
		got := rebuildAlloc(t, typ)
		t.Logf("%s: %d KB per update", typ.ID(), got/1024)
		if typ == HeikinAshi && got > 64*1024 {
			t.Errorf("a Heikin Ashi update allocates %d KB", got/1024)
		}
	}
}

// A rebuild on a goroutine that moves display bars before the last one leaves the studies waiting for
// values of the new Generation, and has the markers placed again, as a rebuild on the UI thread does. One
// that only adds a bar after the last keeps both, and places only the markers that can be after the old
// last bar.
func TestARebuildThatMovesBarsLeavesStudiesPending(t *testing.T) {
	c, frame, woke := asyncChart(t, HeikinAshi)
	c.SetStudies([]Study{line(constant(len(c.disp.bars), 45000))})
	frame()
	gen, n, builds := c.Generation(), len(c.disp.bars), c.markState.builds
	b := c.data.Bars[len(c.data.Bars)-1]
	b.Time += 3600
	c.AppendBar(b, nil)
	frame()
	waitWake(t, woke)
	frame()
	if len(c.disp.bars) != n+1 {
		t.Fatalf("%d Heikin Ashi bars after a new one, want %d", len(c.disp.bars), n+1)
	}
	if c.Studies()[0].Pending || c.Generation() != gen {
		t.Fatal("a new Heikin Ashi bar left the studies pending")
	}
	if c.markState.builds != builds || c.markState.n != n+1 {
		t.Fatalf("markers placed %d times, on %d bars; want %d and %d", c.markState.builds-builds, c.markState.n, 0, n+1)
	}

	c, frame, woke = asyncChart(t, Renko)
	c.SetStudies([]Study{line(constant(len(c.disp.bars), 45000))})
	frame()
	gen, box, builds := c.Generation(), c.disp.box, c.markState.builds
	b = c.data.Bars[len(c.data.Bars)-1]
	b.Time += 3600
	b.High, b.Low = b.Close*1.3, b.Close*0.7
	c.AppendBar(b, nil)
	frame()
	if c.Studies()[0].Pending || c.Generation() != gen {
		t.Fatal("the studies went pending before the rebuild was shown")
	}
	waitWake(t, woke)
	frame()
	if c.disp.box == box {
		t.Fatal("the bar didn't change the box; the test proves nothing")
	}
	if !c.Studies()[0].Pending || c.Generation() != gen+1 {
		t.Fatalf("after bricks of another box: pending %v, generation %d, want true and %d", c.Studies()[0].Pending, c.Generation(), gen+1)
	}
	if c.markState.builds != builds+1 {
		t.Fatalf("the markers were placed %d times on the moved bricks, want once", c.markState.builds-builds)
	}
}

// A new box with every brick time as it was still moves the bars: the studies' values were computed on the
// old box's prices, so they wait for a run, and the markers are placed again.
func TestANewBoxWithTheSameTimesMovesTheBars(t *testing.T) {
	c, frame, _ := asyncChart(t, Renko)
	c.SetStudies([]Study{line(constant(len(c.disp.bars), 45000))})
	frame()
	gen, builds := c.Generation(), c.markState.builds
	times := slices.Clone(c.disp.times)
	box := c.disp.box
	if c.studiesMoved(times, box); c.Generation() != gen || c.Studies()[0].Pending {
		t.Fatal("the same times and box moved the bars")
	}
	if c.studiesMoved(times, box*2); c.Generation() != gen+1 || !c.Studies()[0].Pending {
		t.Fatalf("a new box with the same times: generation %d, pending %v, want %d and true", c.Generation(), c.Studies()[0].Pending, gen+1)
	}
	c.dataVer++ // as takeRebuild does after a swap
	frame()
	if c.markState.builds != builds+1 {
		t.Fatalf("the markers were placed %d times, want once", c.markState.builds-builds)
	}
}
