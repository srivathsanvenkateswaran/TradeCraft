package state

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Round trips of stage 4's state with today's browser version (web/js), as stage3_test.go has them for stage
// 3. The app writes testdata/stage4-app.json here, with every key stage 4 added beside stage 3's layouts, a
// layout's draft, its replay and its drawings; web/test/stage4-roundtrip.test.mjs opens it with the
// browser's code, changes a chart and a list as a visitor would, and writes what the browser's saver sent to
// testdata/stage4-from-browser.json; the test below gives that to the store as the server does.
//
// TRADECRAFT_UPDATE_FIXTURES=1 writes the app's file again, and the node test the browser's.

// stage4Source is the state the app's file is written from.
const stage4Source = `{
	"watchlists": {"Main": ["###TECH", "NASDAQ:AAPL", "NASDAQ:MSFT", "###CRYPTO", "BINANCE:BTCUSDT"], "Swing": ["NYSE:IBM"]},
	"activeWatchlist": "Main",
	"watchlistFlags": {"red": ["NASDAQ:AAPL"], "green": ["BINANCE:BTCUSDT", "NYSE:IBM"], "purple": []},
	"screens": {
		"s1": {"name": "Big caps", "market": "us", "filters": [{"field": "marketCap", "op": ">", "value": 1e11}], "columns": ["close", "change", "marketCap"], "sort": "marketCap", "desc": true},
		"s2": {"name": "Oversold", "market": "crypto", "filters": [{"field": "rsi", "op": "<", "value": 30}]}
	},
	"strategies": {
		"My cross": {"indicators": {"fast": {"id": "ema", "params": {"length": 9}}, "slow": {"id": "ema", "params": {"length": 21}}},
			"entryLong": [{"left": "fast", "op": "crossesAbove", "right": "slow"}], "exitLong": [{"left": "fast", "op": "crossesBelow", "right": "slow"}],
			"capital": 10000, "sizePct": 100, "feePct": 0.1}
	},
	"paper": {
		"initial": 100000, "cash": 98049.5, "feePct": 0, "rev": 7,
		"positions": {"NASDAQ:AAPL": {"qty": 10, "avg": 195.05}},
		"orders": [{"id": "o1", "cid": "c1abcdefgh", "symbol": "NASDAQ:MSFT", "side": "buy", "type": "limit", "qty": 2, "price": 400, "tp": 450, "sl": 380, "at": 1765360000000}],
		"history": [{"id": "x1", "symbol": "NASDAQ:AAPL", "side": "buy", "qty": 10, "price": 195.05, "at": 1765350000000}]
	},
	"replayPaper": {"initial": 100000, "cash": 100000, "feePct": 0, "positions": {}, "orders": [], "history": []},
	"drawings": {"BINANCE:BTCUSDT": [{"id": "g1", "type": "hline", "points": [{"time": 1700000000, "price": 42000}]}]},
	"settings": {
		"theme": "dark", "drawingsSync": "global", "autosave": false,
		"trading": {"buySell": true, "oneClick": false, "execSound": "Chime", "positions": true, "pnlPositions": "money"},
		"alerts": {"lines": true, "lineColor": "#ff9800", "volume": 60, "hideToasts": false},
		"events": {"economic": true, "onlyFuture": false, "breaks": true, "earnings": true, "dividends": true, "splits": true, "news": true},
		"extendedHours": true, "adjust": true, "barStoreGB": 3, "favIndicators": ["rsi", "fin:eps"]
	},
	"layoutId": "main",
	"layouts": {
		"main": {
			"name": "Main", "layout": "2h", "active": 0,
			"panes": [
				{"symbol": "NASDAQ:AAPL", "tf": "1D", "type": "candles", "indicators": [{"uid": "e1", "id": "ema", "params": {"length": 50}}]},
				{"symbol": "BINANCE:BTCUSDT", "tf": "1h", "type": "candles", "indicators": []}
			],
			"drawings": {"NASDAQ:AAPL": [{"id": "l1", "type": "hline", "points": [{"time": 1700000000, "price": 190.5}]}]},
			"replay": {"at": 1700000000, "step": "1h", "mode": "all", "chart": 1, "playing": false},
			"draft": {
				"layout": "2h", "active": 0,
				"drawings": {"NASDAQ:AAPL": [{"id": "l1", "type": "hline", "points": [{"time": 1700000000, "price": 190.5}]}]},
				"panes": [
					{"symbol": "NASDAQ:AAPL", "tf": "1D", "type": "candles", "indicators": [
						{"uid": "e1", "id": "ema", "params": {"length": 50}},
						{"uid": "f1", "id": "fin:eps", "params": {"period": "FQ"}},
						{"uid": "b1", "id": "strategy:My cross", "params": {"indicators": {"fast": {"id": "ema", "params": {"length": 9}}, "slow": {"id": "ema", "params": {"length": 21}}},
							"entryLong": [{"left": "fast", "op": "crossesAbove", "right": "slow"}], "exitLong": [{"left": "fast", "op": "crossesBelow", "right": "slow"}]}}
					]},
					{"symbol": "BINANCE:BTCUSDT", "tf": "1h", "type": "candles", "indicators": [{"uid": "r1", "id": "rsi", "params": {"length": 14}}]}
				]
			},
			"opened": 1765360000000
		},
		"other": {"name": "Other", "layout": "1", "panes": [{"symbol": "NYSE:IBM", "tf": "1W", "type": "line", "indicators": []}], "opened": 1765300000000}
	}
}`

