package shell

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"image"
	"image/color"
	"math"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// emaAndRSI is a chart of A:ONE on 1h with an EMA 21 and an RSI, without the volume, so that the EMA's row
// is the price pane's first under the title.
const emaAndRSI = `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[` +
	`{"uid":"e1","id":"ema","params":{"length":21}},{"uid":"r1","id":"rsi","params":{}}]}],` +
	`"settings":{"volume":false}}`

// btcEMAAndRSI is the default symbol's 1D chart with an EMA 21 and an RSI, for the tests of what a window with
// indicators does when nothing happens.
const btcEMAAndRSI = `"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D","indicators":[` +
	`{"uid":"e1","id":"ema","params":{"length":21}},{"uid":"r1","id":"rsi","params":{}}]}]`

// waitForStudies lays out frames until no load and no run is in flight or due, and the last run's result is
// on the chart: a frame that began with nothing in flight or due took what had ended, and started nothing.
func waitForStudies(t *testing.T, ts *testShell) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		idle := ts.loads.Pending() == "" && ts.studies.runs.Pending() == "" && !ts.studies.rerun.Load() &&
			!ts.studies.due && !ts.dirty.Load()
		ts.w.Frame()
		if idle && !ts.studies.due && ts.loads.Pending() == "" && ts.studies.runs.Pending() == "" {
			return
		}
		select {
		case <-ts.data.woke:
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("the indicators weren't computed")
		}
	}
}

// openStudies is a shell on stateJSON whose bars have loaded and whose indicators were computed. setup, when
// not nil, changes the data first.
func openStudies(t *testing.T, stateJSON string, setup func(*fakeData)) *testShell {
	t.Helper()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		if setup != nil {
			setup(f)
		}
	})
	waitForStudies(t, ts)
	return ts
}

// studyNames is the names of the chart's studies with their panes, "EMA 21@0".
func studyNames(c *chart.Chart) []string {
	var out []string
	for _, s := range c.Studies() {
		out = append(out, s.Name+" "+s.Args+"@"+string(rune('0'+s.Pane)))
	}
	return out
}

// studyByID is the chart's study with that uid.
func studyByID(t *testing.T, c *chart.Chart, uid string) chart.Study {
	t.Helper()
	for _, s := range c.Studies() {
		if s.ID == uid {
			return s
		}
	}
	t.Fatalf("no study %s among %v", uid, studyNames(c))
	return chart.Study{}
}

// paneIndicators is the state's indicators of its first pane, as JSON values.
func paneIndicators(t *testing.T, ts *testShell) []any {
	t.Helper()
	m := written(t, ts)
	panes, _ := m["panes"].([]any)
	if len(panes) == 0 {
		t.Fatalf("no panes in %v", m)
	}
	inds, _ := panes[0].(map[string]any)["indicators"].([]any)
	return inds
}

// legendButton moves the pointer along the legend's row whose middle is y dp under the chart's top, from
// its name to the right, until it is on button act, and returns the button's middle in the window.
func legendButton(t *testing.T, ts *testShell, y float32, act chart.LegendAct) (float32, float32) {
	t.Helper()
	r := ts.regions.chart
	for x := float32(r.Min.X + 10); x < float32(r.Min.X+500); x += 2 {
		ts.w.Move(x, float32(r.Min.Y)+y)
		if a, br, ok := ts.chart.LegendHover(); ok && a == act {
			br = br.Add(r.Min)
			return float32(br.Min.X+br.Max.X) / 2, float32(br.Min.Y+br.Max.Y) / 2
		}
	}
	t.Fatalf("no button %d on the legend's row at %v dp", act, y)
	return 0, 0
}

// The legend's rows at 1×, as Task 39 measured them: the title's row from 4 dp, then a row of 24 dp each.
const (
	firstRow  = 40 // the middle of the first row under the title
	secondRow = 64
)

func TestStudiesFollowTheState(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	if got, want := studyNames(ts.chart), []string{"EMA 21 close@0", "RSI 14 close 14@1"}; !slices.Equal(got, want) {
		t.Fatalf("studies %v, want %v", got, want)
	}
	ema := studyByID(t, ts.chart, "e1")
	if ema.Name != "EMA" || ema.Args != "21 close" {
		t.Errorf("the EMA's row says %q and %q, want EMA and 21 close", ema.Name, ema.Args)
	}
	if len(ema.Series) != 1 || ema.Series[0].Kind != chart.LineSeries || len(ema.Series[0].Values) != len(openBars) {
		t.Fatalf("the EMA's series %+v", ema.Series)
	}
	want, _ := ta.Compute("ema", openBars, map[string]any{"length": 21.0})
	for i, v := range ema.Series[0].Values {
		if w := want.Series["value"][i]; v != w && !(math.IsNaN(v) && math.IsNaN(w)) {
			t.Fatalf("the EMA's value %d is %v, want %v", i, v, w)
		}
	}
	if c := ema.Series[0].Color; c != (color.NRGBA{0x29, 0x62, 0xff, 0xff}) {
		t.Errorf("the EMA's colour is %v", c)
	}
	rsi := studyByID(t, ts.chart, "r1")
	if rsi.Name != "RSI" || rsi.Pane != 1 || !slices.Equal(rsi.Levels, []float64{30, 50, 70}) || len(rsi.Series) != 2 {
		t.Errorf("the RSI is %q on pane %d with levels %v", rsi.Name, rsi.Pane, rsi.Levels)
	}
	if ema.Generation != ts.chart.Generation() || ema.Pending || rsi.Pending {
		t.Errorf("the studies are of generation %d, the chart's is %d; pending %v %v", ema.Generation, ts.chart.Generation(), ema.Pending, rsi.Pending)
	}
}

// A chart with nothing saved has the volume alone, as on tradingview.com, and a saved one what it has.
func TestANewChartHasTheVolumeOnly(t *testing.T) {
	for _, state := range []string{"", `{"settings":{"theme":"light"}}`, `{"panes":[]}`} {
		ts := openStudies(t, state, nil)
		if got := studyNames(ts.chart); len(got) != 0 || !ts.chart.ShowVolume {
			t.Errorf("state %q: studies %v, volume %v", state, got, ts.chart.ShowVolume)
		}
	}
	ts := openStudies(t, emaAndRSI, nil)
	if got := studyNames(ts.chart); len(got) != 2 || ts.chart.ShowVolume {
		t.Errorf("a saved chart: studies %v, volume %v", got, ts.chart.ShowVolume)
	}
}

