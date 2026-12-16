package kit

import (
	"image"
	"image/color"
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

// Trailing is the control a menu's row has at its right end.
type Trailing uint8

const (
	TrailingNone Trailing = iota
	// TrailingStar is a star in a box of 24 dp, as in TradingView's interval menu: it shows while the row
	// is under the pointer or highlighted, and always while the item is On, when it is filled. A click on
	// it is a toggle; a click on the rest of the row picks the row.
	TrailingStar
	// TrailingSwitch is a switch, as in TradingView's main menu. The row is its control: a click on it,
	// and Enter, are a toggle and not a pick.
	TrailingSwitch
)

// MenuItem is a row of a menu. One with nothing set is a line between the rows.
type MenuItem struct {
	Label    string
	Icon     *icons.Icon
	Keys     Shortcut // printed at the right
	Checked  bool     // a tick at the left (an on/off entry)
	Picked   bool     // the chosen one of a pick-one menu: the dark row
	Disabled bool
	// Detail is a second line under the label, 12 sp in the keys' colour, which makes the row 48 dp high: the
	// symbol and interval of a layout in the Manage layouts menu (measurements 35.2).
	Detail string
	Header string // when set, the item is a section's header and nothing else
	Tip    Tip    // shown to the right of the menu while the pointer is on the row
	// Trailing is a star or a switch at the row's right end, and On whether the star is filled or the
	// switch is on. The menu reports a toggle with Toggled and stays open; the caller changes On.
	Trailing Trailing
	On       bool
	// Sub is a submenu: the row has a chevron at its right, and the pointer resting on it, a click or Right
	// opens these rows beside the menu (measurements 30.9). SubPicked reports a pick in it. SubWidth is the
	// submenu's least width.
	Sub      []MenuItem
	SubWidth unit.Dp
	// Radio is that the tick is one of a pick-one group. It is drawn as the same check mark (30.9).
	Radio bool
	// Swatch, when its alpha isn't 0, is a disc of that colour at the row's right end, which names a colour
	// by showing it.
	Swatch color.NRGBA
	// Discs makes the item a row of discs to pick one of, and nothing else: tradingview.com's row of flag
	// colours in a watchlist row's menu (measurements 48.3), 42 dp high, each disc 16 dp in a box of 28, the
	// first box 6 dp left of where the labels start. DiscNames names them for screen readers. Disc is the
	// chosen one's index plus one, 0 for none: it has a ring (P: a visitor's menu has none chosen). A click on
	// a disc closes the menu and DiscPicked reports it; Picked doesn't. The keyboard reaches each disc: Down
	// and Up onto the row put the focus on the chosen disc (or the first), Right and Left go from disc to
	// disc, and Enter picks the one in focus, which has a focus ring round its box.
	Discs     []color.NRGBA
	DiscNames []string
	Disc      int
}

// separator is whether the item is a line.
func (it *MenuItem) separator() bool {
	return it.Label == "" && it.Icon == nil && it.Header == "" && len(it.Discs) == 0
}

// Menu is a list of rows to choose from, above the window. The caller keeps it and sets Items before it
// opens it, and may change them while it is open.
//
// With icons its rows are those of TradingView's chart-type menu, 40 dp high. Without, they are those of
// its interval menu, 32 dp high. The text is 14 sp in both.
//
// While it is open, Down and Up move a highlight over the rows that can be chosen. With none highlighted,
// the first of them goes to the picked row, as in TradingView's chart-type menu. Home and End go to the
// first and the last row. Tab and Shift+Tab go through the rows too, with a stop at each star on the way:
// the focus stays in the menu. Enter picks the highlighted row, or toggles its switch or the star that Tab
// went to. Esc and a press beside the menu close it.
type Menu struct {
	Items []MenuItem
	// Hover and Line are the fill of the row under the pointer and the colour of the lines, when they aren't
	// the theme's: the desktop's tab menu has #2e2e2e and #4a4a4a (measurements 35.5). Zero is the theme's.
	Hover, Line color.NRGBA
	// Flyout is a toolbar's flyout: rows with icons, to the right of what it hangs from with its first row
	// level with it (the card's top is menuInset above it), and a shortcut's keys printed with a space
	// between them on a Mac ("⌥ T"), as tradingview.com's drawing column has them (24.4).
	Flyout bool
	// Beside opens the menu where a flyout opens, with the rows of a menu without icons: the drawing column's
	// Hide and Remove menus (24.4).
	Beside bool
	// Context is TradingView's right-click menu (measurements 10 and 15.1): rows 32 dp high from edge to edge
	// of the card with square corners, a column of 28 dp for a tick or an icon 8 dp in, the label 40 dp in,
	// the keys in 12 sp with a space between them at the right, and a line of 1 dp with 6 above and below.
	Context bool
	// ToolCard is the drawing column's card: corners of FlyoutRadius and FlyoutBg (24.4, read again on
	// 2026-12-09). Other menus keep MenuRadius and MenuBg.
	ToolCard bool
	MinWidth unit.Dp // it is at least as wide
	Ticks    bool    // room for a tick at the left of every row, also while none is Checked
	Gap      unit.Dp // between the menu and what it hangs from; 0 is the default, 4 dp
	Flush    bool    // it keeps no margin to the window's edges (Popup.Flush)

	popup Popup
	host  *Host
	rows  []menuRow // as many as Items
	hot   int       // the highlighted row, or -1
	// onTrailing is whether the keyboard is on the highlighted row's star, where Tab took it.
	onTrailing bool
	picked     int // not yet returned by Picked
	hasPick    bool
	toggled    []int // the items whose star or switch was toggled, not yet returned by Toggled
	scroll     int   // how far the rows are moved up, in px
	most       int   // how far they can be
	reveal     int   // the row that the next Layout scrolls to, or -1
	over       bool  // the pointer is over the menu
	keyedAt    uint  // the host's frame after the one in which a key moved the highlight, plus 1
	area       bool  // the tag of the handler that knows whether the pointer is over the menu
	wheel      scroller
	opened     bool // open has run and the menu wasn't drawn since
	under      bool // OpenUnder opened it

	// sub is the submenu of row subOf while it is open, and parent the menu a submenu belongs to.
	sub    *Menu
	subOf  int
	parent *Menu
	// subWas is whether the submenu was open at the last update: the menu takes the keys back when it closes.
	subWas     bool
	subPick    [2]int // not yet returned by SubPicked
	hasSubPick bool
	// discPick is a row of discs' pick that DiscPicked hasn't returned yet: the row and the disc.
	discPick    [2]int
	hasDiscPick bool
	// discHot is the disc in focus while a key put the highlight on a row of discs (discKeyed); the pointer on
	// a row takes the focus off the discs.
	discHot   int
	discKeyed bool
}

// menuRow is what the menu keeps for an item.
type menuRow struct {
	hovered, pressed bool
	y, height        int // in the list, in px
	size             image.Point
	star             menuStar

	keysFor  Shortcut // what keys is the label of, on goos
	goos     string
	keys     string
	header   string // headerOf in capitals
	headerOf string

	// Where the last frame drew the row's tick and the chevron of its submenu, in the row; empty for none.
	// For tests.
	mark, chevron image.Rectangle
	markColor     color.NRGBA
	// discX is where the first box of a row of discs was drawn, in the row, and discRing the box the last
	// frame drew the focus ring round, empty for none (for tests). discs are each disc's handler.
	discX    int
	discRing image.Rectangle
	discs    []menuDiscKey
}

// menuDiscKey is a disc of a row of discs: a handler of its own, the area of its button for screen readers.
type menuDiscKey struct{ hovered, pressed bool }

func (r *menuRow) anchor() (event.Tag, image.Point) { return r, r.size }

// menuStar is the star of a row: a handler of its own above the row's, and what its tooltip hangs from.
type menuStar struct {
	hovered, pressed bool
	size             image.Point // of its box; none while it isn't drawn
}

func (s *menuStar) anchor() (event.Tag, image.Point) { return s, s.size }

// The names of a star, for its tooltip and for screen readers: TradingView's.
const (
	starAdd    = "Add to favorites"
	starRemove = "Remove from favorites"
)

// Lengths of a menu, in dp. They were measured on TradingView's chart-type, interval and main menus
// (tradingview-ui-measurements.md, 4.2, 5 and 15.1, and 2.3, 2.4 and 5.1 of the shell's part of it); (P)
// marks what is proposed.
const (
	menuInset     unit.Dp = 6  // from the card's edge to the rows
	menuRowRadius unit.Dp = 6  //
	menuGap       unit.Dp = 4  // (P) between a menu and what it hangs from, unless Gap says
	menuRowHeight unit.Dp = 32 // a row without icons, with 14 dp from the card's edge to the text
	menuIconRow   unit.Dp = 40
	menuIcon      unit.Dp = 28
	menuIconPad   unit.Dp = 4  // left of the icon
	menuIconGap   unit.Dp = 4  // between the icon and the label, which is 42 dp from the card's edge
	menuTextPad   unit.Dp = 8  // left of the label in a row without icons and of a header, and right of every row
	menuTick      unit.Dp = 18 // (P) the tick's box, which starts where a label without ticks does
	menuTickGap   unit.Dp = 10 // after it: the label is 42 dp from the card's edge, as in TradingView's time zone menu (9.1)
	menuKeysGap   unit.Dp = 24 // (P) between the label and the keys or the trailing control, at least
	menuHeader    unit.Dp = 24 // a section's header
	menuDiscRow   unit.Dp = 42 // a row of discs (48.3)
	menuDiscBox   unit.Dp = 28 // a disc's box
	menuDisc      unit.Dp = 16 // the disc
	menuDiscLeft  unit.Dp = 6  // the first box starts this far left of the labels
	menuDetailRow unit.Dp = 48 // a row with a Detail line
	menuLine      unit.Dp = 13 // a line with 6 dp above and below it, as wide as the rows
	menuThumb     unit.Dp = 4  // (P) the mark that shows how far a long menu is scrolled

	menuStarBox    unit.Dp = 24 // the star's box, whose corners are menuStarRadius
	menuStarRight  unit.Dp = 6  // from the box to the row's right edge
	menuStarIcon   unit.Dp = 18
	menuStarRadius unit.Dp = 4
	menuSwitchPad  unit.Dp = 8 // from a switch to the row's right edge

	// A context menu's (Menu.Context), measured on tradingview.com's chart, price scale and time scale menus on
	// 2026-12-09 (30.12): rows inset menuInset from each side of a card with corners of contextRadius, the hover
	// a rounded rectangle on the inset row, the tick's or the icon's 28 dp column 10 dp from the card's left
	// edge, the label 42 dp from it, the keys ending 10 dp from its right edge. These are from the card's edges.
	contextRadius  unit.Dp = 10
	contextColumnX unit.Dp = 10
	contextColumn  unit.Dp = 28
	contextLabelX  unit.Dp = 42
	contextPadY    unit.Dp = 6 // above the first row and under the last
	contextRight   unit.Dp = 10

	// A submenu's chevron: an 18 dp box 28 dp from the card's right edge (30.12: at 250 in a 278 dp menu, at 133
	// in a 160.7 dp one), in the keys' colour.
	subChevron  unit.Dp = 18
	subChevronR unit.Dp = 28
	subGap      unit.Dp = 16 // (P) between the label and the chevron, at least

	// A context menu that hangs from a button: the selected drawing's toolbar's Width, Style and Font size popups
	// (25.2): rows from edge to edge of a card of MenuRadius with a square hover, the icon 8 dp in, the label 40,
	// the keys 12 from the edge in SwitchOff's colour.
	popupColumnX unit.Dp = 8
	popupLabelX  unit.Dp = 40
	popupRight   unit.Dp = 12
)

// rightClick is whether the menu has the right-click look (30.12): a context menu opened at a point, with OpenAt or
// OpenUnder, and a submenu of one. A context menu that hangs from a button keeps 25.2's look.
func (m *Menu) rightClick() bool {
	if m.parent != nil {
		return m.parent.rightClick()
	}
	return m.Context && m.popup.From == nil
}

// menuKeysStyle is the text of a row's shortcut: 12 sp, smaller than the label's 14.
const menuKeysStyle = Small

// Open opens the menu at from: below it, or to its right if it is a flyout. A menu that is open already
// moves there.
func (m *Menu) Open(h *Host, from Anchor) {
	m.popup.From, m.popup.At = from, image.Rectangle{}
	m.open(h)
}

// OpenAt opens the menu at a place of the window, in px, such as that of a right click.
func (m *Menu) OpenAt(h *Host, at image.Rectangle) {
	m.popup.From, m.popup.At, m.under = nil, at, false
	m.open(h)
}

// OpenUnder opens the menu right under r, a place of the window in px, with their right edges in line: the
// crosshair's plus button's menu (30.12).
func (m *Menu) OpenUnder(h *Host, r image.Rectangle) {
	m.popup.From, m.popup.At, m.under = nil, r, true
	m.open(h)
}

func (m *Menu) open(h *Host) {
	if m.popup.Content == nil {
		m.popup.Content = m.layout
	}
	m.popup.Place, m.popup.Gap, m.popup.Flush = Below, menuGap, m.Flush
	if m.Gap != 0 {
		m.popup.Gap = m.Gap
	}
	m.popup.Lift = 0
	if m.Flyout || m.Beside {
		m.popup.Place, m.popup.Lift = RightOf, menuInset
	}
	if m.Context && m.popup.From == nil {
		// A right-click menu: its corner at the pointer, and up or left to end on the window's edge when it
		// doesn't fit (30.12).
		m.popup.Place, m.popup.Gap, m.popup.Flush = AtPoint, 0, true
		if m.under {
			m.popup.Place = BelowRight
		}
	}
	if m.parent != nil {
		// Its left edge on its row's right edge, 6 dp inside the menu's (30.12), its top level with the row when it
		// fits, and as high as the window when it is longer (30.9; the top is P).
		m.popup.Place, m.popup.Gap, m.popup.Lift, m.popup.Flush = RightOf, 0, 0, true
	}
	if m.host != h || !h.IsOpen(&m.popup) {
		m.hot, m.scroll, m.most, m.reveal, m.hasPick, m.over, m.opened = -1, 0, 0, -1, false, false, true
		m.onTrailing, m.toggled = false, m.toggled[:0]
		for i := range m.Items {
			if m.Items[i].Picked {
				m.reveal = i
				break
			}
		}
		m.sync()
		for i := range m.rows {
			m.rows[i].hovered, m.rows[i].pressed, m.rows[i].star = false, false, menuStar{}
		}
	}
	m.host = h
	h.Open(&m.popup)
}

// Close closes the menu without a pick.
func (m *Menu) Close(h *Host) { h.Close(&m.popup) }

// IsOpen is whether the menu is open.
func (m *Menu) IsOpen(h *Host) bool { return h != nil && h.IsOpen(&m.popup) }

// Rect is where the menu was drawn last, in pixels of the window.
func (m *Menu) Rect() image.Rectangle { return m.popup.Rect() }

// Toggled is the index of an item whose star or switch was clicked, or toggled with Enter, once for each
// time. The menu stays open, and the caller changes the item's On.
func (m *Menu) Toggled(gtx layout.Context) (int, bool) {
	m.update(gtx)
	if len(m.toggled) == 0 {
		return 0, false
	}
	i := m.toggled[0]
	m.toggled = append(m.toggled[:0], m.toggled[1:]...)
	return i, true
}

// SubPicked is the row of a submenu that was chosen, once: item is the menu's row the submenu is of, sub the
// submenu's. Both menus have closed by then. Picked doesn't report it.
func (m *Menu) SubPicked(gtx layout.Context) (item, sub int, ok bool) {
	m.update(gtx)
	if !m.hasSubPick {
		return 0, 0, false
	}
	m.hasSubPick = false
	return m.subPick[0], m.subPick[1], true
}

// subOpen is whether the submenu is open.
func (m *Menu) subOpen() bool { return m.sub != nil && m.host != nil && m.sub.IsOpen(m.host) }

// openSub opens the submenu of item i beside its row. keyed highlights its ticked row, or its first.
func (m *Menu) openSub(i int, keyed bool) {
	if m.sub == nil {
		m.sub = &Menu{}
	}
	it := &m.Items[i]
	sub := m.sub
	if !(m.subOpen() && m.subOf == i) {
		*sub = Menu{Items: it.Sub, Context: m.Context, ToolCard: m.ToolCard, MinWidth: it.SubWidth, parent: m, rows: sub.rows}
		m.subOf = i
		sub.popup.From = &m.rows[i]
		sub.open(m.host)
	}
	if keyed {
		sub.hot = -1
		for k := range sub.Items {
			if sub.Items[k].Checked && sub.choosable(k) {
				sub.highlight(k)
				break
			}
		}
		if sub.hot < 0 {
			sub.step(-1, 1)
		}
	}
}

// closeSub closes the submenu.
func (m *Menu) closeSub() {
	if m.subOpen() {
		m.host.Close(&m.sub.popup)
	}
}

// updateSub reads what was picked in the submenu, and opens or closes it as the pointer and the highlight go:
// it opens at once when the pointer is on its row, and closes when another row is highlighted.
func (m *Menu) updateSub(gtx layout.Context) {
	if m.sub != nil && m.sub.host != nil {
		if j, ok := m.sub.Picked(gtx); ok {
			m.subPick, m.hasSubPick = [2]int{m.subOf, j}, true
			m.host.Close(&m.popup)
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	if h := m.hot; h >= 0 && h < len(m.Items) && h < len(m.rows) {
		switch {
		case m.subOpen() && m.subOf != h:
			m.closeSub()
		case len(m.Items[h].Sub) > 0 && m.choosable(h) && m.rows[h].hovered && !m.subOpen():
			m.openSub(h, false)
		}
	}
	if open := m.subOpen(); m.subWas && !open {
		gtx.Execute(key.FocusCmd{Tag: &m.popup}) // the keys are the menu's again
	}
	m.subWas = m.subOpen()
}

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

// move takes the highlight by rows that can be chosen. With none highlighted it goes to the picked row,
// or from the first or the last if there is none.
func (m *Menu) move(by int) {
	if m.hot < 0 {
		for i := range m.Items {
			if m.Items[i].Picked && m.choosable(i) {
				m.highlight(i)
				return
			}
		}
		if by < 0 {
			m.step(len(m.Items), by)
			return
		}
	}
	m.step(m.hot, by)
}

// step highlights the next row that can be chosen after at, going by, round the ends.
func (m *Menu) step(at, by int) {
	n := len(m.Items)
	for range n {
		at = ((at+by)%n + n) % n
		if m.choosable(at) {
			m.highlight(at)
			return
		}
	}
}

// highlight is what a key does to row i: it is highlighted, not its star, and scrolled into view. On a row of
// discs the focus is on the chosen disc, or the first.
func (m *Menu) highlight(i int) {
	m.hot, m.onTrailing, m.reveal, m.keyedAt = i, false, i, m.host.frame+2
	if it := &m.Items[i]; len(it.Discs) > 0 {
		m.discHot, m.discKeyed = max(0, min(it.Disc, len(it.Discs))-1), true
	}
}

// discRow is whether the highlighted row is a row of discs that a key put the focus on.
func (m *Menu) discRow() bool {
	return m.discKeyed && m.hot >= 0 && m.hot < len(m.Items) && len(m.Items[m.hot].Discs) > 0 && m.choosable(m.hot)
}

// starred is whether item i has a star that can be clicked.
func (m *Menu) starred(i int) bool {
	return i >= 0 && i < len(m.Items) && m.Items[i].Trailing == TrailingStar && m.choosable(i)
}

// tab is Tab, or Shift+Tab if back: to the next row, with a stop at a star on the way.
func (m *Menu) tab(back bool) {
	switch {
	case !back && !m.onTrailing && m.starred(m.hot):
		m.onTrailing, m.reveal, m.keyedAt = true, m.hot, m.host.frame+2
	case !back:
		m.move(1)
	case m.onTrailing:
		m.highlight(m.hot)
	default:
		m.move(-1)
		m.onTrailing = m.starred(m.hot)
	}
}

// toggle reports item i's star or switch as toggled. The menu stays open.
func (m *Menu) toggle(i int) { m.toggled = append(m.toggled, i) }

// pick closes the menu with item i as the choice.
func (m *Menu) pick(i int) {
	if it := &m.Items[i]; len(it.Discs) > 0 {
		// A key on a row of discs picks the disc in focus: the chosen one, or the first, until Right or Left.
		d := max(0, min(it.Disc, len(it.Discs))-1)
		if m.discKeyed && m.hot == i && m.discHot >= 0 && m.discHot < len(it.Discs) {
			d = m.discHot
		}
		m.pickDisc(i, d)
		return
	}
	m.picked, m.hasPick = i, true
	m.host.Close(&m.popup)
}

// pickDisc takes disc d of row i's as the pick and closes the menu.
func (m *Menu) pickDisc(i, d int) {
	m.discPick, m.hasDiscPick = [2]int{i, d}, true
	m.host.Close(&m.popup)
}

// DiscPicked is the disc of a row of discs that was chosen, once: item is the menu's row and disc the index
// among its Discs. The menu has closed by then. Picked doesn't report it.
func (m *Menu) DiscPicked(gtx layout.Context) (item, disc int, ok bool) {
	m.update(gtx)
	if !m.hasDiscPick {
		return 0, 0, false
	}
	m.hasDiscPick = false
	return m.discPick[0], m.discPick[1], true
}

// update reads the menu's events.
func (m *Menu) update(gtx layout.Context) {
	if m.host == nil || !m.host.IsOpen(&m.popup) {
		return
	}
	// A toggle found after the caller's Toggled in this frame (or by a caller who asks with a context
	// without events, such as the window's content under a dialog) is heard in the next frame, as
	// Button's and List's callers hear their clicks.
	was := len(m.toggled)
	defer func() {
		if len(m.toggled) > was {
			gtx.Execute(op.InvalidateCmd{})
		}
	}()
	m.sync()
	for i := range m.rows {
		if !m.choosable(i) {
			continue
		}
		r := &m.rows[i]
		// The row and its star are two handlers. The pointer is on the row while it is on either, and the
		// row is highlighted then.
		const kinds = pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Cancel
		entered, left := false, false
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: r, Kinds: kinds})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			switch e.Kind {
			case pointer.Enter:
				r.hovered, entered = true, true
			case pointer.Leave, pointer.Cancel:
				// A Cancel comes to a row that the pointer wasn't on as well, as when a submenu takes the keys:
				// it leaves a highlight that a key put there.
				left = left || r.hovered || e.Kind == pointer.Leave
				r.hovered, r.pressed = false, r.pressed && e.Kind == pointer.Leave
			case pointer.Press:
				r.pressed = e.Source != pointer.Mouse || e.Buttons == pointer.ButtonPrimary
			case pointer.Release:
				switch {
				case !r.pressed || !r.hovered:
				case len(m.Items[i].Discs) > 0:
					// A row of discs: beside the discs nothing; each disc is a handler of its own.
				case m.Items[i].Trailing == TrailingSwitch:
					m.toggle(i)
				case len(m.Items[i].Sub) > 0:
					m.openSub(i, false)
				default:
					m.pick(i)
					return
				}
				r.pressed = false
			}
		}
		if len(r.discs) != len(m.Items[i].Discs) {
			r.discs = make([]menuDiscKey, len(m.Items[i].Discs))
		}
		for k := range r.discs {
			d := &r.discs[k]
			for {
				ev, ok := gtx.Event(pointer.Filter{Target: d, Kinds: kinds})
				if !ok {
					break
				}
				e, ok := ev.(pointer.Event)
				if !ok {
					continue
				}
				switch e.Kind {
				case pointer.Enter:
					d.hovered, entered = true, true
				case pointer.Leave, pointer.Cancel:
					d.hovered, d.pressed, left = false, d.pressed && e.Kind == pointer.Leave, true
				case pointer.Press:
					d.pressed = e.Source != pointer.Mouse || e.Buttons == pointer.ButtonPrimary
				case pointer.Release:
					if d.pressed && d.hovered {
						m.pickDisc(i, k)
						return
					}
					d.pressed = false
				}
			}
		}
		for s := &r.star; m.Items[i].Trailing == TrailingStar; {
			ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: kinds})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			switch e.Kind {
			case pointer.Enter:
				s.hovered, entered = true, true
			case pointer.Leave, pointer.Cancel:
				s.hovered, s.pressed, left = false, s.pressed && e.Kind == pointer.Leave, true
			case pointer.Press:
				s.pressed = e.Source != pointer.Mouse || e.Buttons == pointer.ButtonPrimary
			case pointer.Release:
				if s.pressed && s.hovered {
					m.toggle(i)
				}
				s.pressed = false
			}
		}
		over := r.hovered || r.star.hovered
		for _, d := range r.discs {
			over = over || d.hovered
		}
		switch {
		case entered && over:
			// Not when the rows moved under a pointer that rests, after a key scrolled them: the
			// highlight stays where the key put it.
			if m.keyedAt != m.host.frame+1 {
				m.hot, m.onTrailing, m.discKeyed = i, false, false
			}
		case left && !over && m.hot == i:
			m.hot, m.onTrailing = -1, false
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
			key.Filter{Focus: p, Name: key.NameRightArrow}, key.Filter{Focus: p, Name: key.NameLeftArrow},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || len(m.Items) == 0 {
			continue
		}
		m.host.HideTip()
		if (e.Name == key.NameRightArrow || e.Name == key.NameLeftArrow) && m.discRow() {
			// Right and Left on a row of discs go from disc to disc, round the ends.
			n, by := len(m.Items[m.hot].Discs), 1
			if e.Name == key.NameLeftArrow {
				by = -1
			}
			m.discHot, m.keyedAt = ((m.discHot+by)%n+n)%n, m.host.frame+2
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			m.move(1)
		case key.NameUpArrow:
			m.move(-1)
		case key.NameTab:
			m.tab(e.Modifiers.Contain(key.ModShift))
		case key.NameRightArrow:
			if m.hot >= 0 && m.hot < len(m.Items) && len(m.Items[m.hot].Sub) > 0 && m.choosable(m.hot) {
				m.openSub(m.hot, true)
			}
		case key.NameLeftArrow:
			if m.parent != nil { // a submenu closes, and its menu has the keys again
				m.host.Close(&m.popup)
				return
			}
		case key.NameHome:
			m.step(-1, 1)
		case key.NameEnd:
			m.step(len(m.Items), -1)
		case key.NameReturn, key.NameEnter:
			switch {
			case m.hot < 0 || m.hot >= len(m.Items) || !m.choosable(m.hot):
			case m.onTrailing && m.starred(m.hot), m.Items[m.hot].Trailing == TrailingSwitch:
				m.toggle(m.hot)
			case len(m.Items[m.hot].Sub) > 0:
				m.openSub(m.hot, true)
			default:
				m.pick(m.hot)
				return
			}
		}
	}
	m.updateSub(gtx)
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
	if withIcons && !m.Context {
		rowHeight = gtx.Dp(menuIconRow)
	}
	inset, insetY, right := gtx.Dp(menuInset), gtx.Dp(menuInset), gtx.Dp(menuTextPad)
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
	if m.Context {
		// The tick and the icon share the column; the label is after it whether the row has either or not.
		inset, insetY = gtx.Dp(menuInset), gtx.Dp(contextPadY)
		right = gtx.Dp(contextRight) - inset
		iconX = gtx.Dp(contextColumnX) - inset
		if !m.rightClick() {
			inset, right, iconX = 0, gtx.Dp(popupRight), gtx.Dp(popupColumnX)
		}
		tickX = iconX // the check mark fills the column (30.9)
		labelX = gtx.Dp(contextLabelX) - inset
		if !m.rightClick() {
			labelX = gtx.Dp(popupLabelX)
		}
	}

	// How wide and how high the rows are together.
	width, y := 0, 0
	for i := range m.Items {
		it, r := &m.Items[i], &m.rows[i]
		if r.keysFor != it.Keys || r.goos != goos {
			r.keysFor, r.goos, r.keys = it.Keys, goos, it.Keys.Label(goos)
			if (m.Flyout || m.Context) && goos == "darwin" {
				r.keys = strings.Join(it.Keys.Parts(goos), " ")
			}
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
			width = max(width, gtx.Dp(menuTextPad)+th.spaced(gtx, r.header, Tiny, th.Muted).Size.X+right)
			rec.Stop()
		case it.separator():
			r.height = gtx.Dp(menuLine)
		case len(it.Discs) > 0:
			r.height = gtx.Dp(menuDiscRow)
			width = max(width, labelX-gtx.Dp(menuDiscLeft)+len(it.Discs)*gtx.Dp(menuDiscBox)+right)
		default:
			r.height = rowHeight
			if it.Detail != "" {
				r.height = gtx.Dp(menuDetailRow) // the second line is cut to the label's width, it doesn't widen the menu
			}
			w := labelX + th.Measure(gtx, it.Label, style).X + right
			if r.keys != "" {
				w += gtx.Dp(menuKeysGap) + th.Measure(gtx, r.keys, menuKeysStyle).X
			}
			if it.Trailing != TrailingNone {
				// The control and what it has at its right are in the place of the row's right padding.
				w += gtx.Dp(menuKeysGap) + trailingRect(gtx, it.Trailing, image.Pt(0, rowHeight)).Dx() + trailingPad(gtx, it.Trailing) - right
			}
			if len(it.Sub) > 0 {
				w += gtx.Dp(subGap) + gtx.Dp(subChevronR) - inset - right
			}
			width = max(width, w)
		}
		y += r.height
	}
	size := image.Pt(max(width+2*inset, gtx.Dp(m.MinWidth), gtx.Constraints.Min.X), y+2*insetY)
	size.X = min(size.X, gtx.Constraints.Max.X)
	size.Y = min(size.Y, gtx.Constraints.Max.Y)
	view := size.Y - 2*insetY // what of the rows shows
	m.most = max(0, y-view)
	if m.reveal >= 0 && m.reveal < len(m.rows) {
		r := &m.rows[m.reveal]
		m.scroll = max(min(m.scroll, r.y), r.y+r.height-view)
	}
	m.reveal = -1
	m.scroll = max(0, min(m.scroll, m.most))

	card := image.Rectangle{Max: size}
	switch {
	case m.ToolCard:
		menuCard(gtx, th, card, FlyoutRadius, th.FlyoutBg)
	case m.rightClick():
		menuCard(gtx, th, card, contextRadius, th.MenuBg)
	default:
		MenuCard(gtx, th, card)
	}
	line := max(1, gtx.Dp(1))

	area := clip.Rect(card.Inset(line)).Push(gtx.Ops)
	if h != nil && m.most > 0 && gtx.Enabled() {
		event.Op(gtx.Ops, &m.area)
		m.wheel.add(gtx.Ops)
	}
	rowWidth := size.X - 2*inset
	for i := range m.Items {
		it, r := &m.Items[i], &m.rows[i]
		top := insetY + r.y - m.scroll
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
			if h != nil && r.star.hovered && it.Trailing == TrailingStar {
				h.hover(gtx, &r.star, nil, Tip{Name: starName(it.On), Side: Above})
			}
		}
		at.Pop()
	}
	if m.most > 0 && m.over {
		w := gtx.Dp(menuThumb)
		length := max(view*view/y, min(view, gtx.Dp(20)))
		top := insetY + int(int64(view-length)*int64(m.scroll)/int64(m.most))
		Fill(gtx, image.Rect(size.X-line-w, top, size.X-line, top+length), w/2, th.Scroll)
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}

