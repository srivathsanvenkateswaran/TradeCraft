package kit

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kept"
)

// Lengths of the colour popup and of the button that opens it, in dp: TradingView's
// (tradingview-ui-measurements.md, 8.4 and 8.3).
const (
	paletteCols             = 10
	paletteWidth    unit.Dp = 250
	paletteSwatch   unit.Dp = 17 // a swatch's side
	palettePitch    unit.Dp = 23 // from one swatch to the next, across and down
	paletteLeft     unit.Dp = 12 // from the card's edge to the first swatch
	paletteTop      unit.Dp = 15 // from the card's top to the first row, and from the last row to its bottom
	paletteGroupGap unit.Dp = 6  // more than the pitch between the base colours' row and their shades
	paletteRadius   unit.Dp = 2  // a swatch's corners
	paletteRingGap  unit.Dp = 3  // from a swatch to the ring around it
	paletteRingLine unit.Dp = 2  // the ring's line; its outer corners have paletteRingGap + paletteRingLine + 1

	swatchBox    unit.Dp = 34 // the button that opens the popup: its height, and its width without a line
	swatchWide   unit.Dp = 75 // its width with a line beside the colour
	swatchRadius unit.Dp = 6
	swatchInset  unit.Dp = 5  // from the button's edge to the colour
	swatchSide   unit.Dp = 24 // the colour's square
	swatchInner  unit.Dp = 3  // its corners
	swatchLineAt unit.Dp = 37 // from the button's left edge to the line
	swatchLine   unit.Dp = 30 // how long the line is
)

// Palette is the colour popup: TradingView's grid of swatches, a row of greys, a row of base colours and
// six rows of their shades, with a ring around the one that is Value. The caller keeps it between frames,
// opens it from the Swatch that shows the colour, and asks Picked in every frame.
//
// A click on a swatch picks it; the popup stays open, as TradingView's, and closes at Esc or a press
// beside it. Tab goes through the swatches, and Enter and Space pick the one with the focus.
//
// With Opacity it has TradingView's lower half under the grid (measurements 8.4, 25.2 and 30.3): a line, a
// row of the user's own colours (Custom) ending in a "+", and the opacity as a slider and a field of
// percent. The "+" turns the card into a colour picker: a hex field, a saturation and brightness square and
// a hue strip, and Add, which picks the colour, closes the popup and adds the colour to Custom (Added). With
// Line it has, under that, the line's thickness and its style.
type Palette struct {
	Value color.NRGBA // the current colour, which is ringed; its alpha isn't looked at

	Opacity bool          // the row of own colours and the opacity under the grid
	Alpha   uint8         // the opacity, 0 to 255
	Custom  []color.NRGBA // the user's own colours, in the row before the "+"
	Line    bool          // for a line: "Thickness" and "Line style" under the opacity
	// NoOpacity leaves the opacity out of a Line popup, for a line whose colour has none: an indicator's
	// (decision 14). The thickness and the style move up into its place.
	NoOpacity bool
	Width     int // 1 to 4
	Dash      int // 0 solid, 1 dashed, 2 dotted
	// Focus is the window's FocusSet, which the popup's fields are laid out with; nil for one of its own.
	Focus *FocusSet
	// Gap is between the popup and what it hangs from: 0 under a colour button of a dialog, 2 dp under the
	// selected drawing's toolbar (25.2).
	Gap unit.Dp

	popup    Popup
	host     *Host
	swatches [len(paletteColors)]Area
	picks    []color.NRGBA // not yet returned by Picked

	customs []Area
	plus    Area
	slider  Slider
	percent TextField
	alphas  []alphaEvent // not yet returned by AlphaChanged
	widths  [4]Area
	dashes  [3]Area
	widthed []int // not yet returned by WidthPicked
	dashed  []int // not yet returned by DashPicked

	picking bool // the "+" turned the card into the picker
	picker  colourPicker
	added   []color.NRGBA // not yet returned by Added
	ownSet  FocusSet
}

// alphaEvent is a change of the opacity, and whether it is the end of one.
type alphaEvent struct {
	alpha uint8
	done  bool
}

// colourPicker is the card that the "+" opens: the colour as hue, saturation and brightness, each 0 to 1.
type colourPicker struct {
	h, s, v      float64
	field        TextField
	add          Area
	square, hues bool // the handlers of the square and the strip
	onSquare     bool // the square is pressed
	onHues       bool // the strip is pressed
	wantFocus    bool // the field takes the keyboard when it is next laid out
}

// Open opens the popup under from, the swatch that shows the colour.
func (p *Palette) Open(h *Host, from Anchor) {
	p.popup.From, p.popup.At = from, image.Rectangle{}
	p.open(h)
}

// OpenAt opens the popup under a place of the window, in px.
func (p *Palette) OpenAt(h *Host, anchor image.Rectangle) {
	p.popup.From, p.popup.At = nil, anchor
	p.open(h)
}