func TestRunsAreOffTheUIThread(t *testing.T) {
	var gate atomic.Pointer[chan struct{}]
	ts := openStudies(t, emaAndRSI, func(f *fakeData) {
		f.compute = func(ctx context.Context, id string, bars []series.Candle, p map[string]any) (*ta.Result, error) {
			if g := gate.Load(); g != nil {
				select {
				case <-*g:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return ta.Compute(id, bars, p)
		}
	})
	old := ts.chart.Studies()
	g := make(chan struct{})
	gate.Store(&g)
	ts.addIndicator("sma")
	start := time.Now()
	for range 5 {
		ts.w.Frame()
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("five frames took %v while the run waits", d)
	}
	if ts.studies.runs.Pending() == "" {
		t.Fatal("no run is in flight")
	}
	if got := ts.chart.Studies(); len(got) != len(old) || &got[0] != &old[0] {
		t.Errorf("the chart has %v while the run waits, want what it had", studyNames(ts.chart))
	}
	close(g)
	waitForStudies(t, ts)
	if got := studyNames(ts.chart); len(got) != 3 || got[2][:3] != "SMA" {
		t.Errorf("after the run %v", got)
	}
}

func TestNewestRunWins(t *testing.T) {
	var block atomic.Bool
	blocked, cancelled := make(chan struct{}, 1), make(chan error, 4)
	ts := openStudies(t, emaAndRSI, func(f *fakeData) {
		f.compute = func(ctx context.Context, id string, bars []series.Candle, p map[string]any) (*ta.Result, error) {
			if block.Swap(false) {
				blocked <- struct{}{}
				<-ctx.Done()
				cancelled <- ctx.Err()
				// What a run that was cancelled brings is dropped: these values would show if it weren't.
				r := ta.NewResult()
				r.Series["value"] = make([]float64, len(bars))
				return r, nil
			}
			return ta.Compute(id, bars, p)
		}
	})
	block.Store(true)
	ts.setIndicator("e1", map[string]any{"length": 50}, nil, "")
	ts.w.Frame()
	if ts.studies.runs.Pending() == "" {
		t.Fatal("no run is in flight")
	}
	select { // the first run waits in Compute
	case <-blocked:
	case <-time.After(5 * time.Second):
		t.Fatal("the first run didn't compute")
	}
	ts.toggleIndicator("r1")
	ts.w.Frame()
	select {
	case err := <-cancelled:
		if err != context.Canceled {
			t.Errorf("the first run ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the first run wasn't cancelled")
	}
	waitForStudies(t, ts)
	ema, rsi := studyByID(t, ts.chart, "e1"), studyByID(t, ts.chart, "r1")
	if ema.Args != "50 close" || ema.Series[0].Values[len(openBars)-1] == 0 || !rsi.Hidden {
		t.Errorf("the EMA is %q, last %v; the RSI hidden %v", ema.Args, ema.Series[0].Values[len(openBars)-1], rsi.Hidden)
	}
}

func TestComputeGoesThroughData(t *testing.T) {
	js := `{"panes":[{"symbol":"A:ONE","tf":"1h","type":"heikin","indicators":[{"uid":"e1","id":"ema","params":{}}]}]}`
	ts := openStudies(t, js, func(f *fakeData) {
		f.compute = func(_ context.Context, id string, bars []series.Candle, _ map[string]any) (*ta.Result, error) {
			r := ta.NewResult()
			r.Series["value"] = make([]float64, len(bars))
			for i := range bars {
				r.Series["value"][i] = 42
			}
			return r, nil
		}
	})
	calls := ts.data.computes()
	if len(calls) != 1 || calls[0].ID != "ema" {
		t.Fatalf("Compute was asked %v", calls)
	}
	if want := chart.DisplayBars(chart.HeikinAshi, openBars); !reflect.DeepEqual(calls[0].Bars, want) {
		t.Error("Compute didn't get Heikin Ashi's bars")
	}
	ema := studyByID(t, ts.chart, "e1")
	if v := ema.Series[0].Values; len(v) != len(openBars) || v[0] != 42 || v[len(v)-1] != 42 {
		t.Errorf("the EMA has %d values, the first %v: not Compute's", len(v), v[0])
	}
}

func TestIndicatorsChangedAsksAgain(t *testing.T) {
	mine := ta.Def{ID: "custom:mine", Name: "Mine (MINE)", Overlay: true,
		Outputs: []ta.Output{{Key: "value", Label: "Mine", Color: "rgba(255,0,0,0.5)"}}}
	var withMine atomic.Bool
	js := `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{}},` +
		`{"uid":"m1","id":"custom:mine","params":{}}]}]}`
	ts := openStudies(t, js, func(f *fakeData) {
		f.defs = func() []ta.Def {
			if withMine.Load() {
				return append(ta.All(), mine)
			}
			return ta.All()
		}
		f.compute = func(_ context.Context, id string, bars []series.Candle, p map[string]any) (*ta.Result, error) {
			if id == mine.ID {
				r := ta.NewResult()
				r.Series["value"] = make([]float64, len(bars))
				return r, nil
			}
			return ta.Compute(id, bars, p)
		}
	})
	if got := studyNames(ts.chart); len(got) != 1 {
		t.Fatalf("before the custom indicator was saved: %v", got)
	}
	ts.data.mu.Lock()
	listed := ts.data.listed
	ts.data.mu.Unlock()
	withMine.Store(true)
	done := make(chan struct{})
	go func() { ts.IndicatorsChanged(); close(done) }()
	<-done
	waitForStudies(t, ts)
	m := studyByID(t, ts.chart, "m1")
	if m.Name != "MINE" || m.Series[0].Color != (color.NRGBA{255, 0, 0, 128}) {
		t.Errorf("the custom indicator is %q in %v", m.Name, m.Series[0].Color)
	}
	ts.data.mu.Lock()
	again := ts.data.listed
	ts.data.mu.Unlock()
	if again != listed+1 {
		t.Errorf("Indicators was asked %d times after IndicatorsChanged, want once", again-listed)
	}
	// Another run doesn't ask again.
	ts.toggleIndicator("e1")
	waitForStudies(t, ts)
	ts.data.mu.Lock()
	defer ts.data.mu.Unlock()
	if ts.data.listed != again {
		t.Errorf("a run without a change asked for the list")
	}
}

func TestAddIndicator(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{},"z":[1]}]}]}`, nil)
	uid := ts.addIndicator("ema")
	if !regexp.MustCompile(`^i[0-9a-z]{9,}$`).MatchString(uid) || uid == "e1" {
		t.Errorf("the new uid is %q", uid)
	}
	inds := paneIndicators(t, ts)
	if !isJSON(t, inds, `[{"uid":"e1","id":"ema","params":{},"z":[1]},{"uid":"`+uid+`","id":"ema","params":{}}]`) {
		t.Errorf("the state's indicators are %v", inds)
	}
	ts.w.Frame()
	if _, ok := ts.w.Find("Added Exponential Moving Average (EMA)"); !ok {
		t.Error("no toast")
	}
	waitForStudies(t, ts)
	if got := studyNames(ts.chart); len(got) != 2 {
		t.Errorf("studies %v", got)
	}
}

func TestRemoveFromTheLegend(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	ts.w.Click(legendButton(t, ts, firstRow, chart.ActRemove))
	inds := paneIndicators(t, ts)
	if !isJSON(t, inds, `[{"uid":"r1","id":"rsi","params":{}}]`) {
		t.Errorf("after Remove on the EMA's row the state has %v", inds)
	}
	waitForStudies(t, ts)
	if got := studyNames(ts.chart); len(got) != 1 || ts.chart.Studies()[0].ID != "r1" {
		t.Errorf("studies %v", got)
	}
}

func TestHideFromTheLegend(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	x, y := legendButton(t, ts, firstRow, chart.ActHide)
	// Its tooltip says what it does, after the hover delay.
	ts.w.Advance(600 * time.Millisecond)
	if _, ok := ts.w.Find("Hide"); !ok {
		t.Errorf("no tooltip on Hide: %v", ts.w.Texts())
	}
	ts.w.Click(x, y)
	if inds := paneIndicators(t, ts); !isJSON(t, inds[0], `{"uid":"e1","id":"ema","params":{"length":21},"hidden":true}`) {
		t.Errorf("after Hide the EMA is %v", inds[0])
	}
	waitForStudies(t, ts)
	if !studyByID(t, ts.chart, "e1").Hidden || ts.chart.LegendTip() != "Show" {
		t.Errorf("the EMA hidden %v, the tooltip %q", studyByID(t, ts.chart, "e1").Hidden, ts.chart.LegendTip())
	}
	// Show writes hidden false, as the browser does.
	ts.w.Click(legendButton(t, ts, firstRow, chart.ActHide))
	if inds := paneIndicators(t, ts); !isJSON(t, inds[0], `{"uid":"e1","id":"ema","params":{"length":21},"hidden":false}`) {
		t.Errorf("after Show the EMA is %v", inds[0])
	}
	waitForStudies(t, ts)
	if studyByID(t, ts.chart, "e1").Hidden {
		t.Error("the EMA is still hidden")
	}
}

// The volume's row has an indicator's buttons: Hide keeps the row with Show, as TradingView keeps it, and
// Remove takes it away. Both write the browser's settings.volume, and nothing else: what the window shows of
// a state is what the browser shows of it, whatever came before.
func TestHideAndRemoveTheVolume(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[]}],"settings":{"theme":"dark"}}`, nil)
	ts.w.Click(legendButton(t, ts, firstRow, chart.ActHide))
	if m := written(t, ts); !isJSON(t, m["settings"], `{"theme":"dark","volume":false,"utc":false}`) { // and the zone, at the first save
		t.Errorf("after Hide the settings are %v", m["settings"])
	}
	ts.w.Frame()
	if ts.chart.ShowVolume || !ts.chart.VolumeHidden {
		t.Errorf("the chart shows the volume %v, its row hidden %v", ts.chart.ShowVolume, ts.chart.VolumeHidden)
	}
	x, y := legendButton(t, ts, firstRow, chart.ActHide)
	if tip := ts.chart.LegendTip(); tip != "Show" {
		t.Errorf("the hidden volume's first button is %q", tip)
	}
	ts.w.Click(x, y)
	if m := written(t, ts); !isJSON(t, m["settings"], `{"theme":"dark","volume":true,"utc":false}`) {
		t.Errorf("after Show the settings are %v", m["settings"])
	}
	ts.w.Click(legendButton(t, ts, firstRow, chart.ActRemove))
	if m := written(t, ts); !isJSON(t, m["settings"], `{"theme":"dark","volume":false,"utc":false}`) {
		t.Errorf("after Remove the settings are %v", m["settings"])
	}
	ts.w.Frame()
	if ts.chart.ShowVolume || ts.chart.VolumeHidden {
		t.Error("a removed volume still has its row")
	}

	// Hidden here, then shown and turned off again in the browser's settings: the browser shows no volume,
	// and neither does the window.
	patch(t, ts, "settings", `{"theme":"dark","volume":true}`)
	ts.w.Frame()
	ts.w.Click(legendButton(t, ts, firstRow, chart.ActHide))
	ts.w.Frame()
	if !ts.chart.VolumeHidden {
		t.Fatal("Hide didn't keep the row")
	}
	patch(t, ts, "settings", `{"theme":"dark","volume":true}`)
	ts.w.Frame()
	patch(t, ts, "settings", `{"theme":"dark","volume":false}`)
	ts.w.Frame()
	if ts.chart.ShowVolume || ts.chart.VolumeHidden {
		t.Errorf("after the browser's settings turned the volume on and off the window shows it %v, its row %v",
			ts.chart.ShowVolume, ts.chart.VolumeHidden)
	}
	// A file that says the volume is off shows none, as in the browser, also with a key of an earlier build.
	again := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h"}],"settings":{"volume":false,"volumeHidden":true}}`, nil)
	if again.chart.ShowVolume || again.chart.VolumeHidden {
		t.Error("a state with the volume off has a volume row")
	}
}