// rule draws a line as wide as the rows, y below the origin. TradingView's doesn't reach the card's edges.
func (m *Menu) rule(gtx layout.Context, th *Theme, y, rowWidth int) {
	col := th.Border
	if m.Line.A != 0 {
		col = m.Line
	}
	Fill(gtx, image.Rect(0, y, rowWidth, y+max(1, gtx.Dp(1))), 0, col)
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
	th.spaced(lgtx, r.header, Tiny, th.Muted)
}

// trailingPad is from a row's trailing control to the row's right edge, in device pixels.
func trailingPad(gtx layout.Context, kind Trailing) int {
	if kind == TrailingSwitch {
		return gtx.Dp(menuSwitchPad)
	}
	return gtx.Dp(menuStarRight)
}

// trailingRect is where a row of size has its trailing control: at its right, in the middle of its height.
func trailingRect(gtx layout.Context, kind Trailing, size image.Point) image.Rectangle {
	box := image.Pt(gtx.Dp(menuStarBox), gtx.Dp(menuStarBox))
	if kind == TrailingSwitch {
		box = image.Pt(gtx.Dp(switchWidth), gtx.Dp(switchHeight))
	}
	min := image.Pt(size.X-trailingPad(gtx, kind)-box.X, (size.Y-box.Y)/2)
	return image.Rectangle{Min: min, Max: min.Add(box)}
}

