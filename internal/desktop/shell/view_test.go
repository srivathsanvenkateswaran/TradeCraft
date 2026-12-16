package shell

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"testing"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// parse is the state of a state.json.
func parse(t *testing.T, js string) *state.State {
	t.Helper()
	st, err := state.Parse([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// ids is the indicators' ids.
func ids(is []state.Indicator) (out []string) {
	for _, in := range is {
		id := ""
		if in.ID != nil {
			id = *in.ID
		}
		out = append(out, id)
	}
	return out
}

// written is state.json as the store wrote it, after a flush.
func written(t *testing.T, ts *testShell) map[string]any {
	t.Helper()
	if err := ts.store.Flush(); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(ts.store.Raw(), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// writtenLayout is written with the open layout's own keys in the place of the mirror's: its "layout" (in
// TradingView's ids), "panes" and "active", without its times, and without "layouts", "layoutId" and the two
// sync switches that the store derives into the settings. A state without layouts is written as it is.
func writtenLayout(t *testing.T, ts *testShell) map[string]any {
	t.Helper()
	m := written(t, ts)
	all, ok := m["layouts"].(map[string]any)
	if !ok {
		return m
	}
	l, _ := all[m["layoutId"].(string)].(map[string]any)
	for _, k := range []string{"layouts", "layoutId", "layout", "panes", "active"} {
		delete(m, k)
	}
	for _, k := range []string{"layout", "panes", "active"} {
		if v, ok := l[k]; ok {
			m[k] = v
		}
	}
	if set, ok := m["settings"].(map[string]any); ok {
		delete(set, "syncCrosshair")
		delete(set, "syncSymbol")
	}
	return m
}

// isJSON is whether got, read from JSON, is the JSON js.
func isJSON(t *testing.T, got any, js string) bool {
	t.Helper()
	var want any
	if err := json.Unmarshal([]byte(js), &want); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(got, want)
}

func TestViewDefaults(t *testing.T) {
	v := viewOf(parse(t, "{}"), "")
	want := view{Symbol: "BINANCE:BTCUSDT", TF: "1D", Type: chart.Candles, Theme: "dark", Volume: true, Bars: 3000, ActiveList: "Main",
		VertGrid: true, HorzGrid: true, MarginTop: 10, MarginBottom: 8, // TradingView's margins
		UTC: true} // and its default zone (30.12)
	want.settingsLook, want.hasLookBase = lookValues{UTC: true, VertGrid: true, HorzGrid: true, MarginTop: 10, MarginBottom: 8}, true
	got := v
	got.Lists = nil // and no indicators: the volume alone, as on tradingview.com
	// The default list is shown while the state has none.
	if len(v.Lists) != 1 || v.Lists[0].Name != "Main" || len(v.Lists[0].Symbols) != 8 || v.Lists[0].Symbols[0] != "BINANCE:BTCUSDT" {
		t.Errorf("lists %+v, want the default one", v.Lists)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("view %+v, want %+v", got, want)
	}
	if v := viewOf(parse(t, `{"panes":[]}`), ""); len(v.Indicators) != 0 {
		t.Errorf("with empty panes: %v", ids(v.Indicators))
	}
	if v := viewOf(parse(t, `{"panes":[{"symbol":"US:AAPL"}]}`), ""); len(v.Indicators) != 0 || v.TF != "1D" || v.Symbol != "US:AAPL" {
		t.Errorf("with a pane without indicators: %+v", v)
	}
}

func TestViewOfTheBrowsersFile(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "state", "testdata", "browser-full.json"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := state.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	v := viewOf(st, "")
	if v.Pane != 0 || v.Symbol != "BINANCE:BTCUSDT" || v.TF != "4h" || v.Type != chart.HeikinAshi || !v.Log {
		t.Errorf("the chart: %+v", v)
	}
	if v.Theme != "light" || v.Volume || v.Bars != 2500 || !v.UTC {
		t.Errorf("the settings: %+v", v)
	}
	if got := ids(v.Indicators); !reflect.DeepEqual(got, []string{"ema", "rsi", "sma", "rsi"}) {
		t.Errorf("indicators %v", got)
	}
	// The view shares nothing with the state.
	*v.Indicators[0].ID = "changed"
	v.Indicators[0].Params[0] = '['
	if *st.Panes[0].Indicators[0].ID != "ema" || st.Panes[0].Indicators[0].Params[0] != '{' {
		t.Error("the view shares the state's indicators")
	}
}

func TestViewWithABadActive(t *testing.T) {
	two := `"panes":[{"symbol":"A:ONE"},{"symbol":"A:TWO"}]`
	for _, tc := range []struct {
		js   string
		pane int
		sym  string
	}{
		{`{"active":9,` + two + `}`, 0, "A:ONE"},
		{`{"active":-1,` + two + `}`, 0, "A:ONE"},
		{`{"active":1,` + two + `}`, 1, "A:TWO"},
		{`{` + two + `}`, 0, "A:ONE"},
		{`{"active":"x",` + two + `}`, 0, "A:ONE"},
	} {
		if v := viewOf(parse(t, tc.js), ""); v.Pane != tc.pane || v.Symbol != tc.sym {
			t.Errorf("%s: pane %d %s, want %d %s", tc.js, v.Pane, v.Symbol, tc.pane, tc.sym)
		}
	}
	// An unknown type shows candles, an unknown theme dark, and the bars stay in their range.
	v := viewOf(parse(t, `{"panes":[{"type":"fancy","tf":""}],"settings":{"theme":"blue","bars":50}}`), "")
	if v.Type != chart.Candles || v.Theme != "dark" || v.Bars != 200 || v.TF != "1D" {
		t.Errorf("odd values: %+v", v)
	}
	if v := viewOf(parse(t, `{"settings":{"bars":999999}}`), ""); v.Bars != series.MaxBars {
		t.Errorf("bars %d", v.Bars)
	}
}

func TestChangeWritesOnlyWhatChanged(t *testing.T) {
	// A state with no panes key gets the pane the browser shows for it, then the change (Ruling 1b-Q).
	// TestTheFirstChangeKeepsTheDefaultIndicators looks at its indicators.
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setTf("4h")
	got := writtenLayout(t, ts)
	panes, _ := got["panes"].([]any)
	// With the zone on screen, which a state's first save writes (UTC for a new one).
	if len(got) != 2 || len(panes) != 1 || !isJSON(t, got["settings"], `{"utc":true}`) {
		t.Fatalf("after setTf: %v", got)
	}
	pane := panes[0].(map[string]any)
	if pane["symbol"] != "BINANCE:BTCUSDT" || pane["tf"] != "4h" || pane["type"] != "candles" || len(pane) != 4 {
		t.Errorf("after setTf: %v", pane)
	}
	// An empty list of panes is the default chart without indicators in both: only the change is written, and the
	// zone on screen at a state's first save (view.go's update). Each case's last key is that.
	ts = openTestShell(t, `{"panes":[]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setTf("4h")
	if got := writtenLayout(t, ts); !isJSON(t, got, `{"panes":[{"tf":"4h"}],"settings":{"utc":false}}`) {
		t.Errorf("after setTf on empty panes: %v", got)
	}

	ts = openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setTheme("light")
	if got := writtenLayout(t, ts); !isJSON(t, got, `{"settings":{"theme":"light","utc":true}}`) {
		t.Errorf("after setTheme: %v", got)
	}

	ts = openTestShell(t, `{"panes":[{"symbol":"US:MSFT","compare":["US:AAPL","US:MSFT"]}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setSymbol("US:AAPL")
	if got := writtenLayout(t, ts); !isJSON(t, got, `{"panes":[{"symbol":"US:AAPL","compare":["US:MSFT"]}],"settings":{"utc":false}}`) {
		t.Errorf("after setSymbol: %v", got)
	}
	ts.setType(chart.Renko)
	if got := writtenLayout(t, ts); !isJSON(t, got, `{"panes":[{"symbol":"US:AAPL","type":"renko","compare":["US:MSFT"]}],"settings":{"utc":false}}`) {
		t.Errorf("after setType: %v", got)
	}

	// The active chart's pane is the one changed.
	ts = openTestShell(t, `{"layout":"2v","active":1,"panes":[{"symbol":"A:ONE"},{"symbol":"A:TWO"}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setTf("1h")
	if got := writtenLayout(t, ts); !isJSON(t, got, `{"layout":"2h","active":1,"panes":[{"symbol":"A:ONE"},{"symbol":"A:TWO","tf":"1h"}],"settings":{"utc":false}}`) {
		t.Errorf("with active 1: %v", got)
	}
	// One chart shows the first pane whatever active says, as the browser's Math.min(active, count-1).
	ts = openTestShell(t, `{"active":1,"panes":[{"symbol":"A:ONE"},{"symbol":"A:TWO"}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setTf("1h")
	if got := writtenLayout(t, ts); !isJSON(t, got, `{"active":1,"panes":[{"symbol":"A:ONE","tf":"1h"},{"symbol":"A:TWO"}],"settings":{"utc":false}}`) {
		t.Errorf("one chart with active 1: %v", got)
	}
}

// The first change on a state without panes writes the whole new chart, with an empty list of indicators, so
// that today's browser version doesn't put its EMA and RSI on it.
func TestTheFirstChangeWritesTheNewChart(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	if got := writtenLayout(t, ts); !isJSON(t, got, `{}`) {
		t.Fatalf("before a change: %v", got)
	}
	ts.setSymbol("US:AAPL")
	if got := writtenLayout(t, ts); !isJSON(t, got, `{"panes":[{"symbol":"US:AAPL","tf":"1D","type":"candles","indicators":[]}],"settings":{"utc":true}}`) {
		t.Errorf("after setSymbol: %v", got)
	}
}

// An indicator's uid is in the browser's form, with the shell's clock where the browser has Date.now().
func TestAnIndicatorsUID(t *testing.T) {
	ts := openStudies(t, "", nil)
	ts.addIndicator("ema")
	ts.addIndicator("ema")
	inds := ts.shown.Indicators
	if len(inds) != 2 || *inds[0].UID == *inds[1].UID {
		t.Fatalf("indicators %v", ids(inds))
	}
	uid := regexp.MustCompile(`^i[0-9a-z]{9,}$`) // "i", Date.now() in base 36 (8 digits until 2059), a counter
	for _, ind := range inds {
		if !uid.MatchString(*ind.UID) {
			t.Fatalf("the uid is %q", *ind.UID)
		}
		if ms, err := strconv.ParseInt((*ind.UID)[1:9], 36, 64); err != nil || ms != ts.w.Now().UnixMilli() {
			t.Errorf("uid %s has the time %d, want %d", *ind.UID, ms, ts.w.Now().UnixMilli())
		}
	}
}

func TestChangeKeepsUnknownPaneKeys(t *testing.T) {
	const before = `{"other":5,"panes":[{"symbol":"A:ONE","future":{"a":[1,2]},` +
		`"indicators":[{"id":"ema","weird":true,"params":{"length":9}}],"log":"maybe"}]}`
	ts := openTestShell(t, before, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setTf("1h")
	want := `{"other":5,"panes":[{"symbol":"A:ONE","tf":"1h","future":{"a":[1,2]},` +
		`"indicators":[{"id":"ema","weird":true,"params":{"length":9}}],"log":"maybe"}],"settings":{"utc":false}}` // and the zone it shows
	if got := writtenLayout(t, ts); !isJSON(t, got, want) {
		t.Errorf("after setTf: %v", got)
	}
}

// A change from elsewhere (the server's PATCH from a browser tab) wakes the window, and its next frame
// shows it.
func TestABrowserChangeReachesTheWindow(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	s, w, data := ts.Shell, ts.w, ts.data
	waitForLoad(t, s, w, data)
	for len(data.woke) > 0 {
		<-data.woke
	}
	err := ts.store.Patch("http", map[string]json.RawMessage{
		"panes": json.RawMessage(`[{"symbol":"BINANCE:BTCUSDT","tf":"1h","type":"line"}]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-data.woke:
	case <-time.After(5 * time.Second):
		t.Fatal("the change didn't wake the window")
	}
	w.Frame()
	waitForLoad(t, s, w, data) // Candles is called on the load's goroutine, which wakes the window when done
	calls := data.calls()
	if last := calls[len(calls)-1]; last != (candleCall{"BINANCE:BTCUSDT", "1h", 3000}) {
		t.Errorf("asked for %v", calls)
	}
	if s.chart.Type() != chart.Line {
		t.Errorf("the chart is %v", s.chart.Type())
	}
}

// The shell's own change is shown at once, and its subscription doesn't load the chart a second time.
func TestOurOwnChangeLoadsOnce(t *testing.T) {
	s, w, data := newTestShell(t, "")
	waitForLoad(t, s, w, data)
	s.setTf("1h")
	waitForLoad(t, s, w, data)
	for range 3 {
		w.Frame()
	}
	n := 0
	for _, c := range data.calls() {
		if c.Tf == "1h" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("1h was loaded %d times: %v", n, data.calls())
	}
	// A change that loads nothing loads nothing.
	before := len(data.calls())
	s.setType(chart.Bars)
	w.Frame()
	if len(data.calls()) != before || s.chart.Type() != chart.Bars {
		t.Errorf("setType: calls %v, type %v", data.calls(), s.chart.Type())
	}
}

// A theme switch gives the kit and the chart the new tokens, keeps their text weights, and hands the host
// to the new theme, so a popup that is open stays open.
func TestThemeSwitchKeepsTheHost(t *testing.T) {
	s, w, data := newTestShell(t, "")
	waitForLoad(t, s, w, data)
	if s.th.Tokens.Name != "dark" || s.chart.Theme.Bg != theme.Dark.Bg {
		t.Fatalf("starts in %q", s.th.Tokens.Name)
	}
	s.th.SmallWeight, s.chart.Theme.SmallWeight = font.Medium, font.Medium
	menu := &kit.Popup{Place: kit.Centered, Content: func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(200), gtx.Dp(100))}
	}}
	s.host.Open(menu)
	w.Frame()
	s.setTheme("light")
	w.Frame()
	w.Frame()
	if s.th.Tokens.Name != "light" || s.chart.Theme.Bg != theme.Light.Bg {
		t.Errorf("the theme is %q, the chart's background %v", s.th.Tokens.Name, s.chart.Theme.Bg)
	}
	if s.th.Host != &s.host || !s.host.IsOpen(menu) {
		t.Error("the popup was lost")
	}
	if s.th.SmallWeight != font.Medium || s.chart.Theme.SmallWeight != font.Medium {
		t.Error("the text weights were reset")
	}
}

// Only a change of a key the view reads wakes the window: one of the paper account doesn't. The drawings are
// read for the symbol on screen (drawings.go), so a change of them wakes it.
func TestOnlyChartKeysWakeTheWindow(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	// The default chart's indicators are computed after the load, and their run wakes the window too. So
	// does the data sources' answer: the load that ended asked for it, on a goroutine of its own.
	waitForStudies(t, ts)
	waitForSources(t, ts)
	drainWakes(ts)
	// The paper account is the engine's to write (state.PaperOrigin): the store refuses it from anyone else.
	if err := ts.store.PatchFrom(state.PaperOrigin, "", map[string]json.RawMessage{"paper": json.RawMessage(`{"cash":5}`)}); err != nil {
		t.Fatal(err)
	}
	if len(ts.data.woke) != 0 || ts.dirty.Load() {
		t.Error("a change of the paper account woke the window")
	}
	for _, key := range []string{"panes", "active", "settings", "watchlists", "activeWatchlist", "watchlistShowAll", "drawings"} {
		js := map[string]string{
			"panes": `[{"tf":"1h"}]`, "active": `0`, "settings": `{"theme":"light"}`,
			"watchlists": `{"Main":["US:AAPL"]}`, "activeWatchlist": `"Main"`, "watchlistShowAll": `true`,
			"drawings": `{"US:AAPL":[]}`,
		}[key]
		patch(t, ts, key, js)
		if len(ts.data.woke) == 0 || !ts.dirty.Load() {
			t.Errorf("a change of %s didn't wake the window", key)
		}
		drainWakes(ts)
		ts.w.Frame()
	}
}

// After Close the shell no longer hears of changes.
func TestCloseUnsubscribes(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.Close()
	drainWakes(ts)
	patch(t, ts, "panes", `[{"tf":"1h"}]`)
	if len(ts.data.woke) != 0 || ts.dirty.Load() {
		t.Error("a change after Close reached the shell")
	}
}

// Every sync gives the chart the state's volume setting, whatever else changed.
func TestVolumeIsAppliedOnEverySync(t *testing.T) {
	ts := openTestShell(t, `{"settings":{"volume":false}}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if ts.chart.ShowVolume {
		t.Fatal("volume shows")
	}
	ts.chart.ShowVolume = true // as if something else had turned it on
	patch(t, ts, "settings", `{"volume":false,"theme":"light"}`)
	ts.w.Frame()
	if ts.chart.ShowVolume {
		t.Error("a theme change left the volume on")
	}
	patch(t, ts, "settings", `{"theme":"light"}`)
	ts.w.Frame()
	if !ts.chart.ShowVolume {
		t.Error("without the key the volume is off")
	}
}

// The pane's log goes to the chart: on is Log, off goes back to Normal, or to percent when the pane has
// that as its scale.
func TestLogFollowsThePane(t *testing.T) {
	ts := openTestShell(t, `{"panes":[{"log":true}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if ts.chart.Mode() != scale.Log {
		t.Fatalf("mode %v", ts.chart.Mode())
	}
	patch(t, ts, "panes", `[{"log":false}]`)
	ts.w.Frame()
	if ts.chart.Mode() != scale.Normal {
		t.Errorf("log off: mode %v", ts.chart.Mode())
	}
	// Percent is the pane's scale (scaletoggles.go): log off beside it leaves the chart in percent, and
	// without it the chart shows prices.
	patch(t, ts, "panes", `[{"log":true,"scale":"percent"}]`)
	ts.w.Frame()
	patch(t, ts, "panes", `[{"log":false,"scale":"percent"}]`)
	ts.w.Frame()
	if ts.chart.Mode() != scale.Percent {
		t.Errorf("log off beside percent: mode %v", ts.chart.Mode())
	}
	patch(t, ts, "panes", `[{"log":false}]`)
	ts.w.Frame()
	if ts.chart.Mode() != scale.Normal {
		t.Errorf("percent gone: mode %v", ts.chart.Mode())
	}
}

// The chart look's grid and margins are read as today's browser version reads them: a grid that is none
// of its four names is both, and a margin is kept within 0 and 50.
func TestViewLook(t *testing.T) {
	for _, tc := range []struct {
		look        string
		vert, horz  bool
		top, bottom int
	}{
		{`{}`, true, true, 10, 8},
		{`{"grid":"vert","marginTop":0,"marginBottom":50}`, true, false, 0, 50},
		{`{"grid":"horz","marginTop":-3,"marginBottom":77}`, false, true, 0, 50},
		{`{"grid":"none"}`, false, false, 10, 8},
		{`{"grid":"dots","marginTop":"x"}`, true, true, 10, 8},
	} {
		v := viewOf(parse(t, `{"settings":{"look":`+tc.look+`}}`), "")
		if v.VertGrid != tc.vert || v.HorzGrid != tc.horz || v.MarginTop != tc.top || v.MarginBottom != tc.bottom {
			t.Errorf("look %s: lines %v and %v, margins %d and %d; want %v and %v, %d and %d",
				tc.look, v.VertGrid, v.HorzGrid, v.MarginTop, v.MarginBottom, tc.vert, tc.horz, tc.top, tc.bottom)
		}
	}
}
