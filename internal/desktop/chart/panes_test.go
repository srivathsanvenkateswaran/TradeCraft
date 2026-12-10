package chart

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
)

// rsiStudy is an RSI-like study on pane: n values between 25 and 75, with the levels 30 and 70.
func rsiStudy(n, pane int) Study {
	vs := make([]float64, n)
	for i := range vs {
		vs[i] = 50 + 25*math.Sin(float64(i)/7)
	}
	return Study{ID: "rsi", Name: "RSI 14", Pane: pane, Levels: []float64{30, 70},
		Series: []Series{{Kind: LineSeries, Label: "RSI", Color: theme.Hex("#7e57c2"), Values: vs}}}
}

// macdStudy is a MACD-like study on pane: a line, a signal and a histogram of their difference, green
// where it is above 0 and red below.
func macdStudy(n, pane int) Study {
	line, signal, hist := make([]float64, n), make([]float64, n), make([]float64, n)
	cols := make([]color.NRGBA, n)
	for i := range n {
		line[i] = 2 * math.Sin(float64(i)/20)
		signal[i] = 2 * math.Sin(float64(i-5)/20)
		hist[i] = line[i] - signal[i]
		cols[i] = theme.Hex("#26a69a")
		if hist[i] < 0 {
			cols[i] = theme.Hex("#ef5350")
		}
	}
	return Study{ID: "macd", Name: "MACD 12 26 9", Pane: pane, Series: []Series{
		{Kind: HistogramSeries, Label: "Histogram", Color: theme.Hex("#26a69a"), Values: hist, Colors: cols},
		{Kind: LineSeries, Label: "MACD", Color: theme.Hex("#2962ff"), Values: line},
		{Kind: LineSeries, Label: "Signal", Color: theme.Hex("#ff6d00"), Values: signal},
	}}
}

// layoutAt lays c out once in a window of w × h device px at ratio, through r.
func layoutAt(c *Chart, r *input.Router, w, h int, ratio float32) {
	gtx := testContext()
	gtx.Metric.PxPerDp, gtx.Metric.PxPerSp = ratio, ratio
	gtx.Constraints = layout.Exact(image.Pt(w, h))
	var ops op.Ops
	layoutIn(c, r, &ops, gtx)
}

// The price pane and each indicator pane share the height above the time axis as TradingView's do: 1 for
// the price pane and 0.5 for each other one, measured. Each but the last is rounded and the last has the
// rest, rounded up, with a 1 dp line after each but the last.
func TestPaneHeights(t *testing.T) {
	for _, tc := range []struct {
		avail   float64
		n       int
		stretch float64
		want    []int
	}{
		{998, 2, 0.28, []int{640, 179, 179}}, // the browser's 0.28 on a 1000 px plot with two lines
		{998, 2, 0.5, []int{499, 250, 249}},
		{729, 2, 0.5, []int{365, 182, 182}}, // tradingview.com at 1280 × 800 with RSI and MACD
		{730, 1, 0.5, []int{487, 243}},      // and with RSI alone
		{998.5, 0, 0.5, []int{999}},         // the price pane alone, rounded up as before
	} {
		if got := paneHeights(nil, tc.avail, tc.n, tc.stretch); !slices.Equal(got, tc.want) {
			t.Errorf("%v px for %d panes at %v: %v, want %v", tc.avail, tc.n, tc.stretch, got, tc.want)
		}
	}

	c := testChart()
	c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2)})
	var r input.Router
	layoutAt(c, &r, 1000, 1000+28, 1)
	f := &c.last
	pw := f.plot.Dx()
	if f.plot != image.Rect(0, 0, pw, 499) || len(f.panes) != 2 ||
		f.panes[0].rect != image.Rect(0, 500, pw, 750) || f.panes[1].rect != image.Rect(0, 751, pw, 1000) {
		t.Fatalf("the price pane is %v and the panes %+v", f.plot, f.panes)
	}
	if f.panes[0].h != 250 || f.panes[1].h != 249 {
		t.Errorf("the panes are %v and %v dp high", f.panes[0].h, f.panes[1].h)
	}
	if got := f.separators(nil); !slices.Equal(got, []rect{{0, 499, 1000, 500}, {0, 750, 1000, 751}}) {
		t.Errorf("the separators are %v", got)
	}
	if got := f.timeAxis(); got != image.Rect(0, 1000, pw, 1028) {
		t.Errorf("the time axis is %v", got)
	}
	if got := f.paneAxis(1); got != image.Rect(pw, 751, 1000, 1000) {
		t.Errorf("the second pane's axis is %v", got)
	}
	// At 2× the line is 2 px.
	layoutAt(c, &r, 2000, 2*1028, 2)
	if f := &c.last; f.panes[0].rect.Min.Y != f.plot.Max.Y+2 || f.panes[1].rect.Min.Y != f.panes[0].rect.Max.Y+2 {
		t.Errorf("at 2×: price pane to %d, panes %v and %v", f.plot.Max.Y, f.panes[0].rect, f.panes[1].rect)
	}
	if c.Theme.PaneSeparator != theme.Dark.Page || Light.PaneSeparator != theme.Light.Page {
		t.Error("the separator isn't the page colour")
	}
}

