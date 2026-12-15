package kit

import (
	"image"
	"image/color"
	"os"
	"regexp"
	"strconv"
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

// A colour that isn't in the grid rings no swatch.
func TestPaletteWithAnotherColour(t *testing.T) {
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

// paletteLog is what a palette with its lower half reported.
type paletteLog struct {
	picks  []color.NRGBA
	alphas []alphaEvent
	added  []color.NRGBA
	widths []int
	dashes []int
}

// lowerWindow is paletteWindow with the lower half, and with Line when line is set: the colour is #2962ff
// at 100% opacity, 2 px, solid, and the button opens the palette at once.
func lowerWindow(t *testing.T, scale int, line bool) (*kittest.Window, *Palette, *Host, *paletteLog) {
	t.Helper()
	p := &Palette{Value: theme.Hex("#2962ff"), Opacity: true, Alpha: 255, Line: line, Width: 2}
	b := &Button{Label: "Colour"}
	log := &paletteLog{}
	fs := &FocusSet{}
	p.Focus = fs
	w, h, _ := dialogWindow(t, image.Pt(600, 700).Mul(scale), float32(scale), func(gtx layout.Context, th *Theme) {
		for {
			c, ok := p.Picked(gtx)
			if !ok {
				break
			}
			log.picks = append(log.picks, c)
		}
		for {
			a, done, ok := p.AlphaChanged(gtx)
			if !ok {
				break
			}
			log.alphas = append(log.alphas, alphaEvent{a, done})
		}
		for {
			c, ok := p.Added(gtx)
			if !ok {
				break
			}
			log.added = append(log.added, c)
		}
		for {
			n, ok := p.WidthPicked(gtx)
			if !ok {
				break
			}
			log.widths = append(log.widths, n)
		}
		for {
			n, ok := p.DashPicked(gtx)
			if !ok {
				break
			}
			log.dashes = append(log.dashes, n)
		}
		for b.Clicked(gtx) {
			p.Open(th.Host, b)
		}
		b.Open = p.IsOpen(th.Host)
		defer op.Offset(image.Pt(gtx.Dp(100), gtx.Dp(50))).Push(gtx.Ops).Pop()
		SwatchLine(gtx, th, b, p.Value, 1)
	})
	w.Frame()
	r, _ := w.FindButton("Colour")
	w.Click(float32(r.Min.X+10), float32(r.Min.Y+10))
	w.Frame()
	if !p.IsOpen(h) {
		t.Fatal("the palette didn't open")
	}
	return w, p, h, log
}

// cardAt is a place in the open card, in dp from its top left corner, in device pixels of the window.
func cardAt(p *Palette, scale int, x, y float32) (float32, float32) {
	r := p.Rect()
	return float32(r.Min.X) + x*float32(scale), float32(r.Min.Y) + y*float32(scale)
}

// With Opacity the card is 250 × 318; with Line 250 × 436.
func TestPaletteWithOpacityIs318High(t *testing.T) {
	for _, scale := range []int{1, 2} {
		_, p, _, _ := lowerWindow(t, scale, false)
		if got, want := p.Rect().Size(), image.Pt(250, 318).Mul(scale); got != want {
			t.Errorf("at %d×: the card is %v, want %v", scale, got, want)
		}
		_, p, _, _ = lowerWindow(t, scale, true)
		if got, want := p.Rect().Size(), image.Pt(250, 436).Mul(scale); got != want {
			t.Errorf("at %d×: with Line the card is %v, want %v", scale, got, want)
		}
	}
}

// The "+" is a box of 17 with its tooltip, the slider 169 × 12 (its track 10 in the middle) at 12, 281, and
// the field 47 × 26 at 189, 280 (30.3, and 30.11 as compared on 2026-12-09).
func TestPaletteLowerHalfMeasures(t *testing.T) {
	for _, scale := range []int{1, 2} {
		w, p, _, _ := lowerWindow(t, scale, false)
		origin := p.Rect().Min
		plus, ok := w.FindButton(addCustomColor)
		if want := scaled(image.Rect(12, 230, 29, 247), scale).Add(origin); !ok || plus != want {
			t.Errorf("at %d×: the \"+\" is at %v, want %v", scale, plus, want)
		}
		if got, want := p.slider.width, 169*scale; got != want {
			t.Errorf("at %d×: the slider is %d px wide, want %d", scale, got, want)
		}
		if got, want := p.percent.size, image.Pt(47, 26).Mul(scale); got != want {
			t.Errorf("at %d×: the field is %v, want %v", scale, got, want)
		}
		if _, ok := w.Find(opacityTitle); !ok {
			t.Errorf("at %d×: no %q", scale, opacityTitle)
		}
		if got := p.percent.Text(); got != "100" {
			t.Errorf("at %d×: the field reads %q", scale, got)
		}
	}
}

// Dragging the slider to its middle: alphas on the way, 128 at the release, and the field reads 50.
func TestOpacityDrag(t *testing.T) {
	w, p, _, log := lowerWindow(t, 1, false)
	x0, y := cardAt(p, 1, 12+6+157, 288+5)
	x1, _ := cardAt(p, 1, 12+6+0.5*157, 288+5)
	w.Drag(x0, y, x1, y, 4)
	w.Frame()
	if len(log.alphas) < 2 {
		t.Fatalf("the drag reported %v", log.alphas)
	}
	last := log.alphas[len(log.alphas)-1]
	if last != (alphaEvent{128, true}) || log.alphas[len(log.alphas)-2].done {
		t.Errorf("the drag reported %v; want steps not done, then 128 done", log.alphas)
	}
	if p.Alpha != 128 || p.percent.Text() != "50" {
		t.Errorf("after the drag: alpha %d, the field %q", p.Alpha, p.percent.Text())
	}
}

// 35 and Enter in the field: alpha 89, done, and the thumb at 35%.
func TestOpacityTyped(t *testing.T) {
	w, p, _, log := lowerWindow(t, 1, false)
	x, y := cardAt(p, 1, 189+20, 280+13)
	w.Click(x, y)
	w.Frame()
	w.Press("A", key.ModShortcut)
	w.Type("35")
	w.Press(key.NameReturn, 0)
	w.Frame()
	if len(log.alphas) != 1 || log.alphas[0] != (alphaEvent{89, true}) {
		t.Errorf("typing 35 reported %v", log.alphas)
	}
	if !near(p.slider.Value, 0.35) {
		t.Errorf("the thumb is at %v", p.slider.Value)
	}
}

// The "+" turns the card into the picker, 248 × 246, its field holding the colour; ff8800 and Add: Added
// gives it and the popup closes. With Custom set to it, it is a swatch before the "+", picked.
func TestAddACustomColour(t *testing.T) {
	for _, scale := range []int{1, 2} {
		w, p, h, log := lowerWindow(t, scale, false)
		plus, _ := w.FindButton(addCustomColor)
		w.Click(float32(plus.Min.X+3), float32(plus.Min.Y+3))
		w.Frame()
		if !p.picking || p.Rect().Size() != image.Pt(248, 246).Mul(scale) {
			t.Fatalf("at %d×: after the \"+\" the card is %v, picking %v", scale, p.Rect().Size(), p.picking)
		}
		if got := p.picker.field.Text(); got != "2962ff" {
			t.Errorf("at %d×: the field holds %q", scale, got)
		}
		w.Press("A", key.ModShortcut)
		w.Type("ff8800")
		w.Frame()
		add, ok := w.FindButton(addLabel)
		if !ok {
			t.Fatalf("at %d×: no Add", scale)
		}
		w.Click(float32(add.Min.X+5), float32(add.Min.Y+5))
		w.Frame()
		if len(log.added) != 1 || log.added[0] != theme.Hex("#ff8800") || p.IsOpen(h) {
			t.Errorf("at %d×: Add gave %v, open %v", scale, log.added, p.IsOpen(h))
		}
		if len(p.Custom) != 1 || p.Custom[0] != theme.Hex("#ff8800") {
			t.Errorf("at %d×: Custom is %v", scale, p.Custom)
		}
		// Opened again: the own colour is the first of its row, picked, and the "+" after it.
		b, _ := w.FindButton("Colour")
		w.Click(float32(b.Min.X+5), float32(b.Min.Y+5))
		w.Frame()
		own, ok := w.FindButton("#ff8800")
		if want := scaled(image.Rect(12, 230, 29, 247), scale).Add(p.Rect().Min); !ok || own != want {
			t.Errorf("at %d×: the own colour is at %v, want %v", scale, own, want)
		}
		if len(p.customs) != 1 || !p.customs[0].On {
			t.Errorf("at %d×: the own colour isn't picked", scale)
		}
		if plus, _ := w.FindButton(addCustomColor); plus.Min.X != own.Min.X+23*scale {
			t.Errorf("at %d×: the \"+\" is at %v, the own colour at %v", scale, plus, own)
		}
	}
}

// The picker's parts at 30.3's places: the swatch 26 at 12, 12, the field 68 × 26, Add 42 × 28 at the right,
// the square 200 × 184 at 12, 50 and the strip 17 × 184 at 219, 50.
func TestThePickerMeasures(t *testing.T) {
	for _, scale := range []int{1, 2} {
		w, p, _, _ := lowerWindow(t, scale, false)
		plus, _ := w.FindButton(addCustomColor)
		w.Click(float32(plus.Min.X+3), float32(plus.Min.Y+3))
		w.Frame()
		o := p.Rect().Min
		if got, want := p.picker.field.size, image.Pt(68, 26).Mul(scale); got != want {
			t.Errorf("at %d×: the field is %v, want %v", scale, got, want)
		}
		add, _ := w.FindButton(addLabel)
		if want := scaled(image.Rect(248-12-42, 11, 248-12, 39), scale).Add(o); add != want {
			t.Errorf("at %d×: Add is at %v, want %v", scale, add, want)
		}
		// A press at the square's middle is half saturation and half brightness; one at the strip's top is red.
		x, y := cardAt(p, scale, 12+100, 50+92)
		w.Click(x, y)
		w.Frame()
		if !near(float32(p.picker.s), 0.5) || !near(float32(p.picker.v), 0.5) {
			t.Errorf("at %d×: the square's middle is s %v, v %v", scale, p.picker.s, p.picker.v)
		}
		x, y = cardAt(p, scale, 219+8, 50+46)
		w.Click(x, y)
		w.Frame()
		if !near(float32(p.picker.h), 0.25) {
			t.Errorf("at %d×: a quarter down the strip is hue %v", scale, p.picker.h)
		}
	}
}

// A drag to the square's top right corner with the strip at its top gives ff0000.
func TestTheSquareAndTheStripSetTheField(t *testing.T) {
	w, p, _, _ := lowerWindow(t, 1, false)
	plus, _ := w.FindButton(addCustomColor)
	w.Click(float32(plus.Min.X+3), float32(plus.Min.Y+3))
	w.Frame()
	x, y := cardAt(p, 1, 219+8, 50+100)
	x1, y1 := cardAt(p, 1, 219+8, 50-30)
	w.Drag(x, y, x1, y1, 3)
	x, y = cardAt(p, 1, 12+50, 50+100)
	x1, y1 = cardAt(p, 1, 12+260, 50-40)
	w.Drag(x, y, x1, y1, 3)
	w.Frame()
	if got := p.picker.field.Text(); got != "ff0000" {
		t.Errorf("the field holds %q, want ff0000", got)
	}
}

// The field takes #rrggbb and rrggbb and refuses anything else with its Invalid ring; Add refuses it too.
func TestABadHexIsRefused(t *testing.T) {
	w, p, h, log := lowerWindow(t, 1, false)
	plus, _ := w.FindButton(addCustomColor)
	w.Click(float32(plus.Min.X+3), float32(plus.Min.Y+3))
	w.Frame()
	for _, c := range []struct {
		typed string
		ok    bool
	}{{"#ff8800", true}, {"ff8800", true}, {"ff88", false}, {"gg8800", false}, {"#ff88001", false}} {
		w.Press("A", key.ModShortcut)
		w.Type(c.typed)
		w.Frame()
		if p.picker.field.Invalid == c.ok {
			t.Errorf("%q: Invalid %v", c.typed, p.picker.field.Invalid)
		}
	}
	w.Press(key.NameReturn, 0)
	w.Frame()
	if len(log.added) != 0 || !p.IsOpen(h) {
		t.Errorf("Enter on a bad colour added %v, open %v", log.added, p.IsOpen(h))
	}
	w.Press("A", key.ModShortcut)
	w.Type("#00ff00")
	w.Press(key.NameReturn, 0)
	w.Frame()
	if len(log.added) != 1 || log.added[0] != theme.Hex("#00ff00") || p.IsOpen(h) {
		t.Errorf("Enter on #00ff00 added %v, open %v", log.added, p.IsOpen(h))
	}
}

// With Line: four thicknesses and three styles, the current ones on; a click reports through WidthPicked
// and DashPicked and leaves the popup open.
func TestThicknessAndStyle(t *testing.T) {
	for _, scale := range []int{1, 2} {
		w, p, h, log := lowerWindow(t, scale, true)
		o := p.Rect().Min
		for i := range 4 {
			r, ok := w.FindButton(strconv.Itoa(i+1) + "px")
			if want := scaled(image.Rect(10+57*i, 334, 10+57*(i+1), 366), scale).Add(o); !ok || r != want {
				t.Errorf("at %d×: %dpx is at %v, want %v", scale, i+1, r, want)
			}
			if p.widths[i].On != (i == 1) {
				t.Errorf("at %d×: %dpx on %v with 2 px", scale, i+1, p.widths[i].On)
			}
		}
		for i, name := range lineStyleNames {
			r, ok := w.FindButton(name)
			if want := scaled(image.Rect(10+76*i, 392, 10+76*(i+1), 424), scale).Add(o); !ok || r != want {
				t.Errorf("at %d×: %s is at %v, want %v", scale, name, r, want)
			}
		}
		r, _ := w.FindButton("4px")
		w.Click(float32(r.Min.X+5), float32(r.Min.Y+5))
		r, _ = w.FindButton("Dotted line")
		w.Click(float32(r.Min.X+5), float32(r.Min.Y+5))
		w.Frame()
		if len(log.widths) != 1 || log.widths[0] != 4 || len(log.dashes) != 1 || log.dashes[0] != 2 || !p.IsOpen(h) {
			t.Errorf("at %d×: widths %v, dashes %v, open %v", scale, log.widths, log.dashes, p.IsOpen(h))
		}
		if !p.widths[3].On || !p.dashes[2].On {
			t.Errorf("at %d×: the picked choices aren't on", scale)
		}
	}
}

// Without Opacity the palette is stage 1b's: 250 × 214 and no lower half.
func TestPaletteWithoutOpacityIsAsBefore(t *testing.T) {
	w, p, _, _ := paletteWindow(t, 1)
	b, _ := w.FindButton("Colour")
	w.Click(float32(b.Min.X+10), float32(b.Min.Y+10))
	w.Frame()
	if got := p.Rect().Size(); got != image.Pt(250, 214) {
		t.Errorf("the card is %v", got)
	}
	if _, ok := w.FindButton(addCustomColor); ok {
		t.Error("the palette without Opacity has a \"+\"")
	}
}

// The opacity's % field writes its number in #dbdbdb / #000 (30.3), not a field's usual text colour.
func TestThePercentFieldsText(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		th := NewTheme(tokens, shaper)
		want := theme.Hex(map[string]string{"dark": "#dbdbdb", "light": "#000000"}[tokens.Name])
		if got := (&TextField{Size: Inline}).ink(th); got != want {
			t.Errorf("%s: the field's text is %v, want %v", tokens.Name, got, want)
		}
		if got := (&TextField{}).ink(th); got != th.Text {
			t.Errorf("%s: a regular field's text is %v", tokens.Name, got)
		}
	}
}

// A line without opacity (an indicator's) has the thickness and the style where the opacity was: the card is
// 56 dp lower than the one with it and has no opacity, and the choices are as they were less that.
func TestALineWithoutOpacity(t *testing.T) {
	for _, scale := range []int{1, 2} {
		w, p, _, _ := lowerWindow(t, scale, true)
		withOpacity := p.Rect()
		w.Press(key.NameEscape, 0)
		w.Frame()
		p.NoOpacity = true
		a, _ := w.FindButton("Colour")
		w.Click(float32(a.Min.X+3), float32(a.Min.Y+3))
		w.Frame()
		o := p.Rect()
		if o.Dy() != withOpacity.Dy()-56*scale {
			t.Errorf("at %d×: the card is %d high, was %d with the opacity", scale, o.Dy(), withOpacity.Dy())
		}
		if _, ok := w.Find("Opacity"); ok {
			t.Errorf("at %d×: the card has an opacity", scale)
		}
		r, ok := w.FindButton("2px")
		if want := scaled(image.Rect(10+57, 334-56, 10+57*2, 366-56), scale).Add(o.Min); !ok || r != want {
			t.Errorf("at %d×: 2px is at %v, want %v", scale, r, want)
		}
	}
}
