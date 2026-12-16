package financials

import (
	"context"
	"image"
	"slices"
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
	ft.has(t, "Apple Inc.", "Fundamentals and stats", "Total revenue", "FY2025", "FY2024", "416.00B", "391.00B", "Research and development", "34.50B", "—", "Data from SEC EDGAR")
	for _, name := range []string{"Income statement", "Balance sheet", "Cash flow", "Statistics", "Annual", "Quarterly"} {
		if _, ok := ft.FindButton(name); !ok {
			t.Errorf("no %q", name)
		}
	}
	ft.click(t, "Balance sheet")
	ft.has(t, "Total assets", "364.00B")
	ft.click(t, "Quarterly")
	ft.has(t, "Q3 FY2026", "91.00B")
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
