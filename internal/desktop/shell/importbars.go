package shell

import (
	"context"

	"tradecraft/internal/desktop/kit"
)

// Import bars: the main menu's "Import bars (CSV)…", TradeCraft's own (overview, decision 34). The user
// picks a CSV file of bars, the binary's import makes it a symbol of its own, CSV:<NAME>, and the active
// chart shows it. What a file may hold is the import's to say: its error is shown as it is.

func init() {
	addMenuRow(MenuMain, menuRow{ID: "importbars", Order: 72, Group: 3,
		Row: func(s *Shell, _ menuCtx) (kit.MenuItem, bool) {
			return kit.MenuItem{Label: "Import bars (CSV)…"}, s.hasFiles() && s.hasImports()
		},
		Act: func(s *Shell, _ menuCtx) { s.importBars() },
	})
}

// importBars asks for a file and charts what the import makes of it on the active chart.
func (s *Shell) importBars() {
	if !s.hasFiles() || !s.hasImports() {
		return
	}
	at := s.cur().id
	s.toolsGo(func(ctx context.Context) func(*Shell) {
		name, data, err := s.cfg.Files.Open(ctx, []string{".csv", ".txt"})
		if err != nil {
			return nil // no file was chosen
		}
		symbol, err := s.cfg.Imports.Bars(ctx, name, data)
		return func(s *Shell) {
			if err != nil {
				s.host.Toast("Couldn't import "+name+": "+err.Error(), kit.Failure)
				return
			}
			show := func() { s.setSymbol(symbol) }
			if sl := s.slotByID(at); sl == nil || !s.onSlot(sl, show) {
				show()
			}
			s.host.Toast("Imported "+name+" as "+symbol, kit.Info)
		}
	})
}
