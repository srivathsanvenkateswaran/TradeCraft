package shell

import (
	"context"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/market"
)

// calMarket answers Calendar from its table, by kind, and remembers the queries. The rest is the details'.
type calMarket struct {
	*detailsMarket
	cmu     sync.Mutex
	queries []market.CalendarQuery
	answer  func(q market.CalendarQuery) (market.CalendarPage, error)
}

func (m *calMarket) Calendar(_ context.Context, q market.CalendarQuery) (market.CalendarPage, error) {
	m.cmu.Lock()
	m.queries = append(m.queries, q)
	m.cmu.Unlock()
	return m.answer(q)
}

func (m *calMarket) asked() []market.CalendarQuery {
	m.cmu.Lock()
	defer m.cmu.Unlock()
	return slices.Clone(m.queries)
}

func calNum(v float64) *float64 { return &v }

// calWeek is Monday 5 January 2026, the week of the tests' clock (testStart is its noon).
var calWeek = time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

// calRows is a week of each calendar: economic rows before and after the clock's noon, a company's
// earnings with and without figures, a dividend and an IPO.
func calRows(q market.CalendarQuery) (market.CalendarPage, error) {
	switch q.Kind {
	case market.EconomicCalendar:
		return market.CalendarPage{Rows: []market.CalendarRow{
			{Time: calWeek.Add(9 * time.Hour), Country: "DE", Title: "Factory Orders m/m", Impact: 1, Actual: "0.4%", Forecast: "0.1%", Previous: "-0.2%"},
			{Time: calWeek.Add(13*time.Hour + 30*time.Minute), Country: "US", Title: "ISM Services PMI", Impact: 3, Forecast: "52.5", Previous: "52.1"},
			{Time: calWeek.Add(39 * time.Hour), Country: "US", Title: "JOLTS Job Openings", Impact: 2, Previous: "7.74M"},
			{Time: calWeek.AddDate(0, 0, 4), AllDay: true, Country: "US", Title: "Employment Situation", Impact: 3},
		}}, nil
	case market.EarningsCalendar:
		return market.CalendarPage{Rows: []market.CalendarRow{
			{Time: calWeek.AddDate(0, 0, 1), AllDay: true, Symbol: "US:AAPL", Title: "Apple Inc.", EPSEstimate: calNum(2.1), EPSActual: calNum(2.31),
				RevenueEstimate: calNum(118.2e9), RevenueActual: calNum(124.3e9), Hour: market.AfterClose, MarketCap: calNum(3.88e12)},
			{Time: calWeek.AddDate(0, 0, 2), AllDay: true, Symbol: "US:STZ", Title: "Constellation Brands", EPSEstimate: calNum(3.31), Hour: market.BeforeOpen},
		}}, nil
	case market.DividendCalendar:
		return market.CalendarPage{Rows: []market.CalendarRow{
			{Time: calWeek.AddDate(0, 0, 2), AllDay: true, Symbol: "US:KO", Title: "Coca-Cola", Amount: calNum(0.485), ExDate: calWeek.AddDate(0, 0, 2), PayDate: calWeek.AddDate(0, 0, 16)},
		}}, nil
	}
	return market.CalendarPage{Rows: []market.CalendarRow{
		{Time: calWeek.AddDate(0, 0, 3), AllDay: true, Symbol: "US:NEWCO", Title: "NewCo Holdings", Price: "$17.00-19.00", Shares: "12,500,000"},
	}}, nil
}

