package shell

import (
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// finMarket answers Metrics and MetricSeries from its tables and counts the questions. The rest is the
// details'.
type finMarket struct {
	*detailsMarket
	fmu     sync.Mutex
	metrics map[string][]market.Metric
	points  map[string][]market.MetricPoint // by "metric|period"
	lacks   *market.Missing
	err     error
	asked   []string // "symbol|metric|period"
	listed  []string
}

func (m *finMarket) Metrics(_ context.Context, symbol string) ([]market.Metric, error) {
	m.fmu.Lock()
	defer m.fmu.Unlock()
	m.listed = append(m.listed, symbol)
	return m.metrics[symbol], nil
}

func (m *finMarket) MetricSeries(_ context.Context, symbol, metric, period string) (market.MetricSeries, error) {
	m.fmu.Lock()
	defer m.fmu.Unlock()
	m.asked = append(m.asked, symbol+"|"+metric+"|"+period)
	out := market.MetricSeries{Metric: market.Metric{ID: metric, Name: "Total revenue", Category: "Income statement", Unit: "USD"}, Period: period}
	if m.err != nil {
		return market.MetricSeries{}, m.err
	}
	if m.lacks != nil {
		out.Missing = m.lacks
		return out, nil
	}
	out.Points = m.points[metric+"|"+period]
	return out, nil
}

func (m *finMarket) seriesAsked() []string {
	m.fmu.Lock()
	defer m.fmu.Unlock()
	return slices.Clone(m.asked)
}

// finPoints is quarterly and yearly revenue reported 300, 200 and 100 hours before the tests' clock, the last
// quarter restated 50 hours before it.
func newFinMarket() *finMarket {
	at := func(h int) int64 { return testStart.Add(-time.Duration(h) * time.Hour).Unix() }
	return &finMarket{detailsMarket: newDetailsMarket(),
		metrics: map[string][]market.Metric{"US:AAPL": {
			{ID: "total_revenue", Name: "Total revenue", Category: "Income statement", Unit: "USD"},
			{ID: "net_income", Name: "Net income", Category: "Income statement", Unit: "USD"},
			{ID: "total_assets", Name: "Total assets", Category: "Balance sheet", Unit: "USD"},
			{ID: "free_cash_flow", Name: "Free cash flow", Category: "Cash flow", Unit: "USD"},
			{ID: "eps_basic", Name: "EPS basic", Category: "Statistics", Unit: "USD"},
		}},
		points: map[string][]market.MetricPoint{
			"total_revenue|FQ": {{Time: at(300), Value: 90e9, Label: "Q1 FY2026"}, {Time: at(200), Value: 95e9, Label: "Q2 FY2026"},
				{Time: at(100), Value: 102e9, Label: "Q3 FY2026"}, {Time: at(50), Value: 101e9, Label: "Q3 FY2026"}},
			"total_revenue|FY": {{Time: at(250), Value: 391e9, Label: "FY2025"}},
		}}
}

const (
	finChart   = `{"panes":[{"symbol":"US:AAPL","tf":"1h","indicators":[]}],"settings":{"volume":false}}`
	finStudied = `{"panes":[{"symbol":"US:AAPL","tf":"1h","indicators":[{"uid":"f1","id":"fin:total_revenue","params":{"period":"FQ"}}]}],"settings":{"volume":false}}`
)

func finShell(t *testing.T, stateJSON string, m *finMarket) *testShell {
	t.Helper()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.tfBars = replayBars()
		cfg.Market = m
	})
	waitForStudies(t, ts)
	return ts
}

