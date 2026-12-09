package chart

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"sync"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

var loadFixture = sync.OnceValues(fixture.Load)

// fixtureBars is a copy of the fixture's last n bars, so a test can change them.
func fixtureBars(t testing.TB, n int) []series.Candle {
	t.Helper()
	raw, err := loadFixture()
	if err != nil {
		t.Fatal(err)
	}
	return slices.Clone(raw[len(raw)-n:])
}

// typeChart is a chart of bars as typ that has drawn its first frame.
func typeChart(typ Type, bars []series.Candle) (*Chart, func()) {
	c := New(shaper, Dark)
	c.SetType(typ)
	c.SetSeries(&Data{Symbol: fixture.Symbol, Tf: fixture.Tf, Bars: bars, Shift: 19800, Time: scale.TimeFormat{TimeVisible: true}})
	var r input.Router
	var ops op.Ops
	frame := func() { layoutFrame(c, &r, &ops) }
	frame()
	return c, frame
}

func TestTypesMatchChartJS(t *testing.T) {
	want := []struct {
		typ       Type
		id, name  string
		priceOnly bool
	}{
		{Candles, "candles", "Candles", false},
		{HollowCandles, "hollow", "Hollow candles", false},
		{Bars, "bars", "Bars", false},
		{HeikinAshi, "heikin", "Heikin Ashi", false},
		{Line, "line", "Line", false},
		{LineMarkers, "linemarkers", "Line with markers", false},
		{StepLine, "step", "Step line", false},
		{Area, "area", "Area", false},
		{Baseline, "baseline", "Baseline", false},
		{Columns, "columns", "Columns", false},
		{Renko, "renko", "Renko", true},
		{LineBreak, "linebreak", "Line break", true},
		{RangeBars, "range", "Range bars", false},
		{Kagi, "kagi", "Kagi", true},
		{PointFigure, "pnf", "Point & figure", true},
	}
	if len(Types) != len(want) {
		t.Fatalf("%d types", len(Types))
	}
	for i, w := range want {
		if typ := Types[i]; typ != w.typ || typ.ID() != w.id || typ.Name() != w.name || typ.PriceOnly() != w.priceOnly {
			t.Errorf("type %d: %v %q %q price only %v, want %+v", i, typ, typ.ID(), typ.Name(), typ.PriceOnly(), w)
		}
		if got, ok := ParseType(w.id); !ok || got != w.typ {
			t.Errorf("ParseType(%q) = %v %v", w.id, got, ok)
		}
	}
	for _, id := range []string{"", "Candles", "nope"} {
		if _, ok := ParseType(id); ok {
			t.Errorf("ParseType(%q) is ok", id)
		}
	}
}

func TestDisplayPerType(t *testing.T) {
	raw := fixtureBars(t, 3000)
	const shift = 19800
	renko, brick := series.Renko(raw, 0)
	ranges, size := series.RangeBars(raw, 0)
	pts, reversal := series.Kagi(raw, 0)
	cols, box := series.PointFigure(raw, 0, 3)
	for _, typ := range Types {
		d := buildDisplay(typ, raw, shift)
		want, wantBox := raw, 0.0
		switch typ {
		case HeikinAshi:
			want = series.HeikinAshi(raw)
		case Renko:
			want, wantBox = renko, brick
		case LineBreak:
			want = series.LineBreak(raw, 3)
		case RangeBars:
			want, wantBox = ranges, size
		case Kagi:
			want, wantBox = nil, reversal
			for _, p := range pts {
				want = append(want, series.Candle{Time: p.Time, Open: p.Value, High: p.Value, Low: p.Value, Close: p.Value})
			}
		case PointFigure:
			want, wantBox = series.PFCandles(cols), box
		}
		if d.typ != typ || len(want) == 0 || !slices.Equal(d.bars, want) || d.box != wantBox {
			t.Errorf("%s: %d bars, box %v, want %d bars, box %v", typ.ID(), len(d.bars), d.box, len(want), wantBox)
			continue
		}
		if !slices.Equal(DisplayBars(typ, raw), want) {
			t.Errorf("%s: DisplayBars differs from the display", typ.ID())
		}
		if len(d.times) != len(want) {
			t.Fatalf("%s: %d times", typ.ID(), len(d.times))
		}
		for i, b := range want {
			if d.times[i] != b.Time+shift {
				t.Fatalf("%s: time %d is %d, want %d", typ.ID(), i, d.times[i], b.Time+shift)
			}
		}
		if typ == Kagi {
			for i, p := range pts {
				if d.yang[i] != p.Yang || d.up(i) != p.Yang {
					t.Fatalf("kagi: yang %d", i)
				}
			}
		} else if d.yang != nil {
			t.Errorf("%s has yang", typ.ID())
		}
		if typ == PointFigure != slices.Equal(d.cols, cols) {
			t.Errorf("%s: %d columns", typ.ID(), len(d.cols))
		}
	}
}