func (p *Palette) open(h *Host) {
	if p.popup.Content == nil {
		p.popup.Content = p.layout
	}
	p.popup.Place, p.popup.Gap = Below, p.Gap // right under its button, as TradingView's
	if p.host != h || !h.IsOpen(&p.popup) {
		p.picks = p.picks[:0]
		p.swatches = [len(paletteColors)]Area{}
		p.alphas, p.widthed, p.dashed, p.added = p.alphas[:0], p.widthed[:0], p.dashed[:0], p.added[:0]
		p.picking = false
		p.slider = Slider{Value: float32(p.Alpha) / 255, Label: "Opacity"}
		p.percent.SetText(strconv.Itoa(alphaPercent(p.Alpha)))
	}
	p.host = h
	h.Open(&p.popup)
}

// Close closes the popup.
func (p *Palette) Close(h *Host) { h.Close(&p.popup) }

// IsOpen is whether the popup is open.
func (p *Palette) IsOpen(h *Host) bool { return h != nil && h.IsOpen(&p.popup) }

// Rect is where the popup was drawn last, in pixels of the window.
func (p *Palette) Rect() image.Rectangle { return p.popup.Rect() }

// Picked is the colour of the swatch that was clicked, once for each click. Value is that colour from
// then on. It may be asked with a context without events.
func (p *Palette) Picked(gtx layout.Context) (color.NRGBA, bool) {
	if gtx.Enabled() {
		p.update(gtx)
	}
	if len(p.picks) == 0 {
		return color.NRGBA{}, false
	}
	c := p.picks[0]
	p.picks = p.picks[1:]
	return c, true
}

// update reads the clicks on the swatches, and the lower half's and the picker's controls.
func (p *Palette) update(gtx layout.Context) {
	if !p.IsOpen(p.host) {
		return
	}
	if p.picking {
		p.updatePicker(gtx)
		return
	}
	for i := range p.swatches {
		for p.swatches[i].Clicked(gtx) {
			p.Value = paletteColors[i]
			p.picks = append(p.picks, p.Value)
		}
	}
	if !p.Opacity && !p.Line {
		return
	}
	for i := range p.customs {
		for p.customs[i].Clicked(gtx) {
			if i < len(p.Custom) {
				p.Value = p.Custom[i]
				p.picks = append(p.picks, p.Value)
			}
		}
	}
	for p.plus.Clicked(gtx) {
		p.openPicker()
	}
	if p.slider.Changed(gtx) {
		p.Alpha = uint8(math.Round(float64(p.slider.Value) * 255))
		p.percent.SetText(strconv.Itoa(alphaPercent(p.Alpha)))
		p.alphas = append(p.alphas, alphaEvent{p.Alpha, false})
	}
	if p.slider.Released(gtx) {
		p.alphas = append(p.alphas, alphaEvent{p.Alpha, true})
	}
	if text, ok := p.percent.Submitted(gtx); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(text)); err == nil {
			n = max(0, min(100, n))
			p.Alpha = uint8(math.Round(float64(n) / 100 * 255))
			p.slider.Value = float32(n) / 100
			p.alphas = append(p.alphas, alphaEvent{p.Alpha, true})
		}
		p.percent.SetText(strconv.Itoa(alphaPercent(p.Alpha)))
	}
	if !p.Line {
		return
	}
	for i := range p.widths {
		for p.widths[i].Clicked(gtx) {
			p.Width = i + 1
			p.widthed = append(p.widthed, p.Width)
		}
	}
	for i := range p.dashes {
		for p.dashes[i].Clicked(gtx) {
			p.Dash = i
			p.dashed = append(p.dashed, i)
		}
	}
}

// alphaPercent is an alpha as the field shows it, a whole percent.
func alphaPercent(a uint8) int { return int(math.Round(float64(a) / 255 * 100)) }

// AlphaChanged is a change of the opacity, once for each: while the slider is dragged, with done false, and
// at its release or the field's Enter, with done true. Alpha is the new one from then on.
func (p *Palette) AlphaChanged(gtx layout.Context) (alpha uint8, done bool, ok bool) {
	if gtx.Enabled() {
		p.update(gtx)
	}
	if len(p.alphas) == 0 {
		return 0, false, false
	}
	e := p.alphas[0]
	p.alphas = p.alphas[1:]
	return e.alpha, e.done, true
}

// WidthPicked is a thickness picked under Line, 1 to 4, once for each click.
func (p *Palette) WidthPicked(gtx layout.Context) (int, bool) {
	if gtx.Enabled() {
		p.update(gtx)
	}
	return pop(&p.widthed)
}