// stage4App is the state.json the app writes from stage4Source with "main" open, the mirror its draft's.
func stage4App(t *testing.T) []byte {
	t.Helper()
	s, err := Parse([]byte(stage4Source))
	if err != nil {
		t.Fatal(err)
	}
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

// The app's file is what it writes today: a change of the state's writer shows here, and the node test is to
// be run on the new file.
func TestTheStage4FixtureIsTheAppsWrite(t *testing.T) {
	path := filepath.Join("testdata", "stage4-app.json")
	want := stage4App(t)
	if os.Getenv("TRADECRAFT_UPDATE_FIXTURES") == "1" {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s isn't what the app writes (%v); TRADECRAFT_UPDATE_FIXTURES=1 writes it, and then run node --test web/test/stage4-roundtrip.test.mjs", path, err)
	}
}

// A state that today's browser wrote after every stage 4 patch: it changed the first chart's interval and moved
// a symbol of its list. That reaches the draft of the layout it loaded, autosave being off; the sections stay
// where they were; and every key the
// browser doesn't know is as the app wrote it: the flags, the screens, the strategies and the studies of a
// strategy and a financial figure on a chart, both paper accounts, the trading, alerts and events settings, the
// data settings, the layout's replay and drawings, the other layout.
func TestTheAppReadsTheBrowsersState(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "stage4-from-browser.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saves map[string]browserSave
	if err := json.Unmarshal(b, &saves); err != nil {
		t.Fatal(err)
	}
	sv, ok := saves["chartAndList"]
	if !ok {
		t.Fatalf("the browser's file has no chartAndList: %v", saves)
	}
	file := stage4App(t)
	before, err := Parse(file)
	if err != nil {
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
	var after *State
	st.View(func(s *State) { after = s.Clone() })

	// By the files the store writes: what the app wrote, and what it has after the browser's save.
	was, now := marshalMap(t, before), marshalMap(t, after)
	for _, k := range []string{"watchlistFlags", "screens", "strategies", "paper", "replayPaper", "settings", "drawings", "activeWatchlist"} {
		if g, b := marshalAny(t, now[k]), marshalAny(t, was[k]); g != b {
			t.Errorf("%s: %s, was %s", k, g, b)
		}
	}
	if got := marshalAny(t, now["watchlists"]); got != `{"Main":["###TECH","NASDAQ:MSFT","###CRYPTO","BINANCE:BTCUSDT","NASDAQ:AAPL"],"Swing":["NYSE:IBM"]}` {
		t.Errorf("the lists are %s", got)
	}
	var wasLayouts, nowLayouts map[string]map[string]json.RawMessage
	json.Unmarshal(was["layouts"], &wasLayouts)
	json.Unmarshal(now["layouts"], &nowLayouts)
	for k, v := range wasLayouts["main"] {
		// Autosave is off, so the browser's edit goes to the draft, looked at below; the saved copy stays.
		if k == "draft" || k == "updated" {
			continue
		}
		if g, b := marshalAny(t, nowLayouts["main"][k]), marshalAny(t, v); g != b {
			t.Errorf("the layout's %s: %s, was %s", k, g, b)
		}
	}
	if g, b := marshalAny(t, nowLayouts["other"]), marshalAny(t, wasLayouts["other"]); g != b {
		t.Errorf("the other layout is %s, was %s", g, b)
	}
	// The layout's working copy has the browser's interval on its first chart, and its charts' studies as they
	// were: the financial figure's and the strategy's.
	l, _ := after.Layouts.Get("main")
	w := l.Working()
	old, _ := before.Layouts.Get("main")
	ow := old.Working()
	if len(w.Panes) != 2 || *w.Panes[0].TF != "15m" {
		t.Fatalf("the layout's charts: %d, the first on %v", len(w.Panes), w.Panes[0].TF)
	}
	ow.Panes[0].TF = w.Panes[0].TF
	for i := range w.Panes {
		if g, b := marshalAny(t, w.Panes[i]), marshalAny(t, ow.Panes[i]); g != b {
			t.Errorf("chart %d: %s, was %s", i+1, g, b)
		}
	}
	if *after.LayoutID != "main" || len(after.Panes) != 2 || *after.Panes[0].TF != "15m" {
		t.Errorf("the mirror is on %s with %d panes", *after.LayoutID, len(after.Panes))
	}
}

// marshalMap is s as the store writes it, by its top-level keys.
func marshalMap(t *testing.T, s *State) map[string]json.RawMessage {
	t.Helper()
	b, err := s.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// marshalAny is v as JSON with its object's keys sorted, for comparing. A Pane is marshalled by the store's
// own writer.
func marshalAny(t *testing.T, v any) string {
	t.Helper()
	var b []byte
	var err error
	if p, ok := v.(Pane); ok {
		s := &State{Panes: []Pane{p}}
		b, err = s.Marshal()
	} else {
		b, err = json.Marshal(v)
	}
	if err != nil {
		t.Fatal(err)
	}
	var x any
	json.Unmarshal(b, &x)
	b, _ = json.Marshal(x)
	return string(b)
}
