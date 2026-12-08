package kit

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// Lengths of the colour popup and of the button that opens it, in dp: TradingView's
// (tradingview-ui-measurements.md, 8.4 and 8.3).
const (
	paletteCols             = 10
	paletteRows             = len(paletteColors) / paletteCols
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
// Not built yet (decision 14): TradingView's popup has, under the grid, a line, a row of the user's own
// colours with a "+" that opens a colour field, and an opacity slider; and for a line, its thickness and
// its style. They come with stage 2's drawing styles, and the card is as high as the grid until then.
type Palette struct {
	Value color.NRGBA // the current colour, which is ringed; its alpha isn't looked at

	popup    Popup
	host     *Host
	swatches [len(paletteColors)]Area
	picks    []color.NRGBA // not yet returned by Picked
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
	p.popup.Place, p.popup.Gap = Below, 0 // right under its button, as TradingView's
	if p.host != h || !h.IsOpen(&p.popup) {
		p.picks = p.picks[:0]
		p.swatches = [len(paletteColors)]Area{}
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

// update reads the clicks on the swatches.
func (p *Palette) update(gtx layout.Context) {
	if !p.IsOpen(p.host) {
		return
	}
	for i := range p.swatches {
		for p.swatches[i].Clicked(gtx) {
			p.Value = paletteColors[i]
			p.picks = append(p.picks, p.Value)
		}
	}
}

// HexColor is c as "#rrggbb", the form the state has an indicator's colours in.
func HexColor(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// paletteSize is the card's size.
func paletteSize(gtx layout.Context) image.Point {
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
	size := paletteSize(gtx)
	MenuCard(gtx, th, image.Rectangle{Max: size})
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

func swatch(gtx layout.Context, th *Theme, b *Button, c color.NRGBA, width unit.Dp) layout.Dimensions {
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
		Fill(gtx, image.Rect(x, y, x+gtx.Dp(swatchLine), y+w), 0, c)
	}
	b.ring(gtx, th, radius)
	area.Pop()
	return layout.Dimensions{Size: size}
}
