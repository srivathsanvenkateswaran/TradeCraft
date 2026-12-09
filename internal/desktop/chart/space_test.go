package chart

import (
	"math"
	"slices"
	"testing"

	"gioui.org/io/input"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/series"
)

// spaceOf lays c out once and gives the space of the frame it drew.
func spaceOf(t *testing.T, c *Chart) drawings.Space {
	t.Helper()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	sp, ok := c.space(&c.last)
	if !ok {
		t.Fatal("the chart has no space")
	}
	return sp
}

func near01(a, b float64) bool { return math.Abs(a-b) <= 0.01 }

// The ten last bars in view are where the space puts their times, and their middles go back to their times.
func TestSpaceMatchesTheBars(t *testing.T) {
	c := testChart()
	sp := spaceOf(t, c)
	f := &c.last
	for i := f.hi - 9; i <= f.hi; i++ {
		tm := float64(c.data.Bars[i].Time)
		if x, want := sp.X(tm), f.view.X(float64(i)); x != want {
			t.Errorf("bar %d: X is %v, want its middle %v", i, x, want)
		}
		if got := sp.Time(f.view.X(float64(i))); math.Abs(got-tm) > 1e-3 {
			t.Errorf("bar %d: Time of its middle is %v, want %v", i, got, tm)
		}
	}
	if got := sp.Size(); got.X != f.plotW || got.Y != f.plotH {
		t.Errorf("Size is %v, want %v × %v", got, f.plotW, f.plotH)
	}
	if sp.BarSpacing() != f.view.Spacing {
		t.Errorf("BarSpacing is %v, want %v", sp.BarSpacing(), f.view.Spacing)
	}
	if lo, hi := sp.Visible(); lo != f.lo || hi != f.hi {
		t.Errorf("Visible is %d to %d, want %d to %d", lo, hi, f.lo, f.hi)
	}
	if sp.MinMove() != f.minMove {
		t.Errorf("MinMove is %v, want %v", sp.MinMove(), f.minMove)
	}
	if b, ok := sp.Bar(f.hi); !ok || b != c.disp.bars[f.hi] {
		t.Errorf("Bar(%d) is %+v, %v", f.hi, b, ok)
	}
	if _, ok := sp.Bar(len(c.disp.bars)); ok {
		t.Error("a bar past the last")
	}
	if _, ok := sp.Bar(-1); ok {
		t.Error("a bar before the first")
	}
}

// Half way between two bars' times is half way between their middles, and two steps past the last bar two
// spacings right of it.
func TestSpaceBetweenAndPastBars(t *testing.T) {
	c := testChart()
	sp := spaceOf(t, c)
	f := &c.last
	i := f.hi - 5
	half := float64(c.data.Bars[i].Time+c.data.Bars[i+1].Time) / 2
	if x, want := sp.X(half), (f.view.X(float64(i))+f.view.X(float64(i+1)))/2; !near01(x, want) {
		t.Errorf("half way: X is %v, want %v", x, want)
	}
	last := len(c.data.Bars) - 1
	past := float64(c.data.Bars[last].Time + 2*3600)
	if x, want := sp.X(past), f.view.X(float64(last))+2*f.view.Spacing; !near01(x, want) {
		t.Errorf("two steps past the last bar: X is %v, want %v", x, want)
	}
	if got := sp.Time(f.view.X(float64(last + 2))); math.Abs(got-past) > 1e-3 {
		t.Errorf("Time two spacings past the last bar is %v, want %v", got, past)
	}
	before := float64(c.data.Bars[0].Time - 3*3600)
	if x, want := sp.X(before), f.view.X(-3); !near01(x, want) {
		t.Errorf("three steps before the first bar: X is %v, want %v", x, want)
	}
}

// The time zone moves the axis' labels and nothing else: a UTC time is at the same place with either shift.
func TestSpaceIgnoresTheTimeZone(t *testing.T) {
	at := func(shift int64) drawings.Space {
		c := New(shaper, Dark)
		c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(2000), Shift: shift, Time: scale.TimeFormat{TimeVisible: true}})
		return spaceOf(t, c)
	}
	utc, ist := at(0), at(19800)
	bars := testBars(2000)
	for _, tm := range []float64{float64(bars[1990].Time), float64(bars[1999].Time) + 1800, float64(bars[1999].Time + 5*3600)} {
		if a, b := utc.X(tm), ist.X(tm); a != b {
			t.Errorf("X(%v) is %v with no shift and %v with 19800", tm, a, b)
		}
	}
	if !slices.Equal(utc.Axis().Times, ist.Axis().Times) || ist.Axis().Times[0] != bars[0].Time {
		t.Error("the axis' times aren't the bars' UTC times")
	}
	if !slices.Equal(utc.Axis().Future, ist.Axis().Future) {
		t.Error("the bars to come have other UTC times with a shift")
	}
}