// A custom indicator saved elsewhere reaches the list on a chart without indicators too, where no run asks
// for the list: its name is in the toast when it is added.
func TestIndicatorsChangedReachesAnEmptyChart(t *testing.T) {
	mine := ta.Def{ID: "custom:mine", Name: "Mine (MINE)", Overlay: true, Outputs: []ta.Output{{Key: "value"}}}
	var withMine atomic.Bool
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[]}]}`, func(f *fakeData) {
		f.defs = func() []ta.Def {
			if withMine.Load() {
				return append(ta.All(), mine)
			}
			return ta.All()
		}
	})
	withMine.Store(true)
	ts.IndicatorsChanged()
	deadline := time.Now().Add(5 * time.Second)
	for ts.defName(mine.ID) != mine.Name && time.Now().Before(deadline) {
		select {
		case <-ts.data.woke:
		case <-time.After(10 * time.Millisecond):
		}
		ts.w.Frame()
	}
	ts.addIndicator(mine.ID)
	ts.w.Frame()
	if _, ok := ts.w.Find("Added Mine (MINE)"); !ok {
		t.Errorf("the toast isn't \"Added Mine (MINE)\": %v", ts.w.Texts())
	}
}

// A click on the legend's title opens symbol search, as on TradingView.
func TestTheLegendsTitleOpensSymbolSearch(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	r := ts.regions.chart
	ts.w.Click(float32(r.Min.X+20), float32(r.Min.Y+16))
	ts.w.Frame()
	if !ts.searchOpen() {
		t.Error("a click on the title didn't open symbol search")
	}
}

// Removing an indicator leaves one built on it, which says that its source is missing, as in the browser.
func TestAChildOfARemovedIndicator(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"r1","id":"rsi","params":{}},{"uid":"s1","id":"sma","params":{"source":"ind:r1:value"}}]}]}`, nil)
	ts.removeIndicator("r1")
	waitForStudies(t, ts)
	if s := studyByID(t, ts.chart, "s1"); s.Err != "Its source indicator is missing" || len(ts.chart.Studies()) != 1 {
		t.Errorf("the SMA of the removed RSI says %q among %v", s.Err, studyNames(ts.chart))
	}
}

