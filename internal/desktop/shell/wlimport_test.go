package shell

import (
	"errors"
	"image"
	"slices"
	"strings"
	"testing"
	"time"
)

// wlFileShell is a shell on stateJSON whose files are f, and whose data resolves TradingView's ids by resolve.
func wlFileShell(t *testing.T, stateJSON string, f *fakeFiles, resolve func(string) (string, error)) *testShell {
	t.Helper()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(d *fakeData, cfg *Config) {
		cfg.Files = f
		d.resolve = resolve
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts
}

// wlPickListMenu picks the list menu's row called label.
func (ts *testShell) wlPickListMenu(t *testing.T, label string) {
	t.Helper()
	ts.toggleWatchMenu()
	ts.w.Frame()
	i := slices.Index(ts.menuLabels(), label)
	if i < 0 {
		t.Fatalf("the list menu is %q", ts.menuLabels())
	}
	ts.watchlist.menu.Close(&ts.host)
	ts.watchlist.woven.pick(i)
	ts.w.Frame()
}

// wlSettleImport lays out frames until the import's lookups are done and taken.
func (ts *testShell) wlSettleImport(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for ts.watchlist.imports.busy() {
		if time.Now().After(deadline) {
			t.Fatal("the import didn't end")
		}
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Millisecond):
		}
		ts.w.Frame()
	}
	ts.w.Frame()
}

// tvResolve resolves TradingView's NASDAQ and BINANCE ids, and nothing else.
func tvResolve(raw string) (string, error) {
	switch {
	case strings.HasPrefix(raw, "NASDAQ:"):
		return "US:" + strings.TrimPrefix(raw, "NASDAQ:"), nil
	case strings.HasPrefix(raw, "BINANCE:"):
		return raw, nil
	}
	return "", errors.New("no such symbol: " + raw)
}

// Upload list… makes a new list named after the file, with its sections, and shows it (P until TM2).
func TestUploadListMakesANewList(t *testing.T) {
	f := &fakeFiles{open: func(exts []string) (string, []byte, error) {
		if !slices.Contains(exts, ".txt") {
			t.Errorf("the dialog asks for %q", exts)
		}
		return "Tech picks.txt", []byte("###TECH,NASDAQ:AAPL,NASDAQ:NVDA,###CRYPTO,BINANCE:BTCUSDT"), nil
	}}
	ts := wlFileShell(t, twoLists, f, tvResolve)
	n := wlCountUpdates(t, ts, "watchlists")
	ts.wlPickListMenu(t, "Upload list…")
	ts.wlSettleImport(t)
	want := []string{"###TECH", "US:AAPL", "US:NVDA", "###CRYPTO", "BINANCE:BTCUSDT"}
	if got := ts.listOf("Tech picks"); !slices.Equal(got, want) {
		t.Fatalf("the new list is %q, want %q", got, want)
	}
	if active, _ := ts.activeAndAll(); active != "Tech picks" {
		t.Errorf("the active list is %q", active)
	}
	if *n != 1 {
		t.Errorf("%d changes, want 1", *n)
	}
	// Again: the name is taken, and the new list gets a number.
	ts.wlPickListMenu(t, "Upload list…")
	ts.wlSettleImport(t)
	if !slices.Contains(ts.listNames(), "Tech picks 2") {
		t.Errorf("the lists are %q", ts.listNames())
	}
}

// Symbols TradeCraft can't resolve are kept as they were written, and the import says how many.
func TestUnresolvedImportsAreKept(t *testing.T) {
	f := &fakeFiles{open: func([]string) (string, []byte, error) {
		return "Macro.txt", []byte("TVC:DXY,NASDAQ:AAPL,ECONOMICS:USGDP"), nil
	}}
	ts := wlFileShell(t, twoLists, f, tvResolve)
	ts.wlPickListMenu(t, "Upload list…")
	ts.wlSettleImport(t)
	if got := ts.listOf("Macro"); !slices.Equal(got, []string{"TVC:DXY", "US:AAPL", "ECONOMICS:USGDP"}) {
		t.Errorf("the list is %q", got)
	}
	if _, ok := ts.w.Find(wlImportedMany(3, 2)); !ok {
		t.Errorf("no toast says %q", wlImportedMany(3, 2))
	}
}

// Export list… writes the list on screen in TradingView's format, named after it.
func TestExportListWritesTheFile(t *testing.T) {
	f := &fakeFiles{}
	ts := wlFileShell(t, wlSectioned, f, nil)
	ts.wlPickListMenu(t, "Export list…")
	deadline := time.Now().Add(5 * time.Second)
	for {
		if name, _ := f.last(); name != "" || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	name, data := f.last()
	if name != "Main.txt" || string(data) != "US:SPY,###TECH,US:AAPL,US:NVDA,###CRYPTO,BINANCE:BTCUSDT,BINANCE:ETHUSDT" {
		t.Errorf("saved %q: %q", name, data)
	}
}
