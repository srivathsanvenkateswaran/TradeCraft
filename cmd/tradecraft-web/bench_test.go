//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"strings"
	"syscall/js"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/webclient"
)

// asked is a fakeServer that writes down what it is asked for, as a real TradeCraft with the user's state.
type asked struct {
	fakeServer
	paths *[]string
}

func (a asked) Do(ctx context.Context, r webclient.Request) (int, []byte, error) {
	*a.paths = append(*a.paths, r.Method+" "+r.Path)
	if strings.HasPrefix(r.Path, "/api/candles?limit=5&") {
		return a.fakeServer.Do(ctx, webclient.Request{Method: "GET", Path: "/last bars"})
	}
	return a.fakeServer.Do(ctx, r)
}

// userServer has a user's state, the fixture's bars and webbench's custom indicator. The server plays Binance for
// BINANCE:BTCUSDT, whose provider is what makes the page open a live feed.
func userServer(t *testing.T) fakeServer {
	t.Helper()
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	candles, err := json.Marshal(series.Chart{Symbol: "BINANCE:BTCUSDT", Tf: fixture.Tf, Provider: "Binance", Candles: bars})
	if err != nil {
		t.Fatal(err)
	}
	last, err := json.Marshal(series.Chart{Symbol: "BINANCE:BTCUSDT", Tf: fixture.Tf, Provider: "Binance", Candles: bars[len(bars)-5:]})
	if err != nil {
		t.Fatal(err)
	}
	values := strings.TrimSuffix(strings.Repeat("50000,", len(bars)), ",")
	return fakeServer{
		"GET /api/health":              `{"dataDirId":"abc","dataDir":"/data","drawingsBySymbol":true,"drawingsRev":true,"layoutsById":true,"stateChanges":true,"patchNumbers":true}`,
		"GET /api/state":               `{"panes":[{"symbol":"US:AAPL","tf":"1D"}],"settings":{"theme":"light"}}`,
		"GET /api/candles":             string(candles),
		"GET /last bars":               string(last), // what a poll gets
		"GET /api/indicators/custom":   `[{"id":"custom:webbench","name":"webbench","overlay":true,"outputs":[{"key":"value"}]}]`,
		"POST /api/indicators/compute": `{"value":[` + values + `]}`,
	}
}

// measure runs the page with ?bench=mode on srv, in Gio's own window over the fake browser at 1280 by 800,
// until it has a result. It returns that and the requests that reached the server. It changes the state after
// it, as a user could.
func measure(t *testing.T, mode string, srv fakeServer) (result map[string]any, paths []string) {
	t.Helper()
	wasPan, wasWait, wasIdle := panFor, idleWait, idleFor
	t.Cleanup(func() { panFor, idleWait, idleFor = wasPan, wasWait, wasIdle })
	// The wait is longer than it takes to the feed's first poll, which draws a frame.
	panFor, idleWait, idleFor = 300*time.Millisecond, 4*time.Second, 2500*time.Millisecond
	if mode == "pan-custom" {
		panFor = liveEvery + 1500*time.Millisecond // one live bar, and its run
	}
	js.Global().Delete("tcBench")

	browser := js.Global().Call("eval", fakeBrowser)
	defer browser.Call("close")
	js.Global().Get("location").Set("origin", "http://x:1")
	doc := js.Global().Get("document")
	size := js.FuncOf(func(js.Value, []js.Value) any { return map[string]any{"width": 1280, "height": 800} })
	doc.Get("constructor").Get("prototype").Set("getBoundingClientRect", size)
	w := new(app.Window)
	w.Option(app.CustomRenderer(true)) // no WebGL
	client := &webclient.Client{Fetch: asked{srv, &paths}, Dial: dial}
	query := "?bench=" + mode + "&symbol=US%3AKO"
	m := newMeasurement(query, client, w.Invalidate)
	if m == nil {
		t.Fatalf("%s isn't a measurement", query)
	}
	sh, st := open(client, "darwin", "/app", query, nil, w.Invalidate)
	if err := st.LoadErr(); err != nil {
		t.Fatal(err)
	}
	go drawFrames(w, sh, m, nil, func() {})
	for deadline := time.Now().Add(20 * time.Second); js.Global().Get("tcBench").IsUndefined(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no result after %d frames, %d of them moved", m.frames, m.pan.Result().Frames)
		}
	}
	if got := doc.Get("title").String(); !strings.HasPrefix(got, "{") || !strings.Contains(got, `"bench":"`+mode+`"`) {
		t.Errorf("the title is %q", got)
	}
	if d := sh.Chart().Data(); d != nil && (d.Symbol != "BINANCE:BTCUSDT" || d.Tf != fixture.Tf) { // the symbol the bench state names
		t.Errorf("the chart is %s on %s", d.Symbol, d.Tf)
	}
	st.Update(shell.Origin, func(s *state.State) { s.Panes = nil })
	st.Save()
	st.Leave()
	sh.Close()
	time.Sleep(20 * time.Millisecond) // the save's goroutine
	if err := json.Unmarshal([]byte(js.Global().Get("JSON").Call("stringify", js.Global().Get("tcBench")).String()), &result); err != nil {
		t.Fatal(err)
	}
	if result["bench"] != mode || result["memoryMB"].(float64) <= 0 || result["clockMs"].(float64) <= 0 {
		t.Errorf("the result is %v", result)
	}
	return result, paths
}