// A run whose time runs out gives each of the pane's indicators, as the run had them, a row with the error,
// and none of them waits: a removed one has no row, one added just before has one.
func TestAWholeRunThatFails(t *testing.T) {
	var hang atomic.Bool
	ts := openStudies(t, emaAndRSI, func(f *fakeData) {
		f.compute = func(ctx context.Context, id string, bars []series.Candle, p map[string]any) (*ta.Result, error) {
			if hang.Load() {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return ta.Compute(id, bars, p)
		}
	})
	quiet(t)
	hang.Store(true)
	ts.studies.runs.Timeout = 50 * time.Millisecond
	ts.removeIndicator("r1")
	uid := ts.addIndicator("sma")
	waitForStudies(t, ts)
	got := ts.chart.Studies()
	if len(got) != 2 || got[0].ID != "e1" || got[1].ID != uid {
		t.Fatalf("after a run that failed the studies are %v", studyNames(ts.chart))
	}
	for _, s := range got {
		if s.Err != "Couldn't compute it: no answer in time" || s.Pending || s.Name == "" {
			t.Errorf("%s (%s) says %q, pending %v", s.ID, s.Name, s.Err, s.Pending)
		}
	}
}

// A chart load drops the other timeframes' bars, and cancels a load of them that is still running.
func TestAChartLoadCancelsTheOtherTimeframesLoad(t *testing.T) {
	gate := make(chan struct{})
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{},"tf":"1D"}]}]}`,
		func(f *fakeData) {
			f.tfBars = map[string][]series.Candle{"1D": dailyBars(60)}
			f.gates = map[string]chan struct{}{"1D": gate}
			f.gateEnded = make(chan error, 4)
		})
	ts.setSymbol("B:TWO")
	waitForStudies(t, ts)
	select {
	case err := <-ts.data.gateEnded:
		if err != context.Canceled {
			t.Errorf("the 1D load of A:ONE ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the 1D load of A:ONE wasn't cancelled")
	}
	close(gate)
}

// The collapse button under the price pane's rows hides them, and the window remembers it.
func TestCollapseIsRemembered(t *testing.T) {
	prefs := &memPrefs{}
	ts := openTestShell(t, emaAndRSI, prefs, image.Pt(1280, 800), 1)
	waitForStudies(t, ts)
	ts.w.Click(legendButton(t, ts, secondRow, chart.ActCollapse))
	if !ts.chart.LegendCollapsed {
		t.Fatal("the rows weren't collapsed")
	}
	ts.Close()
	if b, _ := prefs.saved(); !isJSON(t, mustJSON(t, b), `{"legendCollapsed":true}`) {
		t.Errorf("the preferences are %s", b)
	}
	again := openTestShell(t, emaAndRSI, prefs, image.Pt(1280, 800), 1)
	if !again.chart.LegendCollapsed {
		t.Error("a new window doesn't remember it")
	}
}

func mustJSON(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// An indicator the desktop doesn't know (a custom one whose file is gone) has no study and no row, and
// stays in the state as it was through the changes to the others.
func TestAnUnknownIndicatorIsKept(t *testing.T) {
	const gone = `{"uid":"i1","id":"custom:gone","params":{"x":1},"extra":true}`
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+gone+`,`+
		`{"uid":"e1","id":"ema","params":{},"colors":{"value":"#ff0000"}}]}]}`, nil)
	if got := studyNames(ts.chart); len(got) != 1 || ts.chart.Studies()[0].ID != "e1" {
		t.Fatalf("studies %v", got)
	}
	if c := ts.chart.Studies()[0].Series[0].Color; c != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("the EMA's own colour is %v", c)
	}
	uid := ts.addIndicator("rsi")
	waitForStudies(t, ts)
	ts.removeIndicator(uid)
	ts.toggleIndicator("e1")
	waitForStudies(t, ts)
	inds := paneIndicators(t, ts)
	if len(inds) != 2 || !isJSON(t, inds[0], gone) {
		t.Errorf("the unknown indicator is now %v", inds)
	}
	if got := studyNames(ts.chart); len(got) != 1 {
		t.Errorf("studies %v", got)
	}
}

func TestTypeChangeRecomputes(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{}}]}]}`, nil)
	ts.setType(chart.Renko)
	waitForStudies(t, ts)
	bricks := chart.DisplayBars(chart.Renko, openBars)
	if len(bricks) == len(openBars) {
		t.Fatal("the test's bars make as many bricks as bars")
	}
	ema := studyByID(t, ts.chart, "e1")
	want, _ := ta.Compute("ema", bricks, nil)
	if !slices.EqualFunc(ema.Series[0].Values, want.Series["value"], func(a, b float64) bool {
		return a == b || math.IsNaN(a) && math.IsNaN(b)
	}) || ema.Pending || ema.Generation != ts.chart.Generation() {
		t.Errorf("on Renko the EMA has %d values (pending %v), want the %d bricks'", len(ema.Series[0].Values), ema.Pending, len(bricks))
	}
}

func TestLiveBarsRecomputeAtMostEvery1500ms(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{}}]}]}`, nil)
	runs := func() int { return len(ts.data.computes()) }
	before := runs()
	last := openBars[len(openBars)-1]
	live := func(close float64) {
		b := last
		b.Close = close
		ts.chart.UpdateLastBar(b, nil)
		ts.onLiveBars()
		ts.w.Frame()
	}
	// The first run was at the window's first frames; 1.5 s after it a live bar starts one at once.
	ts.w.Advance(1600 * time.Millisecond)
	live(101)
	waitForStudies(t, ts)
	if got := runs() - before; got != 1 {
		t.Fatalf("after a live bar %d runs, want 1", got)
	}
	for _, d := range []time.Duration{100, 500, 400} {
		ts.w.Advance(d * time.Millisecond)
		live(102)
	}
	if got := runs() - before; got != 1 {
		t.Errorf("1 s of live bars after a run started %d more", got-1)
	}
	ts.w.Advance(500 * time.Millisecond) // 1.5 s after the last run: the frame it asked for starts one
	waitForStudies(t, ts)
	if got := runs() - before; got != 2 {
		t.Errorf("1.5 s after the last run %d runs in all, want 2", got)
	}
	ema := studyByID(t, ts.chart, "e1")
	if want, _ := ta.Compute("ema", ts.chart.Data().Bars, nil); ema.Series[0].Values[len(openBars)-1] != want.Series["value"][len(openBars)-1] {
		t.Error("the EMA wasn't computed on the live bar")
	}
	// Without live bars nothing runs.
	ts.w.Advance(5 * time.Second)
	if got := runs() - before; got != 2 {
		t.Errorf("idle, %d runs in all", got)
	}
}

// dailyBars is n daily bars, the last of which opened on the day of testStart.
func dailyBars(n int) []series.Candle {
	bars := make([]series.Candle, n)
	day := testStart.Truncate(24 * time.Hour)
	for i := range bars {
		p := 100 + float64(i%7)
		bars[i] = series.Candle{Time: day.AddDate(0, 0, i-n+1).Unix(), Open: p, High: p + 3, Low: p - 3, Close: p + 1, Volume: 50}
	}
	return bars
}

func TestHigherTimeframeLoadsItsBars(t *testing.T) {
	gate := make(chan struct{})
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{},"tf":"1D","tfWait":false}]}]}`,
		func(f *fakeData) {
			f.tfBars = map[string][]series.Candle{"1D": dailyBars(60)}
			f.gates = map[string]chan struct{}{"1D": gate}
		})
	ema := studyByID(t, ts.chart, "e1")
	if !ema.Pending || ema.Args != "9 close (1D)" {
		t.Errorf("while the 1D bars load the EMA is pending %v, %q", ema.Pending, ema.Args)
	}
	// Another run meanwhile doesn't load them again.
	ts.IndicatorsChanged()
	waitForStudies(t, ts)
	// The 1D load runs on a goroutine of its own that waitForStudies doesn't track: it asks Data when
	// it gets to it, so wait until it has before counting.
	waitForCall(t, ts, candleCall{"A:ONE", "1D", 2000})
	daily := func() (n int) {
		for _, c := range ts.data.calls() {
			if c.Tf == "1D" {
				if c != (candleCall{"A:ONE", "1D", 2000}) {
					t.Errorf("asked for %+v", c)
				}
				n++
			}
		}
		return n
	}
	if n := daily(); n != 1 {
		t.Errorf("asked %d times for the 1D bars", n)
	}
	close(gate)
	deadline := time.Now().Add(5 * time.Second)
	for studyByID(t, ts.chart, "e1").Pending && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond) // the bars come on a goroutine, which on one thread runs only while this one waits
		waitForStudies(t, ts)
	}
	ema = studyByID(t, ts.chart, "e1")
	if ema.Pending || ema.Err != "" || !finiteAt(ema.Series[0].Values, len(openBars)-1) {
		t.Errorf("after the 1D bars came the EMA is pending %v, %q", ema.Pending, ema.Err)
	}
	if n := daily(); n != 1 {
		t.Errorf("asked %d times for the 1D bars", n)
	}
	// While live bars come, bars older than a minute are fetched again.
	ts.w.Advance(61 * time.Second)
	ts.cfg.Now = func() time.Time { return testStart.Add(61 * time.Second) }
	ts.onLiveBars()
	// The load runs on a goroutine of its own, which asks the data when it gets to it.
	for deadline := time.Now().Add(5 * time.Second); daily() < 2 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	waitForStudies(t, ts)
	if n := daily(); n != 2 {
		t.Errorf("after a minute of live bars the 1D bars were asked %d times in all, want 2", n)
	}
}

