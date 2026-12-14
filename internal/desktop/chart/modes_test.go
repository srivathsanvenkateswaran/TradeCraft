package chart

import (
	"math"
	"slices"
	"testing"
	"unsafe"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
)

var allModes = []scale.Mode{scale.Normal, scale.Log, scale.Percent, scale.Indexed}

func TestAltKeysSwitchModes(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	send := func(e key.Event) {
		r.Queue(e)
		layoutFrame(c, &r, &ops)
	}
	press := func(n key.Name) { send(key.Event{Name: n, Modifiers: key.ModAlt, State: key.Press}) }
	for _, tc := range []struct {
		key  key.Name
		want scale.Mode
	}{{"L", scale.Log}, {"P", scale.Percent}, {"P", scale.Normal}, {"L", scale.Log}, {"L", scale.Normal}} {
		press(tc.key)
		if c.Mode() != tc.want || c.last.ps.Conv.Mode != tc.want {
			t.Fatalf("⌥%s: mode %d, drawn in %d, want %d", tc.key, c.Mode(), c.last.ps.Conv.Mode, tc.want)
		}
		send(key.Event{Name: tc.key, Modifiers: key.ModAlt, State: key.Release})
		if c.Mode() != tc.want {
			t.Fatalf("letting go of ⌥%s changed the mode to %d", tc.key, c.Mode())
		}
	}
	press("I")
	if !c.Inverted() || !c.last.ps.Inverted || c.last.vs.Inverted {
		t.Fatalf("⌥I: inverted %v, prices drawn so %v, volume %v", c.Inverted(), c.last.ps.Inverted, c.last.vs.Inverted)
	}
	send(key.Event{Name: "I", Modifiers: key.ModAlt, State: key.Release})
	press("I")
	if c.Inverted() {
		t.Fatal("⌥I again")
	}
	send(key.Event{Name: "I", Modifiers: key.ModAlt, State: key.Release})
	for _, mods := range []key.Modifiers{0, key.ModShift, key.ModAlt | key.ModShift, key.ModAlt | key.ModCommand, key.ModAlt | key.ModCtrl} {
		for _, n := range []key.Name{"L", "P", "I"} {
			send(key.Event{Name: n, Modifiers: mods, State: key.Press})
		}
	}
	if c.Mode() != scale.Normal || c.Inverted() {
		t.Fatalf("other modifiers: mode %d, inverted %v", c.Mode(), c.Inverted())
	}
}

// ToggleMode is what ⌥L and ⌥P do, for the shell to call. Percent and indexed turn auto scale on; the
// log scale, and the way back to prices, leave it as it is, as on tradingview.com (measurements file,
// section 9.3) and in Lightweight Charts' PriceScale.setMode.
func TestToggleMode(t *testing.T) {
	c := testChart()
	c.Shortcuts = false
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	for _, tc := range []struct {
		m, want scale.Mode
		auto    bool
	}{{scale.Log, scale.Log, false}, {scale.Percent, scale.Percent, true}, {scale.Percent, scale.Normal, false},
		{scale.Indexed, scale.Indexed, true}, {scale.Log, scale.Log, false}, {scale.Log, scale.Normal, false}} {
		c.SetAutoScale(false)
		c.ToggleMode(tc.m)
		layoutFrame(c, &r, &ops)
		if c.Mode() != tc.want || c.last.ps.Conv.Mode != tc.want || c.AutoScale() != tc.auto {
			t.Fatalf("ToggleMode(%d): mode %d, drawn in %d, auto %v, want %d and %v", tc.m, c.Mode(), c.last.ps.Conv.Mode, c.AutoScale(), tc.want, tc.auto)
		}
	}
}

