package chart

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

const (
	warmupFrames = 100
	timedFrames  = 2000
)

// budgets is the most that the 99th percentile of Layout's times may be while the chart pans, by the
// value of TRADECRAFT_PERF_BUDGET and by whether the type is candles. "mac" is for the reference Mac,
// an Apple M4, and "ci" for GitHub's Linux runners.
var budgets = map[string]map[bool]time.Duration{
	"ci":  {true: 3000 * time.Microsecond, false: 6000 * time.Microsecond},
	"mac": {true: 1500 * time.Microsecond, false: 3000 * time.Microsecond},
}

// panner pans a chart back and forth with the crosshair moving over it, so that each frame draws the
// body again and most frames have the legend of another bar.
type panner struct {
	c     *Chart
	gtx   layout.Context
	frame int
}

// newPanner is a panner for the whole fixture in a window of 1280 by 832 dp at 2×, after its warm-up
// frames. It shows about the last 1,280 bars, or all there are for a type with fewer. There are a few
// less than that when the price axis gets wider, which leaves the bar spacing as it is. The chart has the
// studies of studies.
func newPanner(tb testing.TB, typ Type, batchPaths bool, studies studySet) *panner {
	tb.Helper()
	c := New(shaper, Dark)
	c.BatchPaths = batchPaths
	c.SetType(typ)
	c.SetSeries(&Data{
		Symbol: fixture.Symbol, Tf: fixture.Tf, Provider: fixture.Provider,
		Bars: fixtureBars(tb, 50000), Time: scale.TimeFormat{TimeVisible: true},
	})
	switch studies {
	case onPrice:
		c.SetStudies(priceStudies(c.disp.bars))
	case inPanes:
		c.SetStudies(paneStudies(c.disp.bars))
	case withMarkers:
		c.SetStudies(append(priceStudies(c.disp.bars), markerStudies(c.disp.bars)))
	case withProfiles:
		c.SetStudies(append(priceStudies(c.disp.bars), profileStudies(c.disp.bars)...))
	}
	p := &panner{c: c, gtx: layout.Context{
		Ops:         new(op.Ops),
		Constraints: layout.Exact(image.Pt(2560, 1664)),
		Metric:      unit.Metric{PxPerDp: 2, PxPerSp: 2},
		Now:         time.Unix(0, 0),
	}}
	c.Layout(p.gtx)
	n := len(c.disp.bars)
	c.SetLogicalRange(float64(n-1280), float64(n-1))
	p.run(tb, warmupFrames)
	if c.last.hover < 0 || c.lastVisible < min(n, 1250) {
		tb.Fatalf("hovered bar %d, %d bars in view", c.last.hover, c.lastVisible)
	}
	return p
}

// run is how long each of the next n frames took. All of them have to draw the body again.
func (p *panner) run(tb testing.TB, n int) []time.Duration {
	tb.Helper()
	before := p.c.bodyBuilds
	times := make([]time.Duration, n)
	for i := range times {
		times[i] = p.next()
	}
	if built := p.c.bodyBuilds - before; built != n {
		tb.Fatalf("%d of %d frames drew the body again", built, n)
	}
	return times
}

// next lays the chart out after a pan and a move of the pointer by 7 dp, and returns how long the layout
// took.
func (p *panner) next() time.Duration {
	p.pan()
	plot := p.c.last.plot
	p.c.SetHover(f32.Pt(float32(p.frame*14%plot.Dx()), float32(plot.Dy())/2))
	return p.layout()
}

// pan moves the bars by 1 dp, to the right and to the left in turn.
func (p *panner) pan() {
	dx := 1.0
	if p.frame%2 == 1 {
		dx = -1
	}
	p.frame++
	p.c.Pan(dx)
}

func (p *panner) layout() time.Duration {
	p.gtx.Ops.Reset()
	start := time.Now()
	p.c.Layout(p.gtx)
	return time.Since(start)
}

// percentile is the duration that p% of times are no longer than. It sorts times.
func percentile(times []time.Duration, p int) time.Duration {
	slices.Sort(times)
	return times[max(1, len(times)*p/100)-1]
}

// studySet is which studies a panner's chart has.
type studySet uint8

