package kit

import (
	"image"
	"image/color"
	"os"
	"regexp"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// measurements is the file the palette's colours and sizes were written into when they were read from
// tradingview.com.
const measurements = "../../../docs/superpowers/specs/tradingview-ui-measurements.md"

// The table of colours is the one in the measurements file, section 8.4: eight rows of ten.
func TestPaletteHasTheMeasuredColours(t *testing.T) {
	doc, err := os.ReadFile(measurements)
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(doc), "### 8.4 Colour popup")
	if !found {
		t.Fatal("the measurements file has no section 8.4 Colour popup")
	}
	section, _, _ = strings.Cut(section, "\n### ")
	var want []color.NRGBA
	for _, row := range regexp.MustCompile(`(?m)^\| \d \| ((?:#[0-9a-f]{6} ?){10})\|$`).FindAllStringSubmatch(section, -1) {
		for _, hex := range strings.Fields(row[1]) {
			want = append(want, theme.Hex(hex))
		}
	}
	if len(want) != 80 {
		t.Fatalf("the measurements file has %d colours, want 80", len(want))
	}
	if len(paletteColors) != len(want) {
		t.Fatalf("the palette has %d colours, the measurements file %d", len(paletteColors), len(want))
	}
	for i, c := range paletteColors {
		if c != want[i] {
			t.Errorf("colour %d (row %d, column %d) is %s, measured %s", i, i/10+1, i%10+1, HexColor(c), HexColor(want[i]))
		}
	}
}

// paletteWindow is a window with a swatch button at 100,50 dp that opens a palette.
func paletteWindow(t *testing.T, scale float32) (w *kittest.Window, p *Palette, h *Host, picked *[]color.NRGBA) {
	p = &Palette{Value: theme.Hex("#ff9800")}
	b := &Button{Label: "Colour"}
	picked = new([]color.NRGBA)
	w, h, _ = dialogWindow(t, image.Pt(int(600*scale), int(500*scale)), scale, func(gtx layout.Context, th *Theme) {
		for {
			c, ok := p.Picked(gtx)
			if !ok {
				break
			}
			*picked = append(*picked, c)
		}
		for b.Clicked(gtx) {
			p.Open(th.Host, b)
		}
		b.Open = p.IsOpen(th.Host)
		defer op.Offset(image.Pt(gtx.Dp(100), gtx.Dp(50))).Push(gtx.Ops).Pop()
		SwatchLine(gtx, th, b, p.Value, 1)
	})
	return w, p, h, picked
}