// Pane numbers that no study has are closed up. A hidden study keeps its pane, where TradingView keeps its
// legend row.
func TestPanesAreClosedUp(t *testing.T) {
	c := testChart()
	hidden := rsiStudy(2000, 5)
	hidden.Hidden = true
	c.SetStudies([]Study{macdStudy(2000, 3), line(rising(2000, 90)), rsiStudy(2000, 1)})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	f := &c.last
	if len(f.panes) != 2 || f.panes[0].pane != 1 || f.panes[1].pane != 3 {
		t.Fatalf("panes %+v", f.panes)
	}
	if f.panes[1].rect.Max.Y != f.timeAxis().Min.Y {
		t.Errorf("the last pane ends at %d and the time axis starts at %d", f.panes[1].rect.Max.Y, f.timeAxis().Min.Y)
	}
	c.SetStudies([]Study{rsiStudy(2000, 1), hidden})
	layoutFrame(c, &r, &ops)
	if f := &c.last; len(f.panes) != 2 || f.panes[1].pane != 5 || !f.panes[1].empty || f.panes[1].ticks != nil {
		t.Fatalf("with a hidden study: panes %+v", f.panes)
	}
}

// A pane's scale fits its studies' values in view, with the price scale's margins, and a histogram's 0 when
// it has a value in view. It measures in prices the right way up whatever the price pane's mode, and whether
// that is inverted.
func TestPaneScaleFitsItsSeries(t *testing.T) {
	rsi := rsiStudy(2000, 1)
	hist := Study{ID: "h", Pane: 2, Series: []Series{{Kind: HistogramSeries, Values: rising(2000, 10)}}}
	// A histogram whose values are all left of the view, beside the RSI: its 0 isn't on the scale.
	gone := rsiStudy(2000, 3)
	early := rising(2000, 10)
	for i := 1000; i < 2000; i++ {
		early[i] = nan
	}
	gone.Series = append(gone.Series, Series{Kind: HistogramSeries, Values: early})
	c := testChart()
	c.SetStudies([]Study{rsi, hist, gone})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	for _, tc := range []struct {
		mode     scale.Mode
		inverted bool
	}{{scale.Normal, false}, {scale.Percent, false}, {scale.Log, false}, {scale.Normal, true}, {scale.Log, true}} {
		mode := tc.mode
		c.SetMode(mode)
		c.SetInverted(tc.inverted)
		c.Pan(300)
		layoutFrame(c, &r, &ops)
		f := &c.last
		_, right := f.view.Strict()
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, v := range rsi.Series[0].Values[f.lo : right+1] {
			lo, hi = min(lo, v), max(hi, v)
		}
		if f.ps.Conv.Mode != mode || f.ps.Inverted != tc.inverted {
			t.Fatalf("%v inverted %v: the price pane is %v, inverted %v", mode, tc.inverted, f.ps.Conv.Mode, f.ps.Inverted)
		}
		p := &f.panes[0]
		if p.ps.Min != lo || p.ps.Max != hi || p.ps.Conv != (scale.Conv{}) || p.ps.Inverted || p.ps.MarginTop != DefaultMargins.Top || p.ps.MarginBot != DefaultMargins.Bottom || p.ps.H != p.h {
			t.Errorf("%v inverted %v: the RSI's scale is %+v, its values in view %v to %v", mode, tc.inverted, p.ps, lo, hi)
		}
		if p.ps.Y(hi) >= p.ps.Y(lo) {
			t.Errorf("%v inverted %v: the RSI's high is at %v, its low at %v", mode, tc.inverted, p.ps.Y(hi), p.ps.Y(lo))
		}
		if len(p.ticks) == 0 || p.ticks[0].Label != scale.FormatPrice(p.ticks[0].Price) {
			t.Errorf("%v: the RSI's ticks are %+v", mode, p.ticks)
		}
		if h := &f.panes[1]; h.ps.Min != 0 || h.ps.Max != hist.Series[0].Values[right] {
			t.Errorf("%v: the histogram's scale is %v to %v", mode, h.ps.Min, h.ps.Max)
		}
		if g := &f.panes[2]; g.ps.Min != lo || g.ps.Max != hi {
			t.Errorf("%v: with a histogram left of the view the scale is %v to %v, want %v to %v", mode, g.ps.Min, g.ps.Max, lo, hi)
		}
	}
}

