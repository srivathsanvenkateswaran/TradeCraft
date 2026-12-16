package shell

import (
	"image/color"
	"sync"

	"gioui.org/layout"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	_ "tradecraft/internal/desktop/pages/heatmap" // the heatmaps' pages, which the main menu's rows open
	"tradecraft/internal/desktop/pages/screener"
	"tradecraft/internal/state"
)

// Screeners: the rail's button, which opens the stock screener in the overlay panel (measurements 32.4,
// 32.5), and the main menu's rows for the screeners' and the heatmaps' pages. The screener in the panel
// is the page of internal/desktop/pages/screener in its overlay form, with an Env from this shell: a row's
// click makes its symbol the active chart's and leaves the panel open, and the screener's own menu
// switches to the ETF and the crypto-pair screeners in the panel. The heatmaps are pages only: a tab of
// the desktop's window, an address in the browser (P: tradingview.com reaches them from its site's menus).
//
// The panel is the shell's, so each tab of the desktop has its own; a hidden tab isn't laid out, and a
// page that isn't laid out asks nothing.

const (
	screenersID   = "screeners"
	screenersName = "Screeners" // tradingview.com's name for the rail's button (6.3)
)

// scrOverlay is what a shell keeps of the screener in its overlay panel.
type scrOverlay struct {
	pg   pages.Page // nil until the panel first shows it, and again once the panel shows something else
	next pages.Page // the screener that the page's own menu asked for, shown from the next frame
	th   kit.Theme  // the shell's theme as of the last frame: the page reads it in place
	sym  func() string
}

// current is the symbol whose row the page marks: the active chart's.
func (o *scrOverlay) current() string {
	if o.sym == nil {
		return ""
	}
	return o.sym()
}

var scrOverlays sync.Map // *Shell to *scrOverlay

// scrState is s's screener overlay.
func (s *Shell) scrState() *scrOverlay {
	if v, ok := scrOverlays.Load(s); ok {
		return v.(*scrOverlay)
	}
	v, _ := scrOverlays.LoadOrStore(s, &scrOverlay{})
	return v.(*scrOverlay)
}

// close ends the page.
func (o *scrOverlay) close() {
	for _, pg := range []pages.Page{o.pg, o.next} {
		if pg != nil {
			pg.Close()
		}
	}
	o.pg, o.next = nil, nil
}

// scrPages and heatPages are the main menu's rows: the pages' names, which are tradingview.com's, and
// their addresses.
var (
	scrPages  = []struct{ title, addr string }{{"Stock Screener", "/screener/"}, {"ETF Screener", "/screener/etf/"}, {"Crypto Pairs Screener", "/screener/crypto-pairs/"}}
	heatPages = []struct{ title, addr string }{{"Stock Heatmap", "/heatmap/stock/"}, {"Crypto Coins Heatmap", "/heatmap/crypto/"}}
)

func init() {
	addRailPage(railPage{
		ID: screenersID, Name: screenersName, Order: 50, Overlay: true,
		Icon:   func(gtx layout.Context, c color.NRGBA) { icons.RailScreeners.Draw(gtx, railIcon, c) },
		Shown:  (*Shell).hasMarket,
		Layout: (*Shell).layoutScreeners,
	})
	// The panel on another page, or closed: the screener's page ends, and the button opens a new one. A
	// collapsed panel keeps it, to come back as it was (32.4).
	onSlotFrame(func(s *Shell, sl *slot, _ layout.Context, late bool) {
		if !late || sl != s.cur() {
			return
		}
		if v, ok := scrOverlays.Load(s); ok && s.over.page != screenersID {
			v.(*scrOverlay).close()
		}
	})
	addShellInit("screeners", func(s *Shell) {
		s.onClose(func() {
			if v, ok := scrOverlays.LoadAndDelete(s); ok {
				v.(*scrOverlay).close()
			}
		})
	})
	// The pages, from the main menu: two rows with the pages beside them (P: the app has no site menu to
	// hold them, and TradingView Desktop's own way to them wasn't measured).
	pagesRow := func(id, label string, order int, list []struct{ title, addr string }) {
		addMenuRow(MenuMain, menuRow{ID: id, Order: order, Group: 3,
			Row: func(s *Shell, _ menuCtx) (kit.MenuItem, bool) {
				it := kit.MenuItem{Label: label}
				for _, p := range list {
					it.Sub = append(it.Sub, kit.MenuItem{Label: p.title})
				}
				return it, s.hasMarket() && s.cfg.OpenPage != nil
			},
			SubAct: func(s *Shell, _ menuCtx, sub int) {
				if sub >= 0 && sub < len(list) {
					s.openPage(list[sub].addr)
				}
			},
		})
	}
	pagesRow("screeners", "Screeners", 64, scrPages)
	pagesRow("heatmaps", "Heatmaps", 66, heatPages)
}

// scrEnv is what the overlay's page gets from the shell.
func (s *Shell) scrEnv(o *scrOverlay) pages.Env {
	return pages.Env{
		Theme: &o.th, Market: s.cfg.Market, OpenURL: s.cfg.OpenURL, Now: s.cfg.Now, Wake: s.cfg.Wake,
		// A row's click: the active chart's symbol, with the layout's symbol sync, and the panel stays (32.5).
		Open:   s.ShowSymbol,
		Notify: func(text string) { s.host.Toast(text, kit.Info) },
		View:   s.cfg.State.View,
		Update: func(fn func(*state.State)) { s.cfg.State.Update(Origin, fn) },
		Go: func(addr string) {
			if pages.Clean(addr) == pages.ChartAddr {
				s.closeOverlay()
				return
			}
			// Another screener is shown here, in the panel; any other page is a page.
			if pg := screener.New(s.scrEnv(o), addr, s.scrOptions(o)); pg != nil {
				if o.next != nil {
					o.next.Close()
				}
				o.next = pg
				s.cfg.Wake()
				return
			}
			s.openPage(addr)
		},
	}
}

func (s *Shell) scrOptions(o *scrOverlay) screener.Options {
	return screener.Options{Compact: true, Current: o.current, Focus: &s.focus, Settings: s.openDataSettings}
}

// layoutScreeners draws the overlay's screener: the stock screener when the panel opens.
func (s *Shell) layoutScreeners(gtx layout.Context) layout.Dimensions {
	o := s.scrState()
	o.th = *s.th
	o.sym = func() string { return s.shown.Symbol }
	if o.next != nil {
		if o.pg != nil {
			o.pg.Close()
		}
		o.pg, o.next = o.next, nil
	}
	if o.pg == nil {
		o.pg = screener.New(s.scrEnv(o), scrPages[0].addr, s.scrOptions(o))
	}
	return o.pg.Layout(gtx)
}
