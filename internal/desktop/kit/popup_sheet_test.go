//go:build golden

package kit

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// popupScene is a window of 560 × 380 dp with a top bar and a left toolbar, in which the pointer and the
// keys have left something open above the content.
func popupScene(t *testing.T, tokens theme.Tokens, scale int, flyout bool) *image.RGBA {
	h := &Host{GOOS: "darwin"}
	th := NewTheme(tokens, shaper)
	th.Host = h
	alt := func(k string) Shortcut { return Shortcut{Mods: key.ModAlt, Key: k} }
	indicators := &Button{Kind: Bar, Icon: icons.Indicators, Label: "Indicators", Tip: Tip{Name: "Indicators, metrics and strategies", Keys: Shortcut{Key: "/"}}}
	types := &Select{Kind: Bar, Options: []string{"Bars", "Candles", "Hollow candles", "Line", "Area", "Renko"}, Value: 1}
	search := &Button{Kind: Bar, Icon: icons.Search, Tip: Tip{Name: "Symbol search", Hint: "or just start typing"}}
	lines := &Button{Kind: Bar, Icon: icons.Indicators, Tip: Tip{Name: "Trendline", Keys: alt("T"), Side: RightOf,
		Desc: "A straight line between two points you click. Use it to mark the direction prices have been moving in."}}
	menu := &Menu{Flyout: true, Items: []MenuItem{
		{Header: "Lines"},
		{Label: "Trendline", Icon: icons.Indicators, Keys: alt("T"), Tip: Tip{Name: "Trendline", Keys: alt("T"), Desc: "A straight line between two points you click."}},
		{Label: "Ray", Icon: icons.Indicators, Tip: Tip{Name: "Ray", Desc: "A line that starts at one point and goes on through a second one to the edge of the chart."}},
		{Label: "Horizontal line", Icon: icons.Indicators, Keys: alt("H")},
		{Header: "Channels"},
		{Label: "Parallel channel", Icon: icons.Indicators},
	}}
	size := image.Pt(560, 380).Mul(scale)
	dp := func(v int) int { return v * scale }
	w := kittest.New(t, size, float32(scale), func(gtx layout.Context) {
		paint.Fill(gtx.Ops, th.Bg)
		for lines.Clicked(gtx) {
			menu.Open(h, lines)
		}
		lines.Open = menu.IsOpen(h)
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		x := dp(52)
		for _, widget := range []layout.Widget{
			func(gtx layout.Context) layout.Dimensions { return search.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return types.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return indicators.Layout(gtx, th) },
		} {
			at := op.Offset(image.Pt(x, dp(4))).Push(gtx.Ops)
			x += widget(bgtx).Size.X + dp(2)
			at.Pop()
		}
		at := op.Offset(image.Pt(dp(8), dp(60))).Push(gtx.Ops)
		lines.Layout(bgtx, th)
		at.Pop()
		Fill(gtx, image.Rect(0, dp(40), size.X, dp(41)), 0, th.Border)
		Fill(gtx, image.Rect(dp(48), dp(41), dp(49), size.Y), 0, th.Border)
		h.Layout(gtx, th)
	})
	if flyout {
		w.Click(float32(dp(20)), float32(dp(70)))
		r, _ := w.FindButton("Ray")
		w.Move(float32(r.Min.X+dp(30)), float32(r.Min.Y+dp(20)))
		w.Advance(time.Second)
		h.Toast("Added Relative Strength Index", Info)
		h.Toast("Couldn't save: the folder is read-only.", Error)
		w.Frame()
	} else {
		w.Click(float32(dp(100)), float32(dp(20)))
		w.Press(key.NameDownArrow, 0)
		r, _ := w.FindButton("Indicators")
		w.Move(float32(r.Min.X+dp(20)), float32(dp(20)))
		w.Advance(time.Second)
		h.Toast("BTCUSDT crossed above 100,000", Alert)
		w.Frame()
	}
	return goldentest.Render(t, w.Ops(), size)
}

