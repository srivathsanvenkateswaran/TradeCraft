package shell

import (
	"image"
	"strconv"
	"strings"
	"unicode"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// The change-interval box's lengths in dp, measured on tradingview.com (measurements file, section 4.1).
const (
	boxWidth, boxHeight = 273, 193
	boxPad              = 40 // around the title, the field and the hint
	boxRadius           = 20
	boxTitleLine        = 28 // the title's line: 20 sp bold
	boxTitleSize        = 20
	boxInfo             = 18 // the info icon after the title, 8 from it
	boxInfoGap          = 8
	boxFieldGap         = 16 // between the title and the field
	boxHintGap          = 3  // between the field and the hint
	boxHintLine         = 18 // the hint's line: 12 sp
)

// intervalField is the field's name for screen readers.
const intervalField = "Interval"

// notApplicable is what the hint says for a text that isn't an interval, in the Down colour.
const notApplicable = "Not applicable"

// intervalInfo is the info icon's tooltip, in our words. tradingview.com's says the same in a longer sentence.
const intervalInfo = "A number is minutes: 5 is five minutes. A number and a letter is another unit: " +
	"S seconds, H hours, D days, W weeks, M months, as in 15S, 2H or D."

// intervalBox is the change-interval box: a card in the middle of the window that a digit or "," typed on
// the window opens, with a field for the interval and under it the interval in words. Enter shows the chart
// on it and closes the box; Enter on what isn't an interval only closes it. Esc and a press outside close it
// without a change, and the press reaches what it was on, as on tradingview.com, which draws no scrim.
type intervalBox struct {
	popup kit.Popup
	field kit.TextField
	// info is what the info icon's tooltip hangs from. It is Disabled, so that it takes neither the focus nor
	// a press, as the icon on tradingview.com, and the field keeps the keyboard; over is the hover handler's
	// tag, which shows the tooltip.
	info kit.Area
	over bool
	tab  bool // the tag of the handler that keeps Tab in the field
	// typed is what was typed on the window since the box opened, before its field was laid out: the digit
	// that opened it and the keys of the same frame. start is the text it opens with selected, the interval
	// on screen, when "," opened it.
	typed, start string
	fresh        bool // opened and not laid out yet
}

// typedInterval is the shell's handler for the digits and "," typed on the window (keys.go). The first one
// opens the box; those of the same frame, letters too, go into it after the first. They all come before the
// box is laid out: the shell reads no keys while a popup is open, and the field has them from then on.
func (s *Shell) typedInterval(k string) {
	b := &s.box
	if !s.host.IsOpen(&b.popup) {
		b.field.Size, b.field.Centered, b.field.Caps = kit.Tall, true, true
		b.popup = kit.Popup{Place: kit.Centered, Content: s.layoutIntervalBox}
		b.typed, b.start, b.fresh, b.over = "", "", true, false
		if k == "," {
			b.start = boxText(s.shown.TF)
		}
		s.host.Open(&b.popup)
	}
	if k != "," {
		b.typed += k
	}
}

// layoutIntervalBox is the box's popup content.
func (s *Shell) layoutIntervalBox(gtx layout.Context) layout.Dimensions {
	b, th := &s.box, s.th
	if b.fresh {
		// A field that opens with text for more to come gets the focus first. The interval on screen is
		// selected, so that the first key replaces it.
		b.fresh = false
		if b.typed == "" {
			b.field.SetText(b.start)
			b.field.Focus(gtx)
		} else {
			b.field.Focus(gtx)
			b.field.SetText(strings.ToUpper(b.typed))
		}
	}
	if b.field.Escaped(gtx) {
		s.host.Close(&b.popup)
		return layout.Dimensions{}
	}
	if text, ok := b.field.Submitted(gtx); ok {
		s.host.Close(&b.popup)
		if tf, ok := boxInterval(text); ok {
			s.setTf(chosenTf(tf))
		}
		return layout.Dimensions{}
	}
	tf, valid := boxInterval(b.field.Text())
	b.field.Invalid = !valid
	// Tab and Shift+Tab stay in the field: the box has nothing else that takes the focus, and the window
	// under it, which isn't disabled, isn't the box's.
	for {
		if _, ok := gtx.Event(key.Filter{Name: key.NameTab, Optional: key.ModShift}); !ok {
			break
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &b.over, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			b.over = e.Kind == pointer.Enter
		}
	}

	dp := gtx.Dp
	size := image.Pt(min(dp(boxWidth), gtx.Constraints.Max.X), min(dp(boxHeight), gtx.Constraints.Max.Y))
	card := image.Rectangle{Max: size}
	radius := dp(boxRadius)
	kit.Shadow(gtx, th, card, radius, th.Bg) // the box leaves the window undimmed
	kit.Fill(gtx, card, radius, th.MenuBg)
	if th.Name == theme.Dark.Name {
		kit.Border(gtx, card, radius, th.Border)
	}
	pad := dp(boxPad)
	inner := max(0, size.X-2*pad)

	// The title and the info icon, in the middle together.
	title := s.centredText(gtx, "Change interval", boxTitleSize, font.Bold, 1<<20, dp(boxTitleLine))
	icon := dp(boxInfo)
	x := pad + (inner-(title.size.X+dp(boxInfoGap)+icon))/2
	title.add(gtx.Ops, image.Pt(x, pad))
	at := op.Offset(image.Pt(x+title.size.X+dp(boxInfoGap), pad+(dp(boxTitleLine)-icon)/2)).Push(gtx.Ops)
	icons.Help.Draw(gtx, boxInfo, th.Muted)
	b.info.Label, b.info.Disabled = "About intervals", true
	b.info.Layout(gtx, th, image.Pt(icon, icon), boxInfo/2)
	area := clip.Rect{Max: image.Pt(icon, icon)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &b.over)
	area.Pop()
	if b.over && gtx.Enabled() {
		th.Host.Hover(gtx, &b.info.Button, kit.Tip{Desc: intervalInfo, Side: kit.Above})
	}
	at.Pop()

	y := pad + dp(boxTitleLine) + dp(boxFieldGap)
	at = op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Min: image.Pt(inner, 0), Max: image.Pt(inner, size.Y)}
	// The field's name for screen readers is on its whole rectangle.
	m := op.Record(gtx.Ops)
	field := b.field.Layout(fgtx, th, &s.focus).Size
	drawn := m.Stop()
	area = clip.Rect{Max: field}.Push(gtx.Ops)
	semantic.DescriptionOp(intervalField).Add(gtx.Ops)
	drawn.Add(gtx.Ops)
	area.Pop()
	y += field.Y + dp(boxHintGap)
	at.Pop()

	hint, col := tfName(tf), th.Muted
	if !valid {
		hint, col = notApplicable, th.Down
	}
	m = op.Record(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(inner, dp(boxHintLine))}
	d := th.Label(lgtx, hint, kit.Small, col)
	label := m.Stop()
	at = op.Offset(image.Pt(pad+(inner-d.Size.X)/2, y+(dp(boxHintLine)-d.Size.Y)/2)).Push(gtx.Ops)
	label.Add(gtx.Ops)
	at.Pop()
	return layout.Dimensions{Size: size}
}

