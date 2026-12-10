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

// mainHelp is Help's place among the main menu's items.
const mainHelp = 0

// classicURL is the server's page of the classic version, which a page's main menu opens.
const classicURL = "/"

// mainMenu is the menu of the button at the header's left: Help, in a page the classic version, and the
// theme's switch. TradingView's has its account entries, its own pages and a switch for the drawings panel
// besides; those aren't TradeCraft's, and the drawings panel is stage 2's. The classic version goes with
// stage 6, when the new one is complete.
type mainMenu struct {
	menu kit.Menu
	// The places of the classic version's item, -1 for none, and the theme's.
	classic, dark int
}

// toggleMainMenu opens the main menu to the right of its button, or closes it.
func (s *Shell) toggleMainMenu() {
	m := &s.mainMenu
	if m.menu.IsOpen(&s.host) {
		m.menu.Close(&s.host)
		return
	}
	if m.menu.Items == nil {
		items := []kit.MenuItem{mainHelp: {Label: "Help", Icon: icons.Help}}
		m.classic = -1
		if s.cfg.Web {
			m.classic = len(items)
			items = append(items, kit.MenuItem{Label: "Classic version", Icon: icons.ChevronLeft})
		}
		items = append(items, kit.MenuItem{}) // a line
		m.dark = len(items)
		m.menu.Items = append(items, kit.MenuItem{Label: "Dark theme", Icon: icons.Moon, Trailing: kit.TrailingSwitch})
		m.menu.Flyout, m.menu.MinWidth, m.menu.Gap = true, mainMenuWidth, mainMenuGap
		m.menu.Flush = true // from the window's top, where its button is
	}
	m.menu.Items[m.dark].On = s.shown.Theme == theme.Dark.Name
	m.menu.Open(&s.host, &s.header.menu.Button)
}

// mainMenuEvents does what the main menu's rows ask for, before the header is drawn. Help opens the README
// and Classic version today's page; the menu has closed by then. The theme's row switches the theme and
// leaves the menu open, as tradingview.com's does.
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
		if i == m.dark {
			if s.shown.Theme == theme.Dark.Name {
				s.setTheme(theme.Light.Name)
			} else {
				s.setTheme(theme.Dark.Name)
			}
		}
	}
	if i, ok := m.menu.Picked(gtx); ok {
		switch i {
		case mainHelp:
			s.cfg.OpenURL(helpURL)
		case m.classic:
			s.cfg.OpenURL(classicURL)
		}
	}
	// A browser tab may switch the theme while the menu is open.
	m.menu.Items[m.dark].On = s.shown.Theme == theme.Dark.Name
}