// A key that is held arrives as one press after another.
func TestHeldKeysToggleOnce(t *testing.T) {
	down := func(m *mouse, n key.Name) { m.key(n, key.ModAlt, key.Press) }
	for _, tc := range []struct {
		name string
		up   func(m *mouse) // what comes between two presses of ⌥L
	}{
		{"L released", func(m *mouse) { m.key("L", key.ModAlt, key.Release) }},
		// L's release then has no ⌥ and doesn't reach the chart.
		{"⌥ released first", func(m *mouse) { m.key(key.NameAlt, 0, key.Release); m.key("L", 0, key.Release) }},
		{"⌥ released first, as on Windows", func(m *mouse) {
			m.key(key.NameAlt, key.ModShift, key.Release)
			m.key(key.NameAlt, key.ModAlt|key.ModShift, key.Press)
		}},
		// No release comes after the window lost the focus, only Gio's Cancel.
		{"focus lost", (*mouse).cancel},
		{"another key", func(m *mouse) { down(m, "I") }},
	} {
		c := testChart()
		m := newMouse(c)
		for range 5 {
			down(m, "L")
			if c.Mode() != scale.Log {
				t.Fatalf("%s: holding ⌥L changed the mode to %d", tc.name, c.Mode())
			}
		}
		tc.up(m)
		for range 5 {
			down(m, "L")
			if c.Mode() != scale.Normal {
				t.Fatalf("%s: the second ⌥L left mode %d", tc.name, c.Mode())
			}
		}
	}
	c := testChart()
	m := newMouse(c)
	for range 3 {
		down(m, "I")
		if !c.Inverted() {
			t.Fatal("holding ⌥I turned the scale back")
		}
	}
	m.key("I", key.ModAlt, key.Press)
	down(m, "P")
	m.key("I", key.ModAlt, key.Release) // of the key before, while P is held
	for range 3 {
		down(m, "P")
		if c.Mode() != scale.Percent {
			t.Fatal("holding ⌥P turned percent off")
		}
	}
}

// Percent and Indexed measure from the open of the first bar in view, as TradingView's main series does
// (measurements 31.5), on bars whose opens and closes differ.
func TestPercentBaseIsFirstVisibleOpen(t *testing.T) {
	for _, mode := range []scale.Mode{scale.Percent, scale.Indexed} {
		c := testChart()
		c.SetMode(mode)
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		seen := map[float64]bool{}
		for _, pan := range []float64{0, 300, 37, -120, 1e6} { // the last one is past the first bar
			c.Pan(pan)
			layoutFrame(c, &r, &ops)
			f := &c.last
			lo, _ := f.view.Strict()
			want := c.disp.bars[max(lo, 0)].Open
			if want == c.disp.bars[max(lo, 0)].Close {
				t.Fatal("the bar opens where it closes")
			}
			if f.ps.Conv.Mode != mode || f.ps.Conv.Base != want {
				t.Fatalf("panned by %v: mode %d from %v, want mode %d from %v", pan, f.ps.Conv.Mode, f.ps.Conv.Base, mode, want)
			}
			seen[want] = true
			at, label := 0.0, "0.00%"
			if mode == scale.Indexed {
				at, label = 100, "100.00"
			}
			k := slices.IndexFunc(f.ticks, func(p scale.PriceTick) bool { return p.Logical == at })
			if k < 0 || f.ticks[k].Label != label || math.Abs(f.ticks[k].Price-want) > 1e-9 {
				t.Fatalf("panned by %v: no tick %s at %v in %v", pan, label, want, f.ticks)
			}
		}
		if len(seen) < 4 {
			t.Fatalf("only %d bases", len(seen))
		}

	}
}

// A bar without an open can't be the base: the next one in view is.
func TestABarWithoutAnOpenIsPassedOver(t *testing.T) {
	for _, mode := range []scale.Mode{scale.Percent, scale.Indexed} {
		c := testChart()
		c.SetMode(mode)
		var r input.Router
		var ops op.Ops
		c.view.RightOffset = -500
		layoutFrame(c, &r, &ops)
		lo := c.last.lo
		for i, v := range []float64{nan, math.Inf(1), nan} {
			c.data.Bars[lo+i].Open = v
		}
		c.dataVer++
		layoutFrame(c, &r, &ops)
		if got, want := c.last.ps.Conv.Base, c.disp.bars[lo+3].Open; c.last.lo != lo || got != want {
			t.Fatalf("mode %d: the first three bars have no open: base %v, want %v", mode, got, want)
		}
	}
}