// Y and Price are each other's inverse in every mode of the price axis, and a higher price is higher on
// screen unless the scale is upside down.
func TestSpaceInEveryMode(t *testing.T) {
	for _, tc := range []struct {
		name     string
		mode     scale.Mode
		inverted bool
	}{{"regular", scale.Normal, false}, {"log", scale.Log, false}, {"percent", scale.Percent, false}, {"indexed", scale.Indexed, false}, {"inverted", scale.Normal, true}} {
		t.Run(tc.name, func(t *testing.T) {
			c := testChart()
			c.SetMode(tc.mode)
			c.SetInverted(tc.inverted)
			sp := spaceOf(t, c)
			h := sp.Size().Y
			for _, y := range []float64{1, h / 4, h / 2, 3 * h / 4, h - 1} {
				if got := sp.Y(sp.Price(y)); math.Abs(got-y) > 0.01 {
					t.Errorf("Y(Price(%v)) is %v", y, got)
				}
			}
			lo, hi := sp.Price(h*0.6), sp.Price(h*0.4)
			if above := sp.Y(hi+1) < sp.Y(hi); above == tc.inverted {
				t.Errorf("a higher price is above on screen: %v (prices %v to %v)", above, lo, hi)
			}
		})
	}
}

// On Renko the axis has the bricks' times and a bar is a brick.
func TestSpaceOnRenko(t *testing.T) {
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(2000)})
	c.SetType(Renko)
	sp := spaceOf(t, c)
	bricks := DisplayBars(Renko, testBars(2000))
	if len(bricks) == 0 || len(bricks) == 2000 {
		t.Fatalf("%d bricks", len(bricks))
	}
	times := sp.Axis().Times
	if len(times) != len(bricks) {
		t.Fatalf("%d times for %d bricks", len(times), len(bricks))
	}
	for i, b := range bricks {
		if times[i] != b.Time {
			t.Fatalf("time %d is %d, the brick's is %d", i, times[i], b.Time)
		}
	}
	if b, ok := sp.Bar(5); !ok || b != bricks[5] {
		t.Errorf("Bar(5) is %+v, the brick is %+v", b, bricks[5])
	}
	if len(sp.Axis().Future) != 0 {
		t.Error("Renko's bricks to come have times")
	}
}

// Heikin Ashi has the raw bars' times and prices of its own.
func TestSpaceOnHeikinAshi(t *testing.T) {
	c := New(shaper, Dark)
	raw := testBars(2000)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(2000)})
	c.SetType(HeikinAshi)
	sp := spaceOf(t, c)
	ha := DisplayBars(HeikinAshi, raw)
	times := sp.Axis().Times
	for i, b := range raw {
		if times[i] != b.Time {
			t.Fatalf("time %d is %d, the bar's is %d", i, times[i], b.Time)
		}
	}
	b, ok := sp.Bar(100)
	if !ok || b != ha[100] {
		t.Errorf("Bar(100) is %+v, Heikin Ashi's is %+v", b, ha[100])
	}
	if b.Open == raw[100].Open {
		t.Error("Bar(100) has the raw bar's open")
	}
}

// A point placed two steps past the last bar is on the second of the bars that come after it.
func TestAFuturePointLandsOnItsBar(t *testing.T) {
	c := testChart()
	sp := spaceOf(t, c)
	last := c.data.Bars[len(c.data.Bars)-1]
	at := float64(last.Time + 2*3600)
	before, want := sp.X(at), c.last.view.X(float64(len(c.disp.bars)+1))
	for k := int64(1); k <= 2; k++ {
		c.AppendBar(series.Candle{Time: last.Time + k*3600, Open: 100, High: 101, Low: 99, Close: 100}, nil)
	}
	sp = spaceOf(t, c)
	n := len(c.disp.bars)
	if x, want := sp.X(at), c.last.view.X(float64(n-1)); x != want {
		t.Errorf("X is %v, want the second new bar's middle %v", x, want)
	}
	if before != want {
		t.Errorf("before the bars came, X was %v, want two spacings past the last bar, %v", before, want)
	}
}