// finOpenSource opens the Indicators dialog on Fundamentals and waits for the symbol's figures.
func (ts *testShell) finOpenSource(t *testing.T) []pickerRow {
	t.Helper()
	ts.awaitDefs(t, 1)
	press(t, ts.w, "Indicators")
	ts.w.Frame()
	press(t, ts.w, "Fundamentals")
	deadline := time.Now().Add(5 * time.Second)
	for {
		ts.w.Frame()
		if f := &ts.newsOf().fin; !f.busy() {
			ts.w.Frame()
			return slices.Clone(ts.picker.rows)
		}
		if time.Now().After(deadline) {
			t.Fatal("the figures didn't come")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// Built-In has Fundamentals after Technicals; it lists the symbol's figures under their statements, in
// TradingView's order.
func TestTheFinancialsSourceListsCategories(t *testing.T) {
	src, ok := pickerSources.find("fundamentals")
	if !ok || src.Name != "Fundamentals" || src.Group != "BUILT-IN" || src.Order <= 20 {
		t.Fatalf("the source is %+v (%v)", src, ok)
	}
	m := newFinMarket()
	ts := finShell(t, finChart, m)
	var got []string
	for _, r := range ts.finOpenSource(t) {
		if r.heading != "" {
			got = append(got, "# "+r.heading)
		} else {
			got = append(got, r.def.Name)
		}
	}
	want := []string{"# FUNDAMENTALS", "# INCOME STATEMENT", "Total revenue", "Net income", "# BALANCE SHEET", "Total assets", "# CASH FLOW", "Free cash flow", "# STATISTICS", "EPS basic"}
	if !slices.Equal(got, want) {
		t.Errorf("the list is %q, want %q", got, want)
	}
	if len(m.listed) != 1 || m.listed[0] != "US:AAPL" {
		t.Errorf("the figures were asked %q", m.listed)
	}
}

// A click on a figure adds the study fin:<metric> with the quarterly period, in one update.
func TestAddingAMetricIsOneUpdate(t *testing.T) {
	ts := finShell(t, finChart, newFinMarket())
	ts.finOpenSource(t)
	writes := 0
	defer ts.store.Subscribe(func(state.Change) { writes++ })()
	clickText(t, ts, "Total revenue")
	ts.w.Frame()
	inds := ts.cur().shown.Indicators
	if writes != 1 || len(inds) != 1 || *inds[0].ID != "fin:total_revenue" || string(compactJSON(inds[0].Params)) != `{"period":"FQ"}` || inds[0].UID == nil {
		t.Fatalf("%d writes, the studies are %+v", writes, inds)
	}
}

// Each bar takes the last report on or before it; before the first report nothing is drawn.
func TestAFinancialStudyStepsAtReportDates(t *testing.T) {
	bars := make([]series.Candle, 10)
	for i := range bars {
		bars[i].Time = int64(1000 + 100*i)
	}
	pts := []market.MetricPoint{{Time: 1200, Value: 5}, {Time: 1250, Value: 6}, {Time: 1700, Value: 9}}
	got := stepMetric(bars, pts)
	want := []float64{math.NaN(), math.NaN(), 5, 6, 6, 6, 6, 9, 9, 9}
	for i := range want {
		if !(got[i] == want[i] || math.IsNaN(got[i]) && math.IsNaN(want[i])) {
			t.Fatalf("the steps are %v, want %v", got, want)
		}
	}
	if got := stepMetric(bars, nil); len(got) != 10 || !math.IsNaN(got[9]) {
		t.Errorf("without reports the steps are %v", got)
	}
	if len(stepMetric(nil, pts)) != 0 {
		t.Error("steps without bars")
	}
}

// The study has a pane of its own, its figure's name with the unit and its period in the legend, large
// figures written short, and its values stepped onto the chart's bars.
func TestItsPaneAndLegend(t *testing.T) {
	ts := finShell(t, finStudied, newFinMarket())
	st := studyByID(t, ts.chart, "f1")
	if st.Pane == 0 || st.Name != "Total revenue · USD" || st.Args != "FQ" || !st.VolumeFormat || st.Err != "" {
		t.Fatalf("the study is in pane %d, named %q %q, short figures %v, error %q", st.Pane, st.Name, st.Args, st.VolumeFormat, st.Err)
	}
	vals := st.Series[0].Values
	bars := ts.chart.Data().Bars
	if len(vals) != len(bars) || vals[len(vals)-1] != 101e9 || vals[len(vals)-60] != 102e9 || vals[len(vals)-150] != 95e9 || !math.IsNaN(vals[0]) {
		t.Errorf("the values end %v, 60 back %v, 150 back %v, start %v", vals[len(vals)-1], vals[len(vals)-60], vals[len(vals)-150], vals[0])
	}
}

// The period is the study's input: FY in its settings is one update, and the yearly series is asked for.
func TestChangingThePeriod(t *testing.T) {
	m := newFinMarket()
	ts := finShell(t, finStudied, m)
	settingsOf(t, ts, "f1")
	in := ts.settings.inputs
	if len(in) != 1 || !slices.Equal(in[0].sel.Options, []string{"FQ", "FY", "TTM"}) || in[0].sel.Value != 0 {
		t.Fatalf("the dialog's inputs are %+v", in)
	}
	writes := 0
	defer ts.store.Subscribe(func(state.Change) { writes++ })()
	pressButton(t, ts, "FQ")
	pressText(t, ts, "FY")
	pressButton(t, ts, "Ok")
	waitForStudies(t, ts)
	if p := paramsOf(t, ts, 0); writes != 1 || p["period"] != "FY" {
		t.Fatalf("%d writes, the params are %v", writes, p)
	}
	if a := m.seriesAsked(); !slices.Equal(a, []string{"US:AAPL|total_revenue|FQ", "US:AAPL|total_revenue|FY"}) {
		t.Errorf("the series asked for are %q", a)
	}
	if st := studyByID(t, ts.chart, "f1"); st.Args != "FY" || st.Series[0].Values[len(st.Series[0].Values)-1] != 391e9 {
		t.Errorf("the study is %q with %v", st.Args, st.Series[0].Values[len(st.Series[0].Values)-1])
	}
}

// A quarter filed again is drawn with the later filing's figure from that filing's date on.
func TestARestatedQuarterDrawsTheLatest(t *testing.T) {
	ts := finShell(t, finStudied, newFinMarket())
	vals := studyByID(t, ts.chart, "f1").Series[0].Values
	n := len(vals)
	// The restatement came 50 hours before the clock: the bars from then on have it, those before it the first filing's.
	if vals[n-1] != 101e9 || vals[n-40] != 101e9 || vals[n-70] != 102e9 {
		t.Errorf("the last bar has %v, 40 back %v, 70 back %v", vals[n-1], vals[n-40], vals[n-70])
	}
}

// In replay a step asks nothing: the points are kept, and stepped onto the cut bars, where no figure
// reported after the cut shows.
func TestAReplayStepAsksNothing(t *testing.T) {
	m := newFinMarket()
	ts := finShell(t, finStudied, m)
	d := ts.slots[0].chart.Data()
	ts.startAt(0, len(d.Bars)-151) // 150 hours back: after the second report, before the third
	waitReplay(t, ts)
	waitForStudies(t, ts)
	vals := studyByID(t, ts.chart, "f1").Series[0].Values
	if last := vals[len(vals)-1]; last != 95e9 {
		t.Errorf("at the cut the figure is %v, want the second report's", last)
	}
	for range 3 {
		ts.stepForward()
		ts.w.Frame()
		waitReplay(t, ts)
		waitForStudies(t, ts)
	}
	if a := m.seriesAsked(); len(a) != 1 {
		t.Errorf("the series was asked %d times: %q", len(a), a)
	}
}

// A symbol without figures: the source says that there are none and why, a click on that adds nothing, and a
// study that is there says what is missing.
func TestFinancialsForASymbolWithout(t *testing.T) {
	m := newFinMarket()
	ts := finShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[]}],"settings":{"volume":false}}`, m)
	rows := ts.finOpenSource(t)
	if len(rows) != 2 || !strings.Contains(rows[1].def.Name, "BTCUSDT") || rows[1].def.ID != "" {
		t.Fatalf("the list is %+v", rows)
	}
	writes := 0
	defer ts.store.Subscribe(func(state.Change) { writes++ })()
	clickText(t, ts, rows[1].def.Name)
	ts.w.Frame()
	if writes != 0 || len(ts.cur().shown.Indicators) != 0 {
		t.Errorf("the note added something: %d writes, %+v", writes, ts.cur().shown.Indicators)
	}
	// A study on a symbol whose source lacks the figures says so.
	m2 := newFinMarket()
	m2.lacks = &market.Missing{What: "Financials on the chart", Why: "Financial figures on the chart come from SEC EDGAR.", Provider: "sec"}
	ts2 := finShell(t, finStudied, m2)
	if st := studyByID(t, ts2.chart, "f1"); !strings.Contains(st.Err, "SEC EDGAR") {
		t.Errorf("the study's error is %q", st.Err)
	}
}

// The details' More financials opens the symbol's financials page at its real exchange.
func TestMoreFinancialsOpensThePage(t *testing.T) {
	ts, opened := newsPageShell(t)
	ts.scrollDetailsTo(t, finMoreLabel)
	ts.w.Click(centre(ts.detailsText(t, finMoreLabel)))
	ts.w.Frame()
	if !slices.Equal(*opened, []string{"/symbols/NASDAQ-AAPL/financials-overview/"}) {
		t.Errorf("opened %q", *opened)
	}
}

// A financial figure isn't an alert's source or seed: the alerts compute the library's studies only, and a
// figure would be compared with the price.
func TestAFinancialStudyIsNoAlertSource(t *testing.T) {
	ts := finShell(t, finStudied, newFinMarket())
	if studies, _, _ := ts.Shell.chartSources(ts.Shell.cur()); len(studies) != 0 {
		t.Errorf("a financial figure is an alert source: %+v", studies)
	}
	if sd := ts.Shell.seedFromStudy(ts.Shell.cur(), "f1"); sd.Study != "" {
		t.Errorf("a financial figure seeds %+v", sd)
	}
}

// A figure that failed isn't asked for again at every run of the study for a while, and is after it.
func TestAFailedFigureWaits(t *testing.T) {
	now := testStart
	for _, m := range []*finMarket{{err: errors.New("SEC EDGAR didn't answer")}, {lacks: &market.Missing{What: "Revenue", Why: "Not filed"}}} {
		m.detailsMarket = newDetailsMarket()
		cfg := &Config{Market: m, Now: func() time.Time { return now }}
		id := "fin:total_revenue"
		ind := state.Indicator{ID: &id, Params: []byte(`{"period":"FQ"}`)}
		for range 3 {
			if _, err := finRun(context.Background(), cfg, ind, "US:AAPL", "1h", nil); err == nil {
				t.Fatal("no error")
			}
		}
		if n := len(m.seriesAsked()); n != 1 {
			t.Errorf("asked %d times in a row", n)
		}
		now = now.Add(finErrAge)
		finRun(context.Background(), cfg, ind, "US:AAPL", "1h", nil)
		if n := len(m.seriesAsked()); n != 2 {
			t.Errorf("after %v asked %d times, want 2", finErrAge, n)
		}
	}
}