// DashPicked is a line style picked under Line, 0 solid, 1 dashed, 2 dotted, once for each click.
func (p *Palette) DashPicked(gtx layout.Context) (int, bool) {
	if gtx.Enabled() {
		p.update(gtx)
	}
	return pop(&p.dashed)
}

// Added is a colour that the picker's Add, or Enter in its field, set: once for each. The popup has closed,
// and the colour is the first of Custom.
func (p *Palette) Added(gtx layout.Context) (color.NRGBA, bool) {
	if gtx.Enabled() {
		p.update(gtx)
	}
	if len(p.added) == 0 {
		return color.NRGBA{}, false
	}
	c := p.added[0]
	p.added = p.added[1:]
	return c, true
}

func pop(q *[]int) (int, bool) {
	if len(*q) == 0 {
		return 0, false
	}
	v := (*q)[0]
	*q = (*q)[1:]
	return v, true
}

// focusSet is the set the popup's fields are laid out with.
func (p *Palette) focusSet() *FocusSet {
	if p.Focus != nil {
		return p.Focus
	}
	return &p.ownSet
}

// HexColor is c as "#rrggbb", the form the state has an indicator's colours in.
func HexColor(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// paletteSize is the card's size.
func (p *Palette) paletteSize(gtx layout.Context) image.Point {
	switch {
	case p.picking:
		return image.Pt(gtx.Dp(pickerWidth), gtx.Dp(pickerHeight))
	case p.Line && p.NoOpacity:
		return image.Pt(gtx.Dp(paletteWidth), gtx.Dp(paletteLineHeight-paletteLowerStep))
	case p.Line:
		return image.Pt(gtx.Dp(paletteWidth), gtx.Dp(paletteLineHeight))
	case p.Opacity:
		return image.Pt(gtx.Dp(paletteWidth), gtx.Dp(paletteOpacityHeight))
	}
	last := swatchAt(gtx, len(paletteColors)-1)
	return image.Pt(gtx.Dp(paletteWidth), last.Max.Y+gtx.Dp(paletteTop))
}

// swatchAt is where swatch i is in the card.
func swatchAt(gtx layout.Context, i int) image.Rectangle {
	side, pitch := gtx.Dp(paletteSwatch), gtx.Dp(palettePitch)
	col, row := i%paletteCols, i/paletteCols
	at := image.Pt(gtx.Dp(paletteLeft)+col*pitch, gtx.Dp(paletteTop)+row*pitch)
	if row >= 2 {
		at.Y += gtx.Dp(paletteGroupGap)
	}
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}
}

// layout is the popup's content.
func (p *Palette) layout(gtx layout.Context) layout.Dimensions {
	h := p.host
	th := h.th
	was := len(p.picks)
	p.update(gtx)
	if len(p.picks) > was {
		gtx.Execute(op.InvalidateCmd{}) // for a caller that asked Picked before the host was laid out
	}
	size := p.paletteSize(gtx)
	MenuCard(gtx, th, image.Rectangle{Max: size})
	if p.picking {
		p.layoutPicker(gtx, th)
		return layout.Dimensions{Size: size}
	}
	radius := gtx.Dp(paletteRadius)
	gap, line := gtx.Dp(paletteRingGap), gtx.Dp(paletteRingLine)
	for i, c := range paletteColors {
		r := swatchAt(gtx, i)
		a := &p.swatches[i]
		a.Label, a.On = HexColor(c), sameRGB(c, p.Value)
		Fill(gtx, r, radius, c)
		if sameRGB(c, th.MenuBg) {
			Border(gtx, r, radius, th.SwatchEdge) // white on the light card has a line, as TradingView's
		}
		// The ring around the current colour, and a paler one around the swatch under the pointer.
		if ringed := th.SwatchRing; a.On || a.Hovered() {
			if !a.On {
				ringed = th.SwatchEdge
			}
			ring(gtx.Ops, r.Inset(-gap-line), radius+gap+line-1, r.Inset(-gap), radius+gap-1, ringed)
		}
		at := op.Offset(r.Min).Push(gtx.Ops)
		a.Layout(gtx, th, r.Size(), paletteRadius)
		at.Pop()
	}
	if p.Opacity || p.Line {
		p.layoutLower(gtx, th)
	}
	return layout.Dimensions{Size: size}
}

// sameRGB is whether a and b are the same colour, whatever their alpha.
func sameRGB(a, b color.NRGBA) bool { return a.R == b.R && a.G == b.G && a.B == b.B }

// Swatch draws the button that shows the colour c and opens the palette: TradingView's, a square with a
// line around it and the colour inside. The caller sets b's Label, its name for screen readers, and
// b.Open while the palette is open, asks b.Clicked, and opens the Palette from b.
func Swatch(gtx layout.Context, th *Theme, b *Button, c color.NRGBA) layout.Dimensions {
	return swatch(gtx, th, b, c, 0)
}