func TestPaletteGrid(t *testing.T) {
	for _, scale := range []int{1, 2} {
		s := float32(scale)
		w, p, h, picked := paletteWindow(t, s)
		w.Frame()
		button, ok := w.FindButton("Colour")
		// A line's colour button is 75 × 34.
		if want := image.Rect(100, 50, 175, 84); !ok || button != scaled(want, scale) {
			t.Fatalf("at %d×: the colour button is at %v, want %v", scale, button, scaled(want, scale))
		}
		w.Click(float32(button.Min.X+10), float32(button.Min.Y+10))
		w.Frame()
		if !p.IsOpen(h) {
			t.Fatalf("at %d×: a click on the button doesn't open the palette", scale)
		}
		// The card is right under the button, their left edges in line: 250 wide, and as high as eight rows
		// with 15 over and under them and 6 more under the second.
		if got, want := p.Rect(), scaled(image.Rect(100, 84, 350, 84+214), scale); got != want {
			t.Errorf("at %d×: the palette is at %v, want %v", scale, got, want)
		}
		// 80 swatches, each a button named by its colour, 17 across and 23 apart, the first at 12,15.
		seen := map[image.Rectangle]bool{}
		for i, c := range paletteColors {
			r, ok := w.FindButton(HexColor(c))
			if !ok {
				t.Fatalf("at %d×: no swatch %s", scale, HexColor(c))
			}
			seen[r] = true
			if i == 8 || i == 9 { // the two blacks have one name
				continue
			}
			y := 15 + 23*(i/10)
			if i/10 >= 2 {
				y += 6
			}
			want := image.Rect(12+23*(i%10), y, 12+23*(i%10)+17, y+17).Add(image.Pt(100, 84))
			if r != scaled(want, scale) {
				t.Errorf("at %d×: swatch %d is at %v, want %v", scale, i, r, scaled(want, scale))
			}
		}
		if len(seen) != 79 { // FindButton finds the first of the two blacks twice
			t.Errorf("at %d×: %d places for 80 swatches", scale, len(seen))
		}
		if n := len(p.swatches); n != 80 {
			t.Errorf("the palette has %d swatches", n)
		}
		// The current colour is the one that is on, and only that.
		for i := range p.swatches {
			if on := p.swatches[i].On; on != (i == 11) {
				t.Errorf("at %d×: swatch %d on %v with orange as the current colour", scale, i, on)
			}
		}
		// A click reports its colour once, makes it the current one and leaves the palette open.
		blue, _ := w.FindButton("#2962ff")
		w.Click(float32(blue.Min.X+3), float32(blue.Min.Y+3))
		w.Frame()
		if len(*picked) != 1 || (*picked)[0] != theme.Hex("#2962ff") || p.Value != theme.Hex("#2962ff") {
			t.Errorf("at %d×: a click on blue picked %v, the value is %v", scale, *picked, p.Value)
		}
		w.Frame()
		if len(*picked) != 1 || !p.IsOpen(h) || !p.swatches[16].On || p.swatches[11].On {
			t.Errorf("at %d×: after the click: picked %v, open %v, blue on %v, orange on %v", scale, *picked, p.IsOpen(h), p.swatches[16].On, p.swatches[11].On)
		}
		// Esc closes it.
		w.Press(key.NameEscape, 0)
		w.Frame()
		if p.IsOpen(h) {
			t.Errorf("at %d×: Esc leaves the palette open", scale)
		}
	}
}

// A colour that isn't in the grid rings no swatch, and the ring is drawn in the theme's colour for it.
func TestPaletteRing(t *testing.T) {
	w, p, _, _ := paletteWindow(t, 1)
	p.Value = theme.Hex("#3a78aa")
	w.Frame()
	button, _ := w.FindButton("Colour")
	w.Click(float32(button.Min.X+10), float32(button.Min.Y+10))
	w.Frame()
	for i := range p.swatches {
		if p.swatches[i].On {
			t.Errorf("swatch %d is on for a colour the grid doesn't have", i)
		}
	}
	if theme.Dark.SwatchRing != theme.Hex("#dbdbdb") || theme.Light.SwatchRing != theme.Hex("#000000") {
		t.Errorf("the ring is %v and %v", theme.Dark.SwatchRing, theme.Light.SwatchRing)
	}
}

// A fill's colour button is a square of 34.
func TestSwatchSizes(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, scale := range []int{1, 2} {
		gtx := testContext(image.Pt(1000, 1000), float32(scale))
		if got, want := Swatch(gtx, th, &Button{}, theme.Hex("#ff0000")).Size, image.Pt(34, 34).Mul(scale); got != want {
			t.Errorf("at %d×: a swatch is %v, want %v", scale, got, want)
		}
		if got, want := SwatchLine(gtx, th, &Button{}, theme.Hex("#ff0000"), 2).Size, image.Pt(75, 34).Mul(scale); got != want {
			t.Errorf("at %d×: a line's swatch is %v, want %v", scale, got, want)
		}
	}
	if got := HexColor(color.NRGBA{R: 0x3a, G: 0x78, B: 0xaa, A: 0x80}); got != "#3a78aa" {
		t.Errorf("HexColor is %q", got)
	}
}

func scaled(r image.Rectangle, scale int) image.Rectangle {
	return image.Rectangle{Min: r.Min.Mul(scale), Max: r.Max.Mul(scale)}
}
