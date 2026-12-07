package shell

import (
	"gioui.org/layout"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// The main menu is mainMenuWidth dp wide and mainMenuGap from its button's right edge, from the window's
// top, as tradingview.com's (measurements file, section 2.4). Its rows and its switch are the kit's.
const (
	mainMenuWidth = 260
	mainMenuGap   = 1
)

// The main menu's items.
const (
	mainHelp = iota
	_        // a line
	mainDark
)

// mainMenu is the menu of the button at the header's left: Help, and the theme's switch. TradingView's has
// its account entries, its own pages and a switch for the drawings panel besides; those aren't TradeCraft's,
// and the drawings panel is stage 2's.
type mainMenu struct {
	menu kit.Menu
}

// toggleMainMenu opens the main menu to the right of its button, or closes it.
func (s *Shell) toggleMainMenu() {
	m := &s.mainMenu
	if m.menu.IsOpen(&s.host) {
		m.menu.Close(&s.host)
		return
	}
	if m.menu.Items == nil {
		m.menu.Items = []kit.MenuItem{
			mainHelp: {Label: "Help", Icon: icons.Help},
			mainDark: {Label: "Dark theme", Icon: icons.Moon, Trailing: kit.TrailingSwitch},
		}
		m.menu.Flyout, m.menu.MinWidth, m.menu.Gap = true, mainMenuWidth, mainMenuGap
		m.menu.Flush = true // from the window's top, where its button is
	}
	m.menu.Items[mainDark].On = s.shown.Theme == theme.Dark.Name
	m.menu.Open(&s.host, &s.header.menu.Button)
}

// mainMenuEvents does what the main menu's rows ask for, before the header is drawn. Help opens the README;
// the menu has closed by then. The theme's row switches the theme and leaves the menu open, as
// tradingview.com's does.
func (s *Shell) mainMenuEvents(gtx layout.Context) {
	m := &s.mainMenu
	if m.menu.Items == nil {
		return
	}
	for {
		i, ok := m.menu.Toggled(gtx)
		if !ok {
			break
		}
		if i == mainDark {
			if s.shown.Theme == theme.Dark.Name {
				s.setTheme(theme.Light.Name)
			} else {
				s.setTheme(theme.Dark.Name)
			}
		}
	}
	if i, ok := m.menu.Picked(gtx); ok && i == mainHelp {
		s.cfg.OpenURL(helpURL)
	}
	// A browser tab may switch the theme while the menu is open.
	m.menu.Items[mainDark].On = s.shown.Theme == theme.Dark.Name
}