const (
	noStudies    studySet = iota
	onPrice               // priceStudies
	inPanes               // paneStudies
	withMarkers           // priceStudies and markerStudies
	withProfiles          // priceStudies and profileStudies
)

// profileStudies is the three volume profiles with their default settings: of the bars in view, of each
// day, which puts about 54 in view, and of the last 600 bars.
func profileStudies(bars []series.Candle) []Study {
	return []Study{
		{ID: "vpvr", Name: "VPVR", Profile: &Profile{Kind: Visible, Rows: 24, Width: 30, ValueArea: 70}},
		{ID: "svp", Name: "SVP", Profile: &Profile{Kind: Sessions, Period: "Auto", Rows: 24, Width: 70, ValueArea: 70}},
		{ID: "frvp", Name: "FRVP", Profile: &Profile{Kind: FixedRange, From: bars[len(bars)-600].Time, Rows: 24, Width: 70, ValueArea: 70}},
	}
}

// markerStudies is a study with markers on two bars in five, about 510 of the 1,280 bars in view, half of
// them with a text, in all positions and shapes and in two colours, as candle patterns and crosses have, and
// every seventh bar in another colour.
func markerStudies(bars []series.Candle) Study {
	green, red, orange := theme.Hex("#26a69a"), theme.Hex("#ef5350"), theme.Hex("#ff9800")
	st := Study{ID: "patterns", Name: "Patterns", BarColors: make([]color.NRGBA, len(bars))}
	shapes := []string{"arrowUp", "arrowDown", "circle", "square"}
	texts := []string{"Doji", "Engulfing", "Cross up", "Hammer"}
	for i, b := range bars {
		if i%7 == 0 {
			st.BarColors[i] = orange
		}
		if k := i % 5; k == 0 || k == 3 {
			m := Marker{Time: b.Time, Position: "belowBar", Shape: shapes[i%4], Color: green}
			if i%3 == 0 {
				m.Position, m.Color = "aboveBar", red
			} else if i%11 == 0 {
				m.Position = "inBar"
			}
			if i%2 == 0 {
				m.Text = texts[i/2%4]
			}
			st.Markers = append(st.Markers, m)
		}
	}
	return st
}

// paneStudies is a chart with indicators in panes: EMA 21 and Bollinger Bands on the price pane, RSI 14 with
// its levels in a pane and MACD's line, signal and histogram in another, roughly computed on bars.
func paneStudies(bars []series.Candle) []Study {
	all := priceStudies(bars)
	st := []Study{all[0], all[2]}
	n := len(bars)
	ema := func(src []float64, length int) []float64 {
		vs := make([]float64, n)
		k := 2 / float64(length+1)
		for i, v := range src {
			if vs[i] = v; i > 0 {
				vs[i] = vs[i-1] + k*(v-vs[i-1])
			}
		}
		return vs
	}
	closes := make([]float64, n)
	gain, loss := make([]float64, n), make([]float64, n)
	for i, b := range bars {
		closes[i] = b.Close
		if i > 0 {
			d := b.Close - bars[i-1].Close
			gain[i], loss[i] = max(d, 0), max(-d, 0)
		}
	}
	up, down := ema(gain, 27), ema(loss, 27) // Wilder's 14 is an EMA of 27
	rsi := make([]float64, n)
	for i := range rsi {
		rsi[i] = nan
		if i >= 14 && up[i]+down[i] > 0 {
			rsi[i] = 100 * up[i] / (up[i] + down[i])
		}
	}
	fast, slow := ema(closes, 12), ema(closes, 26)
	macd := make([]float64, n)
	for i := range macd {
		macd[i] = fast[i] - slow[i]
	}
	signal := ema(macd, 9)
	hist := make([]float64, n)
	cols := make([]color.NRGBA, n)
	for i := range hist {
		hist[i] = macd[i] - signal[i]
		switch rising := i > 0 && hist[i] >= hist[i-1]; {
		case hist[i] >= 0 && rising:
			cols[i] = theme.Hex("#26a69a")
		case hist[i] >= 0:
			cols[i] = theme.Hex("#b2dfdb")
		case rising:
			cols[i] = theme.Hex("#ffcdd2")
		default:
			cols[i] = theme.Hex("#ff5252")
		}
	}
	return append(st,
		Study{ID: "rsi", Name: "RSI 14", Pane: 1, Levels: []float64{30, 70},
			Series: []Series{{Kind: LineSeries, Label: "RSI", Color: theme.Hex("#7e57c2"), Values: rsi}}},
		Study{ID: "macd", Name: "MACD 12 26 9", Pane: 2, Series: []Series{
			{Kind: HistogramSeries, Label: "Histogram", Color: theme.Hex("#26a69a"), Values: hist, Colors: cols},
			{Kind: LineSeries, Label: "MACD", Color: theme.Hex("#2962ff"), Values: macd},
			{Kind: LineSeries, Label: "Signal", Color: theme.Hex("#ff6d00"), Values: signal},
		}})
}