// A study's levels are lines across its pane at their values, dotted one pixel in four as on tradingview.com,
// in the theme's Muted, under its series.
// An indicator pane's scale has the chart's margins, as on TradingView, where Canvas › Margins holds for
// every pane (measured 10% and about 8.5% in the MACD's pane: measurements file, 20.3).
func TestPaneScalesTakeTheChartsMargins(t *testing.T) {
	c := testChart()
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	var r input.Router
	var ops op.Ops
	for _, m := range []Margins{DefaultMargins, {Top: 0.3, Bottom: 0}, {Top: 0.5, Bottom: 0.5}} {
		c.Margins = m
		layoutFrame(c, &r, &ops)
		f := &c.last
		want := c.margins()
		if p := &f.panes[0]; p.ps.MarginTop != want.Top || p.ps.MarginBot != want.Bottom {
			t.Errorf("with margins %+v the RSI's pane has %v and %v, want %+v", m, p.ps.MarginTop, p.ps.MarginBot, want)
		}
	}
}

func TestPaneLevels(t *testing.T) {
	c := testChart()
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	withLevels := dump(&c.body).sum
	f := &c.last
	g := f.inPane(0)
	lw := f.lineWidth()
	var rows []int
	for _, v := range c.studies[0].Levels { // batch's levels has the last level's dashes
		one := c.studies[0]
		one.Levels = []float64{v}
		var o op.Ops
		c.studyLevels(&o, &g, &one)
		for _, rc := range c.batch.levels {
			if rc.y1-rc.y0 != lw || rc.x1-rc.x0 > lw {
				t.Fatalf("a level's dash is %v", rc)
			}
			if !slices.Contains(rows, rc.y0) {
				rows = append(rows, rc.y0)
			}
		}
	}
	want := []int{g.px(g.ps.Y(30)) - lw/2, g.px(g.ps.Y(70)) - lw/2}
	if !slices.Equal(rows, want) {
		t.Errorf("the levels are on rows %v, want %v", rows, want)
	}
	if l := c.batch.levels; l[0].x0 != 0 || l[1].x0 != 4*lw {
		t.Errorf("the dashes start at %d and %d", l[0].x0, l[1].x0)
	}
	// The separators are a clip.Rect each in both drawings.
	c.BatchPaths = true
	c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2)})
	layoutFrame(c, &r, &ops)
	gtx := testContext()
	var seps, want2 op.Ops
	gtx.Ops = &seps
	c.drawPanes(gtx, &c.last)
	fillEach(&want2, c.batch.separators, c.Theme.PaneSeparator)
	if len(c.batch.separators) != 2 || !bytes.HasSuffix(opsData(&seps), opsData(&want2)) {
		t.Errorf("with BatchPaths the %d separators aren't a clip.Rect each", len(c.batch.separators))
	}
	c.BatchPaths = false
	if p := dash.Level(float64(lw)); !slices.Equal(p, dash.Pattern{float64(lw), float64(3 * lw)}) {
		t.Errorf("the pattern is %v, not one in four", p)
	}
	st := rsiStudy(2000, 1)
	st.Levels = nil
	c.SetStudies([]Study{st})
	layoutFrame(c, &r, &ops)
	if dump(&c.body).sum == withLevels {
		t.Error("the levels aren't drawn")
	}
}