// SwatchLine is the Swatch of a line's colour: wider, with a piece of the line, width thick, beside the
// colour.
func SwatchLine(gtx layout.Context, th *Theme, b *Button, c color.NRGBA, width unit.Dp) layout.Dimensions {
	return swatch(gtx, th, b, c, max(width, 1))
}

// SwatchStyled is SwatchLine for a line with a style: dash 1 shows dashes of 5 dp with 3 between (measurements
// 8.3, a dashed level), dash 2 dots as long as the line is thick (P); 0 is solid.
func SwatchStyled(gtx layout.Context, th *Theme, b *Button, c color.NRGBA, width unit.Dp, dash int) layout.Dimensions {
	return swatchDashed(gtx, th, b, c, max(width, 1), dash)
}

func swatch(gtx layout.Context, th *Theme, b *Button, c color.NRGBA, width unit.Dp) layout.Dimensions {
	return swatchDashed(gtx, th, b, c, width, 0)
}

func swatchDashed(gtx layout.Context, th *Theme, b *Button, c color.NRGBA, width unit.Dp, dash int) layout.Dimensions {
	b.read(gtx, th)
	size := image.Pt(gtx.Dp(swatchBox), gtx.Dp(swatchBox))
	if width > 0 {
		size.X = gtx.Dp(swatchWide)
	}
	r := image.Rectangle{Max: size}
	area := b.reach(gtx, size)
	radius := gtx.Dp(swatchRadius)
	line := th.SwatchEdge
	switch {
	case b.Disabled:
	case b.Open:
		line = th.Accent
	case b.hovered:
		line = th.FieldHover
	}
	Border(gtx, r, radius, line)
	c.A = 255 // an indicator's colours have no opacity yet (decision 14)
	inset, side := gtx.Dp(swatchInset), gtx.Dp(swatchSide)
	Fill(gtx, image.Rect(inset, inset, inset+side, inset+side), gtx.Dp(swatchInner), c)
	if width > 0 {
		x, w := gtx.Dp(swatchLineAt), gtx.Dp(width)
		y := (size.Y - w) / 2
		on, off := gtx.Dp(swatchLine), 0
		switch dash {
		case 1:
			on, off = gtx.Dp(5), gtx.Dp(3)
		case 2:
			on, off = w, gtx.Dp(3)
		}
		end := x + gtx.Dp(swatchLine)
		for at := x; at < end; at += on + off {
			Fill(gtx, image.Rect(at, y, min(at+on, end), y+w), 0, c)
			if off == 0 {
				break
			}
		}
	}
	b.ring(gtx, th, radius)
	area.Pop()
	return layout.Dimensions{Size: size}
}

// Lengths of the lower half and of the picker, in dp (measurements 8.4, 25.2 and 30.3, and the places under
// the grid as compared on 2026-12-09, 30.11: 6 dp lower than 30.3 read them, with 12 under the field). The
// places of the thickness and the line style are proposed (P): 25.2 has their sizes and the card's height.
const (
	paletteOpacityHeight unit.Dp = 318
	paletteLineHeight    unit.Dp = 436
	paletteSepGap        unit.Dp = 15 // from the grid's last row to the line under it
	paletteCustomY       unit.Dp = 230
	palettePlusLine      unit.Dp = 13 // each bar of the "+"
	paletteTitleY        unit.Dp = 262
	paletteTitleLine     unit.Dp = 14 // the titles' line height, 12/14 sp
	paletteSliderY       unit.Dp = 288
	paletteSliderW       unit.Dp = 169
	palettePercentX      unit.Dp = 189
	palettePercentY      unit.Dp = 280
	palettePercentW      unit.Dp = 47
	palettePercentPad    unit.Dp = 14 // right of the number, where the "%" is
	paletteThickY        unit.Dp = 318
	paletteLowerStep     unit.Dp = paletteThickY - paletteTitleY // how far the thickness moves up without the opacity
	paletteStyleY        unit.Dp = 376
	paletteChoiceGap     unit.Dp = 16 // from a title's top to its choices
	paletteChoiceX       unit.Dp = 10
	paletteChoiceH       unit.Dp = 32
	paletteWidthW        unit.Dp = 57
	paletteDashW         unit.Dp = 76
	paletteChoiceRadius  unit.Dp = 4
	paletteSample        unit.Dp = 26 // the line in a choice

	pickerWidth    unit.Dp = 248
	pickerHeight   unit.Dp = 246
	pickerPad      unit.Dp = 12
	pickerRow      unit.Dp = 26 // the swatch, the "#" and the field
	pickerFieldW   unit.Dp = 68
	pickerAddW     unit.Dp = 42
	pickerAddH     unit.Dp = 28
	pickerAddR     unit.Dp = 8
	pickerSwatchR  unit.Dp = 4
	pickerSquareY  unit.Dp = 50
	pickerSquareW  unit.Dp = 200
	pickerSquareH  unit.Dp = 184
	pickerHuesX    unit.Dp = 219
	pickerHuesW    unit.Dp = 17
	pickerRadius   unit.Dp = 2
	pickerRing     unit.Dp = 14
	pickerRingLine unit.Dp = 2
	pickerMarkW    unit.Dp = 21
	pickerMarkH    unit.Dp = 9
)

