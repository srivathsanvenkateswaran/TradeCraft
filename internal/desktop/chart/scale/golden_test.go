package scale

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"testing"
	"time"
)

// testdata/lwc_golden.json was read from Lightweight Charts v5.2.1 (web/vendor) in Chrome: a
// page created a chart with web/js/chart.js's options, fed it the bars below, and recorded
// every label the time and price axes drew (fillText), with the axis width, pane height, bar
// spacing and right offset it ended up with. These tests rebuild the same scales here and
// expect the same labels.
type golden struct {
	Name       string  `json:"name"`
	Seed       int64   `json:"seed"`
	Vol        int64   `json:"vol"`
	Start      int64   `json:"start"`
	Step       int64   `json:"step"`
	N          int     `json:"n"`
	StartTicks int64   `json:"startTicks"`
	Tick       float64 `json:"tick"`
	Flat       bool    `json:"flat"`

	Width       float64 `json:"width"`
	PaneHeight  float64 `json:"paneHeight"`
	Spacing     float64 `json:"spacing"`
	RightOffset float64 `json:"rightOffset"`
	TimeLabels  []struct {
		Text string  `json:"text"`
		X    float64 `json:"x"`
		Bold bool    `json:"bold"`
	} `json:"timeLabels"`
	PriceLabels []struct {
		Text string  `json:"text"`
		Y    float64 `json:"y"`
	} `json:"priceLabels"`
	Crosshair string `json:"crosshair"`
}

type bar struct {
	t          int64
	o, h, l, c float64
}

// bars is the page's generator: a Park-Miller random walk in whole ticks.
func (g golden) bars() []bar {
	s, p := g.Seed, g.StartTicks
	next := func() int64 { s = s * 16807 % 2147483647; return s }
	out := make([]bar, g.N)
	for i := range out {
		o := p
		move := next()%(2*g.Vol+1) - g.Vol
		if g.Flat {
			move = 0
		}
		p = max(1, p+move)
		var up, down int64
		if !g.Flat {
			up = next() % (g.Vol + 1)
			down = next() % (g.Vol + 1)
		}
		hi := max(o, p) + up
		lo := max(1, min(o, p)-down)
		out[i] = bar{g.Start + int64(i)*g.Step, float64(o) * g.Tick, float64(hi) * g.Tick, float64(lo) * g.Tick, float64(p) * g.Tick}
	}
	return out
}

func loadGolden(t *testing.T) []golden {
	return loadJSON[[]golden](t, "testdata/lwc_golden.json")
}

func loadJSON[T any](t *testing.T, path string) (v T) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestGoldenTimeLabels(t *testing.T) {
	for _, g := range loadGolden(t) {
		bs := g.bars()
		times := make([]int64, len(bs))
		for i, b := range bs {
			times[i] = b.t
		}
		w := make([]Weight, len(times))
		FillWeights(times, w, 0)
		var tm TickMarks
		tm.SetPoints(w, 0)
		v := View{Width: g.Width, Spacing: g.Spacing, RightOffset: g.RightOffset, N: g.N}
		got := Labels(v, &tm, times, FontSize, intradayFmt)
		// The library draws the regular labels, then the bold ones; compare left to right.
		sort.Slice(g.TimeLabels, func(i, j int) bool { return g.TimeLabels[i].X < g.TimeLabels[j].X })
		if len(got) != len(g.TimeLabels) {
			t.Errorf("%s: %d labels, want %d\n got %v\nwant %v", g.Name, len(got), len(g.TimeLabels), got, g.TimeLabels)
			continue
		}
		for i, want := range g.TimeLabels {
			l := got[i]
			if l.Text != want.Text || l.Bold != want.Bold || math.Abs(l.X-want.X) > 0.01 {
				t.Errorf("%s: label %d = %q bold=%v at %.2f, want %q bold=%v at %.2f", g.Name, i, l.Text, l.Bold, l.X, want.Text, want.Bold, want.X)
			}
		}
		// The page asked for the crosshair on the last bar; the chart keeps it on screen.
		_, hi := v.Visible()
		want := time.Unix(times[hi], 0).UTC().Format("Mon") + " " + g.Crosshair
		if s := CrosshairTime(times[hi], intradayFmt); s != want {
			t.Errorf("%s: crosshair %q, want %q", g.Name, s, want)
		}
	}
}