// Each line and histogram in a pane has a tag on the axis with its last value in view, in its colour there.
// Dots and hidden studies have none. A volume-formatted pane's tags are volumes.
func TestPaneLastValueTags(t *testing.T) {
	rsi := rsiStudy(2000, 1)
	rsi.Series[0].Values[1999] = nan
	macd := macdStudy(2000, 2)
	dots := Study{ID: "d", Pane: 2, Series: []Series{{Kind: DotsSeries, Color: Dark.Up, Values: rising(2000, 1)}}}
	hidden := rsiStudy(2000, 2)
	hidden.Hidden = true
	vol := Study{ID: "v", Pane: 3, VolumeFormat: true, Series: []Series{{Kind: LineSeries, Color: Dark.Up, Values: rising(2000, 470000)}}}
	c := testChart()
	c.SetStudies([]Study{rsi, macd, dots, hidden, vol})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	f := &c.last
	if f.hi != 1999 {
		t.Fatalf("the last bar in view is %d", f.hi)
	}
	tags := c.paneTags(f, 0, nil)
	v := rsi.Series[0].Values[1998]
	if len(tags) != 1 || tags[0].label != scale.FormatValueUpTo(v, f.decimals) || tags[0].col != rsi.Series[0].Color || tags[0].y != f.panes[0].ps.Y(v) {
		t.Errorf("RSI's tags are %+v, want %v", tags, v)
	}
	tags = c.paneTags(f, 1, nil)
	h, l, s := macd.Series[0].Values[1999], macd.Series[1].Values[1999], macd.Series[2].Values[1999]
	want := []string{scale.FormatValueUpTo(h, f.decimals), scale.FormatValueUpTo(l, f.decimals), scale.FormatValueUpTo(s, f.decimals)}
	if len(tags) != 3 || tags[0].label != want[0] || tags[1].label != want[1] || tags[2].label != want[2] {
		t.Fatalf("MACD's tags are %+v, want %v", tags, want)
	}
	if !strings.HasPrefix(tags[1].label, "−") { // the minus sign, as on TradingView
		t.Errorf("a negative value's tag is %q", tags[1].label)
	}
	if tags[0].col != macd.Series[0].Colors[1999] || tags[1].col != macd.Series[1].Color || tags[2].col != macd.Series[2].Color {
		t.Errorf("MACD's tags have the colours %v, %v and %v", tags[0].col, tags[1].col, tags[2].col)
	}
	if tags = c.paneTags(f, 2, nil); len(tags) != 1 || tags[0].label != "472 K" {
		t.Errorf("the volume pane's tags are %+v", tags)
	}
	// A series whose values are all left of the view has no tag, and a pane where no series has one in view
	// has none at all.
	early := rising(2000, 10)
	for i := 1000; i < 2000; i++ {
		early[i] = nan
	}
	beside := rsiStudy(2000, 1)
	beside.Series = append(beside.Series, Series{Kind: HistogramSeries, Color: Dark.Up, Values: early})
	alone := Study{ID: "e", Pane: 2, Series: []Series{{Kind: LineSeries, Color: Dark.Up, Values: early}}}
	c.SetStudies([]Study{beside, alone})
	layoutFrame(c, &r, &ops)
	f = &c.last
	if tags := c.paneTags(f, 0, nil); len(tags) != 1 || tags[0].col != beside.Series[0].Color {
		t.Errorf("beside a series left of the view the tags are %+v", tags)
	}
	if tags := c.paneTags(f, 1, nil); !f.panes[1].empty || len(tags) != 0 {
		t.Errorf("a pane with no value in view (empty %v) has the tags %+v", f.panes[1].empty, tags)
	}
	// A tag that would be partly over the pane's bottom is moved up into it.
	if y := intoPane(f.panes[0].h-1, f.panes[0].h); y != f.panes[0].h-tagHalf {
		t.Errorf("a tag at the bottom is at %v of %v", y, f.panes[0].h)
	}
}

