package shell

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/state"
)

// The exit check of strategies and the Strategy Tester (stage 4, PR 10): a strategy added from the
// Indicators dialog, edited on Inputs and Properties, read on every tab, exported and checked, is there
// again, with its params and the saved strategies, in a shell opened on the same store.
func TestExitTester(t *testing.T) {
	// What this pull request registers is there, and nothing was registered twice.
	if _, ok := bottomTabs.find(testerTabID); !ok {
		t.Error("the Strategy Tester isn't a bottom-panel tab")
	}
	if _, ok := pickerSources.find("strategies"); !ok {
		t.Error("Strategies isn't a source of the Indicators dialog")
	}
	if k, ok := studyKindOf("strategy:x"); !ok || k.Run != nil || k.Dialog == nil {
		t.Error("strategy: isn't a study kind that runs itself and has its own dialog")
	}
	for _, c := range registryConflicts {
		if strings.Contains(c, "tester") || strings.Contains(c, "strateg") {
			t.Errorf("registered twice: %s", c)
		}
	}

	files := &fakeFiles{}
	store, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	setup := func(f *fakeData, c *Config) {
		f.bars = wavyBars(400, testStart.Add(-30*time.Minute))
		c.Files = files
	}
	store.Update("test", func(st *state.State) {
		seed, err := state.Parse([]byte(`{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[]}],"settings":{"volume":false},` + savedStrategies + `}`))
		if err != nil {
			t.Fatal(err)
		}
		*st = *seed
	})
	ts := openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, setup)
	waitForAll(t, ts)
	ts.awaitDefs(t, 1)

	// Added from the dialog: the study, its marks, the tester.
	press(t, ts.w, "Indicators")
	ts.w.Frame()
	press(t, ts.w, "Strategies")
	ts.w.Frame()
	clickText(t, ts, "EMA cross (9/21)")
	ts.picker.dialog.Close(&ts.host)
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	first := ts.slot.strat.run
	if first == nil || first.Err != nil || ts.bottomOpen() != testerTabID || len(ts.chart.TradeMarks("strategy:EMA cross (9/21)")) == 0 {
		t.Fatalf("after the add the report is %+v and the panel on %q", first, ts.bottomOpen())
	}
	uid := *strategyStudies(ts)[0].UID

	// Its fast length on Inputs and its commission on Properties, in one Ok.
	press(t, ts.w, "Strategy settings")
	ts.w.Frame()
	d := &ts.stratDialog
	if !d.open {
		t.Fatal("the tester's settings button didn't open the dialog")
	}
	d.rules.setNumber(0, 0, true, 5)
	press(t, ts.w, "Properties")
	ts.w.Frame()
	d.fee.SetText("0.3")
	d.saveAs("Fast cross")
	press(t, ts.w, "Ok")
	ts.w.Frame()
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	run := ts.slot.strat.run
	if run == first || run.Err != nil || run.Name != "Fast cross" || !strings.Contains(run.Result.Stats.FeesAndSlippage, "0.3% fee") {
		t.Fatalf("after Ok the report is %+v", run)
	}
	want, err := backtest.Backtest(run.Bars, run.Strategy, backtest.Options{Symbol: "BINANCE:BTCUSDT", Tf: "1h"})
	if err != nil || asJSON(t, want.Stats) != asJSON(t, run.Result.Stats) || asJSON(t, want.Trades) != asJSON(t, run.Result.Trades) {
		t.Errorf("the report isn't the engine's for the study's params (%v)", err)
	}

	// Each tab, the export and the quant checks.
	for _, tab := range testerTabs {
		press(t, ts.w, tab)
		ts.w.Frame()
		ts.w.Frame()
		if ts.tester.tabs.Labels[ts.tester.tabs.Selected] != tab {
			t.Errorf("the tab %q didn't open", tab)
		}
	}
	press(t, ts.w, quantRunName)
	waitForQuant(t, ts)
	if q := &ts.slot.strat.quant; q.res == nil || q.err != nil || len(q.res.Gates) == 0 {
		t.Errorf("the quant checks ended with %+v, %v", q.res, q.err)
	}
	ts.exportTrades()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if name, _ := files.last(); name != "" || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if name, data := files.last(); name != "BTCUSDT-1h-trades.csv" || string(data) != backtest.TradesCSV(listedTrades(run.Result)) {
		t.Errorf("the export wrote %q", name)
	}
	params := strategyParams(t, ts)
	saved := ts.savedStrategies().Keys()
	if !slices.Equal(saved, []string{"Mine A", "Mine B", "Fast cross"}) {
		t.Errorf("the saved strategies are %q", saved)
	}
	if err := store.Flush(); err != nil {
		t.Fatal(err)
	}
	ts.Close()

	// Again on the same store: the study, its params and the saved strategies, and the same report.
	again := openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, setup)
	waitForAll(t, again)
	waitForStudies(t, again)
	waitForStrategy(t, again)
	got := strategyStudies(again)
	if len(got) != 1 || *got[0].UID != uid || *got[0].ID != "strategy:Fast cross" || string(got[0].Params) != params {
		t.Fatalf("opened again the pane's strategy is %+v", got)
	}
	if !slices.Equal(again.savedStrategies().Keys(), saved) {
		t.Errorf("opened again the saved strategies are %q", again.savedStrategies().Keys())
	}
	if r := again.slot.strat.run; r == nil || r.Err != nil || asJSON(t, r.Result.Stats) != asJSON(t, run.Result.Stats) {
		t.Errorf("opened again the report is %+v", r)
	}
	// Today's browser version lists the same saved strategies, each in the format it writes.
	var raw []byte
	store.View(func(st *state.State) { raw = slices.Clone(st.Strategies) })
	if !strings.Contains(string(raw), `"Fast cross":{"indicators":{"ema_5":{"id":"ema","params":{"length":5}}`) || strings.Contains(string(raw), marksKey+`"`) {
		t.Errorf("the state's strategies are %s", raw)
	}
}
