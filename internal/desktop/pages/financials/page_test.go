package financials

import (
	"context"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// finSource answers Details and Financials from its tables, and remembers the periods asked.
type finSource struct {
	market.Source
	mu      sync.Mutex
	details map[string]market.Details
	fin     func(symbol, period string) (market.Financials, error)
	periods []string
	hold    chan struct{}
}

func (m *finSource) Details(ctx context.Context, symbol string) (market.Details, error) {
	if m.hold != nil {
		select {
		case <-m.hold:
		case <-ctx.Done():
			return market.Details{}, ctx.Err()
		}
	}
	return m.details[symbol], nil
}

func (m *finSource) Financials(_ context.Context, symbol, period string) (market.Financials, error) {
	m.mu.Lock()
	m.periods = append(m.periods, symbol+" "+period)
	m.mu.Unlock()
	return m.fin(symbol, period)
}

func num(v float64) *float64 { return &v }

// apple is a company's statements for a period.
func apple(_ string, period string) (market.Financials, error) {
	cols := []string{"FY2025", "FY2024"}
	scale := 1.0
	if period == "FQ" {
		cols, scale = []string{"Q3 FY2026", "Q2 FY2026"}, 0.25
	}
	row := func(id, name string, a, b float64) market.StatementRow {
		return market.StatementRow{Metric: market.Metric{ID: id, Name: name, Unit: "USD"}, Values: []*float64{num(a * scale), num(b * scale)}}
	}
	return market.Financials{Symbol: "US:AAPL", Statements: []market.Statement{
		{Name: "Income statement", Period: period, Columns: cols, Rows: []market.StatementRow{row("total_revenue", "Total revenue", 416e9, 391e9),
			{Metric: market.Metric{ID: "rnd", Name: "Research and development"}, Values: []*float64{num(34.5e9 * scale), nil}}}},
		{Name: "Balance sheet", Period: period, Columns: cols, Rows: []market.StatementRow{row("total_assets", "Total assets", 364e9, 352e9)}},
		{Name: "Cash flow", Period: period, Columns: cols, Rows: []market.StatementRow{row("free_cash_flow", "Free cash flow", 108e9, 99e9)}},
	}, Stats: []market.Stat{{Name: "Market cap", Value: "2.94T"}, {Name: "P/E", Value: "29.41"}},
		Fresh: series.Freshness{Source: "sec"}, Attribution: "Data from SEC EDGAR"}, nil
}

type finTest struct {
	*kittest.Window
	p    *page
	m    *finSource
	went []string
}

func openFin(t *testing.T, addr string, m *finSource) *finTest {
	t.Helper()
	th := kit.NewTheme(theme.Dark, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
	host := &kit.Host{}
	th.Host = host
	ft := &finTest{m: m}
	if m.details == nil {
		m.details = map[string]market.Details{"US:AAPL": {Symbol: "US:AAPL", Name: "Apple Inc.", Exchange: "NASDAQ", Type: "stock"},
			"BINANCE:BTCUSDT": {Symbol: "BINANCE:BTCUSDT", Name: "Bitcoin / TetherUS", Exchange: "Binance", Type: "crypto"}}
	}
	if m.fin == nil {
		m.fin = apple
	}
	env := pages.Env{Theme: th, Market: m, Now: time.Now, Wake: func() {}, Go: func(a string) { ft.went = append(ft.went, a) }}
	pg := pages.Open(env, addr)
	p, ok := pg.(*page)
	if !ok {
		t.Fatalf("%q opens %T", addr, pg)
	}
	ft.p = p
	t.Cleanup(p.Close)
	ft.Window = kittest.New(t, image.Pt(1100, 700), 1, func(gtx layout.Context) {
		p.Layout(gtx)
		host.Layout(gtx, th)
	})
	ft.settle()
	return ft
}

func (ft *finTest) settle() {
	ft.Frame()
	for i := 0; i < 2000 && ft.p.busy(); i++ {
		time.Sleep(time.Millisecond)
		ft.Frame()
	}
	ft.Frame()
}

func (ft *finTest) click(t *testing.T, name string) {
	t.Helper()
	r, ok := ft.FindButton(name)
	if !ok {
		t.Fatalf("no %q on the page", name)
	}
	ft.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	ft.settle()
}

func (ft *finTest) has(t *testing.T, texts ...string) {
	t.Helper()
	var all []string
	for _, x := range ft.Texts() {
		all = append(all, x.Text)
	}
	for _, text := range texts {
		if !slices.Contains(all, text) {
			t.Errorf("the page doesn't say %q: %q", text, all)
		}
	}
}

// US-AAPL opens AAPL's page, whose address becomes the real exchange's once the symbol's details say it:
// the page's own address changes, and it goes nowhere, so Back has no extra step.
func TestUSAAPLRedirects(t *testing.T) {
	m := &finSource{hold: make(chan struct{})}
	ft := openFinHeld(t, "/symbols/US-AAPL/financials-overview/", m)
	if got := ft.p.Addr(); got != "/symbols/US-AAPL/financials-overview/" {
		t.Fatalf("before the exchange is known the address is %q", got)
	}
	close(m.hold)
	ft.settle()
	if got := ft.p.Addr(); got != "/symbols/NASDAQ-AAPL/financials-overview/" {
		t.Errorf("the address is %q, want the real exchange's", got)
	}
	if len(ft.went) != 0 {
		t.Errorf("the page went to %q", ft.went)
	}
	if ft.p.Title() != "AAPL financials" {
		t.Errorf("the title is %q", ft.p.Title())
	}
	// An exchange nobody knows: the address stays.
	m2 := &finSource{details: map[string]market.Details{"US:XYZ": {Symbol: "US:XYZ"}}}
	if ft := openFin(t, "/symbols/US-XYZ/financials-overview/", m2); ft.p.Addr() != "/symbols/US-XYZ/financials-overview/" {
		t.Errorf("without an exchange the address is %q", ft.p.Addr())
	}
}

// openFinHeld is openFin for a source whose details wait: it doesn't settle.
func openFinHeld(t *testing.T, addr string, m *finSource) *finTest {
	t.Helper()
	th := kit.NewTheme(theme.Dark, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
	th.Host = &kit.Host{}
	out := &finTest{m: m}
	m.details = map[string]market.Details{"US:AAPL": {Symbol: "US:AAPL", Name: "Apple Inc.", Exchange: "NASDAQ", Type: "stock"}}
	m.fin = apple
	out.p = pages.Open(pages.Env{Theme: th, Market: m, Now: time.Now, Wake: func() {}, Go: func(a string) { out.went = append(out.went, a) }}, addr).(*page)
	t.Cleanup(out.p.Close)
	out.Window = kittest.New(t, image.Pt(1100, 700), 1, func(gtx layout.Context) { out.p.Layout(gtx) })
	out.Frame()
	return out
}

// The page has the company's income statement, balance sheet, cash flow and statistics, yearly and quarterly,
// with a dash for a figure that isn't reported, and says where the figures are from; a coin's has its
// figures with CoinGecko's attribution; a symbol without any says why.
func TestTheFinancialsPage(t *testing.T) {
	m := &finSource{}
	ft := openFin(t, "/symbols/NASDAQ-AAPL/financials-overview/", m)
	ft.has(t, "Apple Inc.", "Fundamentals and stats", "Total revenue", "2025", "2024", "416.00\u202fB", "391.00\u202fB", "Research and development", "34.50\u202fB", "—", "Data from SEC EDGAR")
	for _, name := range []string{"Income statement", "Balance sheet", "Cash flow", "Statistics", "Annual", "Quarterly"} {
		if _, ok := ft.FindButton(name); !ok {
			t.Errorf("no %q", name)
		}
	}
	ft.click(t, "Balance sheet")
	ft.has(t, "Total assets", "364.00\u202fB")
	ft.click(t, "Quarterly")
	ft.has(t, "Q3 '26", "91.00\u202fB")
	ft.click(t, "Statistics")
	ft.has(t, "Market cap", "2.94T", "P/E", "29.41")
	if !slices.Equal(m.periods, []string{"US:AAPL FY", "US:AAPL FQ"}) {
		t.Errorf("the periods asked are %q", m.periods)
	}
	// A coin: its figures, no statements, CoinGecko named.
	coin := &finSource{fin: func(symbol, _ string) (market.Financials, error) {
		return market.Financials{Symbol: symbol, Stats: []market.Stat{{Name: "Market cap", Value: "1.93T"}, {Name: "Circulating supply", Value: "19.8M"}},
			Attribution: "Data from CoinGecko"}, nil
	}}
	ft = openFin(t, "/symbols/BINANCE-BTCUSDT/financials-overview/", coin)
	ft.has(t, "Bitcoin / TetherUS", "Circulating supply", "19.8M", "Data from CoinGecko")
	if _, ok := ft.FindButton("Income statement"); ok {
		t.Error("a coin has statement tabs")
	}
	// Nothing at all: what is missing, and why.
	none := &finSource{fin: func(symbol, _ string) (market.Financials, error) {
		return market.Financials{Symbol: symbol, Missing: &market.Missing{What: "Statements for RELIANCE", Why: "No free source has fundamentals for Indian stocks yet."}}, nil
	}}
	ft = openFin(t, "/symbols/NSE-RELIANCE/financials-overview/", none)
	ft.has(t, "Statements for RELIANCE", "No free source has fundamentals for Indian stocks yet.")
}

// at is where the page says s, and whether it does.
func (ft *finTest) at(s string) (image.Rectangle, bool) {
	for _, x := range ft.Texts() {
		if x.Text == s {
			return x.Bounds, true
		}
	}
	return image.Rectangle{}, false
}

// The statement is tradingview.com's table (measurements 49.4): the oldest period at the left and the trailing
// twelve months last, each period's title right-aligned over its figures, which have two decimals; a main
// line is 56 high with each period's change from the one before under its figure (none under TTM, none for
// the oldest), the other lines 40 without; quarters change from the same quarter a year before.
func TestTheStatementIsTradingViewsTable(t *testing.T) {
	years := func(_ string, period string) (market.Financials, error) {
		cols := []string{"TTM", "9/26/2026", "9/27/2025", "9/28/2024"}
		rows := []market.StatementRow{
			{Metric: market.Metric{ID: "total_revenue", Name: "Total Revenue", Unit: "USD"}, Key: true,
				Values: []*float64{num(478_834e6), num(478_834e6), num(416_161e6), num(391_035e6)}},
			{Metric: market.Metric{ID: "cost_of_revenue", Name: "Cost of Revenue", Unit: "USD"},
				Values: []*float64{num(245_232e6), num(245_232e6), num(220_960e6), num(210_352e6)}},
			{Metric: market.Metric{ID: "ebitda", Name: "EBITDA", Unit: "USD"}, Key: true,
				Values: []*float64{num(171_486e6), num(171_486e6), nil, num(134_661e6)}},
		}
		if period == "FQ" {
			cols = []string{"TTM", "9/26/2026", "6/27/2026", "3/28/2026", "12/27/2025", "9/27/2025"}
			rows = []market.StatementRow{{Metric: market.Metric{ID: "total_revenue", Name: "Total Revenue", Unit: "USD"}, Key: true,
				Values: []*float64{num(478_834e6), num(114_477e6), num(109_417e6), num(111_184e6), num(143_756e6), num(102_466e6)}}}
		}
		return market.Financials{Symbol: "US:AAPL", Statements: []market.Statement{{Name: "Income statement", Period: period, Columns: cols, Rows: rows}}}, nil
	}
	ft := openFin(t, "/symbols/NASDAQ-AAPL/financials-overview/", &finSource{fin: years})
	ft.has(t, "Metrics", "Currency: USD", "2024", "Sep 2024", "2026", "Sep 2026", "TTM", "478.83\u202fB", "416.16\u202fB",
		"245.23\u202fB", "171.49\u202fB", "+6.43%", "+15.06%")
	y24, _ := ft.at("2024")
	y26, _ := ft.at("2026")
	ttm, _ := ft.at("TTM")
	if !(y24.Max.X < y26.Max.X && y26.Max.X < ttm.Max.X) || y26.Max.X-y24.Max.X != 2*96 || ttm.Max.X-y26.Max.X != 96 {
		t.Errorf("the columns end at %d, %d and %d: the oldest first, 96 apart", y24.Max.X, y26.Max.X, ttm.Max.X)
	}
	// Figures right-aligned under their titles; the change under the figure.
	rev, _ := ft.at("416.16\u202fB")
	ch, _ := ft.at("+6.43%")
	if y25, _ := ft.at("2025"); rev.Max.X != y25.Max.X || ch.Max.X != y25.Max.X || ch.Min.Y <= rev.Min.Y {
		t.Errorf("2025's figure at %v and its change at %v under the title at %v", rev, ch, y25)
	}
	// Rows: Total Revenue 56, Cost of Revenue 40, then EBITDA.
	r1, _ := ft.at("Total Revenue")
	r2, _ := ft.at("Cost of Revenue")
	r3, _ := ft.at("EBITDA")
	if r2.Min.Y-r1.Min.Y != 56 || r3.Min.Y-r2.Min.Y != 40 {
		t.Errorf("rows at %d, %d, %d", r1.Min.Y, r2.Min.Y, r3.Min.Y)
	}
	// No change under TTM, under the oldest year, under a line that isn't a main one, or beside a dash.
	var changes []string
	for _, x := range ft.Texts() {
		if strings.HasSuffix(x.Text, "%") {
			changes = append(changes, x.Text)
		}
	}
	// Revenue 2025 and 2026; EBITDA none (2025 is missing, so neither 2025 nor 2026 has one).
	if !slices.Equal(changes, []string{"+6.43%", "+15.06%"}) {
		t.Errorf("changes %q", changes)
	}
	// Quarters: the month alone, and the change from the same quarter a year before (Sep 2026 on Sep 2025).
	ft.click(t, "Quarterly")
	ft.has(t, "Sep 2026", "Dec 2025", "114.48\u202fB", "+11.72%")
	changes = changes[:0]
	for _, x := range ft.Texts() {
		if strings.HasSuffix(x.Text, "%") {
			changes = append(changes, x.Text)
		}
	}
	if !slices.Equal(changes, []string{"+11.72%"}) {
		t.Errorf("quarterly changes %q", changes)
	}
}

func TestColumnTitles(t *testing.T) {
	for _, c := range []struct{ col, period, main, sub string }{
		{"9/26/2026", "FY", "2026", "Sep 2026"},
		{"6/27/2026", "FQ", "Jun 2026", ""},
		{"FY2025", "FY", "2025", ""},
		{"Q4 FY2026", "FQ", "Q4 '26", ""},
		{"Q1 2026", "FQ", "Q1 '26", ""},
		{"TTM", "FY", "TTM", ""},
	} {
		if m, s := columnTitle(c.col, c.period); m != c.main || s != c.sub {
			t.Errorf("%q: %q over %q", c.col, m, s)
		}
	}
}

// A change is from the same period a year before, found by the period and not by the column's place: with a
// quarter missing, Q3 2026 isn't set against Q2 2025.
func TestYearBefore(t *testing.T) {
	for _, c := range []struct {
		cols []string
		want []int
	}{
		{[]string{"TTM", "9/26/2026", "9/27/2025", "9/28/2024"}, []int{-1, 2, 3, -1}},
		{[]string{"TTM", "9/26/2026", "6/27/2026", "3/28/2026", "12/27/2025", "9/27/2025"}, []int{-1, 5, -1, -1, -1, -1}},
		// Q2 2026 missing: Q3 2026 has no quarter a year before in view, Q4 2026 has Q4 2025.
		{[]string{"Q4 FY2026", "Q3 FY2026", "Q1 FY2026", "Q4 FY2025", "Q3 FY2025", "Q2 FY2025"}, []int{3, 4, -1, -1, -1, -1}},
		{[]string{"Q3 2026", "Q1 2026", "Q4 2025", "Q2 2025"}, []int{-1, -1, -1, -1}},
		{[]string{"FY2025", "FY2024", "FY2022"}, []int{1, -1, -1}},
		// 6/27/2026 with 6/28/2025 missing: nothing from the quarter before it.
		{[]string{"6/27/2026", "3/29/2025"}, []int{-1, -1}},
	} {
		if got := yearBefore(c.cols); !slices.Equal(got, c.want) {
			t.Errorf("%q: %v, want %v", c.cols, got, c.want)
		}
	}
}

// The head's currency is a row's currency in capitals, never a per-share or a count unit.
func TestStatementUnit(t *testing.T) {
	st := func(units ...string) market.Statement {
		var s market.Statement
		for _, u := range units {
			s.Rows = append(s.Rows, market.StatementRow{Metric: market.Metric{Unit: u}})
		}
		return s
	}
	for want, s := range map[string]market.Statement{"USD": st("usd/shares", "shares", "usd"), "EUR": st("EUR"), "": st("usd/shares", "shares", "pure")} {
		if got := statementUnit(s); got != want {
			t.Errorf("%+v: %q, want %q", s, got, want)
		}
	}
}

// A source's note on its figures is at the page's foot, before where they are from.
func TestTheNoteIsAtTheFoot(t *testing.T) {
	withNote := func(symbol, period string) (market.Financials, error) {
		f, err := apple(symbol, period)
		f.Note, f.Attribution = "Quarters as filed: a 10-Q's cash flow is the fiscal year so far, and a 10-K's figures are the full year.", "Data from Finnhub"
		return f, err
	}
	ft := openFin(t, "/symbols/NASDAQ-AAPL/financials-overview/", &finSource{fin: withNote})
	ft.has(t, "Quarters as filed: a 10-Q's cash flow is the fiscal year so far, and a 10-K's figures are the full year. · Data from Finnhub")
}