func TestAutoOffFreezesTheRange(t *testing.T) {
	for _, mode := range allModes {
		c := testChart()
		c.SetMode(mode)
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		conv, want := c.last.ps.Conv, c.last.ps.Range()
		c.SetAutoScale(false)
		c.Pan(300)
		layoutFrame(c, &r, &ops)
		if got := c.last.ps.Range(); got != want || c.AutoScale() || c.last.ps.Conv.Log != conv.Log {
			t.Fatalf("mode %d: %v, was %v; auto %v, log formula %v, was %v", mode, got, want, c.AutoScale(), c.last.ps.Conv.Log, conv.Log)
		}
		c.SetAutoScale(false) // it is off already
		c.SetInverted(true)
		c.SetLines([]Overlay{{Label: "far", Width: 1, Values: constant(2000, 1000)}})
		layoutFrame(c, &r, &ops)
		if got := c.last.ps.Range(); got != want || !c.last.ps.Inverted {
			t.Fatalf("mode %d: inverted %v, with %v, was %v", mode, c.last.ps.Inverted, got, want)
		}
		c.SetAutoScale(true)
		layoutFrame(c, &r, &ops)
		if got := c.last.ps.Range(); got == want || !c.AutoScale() {
			t.Fatalf("mode %d: auto %v, still shows %v", mode, c.AutoScale(), got)
		}
	}
}

// A range belongs to a mode and to a series. Off then means the one the next frame fits.
func TestAutoOffWithoutARangeToKeep(t *testing.T) {
	for _, tc := range []struct {
		name   string
		before func(c *Chart)
	}{
		{"another mode", func(c *Chart) { c.SetMode(scale.Log) }},
		{"another type", func(c *Chart) { c.SetType(Columns) }},
		{"other bars", func(c *Chart) { c.SetSeries(xrpChart().data) }},
	} {
		var r input.Router
		var ops op.Ops
		auto, c := testChart(), testChart()
		layoutFrame(auto, &r, &ops)
		tc.before(auto)
		layoutFrame(auto, &r, &ops)
		layoutFrame(c, &r, &ops)
		tc.before(c)
		c.SetAutoScale(false)
		if c.AutoScale() {
			t.Errorf("%s: auto is on", tc.name)
		}
		layoutFrame(c, &r, &ops)
		if c.last.ps != auto.last.ps {
			t.Errorf("%s: %+v, want %+v", tc.name, c.last.ps, auto.last.ps)
		}
		c.Pan(200)
		layoutFrame(c, &r, &ops)
		if c.last.ps.Range() != auto.last.ps.Range() {
			t.Errorf("%s: the range moved to %v", tc.name, c.last.ps.Range())
		}
	}

	// And the other way round: percent, a new type or a new series starts with Auto on. The log scale
	// doesn't (TestModeKeepsAManualRange).
	for _, change := range []func(c *Chart){
		func(c *Chart) { c.SetMode(scale.Percent) },
		func(c *Chart) { c.SetType(Area) },
		func(c *Chart) { c.SetSeries(xrpChart().data) },
	} {
		c := testChart()
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		c.SetAutoScale(false)
		change(c)
		if !c.AutoScale() || c.manual != nil {
			t.Errorf("auto is %v with the range %v", c.AutoScale(), c.manual)
		}
	}
}

func TestLogScaleWithZeroPricesDraws(t *testing.T) {
	for _, typ := range Types {
		for _, prices := range [][]float64{{0}, {-1}, {0, -1}, {0, -1, 5}, {3, 0, 2}} {
			bars := testBars(400)
			for i := range bars {
				b, p := &bars[i], prices[i/7%len(prices)]
				b.Open, b.High, b.Low, b.Close = p, p, p, p
			}
			c, frame := typeChart(typ, bars)
			c.SetMode(scale.Log)
			frame()
			if len(c.disp.bars) == 0 {
				continue // a box of 0
			}
			f := &c.last
			if !c.lastOK || len(f.ticks) == 0 {
				t.Fatalf("%s of %v: drawn %v, with %d ticks", typ.ID(), prices, c.lastOK, len(f.ticks))
			}
			for _, p := range f.ticks {
				if !finite(p.Price) || !finite(p.Y) || !finite(p.Logical) || p.Label == "—" {
					t.Fatalf("%s of %v: tick %+v", typ.ID(), prices, p)
				}
			}
			for _, b := range c.disp.bars {
				if y := f.ps.Y(b.Close); !finite(y) {
					t.Fatalf("%s of %v: the price %v is at %v", typ.ID(), prices, b.Close, y)
				}
			}
		}
	}
}