// calShell is a shell on stateJSON with m's calendars, the Calendars panel open and its first answer in.
func calShell(t *testing.T, stateJSON string, m *calMarket, setup func(cfg *Config)) *testShell {
	t.Helper()
	if m.detailsMarket == nil {
		m.detailsMarket = newDetailsMarket()
	}
	if m.answer == nil {
		m.answer = calRows
	}
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
		cfg.Market = m
		if setup != nil {
			setup(cfg)
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	press(t, ts.w, calendarsName)
	ts.calSettle(t)
	return ts
}

// calSettle lays out frames until the calendar's answer is in.
func (ts *testShell) calSettle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ts.w.Frame()
		if c := &ts.newsOf().cal; c.asked != "" && !c.loads.Busy() {
			ts.w.Frame()
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the calendar didn't get its answer")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// calTexts is the texts in the overlay panel.
func (ts *testShell) calTexts() []string {
	var out []string
	for _, x := range ts.w.Texts() {
		if x.Bounds.In(ts.over.rect) {
			out = append(out, x.Text)
		}
	}
	return out
}

func (ts *testShell) calHas(t *testing.T, texts ...string) {
	t.Helper()
	all := ts.calTexts()
	for _, text := range texts {
		if !slices.Contains(all, text) {
			t.Errorf("the panel doesn't say %q: %q", text, all)
		}
	}
}

func (ts *testShell) calPress(t *testing.T, name string) {
	t.Helper()
	r, ok := ts.w.FindButtonIn(name, ts.over.rect)
	if !ok {
		t.Fatalf("the panel has no button %q", name)
	}
	ts.w.Click(centre(r))
	ts.calSettle(t)
}

const calChart = `{"panes":[{"symbol":"US:AAPL","tf":"1D"}],"watchlists":{"Main":["US:AAPL","###X","BINANCE:BTCUSDT"]},"activeWatchlist":"Main"}`

// The rail's Calendars button opens the overlay panel with four pills, Economic first; each asks its own
// calendar for the clock's week, Monday to Monday in the chart's zone.
func TestTheFourKinds(t *testing.T) {
	m := &calMarket{}
	ts := calShell(t, calChart, m, nil)
	if pg, ok := ts.overlayPage(); !ok || pg.ID != calendarsID || !pg.Overlay || pg.Order != 80 {
		t.Fatalf("the panel shows %+v (%v)", pg.ID, ok)
	}
	for _, name := range []string{"Economic", "Earnings", "Dividends", "IPO"} {
		if _, ok := ts.w.FindButtonIn(name, ts.over.rect); !ok {
			t.Errorf("no %q pill", name)
		}
	}
	ts.calHas(t, "Jan 5 — 11", "ISM Services PMI")
	for _, name := range []string{"Earnings", "Dividends", "IPO"} {
		ts.calPress(t, name)
	}
	q := m.asked()
	if len(q) != 4 {
		t.Fatalf("asked %d times", len(q))
	}
	for i, kind := range []market.CalendarKind{market.EconomicCalendar, market.EarningsCalendar, market.DividendCalendar, market.IPOCalendar} {
		if q[i].Kind != kind || !q[i].From.Equal(calWeek) || !q[i].To.Equal(calWeek.AddDate(0, 0, 7)) {
			t.Errorf("query %d is %+v", i, q[i])
		}
	}
	ts.calHas(t, "NEWCO", "$17.00-19.00", "12,500,000")
	// The next week, and back with Today.
	ts.calPress(t, "Next week")
	if q := m.asked(); !q[len(q)-1].From.Equal(calWeek.AddDate(0, 0, 7)) {
		t.Errorf("Next week asked from %v", q[len(q)-1].From)
	}
	ts.calHas(t, "Jan 12 — 18")
	ts.calPress(t, "Today")
	ts.calHas(t, "Jan 5 — 11")
}

// The times are in the chart's zone: UTC on a new install, and the clock's own zone for a chart that keeps
// local time, until the zone is changed.
func TestCalendarTimesFollowTheChartsZone(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	local := func(cfg *Config) { cfg.Now = func() time.Time { return testStart.In(ist) } }
	ts := calShell(t, "", &calMarket{}, local)
	ts.calHas(t, "13:30", "09:00")
	// A chart saved before stage 2 has no zone and keeps the local time.
	m := &calMarket{}
	ts = calShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"1D"}]}`, m, local)
	ts.calHas(t, "19:00", "14:30")
	if q := m.asked(); !q[0].From.Equal(time.Date(2026, 1, 5, 0, 0, 0, 0, ist)) {
		t.Errorf("the week starts %v, want Monday's midnight in the chart's zone", q[0].From)
	}
	// The zone changed: the times follow in the next frame, and nothing is asked again.
	ts.setUTC(true)
	ts.w.Frame()
	ts.w.Frame()
	ts.calHas(t, "13:30")
	if len(m.asked()) != 1 {
		t.Errorf("a change of zone asked again: %d", len(m.asked()))
	}
}

// An economic row has its time, its country, its importance and its title, and under them Actual, Forecast
// and Prior as tradingview.com's panel has them (measurements 48): each in its own third of the row after the
// time's column, "Prior: 2.5%", a figure that isn't there left out with its name, and a fall with U+2212. The
// next event's time is in the red badge; a day without a time says so.
func TestEconomicRows(t *testing.T) {
	ts := calShell(t, calChart, &calMarket{}, nil)
	c := &ts.newsOf().cal
	if got := c.list.RowHeight; got != 62 {
		t.Errorf("a row is %v high, want 62", got)
	}
	ts.calHas(t, "Monday, January 5", "Tuesday, January 6", "Friday, January 9", "Factory Orders m/m", "DE", "US",
		"Actual:", "Forecast:", "Prior:", "0.4%", "0.1%", "−0.2%", "52.5", "All day", "Employment Situation")
	xs := map[string][]int{}
	for _, x := range ts.w.Texts() {
		if x.Bounds.In(ts.over.rect) {
			xs[x.Text] = append(xs[x.Text], x.Bounds.Min.X)
		}
	}
	// Factory Orders has all three, ISM no actual figure, JOLTS only the prior one and Employment none.
	if len(xs["Actual:"]) != 1 || len(xs["Forecast:"]) != 2 || len(xs["Prior:"]) != 3 {
		t.Fatalf("Actual: at %v, Forecast: at %v, Prior: at %v: want 1, 2 and 3 of them", xs["Actual:"], xs["Forecast:"], xs["Prior:"])
	}
	a, f, p := xs["Actual:"][0], xs["Forecast:"][0], xs["Prior:"][0]
	third := (ts.over.rect.Max.X - a) / 3
	if d := f - a; d < third-1 || d > third+1 || p-f != d || xs["Forecast:"][1] != f || xs["Prior:"][1] != p || xs["Prior:"][2] != p {
		t.Errorf("Actual: at %d, Forecast: at %v, Prior: at %v: want each a third of the row's rest (%d) after the one before, on every row", a, xs["Forecast:"], xs["Prior:"], third)
	}
	// The clock is Monday's noon: 13:30 is the next event.
	if c.next != 1 {
		t.Errorf("the next event is row %d, want 1", c.next)
	}
	if got := calImpactName(3) + calImpactName(2) + calImpactName(1); got != "High importanceMedium importanceLow importance" {
		t.Errorf("the importance marks are named %q", got)
	}
	if hi, other := calImpactColour(ts.th, 3), calImpactColour(ts.th, 2); hi != calHigh || other != ts.th.Text {
		t.Errorf("the marks are %v and %v", hi, other)
	}
}

// The filter button's menu: Only high importance and Watchlist only as switches, Countries with G20 picked,
// and the chart's zone under Timezone. Each choice asks again with it.
func TestTheFilterMenu(t *testing.T) {
	m := &calMarket{}
	ts := calShell(t, calChart, m, nil)
	c := &ts.newsOf().cal
	if q := m.asked()[0]; !slices.Equal(q.Countries, calG20) || q.MinImpact != 0 {
		t.Fatalf("the first query is %+v, want the G20 and every importance", q)
	}
	ts.calPress(t, "Filters")
	items := c.menu.Items
	var labels []string
	for _, it := range items {
		labels = append(labels, it.Label)
	}
	if want := []string{"Only high importance", "", "Countries", "", "Timezone"}; !slices.Equal(labels, want) {
		t.Fatalf("the menu has %q, want %q", labels, want)
	}
	if items[0].Trailing != kit.TrailingSwitch || items[0].On || len(items[2].Sub) != 2 || !items[2].Sub[0].Picked || items[2].Sub[0].Label != "G20" || items[4].Detail != "UTC" {
		t.Errorf("the rows are %+v", items)
	}
	c.calToggle(ts.Shell, calOnlyHigh)
	ts.calSettle(t)
	c.calCountries(ts.Shell, true)
	ts.calSettle(t)
	q := m.asked()
	if last := q[len(q)-1]; len(q) != 3 || last.MinImpact != 3 || len(last.Countries) != 0 {
		t.Errorf("after the choices the query is %+v of %d", last, len(q))
	}
	if _, ok := ts.w.FindButtonIn("Filters (2)", ts.over.rect); !ok {
		t.Error("the button doesn't count the filters that are set")
	}
}

// Earnings have the estimate and the reported EPS with the surprise, and revenue where a source has it;
// with Nasdaq's rows alone there are no revenue columns.
func TestEarningsWithEstimates(t *testing.T) {
	m := &calMarket{}
	ts := calShell(t, calChart, m, nil)
	ts.calPress(t, "Earnings")
	// The titles that don't fit their columns are on two lines; "Market cap" fits in the panel's full half.
	ts.calHas(t, "AAPL", "Apple Inc.", "Time", "EPS", "estimate", "Surprise", "Revenue", "surprise", "Market cap",
		"After close", "2.10", "2.31", "+10.00%", "118.2 B", "124.3 B", "+5.16%", "3.88 T", "STZ", "Before open", "3.31")
	if c := &ts.newsOf().cal; c.list.RowHeight != 41 {
		t.Errorf("a row is %v high, want 41", c.list.RowHeight)
	}
	// Nasdaq's columns only.
	m.answer = func(q market.CalendarQuery) (market.CalendarPage, error) {
		return market.CalendarPage{Rows: []market.CalendarRow{{Time: calWeek.AddDate(0, 0, 1), AllDay: true, Symbol: "US:AAPL", Title: "Apple Inc.", EPSEstimate: calNum(2.1)}},
			Missing: &market.Missing{What: "Revenue estimates and reported figures", Why: "Nasdaq's calendar has EPS forecasts only.", Provider: "finnhub"}}, nil
	}
	ts.calPress(t, "Next week")
	all := ts.calTexts()
	if slices.Contains(all, "Revenue") || slices.Contains(all, "Revenue estimate") || slices.Contains(all, "Time") || slices.Contains(all, "cap") || !slices.Contains(all, "EPS estimate") {
		t.Errorf("without revenue figures the columns are %q", all)
	}
	// What a key would add is said over the rows.
	if !slices.ContainsFunc(all, func(s string) bool { return strings.Contains(s, "Nasdaq's calendar has EPS forecasts only.") }) {
		t.Errorf("the panel doesn't say what is missing: %q", all)
	}
	// Dividends.
	m.answer = calRows
	ts.calPress(t, "Dividends")
	ts.calHas(t, "KO", "Amount", "Ex-dividend date", "Payment date", "0.485", "Jan 7, 2026", "Jan 21, 2026")
}

// Watchlist only asks for the watchlist's symbols, for earnings and dividends; sections aren't symbols.
func TestWatchlistOnlyFilter(t *testing.T) {
	m := &calMarket{}
	ts := calShell(t, calChart, m, nil)
	c := &ts.newsOf().cal
	ts.calPress(t, "Earnings")
	if len(c.calMenuItems(ts.Shell)) != 3 || c.calMenuItems(ts.Shell)[0].Label != "Watchlist only" {
		t.Fatalf("the earnings' menu is %+v", c.calMenuItems(ts.Shell))
	}
	c.calToggle(ts.Shell, calMine)
	ts.calSettle(t)
	q := m.asked()
	if last := q[len(q)-1]; last.Kind != market.EarningsCalendar || !slices.Equal(last.Symbols, []string{"US:AAPL", "BINANCE:BTCUSDT"}) || len(last.Countries) != 0 {
		t.Errorf("Watchlist only asked %+v", last)
	}
	// The economic calendar has no symbols to narrow.
	ts.calPress(t, "Economic")
	q = m.asked()
	if last := q[len(q)-1]; len(last.Symbols) != 0 {
		t.Errorf("the economic calendar was asked for symbols: %+v", last)
	}
}

// Without a Finnhub key the IPO calendar says so, and links to the key in Settings › Data.
func TestIPOsWithoutAKeySayWhy(t *testing.T) {
	m := &calMarket{answer: func(q market.CalendarQuery) (market.CalendarPage, error) {
		if q.Kind == market.IPOCalendar {
			return market.CalendarPage{Rows: []market.CalendarRow{}, Missing: &market.Missing{What: "The IPO calendar",
				Why: "Only Finnhub has a free IPO calendar, and it needs a free key.", Provider: "finnhub"}}, nil
		}
		return calRows(q)
	}}
	ts := calShell(t, calChart, m, func(cfg *Config) { cfg.Sources = &fakeSources{} })
	ts.calPress(t, "IPO")
	ts.calHas(t, "The IPO calendar", "Only Finnhub has a free IPO calendar, and it needs a free key.")
	r, ok := ts.w.FindButtonIn("Add a key for Finnhub in Settings", ts.over.rect)
	if !ok {
		t.Fatal("no link to the key")
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	d := &ts.chartSettings
	if i := d.tabs.Selected - sectionCanvas - 1; !d.dialog.IsOpen(&ts.host) || i < 0 || i >= len(d.sections) || d.sections[i].ID != dataSection {
		t.Errorf("the link didn't open Settings › Data: open %v, tab %d", d.dialog.IsOpen(&ts.host), d.tabs.Selected)
	}
}

// Forex Factory has this week only: next week's rows say what isn't available, with what FRED fills.
func TestNextWeekSaysWhatIsMissing(t *testing.T) {
	missing := market.Missing{What: "Economic events of other weeks", Why: "Forex Factory's file covers this week only. A free FRED key adds US releases' dates for other weeks.", Provider: "fred"}
	m := &calMarket{answer: func(q market.CalendarQuery) (market.CalendarPage, error) {
		if q.Kind == market.EconomicCalendar && q.From.After(calWeek) {
			return market.CalendarPage{Rows: []market.CalendarRow{}, Missing: &missing}, nil
		}
		return calRows(q)
	}}
	ts := calShell(t, calChart, m, nil)
	ts.calPress(t, "Next week")
	ts.calHas(t, "Jan 12 — 18", missing.What, missing.Why)
	// With FRED's dates the rows show, and what is still missing is said over them.
	m.answer = func(q market.CalendarQuery) (market.CalendarPage, error) {
		return market.CalendarPage{Rows: []market.CalendarRow{{Time: calWeek.AddDate(0, 0, 16), AllDay: true, Country: "US", Title: "Consumer Price Index", Impact: 3}},
			Missing: &market.Missing{What: "Economic events of other weeks", Why: "Forex Factory's file covers this week only. FRED's US release dates are shown."}}, nil
	}
	ts.calPress(t, "Next week")
	ts.calHas(t, "Consumer Price Index")
	if all := ts.calTexts(); !slices.ContainsFunc(all, func(s string) bool { return strings.Contains(s, "FRED's US release dates are shown.") }) {
		t.Errorf("the panel doesn't say what the week lacks: %q", all)
	}
}

// A click on a row with a symbol shows it on the active chart, and the panel stays open.
func TestARowsSymbolOpensItsChart(t *testing.T) {
	ts := calShell(t, calChart, &calMarket{}, nil)
	ts.calPress(t, "Dividends")
	r, ok := findIn(ts.w, ts.over.rect, "KO")
	if !ok {
		t.Fatal("no row for KO")
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	ts.w.Frame()
	if ts.cur().shown.Symbol != "US:KO" {
		t.Errorf("the chart shows %q", ts.cur().shown.Symbol)
	}
	if pg, ok := ts.overlayPage(); !ok || pg.ID != calendarsID {
		t.Error("the panel closed")
	}
	// An economic row has no symbol: nothing changes.
	ts.calPress(t, "Economic")
	r, _ = findIn(ts.w, ts.over.rect, "ISM Services PMI")
	ts.w.Click(centre(r))
	ts.w.Frame()
	if ts.cur().shown.Symbol != "US:KO" {
		t.Errorf("an economic row changed the chart to %q", ts.cur().shown.Symbol)
	}
}

// A hidden tab's panel asks nothing; shown again, a calendar older than its lifetime is asked anew.
func TestAHiddenCalendarAsksNothing(t *testing.T) {
	m := &calMarket{}
	now := testStart
	ts := calShell(t, calChart, m, func(cfg *Config) { cfg.Now = func() time.Time { return now } })
	ts.SetHidden(true)
	now = now.Add(2 * time.Hour)
	ts.w.Frame()
	if len(m.asked()) != 1 {
		t.Fatalf("a hidden tab asked: %d", len(m.asked()))
	}
	ts.SetHidden(false)
	ts.calSettle(t)
	if len(m.asked()) != 2 {
		t.Errorf("shown again after two hours it asked %d times, want 2", len(m.asked()))
	}
}

// The next event's badge moves on when the event has passed, without a new answer.
func TestTheNextBadgeMovesOn(t *testing.T) {
	now := testStart
	ts := calShell(t, calChart, &calMarket{}, func(cfg *Config) { cfg.Now = func() time.Time { return now } })
	c := &ts.newsOf().cal
	if c.next != 1 {
		t.Fatalf("the next event is row %d", c.next)
	}
	now = c.rows[1].Time.Add(time.Minute)
	ts.w.Frame()
	if c.next != 2 {
		t.Errorf("after row 1's time the badge is on row %d", c.next)
	}
}

// The Calendars panel is TradingView's overlay panel: the window's right half, over the header and the rail
// (measurements 32.4 and TM1's note on decision 2), like the screener's.
func TestCalendarsCoverTheRightHalf(t *testing.T) {
	ts := calShell(t, calChart, &calMarket{}, nil)
	if ts.over.rect.Min.X != 640 || ts.over.rect.Max.X != 1280 || ts.over.rect.Min.Y != 0 {
		t.Fatalf("the panel is at %v, want the right half from the top", ts.over.rect)
	}
	if _, open := ts.overlayPage(); !open {
		t.Fatal("the panel isn't open")
	}
}

// With the earnings' eight columns the symbol's column is 80 wide, and the company's name beside the ticker
// was cut to "Ap…". A table whose names don't fit beside their tickers has them under the tickers, on a
// line of their own that may run under the figures, which are on the ticker's line: every name is whole.
// A table with room (the dividends' three columns) keeps the name beside the ticker.
func TestCalendarNamesAreWhole(t *testing.T) {
	m := &calMarket{}
	ts := calShell(t, calChart, m, nil)
	ts.calPress(t, "Earnings")
	th := ts.th
	bounds := func(text string) image.Rectangle {
		t.Helper()
		var r image.Rectangle
		for _, x := range ts.w.Texts() {
			if x.Text == text && x.Bounds.In(ts.over.rect) && (r.Empty() || x.Bounds.Min.X < r.Min.X) {
				r = x.Bounds // the leftmost: the row's, not one of what the panel covers
			}
		}
		if r.Empty() {
			t.Fatalf("the panel doesn't say %q", text)
		}
		return r
	}
	mgtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	full := func(text string, st kit.TextStyle) int { return th.Measure(mgtx, text, st).X }
	for _, pair := range [][2]string{{"AAPL", "Apple Inc."}, {"STZ", "Constellation Brands"}} {
		tick, name := bounds(pair[0]), bounds(pair[1])
		if name.Dx() < full(pair[1], kit.Small) {
			t.Errorf("%s is cut: %d wide, %d whole", pair[1], name.Dx(), full(pair[1], kit.Small))
		}
		if name.Min.Y < tick.Max.Y-2 || name.Min.X != tick.Min.X {
			t.Errorf("%s is at %v, its ticker at %v: want the name under the ticker", pair[1], name, tick)
		}
	}
	// The figures are on the ticker's line.
	if eps, tick := bounds("2.31"), bounds("AAPL"); eps.Min.Y != tick.Min.Y {
		t.Errorf("the EPS is at %v, the ticker at %v", eps, tick)
	}
	ts.calPress(t, "Dividends")
	tick, name := bounds("KO"), bounds("Coca-Cola")
	if name.Min.X <= tick.Max.X || name.Min.Y >= tick.Max.Y {
		t.Errorf("with room the name is at %v, the ticker at %v: want it beside the ticker", name, tick)
	}
}
