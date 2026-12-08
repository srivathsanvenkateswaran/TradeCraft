//go:build golden

package kit

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// fieldPicture draws a window of size dp with one field, 8 dp from its edges, after do has used it.
func fieldPicture(t *testing.T, tokens theme.Tokens, size image.Point, scale int, f *TextField, focus bool, do func(w *kittest.Window)) *image.RGBA {
	th := NewTheme(tokens, shaper)
	var fs FocusSet
	w := kittest.New(t, size.Mul(scale), float32(scale), func(gtx layout.Context) {
		paint.Fill(gtx.Ops, th.Panel2) // the field has no fill: what it is on shows in it
		if focus {
			focus = false
			f.Focus(gtx)
		}
		pad := gtx.Dp(8)
		defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Constraints{Max: gtx.Constraints.Max.Sub(image.Pt(2*pad, 2*pad))}
		f.Layout(gtx, th, &fs)
	})
	if do != nil {
		do(w)
	}
	return goldentest.Render(t, w.Ops(), size.Mul(scale))
}

// TestTextFieldSheet writes a picture of the field's states to look at, with -golden-local. The columns are
// the dark theme at 2× and at 1× with every pixel doubled, and then the light one.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/kit -run TestTextFieldSheet -golden-local
func TestTextFieldSheet(t *testing.T) {
	if !goldentest.Local() {
		t.Skip("the sheet is for looking at: run with -golden-local")
	}
	press := func(names ...key.Name) func(w *kittest.Window) {
		return func(w *kittest.Window) {
			for _, n := range names {
				w.Press(n, 0)
			}
		}
	}
	long := "BINANCE:BTCUSDT, BINANCE:ETHUSDT, NASDAQ:AAPL"
	states := []struct {
		f     TextField
		text  string
		focus bool
		do    func(w *kittest.Window)
	}{
		{f: TextField{Placeholder: "Add symbol to Majors (Enter)"}},
		{f: TextField{Placeholder: "Add symbol to Majors (Enter)"}, focus: true},
		{text: "BTCUSDT"},
		{text: "BTCUSDT", focus: true}, // all of it is selected
		{text: "BTCUSDT", focus: true, do: press(key.NameEnd)},
		{text: "BTCUSDT", focus: true, do: press(key.NameEnd, key.NameLeftArrow, key.NameLeftArrow, key.NameLeftArrow)},
		{text: "BTCUSDT", focus: true, do: press(key.NameHome)},
		{text: long},
		{text: long, focus: true, do: press(key.NameEnd)},
		{f: TextField{Size: Search, Placeholder: "BTC, AAPL, EURUSD"}},
		{f: TextField{Size: Search, Placeholder: "BTC, AAPL, EURUSD"}, focus: true},
		{f: TextField{Size: Search}, text: "ETH", focus: true, do: press(key.NameEnd)},
		{f: TextField{Centered: true, Width: 46, Placeholder: "7m"}},
		{f: TextField{Centered: true, Width: 46, Placeholder: "7m"}, focus: true},
		{f: TextField{Centered: true, Width: 46}, text: "2h", focus: true, do: press(key.NameEnd)},
		{f: TextField{Centered: true, Width: 46}, text: "2h", focus: true},
		{f: TextField{Numeric: true, Width: 100}, text: "-0.05", focus: true},
	}
	cell := image.Pt(240, 54)
	sheet := image.NewRGBA(image.Rect(0, 0, 4*2*cell.X, len(states)*2*cell.Y))
	for row := range states {
		col := 0
		for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
			for _, scale := range []int{2, 1} {
				st := &states[row]
				f := &TextField{Placeholder: st.f.Placeholder, Size: st.f.Size, Centered: st.f.Centered, Numeric: st.f.Numeric, Width: st.f.Width}
				f.SetText(st.text)
				img := fieldPicture(t, tokens, cell, scale, f, st.focus, st.do)
				if scale == 1 {
					img = enlarge(img, 2)
				}
				draw.Draw(sheet, img.Rect.Add(image.Pt(col*2*cell.X, row*2*cell.Y)), img, image.Point{}, draw.Src)
				col++
			}
		}
	}
	goldentest.Check(t, "testdata/golden", "textfield-sheet", sheet)
}