// An open of 0 leaves nothing to measure from: the frame shows prices, as it does without any open.
func TestAZeroOpenShowsPrices(t *testing.T) {
	for _, mode := range []scale.Mode{scale.Percent, scale.Indexed} {
		for _, without := range []bool{false, true} { // no open at all instead of an open of 0
			c := testChart()
			c.SetMode(mode)
			var r input.Router
			var ops op.Ops
			layoutFrame(c, &r, &ops)
			lo := c.last.lo
			for i := lo - 5; i < lo+5; i++ { // which bar is the first depends on the axis' width, too
				c.data.Bars[i].Open = 0
			}
			if without {
				for i := range c.data.Bars {
					c.data.Bars[i].Open = nan
				}
				// Candles without an open aren't drawn, so there has to be something else to fit.
				c.SetLines([]Overlay{{Label: "EMA", Width: 1, Values: constant(len(c.data.Bars), 100)}})
			}
			c.dataVer++
			layoutFrame(c, &r, &ops)
			f := &c.last
			if !c.lastOK || len(f.ticks) == 0 || c.Mode() != mode {
				t.Fatalf("drawn %v, %d ticks, mode %d", c.lastOK, len(f.ticks), c.Mode())
			}
			for _, p := range f.ticks {
				if p.Label != scale.FormatFixed(p.Price, f.decimals) {
					t.Fatalf("a tick at %v says %q", p.Price, p.Label)
				}
			}
			normal := c.last.ps
			normal.Conv = scale.Conv{Fixed: true, Decimals: c.last.decimals}
			if c.last.ps != normal {
				t.Fatalf("the scale is %+v", c.last.ps)
			}
			if without {
				continue
			}

			// A range in percent says nothing about prices, so this frame fits the bars even with
			// Auto off, and the next one with a base has the old range again.
			c.Pan(-100)
			layoutFrame(c, &r, &ops)
			want := c.last.ps.Range()
			if c.last.ps.Conv.Mode != mode {
				t.Fatal("panned past the 0, still no base")
			}
			c.SetAutoScale(false)
			c.Pan(100)
			layoutFrame(c, &r, &ops)
			if c.last.ps != normal {
				t.Fatalf("with a range in percent the scale is %+v, want %+v", c.last.ps, normal)
			}
			c.Pan(-100)
			layoutFrame(c, &r, &ops)
			if got := c.last.ps.Range(); got != want || c.last.ps.Conv.Mode != mode {
				t.Fatalf("back in mode %d with %v, want %v", c.last.ps.Conv.Mode, got, want)
			}
		}
	}
}