// priceStudies is what a price pane with several indicators has: EMA 21 and EMA 50, Bollinger Bands'
// three lines and Parabolic SAR's dots, roughly computed on bars.
func priceStudies(bars []series.Candle) []Study {
	n := len(bars)
	ema := func(length int) []float64 {
		vs := make([]float64, n)
		k := 2 / float64(length+1)
		for i, b := range bars {
			if vs[i] = b.Close; i > 0 {
				vs[i] = vs[i-1] + k*(b.Close-vs[i-1])
			}
		}
		return vs
	}
	const window = 20
	mid, upper, lower := make([]float64, n), make([]float64, n), make([]float64, n)
	sar := make([]float64, n)
	for i := range bars {
		mid[i], upper[i], lower[i] = nan, nan, nan
		if i >= window-1 {
			sum, sq := 0.0, 0.0
			for _, b := range bars[i-window+1 : i+1] {
				sum, sq = sum+b.Close, sq+b.Close*b.Close
			}
			m := sum / window
			sd := math.Sqrt(max(0, sq/window-m*m))
			mid[i], upper[i], lower[i] = m, m+2*sd, m-2*sd
		}
		// The SAR's side changes every 30 bars.
		if sar[i] = bars[i].Low * 0.995; i/30%2 == 1 {
			sar[i] = bars[i].High * 1.005
		}
	}
	line := func(label, col string, vs []float64) Series {
		return Series{Kind: LineSeries, Label: label, Color: theme.Hex(col), Width: 1, Values: vs}
	}
	return []Study{
		{ID: "ema21", Name: "EMA 21", Series: []Series{line("EMA", "#2962ff", ema(21))}},
		{ID: "ema50", Name: "EMA 50", Series: []Series{line("EMA", "#ff9800", ema(50))}},
		{ID: "bb", Name: "BB 20 2", Series: []Series{line("Basis", "#2962ff", mid), line("Upper", "#f23645", upper), line("Lower", "#089981", lower)}},
		{ID: "sar", Name: "SAR", Series: []Series{{Kind: DotsSeries, Label: "SAR", Color: theme.Hex("#2962ff"), Values: sar}}},
	}
}

// panCase is a chart that the budget is measured for.
type panCase struct {
	name    string
	typ     Type
	studies studySet
}

// panCases is what the budget is measured for: every chart type, candles with priceStudies and candles with
// paneStudies, and candles with priceStudies and markerStudies or profileStudies. Those with studies have the bound of the other
// types.
var panCases = func() (cs []panCase) {
	for _, typ := range Types {
		cs = append(cs, panCase{typ.ID(), typ, noStudies})
	}
	return append(cs, panCase{"candles-studies", Candles, onPrice}, panCase{"candles-panes", Candles, inPanes},
		panCase{"candles-markers", Candles, withMarkers}, panCase{"candles-profiles", Candles, withProfiles})
}()

// rectWays is the ways to draw rectangles (see Chart.BatchPaths). Every type has some, if only the grid
// and the price line. The budgets are for both. The first is the default.
var rectWays = []struct {
	name       string
	batchPaths bool
}{{"rects", false}, {"paths", true}}

