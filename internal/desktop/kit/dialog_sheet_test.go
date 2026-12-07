//go:build golden

package kit

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// dialogScene is a window with a top bar and an indicator's settings open over it. In the small one, of
// 400 × 300 dp, the body is scrolled and the pointer is on it; in the large one, of 560 × 420, the pointer
// is on the close button.
func dialogScene(t *testing.T, tokens theme.Tokens, scale int, small bool) (*image.RGBA, *Dialog) {
	h := &Host{GOOS: "darwin"}
	th := NewTheme(tokens, shaper)
	th.Host = h
	var fs FocusSet
	bar := []*Button{
		{Kind: Bar, Label: "BTCUSDT"}, {Kind: Bar, Icon: icons.Indicators, Label: "Indicators"}, {Kind: Bar, Icon: icons.Settings},
	}
	tabs := &Tabs{Labels: []string{"Inputs", "Style", "Visibility"}}
	names := []string{"Length", "Source", "Upper band", "Lower band", "Smoothing", "Timeframe"}
	values := []string{"14", "Close", "70", "30", "3", "Same as chart"}
	fields := make([]layout.Widget, len(names))
	for i := range names {
		f := &TextField{Large: true}
		f.SetText(values[i])
		control := func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th, &fs) }
		fields[i] = func(gtx layout.Context) layout.Dimensions { return Field(gtx, th, names[i], control) }
	}
	defaults := &Select{Options: []string{"Defaults"}, Kind: Plain, Large: true, Width: 100}
	d := &Dialog{
		Title: "Relative Strength Index",
		Body: func(gtx layout.Context) layout.Dimensions {
			size := tabs.Layout(gtx, th).Size
			gap := gtx.Dp(16)
			defer op.Offset(image.Pt(0, size.Y+gap)).Push(gtx.Ops).Pop()
			size.Y += gap + Grid(gtx, fields...).Size.Y
			return layout.Dimensions{Size: size}
		},
		Foot: []*Button{{Label: "Cancel"}, {Kind: Primary, Label: "Ok"}},
		Left: func(gtx layout.Context) layout.Dimensions { return defaults.Layout(gtx, th) },
	}
	size := image.Pt(560, 520).Mul(scale)
	if small {
		size = image.Pt(400, 300).Mul(scale)
	}
	dp := func(v int) int { return v * scale }
	w := kittest.New(t, size, float32(scale), func(gtx layout.Context) {
		paint.Fill(gtx.Ops, th.Bg)
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		if h.Modal() {
			cgtx = cgtx.Disabled()
		}
		x := dp(8)
		for _, b := range bar {
			at := op.Offset(image.Pt(x, dp(4))).Push(gtx.Ops)
			x += b.Layout(cgtx, th).Size.X + dp(2)
			at.Pop()
		}
		Fill(gtx, image.Rect(0, dp(40), size.X, dp(41)), 0, th.Border)
		// Something of the chart's colours under the scrim.
		Fill(gtx, image.Rect(dp(30), dp(90), dp(60), dp(260)), 0, th.Up)
		Fill(gtx, image.Rect(dp(size.X/scale-70), dp(120), dp(size.X/scale-40), dp(300)), 0, th.Down)
		h.Layout(gtx, th)
	})
	d.Open(h)
	w.Frame()
	card := d.popup.Rect()
	if small {
		x, y := float32(card.Min.X+dp(100)), float32(card.Min.Y+dp(100))
		w.Move(x, y)
		w.Scroll(x, y, 0, float32(dp(40)))
	} else {
		r, _ := w.FindButton("Close")
		w.Move(float32(r.Min.X+dp(10)), float32(r.Min.Y+dp(10)))
	}
	return goldentest.Render(t, w.Ops(), size), d
}

// TestDialogSheet writes a picture of a dialog over a window to look at, with -golden-local: the dark
// theme above the light one, 2× on the left and 1× with every pixel doubled on the right, first in a window
// with room for it and then in one where its body scrolls.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/kit -run TestDialogSheet -golden-local
func TestDialogSheet(t *testing.T) {
	if !goldentest.Local() {
		t.Skip("the sheet is for looking at: run with -golden-local")
	}
	const gap = 12
	sheet := image.NewRGBA(image.Rectangle{Max: image.Pt(2*1120+3*gap, 2*1040+2*600+5*gap)})
	draw.Draw(sheet, sheet.Rect, image.NewUniform(color.RGBA{128, 128, 128, 255}), image.Point{}, draw.Src)
	y := gap
	for _, small := range []bool{false, true} {
		for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
			height := 0
			for i, scale := range []int{2, 1} {
				img, _ := dialogScene(t, tokens, scale, small)
				if scale == 1 {
					img = enlarge(img, 2)
				}
				draw.Draw(sheet, img.Rect.Add(image.Pt(gap+i*(1120+gap), y)), img, image.Point{}, draw.Src)
				height = img.Rect.Dy()
			}
			y += height + gap
		}
	}
	goldentest.Check(t, "testdata/golden", "dialog-sheet", sheet)
}

