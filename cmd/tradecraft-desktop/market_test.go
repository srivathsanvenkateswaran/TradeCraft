package main

import (
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/marketinfo"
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
	first, second := d.market(), d.market()
	if _, ok := first.(*marketinfo.Local); !ok {
		t.Fatalf("the desktop's market is %T", first)
	}
	if first != second || first != srv.Market() {
		t.Error("two tabs, or a tab and the server, read different markets")
	}
}