// resultNumber is a number of a result, with the name of what is in it, such as "interval.p50".
func resultNumber(t *testing.T, result map[string]any, name string) float64 {
	t.Helper()
	var v any = result
	for part := range strings.SplitSeq(name, ".") {
		m, _ := v.(map[string]any)
		v = m[part]
	}
	n, ok := v.(float64)
	if !ok {
		t.Errorf("no %s in %v", name, result)
	}
	return n
}

// Every measurement has its result on a server with a user's state, which it neither shows nor changes: what
// reaches the server only reads, and nothing is kept in the browser.
func TestMeasurements(t *testing.T) {
	kept := fakeStorage(t)
	fakeEntries(t, map[string]any{
		"tc-first-chart":          map[string]any{"startTime": 1234.5},
		"http://x:1/app/app.wasm": map[string]any{"startTime": 5, "responseEnd": 321, "transferSize": 300},
	})
	srv := userServer(t)
	for _, tc := range []struct {
		mode  string
		above map[string]float64 // what is more than this
		is    map[string]float64
	}{
		{"load", nil, map[string]float64{"bars": 50000, "firstChartMs": 1234.5, "programMs": 321, "programBytes": 300}},
		{"idle", nil, map[string]float64{"seconds": 2.5}}, // its frames are below
		{"pan", map[string]float64{"frames": 3, "fps": 1, "interval.p50": 0, "interval.max": 0, "visible": 1250, "build.p99": 0, "frame.p99": 0}, map[string]float64{"bars": 50000}},
		{"pan-indicators", map[string]float64{"frames": 3, "visible": 1250}, map[string]float64{"bars": 50000}},
		{"pan-custom", map[string]float64{"frames": 3, "visible": 1250}, map[string]float64{"runs": 1}},
		{"decode", map[string]float64{"firstMs": 0, "decode.p50": 0, "bytes": 2e6}, map[string]float64{"bars": 50000}},
		{"state", map[string]float64{"updateMs": 0, "update.p50": 0}, map[string]float64{"drawings": 5000}},
		{"pan-drawings", map[string]float64{"frames": 3, "visible": 1250}, map[string]float64{"drawings": 200}},
		{"idle-drawings", nil, map[string]float64{"seconds": 2.5, "drawings": 200}},
		{"memory-drawings", nil, map[string]float64{"seconds": 2.5, "drawings": 1000}},
		// Stage 3's grids: four charts with one of them panning, and 16 loading and then idle. A quarter of the
		// page holds about 700 of the 1,280 bars that the pan asks for, at the closest spacing.
		{"pan-grid", map[string]float64{"frames": 3, "visible": 600}, map[string]float64{"charts": 4}},
		{"load-grid", map[string]float64{"lastChartMs": 0}, map[string]float64{"charts": 16}},
		{"idle-grid", nil, map[string]float64{"seconds": 2.5, "charts": 16}},
		// Stage 4's backtest: the strategy on the chart runs in the page, and frames are drawn meanwhile.
		{"backtest", map[string]float64{"backtestMs": 0, "trades": 10, "framesMeanwhile": 0}, map[string]float64{"bars": 50000}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			result, paths := measure(t, tc.mode, srv)
			for name, least := range tc.above {
				if got := resultNumber(t, result, name); got <= least {
					t.Errorf("%s is %v, at most %v", name, got, least)
				}
			}
			for name, want := range tc.is {
				if got := resultNumber(t, result, name); got != want {
					t.Errorf("%s is %v, want %v", name, got, want)
				}
			}
			// The bottom bar's clock may change its minute meanwhile. One with seconds draws two frames or more.
			if n := result["frames"]; tc.mode == "idle" && n != 0. && n != 1. {
				t.Errorf("%v frames without input", n)
			}
			loaded := false
			// A grid's charts have 3,000 bars each, and each its own slice of the fixture (webbench).
			n, _ := result["charts"].(float64)
			charts, slices := int(n), map[string]bool{}
			for _, p := range paths {
				loaded = loaded || p == "GET /api/candles?limit=50000&symbol=BINANCE%3ABTCUSDT&tf=1h" && charts == 0
				if rest, ok := strings.CutPrefix(p, "GET /api/candles?limit=3000&symbol=BINANCE%3ABTCUSDT"); ok && charts > 0 {
					slices[rest] = true
				}
				if !strings.HasPrefix(p, "GET ") && p != "POST /api/indicators/compute" || strings.Contains(p, "quotes") {
					t.Errorf("the server was asked %s", p)
				}
			}
			if charts > 0 {
				loaded = len(slices) == charts
			}
			if !loaded {
				t.Errorf("the chart's bars weren't asked for: %q", paths)
			}
		})
	}
	if n := kept(); n != 0 {
		t.Errorf("%d values were kept in the browser", n)
	}
}

