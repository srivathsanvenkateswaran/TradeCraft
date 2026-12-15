//go:build golden

package tabs

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/theme"
)

// pixel is the colour drawn at (x, y).
func pixel(t *testing.T, s *stripWindow, x, y int) color.NRGBA {
	t.Helper()
	img := goldentest.Render(t, s.w.Ops(), image.Pt(1280, 200))
	c := img.RGBAAt(x, y)
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

func TestATabShowsItsColourTag(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "One", "Two")
	s.tabs[1].Color = red
	s.w.Frame()
	r := s.strip.TabRect(1)
	if got := pixel(t, s, r.Min.X+60, r.Max.Y-2); got != red {
		t.Errorf("the tagged tab's bottom row is %v, want the tag's %v", got, red)
	}
	r = s.strip.TabRect(0)
	if got := pixel(t, s, r.Min.X+60, r.Max.Y-2); got == red {
		t.Error("the tab without a tag shows one")
	}
}

// In the dark theme the strip is #1f1f1f, the shown tab #0f0f0f and the + button's fill under the pointer
// #4a4a4a (35.5).
func TestTheDarkFills(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "One", "Two")
	hex := func(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
	if got := hex(pixel(t, s, 600, 5)); got != "#1f1f1f" {
		t.Errorf("the strip is %s", got)
	}
	r := s.strip.TabRect(0)
	if got := hex(pixel(t, s, r.Min.X+4, 4)); got != "#0f0f0f" {
		t.Errorf("the shown tab is %s", got)
	}
	// The concave foot beside the shown tab: its corner is the tab's fill, its far corner the strip's.
	if got := hex(pixel(t, s, r.Min.X-1, r.Max.Y-1)); got != "#0f0f0f" {
		t.Errorf("the foot's corner is %s", got)
	}
	if got := hex(pixel(t, s, r.Min.X-6, r.Max.Y-6)); got != "#1f1f1f" {
		t.Errorf("the foot's hollow is %s", got)
	}
	x, y := mid(s.strip.PlusRect())
	s.w.Move(x, y)
	s.w.Frame()
	if got := hex(pixel(t, s, int(x)-9, int(y))); got != "#4a4a4a" {
		t.Errorf("the + button under the pointer is %s", got)
	}
}

const goldenDir = "testdata/golden"

// goldenTabs is three tabs that all have the new title's parts: the symbol, the price and change, and the
// layout's name. The second is shown and tagged, the third has unsaved changes and the pointer on it.
func goldenTabs() []Tab {
	return []Tab{
		{Title: "BTCUSDT / Unnamed", Symbol: "BTCUSDT", Price: "47,447.47", Change: "0.04%", Dir: 1, Name: "Unnamed"},
		{Title: "AAPL / Swing", Symbol: "AAPL", Price: "189.30", Change: "1.12%", Dir: -1, Name: "Swing", Color: red},
		{Title: "ETHUSDT / Scalp", Symbol: "ETHUSDT", Price: "2,461.50", Change: "0.80%", Dir: 1, Name: "Scalp", Unsaved: true},
	}
}

// The strip with three tabs, the second shown and tagged, the third with unsaved changes and the pointer on
// it: in both themes, at 1× and 2×, with a Mac's insets and with Windows' own buttons, 760 dp wide where the
// titles are cut, and (mac only) 1280 dp wide where each tab has its whole title.
func TestGolden(t *testing.T) {
	goldentest.Require(t)
	for _, sys := range []struct {
		name string
		in   nativewin.Insets
	}{{"mac", macInsets}, {"windows", winInsets}} {
		for _, tk := range []theme.Tokens{theme.Dark, theme.Light} {
			for _, scale := range []float32{1, 2} {
				for _, width := range []int{760, 1280} {
					if width == 1280 && (sys.name != "mac" || scale != 1) {
						continue
					}
					name := "strip-" + sys.name + "-" + tk.Name
					if width == 1280 {
						name += "-wide"
					}
					if scale == 2 {
						name += "@2x"
					}
					t.Run(name, func(t *testing.T) {
						size := image.Pt(int(float32(width)*scale), int(34*scale))
						th := kit.NewTheme(tk, shaper)
						var strip Strip
						tabs := goldenTabs()
						w := kittest.New(t, size, scale, func(gtx layout.Context) { strip.Layout(gtx, th, tabs, 1, sys.in) })
						w.Frame()
						x, y := mid(strip.TabRect(2))
						w.Move(x, y)
						w.Frame()
						goldentest.Check(t, goldenDir, name, goldentest.Render(t, w.Ops(), size))
					})
				}
			}
		}
	}
}