// starName is what a star does when it is clicked.
func starName(on bool) string {
	if on {
		return starRemove
	}
	return starAdd
}

// row draws item i, which can be chosen or is disabled, at the origin.
func (m *Menu) row(gtx layout.Context, th *Theme, i int, style TextStyle, tickX, iconX, labelX int, ticks, withIcons bool) {
	it, r := &m.Items[i], &m.rows[i]
	if len(it.Discs) > 0 {
		m.discs(gtx, th, i, labelX)
		return
	}
	rect := image.Rectangle{Max: r.size}
	bg := th.MenuBg
	if m.ToolCard {
		bg = th.FlyoutBg
	}
	fill, content, keys := bg, th.Text, th.Muted
	switch {
	case it.Picked:
		fill, content = th.ToggleOnBg, th.ToggleOnText
		keys = mixed(content, fill, tipSoft)
	case it.Disabled:
		content = theme.ForLinearBlend(theme.RGBA(content.R, content.G, content.B, disabledAlpha), fill)
		keys = theme.ForLinearBlend(theme.RGBA(keys.R, keys.G, keys.B, disabledAlpha), fill)
	case m.hot == i, m.subOpen() && m.subOf == i:
		fill = th.Hover
		if m.Hover.A != 0 {
			fill = m.Hover
		}
	}
	area := clip.Rect(rect).Push(gtx.Ops)
	semantic.Button.Add(gtx.Ops)
	semantic.DescriptionOp(it.Label).Add(gtx.Ops)
	semantic.EnabledOp(!it.Disabled).Add(gtx.Ops)
	semantic.SelectedOp(it.Picked || it.Checked || it.Trailing == TrailingSwitch && it.On).Add(gtx.Ops)
	if !it.Disabled && gtx.Enabled() {
		event.Op(gtx.Ops, r)
	}
	popupLook := m.Context && !m.rightClick() // 25.2's
	if popupLook && !it.Picked && !it.Disabled {
		keys = th.SwitchOff // #636363 / #9c9c9c (15.1)
	}
	if fill != bg {
		radius := gtx.Dp(menuRowRadius)
		if popupLook {
			radius = 0
		}
		Fill(gtx, rect, radius, fill)
	}
	r.mark, r.chevron = image.Rectangle{}, image.Rectangle{}
	if ticks && it.Checked {
		// A context menu's mark is a check mark as wide as its column, a radio group's too (30.9).
		size := menuTick
		if m.Context {
			size = contextColumn
		}
		px := gtx.Dp(size)
		r.mark, r.markColor = image.Rect(tickX, (r.size.Y-px)/2, tickX+px, (r.size.Y-px)/2+px), content
		at := op.Offset(r.mark.Min).Push(gtx.Ops)
		icons.Check.Draw(gtx, size, content)
		at.Pop()
	}
	if withIcons && it.Icon != nil {
		px := gtx.Dp(menuIcon)
		at := op.Offset(image.Pt(iconX, (r.size.Y-px)/2)).Push(gtx.Ops)
		it.Icon.Draw(gtx, menuIcon, content)
		at.Pop()
	}
	if it.Swatch.A != 0 {
		d := gtx.Dp(swatchSize)
		at := image.Rect(0, 0, d, d).Add(image.Pt(r.size.X-gtx.Dp(menuTextPad)-d, (r.size.Y-d)/2))
		Fill(gtx, at, d/2, it.Swatch)
	}
	right := r.size.X - gtx.Dp(menuTextPad)
	inset := 0 // from the card's edge to the row's
	switch {
	case popupLook:
		right = r.size.X - gtx.Dp(popupRight)
	case m.Context:
		inset = gtx.Dp(menuInset)
		right = r.size.X - (gtx.Dp(contextRight) - inset)
	}
	trailing := trailingRect(gtx, it.Trailing, r.size)
	if it.Trailing != TrailingNone {
		right = trailing.Min.X - gtx.Dp(menuTextPad)
	}
	if len(it.Sub) > 0 {
		x := r.size.X - (gtx.Dp(subChevronR) - inset)
		px := gtx.Dp(subChevron)
		r.chevron = image.Rect(x, (r.size.Y-px)/2, x+px, (r.size.Y-px)/2+px)
		right = x - gtx.Dp(menuTextPad)
		at := op.Offset(r.chevron.Min).Push(gtx.Ops)
		icons.ChevronRight.Draw(gtx, subChevron, keys)
		at.Pop()
	}
	if it.Trailing == TrailingSwitch {
		at := op.Offset(trailing.Min).Push(gtx.Ops)
		drawSwitch(gtx, th, it.On, it.Disabled, fill)
		at.Pop()
	}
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
	y := (r.size.Y - height) / 2
	if it.Detail != "" {
		// Two lines, 18 and 16 high, in the middle of the row (35.2).
		sub := th.Measure(gtx, "", menuKeysStyle).Y
		y = (r.size.Y - height - sub) / 2
		d := op.Offset(image.Pt(labelX, y+height)).Push(gtx.Ops)
		th.Label(lgtx, it.Detail, menuKeysStyle, keys)
		d.Pop()
	}
	at := op.Offset(image.Pt(labelX, y)).Push(gtx.Ops)
	th.Label(lgtx, it.Label, style, content)
	at.Pop()
	area.Pop()

	// The star is beside the row's area and above it, not in it: a click on it isn't a click on the row.
	r.star.size = image.Point{}
	if it.Trailing != TrailingStar || !(it.On || !it.Disabled && (r.hovered || r.star.hovered || m.hot == i)) {
		return
	}
	r.star.size = trailing.Size()
	defer op.Offset(trailing.Min).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: r.star.size}.Push(gtx.Ops).Pop()
	semantic.Button.Add(gtx.Ops)
	semantic.DescriptionOp(starName(it.On)).Add(gtx.Ops)
	semantic.EnabledOp(!it.Disabled).Add(gtx.Ops)
	semantic.SelectedOp(it.On).Add(gtx.Ops)
	if !it.Disabled && gtx.Enabled() {
		event.Op(gtx.Ops, &r.star)
	}
	// Its colours are TradingView's (2.3 of the shell's part of the measurements): an outline in the muted
	// colour, filled in the inverted fill's colour when on, and the picked row's text colour on that row.
	star, box := th.Muted, th.StarHover
	switch {
	case it.Picked:
		star, box = th.ToggleOnText, theme.ForLinearBlend(th.StarHoverOn, th.ToggleOnBg)
	case it.Disabled:
		star = content
	case it.On:
		star = th.ToggleOnBg
	}
	if r.star.hovered || m.hot == i && m.onTrailing {
		Fill(gtx, image.Rectangle{Max: r.star.size}, gtx.Dp(menuStarRadius), box)
	}
	px := gtx.Dp(menuStarIcon)
	defer op.Offset(r.star.size.Sub(image.Pt(px, px)).Div(2)).Push(gtx.Ops).Pop()
	if it.On {
		icons.Star.DrawFilled(gtx, menuStarIcon, star)
	} else {
		icons.Star.Draw(gtx, menuStarIcon, star)
	}
}

