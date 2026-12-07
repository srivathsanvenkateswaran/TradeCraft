package kit

import (
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/theme"
)

// MenuItem is a row of a menu. One with nothing set is a line between the rows.
type MenuItem struct {
	Label    string
	Icon     *icons.Icon
	Keys     Shortcut // printed at the right
	Checked  bool     // a tick at the left (an on/off entry)
	Picked   bool     // the chosen one of a pick-one menu: the dark row
	Disabled bool
	Header   string // when set, the item is a section's header and nothing else
	Tip      Tip    // shown to the right of the menu while the pointer is on the row
}

// separator is whether the item is a line.
func (it *MenuItem) separator() bool { return it.Label == "" && it.Icon == nil && it.Header == "" }

// Menu is a list of rows to choose from, above the window. The caller keeps it and sets Items before it
// opens it, and may change them while it is open.
//
// With icons its rows are those of TradingView's chart-type menu: 40 dp high with the text in 14 sp.
// Without, they are 32 dp high with the text in 13 sp.
//
// While it is open, Down and Up move a highlight over the rows that can be chosen, and Tab and Shift+Tab
// do the same: the focus stays in the menu. Home and End go to the first and the last. Enter picks the
// highlighted row. Esc and a press beside the menu close it.
type Menu struct {
	Items  []MenuItem
	Flyout bool    // a toolbar's flyout: rows with icons, to the right of what it hangs from
	MinW   unit.Dp // it is at least as wide
	Ticks  bool    // room for a tick at the left of every row, also while none is Checked

	popup   Popup
	host    *Host
	rows    []menuRow // as many as Items
	hot     int       // the highlighted row, or -1
	picked  int       // not yet returned by Picked
	hasPick bool
	scroll  int  // how far the rows are moved up, in px
	most    int  // how far they can be
	reveal  int  // the row that the next Layout scrolls to, or -1
	over    bool // the pointer is over the menu
	keyedAt uint // the host's frame after the one in which a key moved the highlight, plus 1
	area    bool // the tag of the handler that knows whether the pointer is over the menu
	wheel   scroller
	opened  bool // open has run and the menu wasn't drawn since
}

// menuRow is what the menu keeps for an item.
type menuRow struct {
	hovered, pressed bool
	y, height        int // in the list, in px
	size             image.Point

	keysFor  Shortcut // what keys is the label of, on goos
	goos     string
	keys     string
	header   string // headerOf in capitals
	headerOf string
}

func (r *menuRow) anchor() (event.Tag, image.Point) { return r, r.size }

// Lengths of a menu, in dp. They were measured on TradingView's chart-type and interval menus
// (tradingview-ui-measurements.md, 4.2 and 5); (P) marks what is proposed.
const (
	menuRadius    unit.Dp = 6  // (P) of the card
	menuInset     unit.Dp = 6  // from the card's edge to the rows
	menuRowRadius unit.Dp = 6  //
	menuGap       unit.Dp = 4  // (P) between a menu and what it hangs from
	menuRowHeight unit.Dp = 32 // a row without icons, with 14 dp from the card's edge to the text
	menuIconRow   unit.Dp = 40
	menuIcon      unit.Dp = 28
	menuIconPad   unit.Dp = 4     // left of the icon
	menuIconGap   unit.Dp = 8     // (P) between the icon and the label
	menuTextPad   unit.Dp = 8     // left of the label in a row without icons and of a header, and right of every row
	menuTick      unit.Dp = 18    // (P)
	menuTickGap   unit.Dp = 6     // (P)
	menuKeysGap   unit.Dp = 24    // (P) between the label and the keys at least
	menuHeader    unit.Dp = 24    // a section's header
	menuLine      unit.Dp = 13    // a line with 6 dp above and below it, as wide as the rows
	menuThumb     unit.Dp = 4     // (P) the mark that shows how far a long menu is scrolled
	menuSpacing           = 0.036 // em between a header's letters: 0.4 px at 11
)

