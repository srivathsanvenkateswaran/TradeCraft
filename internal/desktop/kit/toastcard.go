package kit

import (
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"strconv"
	"unicode"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
)

// An event's toast in tradingview.com's frame (measurements 50.9): a card of 400 by 109 at the bottom left of
// the chart, with a tinted strip and an icon at its left, a title with the symbol as a chip, a line of text, a
// link and the time. The toasts of a group lie on each other, the newest in front and three more showing
// under it; a button over them counts them and spreads them into a column, and another closes them all.

// ToastCard is what such a toast shows. A toast has it in ToastOptions.Card, and then the options' Title,
// Text and Note are the card's title, its text and its time.
type ToastCard struct {
	Icon *icons.Icon
	// Tint is the icon's colour; the strip is the card with a tenth of it over it.
	Tint color.NRGBA
	Chip string // the symbol after the title, with its mark; "" for none
	// Tag is a short coloured word before the text ("Buy 1"), in TagColor.
	Tag      string
	TagColor color.NRGBA
	// Link is the text of a link under the text ("Edit alert"): a press on it is reported by ToastAction with
	// the toast's ID, and the toast stays.
	Link string
}

// The card's sizes, in dp at 1× (measurements 50.9).
const (
	cardW        unit.Dp = 400
	cardH        unit.Dp = 109
	cardShortH   unit.Dp = 83 // without the link's row (P): an order's
	cardRadius   unit.Dp = 12
	cardLeft     unit.Dp = 8  // from the chart's left edge
	cardBottom   unit.Dp = 12 // from the window's bottom, for a toast alone and for a column
	cardStackPad unit.Dp = 28 // from the window's bottom to the front toast of a pile
	cardGap      unit.Dp = 8  // between two of a column
	cardStrip    unit.Dp = 46 // the strip, 4 inside the card
	cardStripIn  unit.Dp = 4
	cardStripR   unit.Dp = 8
	cardIcon     unit.Dp = 28
	cardTextX    unit.Dp = 62 // the title, the text and the link start here
	cardTitleY   unit.Dp = 17
	cardChipY    unit.Dp = 18
	cardChipH    unit.Dp = 22
	cardTextY    unit.Dp = 49
	cardLinkY    unit.Dp = 75
	cardRight    unit.Dp = 12 // from the time's and the ×'s right ends to the card's edge
	cardCloseY   unit.Dp = 18
	cardCloseBox unit.Dp = 12
	cardCtlH     unit.Dp = 28 // the buttons over a pile
	cardCtlUp    unit.Dp = 24 // their top, above the front toast's
	cardMark     unit.Dp = 18 // a symbol's mark
)

// cardPeek is the toasts under the front one of a pile, as measured: how wide each is drawn, and how far its
// bottom edge is under the front one's.
var cardPeek = [3][2]float32{{384, 7.6}, {369.2, 14.8}, {355.6, 21.3}}

// cardLink is the link's colour in the dark theme; the light one has the accent (P).
var cardLink = color.NRGBA{R: 0x5b, G: 0x9c, B: 0xf6, A: 0xff}

// toastGroup is what the host keeps of a group of card toasts.
type toastGroup struct {
	open     bool // spread into a column
	more     Area
	closeAll Area
}

// SetToastLeft says where the chart starts across the window, in device pixels: the card toasts are 8 dp
// right of it. The shell says it in each frame, before the host is laid out.
func (h *Host) SetToastLeft(x int) { h.toastLeft = x }

// ToastCards is how many card toasts of group the host shows or keeps in its pile.
func (h *Host) ToastCards(group string) int {
	n := 0
	for _, t := range h.toasts {
		if t.o.Card != nil && t.o.Group == group && !t.closed {
			n++
		}
	}
	return n
}

// ToastCardRect is where the card toast with the id was drawn in the last frame, in device pixels of the
// window; empty when it wasn't.
func (h *Host) ToastCardRect(id string) image.Rectangle {
	for _, t := range h.toasts {
		if t.o.Card != nil && t.o.ID == id {
			return t.rect
		}
	}
	return image.Rectangle{}
}

