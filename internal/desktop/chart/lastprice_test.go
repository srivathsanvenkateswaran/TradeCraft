package chart

import (
	"image"
	"image/color"
	"math"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// clockChart is testChart with bars of another timeframe and a clock that stands still at now.
type clockChart struct {
	*Chart
	now time.Time
	r   input.Router
	ops op.Ops
}

// newClockChart is a chart whose last bar closes in left.
func newClockChart(tf string, left time.Duration) *clockChart {
	c := &clockChart{Chart: testChart()}
	d := *c.data
	d.Tf = tf
	step := series.MustParseTf(tf).Seconds
	for i := range d.Bars {
		d.Bars[i].Time = 1699833600 + int64(i)*step
	}
	c.now = time.Unix(d.Bars[len(d.Bars)-1].Time+step, 0).Add(-left)
	c.SetSeries(&d)
	c.SetClock(func() time.Time { return c.now })
	return c
}

// frame lays the chart out at its clock's time and returns when it wants the next frame.
func (c *clockChart) frame() (time.Time, bool) {
	gtx := testContext()
	gtx.Now = c.now
	layoutIn(c.Chart, &c.r, &c.ops, gtx)
	return c.r.WakeupTime()
}

// text is the countdown that the last frame showed, or "".
func (c *clockChart) text() string {
	s, _ := c.countdown(&c.last)
	return s
}

func TestCountdownShowsWhileTheBarIsOpen(t *testing.T) {
	c := testChart() // 1h bars
	last := c.data.Bars[len(c.data.Bars)-1].Time
	c.SetClock(func() time.Time { return time.Unix(last+20*60, 0) })
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	f, _ := c.compute(c.gtx())
	if s, ok := c.countdown(&f); !ok || s != "40:00" {
		t.Fatal(s)
	}
	if !showsAxisText(c, &ops, "40:00") {
		t.Fatal("the countdown isn't on the axis")
	}
	if _, ok := r.WakeupTime(); !ok {
		t.Fatal("no redraw scheduled")
	}
}

func TestNoCountdownNoWakeup(t *testing.T) {
	for _, left := range []time.Duration{0, -time.Nanosecond, -time.Hour} {
		c := newClockChart("1h", left)
		at, ok := c.frame()
		if s := c.text(); s != "" || ok {
			t.Errorf("%v after the close: countdown %q, next frame at %v (%v)", -left, s, at, ok)
		}
	}
	c := newClockChart("1h", time.Minute)
	c.data.Tf = "?"
	c.SetSeries(c.data)
	if at, ok := c.frame(); c.text() != "" || ok {
		t.Errorf("unknown timeframe: countdown %q, next frame at %v (%v)", c.text(), at, ok)
	}
	c.SetSeries(nil)
	if at, ok := c.frame(); ok {
		t.Errorf("no data: next frame at %v", at)
	}
}

func TestNoCountdownWhenScrolledBack(t *testing.T) {
	c := newClockChart("1h", 40*time.Minute)
	if _, ok := c.frame(); !ok || c.text() != "40:00" {
		t.Fatalf("countdown %q", c.text())
	}
	c.Pan(300)
	if at, ok := c.frame(); ok || c.text() != "" {
		t.Fatalf("scrolled back: countdown %q, next frame at %v (%v)", c.text(), at, ok)
	}
	c.Pan(-300)
	if _, ok := c.frame(); !ok || c.text() != "40:00" {
		t.Fatalf("scrolled to the end again: countdown %q", c.text())
	}
}

// With auto scale off the last price can be above or below the plot. The label isn't there then, and
// nothing ticks.
func TestNoCountdownWhenThePriceIsOutOfView(t *testing.T) {
	for _, inverted := range []bool{false, true} {
		for _, by := range []float64{-100, 100} {
			c := newClockChart("1h", 40*time.Minute)
			c.SetInverted(inverted)
			c.frame()
			c.SetAutoScale(false)
			c.manual.Min, c.manual.Max = c.manual.Min+by, c.manual.Max+by
			if at, ok := c.frame(); ok || c.text() != "" {
				t.Errorf("inverted %v, by %v: countdown %q, next frame at %v (%v)", inverted, by, c.text(), at, ok)
			}
		}
	}
}

// The last bar of Renko and the other types that are rebuilt counts down to the raw bar's close. Kagi and
// point & figure have no countdown, and don't draw a frame each second for one.
func TestCountdownInEveryTypeAndMode(t *testing.T) {
	for _, typ := range Types {
		for _, mode := range allModes {
			for _, inverted := range []bool{false, true} {
				c, _ := typeChart(typ, fixtureBars(t, 3000))
				last := c.data.Bars[2999].Time
				c.SetClock(func() time.Time { return time.Unix(last+3599, 0) })
				c.SetMode(mode)
				c.SetInverted(inverted)
				var r input.Router
				var ops op.Ops
				layoutFrame(c, &r, &ops)
				want := typ != Kagi && typ != PointFigure
				shown := showsAxisText(c, &ops, "00:01")
				if _, ok := r.WakeupTime(); ok != want || shown != want {
					t.Errorf("%s, mode %d, inverted %v: countdown %v, next frame %v, want %v", typ.ID(), mode, inverted, shown, ok, want)
				}
			}
		}
	}
}

// The countdown is white at 75%, as Chrome would blend it with the label, and the price is all white.
func TestCountdownColour(t *testing.T) {
	for _, tc := range []struct {
		bg   color.NRGBA
		want [3]float64 // three quarters white and one quarter the label
	}{
		{Dark.Up, [3]float64{193.25, 229.5, 223.5}},
		{Dark.Down, [3]float64{251.75, 204.75, 208.5}},
		{Dark.Accent, [3]float64{201.5, 215.75, 255}},
	} {
		col := countdownColor(tc.bg)
		a := float64(col.A) / 255
		for i, v := range [3][2]uint8{{col.R, tc.bg.R}, {col.G, tc.bg.G}, {col.B, tc.bg.B}} {
			linear := linearOf(v[0])*a + linearOf(v[1])*(1-a) // how Gio blends
			if got := encodedOf(linear); math.Abs(got-tc.want[i]) > 1.2 {
				t.Errorf("over %v the countdown is drawn with %v: channel %d comes to %.1f, want %.1f", tc.bg, col, i, got, tc.want[i])
			}
		}
	}
}

// axisNeeds is how wide an axis with s on it has to be at least, in dp.
func axisNeeds(c *Chart, f *frame, s string) float64 {
	return textInset + float64(c.measure(c.gtx(), s, c.Theme.SmallWeight).X)/f.ratio + tagPadRight
}

func TestAxisFitsCountdownAndVolume(t *testing.T) {
	c := newClockChart("2W", (12*24+11)*time.Hour)
	for i := range c.data.Bars { // prices that are narrower than the other two
		b := &c.data.Bars[i]
		b.Open, b.High, b.Low, b.Close = 2, 2, 2, 2
	}
	c.SetSeries(c.data)
	width := func(clock time.Time, volume float64) float64 {
		t.Helper()
		c.now = clock
		last := c.data.Bars[len(c.data.Bars)-1]
		last.Volume = volume
		c.UpdateLastBar(last, nil)
		c.axisW = 0
		c.frame()
		f := &c.last
		texts := []string{f.ps.Conv.PriceLabel(2), scale.FormatVolume(volume)}
		if s := c.text(); s != "" {
			texts = append(texts, s)
		}
		for _, s := range texts {
			if !showsAxisText(c.Chart, &c.ops, s) {
				t.Fatalf("%q isn't on the axis", s)
			}
			if need := axisNeeds(c.Chart, f, s); f.axisW < need {
				t.Fatalf("the axis is %v dp wide, %q needs %v", f.axisW, s, need)
			}
		}
		return f.axisW
	}
	open := c.now
	closed := open.Add(1000 * time.Hour)
	plain := width(closed, 1)
	if w := width(open, 1); w <= plain {
		t.Errorf("%v dp with the countdown, %v without", w, plain)
	}
	if w := width(closed, 888.88e9); w <= plain {
		t.Errorf("%v dp with a wide volume, %v with a narrow one", w, plain)
	}
	c.ShowVolume = false
	c.axisW = 0
	c.frame()
	if c.last.axisW != plain || showsAxisText(c.Chart, &c.ops, "888.88 B") {
		t.Errorf("without volume the axis is %v dp wide, want %v", c.last.axisW, plain)
	}
}

// While the seconds tick, the chart is drawn from the cached scales and body, and the axis and the
// label keep their width. Only the countdown changes.
func TestTickingDoesntRebuild(t *testing.T) {
	c := newClockChart("1h", time.Hour-time.Second)
	for i := range c.data.Bars { // the countdown is the widest text
		b := &c.data.Bars[i]
		b.Open, b.High, b.Low, b.Close, b.Volume = 2, 2, 2, 2, 1
	}
	c.SetSeries(c.data)
	c.frame()
	b, s, w := c.bodyBuilds, c.scaleBuilds, c.last.axisW
	prev := ""
	for range 3600 {
		next, ok := c.frame()
		if !ok || next != c.now.Add(time.Second) {
			t.Fatalf("at %v the next frame is at %v (%v)", c.now, next, ok)
		}
		if c.text() == prev || !showsAxisText(c.Chart, &c.ops, c.text()) {
			t.Fatalf("at %v the countdown is %q, before it was %q", c.now, c.text(), prev)
		}
		if c.bodyBuilds != b || c.scaleBuilds != s || c.last.axisW != w {
			t.Fatalf("%s: body built %d times, scales %d times, axis %v dp, was %v", c.text(), c.bodyBuilds-b, c.scaleBuilds-s, c.last.axisW, w)
		}
		prev = c.text()
		if c.now = next; prev == "00:01" {
			break
		}
	}
	if prev != "00:01" {
		t.Fatalf("ended at %q", prev)
	}
}

// In a chart that is left open, the countdown changes its form and then goes away. After each of
// those the chart is the one that a new one at that time would be. Between them nothing is built.
func TestCountdownFormChanges(t *testing.T) {
	const day = 24 * time.Hour
	c := newClockChart("2W", 10*day+time.Second)
	end := c.now.Add(10*day + time.Second)
	for i := range c.data.Bars { // the countdown is the widest text
		b := &c.data.Bars[i]
		b.Open, b.High, b.Low, b.Close, b.Volume = 2, 2, 2, 2, 1
	}
	c.SetSeries(c.data)
	c.frame()
	widths := map[float64]bool{c.last.axisW: true}
	for _, step := range []struct {
		left time.Duration
		text string
		new  bool
	}{
		{10*day + time.Second, "10d 1h", false},
		{10 * day, "10d 0h", false},
		{10*day - 59*time.Minute, "10d 0h", false},
		{10*day - time.Hour, "9d 23h", true},
		{5 * day, "5d 0h", true},
		{day, "1d 0h", false},
		{day - time.Second, "23:59:59", true},
		{time.Hour, "01:00:00", false},
		{time.Hour - time.Second, "59:59", true},
		{time.Second, "00:01", false},
		{time.Millisecond, "00:00", false},
		{0, "", true},
	} {
		b, s := c.bodyBuilds, c.scaleBuilds
		c.now = end.Add(-step.left)
		next, ok := c.frame()
		if c.text() != step.text || ok != (step.text != "") {
			t.Fatalf("%v before the close the countdown is %q, want %q; next frame at %v (%v)", step.left, c.text(), step.text, next, ok)
		}
		if built := c.scaleBuilds != s; built != step.new || !built && c.bodyBuilds != b {
			t.Fatalf("%q: scales built %d times, body %d times", step.text, c.scaleBuilds-s, c.bodyBuilds-b)
		}
		widths[c.last.axisW] = true
		got := dump(&c.ops).sum
		c.lastOK, c.bodyOK = false, false
		if c.frame(); dump(&c.ops).sum != got {
			t.Fatalf("%q: the chart isn't what a new one draws", step.text)
		}
	}
	if len(widths) < 2 {
		t.Errorf("the axis had %d widths; the test proves nothing", len(widths))
	}
}

// With nobody touching it, a chart draws one frame a second until the bar closes. That frame takes
// the countdown away and asks for no more.
func TestIdleChartStopsAtTheClose(t *testing.T) {
	c := newClockChart("1m", 5300*time.Millisecond)
	end := c.now.Add(5300 * time.Millisecond)
	var texts []string
	for range 20 {
		next, ok := c.frame()
		texts = append(texts, c.text())
		if !ok {
			break
		}
		if !next.After(c.now) || next.Sub(c.now) > time.Second || next.Nanosecond() != 0 {
			t.Fatalf("at %v the next frame is at %v", c.now, next)
		}
		c.now = next.Add(2 * time.Millisecond) // a window is never quite on time
	}
	// The last one before the close has less than a second left.
	want := []string{"00:05", "00:04", "00:03", "00:02", "00:01", "00:00", ""}
	if len(texts) != len(want) {
		t.Fatalf("frames %q, want %q", texts, want)
	}
	for i := range want {
		if texts[i] != want[i] {
			t.Fatalf("frames %q, want %q", texts, want)
		}
	}
	if c.now.Sub(end) > time.Second {
		t.Errorf("the last frame was %v after the close", c.now.Sub(end))
	}
	for _, s := range want[:6] {
		if showsAxisText(c.Chart, &c.ops, s) {
			t.Errorf("%q is still on the axis", s)
		}
	}

	// The next bar starts another one.
	b := c.data.Bars[len(c.data.Bars)-1]
	b.Time += 60
	c.AppendBar(b, nil)
	if _, ok := c.frame(); !ok || c.text() != "00:59" {
		t.Errorf("the new bar's countdown is %q", c.text())
	}
}

// The last price's label covers a price of the axis behind it, also a bold one, whatever digits either has, as on
// tradingview.com. There the label ends 5 px after the text and a bold price 4.7 after a regular one.
func TestAPriceLabelCoversABoldPrice(t *testing.T) {
	c := testChart()
	for _, ratio := range []float32{1, 1.5, 2, 3} {
		gtx := testContext()
		gtx.Metric = unit.Metric{PxPerDp: ratio, PxPerSp: ratio}
		f, ok := c.compute(gtx)
		if !ok {
			t.Fatal("no frame")
		}
		for _, last := range []string{"46,416.87", "47,204.62", "41,111.11", "11,111.11"} {
			box := f.priceTagBox(100, 0, math.Ceil(c.tagTextWidth(gtx, &f, last)))
			for _, tick := range []string{"40,000.00", "45,000.00", "44,000.00", "90,000.00", "11,000.00"} {
				end := float64(f.plot.Max.X) + float64(f.px(textInset)) + c.metrics(gtx, tick, font.Bold).width*axisFontPx(gtx)
				if end > float64(box.Max.X) {
					t.Errorf("%v×: the label of %s ends at %d, the bold %s behind it at %.1f", ratio, last, box.Max.X, tick, end)
				}
			}
		}
	}
}

// The widths of the axis at 1000 × 600 dp where they depend on measuring every digit as 0, as tradingview.com's
// are all as wide as each other (see tagTextWidth; Lightweight Charts measures the 1 as it is). They were read from a page of the library's in 11 px text, and are here for 12 px and for
// tradingview.com's room beside the text, which is 19 where the library has about 20.
// The six inverted log-scale cases whose labels depend on the prices in view (86, 76, 76, 84, 84 and 86) were re-read on the generated
// bars: their numbers are what the code computes on them, and the other fourteen keep the reading from the library.
func TestAxisWidthMeasuresEveryDigitAs0(t *testing.T) {
	btc := func(p float64) float64 { return p }
	moved := func(by, div float64) func(p float64) float64 {
		return func(p float64) float64 { return (p + by) / div }
	}
	// The widths were read with the prices of the series that the fixture was before it was generated, which closed at 46416.87:
	// low and small keep the last close where it was in that series (1416.87 and 0.41637), so that the labels have the same shapes.
	last := fixtureBars(t, 1)[0].Close
	low, small, high := moved(1416.87-last, 1), moved(416.37-last, 1000), moved(900000, 1)
	for _, tc := range []struct {
		typ      Type
		price    func(p float64) float64
		mode     scale.Mode
		inverted bool
		ratio    float32
		back     float64 // bars scrolled back
		want     int     // dp
	}{
		{Columns, btc, scale.Log, false, 2, 0, 104},
		{Columns, btc, scale.Log, false, 2, 400.37, 104},
		{Columns, btc, scale.Log, true, 2, 0, 86},
		{Columns, btc, scale.Log, true, 2, 400.37, 86},
		{Columns, low, scale.Log, false, 2, 400.37, 96},
		{Candles, small, scale.Log, false, 1, 400.37, 84},
		{Candles, small, scale.Normal, false, 2, 400.37, 84},
		{Candles, small, scale.Log, false, 2, 400.37, 84},
		{Candles, small, scale.Log, true, 2, 400.37, 84},
		{Area, small, scale.Log, false, 2, 400.37, 84},
		{Area, small, scale.Log, true, 2, 0, 76},
		{Area, small, scale.Log, true, 2, 400.37, 84},
		{Baseline, small, scale.Log, false, 2, 400.37, 84},
		{Baseline, small, scale.Log, true, 2, 0, 76},
		{Baseline, small, scale.Log, true, 2, 400.37, 84},
		{Columns, small, scale.Log, false, 2, 400.37, 90},
		{Columns, small, scale.Log, true, 2, 0, 84},
		{Columns, small, scale.Log, true, 2, 400.37, 84},
		{Columns, high, scale.Log, false, 2, 400.37, 112},
		{Columns, high, scale.Log, true, 2, 400.37, 104},
	} {
		bars := fixtureBars(t, 3000)
		for i := range bars {
			b := &bars[i]
			b.Open, b.High, b.Low, b.Close = tc.price(b.Open), tc.price(b.High), tc.price(b.Low), tc.price(b.Close)
		}
		c, _ := typeChart(tc.typ, bars)
		c.ShowVolume = false // the browser has no volume label
		// The widths were read with the library's own margins, which decide the prices at the scale's ends.
		c.Margins = Margins{Top: scale.MarginTop, Bottom: scale.MarginBottom}
		c.SetMode(tc.mode)
		c.SetInverted(tc.inverted)
		gtx := testContext()
		gtx.Metric.PxPerDp, gtx.Metric.PxPerSp = tc.ratio, tc.ratio
		gtx.Constraints = layout.Exact(image.Pt(int(1000*tc.ratio), int(600*tc.ratio)))
		var r input.Router
		var ops op.Ops
		for range 4 { // until the range and the axis' width fit each other
			layoutIn(c, &r, &ops, gtx)
			c.view.SetLogicalRange(2840-tc.back, 3008-tc.back)
			c.axisW = 0
		}
		layoutIn(c, &r, &ops, gtx)
		if c.axisW != tc.want {
			t.Errorf("%s, mode %d, inverted %v, %g×, %v bars back: %d dp, want %d", tc.typ.ID(), tc.mode, tc.inverted, tc.ratio, tc.back, c.axisW, tc.want)
		}
	}
}

// Where the labels are when they would overlap or stick out of the plot, as middles of their first
// rows in a plot of 572 dp. The last price only moves to be next to the plot with all its rows. The volume
// label gives way to it on the side it is on, past the plot's edge if there is no room.
func TestLabelsDontOverlap(t *testing.T) {
	const h = 17 // a label's height in dp
	for _, tc := range []struct {
		name                     string
		price, volume, countdown float64
		wantPrice, wantVolume    float64
	}{
		{"far apart", 200, 500, 16, 200, 500},
		{"volume just below", 500, 505, 0, 500, 500 + h},
		{"volume just below a countdown", 500, 505, 16, 500, 516 + h},
		{"volume on the countdown", 500, 520, 16, 500, 516 + h},
		{"volume below the countdown", 500, 540, 16, 500, 540},
		{"volume just above", 500, 495, 16, 500, 500 - h},
		{"at the same height", 500, 500, 16, 500, 500 - h},
		{"no volume", 500, nan, 16, 500, nan},
		{"no price", nan, 570, 0, nan, 564},
		{"at the bottom", 568, nan, 0, 564, nan},
		{"at the bottom with a countdown", 568, nan, 16, 548, nan},
		{"the countdown would be cut off", 555, nan, 16, 548, nan},
		{"just below the plot", 580, nan, 16, 580, nan},
		{"at the top", 3, nan, 16, 8, nan},
		{"only the countdown would be left", -10, nan, 16, 8, nan},
		{"above the plot", -24, nan, 16, -24, nan},
		{"pushed past the bottom", 560, 571, 0, 560, 560 + h},
		{"pushed past the bottom with a countdown", 548, 560, 16, 548, 564 + h},
		{"both at the bottom", 570, 571, 16, 548, 564 + h},
		{"pushed past the top", 12, 8, 16, 12, 12 - h},
	} {
		f := &frame{ratio: 2, plotH: 572}
		p, v := f.placeLabels(tc.price, tc.volume, tc.countdown)
		same := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 || math.IsNaN(a) && math.IsNaN(b) }
		if !same(p, tc.wantPrice) || !same(v, tc.wantVolume) {
			t.Errorf("%s: price at %v and volume at %v, want %v and %v", tc.name, p, v, tc.wantPrice, tc.wantVolume)
		}
	}
}

