package shell

import (
	"bytes"
	"encoding/json"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/state"
)

// exampleJSON is an example strategy as the state holds it in a study's params.
func exampleJSON(t testing.TB, name string) string {
	t.Helper()
	ex := backtest.Example(name)
	if ex == nil {
		t.Fatalf("no example strategy %q", name)
	}
	b, err := backtest.Marshal(ex)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// strategyPane is a state with one hourly chart that has the strategy name with params as its study s1.
func strategyPane(name, params string) string {
	id, _ := json.Marshal(strategyPrefix + name)
	return `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"s1","id":` + string(id) + `,"params":` + params + `}]}],"settings":{"volume":false}}`
}

// waitForStrategy lays out frames until every chart's strategy has run on the bars the chart shows.
func waitForStrategy(t *testing.T, ts *testShell) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		ts.w.Frame()
		busy := ts.dirty.Load()
		for _, sl := range ts.slots {
			busy = busy || sl.loads.Busy() || sl.strat.busy()
		}
		if !busy {
			ts.w.Frame()
			return
		}
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Millisecond):
		case <-deadline:
			t.Fatal("the strategy didn't run")
		}
	}
}

// strategyShell is a shell on stateJSON whose chart has loaded and whose strategy has run.
func strategyShell(t *testing.T, stateJSON string, setup func(*fakeData, *Config)) *testShell {
	t.Helper()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, setup)
	waitForAll(t, ts)
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	return ts
}

// strategyStudies is the pane's studies that are strategies.
func strategyStudies(ts *testShell) (out []state.Indicator) {
	for _, in := range ts.shown.Indicators {
		if in.ID != nil && strings.HasPrefix(*in.ID, strategyPrefix) {
			out = append(out, in)
		}
	}
	return out
}

const savedStrategies = `"strategies":{"Mine A":{"indicators":{"f":{"id":"ema","params":{"length":5}}},"entryLong":[{"left":"close","op":"crossesAbove","right":"f"}],"exitLong":[{"left":"close","op":"crossesBelow","right":"f"}]},` +
	`"Mine B":{"entryLong":[{"left":"close","op":">","right":100}],"exitLong":[{"left":"close","op":"<","right":100}],"feePct":0.2}}`

// openStrategyPicker is a shell with two saved strategies and the Indicators dialog open on Strategies.
func openStrategyPicker(t *testing.T) *testShell {
	t.Helper()
	ts := openTestShell(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[]}],`+savedStrategies+`}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.awaitDefs(t, 1)
	press(t, ts.w, "Indicators")
	ts.w.Frame()
	press(t, ts.w, "Strategies")
	ts.w.Frame()
	return ts
}

// clickText clicks the text label in the window.
func clickText(t *testing.T, ts *testShell, label string) {
	t.Helper()
	r, ok := ts.w.Find(label)
	if !ok {
		t.Fatalf("%q isn't on screen", label)
	}
	ts.w.Click(float32(r.Min.X+5), float32(r.Min.Y+5))
	ts.w.Frame()
}

// The Indicators dialog lists the example strategies and the saved ones under Strategies, which is after My
// scripts in the left column.
func TestStrategiesInTheDialog(t *testing.T) {
	ts := openStrategyPicker(t)
	scripts, strat, tech := button(t, ts.w, "My scripts"), button(t, ts.w, "Strategies"), button(t, ts.w, "Technicals")
	if !(scripts.Max.Y <= strat.Min.Y && strat.Max.Y <= tech.Min.Y && scripts.Min.X == strat.Min.X) {
		t.Errorf("My scripts, Strategies and Technicals are at %v, %v and %v", scripts, strat, tech)
	}
	want := append(backtest.ExampleNames(), "Mine A", "Mine B")
	y := 0
	for _, name := range want {
		r, ok := ts.w.Find(name)
		if !ok {
			t.Fatalf("%q isn't listed under Strategies", name)
		}
		if r.Min.Y <= y {
			t.Errorf("%q is at y %d, not under the one before it at %d", name, r.Min.Y, y)
		}
		y = r.Min.Y
	}
	if _, ok := ts.w.Find("Profiles"); ok {
		t.Error("the technicals' chips show over the strategies")
	}
}