// mix is b over a at alpha t, 0 to 1.
func mix(a, b color.NRGBA, t float64) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.NRGBA{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: 0xff}
}

// markColours are the discs of the symbols' marks (our own choice of TradingView's palette colours).
var markColours = []color.NRGBA{
	{0xf7, 0x93, 0x1a, 0xff}, {0x29, 0x62, 0xff, 0xff}, {0x08, 0x99, 0x81, 0xff}, {0x9c, 0x27, 0xb0, 0xff},
	{0xf2, 0x36, 0x45, 0xff}, {0x00, 0x97, 0xa7, 0xff}, {0x67, 0x3a, 0xb7, 0xff}, {0x5d, 0x60, 0x6b, 0xff},
}

// SymbolMark draws a symbol's mark at the origin, size px across: a disc in a colour of the ticker's own with
// its first letter in white. TradeCraft has no logos of the instruments, and tradingview.com draws a letter
// too where it has none.
func SymbolMark(gtx layout.Context, th *Theme, ticker string, size int) {
	hh := fnv.New32a()
	hh.Write([]byte(ticker))
	col := markColours[int(hh.Sum32()%uint32(len(markColours)))]
	paint.FillShape(gtx.Ops, col, clip.Ellipse{Max: image.Pt(size, size)}.Op(gtx.Ops))
	r, _ := utf8.DecodeRuneInString(ticker)
	if r == utf8.RuneError {
		return
	}
	letter := string(unicode.ToUpper(r))
	sp := unit.Sp(float32(size) / gtx.Metric.PxPerSp * 11 / 18)
	w := th.LineWidth(gtx, letter, sp, font.Bold)
	at := op.Offset(image.Pt((size-w)/2, 0)).Push(gtx.Ops)
	th.Line(gtx, letter, sp, font.Bold, size, color.NRGBA{0xff, 0xff, 0xff, 0xff})
	at.Pop()
}

// cardColours are the card's fill, its line, the chip's fill and the link, by theme.
func (th *Theme) cardColours() (bg, line, chip, link color.NRGBA) {
	if th.Name == "light" {
		return th.Panel, th.Border, th.Hover, th.Accent // (P): the light theme's wasn't measured
	}
	return th.FlyoutBg, th.Hover, th.Hover, cardLink
}

// cardHeight is how high t's card is, in px.
func cardHeight(gtx layout.Context, t *toast) int {
	if t.o.Card.Link == "" && t.o.Note == "" {
		return gtx.Dp(cardShortH)
	}
	return gtx.Dp(cardH)
}