// The names the lower half shows: TradingView's.
const (
	addCustomColor = "Add custom color"
	opacityTitle   = "Opacity"
	thicknessTitle = "Thickness"
	lineStyleTitle = "Line style"
	addLabel       = "Add"
)

// lineStyleNames are the line style's choices for screen readers, as the Style menu names them.
var lineStyleNames = [3]string{"Line", "Dashed line", "Dotted line"}

// customAt is where the own colour i is, the "+" being i = len(Custom).
func customAt(gtx layout.Context, i int) image.Rectangle {
	side, pitch := gtx.Dp(paletteSwatch), gtx.Dp(palettePitch)
	at := image.Pt(gtx.Dp(paletteLeft)+i*pitch, gtx.Dp(paletteCustomY))
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}
}

// layoutLower draws the lower half under the grid.
func (p *Palette) layoutLower(gtx layout.Context, th *Theme) {
	w := gtx.Dp(paletteWidth)
	left := gtx.Dp(paletteLeft)
	last := swatchAt(gtx, len(paletteColors)-1)
	y := last.Max.Y + gtx.Dp(paletteSepGap)
	// The line under the grid, #464646 / #dbdbdb (30.3), which are StarHover's values.
	Fill(gtx, image.Rect(left, y, w-left, y+max(1, gtx.Dp(1))), 0, th.StarHover)

	// The own colours, then the "+".
	for len(p.customs) < len(p.Custom) {
		p.customs = append(p.customs, Area{})
	}
	p.customs = p.customs[:len(p.Custom)]
	radius := gtx.Dp(paletteRadius)
	gap, line := gtx.Dp(paletteRingGap), gtx.Dp(paletteRingLine)
	for i, c := range p.Custom {
		r := customAt(gtx, i)
		a := &p.customs[i]
		a.Label, a.On = HexColor(c), sameRGB(c, p.Value)
		Fill(gtx, r, radius, opaque(c))
		Border(gtx, r, radius, opaque(c))
		if ringed := th.SwatchRing; a.On || a.Hovered() {
			if !a.On {
				ringed = th.SwatchEdge
			}
			ring(gtx.Ops, r.Inset(-gap-line), radius+gap+line-1, r.Inset(-gap), radius+gap-1, ringed)
		}
		at := op.Offset(r.Min).Push(gtx.Ops)
		a.Layout(gtx, th, r.Size(), paletteRadius)
		at.Pop()
	}
	plus := customAt(gtx, len(p.Custom))
	if p.plus.Hovered() {
		Fill(gtx, plus, radius, th.Hover)
	}
	bar, thick := gtx.Dp(palettePlusLine), max(1, gtx.Dp(1))
	cx, cy := plus.Min.X+plus.Dx()/2, plus.Min.Y+plus.Dy()/2
	// The plus's two bars are #dbdbdb in the dark theme (30.3), SwatchRing's value.
	Fill(gtx, image.Rect(cx-bar/2, cy-thick/2, cx-bar/2+bar, cy-thick/2+thick), 0, th.SwatchRing)
	Fill(gtx, image.Rect(cx-thick/2, cy-bar/2, cx-thick/2+thick, cy-bar/2+bar), 0, th.SwatchRing)
	p.plus.Label, p.plus.Tip = addCustomColor, Tip{Name: addCustomColor}
	at := op.Offset(plus.Min).Push(gtx.Ops)
	p.plus.Layout(gtx, th, plus.Size(), paletteRadius)
	at.Pop()

	// The opacity: its title, the slider and the field.
	up := unit.Dp(0) // how far the lines' choices move up where there is no opacity
	if p.Line && p.NoOpacity {
		up = paletteLowerStep
	} else {
		p.title(gtx, th, opacityTitle, gtx.Dp(paletteTitleY))
		c := opaque(p.Value)
		p.slider.Color = &c
		sgtx := gtx
		sgtx.Constraints.Min = image.Point{}
		at = op.Offset(image.Pt(left, gtx.Dp(paletteSliderY)-(gtx.Dp(sliderThumb)-gtx.Dp(sliderHeight))/2)).Push(gtx.Ops)
		p.slider.Layout(sgtx, th, paletteSliderW)
		at.Pop()
		p.percent.Size, p.percent.Width, p.percent.Numeric, p.percent.Whole = Inline, palettePercentW, true, true
		p.percent.End, p.percent.Suffix = true, "%"
		fgtx := gtx
		fgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(palettePercentW), gtx.Dp(fieldLooks[Inline].height))}
		at = op.Offset(image.Pt(gtx.Dp(palettePercentX), gtx.Dp(palettePercentY))).Push(gtx.Ops)
		p.percent.Layout(fgtx, th, p.focusSet())
		at.Pop()
	}

	if !p.Line {
		return
	}
	p.title(gtx, th, thicknessTitle, gtx.Dp(paletteThickY-up))
	y = gtx.Dp(paletteThickY-up) + gtx.Dp(paletteChoiceGap)
	for i := range p.widths {
		r := image.Rect(0, 0, gtx.Dp(paletteWidthW), gtx.Dp(paletteChoiceH)).Add(image.Pt(gtx.Dp(paletteChoiceX)+i*gtx.Dp(paletteWidthW), y))
		a := &p.widths[i]
		a.Label, a.On = fmt.Sprintf("%dpx", i+1), p.Width == i+1
		p.choice(gtx, th, a, r, func(r image.Rectangle) {
			sample, thick := gtx.Dp(paletteSample), max(1, gtx.Dp(unit.Dp(i+1)))
			x, y := r.Min.X+(r.Dx()-sample)/2, r.Min.Y+(r.Dy()-thick)/2
			Fill(gtx, image.Rect(x, y, x+sample, y+thick), 0, th.Text)
		})
	}
	p.title(gtx, th, lineStyleTitle, gtx.Dp(paletteStyleY-up))
	y = gtx.Dp(paletteStyleY-up) + gtx.Dp(paletteChoiceGap)
	for i := range p.dashes {
		r := image.Rect(0, 0, gtx.Dp(paletteDashW), gtx.Dp(paletteChoiceH)).Add(image.Pt(gtx.Dp(paletteChoiceX)+i*gtx.Dp(paletteDashW), y))
		a := &p.dashes[i]
		a.Label, a.On = lineStyleNames[i], p.Dash == i
		p.choice(gtx, th, a, r, func(r image.Rectangle) {
			drawSample(gtx, r, i, th.Text)
		})
	}
}