// menuKeysStyle is the text of a row's shortcut: 12 sp, smaller than the label's 14.
const menuKeysStyle = Small

// Open opens the menu at from: below it, or to its right if it is a flyout. A menu that is open already
// moves there.
func (m *Menu) Open(h *Host, from Anchor) {
	m.popup.From, m.popup.Anchor = from, image.Rectangle{}
	m.open(h)
}

// OpenAt opens the menu at a place of the window, in px, such as that of a right click.
func (m *Menu) OpenAt(h *Host, at image.Rectangle) {
	m.popup.From, m.popup.Anchor = nil, at
	m.open(h)
}

func (m *Menu) open(h *Host) {
	if m.popup.Content == nil {
		m.popup.Content = m.layout
	}
	m.popup.Place, m.popup.Gap = Below, menuGap
	if m.Flyout {
		m.popup.Place = RightOf
	}
	if m.host != h || !h.IsOpen(&m.popup) {
		m.hot, m.scroll, m.most, m.reveal, m.hasPick, m.over, m.opened = -1, 0, 0, -1, false, false, true
		for i := range m.Items {
			if m.Items[i].Picked {
				m.reveal = i
				break
			}
		}
		m.sync()
		for i := range m.rows {
			m.rows[i].hovered, m.rows[i].pressed = false, false
		}
	}
	m.host = h
	h.Open(&m.popup)
}

// Close closes the menu without a pick.
func (m *Menu) Close(h *Host) { h.Close(&m.popup) }

// IsOpen is whether the menu is open.
func (m *Menu) IsOpen(h *Host) bool { return h != nil && h.IsOpen(&m.popup) }

// Picked is the index of the item that was chosen, once. The menu has closed by then, so a dialog that is
// opened for the pick stays open.
func (m *Menu) Picked(gtx layout.Context) (int, bool) {
	m.update(gtx)
	if !m.hasPick {
		return 0, false
	}
	m.hasPick = false
	return m.picked, true
}

// sync gives every item its row. The rows are the tags of their handlers, so they stay where they are
// unless the number of items changes.
func (m *Menu) sync() {
	if len(m.rows) != len(m.Items) {
		m.rows = make([]menuRow, len(m.Items))
		m.hot = -1
	}
}

// choosable is whether item i is a row that can be picked.
func (m *Menu) choosable(i int) bool {
	it := &m.Items[i]
	return !it.Disabled && it.Header == "" && !it.separator()
}

// move takes the highlight by rows that can be chosen, from the first or the last if there is none.
func (m *Menu) move(by int) {
	n := len(m.Items)
	at := m.hot
	if at < 0 && by < 0 {
		at = n
	}
	for range n {
		at = ((at+by)%n + n) % n
		if m.choosable(at) {
			m.hot, m.reveal, m.keyedAt = at, at, m.host.frame+2
			return
		}
	}
}

// pick closes the menu with item i as the choice.
func (m *Menu) pick(i int) {
	m.picked, m.hasPick = i, true
	m.host.Close(&m.popup)
}

