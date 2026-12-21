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

// classicURL is the server's page of the classic version, which a page's main menu opens.
const classicURL = "/classic"

// mainMenu is the menu of the button at the header's left: Help, in a page the classic version, and the
// theme's switch. TradingView's has its account entries, its own pages and a switch for the drawings panel
// besides; those aren't TradeCraft's, and the drawings panel is stage 2's. The classic version goes with
// stage 6, when the new one is complete.
//
// The desktop app (Config.Desktop) adds what only it has (desktopsettings.go): Launch at login, a switch,
// and Proxy…, which opens a dialog; and on Windows and Linux, where the window has no menu bar of its own, the
// theme's switch becomes a Color theme row with System, Dark and Light. On a Mac those three are in the menu
// bar, as in TradingView Desktop, and the switch stays. Where each row is, is (P) until measurements section
// [D] has TradingView Desktop's.
type mainMenu struct {
	menu kit.Menu
	// The places of the classic version's item, -1 for none, the theme's, the Launch at login switch's and
	// the Proxy row's. theme is a Color theme row with a submenu when sub is set, and else the Dark theme
	// switch.
	help, classic, dark, login, proxy int
	// woven is the rows as they were built last, with the registered ones (MenuMain) among them.
	woven wovenMenu
	sub   bool
	// cross is the place of "Sync crosshair across windows", -1 for none: the desktop's tabs have it (link.go).
	cross int
}

// colorThemeRow is whether the desktop's main menu has the Color theme row, in place of the switch: it has no
// menu bar to hold the three choices.
func (s *Shell) colorThemeRow() bool { return s.cfg.Desktop != nil && s.cfg.GOOS != "darwin" }

// toggleMainMenu opens the main menu to the right of its button, or closes it.
func (s *Shell) toggleMainMenu() {
	m := &s.mainMenu
	if m.menu.IsOpen(&s.host) {
		m.menu.Close(&s.host)
		return
	}
	// Built at every opening: a registered row may show or not. The rows' orders and groups are what a
	// registered row is placed by (menurows.go).
	var b menuBuild
	at := map[string]int{}
	row := func(id string, order, group int, it kit.MenuItem) { at[id] = b.add(id, order, group, it, nil) }
	row("help", 10, 1, kit.MenuItem{Label: "Help", Icon: icons.Help})
	if s.cfg.Web {
		row("classic", 20, 1, kit.MenuItem{Label: "Classic version", Icon: icons.ChevronLeft})
	}
	m.sub = s.colorThemeRow()
	if m.sub {
		row("theme", 30, 2, kit.MenuItem{Label: "Color theme", Icon: icons.Moon, Sub: s.colorThemeItems()})
	} else {
		row("theme", 30, 2, kit.MenuItem{Label: "Dark theme", Icon: icons.Moon, Trailing: kit.TrailingSwitch})
	}
	if h := s.cfg.Desktop; h != nil {
		if h.SetLoginItem != nil {
			row("login", 40, 2, kit.MenuItem{Label: "Launch at login", Icon: loginIcon, Trailing: kit.TrailingSwitch})
		}
		if h.SetProxy != nil {
			row("proxy", 50, 2, kit.MenuItem{Label: "Proxy…", Icon: proxyIcon})
		}
	}
	if s.cfg.Link != nil {
		row("cross", 60, 2, kit.MenuItem{Label: "Sync crosshair across windows", Icon: icons.CursorCross, Trailing: kit.TrailingSwitch})
	}
	m.woven = s.weave(MenuMain, s.chartCtx(), &b, false)
	where := func(id string) int {
		if i, ok := at[id]; ok {
			return m.woven.at[i]
		}
		return -1
	}
	m.help, m.classic, m.dark, m.login, m.proxy, m.cross = where("help"), where("classic"), where("theme"), where("login"), where("proxy"), where("cross")
	m.menu.Items = m.woven.items
	m.menu.Flyout, m.menu.MinWidth, m.menu.Gap = true, mainMenuWidth, mainMenuGap
	m.menu.Flush = true // from the window's top, where its button is
	s.syncMainMenu()
	if m.login >= 0 {
		s.syncLoginRow(&m.menu.Items[m.login]) // read as it opens: what is registered may have changed
	}
	m.menu.Open(&s.host, &s.header.menu.Button)
}

// syncMainMenu shows the theme as it is now: the switch, or the checked row of the Color theme submenu.
func (s *Shell) syncMainMenu() {
	m := &s.mainMenu
	if m.cross >= 0 {
		m.menu.Items[m.cross].On = s.crossWindows()
	}
	if m.dark < 0 {
		return
	}
	if m.sub {
		m.menu.Items[m.dark].Sub = s.colorThemeItems()
		return
	}
	m.menu.Items[m.dark].On = s.shown.Theme == theme.Dark.Name
}

// mainMenuEvents does what the main menu's rows ask for, before the header is drawn. Help opens the README
// and Classic version today's page; the menu has closed by then. The theme's row switches the theme and
// leaves the menu open, as tradingview.com's does; Launch at login's switch does the same. Proxy… closes the
// menu and opens its dialog.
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
		switch i {
		case m.dark:
			if s.shown.Theme == theme.Dark.Name {
				s.pickTheme(theme.Light.Name)
			} else {
				s.pickTheme(theme.Dark.Name)
			}
		case m.cross:
			on := !s.crossWindows()
			s.prefs.change(func(p *Prefs) bool {
				p.CrosshairAcrossWindows = &on
				return true
			})
		case m.login:
			s.toggleLogin(!m.menu.Items[m.login].On)
			s.syncLoginRow(&m.menu.Items[m.login]) // what the system has now, which a failure leaves as it was
		default:
			m.woven.toggle(i, m.menu.Items) // a registered switch row
		}
	}
	if m.sub {
		if i, row, ok := m.menu.SubPicked(gtx); ok && i == m.dark {
			s.colorThemePicked(row)
		} else if ok {
			m.woven.pickSub(i, row)
		}
	}
	if i, ok := m.menu.Picked(gtx); ok {
		switch i {
		case m.help:
			s.cfg.OpenURL(helpURL)
		case m.classic:
			s.cfg.OpenURL(classicURL)
		case m.proxy:
			s.openProxyDialog()
		default:
			m.woven.pick(i)
		}
	}
	// A browser tab may switch the theme while the menu is open.
	s.syncMainMenu()
}