// visiblePrices is the price range of the bars v shows, which the price scale fits.
func visiblePrices(bs []bar, v View) (pmin, pmax float64) {
	lo, hi := v.Visible()
	pmin, pmax = math.Inf(1), math.Inf(-1)
	for _, b := range bs[lo : hi+1] {
		pmin, pmax = math.Min(pmin, b.l), math.Max(pmax, b.h)
	}
	return pmin, pmax
}

// checkPriceLabels compares ticks with the price labels the library drew, top down. It draws
// them at y plus a fraction of a pixel to centre the glyphs.
func (g golden) checkPriceLabels(t *testing.T, ticks []PriceTick) {
	t.Helper()
	if len(ticks) != len(g.PriceLabels) {
		t.Errorf("%s: %d price labels, want %d\n got %v\nwant %v", g.Name, len(ticks), len(g.PriceLabels), ticks, g.PriceLabels)
		return
	}
	sort.Slice(ticks, func(i, j int) bool { return ticks[i].Y < ticks[j].Y })
	sort.Slice(g.PriceLabels, func(i, j int) bool { return g.PriceLabels[i].Y < g.PriceLabels[j].Y })
	for i, want := range g.PriceLabels {
		if s := ticks[i].Label; s != want.Text || math.Abs(ticks[i].Y-want.Y) > 1 {
			t.Errorf("%s: price label %d = %q at %.2f, want %q at %.2f", g.Name, i, s, ticks[i].Y, want.Text, want.Y)
		}
	}
}

func TestGoldenPriceLabels(t *testing.T) {
	for _, g := range loadGolden(t) {
		bs := g.bars()
		v := View{Width: g.Width, Spacing: g.Spacing, RightOffset: g.RightOffset, N: g.N}
		pmin, pmax := visiblePrices(bs, v)
		minMove := MinMove(Precision(bs[len(bs)-1].c))
		g.checkPriceLabels(t, NewPriceScale(g.PaneHeight, pmin, pmax, minMove).Ticks(FontSize, minMove))
	}
}

// testdata/lwc_modes_golden.json was recorded by testdata/lwc_modes.html: the price labels of
// five of the sets above in each price scale mode, and one more set in normal mode whose labels
// would be just too close together, so the library draws every second one.
type modeGolden struct {
	golden
	Mode         int  `json:"mode"` // PriceScaleMode, in the same order as Mode
	InvertScale  bool `json:"invertScale"`
	LogicalRange struct {
		From, To float64
	} `json:"logicalRange"`
}

func TestGoldenModePriceLabels(t *testing.T) {
	gs := loadJSON[[]modeGolden](t, "testdata/lwc_modes_golden.json")
	if len(gs) != 21 {
		t.Fatalf("%d cases, want 5 sets in 4 modes and the thinned one", len(gs))
	}
	for _, g := range gs {
		t.Run(fmt.Sprintf("%s/mode %d inverted %v", g.Name, g.Mode, g.InvertScale), func(t *testing.T) {
			bs := g.bars()
			v := View{Width: g.Width, Spacing: g.Spacing, RightOffset: g.RightOffset, N: g.N}
			if l, r := v.Logical(); math.Abs(l-g.LogicalRange.From) > 1e-6 || math.Abs(r-g.LogicalRange.To) > 1e-6 {
				t.Fatalf("visible range %v..%v, want %+v", l, r, g.LogicalRange)
			}
			pmin, pmax := visiblePrices(bs, v)
			first, _ := v.Strict()
			c := Conv{Mode: Mode(g.Mode), Base: bs[max(first, 0)].c}
			minMove := MinMove(Precision(bs[len(bs)-1].c))
			g.checkPriceLabels(t, NewPriceScaleIn(g.PaneHeight, pmin, pmax, minMove, c, g.InvertScale).Ticks(FontSize, minMove))
		})
	}
}