func TestModeChangesRebuildTheBody(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	for _, tc := range []struct {
		name   string
		change func()
		same   bool // the picture stays
	}{
		{"log", func() { c.SetMode(scale.Log) }, false},
		{"percent", func() { c.SetMode(scale.Percent) }, false},
		{"another percent base", func() { c.Pan(50) }, false},
		{"indexed", func() { c.SetMode(scale.Indexed) }, false},
		{"another index base", func() { c.Pan(50) }, false},
		{"inverted", func() { c.SetInverted(true) }, false},
		{"upright", func() { c.SetInverted(false) }, false},
		{"normal", func() { c.SetMode(scale.Normal) }, false},
		{"auto off", func() { c.SetAutoScale(false) }, true},
		{"panned with auto off", func() { c.Pan(300) }, false},
		{"auto on", func() { c.SetAutoScale(true) }, false},
	} {
		before, b, s := dump(&c.body).sum, c.bodyBuilds, c.scaleBuilds
		tc.change()
		layoutFrame(c, &r, &ops)
		if c.bodyBuilds != b+1 || c.scaleBuilds != s+1 {
			t.Fatalf("%s: body built %d times and scales %d times, want once", tc.name, c.bodyBuilds-b, c.scaleBuilds-s)
		}
		after := dump(&c.body).sum
		if (after == before) != tc.same {
			t.Fatalf("%s: the body is as it was: %v", tc.name, after == before)
		}
		layoutFrame(c, &r, &ops)
		if c.bodyBuilds != b+1 || c.scaleBuilds != s+1 {
			t.Fatalf("%s: the next frame built it again", tc.name)
		}
		// What is on screen is what a chart without the cache shows.
		c.bodyOK, c.lastOK = false, false
		layoutFrame(c, &r, &ops)
		if dump(&c.body).sum != after {
			t.Fatalf("%s: the cached body isn't what a new one draws", tc.name)
		}
	}
}

// showsAxisText is whether o draws s in the axes' size and weight.
func showsAxisText(c *Chart, o *op.Ops, s string) bool {
	return showsAxisTextIn(c, o, s, c.Theme.SmallWeight)
}

// showsAxisTextIn is whether o draws s in the axes' size and in weight w, as one path (axisText) or glyph by
// glyph (axisValue, which the labels of the last values and the countdown are drawn with). The shaper keeps
// one path for a string in a weight, and the chart one for a glyph at a place between two pixels, so
// drawing it again reaches the same op lists.
func showsAxisTextIn(c *Chart, o *op.Ops, s string, w font.Weight) bool {
	got := dump(o)
	for _, draw := range []func(layout.Context){
		func(gtx layout.Context) { c.axisText(gtx, s, c.Theme.Text, w, 0, 0) },
		func(gtx layout.Context) { c.axisValue(gtx, s, c.Theme.Text, w, 0, 0) },
	} {
		gtx := c.gtx()
		draw(gtx)
		want := dump(gtx.Ops)
		all := len(want.lists) > 1
		for l := range want.lists {
			if _, ok := got.lists[l]; !ok && l != unsafe.Pointer(&gtx.Ops.Internal) {
				all = false
			}
		}
		if all {
			return true
		}
	}
	return false
}

// The ticks, the last price and the crosshair's price are all in the mode's units, also right after
// a pan changed the base, and the axis is wide enough for them.
func TestAxisTextsAreInTheModesUnits(t *testing.T) {
	for _, mode := range allModes {
		for _, inverted := range []bool{false, true} {
			c, frame := typeChart(Candles, fixtureBars(t, 3000))
			c.SetMode(mode)
			c.SetInverted(inverted)
			frame()
			for _, pan := range []float64{0, 150, 333} {
				c.Pan(pan)
				var r input.Router
				var ops op.Ops
				layoutFrame(c, &r, &ops)
				c.SetHover(f32.Pt(500, 300))
				b := c.bodyBuilds
				layoutFrame(c, &r, &ops) // keeps the body and the scales
				if c.bodyBuilds != b {
					t.Fatal("hovering built the body again")
				}
				f := &c.last
				text := func(p float64) string {
					base := c.disp.bars[f.lo].Open
					switch mode {
					case scale.Percent:
						return scale.FormatPercent((p - base) / base * 100)
					case scale.Indexed:
						return scale.FormatIndexed(p / base * 100)
					}
					return scale.FormatPrice(p)
				}
				last, cross := c.disp.bars[f.tagIdx].Close, f.ps.Price(f.hoverY)
				texts := []string{text(last), text(cross)}
				for _, p := range f.ticks {
					switch {
					case !f.ps.LabelShows(p.Y):
					case p.Bold:
						if s := text(p.Price); !showsAxisTextIn(c, &ops, s, font.Bold) {
							t.Fatalf("mode %d, inverted %v, panned by %v: %q isn't on the axis in bold", mode, inverted, pan, s)
						}
					default:
						texts = append(texts, text(p.Price))
					}
				}
				for _, s := range texts {
					if !showsAxisText(c, &ops, s) {
						t.Fatalf("mode %d, inverted %v, panned by %v: %q isn't on the axis", mode, inverted, pan, s)
					}
					if w := float64(c.measure(c.gtx(), s, font.Normal).X) / f.ratio; f.axisW < textInset+w+tagPadRight {
						t.Fatalf("mode %d: %q is %v dp wide on an axis of %v", mode, s, w, f.axisW)
					}
				}
				if mode == scale.Percent || mode == scale.Indexed {
					if s := scale.FormatPrice(last); showsAxisText(c, &ops, s) {
						t.Fatalf("mode %d: the axis has the price %s", mode, s)
					}
				}
			}
		}
	}
}