// discs draws item i, a row of discs, at the origin: the row is one area for the pointer, and each disc a
// button for a screen reader and a handler of its own. The row has no fill under the pointer; the chosen disc
// has a ring in the text's colour, 2 dp wide and 2 dp from the disc (P), and the disc in the keyboard's focus
// the kit's focus ring round its box.
func (m *Menu) discs(gtx layout.Context, th *Theme, i, labelX int) {
	it, r := &m.Items[i], &m.rows[i]
	r.mark, r.chevron = image.Rectangle{}, image.Rectangle{}
	box, d := gtx.Dp(menuDiscBox), gtx.Dp(menuDisc)
	r.discX = labelX - gtx.Dp(menuDiscLeft)
	area := clip.Rect(image.Rectangle{Max: r.size}).Push(gtx.Ops)
	if gtx.Enabled() {
		event.Op(gtx.Ops, r)
	}
	area.Pop()
	if len(r.discs) != len(it.Discs) {
		r.discs = make([]menuDiscKey, len(it.Discs))
	}
	r.discRing = image.Rectangle{}
	focus := -1
	if m.discKeyed && m.hot == i {
		focus = m.discHot
	}
	top := (r.size.Y - box) / 2
	for k, col := range it.Discs {
		// Each disc is a handler of its own above the row's, in its button's area: a press on the button,
		// a screen reader's too, picks it.
		at := image.Rect(0, 0, box, box).Add(image.Pt(r.discX+k*box, top))
		one := clip.Rect(at).Push(gtx.Ops)
		semantic.Button.Add(gtx.Ops)
		if k < len(it.DiscNames) {
			semantic.DescriptionOp(it.DiscNames[k]).Add(gtx.Ops)
		}
		semantic.SelectedOp(it.Disc == k+1).Add(gtx.Ops)
		if gtx.Enabled() {
			event.Op(gtx.Ops, &r.discs[k])
		}
		one.Pop()
		disc := image.Rect(0, 0, d, d).Add(at.Min.Add(image.Pt((box-d)/2, (box-d)/2)))
		if it.Disc == k+1 {
			ring := gtx.Dp(2)
			Fill(gtx, disc.Inset(-2*ring), d/2+2*ring, th.Text)
			Fill(gtx, disc.Inset(-ring), d/2+ring, th.MenuBg)
		}
		Fill(gtx, disc, d/2, col)
		if k == focus {
			// The keyboard's focus: the kit's ring, 2 dp in the accent colour, round the disc's box (P).
			w := gtx.Dp(focusRing)
			ring(gtx.Ops, at, box/2, at.Inset(w), box/2-w, th.Accent)
			r.discRing = at
		}
	}
}

// swatchSize is the diameter of a row's Swatch, in dp.
const swatchSize = 12
