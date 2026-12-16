package shell

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
)

// evMarket answers Events from its table and remembers what was asked. The rest is the details'.
type evMarket struct {
	*detailsMarket
	emu    sync.Mutex
	asks   []evAsk
	events func(symbol string) []market.ChartEvent
	hold   chan struct{} // when set, an answer waits for it
}

type evAsk struct {
	symbol   string
	from, to int64
	kinds    []market.EventKind
}

func (m *evMarket) Events(ctx context.Context, symbol string, from, to int64, kinds []market.EventKind) ([]market.ChartEvent, error) {
	m.emu.Lock()
	m.asks = append(m.asks, evAsk{symbol, from, to, slices.Clone(kinds)})
	hold, events := m.hold, m.events
	m.emu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	var out []market.ChartEvent
	for _, e := range events(symbol) {
		if e.Time >= from && e.Time < to && slices.Contains(kinds, e.Kind) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *evMarket) asked() []evAsk {
	m.emu.Lock()
	defer m.emu.Unlock()
	return slices.Clone(m.asks)
}

func evAt(d time.Duration) int64 { return testStart.Add(d).Unix() }

// evStock is a stock's events around the tests' clock: earnings that beat and that missed, a dividend, a
// split, economic events before and after now, and two headlines.
func evStock(symbol string) []market.ChartEvent {
	if symbol != "US:AAPL" {
		return []market.ChartEvent{{Kind: market.HeadlineEvent, Time: evAt(-3 * time.Hour), Title: symbol + " in the news", Detail: "Wire", URL: "https://example.com/other"}}
	}
	return []market.ChartEvent{
		{Kind: market.EarningsEvent, Time: evAt(-200 * time.Hour), Title: "Earnings", Detail: "EPS 1.9 (estimate 2.05)", Value: 1.9,
			EPSActual: calNum(1.9), EPSEstimate: calNum(2.05)},
		{Kind: market.EarningsEvent, Time: evAt(-100 * time.Hour), Title: "Earnings", Detail: "EPS 2.31 (estimate 2.1)", Value: 2.31,
			EPSActual: calNum(2.31), EPSEstimate: calNum(2.1), RevenueActual: calNum(124.3e9), RevenueEstimate: calNum(118.2e9), Period: "Dec 2025"},
		{Kind: market.DividendEvent, Time: evAt(-70 * time.Hour), Title: "Dividend", Detail: "Amount 0.26", Value: 0.26},
		{Kind: market.SplitEvent, Time: evAt(-40 * time.Hour), Title: "Split", Detail: "4:1", Value: 4},
		{Kind: market.EconomicEvent, Time: evAt(-20 * time.Hour), Title: "US ISM Services PMI", Detail: "Actual 52.6  Forecast 52.5  Prior 52.1", Impact: 3},
		{Kind: market.EconomicEvent, Time: evAt(4 * time.Hour), Title: "US JOLTS Job Openings", Detail: "Actual —  Forecast —  Prior 7.74M", Impact: 2},
		{Kind: market.HeadlineEvent, Time: evAt(-10 * time.Hour), Title: "Apple's shares rise", Detail: "Reuters", URL: "https://example.com/apple-1"},
		{Kind: market.HeadlineEvent, Time: evAt(-2 * time.Hour), Title: "What to watch in Apple's quarter", Detail: "MarketWatch", URL: "javascript:alert(1)"},
	}
}

const (
	evChart     = `{"panes":[{"symbol":"US:AAPL","tf":"1h"}]}`
	evTwoCharts = `{"layout":"2v","panes":[{"symbol":"US:AAPL","tf":"1h"},{"symbol":"US:AAPL","tf":"1h"}]}`
)

// evShell is a shell on stateJSON with m's events, its charts loaded and their events in.
func evShell(t *testing.T, stateJSON string, m *evMarket, setup func(f *fakeData, cfg *Config)) *testShell {
	t.Helper()
	if m.detailsMarket == nil {
		m.detailsMarket = newDetailsMarket()
	}
	if m.events == nil {
		m.events = evStock
	}
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		cfg.Market = m
		if setup != nil {
			setup(f, cfg)
		}
	})
	waitForAll(t, ts)
	ts.evSettle(t)
	return ts
}

