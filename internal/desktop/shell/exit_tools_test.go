package shell

import (
	"image"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// The exit check of the chart tools (stage 4, PR 11): a drawing hidden from the object tree, the data
// window read, a custom indicator saved in the editor and added to the chart, a snapshot downloaded, the
// chart's data exported and a file of bars imported; then a shell opened on the same store shows the same,
// and the state has what today's browser version reads: the drawing's "hidden" and the indicator's entry.
func TestExitTools(t *testing.T) {
	// What this pull request registers is there, and nothing was registered twice.
	for _, id := range []string{objectTreeID, editorID} {
		if _, ok := railPages.find(id); !ok {
			t.Errorf("%s isn't a rail page", id)
		}
	}
	if _, ok := bottomTabs.find(ptqTabID); !ok {
		t.Error("PTQ isn't a bottom-panel tab")
	}
	for m, id := range map[MenuID]string{MenuChart: "objecttree", MenuLayouts: "exportdata", MenuMain: "importbars"} {
		if _, ok := menuRowsOf(m).find(id); !ok {
			t.Errorf("the %s menu has no row %s", m, id)
		}
	}
	for _, c := range registryConflicts {
		for _, mine := range []string{"objecttree", "editor", "exportdata", "importbars", "ptq", "snapshot", "charttools", "datawindow"} {
			if strings.Contains(c, `"`+mine+`"`) || strings.Contains(c, "init "+mine) {
				t.Errorf("registered twice: %s", c)
			}
		}
	}

	store, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	store.Update("test", func(st *state.State) {
		seed, err := state.Parse([]byte(treeXState()))
		if err != nil {
			t.Fatal(err)
		}
		*st = *seed
	})
	custom := &codeEdXFiles{files: map[string]string{}}
	files := &fakeFiles{open: func([]string) (string, []byte, error) {
		return "mine.csv", []byte("time,open,high,low,close,volume\n1700000000,1,2,0.5,1.5,10\n"), nil
	}}
	img, imp := &snapXImages{}, &snapXImports{}
	setup := func(_ *fakeData, c *Config) { c.Custom, c.Files, c.Images, c.Imports = custom, files, img, imp }
	ts := openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, setup)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForStudies(t, ts)

	// The tree: hide a drawing.
	ts.openObjectTree(0)
	ts.w.Frame()
	ts.w.Frame()
	ts.treeXButton(t, "drawing:A", "Hide")
	if _, drawn := ts.chart.DrawingBox("A"); drawn {
		t.Fatal("the hidden drawing is drawn")
	}
	// The data window: the last bar's values.
	ts.openObjectTree(1)
	ts.w.Frame()
	ts.w.Frame()
	if rows := dataWinXNames(ts.dataWinXRows()); len(rows) < 8 || rows[0] != "Date" || rows[3] != "Open" {
		t.Fatalf("the data window's rows are %q", rows)
	}
	// The editor: a new indicator saved and added.
	ts.openRailPage(editorID)
	ts.toolsXSettle(t)
	press(t, ts.w, "Save and add to chart")
	ts.toolsXSettle(t)
	if _, ok := custom.files["ema-ribbon-squeeze.js"]; !ok {
		t.Fatalf("the editor saved %v", custom.saved())
	}
	ts.closeOverlay()
	ts.w.Frame()
	// A snapshot, the chart's data, and a file of bars.
	ts.takeSnapshot(false)
	ts.toolsXSettle(t)
	ts.menuXRow(t, MenuLayouts, "exportdata", "Export chart data…")
	press(t, ts.w, "Export")
	ts.toolsXSettle(t)
	if len(files.names) != 2 || !strings.HasSuffix(files.names[0], ".png") || files.names[1] != "BTCUSDT-1h.csv" {
		t.Fatalf("the files saved are %q", files.names)
	}
	for name, data := range files.saved {
		for _, secret := range []string{"Downloads", "/Users/", "apiKey", "token"} {
			if strings.Contains(string(data), secret) {
				t.Errorf("%s holds %q", name, secret)
			}
		}
	}

	// What the state has: today's browser version reads the drawing's hidden, and the pane's indicator.
	if js := ts.savedJSON("BINANCE:BTCUSDT"); !strings.Contains(js, `"id":"A"`) || !strings.Contains(js, `"hidden":true`) {
		t.Errorf("the state's drawings are %s", js)
	}
	if !strings.Contains(ts.paneIndicators(t), `"ID":"custom:ema-ribbon-squeeze"`) {
		t.Errorf("the pane's indicators are %s", ts.paneIndicators(t))
	}

	// Another shell on the same store shows the same.
	again := openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, setup)
	waitForLoad(t, again.Shell, again.w, again.data)
	waitForStudies(t, again)
	again.openObjectTree(0)
	again.w.Frame()
	again.w.Frame()
	row, _ := again.treeXRow(t, "drawing:A")
	if !treeXOn(row, "hide") || !row.Dim {
		t.Errorf("after the reload the hidden drawing's row is %+v", row)
	}
	if got := strings.Join(again.treeXRows(), "\n"); !strings.Contains(got, "study:") || strings.Count(got, "study:") != 3 {
		t.Errorf("after the reload the tree is:\n%s", got)
	}
	if _, drawn := again.chart.DrawingBox("A"); drawn {
		t.Error("after the reload the hidden drawing is drawn")
	}

	// Import bars last: it changes the chart's symbol.
	ts.menuXRow(t, MenuMain, "importbars", "Import bars (CSV)…")
	ts.toolsXSettle(t)
	if imp.name != "mine.csv" || ts.shown.Symbol != "CSV:ALPACA-SPY" {
		t.Errorf("the import got %q and the chart shows %q", imp.name, ts.shown.Symbol)
	}
}
