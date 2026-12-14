package chart

import (
	"slices"

	"gioui.org/layout"
	"gioui.org/op/clip"
)

// What a chart in a grid is told by the others: a crosshair that another chart's pointer stands for, and a
// time to scroll to. The chart knows nothing of the other charts. Times are those of Data.Bars, without
// Data.Shift, as in drawings.Space.

// syncCross is the crosshair of ShowCrosshairAt.
type syncCross struct {
	on        bool
	t         int64
	price     float64
	withPrice bool
}

// ShowCrosshairAt draws a crosshair that another chart's pointer stands for: its vertical line at the bar
// that holds t, and its horizontal line at price when withPrice. The legend shows that bar. It stays until
// HideSyncedCrosshair or until this chart's own pointer is over it.
//
// The lines are the chart's own crosshair's, with the time axis' tag and without the price axis' (P until
// measurements [P]; decision 21 has the horizontal line only on a chart of the same symbol, which the caller
// decides). A time before the first bar draws nothing. Moving it is overlay only: no body is built.
func (c *Chart) ShowCrosshairAt(t int64, price float64, withPrice bool) {
	c.sync = syncCross{on: true, t: t, price: price, withPrice: withPrice}
}

// HideSyncedCrosshair takes away what ShowCrosshairAt drew.
func (c *Chart) HideSyncedCrosshair() { c.sync = syncCross{} }

// CrosshairAt is where this chart's own crosshair was in the last frame: the bar's time and the price
// under the pointer. ok is false when the pointer isn't over the price pane. Right of the last bar the time
// is that of the bar to come under the pointer.
func (c *Chart) CrosshairAt() (t int64, price float64, ok bool) {
	f := &c.last
	if !c.lastOK || c.data == nil || f.hover < 0 || f.hoverPane != 0 {
		return 0, 0, false
	}
	return c.timeAt(f.cross) - c.data.Shift, f.ps.Price(f.hoverY), true
}

// SyncedCrosshair is the synced crosshair that the last frame drew: the display bar it stood on, and whether it
// had a horizontal line. ok is false when none was drawn: none was shown, the chart's own pointer was on, or
// the time has no bar.
func (c *Chart) SyncedCrosshair() (bar int, withPrice, ok bool) {
	f := &c.last
	if !c.lastOK || !f.syncOn {
		return 0, false, false
	}
	return f.synced, f.syncPrice, true
}

// ScrollTo moves the view so that the bar that holds t is at the right edge, keeping the bar spacing. A
// time after the last bar goes to its place among the bars to come, and one before the first bar to the
// first. The view's limits hold. It applies at the next layout, as ShowTimeRange does.
func (c *Chart) ScrollTo(t int64) {
	if c.data == nil {
		return
	}
	c.ranged = timeRange{on: true, from: t, right: true}
}

// scrollTo puts the view on c.ranged for ScrollTo.
func (c *Chart) scrollTo() {
	i := max(c.barAt(c.ranged.from), 0)
	c.hold, c.drag = hold{}, axisDrag{}
	v := &c.view
	// The bar's middle half a bar from the right edge (scale.View.X).
	v.RightOffset = float64(i - (v.N - 1))
	v.SetWidth(v.Width) // keeps the offset within its limits
}

// barAt is the display bar that holds t, a time of Data.Bars: the last one that opened at or before it, or
// one to come when t is after the last bar and the type has bars to come. It is -1 before the first bar.
func (c *Chart) barAt(t int64) int {
	times := c.disp.times
	n := len(times)
	if c.data == nil || n == 0 {
		return -1
	}
	at := t + c.data.Shift
	i, ok := slices.BinarySearch(times, at)
	if !ok {
		i--
	}
	if i < n-1 || !c.hasFuture() {
		return i
	}
	// From the last bar on: among the bars to come that axisTimes has, then a bar's step at a time. A time
	// before the first of them is still the last bar's.
	last := times[n-1]
	if len(c.future) > 0 {
		k, ok := slices.BinarySearch(c.future, at)
		if !ok {
			k--
		}
		i = n + k
		if k < len(c.future)-1 {
			return i
		}
		last = c.future[k]
	}
	return i + int((at-last)/c.tf.Seconds) // hasFuture: the step isn't 0
}

// setSynced puts the synced crosshair in f, when the chart's own pointer isn't on: its bar, and its price's
// y in the price pane. The chart's own crosshair ends it.
func (c *Chart) setSynced(f *frame) {
	f.syncOn = false
	if f.hover >= 0 {
		c.sync = syncCross{}
		return
	}
	if !c.sync.on {
		return
	}
	f.synced = c.barAt(c.sync.t)
	f.syncOn = f.synced >= 0
	f.syncPrice = c.sync.withPrice
	if f.syncPrice {
		f.syncY = f.ps.Y(c.sync.price)
	}
}

// drawSynced draws the synced crosshair of f: the lines the pointer's mode has, and the time axis' tag. A line
// outside the plot isn't drawn, nor its tag.
func (c *Chart) drawSynced(gtx layout.Context, f *frame) {
	b := &c.batch
	b.syncDash = b.syncDash[:0]
	if f.hover >= 0 || !f.syncOn {
		return
	}
	horizontal, vertical := c.pointerMode.cursor.crosshairParts()
	x := f.view.X(float64(f.synced))
	vertical = vertical && x >= 0 && x < f.plotW
	horizontal = horizontal && f.syncPrice && f.syncY >= 0 && f.syncY < f.plotH
	if !vertical && !horizontal {
		return
	}
	b.syncDash = c.crossDashes(b.syncDash, f, f.synced, 0, f.syncY, horizontal, vertical)
	c.fillDashes(gtx.Ops, b.syncDash, c.Theme.Crosshair)
	if vertical {
		g := *f
		g.cross = f.synced
		tc := clip.Rect(f.timeAxis()).Push(gtx.Ops)
		c.timeTag(gtx, &g)
		tc.Pop()
	}
}