// evSettle lays out frames until no events are under way.
func (ts *testShell) evSettle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ts.w.Frame()
		if !ts.newsOf().ev.busy() {
			ts.w.Frame()
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the events didn't come")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// evMarks is slot k's chart's events as "kind letter" in time order.
func (ts *testShell) evMarks(k int) []string {
	var out []string
	for _, e := range ts.slots[k].chart.TimeEvents() {
		out = append(out, e.Kind+" "+e.Letter)
	}
	return out
}

func (ts *testShell) evOf(t *testing.T, k int, kind string, n int) chart.TimeEvent {
	t.Helper()
	for _, e := range ts.slots[k].chart.TimeEvents() {
		if e.Kind == kind {
			if n == 0 {
				return e
			}
			n--
		}
	}
	t.Fatalf("chart %d has no such %s event: %v", k, kind, ts.evMarks(k))
	return chart.TimeEvent{}
}

// setEvents writes Settings › Events' keys.
func (ts *testShell) setEvents(t *testing.T, js string) {
	t.Helper()
	patch(t, ts, "settings", `{"events":`+js+`}`)
	ts.evSettle(t)
}

// A stock's chart has its earnings, dividends and splits on the time scale, with the economic events to come
// and the latest news: earnings in the beat's or the miss's colour, the rest in TradingView's.
func TestEarningsDividendsSplitsOnAStock(t *testing.T) {
	m := &evMarket{}
	ts := evShell(t, evChart, m, nil)
	want := []string{"earnings E", "earnings E", "dividend D", "split S", "headline N", "headline N", "economic US"}
	if got := ts.evMarks(0); !slices.Equal(got, want) {
		t.Fatalf("the chart's events are %q, want %q", got, want)
	}
	if miss, beat := ts.evOf(t, 0, "earnings", 0), ts.evOf(t, 0, "earnings", 1); miss.Color != ts.th.Down || beat.Color != evBeat {
		t.Errorf("a miss is %v and a beat %v", miss.Color, beat.Color)
	}
	if d, n := ts.evOf(t, 0, "dividend", 0), ts.evOf(t, 0, "headline", 0); d.Color != evBlue || n.Color != evNewsDark {
		t.Errorf("a dividend is %v and news %v", d.Color, n.Color)
	}
	a := m.asked()
	if len(a) != 1 || a[0].symbol != "US:AAPL" {
		t.Fatalf("asked %+v", a)
	}
	for _, k := range []market.EventKind{market.EarningsEvent, market.DividendEvent, market.SplitEvent, market.EconomicEvent, market.HeadlineEvent} {
		if !slices.Contains(a[0].kinds, k) {
			t.Errorf("%s wasn't asked for", k)
		}
	}
	from, to, _ := ts.slots[0].chart.VisibleSpan()
	if a[0].from > from || a[0].to < to {
		t.Errorf("asked %d to %d for a view of %d to %d", a[0].from, a[0].to, from, to)
	}
	// Each kind off takes its marks away, and asks for nothing new while the others are there.
	ts.setEvents(t, `{"earnings":false,"dividends":false,"splits":false}`)
	if got := ts.evMarks(0); !slices.Equal(got, want[4:]) {
		t.Errorf("without the company's events the chart has %q", got)
	}
	// A symbol change drops the old symbol's marks in the same frame.
	ts.within(ts.slots[0], func() { ts.setSymbol("BINANCE:BTCUSDT") })
	ts.w.Frame()
	for _, e := range ts.slots[0].chart.TimeEvents() {
		if strings.Contains(e.Title, "Apple") || e.Kind == "economic" && e.Title != "" && ts.slots[0].shown.Symbol != "BINANCE:BTCUSDT" {
			t.Errorf("the old symbol's %q stays", e.Title)
		}
	}
	ts.evSettle(t)
	if got := ts.evMarks(0); !slices.Equal(got, []string{"headline N"}) {
		t.Errorf("the new symbol's events are %q", got)
	}
}

// The seed of an alert from an earnings mark is the chart's symbol and the figure, with no financial operand.
func TestSeedFromAnEarningsMark(t *testing.T) {
	ts := evShell(t, evChart, &evMarket{}, nil)
	for _, figure := range []string{"eps", "revenue"} {
		sd := ts.seedFromEarnings(ts.slots[0], figure)
		if sd.Symbol != "US:AAPL" || sd.TF != "1h" || sd.Earnings != figure || sd.Watchlist != "" {
			t.Errorf("the seed for %s is %+v", figure, sd)
		}
		if strings.Contains(string(sd.Left)+string(sd.Right), "financial") {
			t.Errorf("the seed for %s has a financial operand: %s %s", figure, sd.Left, sd.Right)
		}
	}
	if sd := ts.seedFromEarnings(ts.slots[0], "ebitda"); sd.Earnings != "eps" {
		t.Errorf("an unknown figure seeds %q, want eps", sd.Earnings)
	}
}

// evClick clicks slot k's mark of the event with the id, and returns the card's rows.
func (ts *testShell) evClick(t *testing.T, k int, id string) []string {
	t.Helper()
	return ts.evClickAt(t, k, id, 1)
}

// evClickAt is evClick in a window of scale px per dp.
func (ts *testShell) evClickAt(t *testing.T, k int, id string, scale float32) []string {
	t.Helper()
	sl := ts.slots[k]
	// The mark is found by clicking along the marks' row until the card has the event.
	c := &ts.newsOf().ev
	y := float32(sl.rect.Max.Y) - 50*scale
	for x := float32(sl.rect.Min.X) + 4*scale; x < float32(sl.rect.Max.X)-70*scale; x += 6 * scale {
		ts.w.Click(x, y)
		ts.w.Frame()
		if c.card.IsOpen(&ts.host) {
			if slices.ContainsFunc(c.card.events, func(e chart.TimeEvent) bool { return e.ID == id }) {
				return c.card.texts()
			}
			c.card.Close(&ts.host)
			ts.w.Frame()
		}
	}
	t.Fatalf("no mark opened a card with %s", id)
	return nil
}

// An earnings mark's card is TradingView's (32.7): "Earnings & Revenue" over the date and the period, then
// EARNINGS and REVENUE each with Reported, Estimate and Surprise (the amount and the percent, in the up
// colour after a beat); no row is highlighted until the pointer is on it. With alerts wired it has a row for
// an alert on each figure: it opens the Create alert dialog on the earnings form with that figure.
func TestAnEarningsMarkOpensAnEarningsAlert(t *testing.T) {
	fa := &alertsFake{}
	ts := evShell(t, evChart, &evMarket{}, func(_ *fakeData, cfg *Config) { cfg.Alerts = fa })
	beat := ts.evOf(t, 0, "earnings", 1)
	rows := ts.evClick(t, 0, beat.ID)
	// tradingview.com's card (measurements 48) writes a day as "Mon 02 Nov '26" and a period as "Sep '26", and
	// a beat's surprise without a plus, "0.111 (5.56%)".
	day := time.Unix(evAt(-100*time.Hour), 0).UTC().Format("Mon 02 Jan '06")
	want := []string{"Earnings & Revenue", "Date | " + day, "Period Ending | Dec '25", "EARNINGS", "Reported | 2.31", "Estimate | 2.10",
		"Surprise | 0.21 (10.00%)", "REVENUE", "Reported | 124.3 B", "Estimate | 118.2 B", "Surprise | 6.1 B (5.16%)",
		"Add alert on EPS…", "Add alert on revenue…"}
	if !slices.Equal(rows, want) {
		t.Fatalf("the card is\n%q, want\n%q", rows, want)
	}
	c := &ts.newsOf().ev
	// 300 wide, with a stripe of 4 at its left in the mark's colour.
	if got := c.card.Rect().Dx(); got != 300 {
		t.Errorf("the card is %d wide, want 300", got)
	}
	if c.card.stripe != beat.Color || beat.Color.A == 0 {
		t.Errorf("the card's stripe is %v, the mark's colour %v", c.card.stripe, beat.Color)
	}
	for _, r := range c.card.rows {
		if r.label == "Surprise" && r.col != ts.th.Up {
			t.Errorf("a beat's surprise is %v, want the up colour", r.col)
		}
	}
	if c.card.hot() >= 0 {
		t.Errorf("row %d is highlighted with the pointer away from the card", c.card.hot())
	}
	i := slices.IndexFunc(c.card.rows, func(r evCardRow) bool { return r.label == "Add alert on revenue…" })
	j := slices.IndexFunc(c.card.rows, func(r evCardRow) bool { return r.label == "Add alert on EPS…" })
	if i < 0 || j < 0 {
		t.Fatalf("the card has no alert rows: %q", rows)
	}
	c.cardPick(ts.Shell, i)
	ts.w.Frame()
	d := ts.alertDialog()
	if !d.dialog.IsOpen(&ts.host) || !d.earnings || d.symbol != "US:AAPL" || earningsFigures[d.figure.Value].ID != "revenue" {
		t.Fatalf("the dialog is open %v, earnings %v on %q with figure %d", d.dialog.IsOpen(&ts.host), d.earnings, d.symbol, d.figure.Value)
	}
	// A dividend's card has no alert row, and a headline's row opens the publisher's page only for a web link.
	d.dialog.Close(&ts.host)
	ts.w.Frame()
	rows = ts.evClick(t, 0, ts.evOf(t, 0, "dividend", 0).ID)
	if want := []string{"Dividends", "Ex-dividend date | " + time.Unix(evAt(-70*time.Hour), 0).UTC().Format("Mon 02 Jan '06"), "Amount | 0.26"}; !slices.Equal(rows, want) {
		t.Errorf("the dividend's card is %q, want %q", rows, want)
	}
}

// A miss's card has its surprise in the down colour, and a report without revenue has no REVENUE.
func TestAMissesCard(t *testing.T) {
	m := &evMarket{events: func(string) []market.ChartEvent {
		return []market.ChartEvent{{Kind: market.EarningsEvent, Time: evAt(-30 * time.Hour), EPSActual: calNum(1.9), EPSEstimate: calNum(2.05)}}
	}}
	ts := evShell(t, evChart, m, nil)
	rows := ts.evClick(t, 0, ts.evOf(t, 0, "earnings", 0).ID)
	if !slices.Contains(rows, "Surprise | −0.15 (−7.32%)") || slices.Contains(rows, "REVENUE") {
		t.Errorf("the miss's card is %q", rows)
	}
	for _, r := range ts.newsOf().ev.card.rows {
		if r.label == "Surprise" && r.col != ts.th.Down {
			t.Errorf("a miss's surprise is %v, want the down colour", r.col)
		}
	}
}

// A day's event (an earnings date, which the sources give as 00:00 UTC) has its own date on the card west of
// UTC too.
func TestADaysEventsCardHasItsDate(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	day := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC).Unix() // the day before the tests' clock
	m := &evMarket{events: func(string) []market.ChartEvent {
		return []market.ChartEvent{{Kind: market.EarningsEvent, Time: day, Title: "Earnings", EPSActual: calNum(2.31), EPSEstimate: calNum(2.1)}}
	}}
	ts := evShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"1h"}]}`, m, func(_ *fakeData, cfg *Config) {
		cfg.Now = func() time.Time { return testStart.In(ny) }
	})
	if e := ts.evOf(t, 0, "earnings", 0); !e.Day {
		t.Errorf("an earnings mark isn't a day's: %+v", e)
	}
	rows := ts.evClick(t, 0, ts.evOf(t, 0, "earnings", 0).ID)
	if !slices.Contains(rows, "Date | Sun 04 Jan '26") {
		t.Errorf("the Jan 4 report's card reads %q", rows)
	}
}

// The mark's colour is from the report's figures, not from words: a beat, a miss, and muted for a report
// without both or with figures that aren't numbers.
func TestAnEarningsMarksColourIsFromItsFigures(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	m := &evMarket{events: func(string) []market.ChartEvent {
		return []market.ChartEvent{
			{Kind: market.EarningsEvent, Time: evAt(-200 * time.Hour), EPSActual: calNum(-0.05), EPSEstimate: calNum(-0.1), Detail: "EPS 1 (estimate 2)"},
			{Kind: market.EarningsEvent, Time: evAt(-150 * time.Hour), EPSActual: calNum(-0.2), EPSEstimate: calNum(-0.1)},
			{Kind: market.EarningsEvent, Time: evAt(-100 * time.Hour), EPSEstimate: calNum(1.4)},
			{Kind: market.EarningsEvent, Time: evAt(-50 * time.Hour), EPSActual: &nan, EPSEstimate: calNum(1)},
			{Kind: market.EarningsEvent, Time: evAt(-20 * time.Hour), EPSActual: calNum(1), EPSEstimate: &inf},
		}
	}}
	ts := evShell(t, evChart, m, nil)
	want := []color.NRGBA{evBeat, ts.th.Down, ts.th.Muted, ts.th.Muted, ts.th.Muted}
	for k, w := range want {
		if e := ts.evOf(t, 0, "earnings", k); e.Color != w {
			t.Errorf("report %d is %v, want %v", k, e.Color, w)
		}
	}
}

// Only future events: an economic event that has passed has no mark until the switch is off.
func TestEconomicEventsOnlyFuture(t *testing.T) {
	ts := evShell(t, evChart, &evMarket{}, nil)
	count := func() (n int) {
		for _, e := range ts.slots[0].chart.TimeEvents() {
			if e.Kind == "economic" {
				n++
			}
		}
		return n
	}
	if count() != 1 || ts.evOf(t, 0, "economic", 0).Title != "US JOLTS Job Openings" {
		t.Fatalf("with Only future events the chart has %q", ts.evMarks(0))
	}
	ts.setEvents(t, `{"onlyFuture":false}`)
	if count() != 2 {
		t.Errorf("without it the chart has %q", ts.evMarks(0))
	}
	ts.setEvents(t, `{"economic":false}`)
	if count() != 0 {
		t.Errorf("with Economic events off the chart has %q", ts.evMarks(0))
	}
}

// Events breaks: each economic event has a vertical line in the breaks' colour.
func TestEventsBreaksDrawVerticalLines(t *testing.T) {
	ts := evShell(t, evChart, &evMarket{}, nil)
	if e := ts.evOf(t, 0, "economic", 0); e.Line.A != 0 {
		t.Fatalf("a break without the setting: %v", e.Line)
	}
	ts.setEvents(t, `{"breaks":true,"onlyFuture":false}`)
	for n := 0; n < 2; n++ {
		if e := ts.evOf(t, 0, "economic", n); e.Line != evBreak {
			t.Errorf("event %d's line is %v, want the breaks' colour", n, e.Line)
		}
	}
	if e := ts.evOf(t, 0, "earnings", 0); e.Line.A != 0 {
		t.Errorf("an earnings mark has a line: %v", e.Line)
	}
	ts.setEvents(t, `{"breaks":true,"breaksColor":"#ff9800"}`)
	if e := ts.evOf(t, 0, "economic", 0); e.Line != theme.Hex("#ff9800") {
		t.Errorf("the line is %v, want the picked colour", e.Line)
	}
}

// Latest news: the symbol's headlines are marks; a click's card lists them, and a row opens the publisher.
func TestLatestNewsMarks(t *testing.T) {
	var opened []string
	ts := evShell(t, evChart, &evMarket{}, func(_ *fakeData, cfg *Config) { cfg.OpenURL = func(u string) { opened = append(opened, u) } })
	first := ts.evOf(t, 0, "headline", 0)
	rows := ts.evClick(t, 0, first.ID)
	if !slices.ContainsFunc(rows, func(r string) bool { return strings.HasPrefix(r, "Apple's shares rise | Reuters") }) {
		t.Fatalf("the card is %q", rows)
	}
	c := &ts.newsOf().ev
	for i := range c.card.rows {
		c.cardPick(ts.Shell, i)
	}
	if !slices.Equal(opened, []string{"https://example.com/apple-1"}) {
		t.Errorf("the card's rows opened %q", opened)
	}
	ts.setEvents(t, `{"news":false}`)
	if got := ts.evMarks(0); slices.Contains(got, "headline N") {
		t.Errorf("with Latest news off the chart has %q", got)
	}
}

// News notification turned on later, or Latest news turned on, tells nothing of the headlines there were: only
// one newer than what the first answer with the news had is news. The shell keeps the last 32 told.
func TestNewsNotificationTellsOnlyNews(t *testing.T) {
	now := testStart
	m := &evMarket{}
	ts := evShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"1h"}],"settings":{"events":{"news":false}}}`, m, func(_ *fakeData, cfg *Config) {
		cfg.Now = func() time.Time { return now }
	})
	c := &ts.newsOf().ev
	ts.setEvents(t, `{"news":false,"newsNotify":true}`)
	if len(c.toasts) != 0 {
		t.Fatalf("old headlines were told as news: %q", c.toasts)
	}
	var fresh []market.ChartEvent
	for i := range 40 {
		fresh = append(fresh, market.ChartEvent{Kind: market.HeadlineEvent, Time: evAt(time.Duration(i+1) * time.Second), Title: fmt.Sprintf("Story %d", i+1), URL: "https://example.com/s"})
	}
	m.emu.Lock()
	m.events = func(symbol string) []market.ChartEvent { return append(evStock(symbol), fresh...) }
	m.emu.Unlock()
	now = now.Add(6 * time.Minute)
	ts.evSettle(t)
	if len(c.toasts) != evToastsKept || c.toasts[len(c.toasts)-1] != "AAPL: Story 40" || c.toasts[0] != "AAPL: Story 9" {
		t.Errorf("%d toasts kept, from %q to %q", len(c.toasts), c.toasts[0], c.toasts[len(c.toasts)-1])
	}
}