// Without bars there is no space: before SetSeries, with an empty series, and with a Renko that made no
// bricks.
func TestNoBarsNoSpace(t *testing.T) {
	none := func(name string, c *Chart) {
		t.Helper()
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		if _, ok := c.space(&c.last); ok {
			t.Errorf("%s: a space", name)
		}
	}
	none("before SetSeries", New(shaper, Dark))

	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h"})
	none("an empty series", c)

	flat := testBars(200)
	for i := range flat {
		flat[i].Open, flat[i].High, flat[i].Low, flat[i].Close = 100, 100, 100, 100
	}
	c = New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: flat})
	c.SetType(Renko)
	if len(c.disp.bars) != 0 {
		t.Fatalf("Renko made %d bricks of flat bars", len(c.disp.bars))
	}
	none("a Renko without bricks", c)
}

// A live bar's new price and a new bar are the space's in the next frame.
func TestSpaceFollowsLiveBars(t *testing.T) {
	c := testChart()
	spaceOf(t, c)
	last := c.data.Bars[len(c.data.Bars)-1]
	moved := last
	moved.Close, moved.High = last.Close+3, last.High+3
	c.UpdateLastBar(moved, nil)
	next := series.Candle{Time: last.Time + 3600, Open: 1, High: 2, Low: 0.5, Close: 1.5}
	c.AppendBar(next, nil)
	sp := spaceOf(t, c)
	times := sp.Axis().Times
	if n := len(times); n != 2001 || times[n-1] != next.Time || times[n-2] != last.Time {
		t.Fatalf("%d times ending %v", n, times[max(0, n-2):])
	}
	if b, _ := sp.Bar(1999); b != moved {
		t.Errorf("bar 1999 is %+v, want %+v", b, moved)
	}
	if b, _ := sp.Bar(2000); b != next {
		t.Errorf("bar 2000 is %+v, want %+v", b, next)
	}
	if a := sp.Axis(); a.Step != 3600 || a.Frame != 3600 {
		t.Errorf("Step %v and Frame %v, want 3600", a.Step, a.Frame)
	}
}

// The space reads a chart's numbers as the chart writes them, and the magnet takes the close on the types
// that draw only the close.
func TestSpaceTextAndCloses(t *testing.T) {
	c := testChart()
	c.SetMode(scale.Percent)
	sp := spaceOf(t, c)
	if got, want := sp.PriceText(-1234.5), "−1,234.50"; got != want {
		t.Errorf("PriceText is %q, want %q", got, want)
	}
	if got, want := sp.VolumeText(532380), "532.38 K"; got != want {
		t.Errorf("VolumeText is %q, want %q", got, want)
	}
	for _, typ := range Types {
		c.SetType(typ)
		sp := spaceOf(t, c)
		want := typ == Line || typ == LineMarkers || typ == StepLine || typ == Area || typ == Baseline || typ == Columns
		if sp.CloseOnly() != want {
			t.Errorf("%s: CloseOnly is %v", typ.ID(), sp.CloseOnly())
		}
	}
}

// The bars to come reach the latest point of the drawings, and a point too far for them leaves them out: then
// every time right of the last bar is mapped by the last two bars' distance.
func TestTheBarsToComeReachTheLatestPoint(t *testing.T) {
	c := testChart()
	sp := spaceOf(t, c)
	shown := len(sp.Axis().Future)
	if shown == 0 || len(c.future) != shown {
		t.Fatalf("%d bars to come in the space, %d on the time axis", shown, len(c.future))
	}
	last := c.data.Bars[len(c.data.Bars)-1].Time
	far := last + int64(shown+1000)*3600
	c.draw.reach = float64(far)
	sp = spaceOf(t, c)
	future := sp.Axis().Future
	if len(future) == 0 || future[len(future)-1] < far {
		t.Fatalf("the bars to come end at %v, before %d", future[len(future)-1:], far)
	}
	if !slices.Equal(future[:shown], sp.Axis().Future[:shown]) || future[0] != last+3600 {
		t.Error("the bars to come aren't the time axis'")
	}
	if x, want := sp.X(float64(far)), c.last.view.X(float64(len(c.disp.bars)-1+shown+1000)); !near01(x, want) {
		t.Errorf("X of the far point is %v, want %v", x, want)
	}

	c.draw.reach = float64(last + (maxFuture+10)*3600)
	if f := spaceOf(t, c).Axis().Future; f != nil {
		t.Errorf("%d bars to come for a point %d bars on", len(f), maxFuture+10)
	}
	c.draw.reach = 0
	if f := spaceOf(t, c).Axis().Future; len(f) != shown {
		t.Errorf("%d bars to come without a point, want %d", len(f), shown)
	}
}