// TestPopupSheet writes a picture of tooltips, a select's list, a flyout and toasts where the host puts
// them, to look at, with -golden-local: the dark theme above the light one, 2× on the left and 1× with every
// pixel doubled on the right, first with a select open and then with a flyout.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/kit -run TestPopupSheet -golden-local
func TestPopupSheet(t *testing.T) {
	if !goldentest.Local() {
		t.Skip("the sheet is for looking at: run with -golden-local")
	}
	const gap = 12
	var cells []*image.RGBA
	for _, flyout := range []bool{false, true} {
		for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
			for _, scale := range []int{2, 1} {
				img := popupScene(t, tokens, scale, flyout)
				if scale == 1 {
					img = enlarge(img, 2)
				}
				cells = append(cells, img)
			}
		}
	}
	cell := cells[0].Rect.Size()
	sheet := image.NewRGBA(image.Rectangle{Max: image.Pt(2*cell.X+3*gap, 4*cell.Y+5*gap)})
	draw.Draw(sheet, sheet.Rect, image.NewUniform(color.RGBA{128, 128, 128, 255}), image.Point{}, draw.Src)
	for i, c := range cells {
		at := image.Pt(gap+i%2*(cell.X+gap), gap+i/2*(cell.Y+gap))
		draw.Draw(sheet, c.Rect.Add(at), c, image.Point{}, draw.Src)
	}
	goldentest.Check(t, "testdata/golden", "popup-sheet", sheet)
}

// The picked row of a menu is the dark one, the highlighted one has the hover colour, and a header has a
// line above it.
func TestMenuPixels(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{1, 2} {
			th := NewTheme(tokens, shaper)
			m := &Menu{Items: []MenuItem{{Label: "Bars"}, {Label: "Candles", Picked: true}, {Label: "Line"}, {Header: "More"}, {Label: "Renko"}}}
			m.sync()
			m.hot = 2
			gtx := testContext(image.Pt(300, 300).Mul(scale), float32(scale))
			paint.Fill(gtx.Ops, th.Bg)
			at := op.Offset(image.Pt(20, 20).Mul(scale)).Push(gtx.Ops)
			size := m.card(gtx, th, "darwin", nil).Size
			at.Pop()
			img := goldentest.Render(t, gtx.Ops, image.Pt(300, 300).Mul(scale))
			px := func(x, y int) color.NRGBA {
				c := img.RGBAAt((20+x)*scale, (20+y)*scale)
				return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
			}
			for _, tc := range []struct {
				name string
				x, y int // dp in the card
				want color.NRGBA
			}{
				{"the card", 3, 20, th.MenuBg},
				{"a row", 9, 6 + 16, th.MenuBg},
				{"the picked row", 9, 6 + 32 + 4, th.ToggleOnBg},
				{"the picked row's right end", size.X/scale - 9, 6 + 32 + 28, th.ToggleOnBg},
				{"beside the picked row", 3, 6 + 32 + 16, th.MenuBg},
				{"the highlighted row", 9, 6 + 64 + 4, th.Hover},
				{"the line above the header", size.X / scale / 2, 6 + 96 + 6, th.Border},
				{"above the line", size.X / scale / 2, 6 + 96 + 4, th.MenuBg},
			} {
				if got := px(tc.x, tc.y); !sameColour(got, tc.want) {
					t.Errorf("%s at %d×, %s at (%d, %d): %v, want %v", tokens.Name, scale, tc.name, tc.x, tc.y, got, tc.want)
				}
			}
		}
	}
}

// A toast's left edge has its kind's colour, and a tooltip its fill. The edge's colour is exact across its
// width: a light background mustn't show through it, as it did when the edge was cut by a path of the card.
func TestToastAndTipPixels(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{1, 2} {
			th := NewTheme(tokens, shaper)
			gtx := testContext(image.Pt(400, 200).Mul(scale), float32(scale))
			paint.Fill(gtx.Ops, th.Bg)
			y := 20
			for _, kind := range []ToastKind{Info, Error, Alert} {
				at := op.Offset(image.Pt(20, y).Mul(scale)).Push(gtx.Ops)
				th.toastCard(gtx, "Added", kind)
				at.Pop()
				y += 50
			}
			at := op.Offset(image.Pt(250, 20).Mul(scale)).Push(gtx.Ops)
			th.tipCard(gtx, Tip{Name: "Indicators"}, nil, 1)
			at.Pop()
			img := goldentest.Render(t, gtx.Ops, image.Pt(400, 200).Mul(scale))
			px := func(x, y int) color.NRGBA {
				c := img.RGBAAt(x*scale, y*scale)
				return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
			}
			for _, tc := range []struct {
				name string
				x, y int
				want color.NRGBA
			}{
				{"an info toast's edge", 21, 40, th.Accent}, {"an error toast's edge", 21, 90, th.Down},
				{"an alert toast's edge", 21, 140, th.Warning}, {"an alert toast's edge, outside", 20, 140, th.Warning},
				{"an alert toast's edge, inside", 22, 140, th.Warning}, {"a toast", 28, 24, th.Panel},
				{"a tooltip", 253, 32, th.TooltipBg}, {"a tooltip's bottom", 253, 20 + 23, th.TooltipBg},
			} {
				if got := px(tc.x, tc.y); !sameColour(got, tc.want) {
					t.Errorf("%s at %d×, %s: %v, want %v", tokens.Name, scale, tc.name, got, tc.want)
				}
			}
			if got := px(253, 20+25); sameColour(got, th.TooltipBg) {
				t.Errorf("%s at %d×: the tooltip is more than 24 dp high", tokens.Name, scale)
			}
		}
	}
}

