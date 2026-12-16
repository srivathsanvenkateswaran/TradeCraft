//go:build golden

package shell

import (
	"context"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/pages/financials"
	"tradecraft/internal/desktop/pages/newsflow"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// newsGoldenMarket is the scenes' market: the calendars' week moved to the scene's clock, a stock's events on
// the last hundred bars, its revenue stepping on them, headlines, and statements.
type newsGoldenMarket struct {
	*detailsMarket
	now time.Time
}

func newNewsGoldenMarket(now time.Time) *newsGoldenMarket {
	return &newsGoldenMarket{detailsMarket: wlGoldenMarket(now), now: now}
}

func (m *newsGoldenMarket) Calendar(_ context.Context, q market.CalendarQuery) (market.CalendarPage, error) {
	if q.Kind == market.IPOCalendar {
		return market.CalendarPage{Rows: []market.CalendarRow{}, Missing: &market.Missing{What: "The IPO calendar",
			Why: "Only Finnhub has a free IPO calendar, and it needs a free key.", Provider: "finnhub"}}, nil
	}
	// The tests' week, moved to the clock's: its Monday in UTC.
	u := m.now.UTC()
	monday := time.Date(u.Year(), u.Month(), u.Day()-int(u.Weekday()+6)%7, 0, 0, 0, 0, time.UTC)
	by := monday.Sub(calWeek)
	page, _ := calRows(q)
	for i := range page.Rows {
		r := &page.Rows[i]
		r.Time = r.Time.Add(by)
		if !r.ExDate.IsZero() {
			r.ExDate, r.PayDate = r.ExDate.Add(by), r.PayDate.Add(by)
		}
	}
	if q.Kind == market.EarningsCalendar {
		page.Rows = append(page.Rows, market.CalendarRow{Time: monday.AddDate(0, 0, 3), AllDay: true, Symbol: "US:NKE", Title: "Nike, Inc.",
			EPSEstimate: calNum(0.84), EPSActual: calNum(0.78), RevenueEstimate: calNum(12.1e9), RevenueActual: calNum(11.9e9)})
	}
	return page, nil
}

func (m *newsGoldenMarket) Events(_ context.Context, symbol string, from, to int64, kinds []market.EventKind) ([]market.ChartEvent, error) {
	if symbol != "US:AAPL" {
		return nil, nil
	}
	at := func(hours int) int64 { return m.now.Add(time.Duration(hours) * time.Hour).Unix() }
	return []market.ChartEvent{
		{Kind: market.EarningsEvent, Time: at(-110), Title: "Earnings", Detail: "EPS 1.9 (estimate 2.05)", Value: 1.9},
		{Kind: market.DividendEvent, Time: at(-86), Title: "Dividend", Detail: "Amount 0.26", Value: 0.26},
		{Kind: market.SplitEvent, Time: at(-64), Title: "Split", Detail: "4:1", Value: 4},
		{Kind: market.EarningsEvent, Time: at(-40), Title: "Earnings", Detail: "EPS 2.31 (estimate 2.1)", Value: 2.31},
		{Kind: market.HeadlineEvent, Time: at(-18), Title: "Apple's shares rise ahead of its results", Detail: "Reuters", URL: "https://example.com/apple-1"},
		{Kind: market.EconomicEvent, Time: at(4), Title: "US ISM Services PMI", Detail: "Actual —  Forecast 52.5  Prior 52.1", Impact: 3},
	}, nil
}

func (m *newsGoldenMarket) Metrics(context.Context, string) ([]market.Metric, error) {
	return newFinMarket().metrics["US:AAPL"], nil
}

func (m *newsGoldenMarket) MetricSeries(_ context.Context, _, metric, period string) (market.MetricSeries, error) {
	at := func(hours int) int64 { return m.now.Add(time.Duration(hours) * time.Hour).Unix() }
	return market.MetricSeries{Metric: market.Metric{ID: metric, Name: "Total revenue", Category: "Income statement", Unit: "USD"}, Period: period,
		Points: []market.MetricPoint{{Time: at(-2000), Value: 85.8e9}, {Time: at(-110), Value: 94.9e9}, {Time: at(-40), Value: 102.5e9}}}, nil
}

func (m *newsGoldenMarket) Financials(_ context.Context, symbol, period string) (market.Financials, error) {
	v := func(x float64) *float64 { return &x }
	row := func(name string, vals ...*float64) market.StatementRow {
		return market.StatementRow{Metric: market.Metric{Name: name, Unit: "USD"}, Values: vals}
	}
	cols := []string{"FY2025", "FY2024", "FY2023", "FY2022"}
	return market.Financials{Symbol: symbol, Statements: []market.Statement{
		{Name: "Income statement", Period: period, Columns: cols, Rows: []market.StatementRow{
			row("Total revenue", v(416.2e9), v(391e9), v(383.3e9), v(394.3e9)), row("Cost of goods sold", v(221e9), v(210.4e9), v(214.1e9), v(223.5e9)),
			row("Gross profit", v(195.2e9), v(180.7e9), v(169.1e9), v(170.8e9)), row("Research and development", v(34.6e9), v(31.4e9), v(29.9e9), nil),
			row("Operating income", v(133.1e9), v(123.2e9), v(114.3e9), v(119.4e9)), row("Net income", v(112e9), v(93.7e9), v(97e9), v(99.8e9)),
			row("Basic EPS", v(7.49), v(6.11), v(6.16), v(6.15))}},
		{Name: "Balance sheet", Period: period, Columns: cols, Rows: []market.StatementRow{row("Total assets", v(359.2e9), v(365e9), v(352.6e9), v(352.8e9))}},
		{Name: "Cash flow", Period: period, Columns: cols, Rows: []market.StatementRow{row("Free cash flow", v(98.8e9), v(108.8e9), v(99.6e9), v(111.4e9))}},
	}, Stats: []market.Stat{{Name: "Market cap", Value: "2.94T"}, {Name: "P/E", Value: "29.41"}}, Attribution: "Data from SEC EDGAR"}, nil
}

// newsGoldenPage is a scene of the page at addr, in all of the window, in the shell's theme and at its
// scale: the picture is the page's window, which takes the shell's place. pose is what the pointer does once
// the page shows ready.
func newsGoldenPage(addr, ready string, pose func(p *kittest.Window, s float32)) goldenScene {
	return goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		th := kit.NewTheme(ts.th.Tokens, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
		host := &kit.Host{}
		th.Host = host
		st := &state.State{}
		lists := &state.Ordered[[]string]{}
		lists.Set("Main", []string{"US:AAPL", "BINANCE:BTCUSDT"})
		st.Watchlists = lists
		pg := pages.Open(pages.Env{Theme: th, Market: newNewsGoldenMarket(ts.cfg.Now()), Now: ts.cfg.Now, Wake: func() {},
			View: func(fn func(*state.State)) { fn(st) }}, addr)
		t.Cleanup(pg.Close)
		w := kittest.New(t, goldenSize.Mul(int(s)), s, func(gtx layout.Context) {
			pg.Layout(gtx)
			host.Layout(gtx, th)
		})
		deadline := time.Now().Add(5 * time.Second)
		for {
			w.Frame()
			if _, ok := w.Find(ready); ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the page never showed %q", ready)
			}
			time.Sleep(2 * time.Millisecond)
		}
		if pose != nil {
			pose(w, s)
		}
		w.Frame()
		ts.w = w // what the picture is taken of
	}}
}