// update reads the menu's events.
func (m *Menu) update(gtx layout.Context) {
	if m.host == nil || !m.host.IsOpen(&m.popup) {
		return
	}
	m.sync()
	for i := range m.rows {
		if !m.choosable(i) {
			continue
		}
		r := &m.rows[i]
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: r, Kinds: pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			switch e.Kind {
			case pointer.Enter:
				r.hovered = true
				// Not when the rows moved under a pointer that rests, after a key scrolled them: the
				// highlight stays where the key put it.
				if m.keyedAt != m.host.frame+1 {
					m.hot = i
				}
			case pointer.Leave, pointer.Cancel:
				r.hovered, r.pressed = false, r.pressed && e.Kind == pointer.Leave
				if m.hot == i {
					m.hot = -1
				}
			case pointer.Press:
				r.pressed = e.Source != pointer.Mouse || e.Buttons == pointer.ButtonPrimary
			case pointer.Release:
				if r.pressed && r.hovered {
					m.pick(i)
					return
				}
				r.pressed = false
			}
		}
	}
	if m.most > 0 {
		// The wheel goes as far as in a List, on every system.
		m.scroll = max(0, min(m.scroll+m.wheel.update(gtx, m.scroll, m.most-m.scroll), m.most))
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &m.area, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok {
				switch e.Kind {
				case pointer.Enter:
					m.over = true
				case pointer.Leave, pointer.Cancel:
					m.over = false
				}
			}
		}
	}
	for {
		p := &m.popup
		ev, ok := gtx.Event(
			key.Filter{Focus: p, Name: key.NameDownArrow}, key.Filter{Focus: p, Name: key.NameUpArrow},
			key.Filter{Focus: p, Name: key.NameHome}, key.Filter{Focus: p, Name: key.NameEnd},
			key.Filter{Focus: p, Name: key.NameReturn}, key.Filter{Focus: p, Name: key.NameEnter},
			key.Filter{Focus: p, Name: key.NameTab, Optional: key.ModShift},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || len(m.Items) == 0 {
			continue
		}
		m.host.HideTip()
		switch e.Name {
		case key.NameDownArrow:
			m.move(1)
		case key.NameUpArrow:
			m.move(-1)
		case key.NameTab:
			if e.Modifiers.Contain(key.ModShift) {
				m.move(-1)
			} else {
				m.move(1)
			}
		case key.NameHome:
			m.hot = -1
			m.move(1)
		case key.NameEnd:
			m.hot = -1
			m.move(-1)
		case key.NameReturn, key.NameEnter:
			if m.hot >= 0 && m.hot < len(m.Items) && m.choosable(m.hot) {
				m.pick(m.hot)
				return
			}
		}
	}
}

// layout is the popup's content.
func (m *Menu) layout(gtx layout.Context) layout.Dimensions {
	if m.opened {
		m.opened = false
		// A menu that the keyboard opened has its picked row highlighted, as a select's list has: Down
		// and Up go on from there. The host has just noted that its button had the focus.
		if m.popup.back != nil && m.hot < 0 {
			for i := range m.Items {
				if m.Items[i].Picked && m.choosable(i) {
					m.hot = i
					break
				}
			}
		}
	}
	m.update(gtx)
	if !m.host.IsOpen(&m.popup) { // picked just now
		return layout.Dimensions{}
	}
	return m.card(gtx, m.host.th, m.host.goos(), m.host)
}

// hasIcons is whether the rows are the high ones.
func (m *Menu) hasIcons() bool {
	if m.Flyout {
		return true
	}
	for i := range m.Items {
		if m.Items[i].Icon != nil {
			return true
		}
	}
	return false
}

