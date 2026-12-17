package shell

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/backtest"
)

// dialogShell is a shell with EMA cross (9/21) and an EMA 21 on its chart, and the strategy's settings open.
func strategyDialogShell(t *testing.T, setup func(*fakeData, *Config)) *testShell {
	t.Helper()
	pane := `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":21}},` +
		`{"uid":"s1","id":"strategy:EMA cross (9/21)","params":` + exampleJSON(t, "EMA cross (9/21)") + `}]}],"settings":{"volume":false},` + savedStrategies + `}`
	ts := strategyShell(t, pane, func(f *fakeData, c *Config) {
		f.bars = wavyBars(400, testStart.Add(-30*time.Minute))
		if setup != nil {
			setup(f, c)
		}
	})
	ts.openSettings("s1")
	ts.w.Frame()
	ts.w.Frame()
	if !ts.stratDialog.open || !ts.stratDialog.dialog.IsOpen(&ts.host) {
		t.Fatal("Settings on the strategy's row didn't open its dialog")
	}
	return ts
}

// strategyParams is the strategy study's params as the state has them.
func strategyParams(t *testing.T, ts *testShell) string {
	t.Helper()
	got := strategyStudies(ts)
	if len(got) != 1 {
		t.Fatalf("the pane has %d strategies", len(got))
	}
	return string(got[0].Params)
}

// The dialog's Inputs are today's four groups of conditions, each with its button for another, then Exits
// and Risk, and the buttons for the JSON, a signal file and saving.
func TestInputsAreTodaysRuleGroups(t *testing.T) {
	ts := strategyDialogShell(t, func(_ *fakeData, c *Config) { c.Files, c.Imports = &fakeFiles{}, &fakeImports{} })
	d := &ts.stratDialog
	if !slices.Equal(d.tabs.Labels, []string{"Inputs", "Properties", "Style"}) || d.dialog.Title != "EMA cross (9/21)" {
		t.Errorf("the dialog %q has the tabs %q", d.dialog.Title, d.tabs.Labels)
	}
	y := 0
	for _, title := range []string{"Buy (enter long) when", "Sell (exit long) when", "Enter short when", "Exit short when", "Exits", "Risk"} {
		r, ok := ts.w.Find(title)
		if !ok || r.Min.Y <= y {
			t.Fatalf("%q is at %v (found %v), not under what is before it at %d", title, r, ok, y)
		}
		y = r.Min.Y
	}
	if n := countButtons(ts, "+ Condition"); n != 4 {
		t.Errorf("there are %d \"+ Condition\" buttons, want one for each group", n)
	}
	for _, name := range []string{"Edit as JSON…", "Import signal (CSV)…", "Save as…", "Cancel", "Ok"} {
		if _, ok := ts.w.FindButton(name); !ok {
			t.Errorf("there is no button %q", name)
		}
	}
	rows := d.rules.rows
	if len(rows[0]) != 1 || len(rows[1]) != 1 || rows[0][0].Op != "crossesAbove" || rows[0][0].Left.ID != "ema" {
		t.Errorf("the form's rows are %+v", rows)
	}
	// Another condition in the short group: the default rule, as today's.
	d.rules.addRule(2)
	ts.w.Frame()
	if r := d.rules.rows[2]; len(r) != 1 || r[0].Left.Field != "close" || r[0].Op != "crossesAbove" || r[0].Right.ID != "ema" || backtest.Num(backtest.Prop(r[0].Right.Params, "length")) != 50 {
		t.Errorf("the new condition is %+v", r)
	}
	d.rules.removeRule(2, 0)
	if len(d.rules.rows[2]) != 0 {
		t.Error("the condition wasn't removed")
	}
}

// countButtons is how many buttons with the label the window has.
func countButtons(ts *testShell, label string) int {
	n := 0
	for _, x := range ts.w.Texts() {
		if x.Text == label {
			n++
		}
	}
	return n
}