// The price axis is as wide as the widest label of any pane, and each pane's part of it is as wide.
func TestAxisWidthFitsAllPanes(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	before := c.axisW
	vs := make([]float64, 2000)
	for i := range vs {
		vs[i] = 400000 + 70820*float64(i)/1999
	}
	c.SetStudies([]Study{{ID: "v", Pane: 1, VolumeFormat: true, Series: []Series{{Kind: LineSeries, Color: Dark.Up, Values: vs}}}})
	layoutFrame(c, &r, &ops)
	layoutFrame(c, &r, &ops)
	f := &c.last
	gtx := testContext()
	need := int(math.Ceil(textInset + tagPadRight + labelOffset + c.axisTextWidth(gtx, f, "470.82 K")))
	if c.axisW <= before || c.axisW < need {
		t.Errorf("the axis is %d dp with the volume pane, %d without, and \"470.82 K\" needs %d", c.axisW, before, need)
	}
	if f.paneAxis(0).Min.X != f.priceAxis().Min.X || f.paneAxis(0).Max.X != f.size.X {
		t.Errorf("the pane's axis is %v, the price pane's %v", f.paneAxis(0), f.priceAxis())
	}
}

// The crosshair's vertical line runs through all panes; its horizontal line and its tag are in the pane the
// pointer is in, in that pane's units.
func TestCrosshairAcrossPanes(t *testing.T) {
	c := testChart()
	c.SetType(Line)
	c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2)})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	rsi := c.last.panes[0].rect
	y := float32(rsi.Min.Y + 40)
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(700, y)})
	layoutFrame(c, &r, &ops)
	f := &c.last
	if f.hover < 0 || f.hoverPane != 1 || f.hoverY != 20 {
		t.Fatalf("hovering bar %d in pane %d at %v", f.hover, f.hoverPane, f.hoverY)
	}
	lw := f.lineWidth()
	x := f.px(f.view.X(float64(f.hover))) - lw/2
	lines := c.crosshairLines(nil, f, true, true)
	areas := []image.Rectangle{f.plot, f.panes[0].rect, f.panes[1].rect}
	for i, a := range areas {
		vertical, horizontal := 0, 0
		for _, rc := range lines {
			in := image.Rect(rc.x0, rc.y0, rc.x1, rc.y1).In(a)
			switch {
			case in && rc.x0 == x && rc.x1 == x+lw:
				vertical += rc.y1 - rc.y0
			case in && rc.y1-rc.y0 == lw:
				horizontal++
				if rc.y0 != int(y)-lw/2 {
					t.Errorf("the horizontal line is at %d, the pointer at %v", rc.y0, y)
				}
			}
		}
		if vertical < a.Dy()/3 {
			t.Errorf("pane %d has %d px of the vertical line", i, vertical)
		}
		if (horizontal > 0) != (i == 1) {
			t.Errorf("pane %d has %d dashes of the horizontal line", i, horizontal)
		}
	}
	for _, rc := range lines {
		if !image.Rect(rc.x0, rc.y0, rc.x1, rc.y1).In(f.plot) && !image.Rect(rc.x0, rc.y0, rc.x1, rc.y1).In(rsi) && !image.Rect(rc.x0, rc.y0, rc.x1, rc.y1).In(f.panes[1].rect) {
			t.Errorf("a dash %v is outside the panes", rc)
		}
	}
	k, label, ok := f.paneCrosshairLabel()
	if want := scale.FormatValueUpTo(f.panes[0].ps.Price(20), f.decimals); !ok || k != 0 || label != want {
		t.Errorf("the tag is %q in pane %d (%v), want %q", label, k, ok, want)
	}
	if p := f.panes[0].ps.Price(20); p < 25 || p > 80 {
		t.Errorf("the tag says %v, not in the RSI's units", p)
	}
	if _, _, ok := c.crosshairMarker(f); ok {
		t.Error("a marker on the line in another pane")
	}
	// On the line between two panes there is no crosshair.
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(700, float32(rsi.Min.Y-1))})
	layoutFrame(c, &r, &ops)
	if c.last.hover >= 0 {
		t.Errorf("the crosshair is on at a separator, in pane %d", c.last.hoverPane)
	}
	// In the price pane the tag is the price pane's.
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(700, 100)})
	layoutFrame(c, &r, &ops)
	if f := &c.last; f.hoverPane != 0 || f.hoverY != 50 {
		t.Errorf("in the price pane: pane %d at %v", f.hoverPane, f.hoverY)
	} else if _, _, ok := f.paneCrosshairLabel(); ok {
		t.Error("a pane's tag while the pointer is in the price pane")
	}
}