// sameColour is whether the renderer may have drawn want as got: its rounding is off by one at times.
func sameColour(got, want color.NRGBA) bool {
	near := func(a, b uint8) bool { return max(a, b)-min(a, b) <= 1 }
	return near(got.R, want.R) && near(got.G, want.G) && near(got.B, want.B)
}

// A tooltip's keys are in boxes after a line, both in the key colour, and an ear in the tooltip's colour
// fills the gap to the button it is for, in the middle of the button. A menu's line between two groups of
// rows is as wide as the rows, and the lines under a row of tabs have round ends.
func TestTooltipKeysEarAndLinePixels(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{1, 2} {
			h := &Host{GOOS: "darwin"}
			b := &Button{Kind: Bar, Icon: icons.Indicators, Tip: Tip{Name: "Indicators", Keys: altT}}
			th := NewTheme(tokens, shaper)
			th.Host = h
			size := image.Pt(300, 120).Mul(scale)
			w := kittest.New(t, size, float32(scale), func(gtx layout.Context) {
				paint.Fill(gtx.Ops, th.Bg)
				bgtx := gtx
				bgtx.Constraints.Min = image.Point{}
				off := op.Offset(image.Pt(100, 10).Mul(scale)).Push(gtx.Ops)
				b.Layout(bgtx, th)
				off.Pop()
				h.Layout(gtx, th)
			})
			show(w, float32(110*scale), float32(20*scale))
			tip := tipRect(t, w, scale, "Indicators", "⌥ T")
			name, _ := w.Find("Indicators")
			img := goldentest.Render(t, w.Ops(), size)
			px := func(x, y int) color.NRGBA {
				c := img.RGBAAt(x, y)
				return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
			}
			middle := (100*scale + 100*scale + b.size.X) / 2
			for _, tc := range []struct {
				name string
				x, y int
				want color.NRGBA
			}{
				{"the ear", middle, tip.Min.Y - scale, th.TooltipBg},
				{"beside the ear", middle - 7*scale, tip.Min.Y - scale, th.Bg},
				{"the line before the keys", name.Max.X + 8*scale, tip.Min.Y + 12*scale, th.TooltipKey},
				{"after the line", name.Max.X + 12*scale, tip.Min.Y + 12*scale, th.TooltipBg},
				{"the first key's box", name.Max.X + 19*scale, tip.Min.Y + 12*scale, th.TooltipKey},
				{"the last key's box", tip.Max.X - 10*scale, tip.Min.Y + 12*scale, th.TooltipKey},
				{"after the keys", tip.Max.X - 4*scale, tip.Min.Y + 12*scale, th.TooltipBg},
			} {
				if got := px(tc.x, tc.y); !sameColour(got, tc.want) {
					t.Errorf("%s at %d×, %s at (%d, %d): %v, want %v", tokens.Name, scale, tc.name, tc.x, tc.y, got, tc.want)
				}
			}

			// A menu's line, and the tabs' lines.
			m := &Menu{Items: []MenuItem{{Label: "Bars"}, {}, {Label: "Line"}}}
			tabs := &Tabs{Labels: []string{"Inputs", "Style"}}
			gtx := testContext(image.Pt(300, 200).Mul(scale), float32(scale))
			paint.Fill(gtx.Ops, th.Bg)
			at := op.Offset(image.Pt(20, 20).Mul(scale)).Push(gtx.Ops)
			card := m.card(gtx, th, "darwin", nil).Size
			at.Pop()
			tgtx := gtx
			tgtx.Constraints.Max.X = 200 * scale
			at = op.Offset(image.Pt(20, 150).Mul(scale)).Push(gtx.Ops)
			bar := tabs.Layout(tgtx, th).Size
			at.Pop()
			img = goldentest.Render(t, gtx.Ops, image.Pt(300, 200).Mul(scale))
			ruleY := (20 + 6 + 32 + 6) * scale
			right, bottom := 20*scale+card.X, 150*scale+bar.Y
			for _, tc := range []struct {
				name string
				x, y int
				want color.NRGBA
			}{
				{"the menu's line", (20 + 6 + 2) * scale, ruleY, th.Border},
				{"the menu's line at its end", right - 8*scale, ruleY, th.Border},
				{"left of the menu's line", (20 + 3) * scale, ruleY, th.MenuBg},
				{"right of the menu's line", right - 4*scale, ruleY, th.MenuBg},
				{"the selected tab's line", 30 * scale, bottom - 2*scale, th.ToggleOnBg},
				{"the tabs' line", 210 * scale, bottom - 2*scale, th.TabTrack},
			} {
				if got := px(tc.x, tc.y); !sameColour(got, tc.want) {
					t.Errorf("%s at %d×, %s at (%d, %d): %v, want %v", tokens.Name, scale, tc.name, tc.x, tc.y, got, tc.want)
				}
			}
			// The corners of the lines are cut: at 2× the pixel in the corner is the background's.
			if scale == 2 {
				for _, c := range []image.Point{{20 * scale, bottom - 1}, {220*scale - 1, bottom - 1}, {20 * scale, bottom - 4*scale}} {
					if got := px(c.X, c.Y); sameColour(got, th.ToggleOnBg) || sameColour(got, th.TabTrack) {
						t.Errorf("%s: the tabs' line has a square corner at %v: %v", tokens.Name, c, got)
					}
				}
			}
		}
	}
}

