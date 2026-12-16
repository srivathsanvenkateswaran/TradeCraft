package shell

import (
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages/newsflow"
)

// News Flow is a page (internal/desktop/pages/newsflow): a tab of the desktop's window, an address in the
// browser. The details' "More news" opens it with the chart's symbol's headlines, and the main menu has a
// row for the page as it is (P: tradingview.com reaches it from its site's menus, which the app doesn't have).

// newsFlowOf is News Flow's address with symbol's headlines.
func newsFlowOf(symbol string) string { return newsflow.Addr(symbol) }

func init() {
	addMenuRow(MenuMain, menuRow{ID: "newsflow", Order: 68, Group: 3,
		Row: func(s *Shell, _ menuCtx) (kit.MenuItem, bool) {
			return kit.MenuItem{Label: "News Flow"}, s.hasMarket() && s.cfg.OpenPage != nil
		},
		Act: func(s *Shell, _ menuCtx) { s.openPage(newsflow.Prefix) },
	})
}
