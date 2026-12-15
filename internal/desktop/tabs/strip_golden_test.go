//go:build golden

package tabs

import (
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

const goldenDir = "testdata/golden"

// The strip with three tabs, the second shown and tagged, the third with unsaved changes and the pointer on
// it: in both themes, at 1× and 2×, with a Mac's insets and with Windows' own buttons.
func TestGolden(t *testing.T) {
	goldentest.Require(t)
	for _, sys := range []struct {
		name string
		in   nativewin.Insets
	}{{"mac", macInsets}, {"windows", winInsets}} {
		for _, tk := range []theme.Tokens{theme.Dark, theme.Light} {
			for _, scale := range []float32{1, 2} {
				name := "strip-" + sys.name + "-" + tk.Name
				if scale == 2 {
					name += "@2x"
				}
				t.Run(name, func(t *testing.T) {
					size := image.Pt(int(760*scale), int(34*scale))
					th := kit.NewTheme(tk, shaper)
					var strip Strip
					tabs := []Tab{{Title: "Unnamed · BTCUSDT"}, {Title: "Swing · AAPL", Color: red}, {Title: "Scalp · ETHUSDT", Unsaved: true}}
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