// toastCardAt draws t's card at the origin, w px wide, and returns its size. With live false it draws the
// card without its buttons, as one under the front of a pile is.
func (th *Theme) toastCardAt(gtx layout.Context, t *toast, w int, live bool) image.Point {
	dp := gtx.Dp
	c := t.o.Card
	size := image.Pt(w, cardHeight(gtx, t))
	r := image.Rectangle{Max: size}
	bg, line, chipBg, link := th.cardColours()
	radius := dp(cardRadius)
	Shadow(gtx, th, r, radius, th.Bg)
	Fill(gtx, r, radius, bg)
	Border(gtx, r, radius, line)
	// The strip, rounded at its left.
	in := dp(cardStripIn)
	strip := image.Rect(in, in, in+dp(cardStrip), size.Y-in)
	sr := dp(cardStripR)
	paint.FillShape(gtx.Ops, mix(bg, c.Tint, 0.1), clip.RRect{Rect: strip, NW: sr, SW: sr}.Op(gtx.Ops))
	if c.Icon != nil {
		ic := dp(cardIcon)
		at := op.Offset(image.Pt(strip.Min.X+(strip.Dx()-ic)/2, (size.Y-ic)/2)).Push(gtx.Ops)
		c.Icon.Draw(gtx, cardIcon, c.Tint)
		at.Pop()
	}
	x0, right := dp(cardTextX), size.X-dp(cardRight)
	line18, line24 := dp(18), dp(24)
	put := func(x, y, width int, draw func(gtx layout.Context) layout.Dimensions) int {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(width, 0), size.Y)}
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		d := draw(lgtx)
		at.Pop()
		return d.Size.X
	}
	closeW := dp(cardCloseBox) + dp(8)
	// The title, and the symbol's chip 4 after it.
	tw := put(x0, dp(cardTitleY), right-closeW-x0, func(gtx layout.Context) layout.Dimensions {
		return th.Line(gtx, t.o.Title, 16, font.SemiBold, line24, th.Text)
	})
	if c.Chip != "" {
		cx, cy, ch := x0+tw+dp(4), dp(cardChipY), dp(cardChipH)
		mark := dp(cardMark)
		room := right - closeW - cx - (dp(3) + mark + dp(4) + dp(8))
		if room > dp(16) {
			m := op.Record(gtx.Ops)
			cw := put(cx+dp(3)+mark+dp(4), cy+dp(2), room, func(gtx layout.Context) layout.Dimensions {
				return th.Line(gtx, c.Chip, 14, font.Normal, line18, th.Text)
			})
			text := m.Stop()
			Fill(gtx, image.Rect(cx, cy, cx+dp(3)+mark+dp(4)+cw+dp(8), cy+ch), ch/2, chipBg)
			at := op.Offset(image.Pt(cx+dp(3), cy+dp(2))).Push(gtx.Ops)
			SymbolMark(gtx, th, c.Chip, mark)
			at.Pop()
			text.Add(gtx.Ops)
		}
	}
	// The text, after its tag when it has one.
	tx := x0
	if c.Tag != "" {
		tagW := th.LineWidth(gtx, c.Tag, 14, font.Medium)
		box := image.Rect(tx, dp(cardTextY)-dp(1), tx+tagW+dp(12), dp(cardTextY)+line18+dp(1))
		Fill(gtx, box, dp(4), mix(bg, c.TagColor, 0.2))
		put(tx+dp(6), dp(cardTextY), tagW, func(gtx layout.Context) layout.Dimensions {
			return th.Line(gtx, c.Tag, 14, font.Medium, line18, c.TagColor)
		})
		tx = box.Max.X + dp(6)
	}
	put(tx, dp(cardTextY), right-tx, func(gtx layout.Context) layout.Dimensions {
		return th.Line(gtx, t.text, 14, font.Normal, line18, th.Text)
	})
	// The time at the right of the link's row.
	noteW := 0
	if t.o.Note != "" {
		noteW = th.LineWidth(gtx, t.o.Note, 14, font.Medium)
		put(right-noteW, dp(cardLinkY), noteW, func(gtx layout.Context) layout.Dimensions {
			return th.Line(gtx, t.o.Note, 14, font.Medium, line18, th.Muted)
		})
	}
	if !live {
		return size
	}
	t.card.Layout(gtx, th, size, cardRadius)
	if c.Link != "" {
		lw := min(th.LineWidth(gtx, c.Link, 14, font.Normal), right-noteW-dp(8)-x0)
		// The link's box under the pointer: 8 and 4 around the text, as tradingview.com's text button.
		if t.linkArea.Hovered() {
			Fill(gtx, image.Rect(x0-dp(8), dp(cardLinkY)-dp(4), x0+lw+dp(8), dp(cardLinkY)+line18+dp(4)), dp(4), mix(bg, link, 0.12))
		}
		put(x0, dp(cardLinkY), lw, func(gtx layout.Context) layout.Dimensions {
			return th.Line(gtx, c.Link, 14, font.Normal, line18, link)
		})
		at := op.Offset(image.Pt(x0-dp(8), dp(cardLinkY)-dp(4))).Push(gtx.Ops)
		t.linkArea.Label = c.Link
		t.linkArea.Layout(gtx, th, image.Pt(lw+dp(16), line18+dp(8)), 4)
		at.Pop()
	}
	if t.o.Close {
		// The ×: 12 in a box of 20 that shows under the pointer.
		box := dp(cardCloseBox)
		cx, cy := right-box, dp(cardCloseY)
		hit := image.Rect(cx-dp(4), cy-dp(4), cx+box+dp(4), cy+box+dp(4))
		if t.closeArea.Hovered() {
			Fill(gtx, hit, dp(6), chipBg)
		}
		lw := float32(max(1, dp(1)))
		var p clip.Path
		p.Begin(gtx.Ops)
		in := float32(dp(1)) + lw/2 // the strokes are 10 across in the box of 12
		a, b := float32(cx)+in, float32(cx+box)-in
		c0, c1 := float32(cy)+in, float32(cy+box)-in
		p.MoveTo(f32.Pt(a, c0))
		p.LineTo(f32.Pt(b, c1))
		p.MoveTo(f32.Pt(b, c0))
		p.LineTo(f32.Pt(a, c1))
		paint.FillShape(gtx.Ops, th.Text, clip.Stroke{Path: p.End(), Width: lw}.Op())
		at := op.Offset(hit.Min).Push(gtx.Ops)
		t.closeArea.Label, t.closeArea.Tip = "Close", Tip{Name: "Close"}
		t.closeArea.Layout(gtx, th, hit.Size(), 6)
		at.Pop()
	}
	return size
}