// News notification: a headline that is new since the chart's last answer is a toast, in the shown tab.
func TestNewsNotification(t *testing.T) {
	now := testStart
	m := &evMarket{}
	ts := evShell(t, evChart, m, func(_ *fakeData, cfg *Config) { cfg.Now = func() time.Time { return now } })
	ts.setEvents(t, `{"newsNotify":true}`)
	c := &ts.newsOf().ev
	if len(c.toasts) != 0 {
		t.Fatalf("the first answer's headlines were told: %q", c.toasts)
	}
	fresh := market.ChartEvent{Kind: market.HeadlineEvent, Time: evAt(time.Minute), Title: "Apple unveils a thing", Detail: "Reuters", URL: "https://example.com/new"}
	m.emu.Lock()
	m.events = func(symbol string) []market.ChartEvent { return append(evStock(symbol), fresh) }
	m.emu.Unlock()
	// A hidden tab asks nothing and tells nothing.
	ts.SetHidden(true)
	now = now.Add(6 * time.Minute)
	ts.w.Frame()
	asks := len(m.asked())
	ts.SetHidden(false)
	ts.evSettle(t)
	if len(m.asked()) != asks+1 {
		t.Fatalf("after five minutes the news was asked %d more times, want once", len(m.asked())-asks)
	}
	if !slices.Equal(c.toasts, []string{"AAPL: Apple unveils a thing"}) {
		t.Errorf("the toasts are %q", c.toasts)
	}
	// The same headline again is no news.
	now = now.Add(6 * time.Minute)
	ts.evSettle(t)
	if len(c.toasts) != 1 {
		t.Errorf("told again: %q", c.toasts)
	}
}

