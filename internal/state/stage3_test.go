package state

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Round trips of stage 3's state with today's browser version (web/js). The app writes
// testdata/stage3-app.json and stage3-app-unknown.json here; web/test/stage3.test.mjs opens them with the
// browser's code, edits a chart and writes what the browser's saver sent to testdata/stage3-browser.json;
// the tests below give that to the store as the server does, and look at what is left.
//
// TRADECRAFT_UPDATE_FIXTURES=1 writes the app's two files again, and the node test the browser's.

// stage3Source is the state that the app's fixtures are written from: a five-chart layout with every stage 3
// field that the browser doesn't know, open, and a layout with a grid newer than this stage's.
const stage3Source = `{
	"watchlists": {"Main": ["BINANCE:BTCUSDT", "US:AAPL"]},
	"activeWatchlist": "Main",
	"drawings": {
		"BINANCE:BTCUSDT": [{"id": "g1", "type": "hline", "points": [{"time": 1700000000, "price": 42000}], "pane": "r1"}]
	},
	"settings": {"theme": "dark", "look": {"grid": "horz", "symbolLabels": true}, "drawingsSync": "global", "autosave": true},
	"layoutId": "five",
	"layouts": {
		"five": {
			"name": "Five", "layout": "2-3-l", "active": 1,
			"panes": [
				{
					"symbol": "BINANCE:BTCUSDT", "tf": "1h", "type": "candles",
					"indicators": [{"uid": "r1", "id": "rsi", "params": {"length": 14}, "styles": {"rsi": {"width": 2, "dash": "dashed"}}}],
					"compare": ["BINANCE:ETHUSDT", "US:AAPL", "US:SPY"],
					"compareOpts": {
						"BINANCE:ETHUSDT": {"scale": "percent", "color": "#3179f5", "width": 2},
						"US:AAPL": {"scale": "price", "color": "#00c853"},
						"US:SPY": {"scale": "pane", "color": "#ff9800", "hidden": true}
					},
					"heights": {"": 1, "r1": 0.4},
					"look": {"utc": false, "grid": "none"},
					"drawings": [{"id": "c1", "type": "trend", "points": [{"time": 1700000000, "price": 41000}, {"time": 1700360000, "price": 43500}]}]
				},
				{"symbol": "US:AAPL", "tf": "1D", "type": "candles", "indicators": []},
				{"symbol": "US:MSFT", "tf": "1D", "type": "line", "indicators": []},
				{"symbol": "BINANCE:ETHUSDT", "tf": "4h", "type": "candles", "indicators": [], "syncGroup": "a"},
				{"symbol": "US:SPY", "tf": "1W", "type": "bars", "indicators": [], "syncGroup": "a"}
			],
			"sync": {"symbol": false, "crosshair": true, "time": true, "dateRange": false},
			"splits": [0.5, 0.5, 0.4, 0.3, 0.3],
			"drawings": {"US:AAPL": [{"id": "l1", "type": "hline", "points": [{"time": 1700000000, "price": 190.5}]}]},
			"opened": 1765360000000
		},
		"later": {
			"name": "Later", "layout": "20c5", "active": 0,
			"panes": [
				{"symbol": "US:KO", "tf": "1D", "type": "candles", "indicators": []},
				{"symbol": "US:PEP", "tf": "1D", "type": "candles", "indicators": []},
				{"symbol": "US:XOM", "tf": "1D", "type": "candles", "indicators": []}
			],
			"opened": 1765300000000
		}
	},
	"indicatorTemplates": {"t1": {"name": "Trend", "indicators": [{"uid": "e1", "id": "ema", "params": {"length": 50}}], "symbol": "BINANCE:BTCUSDT", "tf": "1h"}},
	"drawingTemplates": {"trend": [{"id": "d1", "name": "Thick red", "color": "#f23645", "style": {"width": 3, "dash": "solid"}}]},
	"chartTemplates": {"c1": {"name": "Plain", "look": {"grid": "none", "up": "#089981"}}}
}`