// boxInterval is the interval that the box's text is, in the state's form, and whether it is one. The box
// takes what tradingview.com's takes, with its limits (normalizeTf), except ticks and ranges (T and R),
// which TradeCraft doesn't have. Its letters are capitals, so M is months. A space anywhere makes it
// nothing, as there.
func boxInterval(text string) (string, bool) {
	if strings.ContainsFunc(text, unicode.IsSpace) {
		return "", false
	}
	tf, err := normalizeTf(strings.ToUpper(text))
	return tf, err == nil
}

// chosenTf is the interval that the box shows the chart on for tf, one of boxInterval's: tradingview.com's
// box says "24 hours" for 1440 and shows the chart on 1D, and on 1 minute for 60S.
func chosenTf(tf string) string {
	t, err := series.ParseTf(tf)
	switch {
	case err != nil:
	case t.Unit == "h" && t.N == 24:
		return "1D"
	case t.Unit == "s" && t.N%60 == 0:
		return strconv.FormatInt(t.N/60, 10) + "m"
	}
	return tf
}

// boxText is tf as the box writes it when "," opens it with the interval on screen: minutes and hours as a
// number of minutes, as tradingview.com writes them ("5", "240"), the others with their capital letter
// ("30S", "1D").
func boxText(tf string) string {
	t, err := series.ParseTf(tf)
	if err != nil {
		return ""
	}
	switch t.Unit {
	case "m":
		return strconv.FormatInt(t.N, 10)
	case "h":
		return strconv.FormatInt(t.N*60, 10)
	}
	return strconv.FormatInt(t.N, 10) + strings.ToUpper(t.Unit)
}