func TestSpanPerType(t *testing.T) {
	bar := series.Candle{Open: 40, High: 60, Low: 30, Close: 50}
	for _, typ := range Types {
		d := display{typ: typ, bars: []series.Candle{bar}}
		lo, hi := 30.0, 60.0
		switch typ {
		case Line, LineMarkers, StepLine, Area, Baseline, Kagi:
			lo, hi = 50, 50
		case Columns:
			lo, hi = 0, 50
		case PointFigure:
			d.bars[0] = series.Candle{Open: 30, High: 60, Low: 30, Close: 60}
			d.cols = []series.PFColumn{{Up: true, Lo: 30, Hi: 60, Boxes: 16}}
			d.box = 2
			lo, hi = 29, 61
		}
		if l, h := d.span(0); l != lo || h != hi {
			t.Errorf("%s: span %v..%v, want %v..%v", typ.ID(), l, h, lo, hi)
		}
	}
	d := display{typ: Columns, bars: []series.Candle{{Close: -50}}}
	if l, h := d.span(0); l != -50 || h != 0 {
		t.Errorf("column of -50: span %v..%v", l, h)
	}
}

// The frame's price scale is fitted to the spans, not to the highs and lows.
func TestAutoscaleUsesTheDisplaySpan(t *testing.T) {
	for _, typ := range Types {
		c, _ := typeChart(typ, fixtureBars(t, 3000))
		f, ok := c.compute(c.gtx())
		if !ok {
			t.Fatalf("%s: no frame", typ.ID())
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for i := f.lo; i <= f.hi; i++ {
			l, h := c.disp.span(i)
			lo, hi = min(lo, l), max(hi, h)
		}
		if f.ps.Min != lo || f.ps.Max != hi {
			t.Errorf("%s: scale %v..%v, want %v..%v", typ.ID(), f.ps.Min, f.ps.Max, lo, hi)
		}
	}
}

// Point & figure has the colour of the column as it is drawn, also when that is a single box.
func TestPointFigureColour(t *testing.T) {
	cols := []series.PFColumn{{Lo: 10, Hi: 10, Boxes: 1}, {Up: true, Lo: 11, Hi: 13, Boxes: 3}, {Lo: 10, Hi: 12, Boxes: 3}}
	d := display{typ: PointFigure, cols: cols, bars: series.PFCandles(cols), box: 1}
	for i, c := range cols {
		if d.up(i) != c.Up {
			t.Errorf("column %d: up is %v", i, d.up(i))
		}
	}
}

func TestHollowAndColumnColoursUseThePreviousClose(t *testing.T) {
	bars := []series.Candle{
		{Open: 10, Close: 9},  // first bar: against its own open
		{Open: 12, Close: 11}, // closed down, above the previous close
		{Open: 9, Close: 10},  // closed up, below the previous close
		{Open: 11, Close: 10}, // same close as before
	}
	for typ, want := range map[Type][]bool{
		HollowCandles: {false, true, false, true},
		Columns:       {false, true, false, true},
		Candles:       {false, false, true, false},
	} {
		d := buildDisplay(typ, bars, 0)
		for i, w := range want {
			if d.up(i) != w {
				t.Errorf("%s: up(%d) = %v", typ.ID(), i, d.up(i))
			}
		}
	}
}

// After a bar without a close, hollow candles compare with the last one that has one.
func TestHollowColourSkipsBarsWithoutAClose(t *testing.T) {
	d := buildDisplay(HollowCandles, []series.Candle{
		{Open: nan, Close: nan},
		{Open: 10, Close: 9}, // nothing before it: against its own open
		{Open: 10, Close: nan},
		{Open: 10, Close: math.Inf(1)},
		{Open: 12, Close: 11}, // above 9
		{Open: 12, Close: nan},
		{Open: 9, Close: 10}, // below 11
	}, 0)
	for i, want := range map[int]bool{1: false, 4: true, 6: false} {
		if d.up(i) != want {
			t.Errorf("up(%d) = %v", i, d.up(i))
		}
	}
}

// A bar that isn't drawn because one of its prices isn't a number doesn't stretch the price scale with
// the others, and what isn't a number never gets into it. The types that show one price need only that.
func TestAutoscaleIgnoresBrokenBars(t *testing.T) {
	all := fixtureBars(t, 400)
	for _, typ := range []Type{Candles, HollowCandles, Bars, HeikinAshi, Line, LineMarkers, StepLine, Area, Baseline, Columns} {
		c, _ := typeChart(typ, slices.Clone(all))
		f, _ := c.compute(c.gtx())
		// HeikinAshi has no prices from the first broken bar on, so it is the last one that is.
		at := f.hi
		whole := c.disp
		far := all[at]
		far.Open, far.High, far.Low, far.Close = 1e5, 3e5, 10, 1e5
		for k, b := range brokenBars(far) {
			bars := slices.Clone(all)
			bars[at] = b
			c, _ := typeChart(typ, bars)
			g, ok := c.compute(c.gtx())
			lo, hi := math.Inf(1), math.Inf(-1)
			for i := g.lo; i < at; i++ {
				l, h := whole.span(i)
				lo, hi = min(lo, l), max(hi, h)
			}
			wantLo, wantHi := lo, hi
			switch typ {
			case Candles, HollowCandles, Bars, HeikinAshi:
			default:
				if finite(b.Close) {
					wantLo, wantHi = min(lo, b.Close), max(hi, b.Close)
				}
			}
			if !ok || g.hi != at || g.ps.Min != wantLo || g.ps.Max != wantHi {
				t.Errorf("%s, broken in way %d: frame %v of bars %d to %d with a scale of %v to %v, want %v to %v", typ.ID(), k, ok, g.lo, g.hi, g.ps.Min, g.ps.Max, wantLo, wantHi)
			}
		}
	}
}

func TestVolumeHiddenForPriceOnly(t *testing.T) {
	for _, typ := range Types {
		c, frame := typeChart(typ, fixtureBars(t, 3000))
		f, ok := c.compute(c.gtx())
		if !ok {
			t.Fatalf("%s: no frame", typ.ID())
		}
		drawn := len(c.batch.upVol) + len(c.batch.downVol)
		if typ.PriceOnly() {
			if f.volume || f.vs != (scale.PriceScale{}) || drawn != 0 {
				t.Errorf("%s has volume: scale %+v, %d columns", typ.ID(), f.vs, drawn)
			}
			continue
		}
		vmax := 0.0
		for i := f.lo; i <= f.hi; i++ {
			vmax = max(vmax, c.disp.bars[i].Volume)
		}
		if !f.volume || vmax == 0 || f.vs.Max != vmax || drawn != f.dhi-f.dlo+1 {
			t.Errorf("%s: volume %v up to %v, want up to %v; %d columns", typ.ID(), f.volume, f.vs.Max, vmax, drawn)
		}
		c.ShowVolume = false
		frame()
		if f, _ := c.compute(c.gtx()); f.volume || len(c.batch.upVol)+len(c.batch.downVol) != 0 {
			t.Errorf("%s shows volume with ShowVolume off", typ.ID())
		}
	}
}

// Another type with a bar for each raw bar leaves the view where it is.
func TestSetTypeKeepsTheView(t *testing.T) {
	c, frame := typeChart(Candles, fixtureBars(t, 3000))
	c.Pan(3000)
	c.ZoomAt(300, 4)
	frame()
	v := c.view
	for _, typ := range []Type{Line, HeikinAshi, Columns, Candles} {
		c.SetType(typ)
		if frame(); c.view.Spacing != v.Spacing || c.view.RightOffset != v.RightOffset {
			t.Errorf("%s: the view is %+v, was %+v", typ.ID(), c.view, v)
		}
	}
}

func TestSetTypeResetsTheView(t *testing.T) {
	c, frame := typeChart(Candles, fixtureBars(t, 3000))
	c.Pan(3000)
	ver := c.dataVer
	c.SetType(Renko)
	if c.Type() != Renko || c.dataVer == ver {
		t.Fatalf("type %v, version %d -> %d", c.Type(), ver, c.dataVer)
	}
	frame()
	n := len(c.disp.bars)
	if n == 3000 || n <= 160 {
		t.Fatalf("%d bricks", n)
	}
	isHome(t, c, "Renko")
	// The type stays for the next symbol.
	c.SetSeries(&Data{Bars: fixtureBars(t, 2000)})
	if want, _ := series.Renko(fixtureBars(t, 2000), 0); c.Type() != Renko || !slices.Equal(c.disp.bars, want) {
		t.Fatal("a new series lost the type")
	}
}

// An overlay is drawn only when it has a value for every display bar.
func TestLinesOfAnotherLengthAreSkippedInTheDisplay(t *testing.T) {
	c, frame := typeChart(Candles, fixtureBars(t, 3000))
	far := make([]float64, 3000)
	for i := range far {
		far[i] = 1e7
	}
	c.SetLines([]Overlay{{Label: "far", Width: 1, Values: far}})
	if f, _ := c.compute(c.gtx()); f.ps.Max != 1e7 {
		t.Fatalf("the line isn't on the scale: %v", f.ps.Max)
	}
	c.SetType(Renko)
	frame()
	if f, _ := c.compute(c.gtx()); f.ps.Max >= 1e7 {
		t.Fatal("a line with a value per candle is on the Renko scale")
	}
	c.SetLines([]Overlay{{Label: "far", Width: 1, Values: far[:len(c.disp.bars)]}})
	frame()
	if f, _ := c.compute(c.gtx()); f.ps.Max != 1e7 {
		t.Fatal("a line with a value per brick isn't on the Renko scale")
	}
}

// Renko, line break, range bars, Kagi and point & figure have no bars at even times, so a day with room has its label
// whatever the hours and days beside it have: no 13:00, 14:00 and 12:00 without the days between them.
func TestUnevenBarsLabelTheBiggestBoundaries(t *testing.T) {
	for _, typ := range []Type{Renko, LineBreak, RangeBars, Kagi, PointFigure} {
		c, frame := typeChart(typ, fixtureBars(t, 2000))
		check := func(when string) {
			t.Helper()
			for _, spacing := range []float64{2, 6, 20, 60, 100} {
				marks := map[int]scale.Weight{}
				for _, m := range c.marks.Build(spacing, c.disp.times) {
					marks[m.Index] = m.Weight
				}
				for i, w := range c.weights {
					if _, ok := marks[i]; ok || w < scale.Minute1 {
						continue
					}
					near := false
					for j := range int(math.Ceil(51.4 / spacing)) {
						near = near || marks[i-j] >= w || marks[i+j] >= w
					}
					if !near {
						t.Errorf("%v, %s: bar %d of %d, of weight %d, has no label at %v px, and nothing as big is near it", typ.Name(), when, i, len(c.weights), w, spacing)
						break
					}
				}
			}
		}
		check("loaded")
		woke := make(chan struct{}, 1)
		c.Wake = func() { woke <- struct{}{} }
		last := c.data.Bars[len(c.data.Bars)-1]
		last.Close *= 1.1
		last.High = max(last.High, last.Close)
		c.UpdateLastBar(last, nil)
		frame()
		<-woke
		frame()
		check("made again")
		c.Close()
	}
}

// checkMarks checks the weights and time marks against ones made from the display's times.
func checkMarks(t *testing.T, c *Chart) {
	t.Helper()
	n := len(c.disp.bars)
	if len(c.disp.times) != n || len(c.weights) != n+len(c.future) || c.view.N != n {
		t.Fatalf("%d bars, %d times, %d weights with %d bars to come, view of %d", n, len(c.disp.times), len(c.weights), len(c.future), c.view.N)
	}
	times := slices.Concat(c.disp.times, c.future)
	if !slices.IsSorted(times) {
		t.Fatal("the bars to come aren't after the last one")
	}
	want := make([]scale.Weight, len(times))
	scale.FillWeights(times, want, 0)
	if n > 0 && !slices.Equal(c.weights[1:], want[1:]) {
		t.Fatal("weights don't match the times")
	}
	tm := scale.TickMarks{Uneven: !c.disp.typ.perRawBar()}
	tm.SetPoints(c.weights, 0)
	marks := c.marks.Build(c.view.Spacing, times)
	if !slices.Equal(marks, tm.Build(c.view.Spacing, times)) {
		t.Fatal("marks don't match the weights")
	}
	for _, m := range marks {
		if m.Weight == 0 || m.Index >= len(times) {
			t.Fatalf("mark %+v of %d bars", m, len(times))
		}
	}
}

// checkSpot checks that the view still starts at time at: at that bar, or, if the update did
// away with it, at the bar nearest in time.
func checkSpot(t *testing.T, c *Chart, at int64, exact bool) {
	t.Helper()
	lo, _ := c.view.Visible()
	got := c.disp.times[lo]
	if exact && got != at {
		t.Fatalf("first visible bar moved by %d s", got-at)
	}
	dist := func(x int64) int64 { return max(x-at, at-x) }
	for _, x := range c.disp.times {
		if dist(x) < dist(got) {
			t.Fatalf("first visible bar is %d s from where it was, and there is one %d s away", got-at, x-at)
		}
	}
}

func TestUpdatesOnTransformedTypesKeepTheView(t *testing.T) {
	// scrolledBack is a chart panned 300 dp back, and its first visible bar's time.
	scrolledBack := func(t *testing.T, typ Type) (*Chart, func(), int64) {
		c, frame := typeChart(typ, fixtureBars(t, 50000))
		c.Pan(300)
		frame()
		lo, hi := c.view.Visible()
		if lo == 0 || hi >= len(c.disp.bars)-1 {
			t.Fatalf("visible %d..%d of %d", lo, hi, len(c.disp.bars))
		}
		return c, frame, c.disp.times[lo]
	}
	last := func(c *Chart) series.Candle { return c.data.Bars[len(c.data.Bars)-1] }

	t.Run("a Renko update adds bricks, then takes them away", func(t *testing.T) {
		c, frame, at := scrolledBack(t, Renko)
		was, n, spacing := last(c), len(c.disp.bars), c.view.Spacing
		b := was
		b.Close = c.disp.bars[n-1].High + 2*c.disp.box // the high stays, so the box does too
		ver := c.dataVer
		c.UpdateLastBar(b, nil)
		if len(c.disp.bars) <= n || c.dataVer == ver {
			t.Fatalf("%d bricks -> %d, version %d -> %d", n, len(c.disp.bars), ver, c.dataVer)
		}
		frame()
		checkSpot(t, c, at, true)
		checkMarks(t, c)
		c.UpdateLastBar(was, nil)
		if len(c.disp.bars) != n {
			t.Fatalf("%d bricks after falling back, want %d", len(c.disp.bars), n)
		}
		frame()
		checkSpot(t, c, at, true)
		checkMarks(t, c)
		if c.view.Spacing != spacing {
			t.Fatalf("spacing %v -> %v", spacing, c.view.Spacing)
		}
	})

	t.Run("AppendBar on Kagi", func(t *testing.T) {
		c, frame, at := scrolledBack(t, Kagi)
		n, reversal := len(c.disp.bars), c.disp.box
		// A turn: the new bar moves a reversal and a bit against the line, with the true range
		// of the bar that leaves the average, so the reversal stays.
		raw := c.data.Bars
		k := len(raw) - 14
		tr := max(raw[k].High-raw[k].Low, math.Abs(raw[k].High-raw[k-1].Close), math.Abs(raw[k].Low-raw[k-1].Close))
		p := last(c).Close
		b := series.Candle{Time: last(c).Time + 3600, Open: p, High: p + tr/2, Low: p - tr/2, Close: c.disp.bars[n-1].Close - 1.5*reversal}
		if c.disp.bars[n-1].Close < c.disp.bars[n-2].Close {
			b.Close = c.disp.bars[n-1].Close + 1.5*reversal
		}
		c.AppendBar(b, nil)
		if math.Abs(c.disp.box-reversal) > 1e-9*reversal || len(c.disp.bars) != n+1 {
			t.Fatalf("reversal %v -> %v, %d points -> %d", reversal, c.disp.box, n, len(c.disp.bars))
		}
		frame()
		checkSpot(t, c, at, true)
		checkMarks(t, c)
	})

	// A new high changes the default size, and that rebuilds every bar back to the first: the
	// number of bars before the view changes too. The view stays at its time, and a long run of
	// updates doesn't walk it away.
	for _, typ := range []Type{HeikinAshi, Renko, LineBreak, RangeBars, Kagi, PointFigure} {
		t.Run("new sizes on "+typ.ID(), func(t *testing.T) {
			c, frame, at := scrolledBack(t, typ)
			n := len(c.disp.bars)
			for i := range 60 {
				b := last(c)
				if i%10 == 9 {
					b = series.Candle{Time: b.Time + 3600, Open: b.Close, High: b.Close, Low: b.Close, Close: b.Close, Volume: 1}
				}
				b.Close *= 1 + 0.004*math.Sin(float64(i))
				b.High, b.Low = max(b.High, b.Close), min(b.Low, b.Close)
				c.UpdateLastBar(b, nil)
				frame()
				if _, hi := c.view.Visible(); hi == len(c.disp.bars)-1 {
					t.Fatalf("update %d: the view is at the last bar", i)
				}
				checkSpot(t, c, at, typ == HeikinAshi || typ == LineBreak)
				checkMarks(t, c)
			}
			if typ != LineBreak && len(c.disp.bars) == n {
				t.Fatal("nothing changed")
			}
		})
	}

	t.Run("at the last bar the view follows", func(t *testing.T) {
		c, frame := typeChart(Renko, fixtureBars(t, 3000))
		ro := c.view.RightOffset
		was := last(c)
		b := was
		b.Close += 5 * c.disp.box
		for _, u := range []series.Candle{b, was} {
			c.UpdateLastBar(u, nil)
			frame()
			if _, hi := c.view.Visible(); hi != len(c.disp.bars)-1 || c.view.RightOffset != ro {
				t.Fatalf("visible up to %d of %d, right offset %v -> %v", hi, len(c.disp.bars), ro, c.view.RightOffset)
			}
			checkMarks(t, c)
		}
	})
}

// sizedTypes are the types whose default size comes from the last raw bars.
var sizedTypes = []Type{Renko, RangeBars, Kagi, PointFigure}

// A larger box leaves fewer bars after the visible ones, which can bring the last bar on screen.
// That isn't the user going to the live edge: the view stays held, whatever the window's width
// does meanwhile, and is back where it was when the box is.
func TestUpdatesHoldTheViewWhenTheLastBarComesIntoView(t *testing.T) {
	for _, typ := range sizedTypes {
		for _, resize := range []bool{false, true} {
			name := typ.ID()
			if resize {
				name += " with a resize"
			}
			t.Run(name, func(t *testing.T) {
				c, frame := typeChart(typ, fixtureBars(t, 50000))
				c.Pan(300)
				frame()
				lo, _ := c.view.Visible()
				at, ro := c.disp.times[lo], c.view.RightOffset
				lastShows := func() bool {
					_, hi := c.view.Visible()
					return hi == len(c.disp.bars)-1
				}
				if lastShows() {
					t.Fatal("not scrolled back")
				}
				was := c.data.Bars[49999]
				spike := was
				for i := 0; !lastShows(); i++ {
					if i == 50 {
						t.Fatal("the last bar never shows")
					}
					spike.High += 2 * c.disp.box
					c.UpdateLastBar(spike, nil)
					frame()
				}
				if resize {
					gtx := c.gtx()
					gtx.Constraints.Max.X = 250 // the space after the last bar has to shrink
					c.compute(gtx)
					frame()
				}
				spike.High += c.disp.box
				c.UpdateLastBar(spike, nil)
				frame()
				c.UpdateLastBar(was, nil)
				frame()
				if lo, _ := c.view.Visible(); c.disp.times[lo] != at || math.Abs(c.view.RightOffset-ro) > 1e-6 {
					t.Fatalf("first visible bar moved by %d s, right offset %v -> %v", c.disp.times[lo]-at, ro, c.view.RightOffset)
				}

				// A pan further back is held at the new place.
				c.Pan(100)
				frame()
				lo, _ = c.view.Visible()
				at = c.disp.times[lo]
				c.UpdateLastBar(spike, nil)
				frame()
				c.UpdateLastBar(was, nil)
				frame()
				if lo, _ := c.view.Visible(); c.disp.times[lo] != at {
					t.Fatalf("after a pan, the first visible bar moved by %d s", c.disp.times[lo]-at)
				}

				// The user going back to the live edge is followed again.
				c.Pan(-5000)
				c.Pan(700)
				frame()
				if !lastShows() {
					t.Fatal("not at the live edge")
				}
				ro = c.view.RightOffset
				for _, b := range []series.Candle{spike, was} {
					n := len(c.disp.bars)
					c.UpdateLastBar(b, nil)
					frame()
					if len(c.disp.bars) == n || !lastShows() || c.view.RightOffset != ro {
						t.Fatalf("%d bars -> %d, last shows %v, right offset %v -> %v", n, len(c.disp.bars), lastShows(), ro, c.view.RightOffset)
					}
				}
			})
		}
	}
}

// Two days of real hourly bars arriving, from 30 places in the fixture: the view never leaves the
// time it was scrolled back to.
func TestUpdatesWithRealBarsHoldTheView(t *testing.T) {
	all := fixtureBars(t, 50000)
	for _, typ := range sizedTypes {
		lost := 0
		for start := 20000; start < 50000; start += 1000 {
			c, frame := typeChart(typ, slices.Clone(all[:start]))
			c.Pan(300)
			frame()
			lo, hi := c.view.Visible()
			if hi == len(c.disp.bars)-1 {
				t.Fatalf("%s from %d: not scrolled back", typ.ID(), start)
			}
			at := c.disp.times[lo]
			for _, b := range all[start : start+48] {
				c.AppendBar(b, nil)
				frame()
			}
			// The bar nearest to that time is still the first visible one, give or take a bar
			// when the price axis changed its width.
			near := 0
			for i, x := range c.disp.times {
				if max(x-at, at-x) < max(c.disp.times[near]-at, at-c.disp.times[near]) {
					near = i
				}
			}
			if lo, _ := c.view.Visible(); max(lo-near, near-lo) > 2 {
				lost++
			}
		}
		if lost > 0 {
			t.Errorf("%s: lost the view in %d of 30 replays", typ.ID(), lost)
		}
	}
}

func TestIndexAtNeedsALaidOutDisplay(t *testing.T) {
	c, frame := typeChart(Renko, []series.Candle{{Time: 1700000000}, {Time: 1700003600}})
	if len(c.disp.bars) != 0 {
		t.Fatalf("%d bricks", len(c.disp.bars))
	}
	for i := range 5 {
		p := float64(100 + 20*(i%2))
		c.AppendBar(series.Candle{Time: 1700007200 + int64(i)*3600, Open: p, High: p + 1, Low: p - 1, Close: p}, nil)
	}
	if len(c.disp.bars) == 0 {
		t.Fatal("no bricks")
	}
	if x := c.IndexAt(300); !math.IsNaN(x) {
		t.Fatalf("index %v before the bricks are laid out", x)
	}
	frame()
	if x := c.IndexAt(300); math.IsNaN(x) || math.IsInf(x, 0) {
		t.Fatalf("index %v", x)
	}
}

// After any update, the display is what building it from the raw bars gives.
func TestUpdatesGiveTheSameDisplayAsARebuild(t *testing.T) {
	for _, typ := range Types {
		all := fixtureBars(t, 400)
		c, frame := typeChart(typ, slices.Clone(all[:1]))
		for i, b := range all[1:] {
			forming := b
			forming.Close, forming.High, forming.Low = b.Open, b.Open, b.Open
			c.AppendBar(forming, nil)
			c.UpdateLastBar(b, nil)
			if i%50 == 0 {
				frame()
			}
			if want := buildDisplay(typ, all[:i+2], 19800); !reflect.DeepEqual(normal(c.disp), normal(want)) {
				t.Fatalf("%s: display after %d bars differs from a rebuild", typ.ID(), i+2)
			}
		}
		frame()
		checkMarks(t, c)
	}
}

// Polling for live data gives the last few bars again each time, the forming one among them and maybe a
// new one. They go where they belong, and the chart is the one a new series with the same bars gives.
func TestReplayedBars(t *testing.T) {
	const n, replayed = 2000, 5
	all := fixtureBars(t, n+1)
	old := slices.Clone(all[:n]) // the last bars as they were before
	for i := n - replayed; i < n; i++ {
		b := &old[i]
		b.Close = b.Open * (1 + 0.01*float64(i%3-1))
		b.High, b.Low, b.Volume = max(b.Open, b.Close)*1.002, min(b.Open, b.Close)*0.998, b.Volume/2
	}
	for _, typ := range Types {
		for _, pan := range []float64{0, 300} {
			for _, way := range []struct {
				name string
				put  func(c *Chart, b series.Candle)
			}{
				{"UpdateLastBar", func(c *Chart, b series.Candle) { c.UpdateLastBar(b, nil) }},
				{"AppendBar", func(c *Chart, b series.Candle) { c.AppendBar(b, nil) }},
			} {
				t.Run(fmt.Sprintf("%s panned %v %s", typ.ID(), pan, way.name), func(t *testing.T) {
					c, frame := typeChart(typ, slices.Clone(old))
					c.Pan(pan)
					frame()
					lo, hi := c.view.Visible()
					if live := hi == len(c.disp.bars)-1; live != (pan == 0) {
						t.Fatalf("visible %d..%d of %d", lo, hi, len(c.disp.bars))
					}
					at, right := c.disp.times[lo], c.view.RightOffset
					raw := slices.Clone(old)
					for _, end := range []int{n, n, n + 1} { // the same bars twice, then a new one
						for i := end - replayed; i < end; i++ {
							builds := c.bodyBuilds
							way.put(c, all[i])
							raw = append(raw[:i], append([]series.Candle{all[i]}, raw[min(i+1, len(raw)):]...)...)
							if !slices.Equal(c.data.Bars, raw) {
								t.Fatalf("%d bars after bar %d of %d, want %d", len(c.data.Bars), i, end, len(raw))
							}
							if want := buildDisplay(typ, raw, 19800); !reflect.DeepEqual(normal(c.disp), normal(want)) {
								t.Fatalf("after bar %d of %d the display differs from a rebuild", i, end)
							}
							frame()
							if c.bodyBuilds == builds {
								t.Fatalf("bar %d of %d didn't draw the body again", i, end)
							}
							checkMarks(t, c)
							if pan != 0 {
								checkSpot(t, c, at, typ.perRawBar() || typ == LineBreak)
							} else if c.view.RightOffset != right {
								t.Fatalf("right offset %v -> %v", right, c.view.RightOffset)
							}
						}
						body := dump(&c.body)
						c.bodyOK, c.lastOK = false, false
						frame()
						if dump(&c.body).sum != body.sum {
							t.Fatal("the cached body isn't what a new one draws")
						}

						want, _ := typeChart(typ, slices.Clone(all[:end]))
						if !reflect.DeepEqual(c.disp, want.disp) || !slices.Equal(c.weights[1:len(c.disp.times)], want.weights[1:len(want.disp.times)]) {
							t.Fatal("not what a new series gives")
						}
						if pan != 0 {
							continue
						}
						c.ResetView()
						want.axisW, want.lastOK = c.axisW, false
						want.ResetView()
						for _, c := range []*Chart{c, want} {
							var r input.Router
							var ops op.Ops
							layoutFrame(c, &r, &ops)
						}
						if c.view != want.view || dump(&c.body).sum != dump(&want.body).sum {
							t.Fatal("it looks different than a new series")
						}
					}
				})
			}
		}
	}
}

// A bar that is older than the last one and isn't there is ignored: live data can't fill gaps.
func TestUnknownOldBarsAreIgnored(t *testing.T) {
	for _, typ := range Types {
		bars := fixtureBars(t, 2000)
		gone := bars[1997]
		bars = slices.Delete(bars, 1997, 1998)
		c, frame := typeChart(typ, slices.Clone(bars))
		lines := []Overlay{{Values: constant(len(c.disp.bars), 45000)}}
		c.SetLines(lines)
		frame()
		ver, view, builds := c.dataVer, c.view, c.bodyBuilds
		first := bars[0]
		first.Time -= 3600
		between := bars[1998]
		between.Time--
		for _, b := range []series.Candle{gone, first, between} {
			c.UpdateLastBar(b, []float64{1})
			c.AppendBar(b, []float64{1})
		}
		frame()
		if !slices.Equal(c.data.Bars, bars) || len(lines[0].Values) != len(c.disp.bars) || slices.Contains(lines[0].Values, 1) {
			t.Errorf("%s: %d bars and %d values of a line, want %d and %d", typ.ID(), len(c.data.Bars), len(c.data.Lines[0].Values), len(bars), len(c.disp.bars))
		}
		if c.dataVer != ver || c.view != view || c.bodyBuilds != builds {
			t.Errorf("%s: it drew the body again", typ.ID())
		}
	}
}

// A replayed bar's line values replace its own, for the types that have one for each raw bar. Without
// values the old ones stay.
func TestReplayedBarsUpdateTheirLineValues(t *testing.T) {
	for _, typ := range []Type{Line, HeikinAshi, Renko} {
		c, _ := typeChart(typ, fixtureBars(t, 2000))
		n := len(c.disp.bars)
		c.SetLines([]Overlay{{Values: make([]float64, n)}, {Values: make([]float64, n)}})
		c.UpdateLastBar(c.data.Bars[1997], []float64{7})
		c.AppendBar(c.data.Bars[1998], []float64{8, 9})
		c.UpdateLastBar(c.data.Bars[1998], nil)
		want := [2][]float64{make([]float64, n), make([]float64, n)}
		if typ != Renko {
			want[0][1997], want[0][1998], want[1][1998] = 7, 8, 9
		}
		for i, l := range c.data.Lines {
			if !slices.Equal(l.Values, want[i]) {
				t.Errorf("%s: line %d has %d values, the last ones %v", typ.ID(), i, len(l.Values), l.Values[len(l.Values)-3:])
			}
		}
	}
}

// normal is d with nil for empty slices.
func normal(d display) display {
	if len(d.bars) == 0 {
		d.bars, d.times, d.yang, d.cols = nil, nil, nil, nil
	}
	return d
}

func TestUpdatesMoveLinesOnlyWithOneValuePerRawBar(t *testing.T) {
	for _, typ := range []Type{Line, HeikinAshi, Renko} {
		c, _ := typeChart(typ, fixtureBars(t, 3000))
		n := len(c.disp.bars)
		c.SetLines([]Overlay{{Values: make([]float64, n)}})
		b := c.data.Bars[2999]
		b.Time += 3600
		c.AppendBar(b, []float64{42})
		c.UpdateLastBar(b, []float64{43})
		got := c.data.Lines[0].Values
		if typ == Renko {
			if len(got) != n || got[n-1] != 0 {
				t.Errorf("renko: %d values, last %v", len(got), got[len(got)-1])
			}
		} else if len(got) != n+1 || got[n] != 43 {
			t.Errorf("%s: %d values, last %v", typ.ID(), len(got), got[len(got)-1])
		}
	}
}

// The transforms give no bars when the size can't be stepped through. The chart is then empty
// and stays usable.
func TestEmptyDisplayIsSafe(t *testing.T) {
	zeros := make([]series.Candle, 50)
	for i := range zeros {
		zeros[i].Time = 1700000000 + int64(i)*3600
	}
	finite := func(t *testing.T, c *Chart) {
		t.Helper()
		f, ok := c.compute(c.gtx())
		if !ok {
			t.Fatal("no frame")
		}
		for _, v := range []float64{f.ps.Min, f.ps.Max, c.view.Spacing, c.view.RightOffset, c.view.X(0)} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("scale %+v, view %+v", f.ps, c.view)
			}
		}
	}
	// poke does everything a user can do to an empty chart.
	poke := func(t *testing.T, c *Chart) {
		t.Helper()
		if len(c.data.Bars) == 0 || len(c.disp.bars) != 0 {
			t.Fatalf("%d raw bars, %d display bars", len(c.data.Bars), len(c.disp.bars))
		}
		before := c.view
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		r.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: win(800, 400)},
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: win(100, 410)},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: win(100, 410)},
			pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: win(500, 400), Scroll: f32.Pt(-300, 0)},
			pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: win(500, 400), Scroll: f32.Pt(0, -300)},
		)
		layoutFrame(c, &r, &ops)
		c.Pan(5000)
		c.ZoomAt(300, 1)
		c.Pinch(1.5)
		c.SetHover(f32.Pt(300, 300))
		layoutFrame(c, &r, &ops)
		if _, ok := c.compute(c.gtx()); ok {
			t.Fatal("an empty display has a frame")
		}
		if c.view != before {
			t.Fatalf("view %+v -> %+v", before, c.view)
		}
		if c.VisibleBars() != 0 || !math.IsNaN(c.IndexAt(300)) {
			t.Fatalf("%d visible bars, index %v", c.VisibleBars(), c.IndexAt(300))
		}
	}

	for _, typ := range []Type{Renko, RangeBars, Kagi, PointFigure} {
		t.Run(typ.ID(), func(t *testing.T) {
			c, frame := typeChart(typ, slices.Clone(zeros))
			poke(t, c)
			b := zeros[49]
			b.Volume = 1
			c.UpdateLastBar(b, nil)
			b.Time += 3600
			c.AppendBar(b, nil)
			poke(t, c)
			c.SetType(Candles)
			frame()
			finite(t, c)
			c.SetType(typ)
			poke(t, c)
			// New prices give bars again, shown from the end like a new chart.
			for i := range 30 {
				p := float64(100 + i%7*5)
				c.AppendBar(series.Candle{Time: b.Time + int64(i+1)*3600, Open: p, High: p + 1, Low: p - 1, Close: p}, nil)
			}
			frame()
			finite(t, c)
			if _, hi := c.view.Visible(); len(c.disp.bars) == 0 || hi != len(c.disp.bars)-1 {
				t.Fatalf("%d bars, visible up to %d", len(c.disp.bars), hi)
			}
			c.SetSeries(&Data{Bars: slices.Clone(zeros)})
			poke(t, c)
			c.SetSeries(&Data{Bars: fixtureBars(t, 3000)})
			frame()
			finite(t, c)
			if _, hi := c.view.Visible(); hi != len(c.disp.bars)-1 {
				t.Fatalf("visible up to %d of %d", hi, len(c.disp.bars))
			}
		})
	}

	// One bad tick empties the chart and the next one brings it back where it was.
	for _, pan := range []float64{0, 300} {
		c, frame := typeChart(Renko, fixtureBars(t, 50000))
		c.Pan(pan)
		frame()
		was := c.view
		good := c.data.Bars[49999]
		bad := good
		bad.Close = math.NaN()
		c.UpdateLastBar(bad, nil)
		poke(t, c)
		c.UpdateLastBar(good, nil)
		frame()
		finite(t, c)
		checkMarks(t, c)
		if math.Abs(c.view.RightOffset-was.RightOffset) > 1e-9 || c.view.Spacing != was.Spacing {
			t.Fatalf("panned %v: view %+v -> %+v", pan, was, c.view)
		}
	}
}