// Two charts of one symbol ask once, and a chart scrolled within what was asked asks nothing.
func TestEventsFetchedOncePerRange(t *testing.T) {
	m := &evMarket{}
	ts := evShell(t, evTwoCharts, m, nil)
	if a := m.asked(); len(a) != 1 {
		t.Fatalf("two charts of AAPL asked %d times", len(a))
	}
	for k := range ts.slots {
		if len(ts.evMarks(k)) == 0 {
			t.Errorf("chart %d has no events", k)
		}
	}
	r := ts.slots[0].rect
	ts.w.Drag(float32(r.Min.X+200), float32(r.Min.Y+200), float32(r.Min.X+260), float32(r.Min.Y+200), 4)
	ts.evSettle(t)
	if a := m.asked(); len(a) != 1 {
		t.Errorf("a small scroll asked again: %d", len(a))
	}
	// Far back, beyond what was asked: once more, for what wasn't asked before the view's span, and the marks
	// of both answers are there.
	marks := len(ts.evMarks(0))
	ts.slots[0].chart.ScrollTo(ts.slots[0].chart.Data().Bars[20].Time)
	ts.evSettle(t)
	a := m.asked()
	from, _, _ := ts.slots[0].chart.VisibleSpan()
	if len(a) != 2 || a[1].from > from || a[1].to != a[0].from {
		t.Errorf("after the scroll asked %+v for a view from %d", a, from)
	}
	if got := len(ts.evMarks(0)); got < marks {
		t.Errorf("after the scroll the chart has %d marks, had %d", got, marks)
	}
}