// storeWrites counts the store's changes from now on.
func storeWrites(t *testing.T, ts *testShell) *int {
	n := new(int)
	t.Cleanup(ts.store.Subscribe(func(state.Change) { *n++ }))
	return n
}

// A click on a strategy adds it to the chart as a study with its rules, in one update, and opens the
// Strategy Tester.
func TestAddingAStrategyIsOneUpdate(t *testing.T) {
	ts := openStrategyPicker(t)
	writes := storeWrites(t, ts)
	clickText(t, ts, "EMA cross (9/21)")
	if *writes != 1 {
		t.Errorf("adding a strategy wrote the state %d times, want once", *writes)
	}
	got := strategyStudies(ts)
	if len(got) != 1 || *got[0].ID != "strategy:EMA cross (9/21)" || got[0].UID == nil {
		t.Fatalf("the pane's strategies are %+v", got)
	}
	if want := exampleJSON(t, "EMA cross (9/21)"); string(got[0].Params) != want {
		t.Errorf("the study's params are\n%s\nwant the example's rules\n%s", got[0].Params, want)
	}
	if ts.bottomPanel.tab != "tester" {
		t.Errorf("the bottom panel is on %q after a strategy was added, want the Strategy Tester", ts.bottomPanel.tab)
	}
	// A saved one comes with what was saved, its properties too.
	clickText(t, ts, "Mine B")
	got = strategyStudies(ts)
	if len(got) != 1 || *got[0].ID != "strategy:Mine B" || !strings.Contains(string(got[0].Params), `"feePct":0.2`) {
		t.Errorf("after the saved strategy was added the pane's strategies are %+v", got)
	}
}

// A chart has one strategy: adding another takes the first away and adds the new one in the same update,
// and leaves the chart's indicators.
func TestAddingASecondStrategyReplacesTheFirst(t *testing.T) {
	ts := openStrategyPicker(t)
	ts.addIndicator("ema")
	clickText(t, ts, "EMA cross (9/21)")
	first := *strategyStudies(ts)[0].UID
	writes := storeWrites(t, ts)
	clickText(t, ts, "Supertrend follow")
	if *writes != 1 {
		t.Errorf("replacing the strategy wrote the state %d times, want once", *writes)
	}
	got := strategyStudies(ts)
	if len(got) != 1 || *got[0].ID != "strategy:Supertrend follow" || *got[0].UID == first {
		t.Errorf("the pane's strategies are %+v, want only the second, as a new study", got)
	}
	if len(ts.shown.Indicators) != 2 || *ts.shown.Indicators[0].ID != "ema" {
		t.Errorf("the pane has %d studies, want the EMA and the strategy", len(ts.shown.Indicators))
	}
}

// studyOf is the chart's study with the uid.
func chartStudyOf(ts *testShell, uid string) *chart.Study {
	for i, st := range ts.chart.Studies() {
		if st.ID == uid {
			return &ts.chart.Studies()[i]
		}
	}
	return nil
}

// A strategy has a legend row with its name and its properties in short, and the row's Hide and Remove
// act on the study; Settings doesn't open an indicator's settings.
func TestItsLegendRow(t *testing.T) {
	ts := strategyShell(t, strategyPane("EMA cross (9/21)", exampleJSON(t, "EMA cross (9/21)")), nil)
	st := chartStudyOf(ts, "s1")
	if st == nil {
		t.Fatal("the strategy has no study on the chart")
	}
	if st.Name != "EMA cross (9/21)" || st.Args != "10000 100% 0.1%" || st.Err != "" || st.Pane != 0 {
		t.Errorf("the legend row is %q %q with the error %q in pane %d", st.Name, st.Args, st.Err, st.Pane)
	}
	ts.legendEvent(chart.LegendEvent{Study: "s1", Act: chart.ActSettings})
	if ts.settings.open {
		t.Error("Settings on a strategy's row opened the indicator settings")
	}
	ts.closeStrategyDialog()
	ts.legendEvent(chart.LegendEvent{Study: "s1", Act: chart.ActHide})
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	if st := chartStudyOf(ts, "s1"); st == nil || !st.Hidden || st.Name != "EMA cross (9/21)" {
		t.Errorf("after Hide the study is %+v", st)
	}
	ts.legendEvent(chart.LegendEvent{Study: "s1", Act: chart.ActRemove})
	waitForStudies(t, ts)
	if len(strategyStudies(ts)) != 0 || chartStudyOf(ts, "s1") != nil {
		t.Error("Remove left the strategy on the chart")
	}
	if ts.bottomOpen() == "tester" {
		t.Error("the Strategy Tester is still in the strip without a strategy on the chart")
	}
}