// cardPill draws one of the round buttons over a pile at the origin: text with n in a white disc after it,
// or, without text, the ×. It returns its size.
func (th *Theme) cardPill(gtx layout.Context, a *Area, text string, n int) image.Point {
	dp := gtx.Dp
	h := dp(cardCtlH)
	w := h
	count := strconv.Itoa(n)
	tw := 0
	if text != "" {
		tw = th.LineWidth(gtx, text, 14, font.Normal)
		w = dp(12) + tw + dp(4) + dp(16) + dp(8)
	}
	r := image.Rect(0, 0, w, h)
	fill := th.Bg
	if a.Hovered() {
		fill = th.Hover
	}
	Fill(gtx, r, h/2, fill)
	Border(gtx, r, h/2, th.Border)
	if text == "" {
		ic := dp(18)
		at := op.Offset(image.Pt((w-ic)/2, (h-ic)/2)).Push(gtx.Ops)
		icons.Close.Draw(gtx, 18, th.Text)
		at.Pop()
	} else {
		at := op.Offset(image.Pt(dp(12), dp(5))).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(tw, h)}
		th.Line(lgtx, text, 14, font.Normal, dp(18), th.Text)
		at.Pop()
		disc := image.Rect(dp(12)+tw+dp(4), dp(6), dp(12)+tw+dp(4)+dp(16), dp(6)+dp(16))
		Fill(gtx, disc, dp(8), th.Strong)
		cw := th.LineWidth(gtx, count, 12, font.Normal)
		at = op.Offset(image.Pt(disc.Min.X+(disc.Dx()-cw)/2, disc.Min.Y)).Push(gtx.Ops)
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(cw, 1), dp(16))}
		th.Line(lgtx, count, 12, font.Normal, dp(16), th.Bg)
		at.Pop()
	}
	a.Layout(gtx, th, r.Size(), cardCtlH/2)
	return r.Size()
}