// In a plot that is too low for both rows there is no countdown, and the price's row is all in it.
func TestNoCountdownInATinyPlot(t *testing.T) {
	for _, ratio := range []float32{1, 1.5, 2} {
		seen := map[bool]bool{}
		for h := 18; h < 60; h++ { // dp
			c := newClockChart("1h", 40*time.Minute)
			gtx := testContext()
			gtx.Metric.PxPerDp, gtx.Metric.PxPerSp = ratio, ratio
			gtx.Constraints = layout.Exact(image.Pt(int(800*ratio), int(math.Ceil((float64(h)+timeAxisHeight)*float64(ratio)))))
			layoutIn(c.Chart, &c.r, &c.ops, gtx)
			f := &c.last
			_, ticks := c.r.WakeupTime()
			rows, below := f.tagRows(0), 0.0
			if ticks {
				rows, below = rows+f.px(countdownRow), f.countdownHeight()
			}
			fits := f.plot.Dy() >= f.tagRows(0)+f.px(countdownRow)
			if seen[ticks] = true; ticks != fits || (c.text() != "") != fits {
				t.Errorf("%g×, %d px high: countdown %q, next frame %v", ratio, f.plot.Dy(), c.text(), ticks)
			}
			for y := -5.0; y <= f.plotH+5; y++ {
				p, _ := f.placeLabels(y, nan, below)
				if top := f.priceTagBox(p, 0, 0).Min.Y; top < -2 || top+rows > f.plot.Dy()+2 { // the library lets it stick out a little
					t.Errorf("%g×, %d px high: a label for %v dp has the rows %d to %d", ratio, f.plot.Dy(), y, top, top+rows)
				}
			}
		}
		if len(seen) != 2 {
			t.Errorf("%g×: countdown %v", ratio, seen)
		}
	}
}