// Dragging and scrolling in an indicator pane pan and zoom the time as in the price pane. The pane's own
// scale isn't dragged, nor the price pane's.
func TestPanAndZoomFromAPane(t *testing.T) {
	for _, inPane := range []bool{false, true} {
		c := testChart()
		c.SetStudies([]Study{rsiStudy(2000, 1)})
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		y := float32(400)
		if inPane {
			y = float32(c.last.panes[0].rect.Min.Y + 30)
		}
		c.SetAutoScale(false)
		manual := *c.manual
		before := c.view
		r.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: win(800, y)},
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: win(1000, y+40)},
		)
		layoutFrame(c, &r, &ops)
		if got := c.view.RightOffset - before.RightOffset; math.Abs(got+100/before.Spacing) > 1e-9 {
			t.Errorf("pane %v: a drag of 100 dp moved the view by %v bars", inPane, got)
		}
		if moved := *c.manual != manual; moved == inPane {
			t.Errorf("pane %v: the price scale moved %v", inPane, moved)
		}
		if f := &c.last; f.hover < 0 || (f.hoverPane == 1) != inPane {
			t.Errorf("pane %v: the crosshair is in pane %d while dragging", inPane, f.hoverPane)
		}
		// Past the pane's bottom the crosshair stays at its edge.
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: win(1000, 1200)})
		layoutFrame(c, &r, &ops)
		if f := &c.last; inPane && (f.hoverPane != 1 || f.hoverY != f.panes[0].h-1) {
			t.Errorf("dragged below the pane: pane %d at %v", f.hoverPane, f.hoverY)
		}
		r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: win(1000, y)})
		layoutFrame(c, &r, &ops)

		spacing := c.view.Spacing
		r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: win(500, y), Scroll: f32.Pt(0, -100)})
		layoutFrame(c, &r, &ops)
		if c.view.Spacing <= spacing {
			t.Errorf("pane %v: scrolling left the spacing at %v", inPane, c.view.Spacing)
		}
	}
}

// Without studies in panes the frame is as before: the plot reaches the time axis, and the body is the same
// as a chart's that never had panes.
func TestNoPanesNoChange(t *testing.T) {
	plain := testChart()
	c := testChart()
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	if len(c.last.panes) != 1 {
		t.Fatal("no pane")
	}
	c.SetStudies([]Study{line(rising(2000, 95))})
	plain.SetStudies([]Study{line(rising(2000, 95))})
	c.ResetView() // the first frame had another axis width, from which the view kept its spacing
	layoutFrame(c, &r, &ops)
	layoutFrame(plain, &r, &ops)
	f := &c.last
	if len(f.panes) != 0 || f.plot != image.Rect(0, 0, f.plot.Dx(), int(math.Ceil(1000-timeAxisHeight*2))) || f.timeAxis().Min.Y != f.plot.Max.Y {
		t.Errorf("the plot is %v and the time axis %v", f.plot, f.timeAxis())
	}
	if f.plot != plain.last.plot || dump(&c.body).sum != dump(&plain.body).sum {
		t.Errorf("the body isn't that of a chart that never had panes: plot %v, axis %d; %v, %d", f.plot, c.axisW, plain.last.plot, plain.axisW)
	}
}