// ink is the rectangle of the pixels in a field of that height that aren't its fill, without its line and
// corners.
func ink(img *image.RGBA, scale, height int, fill color.NRGBA) image.Rectangle {
	var r image.Rectangle
	inside := image.Rect(8, 8, 232, 8+height).Inset(5)
	for y := inside.Min.Y * scale; y < inside.Max.Y*scale; y++ {
		for x := inside.Min.X * scale; x < inside.Max.X*scale; x++ {
			if c := img.RGBAAt(x, y); c != (color.RGBA{fill.R, fill.G, fill.B, 255}) {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// The text is where the placeholder was, in every size.
func TestTextIsWhereThePlaceholderWas(t *testing.T) {
	size := image.Pt(240, 64)
	for _, scale := range []int{1, 2} {
		for _, fieldSize := range []Size{Regular, Compact, Search, Tall} {
			placeholder := fieldPicture(t, theme.Dark, size, scale, &TextField{Size: fieldSize, Placeholder: "BTCUSDT"}, false, nil)
			f := &TextField{Size: fieldSize}
			f.SetText("BTCUSDT")
			text := fieldPicture(t, theme.Dark, size, scale, f, false, nil)
			height := int(f.look().height)
			if a, b := ink(placeholder, scale, height, theme.Dark.Panel2), ink(text, scale, height, theme.Dark.Panel2); a != b || a.Empty() {
				t.Errorf("at %dx, size %d: the placeholder is in %v and the text in %v", scale, fieldSize, a, b)
			}
		}
	}
}

// The focused field has a ring of 2 dp in the accent colour inside its edge, the others a line of 1 dp, and
// inside that what the field is on: it has no fill, as tradingview.com's. The caret is there half of the
// time, and 1 dp wide at the start of the text, which is 10 dp inside the field.
func TestFocusAndCaretPixels(t *testing.T) {
	size := image.Pt(240, 54)
	rgba := func(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{1, 2} {
			for _, tc := range []struct {
				name  string
				focus bool
				wait  time.Duration
				line  color.NRGBA
				width int // of the line, dp
				caret int // dp
			}{
				{"without the focus", false, 0, tokens.Border, 1, 0},
				{"with the focus", true, 0, tokens.Accent, 2, 1},
				{"half a second later", true, 500 * time.Millisecond, tokens.Accent, 2, 0},
				{"a second later", true, time.Second, tokens.Accent, 2, 1},
				{"after Esc", true, -1, tokens.Border, 1, 0},
			} {
				img := fieldPicture(t, tokens, size, scale, &TextField{}, tc.focus, func(w *kittest.Window) {
					if tc.wait < 0 {
						w.Press(key.NameEscape, 0)
					} else {
						w.Advance(tc.wait)
					}
				})
				var got strings.Builder
				want := strings.Repeat("p", scale) + strings.Repeat("l", tc.width*scale) + strings.Repeat("p", scale)
				for x := 7 * scale; x < (9+tc.width)*scale; x++ {
					switch img.RGBAAt(x, 22*scale) {
					case rgba(tokens.Panel2):
						got.WriteByte('p')
					case rgba(tc.line):
						got.WriteByte('l')
					default:
						got.WriteByte('?')
					}
				}
				if got.String() != want {
					t.Errorf("%s at %dx, %s: the edge is %s, want %s", tokens.Name, scale, tc.name, got.String(), want)
				}
				caret := ink(img, scale, int(fieldLooks[Regular].height), tokens.Panel2)
				if caret.Dx() != tc.caret*scale || tc.caret > 0 && (caret.Min.X != 16*scale || caret.Dy() < 14*scale) {
					t.Errorf("%s at %dx, %s: the caret is %v", tokens.Name, scale, tc.name, caret)
				}
			}
		}
	}
}

// The caret is as wide in the first frame with the focus as in the next ones.
func TestCaretKeepsItsWidth(t *testing.T) {
	for _, centred := range []bool{false, true} {
		picture := func(wait time.Duration) *image.RGBA {
			f := &TextField{Centered: centred}
			f.SetText("BTCUSDT")
			return fieldPicture(t, theme.Dark, image.Pt(240, 54), 2, f, true, func(w *kittest.Window) { w.Advance(wait) })
		}
		if bad, _ := goldentest.Diff(picture(time.Second), picture(0), 0); bad > 0 {
			t.Errorf("centred %v: %d pixels change after a blink", centred, bad)
		}
	}
}

// An Invalid field has the ring of 2 dp in the Down colour, with the focus and without it, and a Tall one has
// corners of 8 dp: its corner pixel is the window's.
func TestInvalidRing(t *testing.T) {
	size := image.Pt(240, 64)
	rgba := func(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{1, 2} {
			for _, focus := range []bool{false, true} {
				f := &TextField{Size: Tall, Centered: true, Caps: true, Invalid: true}
				f.SetText("4X")
				img := fieldPicture(t, tokens, size, scale, f, focus, nil)
				var got strings.Builder
				want := strings.Repeat("p", scale) + strings.Repeat("l", 2*scale) + strings.Repeat("p", scale)
				for x := 7 * scale; x < 11*scale; x++ {
					switch img.RGBAAt(x, 32*scale) {
					case rgba(tokens.Panel2):
						got.WriteByte('p')
					case rgba(tokens.Down):
						got.WriteByte('l')
					default:
						got.WriteByte('?')
					}
				}
				if got.String() != want {
					t.Errorf("%s at %dx, focus %v: the edge is %s, want %s", tokens.Name, scale, focus, got.String(), want)
				}
				if c := img.RGBAAt(8*scale, 8*scale); c != rgba(tokens.Panel2) {
					t.Errorf("%s at %dx: the corner is %v, not rounded", tokens.Name, scale, c)
				}
				if c := img.RGBAAt(8*scale+8*scale, 8*scale); c != rgba(tokens.Down) {
					t.Errorf("%s at %dx: the top edge 8 dp from the corner is %v", tokens.Name, scale, c)
				}
			}
		}
	}
}