// A bar button's icon of 18 dp is in the middle of its box of 28 dp, which is 3 dp from the button's left
// edge, alone or before a label. A large select's chevron is an icon of 18 dp that ends 4 dp from its
// right edge.
func TestBarIconAndChevronPixels(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, scale := range []int{1, 2} {
		alone := &Button{Kind: Bar, Icon: icons.Plus}
		labelled := &Button{Kind: Bar, Icon: icons.Plus, Label: "Add"}
		sel := &Select{Options: []string{"Defaults"}, Kind: Plain, Large: true, Width: 120}
		gtx := testContext(image.Pt(500, 34).Mul(scale), float32(scale))
		gtx.Constraints.Min = image.Point{}
		paint.Fill(gtx.Ops, th.Bg)
		for i, widget := range []layout.Widget{
			func(gtx layout.Context) layout.Dimensions { return alone.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return labelled.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return sel.Layout(gtx, th) },
		} {
			at := op.Offset(image.Pt(i*100*scale, 0)).Push(gtx.Ops)
			widget(gtx)
			at.Pop()
		}
		img := goldentest.Render(t, gtx.Ops, image.Pt(500, 34).Mul(scale))
		// ink is the box of what is drawn in the dp from x0 to x1, in dp from x0, apart from the 4 dp at
		// the top and the bottom, where a select has its line.
		ink := func(x0, x1 int) (box image.Rectangle) {
			for y := 4 * scale; y < 30*scale; y++ {
				for x := x0 * scale; x < x1*scale; x++ {
					if c := img.RGBAAt(x, y); c.R > 60 {
						box = box.Union(image.Rect(x-x0*scale, y, x-x0*scale+1, y+1))
					}
				}
			}
			return box
		}
		// The plus is from 5 to 19 of the 24 units of its drawing: 3.75 to 14.25 of 18 dp, less or more by
		// half its line.
		for name, x0 := range map[string]int{"alone": 0, "before a label": 100} {
			box := ink(x0, x0+3+28)
			// The drawing's 18 dp begin at 8 and 8. Its lines are moved onto pixels, by a pixel at most.
			want := image.Rect(3+5+3, 5+3+3, 3+5+16, 5+3+16)
			if box.Min.X < want.Min.X*scale || box.Max.X > want.Max.X*scale || box.Min.Y < want.Min.Y*scale || box.Max.Y > want.Max.Y*scale ||
				box.Dx() < 9*scale || box.Min.X+box.Max.X < (2*17-1)*scale || box.Min.X+box.Max.X > (2*17+1)*scale {
				t.Errorf("at %d× the icon %s is drawn in %v, want it in the middle of the box from 3 to 31 dp", scale, name, box)
			}
		}
		// The chevron's lines are from 6 to 18 of 24 units: 4.5 to 13.5 of its 18 dp, which begin at 98.
		box := ink(200+90, 200+119)
		if box.Min.X < (98-90+3)*scale || box.Max.X > (116-90-3)*scale || box.Dx() < 7*scale || box.Min.Y+box.Max.Y < 2*14*scale || box.Min.Y+box.Max.Y > 2*20*scale {
			t.Errorf("at %d× the chevron is drawn in %v of the last 30 dp, want it in the 18 dp that end 4 dp from the edge", scale, box)
		}
	}
}