// An operand is a price, a value, one of the chart's studies with the inputs it has there, or any indicator.
func TestAConditionsOperandsListTheChartsStudies(t *testing.T) {
	ts := strategyDialogShell(t, nil)
	choices, heads := ts.operandChoices()
	var labels []string
	for _, c := range choices {
		labels = append(labels, c.label)
	}
	at := func(label string) int { return slices.Index(labels, label) }
	if at("Price (close)") != 0 || at("volume") < 0 || at("Value") < 0 || at("EMA 21 close") < 0 || at("Relative Strength Index (RSI)") < 0 {
		t.Fatalf("the operands are %q", labels)
	}
	onChart := at("EMA 21 close")
	if heads[onChart] != "ON THE CHART" || heads[onChart+1] != "INDICATORS" || !(at("Value") < onChart) {
		t.Errorf("the chart's studies are at %d under %q, before %q", onChart, heads[onChart], heads[onChart+1])
	}
	for _, l := range labels {
		if strings.HasPrefix(l, "EMA cross") {
			t.Errorf("the strategy itself is an operand: %q", l)
		}
	}
	op := choices[onChart].op
	if op.Kind != operandIndicator || op.ID != "ema" || backtest.Num(backtest.Prop(op.Params, "length")) != 21 || op.Output != "value" {
		t.Errorf("the chart's EMA as an operand is %+v", op)
	}
	// Picked for the first rule's right side, it compiles with the study's inputs.
	d := &ts.stratDialog
	d.rules.setOperand(0, 0, false, op)
	got, _ := backtest.Marshal(backtest.Prop(d.result(), "entryLong"))
	if string(got) != `[{"left":"ema_9.value","op":"crossesAbove","right":"ema_21.value"}]` {
		t.Errorf("the rule compiles to %s", got)
	}
}

// Edit as JSON shows the strategy in today's format and takes it back as it was written; a text that is no
// JSON says why and changes nothing.
func TestEditAsJSONRoundTrips(t *testing.T) {
	ts := strategyDialogShell(t, nil)
	d := &ts.stratDialog
	press(t, ts.w, "Edit as JSON…")
	ts.w.Frame()
	if !d.json.dialog.IsOpen(&ts.host) {
		t.Fatal("the JSON dialog didn't open")
	}
	// The example as added, with settingsKey, and the money settings the form always writes.
	ex := stamped(backtest.Example("EMA cross (9/21)"))
	for _, k := range []string{"initialCapital", "positionPct", "feePct", "slippagePct", "spreadPct"} {
		ex.Set(k, backtest.Prop(backtest.Settings(backtest.NewObject()), k))
	}
	want, _ := backtest.MarshalIndent(ex)
	if d.json.field.Text() != string(want) {
		t.Errorf("the JSON is\n%s\nwant today's\n%s", d.json.field.Text(), want)
	}
	// Today's browser's own form of a strategy, with every setting: taken and written back as it is.
	browser := `{"indicators":{"ema_9":{"id":"ema","params":{"length":9}},"sma_30":{"id":"sma","params":{"length":30}}},` +
		`"entryLong":[{"left":"ema_9.value","op":"crossesAbove","right":"sma_30.value"}],"exitLong":[{"left":"close","op":"<","right":"sma_30.value"}],"entryShort":[],"exitShort":[],` +
		`"direction":"long","stopLossPct":3,"takeProfitPct":0,"trailingStopPct":0,"exitMatch":"any","maxBarsInTrade":40,"initialCapital":25000,"positionPct":50,"feePct":0.2,"slippagePct":0.05,"spreadPct":0.01,"intrabar":"ohlc"}`
	d.json.field.SetText(browser)
	ts.w.Frame()
	press(t, ts.w, "Apply")
	ts.w.Frame()
	if d.json.dialog.IsOpen(&ts.host) || d.json.err != "" {
		t.Fatalf("Apply left the JSON dialog open with %q", d.json.err)
	}
	// As it was written, and marked as written now: a setting it lacked would be the new default.
	written := strings.TrimSuffix(browser, "}") + `,"settingsVersion":2}`
	if got, _ := backtest.Marshal(d.result()); string(got) != written {
		t.Errorf("the form's strategy is\n%s\nwant the JSON as it was written\n%s", got, written)
	}
	if d.capital.Text() != "25000" || d.stop.Text() != "3" || d.exitMatch.Value != 1 || d.fills.Value != fillOf("ohlc") || len(d.rules.rows[1]) != 1 {
		t.Errorf("the form doesn't show the JSON's settings: capital %q, stop %q", d.capital.Text(), d.stop.Text())
	}
	writes := storeWrites(t, ts)
	press(t, ts.w, "Ok")
	ts.w.Frame()
	if *writes != 1 || strategyParams(t, ts) != written {
		t.Errorf("Ok wrote %d times, and the study has %s", *writes, strategyParams(t, ts))
	}
	// No JSON.
	ts.openSettings("s1")
	ts.w.Frame()
	press(t, ts.w, "Edit as JSON…")
	ts.w.Frame()
	d.json.field.SetText(`{"entryLong": [`)
	ts.w.Frame()
	press(t, ts.w, "Apply")
	ts.w.Frame()
	if !d.json.dialog.IsOpen(&ts.host) || !strings.HasPrefix(d.json.err, "Invalid JSON: ") {
		t.Errorf("a bad JSON closed the dialog (%v) or said %q", !d.json.dialog.IsOpen(&ts.host), d.json.err)
	}
	if _, ok := ts.w.Find(d.json.err); !ok {
		t.Error("the dialog doesn't say why the JSON is bad")
	}
	d.json.field.SetText(`[1]`)
	ts.w.Frame()
	press(t, ts.w, "Apply")
	ts.w.Frame()
	if !d.json.dialog.IsOpen(&ts.host) || d.json.err == "" {
		t.Error("a JSON list was taken for a strategy")
	}
}