func finiteAt(v []float64, i int) bool {
	return i < len(v) && !math.IsNaN(v[i]) && !math.IsInf(v[i], 0)
}

// A change from elsewhere (a browser tab adds an indicator) is computed in the window too.
func TestABrowserChangeToIndicators(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	patch(t, ts, "panes", `[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"e1","id":"ema","params":{"length":21}},{"uid":"b1","id":"macd","params":{}}]}]`)
	waitForStudies(t, ts)
	got := ts.chart.Studies()
	if len(got) != 2 || got[1].ID != "b1" || got[1].Name != "MACD" || got[1].Pane != 1 {
		t.Errorf("after the browser's change the studies are %v", studyNames(ts.chart))
	}
}

// Hidden, failed and waiting indicators keep the pane they would have, where their row stays, and one built
// on a hidden one goes there too (Ruling 1b-W).
func TestHiddenIndicatorsKeepTheirPane(t *testing.T) {
	js := `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[` +
		`{"uid":"r1","id":"rsi","params":{},"hidden":true},` +
		`{"uid":"m1","id":"macd","params":{}},` +
		`{"uid":"s1","id":"sma","params":{"source":"ind:r1:value"}},` +
		`{"uid":"h1","id":"sma","params":{},"hidden":true},` +
		`{"uid":"x1","id":"rsi","params":{},"tf":"5m"}]}]}`
	ts := openStudies(t, js, nil)
	panes := map[string]int{}
	for _, s := range ts.chart.Studies() {
		panes[s.ID] = s.Pane
	}
	want := map[string]int{"r1": 1, "m1": 2, "s1": 1, "h1": 0, "x1": 3}
	if !reflect.DeepEqual(panes, want) {
		t.Errorf("panes %v, want %v", panes, want)
	}
	if x := studyByID(t, ts.chart, "x1"); x.Err == "" || x.Pending {
		t.Errorf("an RSI on 5m of a 1h chart has no error: %+v", x)
	}
}

func TestCSSColors(t *testing.T) {
	for s, want := range map[string]color.NRGBA{
		"#2962ff":                {0x29, 0x62, 0xff, 255},
		"#FFB74D":                {0xff, 0xb7, 0x4d, 255},
		"#f00":                   {255, 0, 0, 255},
		"#f008":                  {255, 0, 0, 0x88},
		"#26a69a80":              {0x26, 0xa6, 0x9a, 0x80},
		"rgba(38,166,154,0.6)":   {38, 166, 154, 153},
		"rgb( 1, 2, 3 )":         {1, 2, 3, 255},
		"RGBA(255, 0, 0, 1.5)":   {255, 0, 0, 255},
		"rgba(300, -1, 0, 0.5)":  {255, 0, 0, 128},
		"red":                    {255, 0, 0, 255},
		" DarkSlateGrey ":        {0x2f, 0x4f, 0x4f, 255},
		"transparent":            {},
		"rgb(0 128 255 / 50%)":   {0, 128, 255, 128},
		"rgb(100%, 50%, 0%)":     {255, 128, 0, 255},
		"rgba(1 2 3)":            {1, 2, 3, 255},
		"hsl(120, 100%, 25%)":    {0, 128, 0, 255},
		"hsla(0, 100%, 50%, .5)": {255, 0, 0, 128},
		"hsl(0.5turn 100% 50%)":  {0, 255, 255, 255},
		"hsl(-120deg 100% 50%)":  {0, 0, 255, 255},
	} {
		if got, ok := cssColor(s); !ok || got != want {
			t.Errorf("%s is %v (%v), want %v", s, got, ok, want)
		}
	}
	for _, s := range []string{"", "reddish", "#12", "#12345", "#gggggg", "#123456789", "rgb(1,2)", "rgba(1,2,3,4,5)", "rgb(a,b,c)",
		"rgb(1 2 3 4)", "rgb(1 2 3 /)", "hsl(x, 1%, 1%)", "hwb(0 0% 0%)", "rgb(1,2,3"} {
		if got, ok := cssColor(s); ok {
			t.Errorf("%q is %v", s, got)
		}
	}
}

func TestNewUID(t *testing.T) {
	// web/js/chart.js: `i${Date.now().toString(36)}${(uidSeq++).toString(36)}`.
	at := time.UnixMilli(1767614400000)
	if got := newUID(at, 0); got != "imk13z4000" {
		t.Errorf("newUID is %q", got)
	}
	if got := newUID(at, 37); got != "imk13z40011" {
		t.Errorf("newUID with 37 is %q", got)
	}
	var mu sync.Mutex
	seen := map[string]bool{}
	ts := openTestShell(t, emaAndRSI, &memPrefs{}, image.Pt(1280, 800), 1)
	for range 50 {
		u := ts.nextUID()
		mu.Lock()
		if seen[u] {
			t.Fatalf("%s twice", u)
		}
		seen[u] = true
		mu.Unlock()
	}
}