// A chart that goes through symbols keeps the events of the symbols on screen only.
func TestEventsOfSymbolsNoChartShowsGo(t *testing.T) {
	ts := evShell(t, evChart, &evMarket{}, nil)
	for _, sym := range []string{"US:MSFT", "US:NVDA", "BINANCE:BTCUSDT"} {
		ts.within(ts.slots[0], func() { ts.setSymbol(sym) })
		ts.evSettle(t)
	}
	c := &ts.newsOf().ev
	if len(c.fetches) != 1 || c.fetches["BINANCE:BTCUSDT"] == nil {
		t.Errorf("the shell keeps the events of %d symbols", len(c.fetches))
	}
}

// A closed shell's parts aren't made again by a late question.
func TestAClosedShellsPartsStayGone(t *testing.T) {
	ts := evShell(t, evChart, &evMarket{}, nil)
	ts.Close()
	ts.newsOf()
	if _, ok := newsStates.Load(ts.Shell); ok {
		t.Error("newsOf after Close keeps the shell's parts again")
	}
}

// An answer that comes after its chart changed symbol lands on no chart, and the charts keep their own.
func TestAnAnswerLandsOnItsOwnChart(t *testing.T) {
	m := &evMarket{hold: make(chan struct{})}
	m.detailsMarket = newDetailsMarket()
	m.events = evStock
	ts := openTestShellWith(t, `{"layout":"2v","panes":[{"symbol":"US:AAPL","tf":"1h"},{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]}`, &memPrefs{}, image.Pt(1280, 800), 1,
		func(_ *fakeData, cfg *Config) { cfg.Market = m })
	waitForAll(t, ts)
	ts.w.Frame()
	// AAPL's chart goes to another symbol while its events are under way.
	ts.within(ts.slots[0], func() { ts.setSymbol("US:MSFT") })
	ts.w.Frame()
	close(m.hold)
	m.emu.Lock()
	m.hold = nil
	m.emu.Unlock()
	ts.evSettle(t)
	for _, e := range ts.slots[0].chart.TimeEvents() {
		if strings.Contains(e.Title, "Apple") || e.Kind == "earnings" {
			t.Errorf("AAPL's %q landed on MSFT's chart", e.Title)
		}
	}
	if got := ts.evMarks(1); !slices.Equal(got, []string{"headline N"}) {
		t.Errorf("the other chart has %q", got)
	}
	// A closed shell's answers are dropped.
	ts.Close()
}