// The study as the state has it is an indicator in today's format, and a write from another origin that
// passes the pane and the saved strategies through, as today's browser version's save does, keeps both.
func TestTheBrowserKeepsTheStudy(t *testing.T) {
	ts := openStrategyPicker(t)
	clickText(t, ts, "RSI mean reversion (30/55)")
	if err := ts.store.Flush(); err != nil {
		t.Fatal(err)
	}
	type file struct {
		Panes []struct {
			Indicators []json.RawMessage `json:"indicators"`
		} `json:"panes"`
		Strategies json.RawMessage `json:"strategies"`
	}
	var before file
	if err := json.Unmarshal(ts.store.Raw(), &before); err != nil {
		t.Fatal(err)
	}
	if len(before.Panes) != 1 || len(before.Panes[0].Indicators) != 1 {
		t.Fatalf("the state's pane has %s", ts.store.Raw())
	}
	var ind struct {
		UID, ID string
		Params  json.RawMessage
	}
	if err := json.Unmarshal(before.Panes[0].Indicators[0], &ind); err != nil || ind.UID == "" || ind.ID != "strategy:RSI mean reversion (30/55)" {
		t.Fatalf("the study in the state is %s (%v)", before.Panes[0].Indicators[0], err)
	}
	if want := exampleJSON(t, "RSI mean reversion (30/55)"); string(ind.Params) != want {
		t.Errorf("its params are %s, want %s", ind.Params, want)
	}
	// The browser's save: every pane and the strategies read and written back, with a change of its own.
	ts.store.Update("browser", func(st *state.State) {
		b, err := st.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		next, err := state.Parse(b)
		if err != nil {
			t.Fatal(err)
		}
		theme := "light"
		next.Settings.Theme = &theme
		*st = *next
	})
	if err := ts.store.Flush(); err != nil {
		t.Fatal(err)
	}
	var after file
	if err := json.Unmarshal(ts.store.Raw(), &after); err != nil {
		t.Fatal(err)
	}
	compact := func(raw json.RawMessage) string {
		var b bytes.Buffer
		if err := json.Compact(&b, raw); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if len(after.Panes) != 1 || len(after.Panes[0].Indicators) != 1 || compact(after.Panes[0].Indicators[0]) != compact(before.Panes[0].Indicators[0]) {
		t.Errorf("after the browser's save the pane has %s", ts.store.Raw())
	}
	if compact(after.Strategies) != compact(before.Strategies) || !strings.Contains(string(after.Strategies), `"Mine B"`) {
		t.Errorf("after the browser's save the saved strategies are %s, were %s", after.Strategies, before.Strategies)
	}
	ts.w.Frame()
	if got := strategyStudies(ts); len(got) != 1 {
		t.Errorf("the shell shows %d strategies after the browser's save", len(got))
	}
}

// strategyOf splits a study's params into the rules and the properties, and says why it can't.
func TestStrategyOfSplitsRulesAndProperties(t *testing.T) {
	id := "strategy:x"
	rules, props, err := strategyOf(state.Indicator{ID: &id, Params: json.RawMessage(`{"indicators":{},"entryLong":[],"stopLossPct":3,"feePct":0.2,"intrabar":"ohlc","marks":false}`)})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rules.Keys(), []string{"indicators", "entryLong", "stopLossPct"}) || !slices.Equal(props.Keys(), []string{"feePct", "intrabar"}) {
		t.Errorf("the rules have %v and the properties %v", rules.Keys(), props.Keys())
	}
	for _, bad := range []string{`[1]`, `"x"`, `{"entryLong":`} {
		if _, _, err := strategyOf(state.Indicator{ID: &id, Params: json.RawMessage(bad)}); err == nil {
			t.Errorf("params %s gave no error", bad)
		}
	}
}