// The panes are part of the cached body: a pointer that moves over them draws only the overlay.
func TestPaneBodyIsCached(t *testing.T) {
	c := testChart()
	c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2)})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	body, builds := dump(&c.body).sum, c.bodyBuilds
	for _, y := range []int{c.last.panes[0].rect.Min.Y + 10, c.last.panes[1].rect.Min.Y + 10, 200} {
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(600, float32(y))})
		layoutFrame(c, &r, &ops)
	}
	if c.bodyBuilds != builds || dump(&c.body).sum != body {
		t.Errorf("the body was drawn %d more times", c.bodyBuilds-builds)
	}
	if !dump(&ops).reaches(&c.body) {
		t.Error("the frame doesn't call the body")
	}
	st := c.Studies()
	c.SetStudies([]Study{st[0]})
	layoutFrame(c, &r, &ops)
	if c.bodyBuilds != builds+1 || len(c.last.panes) != 1 {
		t.Errorf("after new studies: %d bodies, %d panes", c.bodyBuilds-builds, len(c.last.panes))
	}
}

// The price pane has a tag for each line of its indicators too, as on tradingview.com, with the price as
// the axis prints it, and none for a line that is hidden or above the pane.
func TestPricePaneHasStudyTags(t *testing.T) {
	c := testChart()
	n := len(c.disp.bars)
	near, far := make([]float64, n), make([]float64, n)
	for i, b := range c.disp.bars {
		near[i], far[i] = b.Close*1.001, b.Close*100
	}
	line := func(id string, col color.NRGBA, vs []float64) Study {
		return Study{ID: id, Series: []Series{{Kind: LineSeries, Color: col, Values: vs}}}
	}
	hidden := line("h", Dark.Up, near)
	hidden.Hidden = true
	above := line("f", Dark.Up, far)
	above.NoAutoscale = true // or the scale would fit it
	c.SetStudies([]Study{line("a", Dark.Down, near), hidden, above, rsiStudy(n, 1)})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	f := &c.last
	tags := c.priceTags(f, nil)
	v := near[f.hi]
	if len(tags) != 1 || tags[0].label != scale.FormatPrice(v) || tags[0].col != Dark.Down || tags[0].at != f.ps.Y(v) {
		t.Fatalf("the price pane's tags are %+v, want one for %v", tags, v)
	}
	c.SetMode(scale.Percent)
	layoutFrame(c, &r, &ops)
	f = &c.last
	if tags = c.priceTags(f, nil); len(tags) != 1 || tags[0].label != f.ps.Conv.PriceLabel(near[f.hi]) || tags[0].label == scale.FormatPrice(near[f.hi]) {
		t.Errorf("in percent the tags are %+v", tags)
	}
}

// Tags that would overlap are one above the other, the way tradingview.com shows MACD's three: the one
// nearest above the pane's middle stays, or the last price when the pane has one.
func TestTagsMoveApart(t *testing.T) {
	const h = tagHeight
	for _, tc := range []struct {
		name                string
		at                  []float64
		keepAt, keep, below float64
		want                []float64
	}{
		{"apart already", []float64{20, 60, 150}, nan, nan, 0, []float64{20, 60, 150}},
		{"three above the middle", []float64{55, 66, 81}, nan, nan, 0, []float64{81 - 2*h, 81 - h, 81}},
		{"given in another order", []float64{81, 55, 66}, nan, nan, 0, []float64{81, 81 - 2*h, 81 - h}},
		{"three below the middle", []float64{150, 155, 160}, nan, nan, 0, []float64{150, 150 + h, 150 + 2*h}},
		{"around the middle", []float64{95, 99, 104}, nan, nan, 0, []float64{99 - h, 99, 99 + h}},
		{"around the last price", []float64{95, 99, 104}, 100, 100, 0, []float64{100 - 2*h, 100 - h, 100 + h}},
		{"under a countdown", []float64{104, 130}, 100, 100, 16, []float64{116 + h, 116 + 2*h}},
		{"the price was moved into the pane", []float64{10, 12}, -3, 7, 0, []float64{7 + h, 7 + 2*h}},
		{"none", nil, nan, nan, 0, nil},
	} {
		tags := make([]axisTag, len(tc.at))
		for i, y := range tc.at {
			tags[i] = axisTag{y: y, at: y}
		}
		spreadTags(tags, nil, tc.keepAt, tc.keep, tc.below, 200, tagHeight)
		for i, want := range tc.want {
			if math.Abs(tags[i].y-want) > 1e-9 {
				t.Errorf("%s: tag %d is at %v, want %v", tc.name, i, tags[i].y, want)
			}
		}
	}
}