// A row's star has tradingview.com's colours (measurements file, 2.3 of the shell's part): filled in the
// inverted fill's colour when starred, in the picked row's text colour on that row, and its box of 24 dp
// has StarHover under the pointer, or StarHoverOn over the picked row's fill.
func TestMenuStarPixels(t *testing.T) {
	// What a browser shows for a translucent colour over an opaque one.
	over := func(c, bg color.NRGBA) color.NRGBA {
		a := float64(c.A) / 255
		mix := func(c, bg uint8) uint8 { return uint8(math.Round(float64(c)*a + float64(bg)*(1-a))) }
		return color.NRGBA{R: mix(c.R, bg.R), G: mix(c.G, bg.G), B: mix(c.B, bg.B), A: 255}
	}
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{1, 2} {
			th := NewTheme(tokens, shaper)
			m := &Menu{MinWidth: 196, Items: []MenuItem{
				{Label: "1 minute", Trailing: TrailingStar},
				{Label: "5 minutes", Trailing: TrailingStar, On: true},
				{Label: "15 minutes", Trailing: TrailingStar, On: true, Picked: true},
				{Label: "1 hour", Trailing: TrailingStar},
				{Label: "1 day", Trailing: TrailingStar, Picked: true},
			}}
			m.sync()
			m.hot = 3
			m.rows[3].star.hovered, m.rows[4].star.hovered = true, true
			gtx := testContext(image.Pt(300, 300).Mul(scale), float32(scale))
			paint.Fill(gtx.Ops, th.Bg)
			at := op.Offset(image.Pt(20, 20).Mul(scale)).Push(gtx.Ops)
			m.card(gtx, th, "darwin", nil)
			at.Pop()
			img := goldentest.Render(t, gtx.Ops, image.Pt(300, 300).Mul(scale))
			// The star's box is 6 dp from the row's right edge, which is 6 dp from the card's.
			px := func(row, x, y int) color.NRGBA { // dp in the box of that row's star
				c := img.RGBAAt((20+196-6-6-24+x)*scale+scale/2, (20+6+32*row+4+y)*scale+scale/2)
				return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
			}
			for _, tc := range []struct {
				name      string
				row, x, y int
				want      color.NRGBA
			}{
				{"a row at rest has no star", 0, 12, 12, th.MenuBg},
				{"a starred row's star is filled", 1, 12, 12, th.ToggleOnBg},
				{"a starred row's box has no fill", 1, 2, 12, th.MenuBg},
				{"the picked row's star is filled", 2, 12, 12, th.ToggleOnText},
				{"the picked row's box has no fill", 2, 2, 12, th.ToggleOnBg},
				{"a star that isn't on is an outline", 3, 12, 12, th.StarHover},
				{"the box under the pointer", 3, 2, 12, th.StarHover},
				{"the row beside that box", 3, -2, 12, th.Hover},
				{"the box's round corner", 3, 0, 0, th.Hover},
				{"the box under the pointer on the picked row", 4, 2, 12, over(th.StarHoverOn, th.ToggleOnBg)},
			} {
				// Within 4: a filled path's pixels aren't quite full, which shows as a few steps of 255 where
				// black is drawn on the picked row's light fill.
				near := func(a, b uint8) bool { return max(a, b)-min(a, b) <= 4 }
				if got := px(tc.row, tc.x, tc.y); !near(got.R, tc.want.R) || !near(got.G, tc.want.G) || !near(got.B, tc.want.B) {
					t.Errorf("%s at %d×, %s, at (%d, %d) of row %d: %v, want %v", tokens.Name, scale, tc.name, tc.x, tc.y, tc.row, got, tc.want)
				}
			}
			// The outline is the muted colour somewhere on the star's top spike.
			found := false
			for y := 3; y < 9 && !found; y++ {
				for x := 9; x < 15 && !found; x++ {
					found = sameColour(px(0+3, x, y), th.Muted)
				}
			}
			if !found && scale == 2 {
				t.Errorf("%s at %d×: the outlined star has no pixel in the muted colour", tokens.Name, scale)
			}
		}
	}
}
