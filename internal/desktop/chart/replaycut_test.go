package chart

import (
	"math"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// replayChart is the test chart laid out once, cut at raw bar k.
func replayChart(t *testing.T, k int) *mouse {
	t.Helper()
	m := newMouse(testChart())
	m.c.SetReplay(&Replay{End: m.c.data.Bars[k].Time})
	m.frame()
	return m
}

func TestReplayCutsTheBars(t *testing.T) {
	k := 1960
	m := replayChart(t, k)
	c := m.c
	if n := len(c.disp.bars); n != k+1 {
		t.Fatalf("%d display bars, want %d", n, k+1)
	}
	f := &c.last
	if f.lineIdx != k || c.disp.bars[f.lineIdx].Close != c.data.Bars[k].Close {
		t.Errorf("the last price is bar %d's, want End's, %d", f.lineIdx, k)
	}
	right := f.px(f.view.X(float64(k)) + f.view.Spacing/2)
	for _, rs := range [][]rect{c.batch.up, c.batch.down, c.batch.upBorder, c.batch.downBorder} {
		for _, r := range rs {
			if r.x1 > right+1 {
				t.Fatalf("a candle is drawn at x %d, right of End's bar, which ends at %d", r.x0, right)
			}
		}
	}
	if got := len(c.data.Bars); got != 2000 {
		t.Errorf("the cut changed the data: %d bars", got)
	}
	if r, ok := c.Replay(); !ok || r.End != c.data.Bars[k].Time {
		t.Errorf("Replay is %+v, %v", r, ok)
	}
}

func TestAFormingBarReplacesTheLast(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	k := 1960
	b := c.data.Bars[k]
	forming := series.Candle{Time: b.Time, Open: b.Open, High: b.Open + 0.2, Low: b.Open - 0.1, Close: b.Open + 0.1, Volume: 3}
	c.SetReplay(&Replay{End: b.Time, Forming: &forming})
	m.frame()
	if n := len(c.disp.bars); n != k+1 {
		t.Fatalf("%d display bars, want %d", n, k+1)
	}
	if got := c.disp.bars[k]; got != forming {
		t.Errorf("the last bar is %+v, want the forming one %+v", got, forming)
	}
	if c.data.Bars[k] != b {
		t.Error("the forming bar was written into the data")
	}
	// A forming bar after the last raw bar that opened by End is added after it.
	next := series.Candle{Time: b.Time + 1800, Open: 1, High: 2, Low: 0.5, Close: 1.5}
	c.SetReplay(&Replay{End: b.Time + 1800, Forming: &next})
	m.frame()
	if n := len(c.disp.bars); n != k+2 || c.disp.bars[k+1] != next {
		t.Errorf("%d display bars, the last %+v; want %d with the forming one last", n, c.disp.bars[n-1], k+2)
	}
}

func TestReplayNilShowsAll(t *testing.T) {
	m := replayChart(t, 1500)
	c := m.c
	c.SetReplay(nil)
	m.frame()
	if n := len(c.disp.bars); n != 2000 {
		t.Errorf("%d display bars after SetReplay(nil), want 2000", n)
	}
	if _, ok := c.Replay(); ok {
		t.Error("Replay is still ok")
	}
}

// The cut's bar is as far from the right edge as the last bar was, at the same spacing. The edge itself can
// move with the price axis' width.
func TestTheCutKeepsTheSpacing(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	c.Pan(-30)
	m.frame()
	spacing, lastX := c.view.Spacing, c.view.Width-c.view.X(float64(len(c.disp.bars)-1))
	k := 1200
	c.SetReplay(&Replay{End: c.data.Bars[k].Time})
	m.frame()
	if c.view.Spacing != spacing {
		t.Errorf("spacing %v, was %v", c.view.Spacing, spacing)
	}
	if x := c.view.Width - c.view.X(float64(k)); math.Abs(x-lastX) > 1e-6 {
		t.Errorf("the cut's bar is %v dp from the right edge, the last bar was %v", x, lastX)
	}
}

// The types made from all the bars are made from the cut bars only, so no brick shows a later price.
func TestRenkoInReplayUsesOnlyTheCutBars(t *testing.T) {
	bars := fixtureBars(t, 3000)
	k := 2000
	for _, typ := range []Type{Renko, HeikinAshi, Kagi, LineBreak, RangeBars, PointFigure} {
		c, frame := typeChart(typ, slices.Clone(bars))
		c.SetReplay(&Replay{End: bars[k].Time})
		frame()
		want := DisplayBars(typ, bars[:k+1])
		if !slices.Equal(c.disp.bars, want) {
			t.Errorf("%v: %d display bars, not those of the bars up to End (%d)", typ, len(c.disp.bars), len(want))
		}
	}
}

// A study's values after the cut are neither drawn nor scaled for.
func TestStudiesStopAtTheCut(t *testing.T) {
	c := testChart()
	vs := make([]float64, 2000)
	for i := range vs {
		vs[i] = c.data.Bars[i].Close
	}
	k := 1960
	for i := k + 1; i < len(vs); i++ {
		vs[i] = 1e6
	}
	c.SetStudies([]Study{{ID: "ma", Name: "MA", Series: []Series{{Values: vs}}}})
	m := newMouse(c)
	c.SetReplay(&Replay{End: c.data.Bars[k].Time})
	m.frame()
	f := &c.last
	if _, hi := f.studyDrawn(len(vs)); hi != k {
		t.Errorf("values are drawn up to %d, want %d", hi, k)
	}
	if r := f.ps.Range(); r.Max > 1e5 {
		t.Errorf("the price scale reaches %v, for values after the cut", r.Max)
	}
}

func TestNoCountdownInReplay(t *testing.T) {
	c := testChart()
	last := c.data.Bars[len(c.data.Bars)-1].Time
	c.SetClock(func() time.Time { return time.Unix(last+600, 0) })
	m := newMouse(c)
	if !c.Counting() {
		t.Fatal("no countdown without a replay")
	}
	c.SetReplay(&Replay{End: last})
	m.frame()
	if c.Counting() {
		t.Error("a countdown in replay")
	}
}

// pickLineX is the left edge of the picking line in the last frame, and whether there is one.
func pickLineX(c *Chart) (int, bool) {
	if len(c.batch.pickLine) == 0 {
		return 0, false
	}
	return c.batch.pickLine[0].x0, true
}

func TestPickingLineFollowsThePointerByBars(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	c.PickBarWith(BarPick{On: true, Line: true})
	m.hover(600, 300)
	f := &c.last
	i := f.view.IndexAt(600 / f.ratio)
	x, ok := pickLineX(c)
	if !ok {
		t.Fatal("no picking line")
	}
	lw := f.px(2) // 2 dp wide (35.4)
	if want := f.px(f.view.X(float64(i))) - lw/2; x != want {
		t.Errorf("the line is at %d, want bar %d's middle %d", x, i, want)
	}
	r := c.batch.pickLine[0]
	if r.y0 != 0 || r.y1 != f.bottom() || r.x1-r.x0 != lw {
		t.Errorf("the line is %+v, want from 0 to %d, %d px wide", r, f.bottom(), lw)
	}
	// Within the bar it stays; at the next bar it moves by a bar.
	bx := float32(f.view.X(float64(i)) * f.ratio)
	m.hover(bx+1, 300)
	if x2, _ := pickLineX(c); x2 != x {
		t.Errorf("a pixel further in the same bar moved the line to %d from %d", x2, x)
	}
	m.hover(bx+float32(f.view.Spacing*f.ratio), 300)
	if x2, _ := pickLineX(c); x2 != f.px(f.view.X(float64(i+1)))-lw/2 {
		t.Errorf("at the next bar the line is at %d", x2)
	}
	// Away from the plot there is none.
	m.hover(float32(f.plot.Max.X+20), 300)
	if _, ok := pickLineX(c); ok {
		t.Error("a picking line with the pointer on the price axis")
	}
}

func TestPickingDimsTheBarsRight(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	c.PickBarWith(BarPick{On: true, Line: true, DimRight: true})
	m.hover(600, 300)
	f := &c.last
	x, _ := pickLineX(c)
	if len(c.batch.pickDim) != 2 {
		t.Fatalf("%d dimmed areas, want one per pane", len(c.batch.pickDim))
	}
	for k, r := range c.batch.pickDim {
		pane := f.plot
		if k > 0 {
			pane = f.panes[k-1].rect
		}
		if r.x0 <= x || r.x1 != f.plot.Max.X || r.y0 != pane.Min.Y || r.y1 != pane.Max.Y {
			t.Errorf("dimmed area %d is %+v; want right of the line at %d to the plot's edge, pane %v", k, r, x, pane)
		}
	}
	c.PickBarWith(BarPick{On: true, Line: true})
	m.hover(601, 300)
	if len(c.batch.pickDim) != 0 {
		t.Error("dimmed without DimRight")
	}
}

// A click picks through PickedBar, once, and ends the picking with its line.
func TestAClickPicksThroughPickedBar(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	c.PickBarWith(BarPick{On: true, Line: true, DimRight: true})
	m.hover(600, 300)
	i := c.last.view.IndexAt(600 / c.last.ratio)
	m.click(600, 300)
	tm, ok := c.PickedBar()
	if !ok || tm != c.data.Bars[i].Time {
		t.Errorf("picked %d, %v; want bar %d's %d", tm, ok, i, c.data.Bars[i].Time)
	}
	if _, ok := c.PickedBar(); ok {
		t.Error("PickedBar answered twice")
	}
	if c.PickingBar() {
		t.Error("still picking after the click")
	}
	m.hover(610, 300)
	if _, ok := pickLineX(c); ok || len(c.batch.pickDim) > 0 {
		t.Error("the line or the dimming stayed after the pick")
	}
}

func TestPickingBuildsNoBody(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	c.PickBarWith(BarPick{On: true, Line: true, DimRight: true})
	m.hover(600, 300)
	builds := c.BodyBuilds()
	for k := range 20 {
		m.hover(float32(400+20*k), 300)
	}
	if got := c.BodyBuilds() - builds; got != 0 {
		t.Errorf("20 moves of the picking line built the body %d times", got)
	}
}

// PickBar(on) is PickBarWith(BarPick{On: on}): no line, nothing dimmed.
func TestPickBarWithoutOptionsIsAsBefore(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	c.PickBar(true)
	if c.pick != (barPick{on: true}) {
		t.Errorf("PickBar(true) left %+v", c.pick)
	}
	m.hover(600, 300)
	if _, ok := pickLineX(c); ok || len(c.batch.pickDim) > 0 {
		t.Error("PickBar(true) draws a line or dims")
	}
	// Esc ends it with its line.
	c.PickBarWith(BarPick{On: true, Line: true})
	m.hover(601, 300)
	m.key(key.NameEscape, 0, key.Press)
	if c.PickingBar() {
		t.Error("Esc doesn't end the picking")
	}
}

func TestAPressOnAnAxisDoesntPick(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	c.PickBarWith(BarPick{On: true, Line: true})
	m.click(axisX, 300)
	m.click(600, axisY)
	if _, ok := c.PickedBar(); ok {
		t.Error("a click on an axis picked a bar")
	}
	if !c.PickingBar() {
		t.Error("a click on an axis ended the picking")
	}
}

// A live bar in replay is kept in the data and shown when the replay ends; the cut doesn't move.
func TestALiveBarInReplayWaitsForTheEnd(t *testing.T) {
	k := 1500
	m := replayChart(t, k)
	c := m.c
	last := c.data.Bars[len(c.data.Bars)-1]
	builds := c.BodyBuilds()
	next := last
	next.Time += 3600
	c.AppendBar(next, nil)
	c.UpdateLastBar(next, nil)
	m.frame()
	if n := len(c.disp.bars); n != k+1 {
		t.Errorf("%d display bars after a live bar in replay, want %d", n, k+1)
	}
	if c.BodyBuilds() != builds {
		t.Error("a live bar after the cut built the body")
	}
	c.SetReplay(nil)
	m.frame()
	if n := len(c.disp.bars); n != 2001 {
		t.Errorf("%d display bars after the replay, want 2001", n)
	}
}

// While the charts pick a start, the crosshair is hidden: no dashes, no price label, no dot, and the pointer
// is ours, scissors at the line (35.4). The time axis has the blue "Re: " label of the bar under the line.
func TestPickingHidesTheCrosshair(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	m.hover(600, 300)
	if len(c.batch.dash) == 0 {
		t.Fatal("the test chart's crosshair has no dashes before the picking")
	}
	c.PickBarWith(BarPick{On: true, Line: true, DimRight: true})
	m.hover(601, 300)
	if len(c.batch.dash) != 0 {
		t.Errorf("%d crosshair dashes while picking", len(c.batch.dash))
	}
	if got := c.modeCursor(true); got != pointer.CursorNone {
		t.Errorf("the pointer is %v while picking, want none (the scissors are drawn)", got)
	}
	if c.pointerMode.drawn.Empty() {
		t.Error("no scissors drawn at the pointer")
	}
	f := &c.last
	want := "Re: " + scale.CrosshairTime(c.timeAt(f.cross), c.data.Time)
	if got := c.batch.pickTag; got != want {
		t.Errorf("the time label is %q, want %q", got, want)
	}
	// Off the plot there is neither.
	m.hover(float32(f.plot.Max.X+20), 300)
	if c.batch.pickTag != "" || !c.pointerMode.drawn.Empty() {
		t.Errorf("label %q and scissors %v on the price axis", c.batch.pickTag, c.pointerMode.drawn)
	}
	// With the picking over, the crosshair is back.
	c.PickBarWith(BarPick{})
	m.hover(600, 300)
	if len(c.batch.dash) == 0 || c.batch.pickTag != "" {
		t.Error("the crosshair didn't come back")
	}
}

// With a tool armed the pick still takes the click first: it picks, and puts no point.
func TestThePickTakesTheClickBeforeAnArmedTool(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	c.ArmTool("trend")
	c.PickBarWith(BarPick{On: true, Line: true, DimRight: true})
	m.hover(600, 300)
	m.click(600, 300)
	if _, ok := c.PickedBar(); !ok {
		t.Error("the click with a tool armed didn't pick")
	}
	if c.PickingBar() {
		t.Error("still picking after the click")
	}
}

// While picking the pointer is hidden whatever is armed, as the scissors are drawn in its place.
func TestThePickDrawsScissorsWithAToolArmed(t *testing.T) {
	m := newMouse(testChart())
	c := m.c
	c.ArmTool("trend")
	c.PickBarWith(BarPick{On: true, Line: true, DimRight: true})
	m.hover(600, 300)
	if c.pointerMode.drawn.Empty() {
		t.Error("no scissors with a tool armed, while the pointer is hidden")
	}
}

// The crosshair's "+" button isn't there while the charts pick, and a press where it was picks.
func TestPickingHidesThePlusButton(t *testing.T) {
	m := plusMouse(t)
	c := m.c
	m.hover(400, 300)
	if !c.plus.on {
		t.Fatal("the test chart has no plus button to start with")
	}
	c.PickBarWith(BarPick{On: true, Line: true, DimRight: true})
	m.hover(401, 300)
	if c.plus.on {
		t.Errorf("the plus button is at %v while picking", c.plus.box)
	}
}