// title draws one of the lower half's titles at y, 12 sp in Muted on a line of 14.
func (p *Palette) title(gtx layout.Context, th *Theme, s string, y int) {
	_, size := th.face(Small)
	box := lineBox(gtx, size)
	at := op.Offset(image.Pt(gtx.Dp(paletteLeft), y-(box-gtx.Dp(paletteTitleLine))/2)).Push(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(paletteWidth), box)}
	th.Label(lgtx, s, Small, th.Muted)
	at.Pop()
}

// choice draws one of the thickness's or the style's choices at r: the picked one filled, one under the
// pointer in Hover (P).
func (p *Palette) choice(gtx layout.Context, th *Theme, a *Area, r image.Rectangle, draw func(image.Rectangle)) {
	radius := gtx.Dp(paletteChoiceRadius)
	switch {
	case a.On:
		Fill(gtx, r, radius, th.Border)
	case a.Hovered():
		Fill(gtx, r, radius, th.Hover)
	}
	draw(r)
	at := op.Offset(r.Min).Push(gtx.Ops)
	a.Layout(gtx, th, r.Size(), paletteChoiceRadius)
	at.Pop()
}

// drawSample draws a line of style dash (0 solid, 1 dashed, 2 dotted), 2 dp thick, 40 dp long, in the middle
// of r.
func drawSample(gtx layout.Context, r image.Rectangle, dash int, col color.NRGBA) {
	length, thick := gtx.Dp(40), max(1, gtx.Dp(2))
	x0, y := r.Min.X+(r.Dx()-length)/2, r.Min.Y+(r.Dy()-thick)/2
	on, off := length, 0
	switch dash {
	case 1:
		on, off = 5*thick, 6*thick // 30.2: dashed is 5 and 6 times the width
	case 2:
		on, off = thick, 3*thick // dotted 1 and 3
	}
	for x := x0; x < x0+length; x += on + off {
		Fill(gtx, image.Rect(x, y, min(x+on, x0+length), y+thick), 0, col)
	}
}

// opaque is c without its alpha.
func opaque(c color.NRGBA) color.NRGBA {
	c.A = 255
	return c
}

// openPicker turns the card into the picker, starting from the current colour.
func (p *Palette) openPicker() {
	p.picking = true
	k := &p.picker
	k.h, k.s, k.v = toHSV(p.Value)
	k.field.SetText(strings.TrimPrefix(HexColor(p.Value), "#"))
	k.field.Invalid = false
	k.field.SelectAll()
	k.wantFocus = true
}