// A dialog's card has the panel's colour on the theme's scrim, its foot's main button the accent's, the
// selected tab a line in the text's colour on the paler line of the bar, and a body that scrolls a thumb.
func TestDialogPixels(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{1, 2} {
			th := NewTheme(tokens, shaper)
			for _, small := range []bool{false, true} {
				img, d := dialogScene(t, tokens, scale, small)
				card := d.popup.Rect()
				px := func(x, y int) color.NRGBA { // dp in the card
					c := img.RGBAAt(card.Min.X+x*scale, card.Min.Y+y*scale)
					return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
				}
				width := card.Dx() / scale
				checks := []struct {
					name string
					x, y int
					want color.NRGBA
				}{
					{"the scrim, in the window's corner", -card.Min.X/scale + 2, -card.Min.Y/scale + 2, Scrimmed(th)},
					{"the card", 10, 30, th.Panel},
					{"the card under the head", width / 2, 60, th.Panel},
				}
				if !small {
					// The tabs are from 68 to 104, with the line in their last 4 dp.
					checks = append(checks, []struct {
						name string
						x, y int
						want color.NRGBA
					}{
						{"the selected tab's line", 30, 102, th.ToggleOnBg},
						{"the tabs' line", width - 30, 102, th.TabTrack},
						{"over the tabs' line", width - 30, 98, th.Panel},
						{"the hovered close button", width - 12 - 30, 24, th.Hover},
						{"the main button", width - 24, card.Dy()/scale - 37, th.ToggleOnBg},
					}...)
				} else {
					// The thumb of 8 dp is at the card's right edge, somewhere in the body.
					found := false
					for y := 68; y < card.Dy()/scale-70; y++ {
						found = found || sameColour(px(width-4, y), th.Scroll)
					}
					if !found {
						t.Errorf("%s at %d×: a body that is scrolled has no thumb", tokens.Name, scale)
					}
				}
				for _, c := range checks {
					if got := px(c.x, c.y); !sameColour(got, c.want) {
						t.Errorf("%s at %d×, small %v, %s at (%d, %d): %v, want %v", tokens.Name, scale, small, c.name, c.x, c.y, got, c.want)
					}
				}
			}
		}
	}
}

// In a window without room for a dialog's head and foot, nothing of the dialog is drawn below its card: the
// foot's main button, which has no room, is cut off with it.
func TestDialogIsCutToItsCard(t *testing.T) {
	for _, scale := range []int{1, 2} {
		h := &Host{}
		th := NewTheme(theme.Light, shaper)
		th.Host = h
		d := &Dialog{Title: "Settings", Body: (&box{size: image.Pt(1<<20, 200*scale)}).layout, Foot: []*Button{{Kind: Primary, Label: "Ok"}}}
		size := image.Pt(300, 140).Mul(scale)
		w := kittest.New(t, size, float32(scale), func(gtx layout.Context) {
			paint.Fill(gtx.Ops, th.Bg)
			h.Layout(gtx, th)
		})
		d.Open(h)
		w.Frame()
		card := d.popup.Rect()
		if card.Dy() != 109*scale { // 78% of 140
			t.Fatalf("at %d×: the card is %v", scale, card)
		}
		img := goldentest.Render(t, w.Ops(), size)
		button := func(x, y int) bool {
			c := img.RGBAAt(x, y)
			return sameColour(color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}, th.ToggleOnBg)
		}
		inside, outside := 0, 0
		for y := range size.Y {
			for x := range size.X {
				if button(x, y) {
					if image.Pt(x, y).In(card) {
						inside++
					} else {
						outside++
					}
				}
			}
		}
		if inside == 0 || outside != 0 {
			t.Errorf("at %d×: %d pixels of the main button are in the card and %d outside it", scale, inside, outside)
		}
	}
}

// A dialog with NoScrim leaves the window as it is, and its shadow is the one a browser draws on the
// window's background, not on the scrim's colour: tradingview.com's indicator settings.
func TestDialogWithoutAScrimPixels(t *testing.T) {
	for _, noScrim := range []bool{true, false} {
		h := &Host{}
		th := NewTheme(theme.Light, shaper)
		th.Host = h
		d := &Dialog{Title: "Settings", NoScrim: noScrim, Body: (&box{size: image.Pt(1<<20, 60)}).layout}
		size := image.Pt(500, 400)
		w := kittest.New(t, size, 1, func(gtx layout.Context) {
			paint.Fill(gtx.Ops, th.Bg)
			h.Layout(gtx, th)
		})
		d.Open(h)
		w.Frame()
		if !h.Modal() {
			t.Fatalf("NoScrim %v: the dialog isn't modal", noScrim)
		}
		card := d.popup.Rect()
		img := goldentest.Render(t, w.Ops(), size)
		under := Scrimmed(th)
		if noScrim {
			under = th.Bg
		}
		if c := img.RGBAAt(2, 2); !sameColour(color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}, under) {
			t.Errorf("NoScrim %v: the window's corner is %v, want %v", noScrim, c, under)
		}
		// The first pixel under the card's bottom edge, in its middle: both layers of the shadow, as in
		// TestShadowIsLikeTheBrowsers.
		layer := func(alpha, blur, d float64) float64 { return alpha * math.Erfc(d/(blur/2)/math.Sqrt2) / 2 }
		a1, a2 := layer(th.ShadowAlpha, shadowBlur, 0.5-shadowDown), layer(th.ShadowEdgeAlpha, edgeBlur, 0.5)
		want := int(math.Round(float64(under.G) * (1 - a1) * (1 - a2)))
		if got := int(img.RGBAAt(card.Min.X+card.Dx()/2, card.Max.Y).G); max(got, want)-min(got, want) > 2 {
			t.Errorf("NoScrim %v: the shadow under the card is %d, a browser's on %v is %d", noScrim, got, under, want)
		}
	}
}