// stage3App is the state.json that the app writes from stage3Source with the layout open, the mirror its.
func stage3App(t *testing.T, open string) []byte {
	t.Helper()
	s, err := Parse([]byte(stage3Source))
	if err != nil {
		t.Fatal(err)
	}
	s.LayoutID = &open
	DeriveMirror(s)
	b, err := s.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		t.Fatal(err)
	}
	return append(out.Bytes(), '\n')
}

// The app's two files are what it writes today: a change of the state's writer shows here, and the node test
// is to be run on the new files.
func TestTheStage3FixturesAreTheAppsWrite(t *testing.T) {
	for name, open := range map[string]string{"stage3-app.json": "five", "stage3-app-unknown.json": "later"} {
		path := filepath.Join("testdata", name)
		want := stage3App(t, open)
		if os.Getenv("TRADECRAFT_UPDATE_FIXTURES") == "1" {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s isn't what the app writes (%v); TRADECRAFT_UPDATE_FIXTURES=1 writes it, and then run node --test web/test/stage3.test.mjs", path, err)
		}
	}
}

// browserSave is one PATCH that the browser's saver sent: its header naming the layout, and its body.
type browserSave struct {
	Headers map[string]string          `json:"headers"`
	Body    map[string]json.RawMessage `json:"body"`
}

// afterTheBrowser opens a store on the app's file, gives it the browser's save of that name as PATCH
// /api/state does, and returns the state before and after.
func afterTheBrowser(t *testing.T, app, save string) (before, after *State) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "stage3-browser.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saves map[string]browserSave
	if err := json.Unmarshal(b, &saves); err != nil {
		t.Fatal(err)
	}
	sv, ok := saves[save]
	if !ok {
		t.Fatalf("the browser's file has no %q", save)
	}
	file, err := os.ReadFile(filepath.Join("testdata", app))
	if err != nil {
		t.Fatal(err)
	}
	if before, err = Parse(file); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, File), file, 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.PatchFrom("http:page", sv.Headers["X-TradeCraft-Layout"], sv.Body); err != nil {
		t.Fatal(err)
	}
	st.View(func(s *State) { after = s.Clone() })
	return before, after
}

// jsonOf is v as JSON, for comparing.
func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The browser's edit of a chart is the open layout's working copy, and nothing else of it changes.
func TestTheAppReadsTheBrowsersSave(t *testing.T) {
	before, after := afterTheBrowser(t, "stage3-app.json", "fiveCharts")
	l, _ := after.Layouts.Get("five")
	w := l.Working()
	if got := *w.Panes[0].TF; got != "15m" {
		t.Errorf("the first chart is on %s, want the browser's 15m", got)
	}
	was, _ := before.Layouts.Get("five")
	for i := 1; i < 5; i++ {
		if g, b := jsonOf(t, w.Panes[i]), jsonOf(t, was.Panes[i]); g != b {
			t.Errorf("chart %d: %s, was %s", i+1, g, b)
		}
	}
	if *after.LayoutID != "five" || *after.Layout != "2-3-l" || len(after.Panes) != 5 || *after.Panes[0].TF != "15m" {
		t.Errorf("the mirror is %s with %d panes", *after.Layout, len(after.Panes))
	}
}

// A layout of five charts, which the browser draws in its grid of six: its grid and all five charts stay.
func TestTheBrowserOnAFiveChartLayout(t *testing.T) {
	_, after := afterTheBrowser(t, "stage3-app.json", "fiveCharts")
	l, _ := after.Layouts.Get("five")
	w := l.Working()
	if *w.Grid != "2-3-l" || len(w.Panes) != 5 || *w.Active != 1 {
		t.Errorf("the layout is %s with %d charts, the active %d", *w.Grid, len(w.Panes), *w.Active)
	}
}