// Each control of Properties is a setting of the engine.
func TestPropertiesMapToSettings(t *testing.T) {
	ts := strategyDialogShell(t, nil)
	d := &ts.stratDialog
	press(t, ts.w, "Properties")
	ts.w.Frame()
	for _, label := range []string{"Initial capital", "Order size (% of equity)", "Commission (%)", "Slippage (%)", "Spread (%)", "Fill orders"} {
		if _, ok := ts.w.Find(label); !ok {
			t.Errorf("Properties has no %q", label)
		}
	}
	if d.capital.Text() != "100000" || d.size.Text() != "100" || d.fee.Text() != "0" || d.slip.Text() != "0" || d.spread.Text() != "0" || d.fills.Value != fillOf("worst") {
		t.Errorf("the fields start with %q, %q, %q, %q, %q and fills %d", d.capital.Text(), d.size.Text(), d.fee.Text(), d.slip.Text(), d.spread.Text(), d.fills.Value)
	}
	if !slices.Equal(d.fills.Options, []string{"Stop first when a bar touches both", "Standard OHLC", "Using bar magnifier"}) {
		t.Errorf("Fill orders has %q", d.fills.Options)
	}
	d.capital.SetText("5000")
	d.size.SetText("25")
	d.fee.SetText("0.3")
	d.slip.SetText("0.1")
	d.spread.SetText("0.02")
	d.fills.Value = fillOf("magnifier")
	d.maxBars.SetText("12")
	d.take.SetText("7")
	d.trail.SetText("2.5")
	d.exitMatch.Value = 1
	res := d.result()
	for key, want := range map[string]any{"initialCapital": 5000.0, "positionPct": 25.0, "feePct": 0.3, "slippagePct": 0.1, "spreadPct": 0.02, "intrabar": "magnifier",
		"maxBarsInTrade": 12.0, "takeProfitPct": 7.0, "trailingStopPct": 2.5, "exitMatch": "any"} {
		if got := backtest.Prop(res, key); got != want {
			t.Errorf("%s is %v, want %v", key, got, want)
		}
	}
	if res.Has("stopLossPct") {
		t.Error("a setting that wasn't touched and has its default was written")
	}
	// What the engine takes is what the fields say.
	set := backtest.Settings(res)
	if backtest.Num(backtest.Prop(set, "feePct")) != 0.3 || backtest.Prop(set, "intrabar") != "magnifier" {
		t.Errorf("the engine's settings are %v", set)
	}
}

// Ok writes what was changed on every tab in one update of the study's params; Cancel and an Ok without a
// change write nothing.
func TestOKIsOneUpdate(t *testing.T) {
	ts := strategyDialogShell(t, nil)
	d := &ts.stratDialog
	before := strategyParams(t, ts)
	writes := storeWrites(t, ts)
	press(t, ts.w, "Ok")
	ts.w.Frame()
	if *writes != 0 || d.open {
		t.Fatalf("an Ok without a change wrote %d times; the dialog is open: %v", *writes, d.open)
	}
	ts.openSettings("s1")
	ts.w.Frame()
	d.rules.setNumber(0, 0, true, 12) // the fast length
	d.fee.SetText("0.25")
	d.marks.Value = false
	press(t, ts.w, "Cancel")
	ts.w.Frame()
	if *writes != 0 || strategyParams(t, ts) != before {
		t.Fatalf("Cancel wrote %d times", *writes)
	}
	ts.openSettings("s1")
	ts.w.Frame()
	if d.fee.Text() != "0" {
		t.Errorf("opened again after Cancel the commission is %q", d.fee.Text())
	}
	d.rules.setNumber(0, 0, true, 12)
	d.fee.SetText("0.25")
	d.marks.Value = false
	press(t, ts.w, "Ok")
	ts.w.Frame()
	got := strategyParams(t, ts)
	if *writes != 1 {
		t.Errorf("Ok wrote %d times, want once", *writes)
	}
	var p struct {
		Indicators map[string]struct {
			ID     string
			Params map[string]float64
		}
		EntryLong []struct{ Left, Op, Right string }
		ExitLong  []struct{ Left, Op, Right string }
		FeePct    float64
		Marks     *bool
	}
	if err := json.Unmarshal([]byte(got), &p); err != nil {
		t.Fatal(err)
	}
	if p.FeePct != 0.25 || p.Marks == nil || *p.Marks || p.Indicators["ema_12"].Params["length"] != 12 || len(p.EntryLong) != 1 || p.EntryLong[0].Left != "ema_12.value" ||
		p.ExitLong[0].Left != "ema_9.value" || p.ExitLong[0].Right != "ema_21.value" {
		t.Errorf("after Ok the study has %s", got)
	}
	if strategyStudies(ts)[0].UID == nil || *strategyStudies(ts)[0].UID != "s1" || len(ts.shown.Indicators) != 2 {
		t.Error("Ok replaced the study or lost the chart's EMA")
	}
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	if run := ts.slot.strat.run; run == nil || run.Err != nil || run.marks {
		t.Errorf("the report after Ok is %+v", run)
	}
}