// In replay no event after the cut shows, future economic events included.
func TestNoEventAfterTheReplaysCut(t *testing.T) {
	m := &evMarket{}
	ts := evShell(t, evChart, m, func(f *fakeData, _ *Config) { f.tfBars = replayBars() })
	ts.setEvents(t, `{"onlyFuture":false}`)
	d := ts.slots[0].chart.Data()
	// The cut is 30 hours back: after the split, before the economic events and the news.
	i := len(d.Bars) - 31
	cut := ts.startAt(0, i)
	waitReplay(t, ts)
	ts.evSettle(t)
	for _, e := range ts.slots[0].chart.TimeEvents() {
		if e.Time > cut {
			t.Errorf("%s %q at %d is after the cut at %d", e.Kind, e.Title, e.Time, cut)
		}
	}
	if got := ts.evMarks(0); !slices.Equal(got, []string{"earnings E", "earnings E", "dividend D", "split S"}) {
		t.Errorf("under the cut the chart has %q", got)
	}
}

// The earnings alert's dialog asks for the last report and the symbol's figures.
func (m *evMarket) Calendar(context.Context, market.CalendarQuery) (market.CalendarPage, error) {
	return market.CalendarPage{Rows: []market.CalendarRow{}}, nil
}

func (m *evMarket) Metrics(context.Context, string) ([]market.Metric, error) { return nil, nil }
