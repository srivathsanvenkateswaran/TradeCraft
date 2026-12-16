package main

import (
	"context"

	"tradecraft/internal/market"
	"tradecraft/internal/providers"
)

// market is every panel's data for the desktop's shells: the server's own marketinfo.Local, one a process, which
// its routes serve to the browsers too. Stage 4's PR 7 puts it in the shell.Config that newShell makes.
func (d *desktop) market() market.Source { return hostSide(d.srv.Market()) }

// hostMarket is a market whose screens are the host's: the desktop app is the host itself, so the symbols its
// screens lack are filled in the background, as those of the host's pages are (providers.ForHost).
type hostMarket struct{ market.Source }

func hostSide(m market.Source) market.Source { return hostMarket{m} }

func (h hostMarket) Screen(ctx context.Context, q market.ScreenQuery) (market.ScreenPage, error) {
	return h.Source.Screen(providers.ForHost(ctx), q)
}

// marketOf is the market that data brings for the server, nil for the server's own: a test's data without a
// network has one, so that no panel or page of a test's desktop asks a real source.
func marketOf(data any) market.Source {
	if m, ok := data.(interface{ market() market.Source }); ok {
		return m.market()
	}
	return nil
}