// The last price's label is where it would be without the volume, for every pair of places, and the two
// never overlap where the price's shows. The volume label only moves if they would.
func TestVolumeLabelGivesWay(t *testing.T) {
	f := &frame{ratio: 2, plotH: 100}
	for _, below := range []float64{0, 16} {
		for price := -10.0; price <= 110; price += 0.5 {
			alone, _ := f.placeLabels(price, nan, below)
			for volume := 0.0; volume <= 100; volume += 0.5 {
				_, free := f.placeLabels(nan, volume, 0)
				p, v := f.placeLabels(price, volume, below)
				if p != alone {
					t.Fatalf("the price at %v moves from %v to %v for the volume at %v", price, alone, p, volume)
				}
				clear := func(v float64) bool { return v <= p-tagHeight+1e-9 || v >= p+below+tagHeight-1e-9 }
				if !clear(v) {
					t.Fatalf("the price's label is at %v with %v below, the volume's at %v", p, below, v)
				}
				if v != free && (clear(free) && (free < p) == (volume <= price)) {
					t.Fatalf("price %v, volume %v: the volume's label moves from %v to %v", price, volume, free, v)
				}
			}
		}
	}
}

// The volume label shows the last visible bar's volume, at the top of its column and in its colour.
func TestVolumeLabelFollowsTheLastVisibleBar(t *testing.T) {
	c, frame := typeChart(HollowCandles, fixtureBars(t, 400))
	for _, pan := range []float64{0, 300, 7} {
		c.Pan(pan)
		frame()
		f := &c.last
		if f.volIdx != f.hi {
			t.Fatalf("the label is for bar %d, the last visible one is %d", f.volIdx, f.hi)
		}
		y, col := c.volumeLabel(f)
		b := c.disp.bars[f.hi]
		if want := f.vs.Y(b.Volume); y != want {
			t.Errorf("the label is at %v, the column ends at %v", y, want)
		}
		want := volUp
		if b.Close < b.Open {
			want = volDown
		}
		if col != want {
			t.Errorf("bar %d's label is %v, want %v", f.hi, col, want)
		}
	}
	c.SetType(Renko)
	if frame(); c.last.volIdx != -1 {
		t.Errorf("Renko has a label for the volume of bar %d", c.last.volIdx)
	}
	c.SetType(Candles)
	c.ShowVolume = false
	if frame(); c.last.volIdx != -1 {
		t.Errorf("without volume there is a label for that of bar %d", c.last.volIdx)
	}
}