// A grid newer than this stage's: the browser knows no count for it and shows one chart, so its save is of the
// first chart only. That goes to the layout it loaded, through the header, and the charts beyond the first are
// kept, where the plan of stage 3 expected them dropped: the browser sends what it changed of the charts it shows.
func TestTheBrowserOnAnUnknownGrid(t *testing.T) {
	before, after := afterTheBrowser(t, "stage3-app-unknown.json", "unknownGrid")
	l, _ := after.Layouts.Get("later")
	w := l.Working()
	was, _ := before.Layouts.Get("later")
	if *w.Grid != "20c5" || len(w.Panes) != 3 || *w.Panes[0].TF != "1W" {
		t.Fatalf("the layout is %s with %d charts", *w.Grid, len(w.Panes))
	}
	for i := 1; i < 3; i++ {
		if g, b := jsonOf(t, w.Panes[i]), jsonOf(t, was.Panes[i]); g != b {
			t.Errorf("chart %d: %s, was %s", i+1, g, b)
		}
	}
	five, _ := after.Layouts.Get("five")
	wasFive, _ := before.Layouts.Get("five")
	if jsonOf(t, five) != jsonOf(t, wasFive) {
		t.Error("the other layout changed")
	}
}

// The templates are no key of the browser's, and come back from its save as they were.
func TestTemplatesSurviveTheBrowser(t *testing.T) {
	for app, save := range map[string]string{"stage3-app.json": "fiveCharts", "stage3-app-unknown.json": "unknownGrid"} {
		before, after := afterTheBrowser(t, app, save)
		for _, k := range []string{"indicatorTemplates", "drawingTemplates", "chartTemplates"} {
			if g, b := jsonOf(t, topKey(t, after, k)), jsonOf(t, topKey(t, before, k)); g != b || b == "null" {
				t.Errorf("%s: %s is %s, was %s", save, k, g, b)
			}
		}
	}
}

// topKey is the state's top-level member k, as it marshals.
func topKey(t *testing.T, s *State, k string) json.RawMessage {
	t.Helper()
	b, err := s.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m[k]
}

// The layout's synced drawings, and a chart's own, which the browser doesn't show, come back as they were.
func TestLayoutAndChartDrawingsSurviveTheBrowser(t *testing.T) {
	before, after := afterTheBrowser(t, "stage3-app.json", "fiveCharts")
	l, _ := after.Layouts.Get("five")
	was, _ := before.Layouts.Get("five")
	if g, b := jsonOf(t, l.Working().Drawings), jsonOf(t, was.Drawings); g != b || b == "null" {
		t.Errorf("the layout's drawings are %s, were %s", g, b)
	}
	if g, b := jsonOf(t, l.Working().Panes[0].Drawings), jsonOf(t, was.Panes[0].Drawings); g != b || b == "null" {
		t.Errorf("the chart's drawings are %s, were %s", g, b)
	}
}

// A pane's heights by owner, its look.utc, and a global drawing's pane come back from the browser's save as
// they were.
func TestPaneHeightsZoneAndPaneDrawingsSurviveTheBrowser(t *testing.T) {
	before, after := afterTheBrowser(t, "stage3-app.json", "fiveCharts")
	l, _ := after.Layouts.Get("five")
	was, _ := before.Layouts.Get("five")
	p, wp := l.Working().Panes[0], was.Panes[0]
	if g, b := jsonOf(t, p.Heights), jsonOf(t, wp.Heights); g != b || b == "null" {
		t.Errorf("heights %s, were %s", g, b)
	}
	if g, b := jsonOf(t, p.Look), jsonOf(t, wp.Look); g != b || b == "null" {
		t.Errorf("look %s, was %s", g, b)
	}
	if g, b := jsonOf(t, topKey(t, after, "drawings")), jsonOf(t, topKey(t, before, "drawings")); g != b || !bytes.Contains([]byte(b), []byte(`"pane":"r1"`)) {
		t.Errorf("the global drawings are %s, were %s", g, b)
	}
}