// setIndicator is the browser's Apply: params and colors replaced, tf taken away for the chart's, the other
// keys kept.
func TestSetIndicator(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"e1","id":"ema","params":{"length":9},"tf":"4h","colors":{"value":"#000000"},"hidden":true,"note":"x"}]}]}`, nil)
	ts.setIndicator("e1", map[string]any{"length": 30, "source": "high"}, map[string]string{"value": "#ff9800"}, "")
	if inds := paneIndicators(t, ts); !isJSON(t, inds[0],
		`{"uid":"e1","id":"ema","params":{"length":30,"source":"high"},"colors":{"value":"#ff9800"},"hidden":true,"note":"x"}`) {
		t.Errorf("after setIndicator: %v", inds[0])
	}
	ts.setIndicator("e1", nil, nil, "1D")
	if inds := paneIndicators(t, ts); !isJSON(t, inds[0],
		`{"uid":"e1","id":"ema","params":{},"colors":{},"tf":"1D","hidden":true,"note":"x"}`) {
		t.Errorf("after setIndicator with defaults on 1D: %v", inds[0])
	}
}

// browserFile is the state the shell writes after the changes TestTheBrowserReadsWhatTheShellWrites makes,
// with the labels its legend shows: web/test/indicators.test.mjs reads it with the browser's own code.
const browserFile = "testdata/indicators-written.json"

// newUIDInFile stands for the uid addIndicator made, which has the time in it.
const newUIDInFile = "i-new"

// writeBrowserFile writes browserFile instead of comparing with it.
var writeBrowserFile = flag.Bool("write-browser-file", false, "write "+browserFile+" instead of comparing with it")

// The browser reads back what the shell writes: every entry, the keys the shell doesn't know, and the
// volume setting. The file is compared with what the shell writes now; with -write-browser-file it is
// written instead.
func TestTheBrowserReadsWhatTheShellWrites(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"i1","id":"custom:gone","params":{"x":1},"extra":true},`+
		`{"uid":"e1","id":"ema","params":{"length":21},"colors":{"value":"#ff0000"}},`+
		`{"uid":"r1","id":"rsi","params":{}},`+
		`{"uid":"s1","id":"sma","params":{"source":"ind:r1:value","length":5}}]}],"settings":{"theme":"dark"}}`, nil)
	ts.toggleIndicator("e1")
	uid := ts.addIndicator("macd")
	ts.setIndicator("r1", map[string]any{"length": 10}, map[string]string{"value": "#00ff00"}, "4h")
	ts.toggleVolume()
	waitForStudies(t, ts)
	if err := ts.store.Flush(); err != nil {
		t.Fatal(err)
	}
	var st any
	if err := json.Unmarshal([]byte(strings.ReplaceAll(string(ts.store.Raw()), uid, newUIDInFile)), &st); err != nil {
		t.Fatal(err)
	}
	dropLayouts(st)
	labels := map[string]string{}
	for _, s := range ts.chart.Studies() {
		id := s.ID
		if id == uid {
			id = newUIDInFile
		}
		labels[id] = browserLabel(ts, s.ID)
	}
	got, err := json.MarshalIndent(map[string]any{"state": st, "labels": labels}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *writeBrowserFile {
		if err := os.WriteFile(browserFile, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(browserFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("the shell writes\n%s\nand %s has\n%s", got, browserFile, want)
	}
}

// MA Cross's markers and RSI Candle Colours' bar colours reach the chart as the engine gives them, in their
// colours. With a tf, even the chart's own, they don't: the browser takes them only from an indicator
// without one.
func TestMarkersComeFromTheEngine(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"m1","id":"macross","params":{}},{"uid":"b1","id":"rsibars","params":{}},`+
		`{"uid":"m2","id":"macross","params":{},"tf":"1h"},{"uid":"b2","id":"rsibars","params":{},"tf":"1h"}]}],`+
		`"settings":{"volume":false}}`, nil)
	want, _ := ta.Compute("macross", openBars, map[string]any{})
	if len(want.Markers) == 0 {
		t.Fatal("MA Cross has no markers on the test bars")
	}
	m1 := studyByID(t, ts.chart, "m1")
	if len(m1.Markers) != len(want.Markers) {
		t.Fatalf("MA Cross has %d markers on the chart, the engine %d", len(m1.Markers), len(want.Markers))
	}
	for k, m := range m1.Markers {
		w := want.Markers[k]
		col, _ := cssColor(w.Color)
		if m.Time != w.Time || m.Position != w.Position || m.Shape != w.Shape || m.Text != w.Text || m.Color != col {
			t.Errorf("marker %d is %+v, want %+v", k, m, w)
		}
	}
	bars, _ := ta.Compute("rsibars", openBars, map[string]any{})
	b1 := studyByID(t, ts.chart, "b1")
	if len(b1.BarColors) != len(bars.BarColors) {
		t.Fatalf("%d bar colours on the chart, %d from the engine", len(b1.BarColors), len(bars.BarColors))
	}
	coloured := 0
	for i, c := range bars.BarColors {
		want := color.NRGBA{}
		if c != "" {
			want, _ = cssColor(c)
			coloured++
		}
		if b1.BarColors[i] != want {
			t.Fatalf("bar %d is %v, want %v (%q)", i, b1.BarColors[i], want, c)
		}
	}
	if coloured == 0 {
		t.Fatal("RSI Candle Colours colours no bar")
	}
	for _, uid := range []string{"m2", "b2"} {
		if s := studyByID(t, ts.chart, uid); s.Markers != nil || s.BarColors != nil {
			t.Errorf("%s with a tf has %d markers and %d bar colours", uid, len(s.Markers), len(s.BarColors))
		}
	}

	// Hidden, they are gone too.
	ts.toggleIndicator("m1")
	waitForStudies(t, ts)
	if s := studyByID(t, ts.chart, "m1"); s.Markers != nil {
		t.Errorf("a hidden MA Cross has %d markers", len(s.Markers))
	}
}

// The volume profiles in the state give the chart their profiles, with the settings their indicators
// return, on the price pane whatever else they have.
func TestProfilesFromTheState(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"v1","id":"vpvr","params":{}},`+
		`{"uid":"s1","id":"svp","params":{"period":"Week","rows":12}},`+
		`{"uid":"f1","id":"frvp","params":{"from":1767600000,"to":1767700000,"width":50}},`+
		`{"uid":"f2","id":"frvp","params":{}},`+
		`{"uid":"v2","id":"vpvr","params":{},"hidden":true}]}],"settings":{"volume":false}}`, nil)
	for _, v := range []struct {
		uid  string
		want *chart.Profile
	}{
		{"v1", &chart.Profile{Kind: chart.Visible, Rows: 24, Width: 30, ValueArea: 70}},
		{"s1", &chart.Profile{Kind: chart.Sessions, Period: "Week", Rows: 12, Width: 70, ValueArea: 70}},
		{"f1", &chart.Profile{Kind: chart.FixedRange, From: 1767600000, To: 1767700000, Rows: 24, Width: 50, ValueArea: 70}},
		{"f2", &chart.Profile{Kind: chart.FixedRange, Rows: 24, Width: 70, ValueArea: 70}},
		{"v2", nil},
	} {
		s := studyByID(t, ts.chart, v.uid)
		if (s.Profile == nil) != (v.want == nil) || s.Profile != nil && *s.Profile != *v.want {
			t.Errorf("%s has the profile %+v, want %+v", v.uid, s.Profile, v.want)
		}
		if s.Pane != 0 {
			t.Errorf("%s is on pane %d", v.uid, s.Pane)
		}
	}
}

// A fixed range profile added from the Indicators dialog starts at the bar that is clicked.
func TestAnAddedFixedRangeStartsAtTheClickedBar(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	uid := ts.addIndicator("frvp")
	ts.picker.pickAnchor(uid)
	ts.w.Frame()
	waitForStudies(t, ts)
	x, y, at := barAt(t, ts, 440)
	ts.w.Click(x, y)
	ts.w.Frame()
	waitForStudies(t, ts)
	if p := studyByID(t, ts.chart, uid).Profile; p == nil || p.Kind != chart.FixedRange || p.From != at || p.To != 0 {
		t.Errorf("the profile is %+v, want a fixed range from %d to the last bar", p, at)
	}
}