// Save as writes the form's strategy under its name among the saved ones, where today's browser version
// and the Indicators dialog list it, and leaves the others.
func TestSaveAsWritesStrategies(t *testing.T) {
	ts := strategyDialogShell(t, nil)
	d := &ts.stratDialog
	d.fee.SetText("0.4")
	d.marks.Value = false
	writes := storeWrites(t, ts)
	d.saveAs("Mine C")
	if *writes != 1 {
		t.Errorf("Save as wrote %d times", *writes)
	}
	saved := ts.savedStrategies()
	if !slices.Equal(saved.Keys(), []string{"Mine A", "Mine B", "Mine C"}) {
		t.Fatalf("the saved strategies are %q", saved.Keys())
	}
	got, _ := backtest.Marshal(backtest.Prop(saved, "Mine C"))
	if !strings.Contains(string(got), `"feePct":0.4`) || strings.Contains(string(got), "marks") || !strings.HasPrefix(string(got), `{"indicators":{"fast":`) {
		t.Errorf("Mine C is saved as %s", got)
	}
	var names []string
	for _, it := range strategyItems(ts.Shell) {
		names = append(names, it.Name)
	}
	if !slices.Contains(names, "Mine C") {
		t.Errorf("the Indicators dialog lists %q", names)
	}
	// The same name again replaces it, in its place.
	d.fee.SetText("0.5")
	d.saveAs("Mine A")
	if saved = ts.savedStrategies(); !slices.Equal(saved.Keys(), []string{"Mine A", "Mine B", "Mine C"}) || backtest.Num(backtest.Prop(backtest.Prop(saved, "Mine A"), "feePct")) != 0.5 {
		t.Errorf("saved again, the strategies are %q", saved.Keys())
	}
}

// fakeImports is a shell.Imports that answers with what it was given.
type fakeImports struct {
	rules  string
	err    error
	name   string
	csv    string
	called chan struct{}
}

func (f *fakeImports) Bars(context.Context, string, []byte) (string, error) {
	return "", errors.New("not here")
}

func (f *fakeImports) Signal(_ context.Context, name string, csv []byte) (json.RawMessage, error) {
	f.name, f.csv = name, string(csv)
	defer close(f.called)
	return json.RawMessage(f.rules), f.err
}