// updatePicker reads the picker's field, its square, its strip and Add.
func (p *Palette) updatePicker(gtx layout.Context) {
	k := &p.picker
	if k.field.Changed(gtx) {
		if c, ok := parseHex(k.field.Text()); ok {
			k.h, k.s, k.v = toHSV(c)
			k.field.Invalid = false
		} else {
			k.field.Invalid = true
		}
	}
	add := false
	if _, ok := k.field.Submitted(gtx); ok {
		add = true
	}
	for k.add.Clicked(gtx) {
		add = true
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &k.square, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Press:
				k.onSquare = true
				fallthrough
			case pointer.Drag:
				if k.onSquare {
					w, h := float64(gtx.Dp(pickerSquareW)), float64(gtx.Dp(pickerSquareH))
					k.s = max(0, min(1, float64(e.Position.X)/w))
					k.v = max(0, min(1, 1-float64(e.Position.Y)/h))
					k.setField()
				}
			default:
				k.onSquare = false
			}
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &k.hues, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Press:
				k.onHues = true
				fallthrough
			case pointer.Drag:
				if k.onHues {
					h := float64(gtx.Dp(pickerSquareH))
					k.h = max(0, min(1, float64(e.Position.Y)/h))
					k.setField()
				}
			default:
				k.onHues = false
			}
		}
	}
	if !add {
		return
	}
	c, ok := parseHex(k.field.Text())
	if !ok {
		k.field.Invalid = true
		return
	}
	p.Value = c
	if i := indexRGB(p.Custom, c); i >= 0 {
		p.Custom = append(p.Custom[:i:i], p.Custom[i+1:]...)
	}
	p.Custom = append([]color.NRGBA{c}, p.Custom...)
	p.added = append(p.added, c)
	p.picking = false
	if p.host != nil {
		p.host.Close(&p.popup)
	}
}

// setField writes the picker's colour into its field.
func (k *colourPicker) setField() {
	k.field.SetText(strings.TrimPrefix(HexColor(fromHSV(k.h, k.s, k.v)), "#"))
	k.field.Invalid = false
}

// indexRGB is the place of the colour c in cs, by its red, green and blue, or -1.
func indexRGB(cs []color.NRGBA, c color.NRGBA) int {
	for i, x := range cs {
		if sameRGB(x, c) {
			return i
		}
	}
	return -1
}

