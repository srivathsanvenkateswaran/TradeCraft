package shell

import (
	"context"
	"image"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/pages/financials"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// exitNewsMarket is every answer the exit check asks for: the details' figures and headlines, the calendars,
// a stock's events and its financial figures.
type exitNewsMarket struct {
	*finMarket
}

func (m exitNewsMarket) Calendar(_ context.Context, q market.CalendarQuery) (market.CalendarPage, error) {
	return calRows(q)
}

func (m exitNewsMarket) Events(_ context.Context, symbol string, from, to int64, kinds []market.EventKind) ([]market.ChartEvent, error) {
	var out []market.ChartEvent
	for _, e := range evStock(symbol) {
		if e.Time >= from && e.Time < to && slices.Contains(kinds, e.Kind) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m exitNewsMarket) Financials(_ context.Context, symbol, period string) (market.Financials, error) {
	return market.Financials{Symbol: symbol, Stats: []market.Stat{{Name: "Market cap", Value: "2.94T"}}, Attribution: "Data from SEC EDGAR"}, nil
}

// The exit check of news, calendars, events and financials (stage 4, PR 15): everything is registered once;
// News Flow opens with the chart's symbol's headlines and a headline opens its publisher; the Calendars
// panel shows its four calendars; each event kind goes off and on; Total revenue and EPS are added to AAPL;
// the financials page opens at the real exchange. A shell opened again on the same store shows the same,
// and the state keeps the fin: studies as today's browser version reads them.
func TestExitNews(t *testing.T) {
	if p, ok := railPages.find(calendarsID); !ok || !p.Overlay || p.Order != 80 {
		t.Errorf("the Calendars page is %+v (%v)", p.ID, ok)
	}
	if sec, ok := settingsSections.find("events"); !ok || sec.Order != 80 {
		t.Errorf("Settings › Events is %+v (%v)", sec.ID, ok)
	}
	if k, ok := studyKindOf("fin:total_revenue"); !ok || k.Run == nil || k.Def == nil {
		t.Error("fin: isn't a study kind that is run with the chart's studies")
	}
	if _, ok := pickerSources.find("fundamentals"); !ok {
		t.Error("the Indicators dialog has no Fundamentals")
	}
	for _, addr := range []string{"/news-flow/", "/news-flow/US-AAPL/", "/symbols/NASDAQ-AAPL/financials-overview/"} {
		if !pages.Known(addr) {
			t.Errorf("no page takes %s", addr)
		}
	}
	for _, c := range append(slices.Clone(registryConflicts), pages.Conflicts...) {
		t.Errorf("registered twice: %s", c)
	}

	store, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	store.Update("test", func(st *state.State) {
		seed, err := state.Parse([]byte(detailsAAPLChart))
		if err != nil {
			t.Fatal(err)
		}
		*st = *seed
	})
	m := exitNewsMarket{newFinMarket()}
	var opened, urls []string
	open := func() *testShell {
		t.Helper()
		ts := openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
			cfg.Market = m
			cfg.OpenPage = func(addr string) { opened = append(opened, addr) }
			cfg.OpenURL = func(u string) { urls = append(urls, u) }
		})
		waitForAll(t, ts)
		waitForStudies(t, ts)
		ts.evSettle(t)
		ts.settleDetails(t)
		return ts
	}
	ts := open()

	// News Flow from the details, with the chart's symbol; the page lists its headlines, and one opens.
	ts.scrollDetailsTo(t, detailsMoreNews)
	ts.w.Click(centre(ts.detailsText(t, detailsMoreNews)))
	ts.w.Frame()
	if !slices.Equal(opened, []string{"/news-flow/US-AAPL/"}) {
		t.Fatalf("More news opened %q", opened)
	}
	env := pages.Env{Theme: ts.th, Market: m, Now: ts.cfg.Now, Wake: func() {}, OpenURL: ts.cfg.OpenURL, View: ts.cfg.State.View}
	pg := pages.Open(env, opened[0])
	if pg.Title() != "AAPL news" {
		t.Errorf("the page at %s is %q", opened[0], pg.Title())
	}
	pg.Close()
	if !pages.OpenHeadline(ts.cfg.OpenURL, m.news["US:AAPL"].Items[0]) || !slices.Equal(urls, []string{"https://example.com/apple-1"}) {
		t.Errorf("a headline opened %q", urls)
	}

	// The Calendars panel's four calendars.
	press(t, ts.w, calendarsName)
	ts.calSettle(t)
	ts.calHas(t, "ISM Services PMI")
	for name, row := range map[string]string{"Earnings": "Apple Inc.", "Dividends": "Coca-Cola", "IPO": "NewCo Holdings"} {
		ts.calPress(t, name)
		ts.calHas(t, row)
	}
	ts.closeOverlay()
	ts.w.Frame()

	// Each kind of event off, and on again.
	all := ts.evMarks(0)
	for key, kind := range map[string]string{"economic": "economic", "news": "headline", "earnings": "earnings", "dividends": "dividend", "splits": "split"} {
		has := func() bool {
			return slices.ContainsFunc(ts.evMarks(0), func(m string) bool { return strings.HasPrefix(m, kind+" ") })
		}
		if !has() {
			t.Errorf("no %s mark at the start: %q", kind, all)
		}
		ts.update(func(st *state.State) {
			if st.Settings == nil {
				st.Settings = &state.Settings{}
			}
			if st.Settings.Events == nil {
				st.Settings.Events = &state.EventSettings{}
			}
			off := false
			e := st.Settings.Events
			*map[string]**bool{"economic": &e.Economic, "news": &e.News, "earnings": &e.Earnings, "dividends": &e.Dividends, "splits": &e.Splits}[key] = &off
		})
		ts.evSettle(t)
		if has() {
			t.Errorf("with %s off the chart has %q", key, ts.evMarks(0))
		}
	}
	ts.update(func(st *state.State) { st.Settings.Events = &state.EventSettings{} })
	ts.evSettle(t)
	if got := ts.evMarks(0); !slices.Equal(got, all) {
		t.Errorf("on again the chart has %q, want %q", got, all)
	}

	// Total revenue and EPS from the Indicators dialog.
	ts.finOpenSource(t)
	clickText(t, ts, "Total revenue")
	clickText(t, ts, "EPS basic")
	ts.picker.dialog.Close(&ts.host)
	waitForStudies(t, ts)
	ids := func(ts *testShell) (out []string) {
		for _, in := range ts.cur().shown.Indicators {
			out = append(out, *in.ID+string(compactJSON(in.Params)))
		}
		return out
	}
	want := []string{`fin:total_revenue{"period":"FQ"}`, `fin:eps_basic{"period":"FQ"}`}
	if got := ids(ts); !slices.Equal(got, want) {
		t.Fatalf("the studies are %q", got)
	}

	// The financials page, from the details, at the real exchange.
	opened = nil
	ts.scrollDetailsTo(t, finMoreLabel)
	ts.w.Click(centre(ts.detailsText(t, finMoreLabel)))
	ts.w.Frame()
	if !slices.Equal(opened, []string{"/symbols/NASDAQ-AAPL/financials-overview/"}) {
		t.Fatalf("More financials opened %q", opened)
	}
	if sym, ok := financials.SymbolOf(opened[0]); !ok || sym != "US:AAPL" {
		t.Errorf("the address reads as %q", sym)
	}
	fp := pages.Open(env, opened[0])
	if fp.Title() != "AAPL financials" {
		t.Errorf("the page is %q", fp.Title())
	}
	fp.Close()

	// Again on the same store: the studies with their values, and the events.
	ts.Close()
	again := open()
	if got := ids(again); !slices.Equal(got, want) {
		t.Errorf("opened again the studies are %q", got)
	}
	st := again.chart.Studies()
	if len(st) != 2 || st[0].Pane == 0 || st[0].Err != "" || len(st[0].Series) == 0 {
		t.Errorf("opened again the chart's studies are %+v", st)
	}
	if got := again.evMarks(0); !slices.Equal(got, all) {
		t.Errorf("opened again the chart has %q, want %q", got, all)
	}
	// Today's browser version reads the studies as indicators it doesn't know, and keeps them.
	if js := alertStateJSON(again); !strings.Contains(js, `"id":"fin:total_revenue","params":{"period":"FQ"}`) || !strings.Contains(js, `"id":"fin:eps_basic"`) {
		t.Errorf("the state is %s", js)
	}
}