// layoutToastCards draws the card toasts, oldest first in cards, at the bottom left of the chart: each
// group's above the one before it.
func (h *Host) layoutToastCards(gtx layout.Context, th *Theme, cards []*toast) {
	if len(cards) == 0 {
		return
	}
	dp := gtx.Dp
	window := gtx.Constraints.Max
	left := h.toastLeft + dp(cardLeft)
	w := max(0, min(dp(cardW), window.X-left-dp(cardLeft)))
	var order []string
	by := map[string][]*toast{}
	for _, t := range cards {
		t.rect = image.Rectangle{}
		g := t.o.Group
		if _, ok := by[g]; !ok {
			order = append(order, g)
		}
		by[g] = append(by[g], t)
	}
	if h.toastGroups == nil {
		h.toastGroups = map[string]*toastGroup{}
	}
	for g := range h.toastGroups {
		if _, ok := by[g]; !ok {
			delete(h.toastGroups, g)
		}
	}
	defer1 := func(at image.Point, draw func(gtx layout.Context)) {
		m := op.Record(gtx.Ops)
		off := op.Offset(at).Push(gtx.Ops)
		draw(gtx)
		off.Pop()
		op.Defer(gtx.Ops, m.Stop())
	}
	bottom := window.Y - dp(cardBottom)
	for _, g := range order {
		ts := by[g]
		st := h.toastGroups[g]
		if st == nil {
			st = &toastGroup{}
			h.toastGroups[g] = st
		}
		for st.more.Clicked(gtx) {
			st.open = !st.open
		}
		for st.closeAll.Clicked(gtx) {
			for _, t := range ts {
				t.closed = true
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		if len(ts) == 1 {
			st.open = false
		}
		front := ts[len(ts)-1]
		ch := cardHeight(gtx, front)
		top := bottom - ch
		switch {
		case len(ts) == 1:
		case st.open:
		default:
			// A pile: the front toast 28 above the window's bottom, and up to three more under it, each
			// narrower and a little lower.
			top = window.Y - dp(cardStackPad) - ch
			for k := min(len(ts)-1, len(cardPeek)); k >= 1; k-- {
				t := ts[len(ts)-1-k]
				sc := cardPeek[k-1][0] / float32(cardW)
				pw := float32(w) * sc
				ph := float32(cardHeight(gtx, t)) * sc
				x := float32(left) + (float32(w)-pw)/2
				y := float32(top+ch) + cardPeek[k-1][1]*gtx.Metric.PxPerDp - ph
				m := op.Record(gtx.Ops)
				tr := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(sc, sc)).Offset(f32.Pt(x, y))).Push(gtx.Ops)
				th.toastCardAt(gtx.Disabled(), t, w, false)
				tr.Pop()
				op.Defer(gtx.Ops, m.Stop())
			}
		}
		if len(ts) > 1 && st.open {
			// A column, the newest lowest; what the window has no room for isn't drawn.
			y := bottom
			for i := len(ts) - 1; i >= 0; i-- {
				t := ts[i]
				high := cardHeight(gtx, t)
				if y-high < 0 {
					break
				}
				at := image.Pt(left, y-high)
				defer1(at, func(gtx layout.Context) { th.toastCardAt(gtx, t, w, true) })
				t.rect = image.Rectangle{Min: at, Max: at.Add(image.Pt(w, high))}
				top = at.Y
				y = at.Y - dp(cardGap)
			}
		} else {
			at := image.Pt(left, top)
			defer1(at, func(gtx layout.Context) { th.toastCardAt(gtx, front, w, true) })
			front.rect = image.Rectangle{Min: at, Max: at.Add(image.Pt(w, ch))}
		}
		if len(ts) > 1 {
			// The buttons over them: the × at the toasts' right end, the count 8 left of it.
			word := "Show more"
			if st.open {
				word = "Show less"
			}
			st.more.Label, st.closeAll.Label = word, "Close all"
			cy := max(dp(4), top-dp(cardCtlUp))
			cs := dp(cardCtlH)
			defer1(image.Pt(left+w-cs, cy), func(gtx layout.Context) { th.cardPill(gtx, &st.closeAll, "", 0) })
			pw := dp(12) + th.LineWidth(gtx, word, 14, font.Normal) + dp(4) + dp(16) + dp(8)
			defer1(image.Pt(left+w-cs-dp(cardGap)-pw, cy), func(gtx layout.Context) { th.cardPill(gtx, &st.more, word, len(ts)) })
			top = cy
		}
		bottom = top - dp(cardGap)
	}
}
