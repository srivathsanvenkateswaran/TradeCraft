package main

import (
	"context"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/market"
	"tradecraft/internal/marketinfo"
	"tradecraft/internal/providers"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// Every tab's shell reads the panels' data in process, from the one Local that the server's routes serve too.
func TestTheDesktopsMarketIsLocal(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	srv := server.New(server.Config{Web: fstest.MapFS{}})
	alerts.Default().Stop()
	t.Cleanup(func() { srv.State().Close() })
	d := &desktop{srv: srv}
	first, second := d.market().(hostMarket), d.market().(hostMarket)
	if _, ok := first.Source.(*marketinfo.Local); !ok {
		t.Fatalf("the desktop's market is %T", first.Source)
	}
	if first.Source != second.Source || first.Source != srv.Market() {
		t.Error("two tabs, or a tab and the server, read different markets")
	}
}

// screenOnly is a market whose screen asks the fill for a symbol, as the screener does for one the store lacks.
type screenOnly struct{ market.Source }

func (screenOnly) Screen(ctx context.Context, q market.ScreenQuery) (market.ScreenPage, error) {
	providers.Want(ctx, "US:XOM", "screener")
	return market.ScreenPage{}, nil
}

// The desktop's screens are the host's: the symbols they lack are filled in the background.
func TestTheDesktopsScreensAreTheHosts(t *testing.T) {
	w := &wantList{}
	providers.SetFiller(w)
	defer providers.SetFiller(nil)
	if _, err := hostSide(screenOnly{}).Screen(context.Background(), market.ScreenQuery{Market: "us"}); err != nil {
		t.Fatal(err)
	}
	if len(w.list) != 1 || w.list[0] != "XOM screener" {
		t.Fatalf("wanted %v", w.list)
	}
}
