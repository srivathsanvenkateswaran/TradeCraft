//go:build !js

package shell

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/state"
)

// The watchlist's exit check (stage 4, PR 13): flag two rows, add a section and drag a row into it, export the
// list, upload the file as a new list, compare a row on the chart and read its details. Opened again from the
// file, everything is as it was left; the file keeps the flags and the sections where today's browser version
// reads the lists (web/test/watchlist-sections.test.mjs reads them as the page does).
func TestExitWatchlist(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, state.File), []byte(twoLists), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := &fakeFiles{}
	m := newDetailsMarket()
	config := func(_ *fakeData, cfg *Config) {
		cfg.Files, cfg.Market = files, m
		cfg.OpenURL = func(string) {}
	}
	ts := openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, config)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleDetails(t)

	// Two flags: ETHUSDT and AAPL selected with ⌘, then ⌥↵.
	for _, tk := range []string{"ETHUSDT", "AAPL"} {
		r := ts.rowOf(t, tk)
		ts.w.ClickWith(float32(r.Min.X+40), float32(r.Min.Y+10), key.ModCommand) // the tests' shell is on a Mac (GOOS darwin): ⌘
		ts.w.Frame()
	}
	ts.w.Press(key.NameReturn, key.ModAlt)
	ts.w.Frame()
	if got := ts.wlFlagsOf("red"); !slices.Equal(got, []string{"BINANCE:ETHUSDT", "US:AAPL"}) {
		t.Fatalf("red has %q", got)
	}

	// A section after ETHUSDT, and BTCUSDT dragged into it, under AAPL.
	ts.rightClickWatchRow(1)
	ts.wlPickRowMenu(t, "Add section…", "")
	ts.w.Type("Majors")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	from, to := ts.rowOf(t, "BTCUSDT"), ts.rowOf(t, "AAPL")
	ts.w.Drag(float32(from.Min.X+40), float32(from.Min.Y+15), float32(to.Min.X+40), float32(to.Max.Y-5), 8)
	ts.w.Frame()
	main := []string{"BINANCE:ETHUSDT", "###Majors", "US:AAPL", "BINANCE:BTCUSDT"}
	if got := ts.listOf("Main"); !slices.Equal(got, main) {
		t.Fatalf("Main is %q, want %q", got, main)
	}

	// Export, then upload what was written as a new list.
	ts.wlPickListMenu(t, "Export list…")
	deadline := time.Now().Add(5 * time.Second)
	for name, _ := files.last(); name == "" && time.Now().Before(deadline); name, _ = files.last() {
		time.Sleep(5 * time.Millisecond)
	}
	name, data := files.last()
	if name != "Main.txt" {
		t.Fatalf("exported %q", name)
	}
	files.open = func([]string) (string, []byte, error) { return "Main copy.txt", data, nil }
	ts.wlPickListMenu(t, "Upload list…")
	ts.wlSettleImport(t)
	if got := ts.listOf("Main copy"); !slices.Equal(got, main) {
		t.Fatalf("the upload is %q", got)
	}

	// AAPL on the chart with its details, and BTCUSDT compared on it.
	ts.showList("Main")
	ts.w.Frame()
	ts.setSymbol("US:AAPL")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleDetails(t)
	ts.detailsText(t, "Apple Inc. · NASDAQ")
	ts.rightClickWatchRow(3) // BTCUSDT, the last row under the section's heading
	ts.wlPickRowMenu(t, "Add BTCUSDT to compare", "")
	if !slices.Contains(ts.cur().shown.Compares, "BINANCE:BTCUSDT") {
		t.Fatalf("the chart compares %q", ts.cur().shown.Compares)
	}

	// Opened again from the file.
	ts.Close()
	store.Close()
	b, err := os.ReadFile(filepath.Join(dir, state.File))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Watchlists map[string][]string `json:"watchlists"`
		Flags      map[string][]string `json:"watchlistFlags"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(file.Watchlists["Main"], main) || !slices.Equal(file.Flags["red"], []string{"BINANCE:ETHUSDT", "US:AAPL"}) {
		t.Errorf("the file has %v and %v", file.Watchlists, file.Flags)
	}
	store2, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store2.Close() })
	again := openShellOn(t, store2, &memPrefs{}, image.Pt(1280, 800), 1, config)
	waitForLoad(t, again.Shell, again.w, again.data)
	again.settleDetails(t)
	if got := again.tickers(); !slices.Equal(got, []string{"ETHUSDT", "AAPL", "BTCUSDT"}) {
		t.Errorf("the rows are %q", got)
	}
	if n := again.wlFlagMarks("Red flag"); n != 2 {
		t.Errorf("%d rows have a red flag", n)
	}
	if _, ok := findIn(again.w, again.rowsRect(), "MAJORS"); !ok {
		t.Error("the section's heading is gone")
	}
	if !slices.Contains(again.cur().shown.Compares, "BINANCE:BTCUSDT") || again.cur().shown.Symbol != "US:AAPL" {
		t.Errorf("the chart is %s comparing %q", again.cur().shown.Symbol, again.cur().shown.Compares)
	}
	again.detailsText(t, "Apple Inc. · NASDAQ")
}