// card draws the menu at the origin, at most as high as gtx.Constraints.Max.Y: what doesn't fit is
// scrolled to. h is the host that shows the rows' tooltips, or nil for a menu that is only drawn.
func (m *Menu) card(gtx layout.Context, th *Theme, goos string, h *Host) layout.Dimensions {
	m.sync()
	withIcons := m.hasIcons()
	ticks := m.Ticks
	for i := range m.Items {
		ticks = ticks || m.Items[i].Checked
	}
	// The labels are 14 sp and the keys 12 sp, as TradingView's are in both kinds of menu.
	style, rowHeight := Roomy, gtx.Dp(menuRowHeight)
	if withIcons {
		rowHeight = gtx.Dp(menuIconRow)
	}
	inset, right := gtx.Dp(menuInset), gtx.Dp(menuTextPad)
	// Where a row's parts begin, from the row's left edge.
	tickX, iconX, labelX := 0, 0, gtx.Dp(menuTextPad)
	if withIcons {
		labelX = gtx.Dp(menuIconPad)
	}
	if ticks {
		tickX = labelX
		labelX += gtx.Dp(menuTick) + gtx.Dp(menuTickGap)
	}
	if withIcons {
		iconX = labelX
		labelX += gtx.Dp(menuIcon) + gtx.Dp(menuIconGap)
	}

	// How wide and how high the rows are together.
	width, y := 0, 0
	for i := range m.Items {
		it, r := &m.Items[i], &m.rows[i]
		if r.keysFor != it.Keys || r.goos != goos {
			r.keysFor, r.goos, r.keys = it.Keys, goos, it.Keys.Label(goos)
		}
		r.y = y
		switch {
		case it.Header != "":
			if r.headerOf != it.Header {
				r.headerOf, r.header = it.Header, strings.ToUpper(it.Header)
			}
			r.height = gtx.Dp(menuHeader)
			if i > 0 {
				r.height += gtx.Dp(menuLine)
			}
			rec := op.Record(gtx.Ops) // only to measure it
			width = max(width, gtx.Dp(menuTextPad)+th.spaced(gtx, r.header, Tiny, menuSpacing, th.Muted).Size.X+right)
			rec.Stop()
		case it.separator():
			r.height = gtx.Dp(menuLine)
		default:
			r.height = rowHeight
			w := labelX + th.Measure(gtx, it.Label, style).X + right
			if r.keys != "" {
				w += gtx.Dp(menuKeysGap) + th.Measure(gtx, r.keys, menuKeysStyle).X
			}
			width = max(width, w)
		}
		y += r.height
	}
	size := image.Pt(max(width+2*inset, gtx.Dp(m.MinW), gtx.Constraints.Min.X), y+2*inset)
	size.X = min(size.X, gtx.Constraints.Max.X)
	size.Y = min(size.Y, gtx.Constraints.Max.Y)
	view := size.Y - 2*inset // what of the rows shows
	m.most = max(0, y-view)
	if m.reveal >= 0 && m.reveal < len(m.rows) {
		r := &m.rows[m.reveal]
		m.scroll = max(min(m.scroll, r.y), r.y+r.height-view)
	}
	m.reveal = -1
	m.scroll = max(0, min(m.scroll, m.most))

	card := image.Rectangle{Max: size}
	radius := gtx.Dp(menuRadius)
	Shadow(gtx, th, card, radius)
	Fill(gtx, card, radius, th.MenuBg)
	line := max(1, gtx.Dp(1))
	if th.MenuEdge != th.MenuBg { // the light theme's card has no line
		Border(gtx, card, radius, th.MenuEdge)
	}

	area := clip.Rect(card.Inset(line)).Push(gtx.Ops)
	if h != nil && m.most > 0 && gtx.Enabled() {
		event.Op(gtx.Ops, &m.area)
		m.wheel.add(gtx.Ops)
	}
	rowWidth := size.X - 2*inset
	for i := range m.Items {
		it, r := &m.Items[i], &m.rows[i]
		top := inset + r.y - m.scroll
		if top+r.height <= 0 || top >= size.Y {
			r.size = image.Point{}
			continue
		}
		at := op.Offset(image.Pt(inset, top)).Push(gtx.Ops)
		switch {
		case it.Header != "":
			m.header(gtx, th, r, i > 0, rowWidth)
		case it.separator():
			m.rule(gtx, th, (r.height-line)/2, rowWidth)
		default:
			r.size = image.Pt(rowWidth, r.height)
			m.row(gtx, th, i, style, tickX, iconX, labelX, ticks, withIcons)
			if h != nil && r.hovered && !it.Tip.IsZero() {
				h.hover(gtx, r, &m.popup, it.Tip)
			}
		}
		at.Pop()
	}
	if m.most > 0 && m.over {
		w := gtx.Dp(menuThumb)
		length := max(view*view/y, min(view, gtx.Dp(20)))
		top := inset + int(int64(view-length)*int64(m.scroll)/int64(m.most))
		Fill(gtx, image.Rect(size.X-line-w, top, size.X-line, top+length), w/2, th.Scroll)
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}

// rule draws a line as wide as the rows, y below the origin. TradingView's doesn't reach the card's edges.
func (m *Menu) rule(gtx layout.Context, th *Theme, y, rowWidth int) {
	Fill(gtx, image.Rect(0, y, rowWidth, y+max(1, gtx.Dp(1))), 0, th.Border)
}

// header draws a section's header: a line above it, unless it is the first item, and its name in capitals.
func (m *Menu) header(gtx layout.Context, th *Theme, r *menuRow, lined bool, rowWidth int) {
	y := 0
	if lined {
		y = gtx.Dp(menuLine)
		m.rule(gtx, th, (y-max(1, gtx.Dp(1)))/2, rowWidth)
	}
	pad := gtx.Dp(menuTextPad)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, rowWidth-2*pad), 1<<20)}
	height := th.Measure(gtx, "", Tiny).Y
	defer op.Offset(image.Pt(pad, y+(r.height-y-height)/2)).Push(gtx.Ops).Pop()
	th.spaced(lgtx, r.header, Tiny, menuSpacing, th.Muted)
}