// A live bar that has Renko make other bricks starts a run in the frame that shows them, not liveRunEvery
// after the last run: the studies' values are for bricks that are gone, and a quiet market may bring no
// other bar for a while.
func TestRebuiltBricksStartARunAtOnce(t *testing.T) {
	quiet(t)
	ts := openTestShell(t, `{"panes":[{"symbol":"`+liveSymbol+`","tf":"1h","type":"renko","indicators":[{"uid":"e1","id":"ema","params":{}}]}]}`,
		&memPrefs{}, image.Pt(1280, 800), 1)
	ts.data.setBars(openBars)
	ts.load(liveSymbol, "1h", defaultBars)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForSources(t, ts)
	waitForStudies(t, ts)
	feeds := ts.data.liveFeeds()
	if len(feeds) == 0 {
		t.Fatal("no feed")
	}
	f := feeds[len(feeds)-1]
	gen, ran := ts.chart.Generation(), ts.studies.lastRun
	drainWakes(ts)
	f.tick(moved(lastBar(ts), 300)) // the box grows: other bricks
	ts.w.Frame()
	ts.w.Advance(time.Second) // a rebuilt type takes ticks once a second
	// Draw frames until the rebuild has landed, which is when the chart's Generation changes. The rebuild's
	// goroutine may finish at any time, so the frames wait for a wake, not for a count.
	deadline := time.After(5 * time.Second)
	for {
		ts.w.Frame()
		if ts.chart.Generation() != gen {
			break
		}
		select {
		case <-ts.data.woke:
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("the tick didn't move the bricks; the test proves nothing")
		}
	}
	if ts.studies.lastRun.Equal(ran) {
		t.Fatalf("the frame that showed the bricks didn't start a run: the last run is still the one at %v", ran)
	}
	if !ts.w.Now().Before(ran.Add(liveRunEvery)) {
		t.Fatalf("the bricks came %v after the last run, not within %v", ts.w.Now().Sub(ran), liveRunEvery)
	}
	waitForStudies(t, ts)
	ema := studyByID(t, ts.chart, "e1")
	if ema.Pending || ema.Generation != ts.chart.Generation() {
		t.Fatalf("%v after the last run the EMA is pending %v, of generation %d; the chart's is %d",
			ts.w.Now().Sub(ran), ema.Pending, ema.Generation, ts.chart.Generation())
	}
}

// A custom indicator's colours are what a browser takes: a CSS name, hsl(), and the hex and rgb() forms;
// an output without one is drawn in Lightweight Charts' default colour for its kind, as the browser
// draws it, and so is its legend value. The settings dialog shows the colour the chart draws.
func TestCustomIndicatorColours(t *testing.T) {
	mine := ta.Def{ID: "custom:mine", Name: "Mine", Outputs: []ta.Output{
		{Key: "a", Color: "red"}, {Key: "b"}, {Key: "c", Color: "#ff9800"}, {Key: "d", Color: "hsl(120, 100%, 25%)"},
		{Key: "e", Color: "RebeccaPurple"}, {Key: "f", Kind: "histogram"}, {Key: "g", Color: "rgb(0 128 255 / 50%)"},
	}}
	js := `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"m1","id":"custom:mine","params":{}}]}],"settings":{"volume":false}}`
	ts := openStudies(t, js, func(f *fakeData) {
		f.defs = func() []ta.Def { return append(ta.All(), mine) }
		f.compute = func(_ context.Context, id string, bars []series.Candle, p map[string]any) (*ta.Result, error) {
			r := ta.NewResult()
			for _, o := range mine.Outputs {
				r.Series[o.Key] = slices.Repeat([]float64{1}, len(bars))
			}
			return r, nil
		}
	})
	want := []color.NRGBA{
		{255, 0, 0, 255}, {0x21, 0x96, 0xf3, 255}, {0xff, 0x98, 0x00, 255}, {0, 128, 0, 255},
		{0x66, 0x33, 0x99, 255}, {0x26, 0xa6, 0x9a, 255}, {0, 128, 255, 128},
	}
	m := studyByID(t, ts.chart, "m1")
	for i, sr := range m.Series {
		if sr.Color != want[i] {
			t.Errorf("output %s is drawn in %v, want %v", mine.Outputs[i].Key, sr.Color, want[i])
		}
	}
	settingsOf(t, ts, "m1")
	for i, o := range ts.settings.outputs {
		if want := want[i]; o.color != want {
			t.Errorf("the settings show output %s in %v, want %v", o.out.Key, o.color, want)
		}
	}
}

// The legend's inputs have the source, and an oscillator's values 2 decimals, as on TradingView (Ruling
// 1b-AD): "EMA 21 close", "RSI 14 close 14".
func TestStudiesHaveTradingViewsArgsAndPrecision(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	for uid, want := range map[string]struct {
		args      string
		precision int
	}{"e1": {"21 close", 0}, "r1": {"14 close 14", 2}} {
		s := studyByID(t, ts.chart, uid)
		if s.Args != want.args || s.Precision != want.precision {
			t.Errorf("%s: %q with precision %d, want %q and %d", s.Name, s.Args, s.Precision, want.args, want.precision)
		}
	}
}

// An indicator built on another's output takes that one's decimals, as TradingView's moving average takes its
// source's format: an EMA on the RSI shows 2 decimals, one on the close the symbol's, and a chain of them
// the oscillator's at its root.
func TestAnIndicatorOnAnotherTakesItsDecimals(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"e2","id":"ema","params":{"length":5,"source":"ind:e1:value"}},`+
		`{"uid":"e1","id":"ema","params":{"length":9,"source":"ind:r1:value"}},`+
		`{"uid":"r1","id":"rsi","params":{}},{"uid":"e3","id":"ema","params":{"length":21}}]}],`+
		`"settings":{"volume":false}}`, nil)
	for uid, want := range map[string]int{"r1": 2, "e1": 2, "e2": 2, "e3": 0} {
		if got := studyByID(t, ts.chart, uid).Precision; got != want {
			t.Errorf("%s has precision %d, want %d", uid, got, want)
		}
	}
}

// browserLabel is the browser's label of the indicator with that uid, indicatorParamsLabel ported as
// indicators.ParamsLabel, which the node tests compare with the browser's own. The legend shows
// indicators.LegendArgs, which has the source too, as on TradingView.
func browserLabel(ts *testShell, uid string) string {
	specs := indicators.SpecsOf(ts.shown.Indicators)
	ts.studies.defsMu.Lock()
	lib := &dataLib{defs: ts.studies.defs}
	ts.studies.defsMu.Unlock()
	for _, sp := range specs {
		if sp.UID == uid {
			return indicators.ParamsLabel(lib, sp, specs, ts.shown.TF)
		}
	}
	return ""
}

// Once a chart of another symbol is being loaded, a run of the old one that is still going doesn't start
// loads of the old symbol's other timeframes, which nothing would cancel.
func TestAnOldRunLoadsNoOtherTimeframe(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{}}]}]}`, nil)
	hold := make(chan struct{})
	defer close(hold)
	ts.data.mu.Lock()
	ts.data.tfBars = map[string][]series.Candle{"1h": openBars}
	ts.data.gates = map[string]chan struct{}{"1h": hold}
	ts.data.mu.Unlock()
	old := ts.mtfFor("A:ONE") // what a run of A:ONE has
	ts.load("B:TWO", "1h", defaultBars)
	if _, _, ready := old("1W"); ready {
		t.Error("the old symbol's 1W bars are ready")
	}
	ts.studies.mtfMu.Lock()
	e := ts.studies.mtf[mtfKey{"A:ONE", "1W"}]
	ts.studies.mtfMu.Unlock()
	if e != nil {
		t.Errorf("a load of A:ONE's 1W bars started while B:TWO loads (loading %v)", e.loading)
	}
}