// A volume that isn't a number has no column and no label, and leaves the others where they are: the
// scale fits the largest of them, and the label is at the top of the last one's column.
func TestVolumesThatArentNumbers(t *testing.T) {
	for _, typ := range []Type{Candles, HollowCandles, Bars, HeikinAshi, Line, Columns} {
		for _, v := range []float64{nan, math.Inf(1), math.Inf(-1)} {
			for _, at := range [][]int{{300}, {399}, {300, 398, 399}} {
				bars := fixtureBars(t, 400)
				for _, i := range at {
					bars[i].Volume = v
				}
				c, _ := typeChart(typ, bars)
				f := &c.last
				vmax, last := 0.0, 0
				for i := f.lo; i <= f.hi; i++ {
					if finite(bars[i].Volume) {
						vmax, last = max(vmax, bars[i].Volume), i
					}
				}
				if f.vs.Min != 0 || f.vs.Max != vmax || f.volIdx != last {
					t.Errorf("%s with a volume of %v at %v: a scale of %v to %v and a label for bar %d, want 0 to %v and %d", typ.ID(), v, at, f.vs.Min, f.vs.Max, f.volIdx, vmax, last)
					continue
				}
				cols := slices.Concat(c.batch.upVol, c.batch.downVol)
				if want := f.dhi - f.dlo + 1 - len(at); len(cols) != want {
					t.Errorf("%s with a volume of %v at %v: %d columns, want %d", typ.ID(), v, at, len(cols), want)
				}
				y, _ := c.volumeLabel(f)
				x := centre(f, last)
				k := slices.IndexFunc(cols, func(r rect) bool { return r.x0 <= x && x < r.x1 })
				if k < 0 || f.px(y) != cols[k].y0 || y < scale.VolMarginTop*f.plotH-1 || y > f.plotH {
					t.Errorf("%s with a volume of %v at %v: the label is at %v of %v dp", typ.ID(), v, at, y, f.plotH)
				}
			}
		}
	}
}