// Overlays are on the series' scale, whatever it measures.
func TestOverlaysFollowTheMode(t *testing.T) {
	for _, mode := range allModes {
		for _, inverted := range []bool{false, true} {
			c, frame := typeChart(Line, fixtureBars(t, 400))
			closes := make([]float64, 400)
			for i := range closes {
				closes[i] = c.data.Bars[i].Close * 1.02
			}
			c.SetLines([]Overlay{{Label: "2% up", Width: 1, Values: closes}})
			c.SetMode(mode)
			c.SetInverted(inverted)
			frame()
			f := &c.last
			for k, p := range c.batch.line { // the overlay's, which is drawn last
				if want := at(f, f.dlo+k, closes[f.dlo+k]); math.Abs(float64(p.X-want.X)) > 0.01 || math.Abs(float64(p.Y-want.Y)) > 0.01 {
					t.Fatalf("mode %d: bar %d is at %v, want %v", mode, f.dlo+k, p, want)
				}
			}
			above := f.ps.Y(closes[f.hi]) < f.ps.Y(c.data.Bars[f.hi].Close)
			if above == inverted {
				t.Fatalf("mode %d, inverted %v: 2%% more is above %v", mode, inverted, above)
			}
		}
	}
}

// Upside down, a merged column still goes from its highest high to its lowest low.
func TestMergedColumnsInverted(t *testing.T) {
	for _, typ := range []Type{Candles, Bars} {
		c, _ := typeChart(typ, fixtureBars(t, 3000))
		c.SetInverted(true)
		f := frameAt(t, c, 0.5, 8, 1)
		c.seriesRects(f)
		rows := map[int][2]int{}
		for _, r := range slices.Concat(c.batch.up, c.batch.down) {
			rows[r.x0] = [2]int{r.y0, r.y1}
		}
		for i := f.dlo; i <= f.dhi; i++ {
			b, got := c.disp.bars[i], rows[centre(f, i)]
			if low, high := priceY(f, b.Low), priceY(f, b.High); got[0] > low || got[1] <= high {
				t.Fatalf("%s: bar %d is in rows %d to %d, its column has %v", typ.ID(), i, low, high, got)
			}
		}
	}
}

// In Percent and Indexed the library draws a solid line at the base, over the grid and under the
// series. A frame that falls back to prices has none.
func TestBaseLineInPercentAndIndexed(t *testing.T) {
	for _, mode := range allModes {
		c, frame := typeChart(Candles, fixtureBars(t, 400))
		c.SetMode(mode)
		frame()
		f := &c.last
		var want []rect
		if mode == scale.Percent || mode == scale.Indexed {
			y := priceY(f, c.disp.bars[f.lo].Open)
			want = []rect{{0, y - 1, f.plot.Dx(), y + 1}}
		}
		if !slices.Equal(c.batch.percentBase, want) {
			t.Errorf("mode %d: %v, want %v", mode, c.batch.percentBase, want)
		}
		for i := range c.data.Bars {
			c.data.Bars[i].Open = 0
		}
		c.dataVer++
		frame()
		if len(c.batch.percentBase) != 0 {
			t.Errorf("mode %d: %v without a base", mode, c.batch.percentBase)
		}
	}
}
