package bench

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// fixtureChart is a chart of the fixture's 50,000 bars in a window of 1280 by 800 that has drawn it.
func fixtureChart(t *testing.T) (*chart.Chart, *kittest.Window) {
	t.Helper()
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	c := chart.New(text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())), chart.ThemeFor(theme.Dark))
	c.SetSeries(&chart.Data{Symbol: fixture.Symbol, Tf: fixture.Tf, Bars: bars})
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { c.Layout(gtx) })
	w.Frame()
	return c, w
}

// The steps are those that docs/desktop-perf.md's numbers were measured with. The table is what the desktop
// app's own code (cmd/tradecraft-desktop/diag.go at f33cf02) made of the chart before it moved here: 100
// frames, a tenth of a second apart, and every tenth of them written down. A step depends on those before
// it, so a difference in any of them shows. The numbers were written down again when the first view and the
// price axis' width became tradingview.com's, and the bars in view once more when the axis measured every digit
// as a 0; the steps are the same.
func TestPanStepsAsTheDesktops(t *testing.T) {
	type view struct {
		spacing, right float64
		visible        int
	}
	for _, tc := range []struct {
		name string
		pan  Pan
		want []view
	}{
		{"pan and zoom", Pan{}, []view{
			{15.769631, -57.143532, 77}, {26.309605, -81.887049, 47}, {21.901903, -76.160459, 56}, {9.916913, -31.670965, 122},
			{3.545165, 67.179038, 272}, {1.623194, 125.180582, 616}, {1.374487, 25.357831, 850}, {2.327651, -61.110938, 517},
			{6.15325, -106.813178, 197}, {16.074584, -147.237229, 76},
		}},
		{"1,280 bars", Pan{Bars: 1280}, []view{
			{0.939063, -1092.048335, 1281}, {0.939063, -2768.339972, 1281}, {0.939063, -2573.103735, 1281}, {0.939063, -792.361169, 1281},
			{0.939063, -34.904305, 1281}, {0.939063, -1410.409223, 1281}, {0.939063, -2903.757996, 1281}, {0.939063, -2327.191172, 1281},
			{0.939063, -525.380500, 1281}, {0.939063, -137.982835, 1281},
		}},
		{"zoomed out", Pan{ZoomedOut: true}, []view{
			{0.5, -2051.003280, 2405}, {0.5, -5199.288509, 2405}, {0.5, -4832.610452, 2405}, {0.5, -1488.153320, 2405},
			{0.5, -65.554648, 2405}, {0.5, -2648.924822, 2405}, {0.5, -5453.620486, 2389}, {0.5, -4370.755921, 2405},
			{0.5, -986.730252, 2405}, {0.5, -259.149012, 2405},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, w := fixtureChart(t)
			p := tc.pan
			p.For = time.Minute
			start := time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)
			if p.Step(c, start) {
				t.Fatal("it moved the chart before its start")
			}
			p.Start(start)
			for i := 1; i <= 100; i++ {
				if !p.Step(c, start.Add(time.Duration(i)*100*time.Millisecond)) {
					t.Fatal("it isn't running")
				}
				w.Frame()
				if i%10 != 0 {
					continue
				}
				want := tc.want[i/10-1]
				got := view{c.Spacing(), c.RightOffset(), c.VisibleBars()}
				if math.Abs(got.spacing-want.spacing) > 2e-6 || math.Abs(got.right-want.right) > 2e-5 || got.visible != want.visible {
					t.Errorf("after frame %d: %+v, want %+v", i, got, want)
				}
			}
		})
	}
}

// A chart without bars stays where it is, and isn't timed.
func TestPanWaitsForBars(t *testing.T) {
	c := chart.New(text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())), chart.ThemeFor(theme.Dark))
	p := Pan{Bars: 1280, For: time.Second}
	now := time.Now()
	p.Start(now)
	if p.Step(c, now) {
		t.Error("it moved a chart without bars")
	}
}

func TestResultPercentiles(t *testing.T) {
	const ms = time.Millisecond
	p := Pan{For: 81 * ms}
	now := time.Now()
	p.Start(now)
	for i, f := range []struct {
		gap, build, frame time.Duration
		visible           int
	}{{0, 1 * ms, 5 * ms, 1281}, {16 * ms, 2 * ms, 6 * ms, 1280}, {16 * ms, 1 * ms, 5 * ms, 1282}, {16 * ms, 4 * ms, 9 * ms, 1281}, {33 * ms, 2 * ms, 6 * ms, 1281}} {
		now = now.Add(f.gap)
		over := p.Done(now, f.build, f.frame, f.visible)
		if want := i == 4; over != want || p.Running() == want {
			t.Fatalf("frame %d: over %v, running %v", i+1, over, p.Running())
		}
	}
	want := Result{
		Frames: 5, Seconds: 0.081, FPS: 4 / 0.081, MinVisible: 1280, MaxVisible: 1282,
		Build:    Times{P50: 2 * ms, P95: 4 * ms, P99: 4 * ms, Max: 4 * ms},
		Frame:    Times{P50: 6 * ms, P95: 9 * ms, P99: 9 * ms, Max: 9 * ms},
		Interval: Times{P50: 16 * ms, P95: 33 * ms, P99: 33 * ms, Max: 33 * ms},
	}
	if got := p.Result(); got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if got := (&Pan{}).Result(); got != (Result{}) {
		t.Errorf("without a frame: %+v", got)
	}
	if got := TimesOf(nil); got != (Times{}) {
		t.Errorf("the times of nothing: %+v", got)
	}
}