// newsGoldenShell is a scene of the shell on AAPL with the scenes' market, with more of the pane's keys.
func newsGoldenShell(pane string, pose func(t *testing.T, ts *testShell, s float32)) goldenScene {
	return goldenScene{pane: pane,
		config: func(cfg *Config) { cfg.Market = newNewsGoldenMarket(cfg.Now()) },
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.setSymbol("US:AAPL")
			waitForLoad(t, ts.Shell, ts.w, ts.data)
			waitForStudies(t, ts)
			ts.evSettle(t)
			pose(t, ts, s)
			ts.w.Frame()
		}}
}

// newsGoldenEvents changes Settings › Events and leaves the scene's other settings.
func (ts *testShell) newsGoldenEvents(t *testing.T, fn func(e *state.EventSettings, on, off *bool)) {
	t.Helper()
	on, off := true, false
	ts.update(func(st *state.State) {
		if st.Settings.Events == nil {
			st.Settings.Events = &state.EventSettings{}
		}
		fn(st.Settings.Events, &on, &off)
	})
	ts.evSettle(t)
}

func init() {
	calendar := func(pill string) goldenScene {
		return newsGoldenShell("", func(t *testing.T, ts *testShell, s float32) {
			press(t, ts.w, calendarsName)
			ts.calSettle(t)
			if pill != "" {
				ts.calPress(t, pill)
			}
			ts.w.Move(float32(ts.over.rect.Min.X)+200*s, float32(ts.over.rect.Max.Y)-40*s)
		})
	}
	goldenPoses["calendars"] = calendar("")
	goldenPoses["calendars-earnings"] = calendar("Earnings")
	goldenPoses["calendars-dividends"] = calendar("Dividends")
	goldenPoses["calendars-ipo"] = calendar("IPO")
	goldenPoses["events"] = newsGoldenShell("", func(t *testing.T, ts *testShell, s float32) {
		ts.newsGoldenEvents(t, func(e *state.EventSettings, on, off *bool) { e.Breaks = on })
		ts.w.Move(ts.inSlot(0, 0.3, 0.3))
	})
	goldenPoses["events-card"] = newsGoldenShell("", func(t *testing.T, ts *testShell, s float32) {
		ts.evClickAt(t, 0, ts.evOf(t, 0, "earnings", 1).ID, s)
		r := ts.newsOf().ev.card.Rect()
		ts.w.Move(float32(r.Min.X)+40*s, float32(r.Min.Y)+60*s)
	})
	goldenPoses["settings-events"] = newsGoldenShell("", func(t *testing.T, ts *testShell, s float32) {
		ts.openSettingsOn("events")
		ts.w.Frame()
		if r, ok := ts.w.Find("Events breaks"); ok {
			ts.w.Move(centre(r))
		}
	})
	goldenPoses["financials-study"] = newsGoldenShell(`,"indicators":[{"uid":"f1","id":"fin:total_revenue","params":{"period":"FQ"}}]`,
		func(t *testing.T, ts *testShell, s float32) {
			ts.newsGoldenEvents(t, func(e *state.EventSettings, on, off *bool) {
				e.Economic, e.News, e.Earnings, e.Dividends, e.Splits = off, off, off, off, off
			})
			ts.w.Move(ts.inSlot(0, 0.4, 0.3))
		})
	goldenPoses["page-newsflow"] = newsGoldenPage(newsflow.Prefix, "Bitcoin holds above 97,000", func(w *kittest.Window, s float32) {
		if r, ok := w.Find("Bitcoin holds above 97,000"); ok {
			w.Move(float32(r.Max.X)+60*s, float32(r.Min.Y)+4*s)
		}
	})
	goldenPoses["page-financials"] = newsGoldenPage(financials.Addr("US:AAPL", "NASDAQ"), "Total revenue", func(w *kittest.Window, s float32) {
		w.Move(600*s, 700*s)
	})
}