// fakeEntries gives the page the browser's performance entries, by their names.
func fakeEntries(t *testing.T, entries map[string]any) {
	t.Helper()
	of := js.ValueOf(entries)
	perf := js.Global().Get("performance")
	perf.Set("getEntriesByName", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if e := of.Get(args[0].String()); e.Truthy() {
			return []any{e}
		}
		return []any{}
	})) // on the object, in front of Node's own
	t.Cleanup(func() { perf.Delete("getEntriesByName") })
}

// fakeStorage gives the page a localStorage, and says how often something was put into it.
func fakeStorage(t *testing.T) (kept func() int) {
	t.Helper()
	n := 0
	set := js.FuncOf(func(js.Value, []js.Value) any { n++; return nil })
	get := js.FuncOf(func(js.Value, []js.Value) any { return nil })
	was := js.Global().Get("Object").Call("getOwnPropertyDescriptor", js.Global(), "localStorage")
	define := func(d any) { js.Global().Get("Object").Call("defineProperty", js.Global(), "localStorage", d) }
	define(map[string]any{"configurable": true, "value": map[string]any{"getItem": get, "setItem": set}})
	t.Cleanup(func() {
		if was.IsUndefined() {
			js.Global().Delete("localStorage")
		} else {
			define(was)
		}
	})
	return func() int { return n }
}

// A chart that doesn't load is said, and isn't waited for.
func TestMeasurementWithoutAChart(t *testing.T) {
	srv := userServer(t)
	delete(srv, "GET /api/candles")
	if result, _ := measure(t, "pan", srv); result["error"] != "the chart didn't load, so there is nothing to measure" {
		t.Errorf("the result is %v", result)
	}
}

// An address without a measurement, or with one that there isn't, opens the page as ever.
func TestNoMeasurement(t *testing.T) {
	for _, query := range []string{"", "?symbol=BINANCE%3ABTCUSDT&interval=4h", "?bench=", "?bench=all"} {
		client := &webclient.Client{Fetch: fakeServer{}}
		m := newMeasurement(query, client, func() {})
		if _, same := client.Fetch.(fakeServer); m != nil || !same || client.Dial != nil {
			t.Errorf("%q measures", query)
		}
		// The page calls these in every frame.
		if m.step(layout.Context{}, nil) {
			t.Errorf("%q moves the chart", query)
		}
		m.frameDone(nil, 0, 0, false)
	}
}
