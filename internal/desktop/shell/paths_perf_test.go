package shell

import (
	"image"
	"testing"
	"time"

	"tradecraft/internal/desktop/kit/kittest"
)

// The most new paths a frame of 16 charts may give Gio's renderer while the pointer moves over one of them with
// the crosshair synced (kittest.Paths). Each new path is a vertex buffer that Metal makes and frees: with some
// 150 in every frame that was 4 s of 10 (docs/desktop-perf.md, "Stage 3: many charts"). What may be new is
// what shows a new value: the time's label, its box where the pointer hasn't been yet, the plus button's ring,
// and the glyphs of the legends' values and the price's label (valueText, axisValue), which the chart keeps but
// Gio's renderer forgets after a frame that doesn't draw them. With 16 legends that is about 20 in a frame in
// which the crosshair comes to another bar, and none in most others.
const mostNewPathsMoving = 32

// A frame of 16 charts in which the pointer moves draws what stays where it is from paths that the frame before
// drew too: the window's buttons, icons and corners, the charts' price labels and legends. A frame in which
// nothing moved has no new path at all.
func TestAMovingPointerMakesFewNewPaths(t *testing.T) {
	// Every chart on the same bars, so that each shows the synced crosshair and its time's label.
	ts := sixteenShellOn(t, image.Pt(2560, 1600), 2, fixtureSlicesApart(t, 1<<30))
	var paths kittest.Paths
	move := func(i int) (moved, still int) {
		ts.w.Move(ts.inSlot(5, 0.2+float32(i)*0.012, 0.85))
		moved = paths.Frame(t, ts.w.Ops())
		ts.w.Frame() // the frame that shows the others' crosshairs
		moved = max(moved, paths.Frame(t, ts.w.Ops()))
		ts.w.Frame()
		return moved, paths.Frame(t, ts.w.Ops())
	}
	for i := range 5 { // the first frames make what stays
		move(i)
		ts.w.Advance(time.Second / 4) // and the navigation buttons fade in under the pointer
	}
	most, total := 0, 0
	const moves = 40
	for i := 5; i < 5+moves; i++ {
		moved, still := move(i)
		if still != 0 {
			t.Errorf("move %d: a frame in which nothing moved has %d new paths", i, still)
		}
		most, total = max(most, moved), total+moved
	}
	on, _ := ts.syncedAt()
	shown := 0
	for _, o := range on {
		if o {
			shown++
		}
	}
	if shown != 15 {
		t.Fatalf("%d charts show the synced crosshair, want the other 15", shown)
	}
	t.Logf("new paths in a frame while the pointer moves: at most %d, %.1f on average", most, float64(total)/moves)
	if most > mostNewPathsMoving {
		t.Errorf("a frame in which the pointer moved has %d new paths, over %d", most, mostNewPathsMoving)
	}
}