// Import signal sends the chosen file to the binary's import and loads the rules that come back into the
// form, under the file's name; Ok puts them on the chart.
func TestImportSignalLoadsRules(t *testing.T) {
	rules := `{"indicators":{"signal":{"id":"custom:signal-mine"}},"entryLong":[{"left":"signal","op":">","right":0}],"exitLong":[{"left":"signal","op":"<=","right":0}],` +
		`"entryShort":[{"left":"signal","op":"<","right":0}],"exitShort":[{"left":"signal","op":">=","right":0}]}`
	imp := &fakeImports{rules: rules, called: make(chan struct{})}
	files := &fakeFiles{open: func(exts []string) (string, []byte, error) {
		if !slices.Contains(exts, ".csv") {
			return "", nil, errors.New("no csv asked for")
		}
		return "mine.csv", []byte("time,position\n1,1\n"), nil
	}}
	ts := strategyDialogShell(t, func(_ *fakeData, c *Config) { c.Files, c.Imports = files, imp })
	d := &ts.stratDialog
	press(t, ts.w, "Import signal (CSV)…")
	select {
	case <-imp.called:
	case <-time.After(5 * time.Second):
		t.Fatal("the import wasn't asked")
	}
	deadline := time.Now().Add(5 * time.Second)
	for d.name != "Signal mine" && time.Now().Before(deadline) {
		ts.w.Frame()
		time.Sleep(time.Millisecond)
	}
	if imp.name != "mine.csv" || imp.csv != "time,position\n1,1\n" || d.name != "Signal mine" {
		t.Fatalf("the import got %q and %q; the form is %q", imp.name, imp.csv, d.name)
	}
	// The import's rules, with the money the form always writes, at TradingView's defaults, and settingsKey.
	want := strings.TrimSuffix(rules, "}") + `,"initialCapital":100000,"positionPct":100,"feePct":0,"slippagePct":0,"spreadPct":0,"settingsVersion":2}`
	if got, _ := backtest.Marshal(d.result()); string(got) != want {
		t.Errorf("the form has\n%s\nwant the import's rules\n%s", got, want)
	}
	press(t, ts.w, "Ok")
	ts.w.Frame()
	got := strategyStudies(ts)
	if len(got) != 1 || *got[0].ID != "strategy:Signal mine" || string(got[0].Params) != want {
		t.Errorf("after Ok the pane's strategy is %+v", got)
	}
	// Without Files or Imports there is no button.
	plain := strategyDialogShell(t, nil)
	if _, ok := plain.w.FindButton("Import signal (CSV)…"); ok {
		t.Error("a shell without Imports has the import button")
	}
}

// spreadData is a Data that also reads a spread.
type spreadData struct {
	*fakeData
	asked chan string
}

func (d spreadData) Spread(_ context.Context, symbol string) (Spread, error) {
	d.asked <- symbol
	return Spread{Symbol: symbol, Bid: 100, Ask: 100.5, SpreadPct: 0.4987, Source: "Binance"}, nil
}

// Live spread reads the chart's symbol's bid and ask through the binary's Data and puts their spread in the
// field with two figures, as today's button does; a Data that reads none has no button.
func TestLiveSpreadFillsTheField(t *testing.T) {
	asked := make(chan string, 1)
	ts := strategyDialogShell(t, func(f *fakeData, c *Config) { c.Data = spreadData{f, asked} })
	d := &ts.stratDialog
	press(t, ts.w, "Properties")
	ts.w.Frame()
	press(t, ts.w, "Live spread")
	select {
	case symbol := <-asked:
		if symbol != "BINANCE:BTCUSDT" {
			t.Errorf("the spread was asked for %q", symbol)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the spread wasn't asked for")
	}
	deadline := time.Now().Add(5 * time.Second)
	for d.spread.Text() != "0.5" && time.Now().Before(deadline) {
		ts.w.Frame()
		time.Sleep(time.Millisecond)
	}
	if d.spread.Text() != "0.5" || backtest.Prop(d.result(), "spreadPct") != 0.5 {
		t.Errorf("the field has %q and the strategy %v", d.spread.Text(), backtest.Prop(d.result(), "spreadPct"))
	}
	plain := strategyDialogShell(t, nil)
	press(t, plain.w, "Properties")
	plain.w.Frame()
	if _, ok := plain.w.FindButton("Live spread"); ok {
		t.Error("a Data without a spread has the button")
	}
}

// The dialog is as high as its tab: on Properties its foot follows the last setting, without the room the
// rule builder of Inputs takes, and the card's top stays where it was, as TradingView's settings do.
func TestPropertiesHasNoEmptyArea(t *testing.T) {
	ts := strategyDialogShell(t, nil)
	d := &ts.stratDialog
	inputs := d.dialog.Rect()
	press(t, ts.w, "Properties")
	ts.w.Frame()
	ts.w.Frame()
	props := d.dialog.Rect()
	fills, ok := ts.w.Find("Fill orders")
	okBtn, ok2 := ts.w.FindButton("Ok")
	if !ok || !ok2 {
		t.Fatal("Properties has no Fill orders, or the dialog no Ok")
	}
	if gap := okBtn.Min.Y - fills.Max.Y; gap > 80 {
		t.Errorf("between Fill orders (%v) and Ok (%v) there are %d px", fills, okBtn, gap)
	}
	if props.Min.Y != inputs.Min.Y || props.Dy() >= inputs.Dy() {
		t.Errorf("on Inputs the card is %v and on Properties %v", inputs, props)
	}
}
