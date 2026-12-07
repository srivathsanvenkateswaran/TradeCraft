package shell

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart"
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
	v := viewOf(parse(t, "{}"))
	want := view{Symbol: "BINANCE:BTCUSDT", TF: "1D", Type: chart.Candles, Theme: "dark", Volume: true, Bars: 3000}
	got := v
	got.Indicators = nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("view %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(ids(v.Indicators), []string{"ema", "rsi"}) || string(v.Indicators[0].Params) != `{"length":21}` {
		t.Errorf("indicators %v", ids(v.Indicators))
	}
	// Panes that are there but empty have none, as the browser's ChartPane has none.
	if v := viewOf(parse(t, `{"panes":[]}`)); len(v.Indicators) != 0 {
		t.Errorf("with empty panes: %v", ids(v.Indicators))
	}
	if v := viewOf(parse(t, `{"panes":[{"symbol":"US:AAPL"}]}`)); len(v.Indicators) != 0 || v.TF != "1D" || v.Symbol != "US:AAPL" {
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
	v := viewOf(st)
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
		if v := viewOf(parse(t, tc.js)); v.Pane != tc.pane || v.Symbol != tc.sym {
			t.Errorf("%s: pane %d %s, want %d %s", tc.js, v.Pane, v.Symbol, tc.pane, tc.sym)
		}
	}
	// An unknown type shows candles, an unknown theme dark, and the bars stay in their range.
	v := viewOf(parse(t, `{"panes":[{"type":"fancy","tf":""}],"settings":{"theme":"blue","bars":50}}`))
	if v.Type != chart.Candles || v.Theme != "dark" || v.Bars != 200 || v.TF != "1D" {
		t.Errorf("odd values: %+v", v)
	}
	if v := viewOf(parse(t, `{"settings":{"bars":999999}}`)); v.Bars != series.MaxBars {
		t.Errorf("bars %d", v.Bars)
	}
}

func TestChangeWritesOnlyWhatChanged(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setTf("4h")
	if got := written(t, ts); !isJSON(t, got, `{"panes":[{"tf":"4h"}]}`) {
		t.Errorf("after setTf: %v", got)
	}

	ts = openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setTheme("light")
	if got := written(t, ts); !isJSON(t, got, `{"settings":{"theme":"light"}}`) {
		t.Errorf("after setTheme: %v", got)
	}

	ts = openTestShell(t, `{"panes":[{"symbol":"US:MSFT","compare":["US:AAPL","US:MSFT"]}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setSymbol("US:AAPL")
	if got := written(t, ts); !isJSON(t, got, `{"panes":[{"symbol":"US:AAPL","compare":["US:MSFT"]}]}`) {
		t.Errorf("after setSymbol: %v", got)
	}
	ts.setType(chart.Renko)
	if got := written(t, ts); !isJSON(t, got, `{"panes":[{"symbol":"US:AAPL","type":"renko","compare":["US:MSFT"]}]}`) {
		t.Errorf("after setType: %v", got)
	}

	// The pane on screen is the one changed.
	ts = openTestShell(t, `{"active":1,"panes":[{"symbol":"A:ONE"},{"symbol":"A:TWO"}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setTf("1h")
	if got := written(t, ts); !isJSON(t, got, `{"active":1,"panes":[{"symbol":"A:ONE"},{"symbol":"A:TWO","tf":"1h"}]}`) {
		t.Errorf("with active 1: %v", got)
	}
}

func TestChangeKeepsUnknownPaneKeys(t *testing.T) {
	const before = `{"other":5,"panes":[{"symbol":"A:ONE","future":{"a":[1,2]},` +
		`"indicators":[{"id":"ema","weird":true,"params":{"length":9}}],"log":"maybe"}]}`
	ts := openTestShell(t, before, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.setTf("1h")
	want := `{"other":5,"panes":[{"symbol":"A:ONE","tf":"1h","future":{"a":[1,2]},` +
		`"indicators":[{"id":"ema","weird":true,"params":{"length":9}}],"log":"maybe"}]}`
	if got := written(t, ts); !isJSON(t, got, want) {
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