// row draws item i, which can be chosen or is disabled, at the origin.
func (m *Menu) row(gtx layout.Context, th *Theme, i int, style TextStyle, tickX, iconX, labelX int, ticks, withIcons bool) {
	it, r := &m.Items[i], &m.rows[i]
	rect := image.Rectangle{Max: r.size}
	fill, content, keys := th.MenuBg, th.Text, th.Muted
	switch {
	case it.Picked:
		fill, content = th.ToggleOnBg, th.ToggleOnText
		keys = mixed(content, fill, tipSoft)
	case it.Disabled:
		content = theme.ForLinearBlend(theme.RGBA(content.R, content.G, content.B, disabledAlpha), fill)
		keys = theme.ForLinearBlend(theme.RGBA(keys.R, keys.G, keys.B, disabledAlpha), fill)
	case m.hot == i:
		fill = th.Hover
	}
	area := clip.Rect(rect).Push(gtx.Ops)
	defer area.Pop()
	semantic.Button.Add(gtx.Ops)
	semantic.DescriptionOp(it.Label).Add(gtx.Ops)
	semantic.EnabledOp(!it.Disabled).Add(gtx.Ops)
	semantic.SelectedOp(it.Picked || it.Checked).Add(gtx.Ops)
	if !it.Disabled && gtx.Enabled() {
		event.Op(gtx.Ops, r)
		pointer.CursorPointer.Add(gtx.Ops)
	}
	if fill != th.MenuBg {
		Fill(gtx, rect, gtx.Dp(menuRowRadius), fill)
	}
	if ticks && it.Checked {
		px := gtx.Dp(menuTick)
		at := op.Offset(image.Pt(tickX, (r.size.Y-px)/2)).Push(gtx.Ops)
		icons.Check.Draw(gtx, menuTick, content)
		at.Pop()
	}
	if withIcons && it.Icon != nil {
		px := gtx.Dp(menuIcon)
		at := op.Offset(image.Pt(iconX, (r.size.Y-px)/2)).Push(gtx.Ops)
		it.Icon.Draw(gtx, menuIcon, content)
		at.Pop()
	}
	right := r.size.X - gtx.Dp(menuTextPad)
	lgtx := gtx
	if r.keys != "" {
		w := th.Measure(gtx, r.keys, menuKeysStyle)
		right -= w.X
		at := op.Offset(image.Pt(right, (r.size.Y-w.Y)/2)).Push(gtx.Ops)
		lgtx.Constraints = layout.Constraints{Max: image.Pt(w.X, 1<<20)}
		th.Label(lgtx, r.keys, menuKeysStyle, keys)
		at.Pop()
		right -= gtx.Dp(menuKeysGap)
	}
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, right-labelX), 1<<20)}
	height := th.Measure(gtx, "", style).Y
	at := op.Offset(image.Pt(labelX, (r.size.Y-height)/2)).Push(gtx.Ops)
	th.Label(lgtx, it.Label, style, content)
	at.Pop()
}