// The types that are a line have a dot on it at the hovered bar, where that has a price.
func TestCrosshairMarker(t *testing.T) {
	for _, typ := range Types {
		var want bool
		switch typ {
		case Line, LineMarkers, StepLine, Area, Baseline, Kagi:
			want = true
		}
		c, frame := typeChart(typ, fixtureBars(t, 3000))
		if _, _, ok := c.crosshairMarker(&c.last); ok {
			t.Errorf("%s: a marker without the crosshair", typ.ID())
		}
		c.SetHover(f32.Pt(700, 300))
		frame()
		f := &c.last
		pt, r, ok := c.crosshairMarker(f)
		if ok != want {
			t.Errorf("%s: marker %v", typ.ID(), ok)
		}
		if !ok {
			continue
		}
		x, y := f.px(f.view.X(float64(f.hover))), f.ps.Y(c.disp.bars[f.hover].Close)*2
		if pt != f32.Pt(float32(x), float32(y)) || r != 8 {
			t.Errorf("%s: radius %v at %v, want 8 at (%d,%v)", typ.ID(), r, pt, x, y)
		}
		c.disp.bars[f.hover].Close = nan
		if _, _, ok := c.crosshairMarker(f); ok {
			t.Errorf("%s: a marker on a bar without a price", typ.ID())
		}
	}
	// At 1× the dot is in the middle of the pixel column that the crosshair is, as Lightweight Charts
	// has it.
	c, _ := typeChart(Line, fixtureBars(t, 400))
	f := c.last
	f.ratio, f.hover, f.hoverPane = 1, 395, 0
	pt, r, _ := c.crosshairMarker(&f)
	if x := float32(f.px(f.view.X(395))) + 0.5; pt.X != x || r != 4.5 {
		t.Errorf("1×: radius %v at column %v, want 4.5 at %v", r, pt.X, x)
	}
}

// Counting follows what the last layout drew: the countdown, or none once the bar has closed, the chart is
// scrolled back or it has no data.
func TestCounting(t *testing.T) {
	c := newClockChart("1h", 40*time.Minute)
	if c.Counting() {
		t.Error("counting before the first layout")
	}
	if c.frame(); !c.Counting() {
		t.Error("not counting while the last bar is open")
	}
	c.now = c.now.Add(time.Hour)
	if c.frame(); c.Counting() {
		t.Error("counting after the last bar closed")
	}
	c = newClockChart("1h", 40*time.Minute)
	c.frame()
	c.SetSeries(nil)
	if c.frame(); c.Counting() {
		t.Error("counting without data")
	}
}
