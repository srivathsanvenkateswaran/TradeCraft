package shell

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// The main menu's lengths in dp, measured on tradingview.com's (measurements file, section 2.4).
const (
	mainMenuWidth = 260 // the card
	mainMenuGap   = 1   // from the button's right edge
	mainRowHeight = 40
	mainRowPad    = 4  // left of a row's icon, and between the icon's box and the text
	mainIcon      = 28 // the icon's box
	switchWidth   = 38 // the switch: a track with a thumb of switchThumb, switchInset from its edge
	switchHeight  = 20
	switchThumb   = 14
	switchInset   = 3
	switchRight   = 8 // from the switch to the row's right edge
)

// mainMenu is the menu of the button at the header's left: Help, and the theme's switch. TradingView's has
// its account entries and its own pages besides; those aren't TradeCraft's.
type mainMenu struct {
	popup      kit.Popup
	help, dark kit.Area
	switchRect image.Rectangle // the switch in its row, as of the last layout
}

// toggleMainMenu opens the main menu to the right of its button, or closes it.
func (s *Shell) toggleMainMenu() {
	m := &s.mainMenu
	if s.host.IsOpen(&m.popup) {
		s.host.Close(&m.popup)
		return
	}
	m.help.Label, m.dark.Label = "Help", "Dark theme"
	m.popup = kit.Popup{From: &s.header.menu.Button, Place: kit.RightOf, Gap: mainMenuGap, Content: s.layoutMainMenu}
	s.host.Open(&m.popup)
}

// mainMenuEvents does what the clicks on the main menu ask for, before the header is drawn. Help opens
// the README and closes the menu. The theme's row switches the theme and leaves the menu open, as
// tradingview.com's does.
func (s *Shell) mainMenuEvents(gtx layout.Context) {
	m := &s.mainMenu
	if !s.host.IsOpen(&m.popup) {
		return
	}
	for m.dark.Clicked(gtx) {
		if s.shown.Theme == theme.Dark.Name {
			s.setTheme(theme.Light.Name)
		} else {
			s.setTheme(theme.Dark.Name)
		}
	}
	if m.help.Clicked(gtx) {
		s.host.Close(&m.popup)
		s.cfg.OpenURL(helpURL)
	}
}

// layoutMainMenu is the main menu's card.
func (s *Shell) layoutMainMenu(gtx layout.Context) layout.Dimensions {
	m, th := &s.mainMenu, s.th
	dp := gtx.Dp
	inset, rowH, lineH := dp(popupInset), dp(mainRowHeight), dp(popupLine)
	size := image.Pt(min(dp(mainMenuWidth), gtx.Constraints.Max.X), 2*rowH+lineH+2*inset)
	kit.MenuCard(gtx, th, image.Rectangle{Max: size})
	row := image.Pt(size.X-2*inset, rowH)

	t := op.Offset(image.Pt(inset, inset)).Push(gtx.Ops)
	mainRow(gtx, th, &m.help, icons.Help, row)
	t.Pop()

	px := max(1, dp(1))
	y := inset + rowH
	kit.Fill(gtx, image.Rect(inset, y+(lineH-px)/2, inset+row.X, y+(lineH-px)/2+px), 0, th.Border)

	t = op.Offset(image.Pt(inset, y+lineH)).Push(gtx.Ops)
	m.dark.On = th.Name == theme.Dark.Name
	mainRow(gtx, th, &m.dark, icons.Moon, row)
	// The switch: on in the dark theme, with its thumb at the right.
	cols := headerColoursOf(th.Name)
	sw := image.Pt(dp(switchWidth), dp(switchHeight))
	m.switchRect = image.Rectangle{Max: sw}.Add(image.Pt(row.X-dp(switchRight)-sw.X, (rowH-sw.Y)/2))
	kit.Fill(gtx, m.switchRect, sw.Y/2, cols.switchTrack)
	thumb := dp(switchThumb)
	x := dp(switchInset)
	if m.dark.On {
		x = sw.X - dp(switchInset) - thumb
	}
	at := m.switchRect.Min.Add(image.Pt(x, dp(switchInset)))
	kit.Fill(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(thumb, thumb))}, (thumb+1)/2, cols.switchThumb)
	t.Pop()
	return layout.Dimensions{Size: size}
}

// mainRow draws a row of the main menu at the origin: its fill under the pointer, its icon and its name.
func mainRow(gtx layout.Context, th *kit.Theme, a *kit.Area, icon *icons.Icon, size image.Point) {
	dp := gtx.Dp
	if a.Hovered() {
		kit.Fill(gtx, image.Rectangle{Max: size}, dp(popupRadius), th.Hover)
	}
	box := dp(mainIcon)
	t := op.Offset(image.Pt(dp(mainRowPad), (size.Y-box)/2)).Push(gtx.Ops)
	icon.Draw(gtx, mainIcon, th.Text)
	t.Pop()
	x := 2*dp(mainRowPad) + box
	line := th.Measure(gtx, "", kit.Roomy).Y
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-x-dp(switchRight)-dp(switchWidth)), size.Y)}
	t = op.Offset(image.Pt(x, (size.Y-line)/2)).Push(gtx.Ops)
	th.Label(lgtx, a.Label, kit.Roomy, th.Text)
	t.Pop()
	a.Layout(gtx, th, size, popupRadius)
}