// layoutPicker draws the picker in the card.
func (p *Palette) layoutPicker(gtx layout.Context, th *Theme) {
	k := &p.picker
	pad, row := gtx.Dp(pickerPad), gtx.Dp(pickerRow)
	c := fromHSV(k.h, k.s, k.v)

	sw := image.Rect(pad, pad, pad+row, pad+row)
	Fill(gtx, sw, gtx.Dp(pickerSwatchR), c)
	// The "#", then the field.
	hash := op.Record(gtx.Ops)
	hgtx := gtx
	hgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(30), row)}
	hd := th.Label(hgtx, "#", Roomy, th.Text)
	hashOp := hash.Stop()
	hx := sw.Max.X + gtx.Dp(8)
	at := op.Offset(image.Pt(hx, pad+(row-hd.Size.Y)/2)).Push(gtx.Ops)
	hashOp.Add(gtx.Ops)
	at.Pop()
	k.field.Size, k.field.Width = Inline, pickerFieldW
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(pickerFieldW), row)}
	at = op.Offset(image.Pt(hx+hd.Size.X+gtx.Dp(4), pad)).Push(gtx.Ops)
	k.field.Layout(fgtx, th, p.focusSet())
	at.Pop()
	if k.wantFocus {
		k.wantFocus = false
		k.field.Focus(gtx)
	}

	// Add, at the right of the row.
	aw, ah := gtx.Dp(pickerAddW), gtx.Dp(pickerAddH)
	add := image.Rect(gtx.Dp(pickerWidth)-pad-aw, pad+(row-ah)/2, gtx.Dp(pickerWidth)-pad, pad+(row-ah)/2+ah)
	fill := th.ToggleOnBg
	if k.add.Hovered() {
		fill = th.PrimaryHover
	}
	Fill(gtx, add, gtx.Dp(pickerAddR), fill)
	lm := op.Record(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: add.Size()}
	ld := th.Label(lgtx, addLabel, Roomy, th.ToggleOnText)
	label := lm.Stop()
	at = op.Offset(add.Min.Add(image.Pt((add.Dx()-ld.Size.X)/2, (add.Dy()-ld.Size.Y)/2))).Push(gtx.Ops)
	label.Add(gtx.Ops)
	at.Pop()
	k.add.Label = addLabel
	at = op.Offset(add.Min).Push(gtx.Ops)
	k.add.Layout(gtx, th, add.Size(), pickerAddR)
	at.Pop()

	// The square: the hue, white from the left and black from the bottom, with a ring on the colour.
	sq := image.Rect(pad, gtx.Dp(pickerSquareY), pad+gtx.Dp(pickerSquareW), gtx.Dp(pickerSquareY)+gtx.Dp(pickerSquareH))
	radius := gtx.Dp(pickerRadius)
	cl := kept.RRect(clip.UniformRRect(sq, radius)).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, fromHSV(k.h, 1, 1), clip.Rect(sq).Op())
	gradient(gtx, sq, color.NRGBA{255, 255, 255, 255}, color.NRGBA{255, 255, 255, 0}, false)
	gradient(gtx, sq, color.NRGBA{0, 0, 0, 0}, color.NRGBA{0, 0, 0, 255}, true)
	cl.Pop()
	at = op.Offset(sq.Min).Push(gtx.Ops)
	area := clip.Rect{Max: sq.Size()}.Push(gtx.Ops)
	if gtx.Enabled() {
		event.Op(gtx.Ops, &k.square)
	}
	pointer.CursorPointer.Add(gtx.Ops)
	area.Pop()
	at.Pop()
	ringR := gtx.Dp(pickerRing) / 2
	cx := sq.Min.X + int(math.Round(k.s*float64(sq.Dx())))
	cy := sq.Min.Y + int(math.Round((1-k.v)*float64(sq.Dy())))
	ringBox := image.Rect(cx-ringR, cy-ringR, cx+ringR, cy+ringR)
	rl := gtx.Dp(pickerRingLine)
	ring(gtx.Ops, ringBox, ringR, ringBox.Inset(rl), ringR-rl, color.NRGBA{255, 255, 255, 255})

	// The strip of hues, red to red from the top, with its marker.
	hs := image.Rect(gtx.Dp(pickerHuesX), sq.Min.Y, gtx.Dp(pickerHuesX)+gtx.Dp(pickerHuesW), sq.Max.Y)
	cl = kept.RRect(clip.UniformRRect(hs, radius)).Push(gtx.Ops)
	for i := range 6 {
		y0 := hs.Min.Y + i*hs.Dy()/6
		y1 := hs.Min.Y + (i+1)*hs.Dy()/6
		gradient(gtx, image.Rect(hs.Min.X, y0, hs.Max.X, y1), fromHSV(float64(i)/6, 1, 1), fromHSV(float64(i+1)/6, 1, 1), true)
	}
	cl.Pop()
	at = op.Offset(hs.Min).Push(gtx.Ops)
	area = clip.Rect{Max: hs.Size()}.Push(gtx.Ops)
	if gtx.Enabled() {
		event.Op(gtx.Ops, &k.hues)
	}
	pointer.CursorPointer.Add(gtx.Ops)
	area.Pop()
	at.Pop()
	mw, mh := gtx.Dp(pickerMarkW), gtx.Dp(pickerMarkH)
	my := hs.Min.Y + int(math.Round(k.h*float64(hs.Dy())))
	mark := image.Rect(hs.Min.X+(hs.Dx()-mw)/2, my-mh/2, hs.Min.X+(hs.Dx()-mw)/2+mw, my-mh/2+mh)
	ring(gtx.Ops, mark, radius, mark.Inset(rl), max(0, radius-rl), color.NRGBA{255, 255, 255, 255})
}

// gradient paints r from a to b, left to right, or top to bottom with down.
func gradient(gtx layout.Context, r image.Rectangle, a, b color.NRGBA, down bool) {
	stop2 := f32.Pt(float32(r.Max.X), float32(r.Min.Y))
	if down {
		stop2 = f32.Pt(float32(r.Min.X), float32(r.Max.Y))
	}
	cl := clip.Rect(r).Push(gtx.Ops)
	paint.LinearGradientOp{Stop1: f32.Pt(float32(r.Min.X), float32(r.Min.Y)), Color1: a, Stop2: stop2, Color2: b}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	cl.Pop()
}

// parseHex reads "#rrggbb" or "rrggbb", and nothing else.
func parseHex(s string) (color.NRGBA, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, true
}

// toHSV is c as hue, saturation and brightness, each 0 to 1.
func toHSV(c color.NRGBA) (h, s, v float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	v, d := hi, hi-lo
	if hi > 0 {
		s = d / hi
	}
	switch {
	case d == 0:
		h = 0
	case hi == r:
		h = math.Mod((g-b)/d, 6)
	case hi == g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h /= 6
	if h < 0 {
		h++
	}
	return h, s, v
}

// fromHSV is the colour of hue h, saturation s and brightness v, each 0 to 1; a hue of 1 is red again.
func fromHSV(h, s, v float64) color.NRGBA {
	h = math.Mod(h, 1) * 6
	i := math.Floor(h)
	f := h - i
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	var r, g, b float64
	switch int(i) {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	default:
		r, g, b = v, p, q
	}
	to := func(x float64) uint8 { return uint8(math.Round(x * 255)) }
	return color.NRGBA{R: to(r), G: to(g), B: to(b), A: 255}
}