// partialData is fakeData that, while fail is set, has only the built-in indicators and an error, as a page
// whose server doesn't answer.
type partialData struct {
	*fakeData
	fail   atomic.Bool
	failed atomic.Int32 // how many questions had that answer
}

func (p *partialData) Indicators(ctx context.Context) ([]ta.Def, error) {
	if p.fail.Load() {
		p.failed.Add(1)
		return ta.All(), errors.New("Failed to fetch")
	}
	return p.fakeData.Indicators(ctx)
}

// customOnAChart is a chart with an EMA and the custom indicator customX, whose values are the shell's data.
const customOnAChart = `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{}},` +
	`{"uid":"x1","id":"custom:x","params":{}}]}]}`

// openPartial is a shell on customOnAChart without live bars, so that only the shell itself starts another
// run, with fail as p's at the start.
func openPartial(t *testing.T, fail bool, retry time.Duration) (*testShell, *partialData) {
	t.Helper()
	quiet(t)
	old := defsRetryFirst
	defsRetryFirst = retry
	t.Cleanup(func() { defsRetryFirst = old })
	p := &partialData{}
	p.fail.Store(fail)
	ts := openTestShellWith(t, customOnAChart, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.noLive = true
		f.defs = func() []ta.Def { return append(ta.All(), customX) }
		f.compute = func(_ context.Context, id string, bars []series.Candle, params map[string]any) (*ta.Result, error) {
			if id == customX.ID {
				return ta.NewResult().Set("value", make([]float64, len(bars))), nil
			}
			return ta.Compute(id, bars, params)
		}
		p.fakeData = f
		cfg.Data = p
	})
	waitForStudies(t, ts)
	return ts, p
}

// studyIDs is the uids of the chart's studies.
func studyIDs(ts *testShell) []string {
	var out []string
	for _, s := range ts.chart.Studies() {
		out = append(out, s.ID)
	}
	return out
}

// awaitStudies lays out a frame each time the shell asks for one, until the chart has the studies want.
func awaitStudies(t *testing.T, ts *testShell, want ...string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !slices.Equal(studyIDs(ts), want) {
		select {
		case <-ts.data.woke:
			ts.w.Frame()
		case <-deadline:
			t.Fatalf("the chart has %v, want %v", studyIDs(ts), want)
		}
	}
}

// When Data can't say which custom indicators there are, the built-in ones are computed and listed, and the
// custom ones come when it can, without live bars or a click.
func TestThePartOfTheListIsUsedUntilTheWholeComes(t *testing.T) {
	ts, p := openPartial(t, true, 20*time.Millisecond)
	if got := studyIDs(ts); !slices.Equal(got, []string{"e1"}) {
		t.Fatalf("with the built-in indicators only the chart has %v", got)
	}
	press(t, ts.w, "Indicators")
	ts.w.Frame()
	if names, _ := ts.pickerNames(); len(names) < 80 {
		t.Errorf("the dialog has %d rows", len(names))
	}
	press(t, ts.w, "My scripts")
	ts.w.Frame()
	if _, ok := ts.w.Find(pickerNoScripts); ok {
		t.Error("without the custom indicators the dialog says that there are none")
	}
	// It goes on asking, and what it gets doesn't count as another list.
	deadline := time.Now().Add(5 * time.Second)
	for was := p.failed.Load(); p.failed.Load() < was+2; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the list isn't asked for again")
		}
	}
	ts.studies.defsMu.Lock()
	version := ts.studies.defsVersion
	ts.studies.defsMu.Unlock()
	if version != 1 {
		t.Errorf("the same part is list number %d", version)
	}
	p.fail.Store(false)
	awaitStudies(t, ts, "e1", "x1")
	ts.w.Frame()
	if names, _ := ts.pickerNames(); !slices.Equal(names, []string{customX.Name}) {
		t.Errorf("My scripts has %v", names)
	}
	// With the whole list it stops asking.
	listed := func() int {
		ts.data.mu.Lock()
		defer ts.data.mu.Unlock()
		return ts.data.listed
	}
	was := listed()
	time.Sleep(200 * time.Millisecond)
	if got := listed(); got != was {
		t.Errorf("with the whole list it was asked for %d times more", got-was)
	}
}

// A part never takes the place of a whole list, which may be older than the last change.
func TestAPartDoesntReplaceTheWholeList(t *testing.T) {
	ts, p := openPartial(t, false, 20*time.Millisecond)
	if got := studyIDs(ts); !slices.Equal(got, []string{"e1", "x1"}) {
		t.Fatalf("the chart has %v", got)
	}
	ts.data.mu.Lock()
	ts.data.defs = ta.All // the custom one was deleted
	ts.data.mu.Unlock()
	p.fail.Store(true)
	ts.IndicatorsChanged()
	waitForStudies(t, ts)
	if got := studyIDs(ts); p.failed.Load() == 0 || !slices.Equal(got, []string{"e1", "x1"}) {
		t.Errorf("after %d parts the chart has %v", p.failed.Load(), got)
	}
	p.fail.Store(false)
	awaitStudies(t, ts, "e1")
}

// slowListData is fakeData whose first question for the list of indicators gets its answer only when
// release is closed, whatever its context says, as a server that holds one request.
type slowListData struct {
	*fakeData
	first   sync.Once
	release chan struct{}
}

func (d *slowListData) Indicators(ctx context.Context) ([]ta.Def, error) {
	d.first.Do(func() { <-d.release })
	return d.fakeData.Indicators(ctx)
}

// A run that stopped waiting for somebody else's question for the list starts again when the list comes.
func TestAListThatComesAfterARunGaveUpStartsARun(t *testing.T) {
	quiet(t)
	old := runTimeout
	runTimeout = 300 * time.Millisecond
	t.Cleanup(func() { runTimeout = old })
	d := &slowListData{release: make(chan struct{})}
	ts := openTestShellWith(t, customOnAChart, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.noLive = true
		f.defs = func() []ta.Def { return append(ta.All(), customX) }
		f.compute = func(_ context.Context, id string, bars []series.Candle, params map[string]any) (*ta.Result, error) {
			if id == customX.ID {
				return ta.NewResult().Set("value", make([]float64, len(bars))), nil
			}
			return ta.Compute(id, bars, params)
		}
		d.fakeData = f
		cfg.Data = d
	})
	waitForStudies(t, ts) // the run's time ran out while the startup question had no answer
	if got := studyIDs(ts); slices.Contains(got, "x1") {
		t.Fatalf("without the list the chart has %v", got)
	}
	close(d.release)
	awaitStudies(t, ts, "e1", "x1")
}