// TestOpBuildBudget times Layout for each chart type while it pans, with both drawings. How long that takes depends on the
// machine, so it only runs when TRADECRAFT_PERF_BUDGET says which one it is.
func TestOpBuildBudget(t *testing.T) {
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	budget, ok := budgets[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	for _, pc := range panCases {
		for _, drawing := range rectWays {
			t.Run(pc.name+"/"+drawing.name, func(t *testing.T) {
				times := newPanner(t, pc.typ, drawing.batchPaths, pc.studies).run(t, timedFrames)
				p99, bound := percentile(times, 99), budget[pc.typ == Candles && pc.studies == noStudies]
				t.Logf("%s as %s: p50 %v, p95 %v, p99 %v of at most %v", pc.name, drawing.name, percentile(times, 50), percentile(times, 95), p99, bound)
				if p99 > bound {
					t.Errorf("p99 is %v, over %v", p99, bound)
				}
			})
		}
	}
}

// liveUpdateBound is the most the UI thread may spend on one live update, at the 99th percentile, for
// every type: UpdateLastBar, and for Heikin Ashi, Renko, line break, range bars, Kagi and point & figure
// also starting their rebuild (a copy of the raw bars) and showing what the goroutine made (Ruling 1b-V). The frame after it has TestOpBuildBudget's bounds.
const liveUpdateBound = 2 * time.Millisecond

// TestLiveUpdateTimes times live updates on the 50k fixture for every type, with Wake set as the shell
// sets it: the UI thread's part, which is bounded, and the goroutine's rebuild and the frame after it,
// which are logged. Every tenth update starts a new bar, the rest move the last one's close. It runs, as
// TestOpBuildBudget does, only when TRADECRAFT_PERF_BUDGET is set.
func TestLiveUpdateTimes(t *testing.T) {
	if os.Getenv("TRADECRAFT_PERF_BUDGET") == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	const updates = 500
	for _, typ := range Types {
		t.Run(typ.ID(), func(t *testing.T) {
			p := newPanner(t, typ, false, noStudies)
			woke := make(chan struct{}, 1)
			p.c.Wake = func() { woke <- struct{}{} }
			defer p.c.Close()
			away := p.c.rebuildsAway()
			ui := make([]time.Duration, updates)
			rebuildTimes := make([]time.Duration, 0, updates)
			frame := make([]time.Duration, updates)
			b := p.c.data.Bars[len(p.c.data.Bars)-1]
			for i := range updates {
				if i%10 == 9 {
					b = series.Candle{Time: b.Time + 3600, Open: b.Close, High: b.Close, Low: b.Close, Close: b.Close, Volume: 1}
				}
				// A walk of up to 0.2% a tick, so that bricks and boxes come and go.
				b.Close *= 1 + 0.002*math.Sin(float64(i))
				b.High, b.Low = max(b.High, b.Close), min(b.Low, b.Close)
				start := time.Now()
				p.c.UpdateLastBar(b, nil)
				if away {
					p.c.takeRebuild() // what the next Layout does first: it starts the rebuild
				}
				ui[i] = time.Since(start)
				if away {
					sent := time.Now()
					select {
					case <-woke:
					case <-time.After(10 * time.Second):
						t.Fatal("the rebuild didn't call Wake")
					}
					rebuildTimes = append(rebuildTimes, time.Since(sent))
					start = time.Now()
					p.c.takeRebuild()
					ui[i] += time.Since(start)
				}
				frame[i] = p.layout()
			}
			if got := p.c.data.Bars[len(p.c.data.Bars)-1]; got != b {
				t.Fatalf("the last raw bar is %+v, want %+v", got, b)
			}
			line := fmt.Sprintf("%s: UI thread p50 %v, p99 %v, max %v; frame after it p50 %v, p99 %v",
				typ.ID(), percentile(ui, 50), percentile(ui, 99), slices.Max(ui), percentile(frame, 50), percentile(frame, 99))
			if away {
				line += fmt.Sprintf("; rebuild on its goroutine p50 %v, p99 %v, max %v", percentile(rebuildTimes, 50), percentile(rebuildTimes, 99), slices.Max(rebuildTimes))
			}
			t.Log(line)
			if p99 := percentile(ui, 99); p99 > liveUpdateBound {
				t.Errorf("the UI thread's p99 is %v, over %v", p99, liveUpdateBound)
			}
		})
	}
}

// TestBodyReusesItsBuffers is that drawing the body again leaves next to no garbage for any type and
// drawing, as collecting it shows in the slowest frames. The pointer stays where it is, so there is no new text for
// the shaper, which does allocate.
func TestBodyReusesItsBuffers(t *testing.T) {
	const frames, most = 50, 16 << 10
	for _, pc := range panCases {
		for _, drawing := range rectWays {
			p := newPanner(t, pc.typ, drawing.batchPaths, pc.studies)
			draw := func() {
				for range frames {
					p.pan()
					p.layout()
				}
			}
			draw()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			draw()
			runtime.ReadMemStats(&after)
			if n := (after.TotalAlloc - before.TotalAlloc) / frames; n > most {
				t.Errorf("%s as %s: %d bytes a frame, over %d", pc.name, drawing.name, n, most)
			}
		}
	}
}

// BenchmarkLayoutPanning is the same frames for each of panCases, and for candles drawn as paths instead
// of rectangles (see Chart.BatchPaths).
func BenchmarkLayoutPanning(b *testing.B) {
	run := func(name string, typ Type, batchPaths bool, studies studySet) {
		b.Run(name, func(b *testing.B) {
			p := newPanner(b, typ, batchPaths, studies)
			b.ReportAllocs()
			b.ResetTimer()
			times := p.run(b, b.N)
			b.StopTimer()
			for _, at := range []struct {
				unit string
				p    int
			}{{"p50-µs", 50}, {"p95-µs", 95}, {"p99-µs", 99}} {
				b.ReportMetric(float64(percentile(times, at.p))/float64(time.Microsecond), at.unit)
			}
		})
	}
	for _, pc := range panCases {
		run(pc.name, pc.typ, false, pc.studies)
	}
	run("candles-paths", Candles, true, noStudies)
}

// BenchmarkPlaceMarks is placing markerStudies' 20,000 markers and its bar colours on the fixture's 50,000
// bars: all of them, as after new studies, and after a live tick that only changes the last bar's prices,
// which places nothing.
func BenchmarkPlaceMarks(b *testing.B) {
	c := New(shaper, Dark)
	bars := fixtureBars(b, 50000)
	c.SetSeries(&Data{Symbol: fixture.Symbol, Tf: fixture.Tf, Provider: fixture.Provider, Bars: bars})
	c.SetStudies([]Study{markerStudies(c.disp.bars)})
	c.placeMarks()
	if n := len(c.markState.marks); n < 19000 {
		b.Fatalf("%d markers", n)
	}
	b.Run("all", func(b *testing.B) {
		for b.Loop() {
			c.marksChanged()
			c.placeMarks()
		}
	})
	b.Run("tick", func(b *testing.B) {
		last := c.data.Bars[len(c.data.Bars)-1]
		builds := c.markState.builds
		for b.Loop() {
			last.Close += 0.01
			c.UpdateLastBar(last, nil)
			c.placeMarks()
		}
		if c.markState.builds != builds {
			b.Fatal("a tick placed the markers again")
		}
	})
}

// TestTagsOfNewValuesLeaveNoGarbage is that the labels on the price axes cost next to nothing while the
// chart pans through its history: the last bar in view is another one in each frame, and with it the last
// price, the volume and every indicator's value. A path for each new text would be 40 KB or so (see
// axisValue). What is left is the shaper laying each new text out, 6 to 9 KB.
func TestTagsOfNewValuesLeaveNoGarbage(t *testing.T) {
	const frames, most = 200, 64 << 10
	for _, studies := range []studySet{onPrice, inPanes} {
		p := newPanner(t, Candles, false, studies)
		p.c.SetHover(f32.Pt(-1, -1))
		draw := func() {
			texts := map[string]bool{}
			for range frames {
				p.c.Pan(3)
				p.layout()
				texts[p.c.last.ps.Conv.PriceLabel(p.c.disp.bars[p.c.last.tagIdx].Close)] = true
			}
			if len(texts) < frames*3/4 {
				t.Fatalf("%d last prices in %d frames: the pan doesn't show a new bar in each", len(texts), frames)
			}
		}
		for range 5 {
			draw() // every glyph at every place between two pixels it comes to
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		draw()
		runtime.ReadMemStats(&after)
		if n := (after.TotalAlloc - before.TotalAlloc) / frames; n > most {
			t.Errorf("studies %v: %d bytes a frame, over %d", studies, n, most)
		}
	}
}