// An indicator's numbers have its Precision: the symbol's price precision for 0, a fixed count otherwise,
// and volumes for VolumeFormat (Ruling 1b-AD).
func TestStudyLabels(t *testing.T) {
	for _, c := range []struct {
		volume         bool
		precision, dec int
		v              float64
		want           string
	}{
		{false, 2, 4, 63.3268, "63.33"},
		{false, 2, 2, 50, "50.00"},
		{false, 2, 2, -1234.5, "−1,234.50"},
		{false, 0, 2, -49.5007, "−49.50"},
		{false, 0, 4, 1.23456, "1.2346"},
		{false, 0, 4, 1.5, "1.5000"},
		{false, 0, 4, 1234567, "1.23M"},
		{false, 0, 2, 44824.064, "44,824.06"},
		{true, 2, 2, 470820, "470.82 K"},
	} {
		if got := studyLabel(c.volume, c.precision, c.dec, c.v); got != c.want {
			t.Errorf("%v with volume %v, precision %d, the symbol's %d: %q, want %q", c.v, c.volume, c.precision, c.dec, got, c.want)
		}
	}
}

// An indicator pane's axis writes every number in one form, with the symbol's decimals and at least 2, and its ticks
// are as fine as those can write. The tag and the legend have the same form.
func TestAPanesAxisHasOneFormat(t *testing.T) {
	for _, tc := range []struct {
		symbol    string
		whole     bool // the symbol's prices
		most      float64
		precision int
		ticks     []string
	}{
		{"YAHOO:005930.KS", true, 700, 0, []string{"800.00", "400.00", "0.00", "−400.00", "−800.00"}},
		{"YAHOO:005930.KS", true, 1, 0, []string{"1.00", "0.50", "0.00", "−0.50", "−1.00"}},
		{"FX:EURUSD", false, 0.002, 0, []string{"0.00200", "0.00100", "0.00000", "−0.00100", "−0.00200"}},
		{"FX:EURUSD", false, 80, 2, []string{"80.00", "40.00", "0.00", "−40.00", "−80.00"}},
		{"BINANCE:BTCUSDT", false, 700, 0, []string{"800.00", "400.00", "0.00", "−400.00", "−800.00"}},
	} {
		bars := fixtureBars(t, 500)
		for i := range bars {
			if b := &bars[i]; tc.whole {
				b.Open, b.High, b.Low, b.Close = math.Round(b.Open), math.Round(b.High), math.Round(b.Low), math.Round(b.Close)
			}
		}
		c, frame := typeChart(Candles, bars)
		c.SetSeries(&Data{Symbol: tc.symbol, Tf: "1h", Bars: bars})
		wave := make([]float64, len(bars))
		for i := range wave {
			wave[i] = tc.most * math.Sin(float64(i)/9)
		}
		line := []Series{{Kind: LineSeries, Color: Dark.Up, Values: wave}}
		c.SetStudies([]Study{{ID: "macd", Pane: 1, Precision: tc.precision, Series: line}})
		frame()
		f := &c.last
		var ticks []string
		for _, tk := range f.panes[0].ticks {
			ticks = append(ticks, tk.Label)
		}
		if !slices.Equal(ticks, tc.ticks) {
			t.Errorf("%s, up to %v: the axis has %q, want %q", tc.symbol, tc.most, ticks, tc.ticks)
		}
		_, decimals, _ := strings.Cut(tc.ticks[0], ".")
		want := scale.FormatFixed(wave[f.hi], len(decimals))
		if tags := c.paneTags(f, 0, nil); len(tags) != 1 || tags[0].label != want {
			t.Errorf("%s, up to %v: the tags are %+v, want %s", tc.symbol, tc.most, tags, want)
		}
		if parts := c.studyParts(nil, &c.studies[0], f.hi, f.studyDecimals(1)); parts[len(parts)-1].text != want {
			t.Errorf("%s, up to %v: the legend has %q, want %s", tc.symbol, tc.most, parts[len(parts)-1].text, want)
		}
	}
}
