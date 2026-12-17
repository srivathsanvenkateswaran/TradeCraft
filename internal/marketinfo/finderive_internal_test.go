package marketinfo

import (
	"math"
	"slices"
	"testing"

	"tradecraft/internal/market"
)

func finNums(vs ...float64) []*float64 {
	out := make([]*float64, len(vs))
	for i, v := range vs {
		if !math.IsNaN(v) {
			out[i] = &v
		}
	}
	return out
}

func finRowOf(id, name string, vs ...float64) market.StatementRow {
	return market.StatementRow{Metric: market.Metric{ID: id, Name: name, Unit: "USD"}, Values: finNums(vs...)}
}

func finFind(t *testing.T, sts []market.Statement, statement, id string) []float64 {
	t.Helper()
	for _, st := range sts {
		if st.Name != statement {
			continue
		}
		for _, r := range st.Rows {
			if r.Metric.ID == id {
				out := make([]float64, len(r.Values))
				for i, v := range r.Values {
					out[i] = math.NaN()
					if v != nil {
						out[i] = *v
					}
				}
				return out
			}
		}
	}
	t.Fatalf("no %s in the %s", id, statement)
	return nil
}

func finCount(sts []market.Statement, id string) int {
	n := 0
	for _, st := range sts {
		for _, r := range st.Rows {
			if r.Metric.ID == id {
				n++
			}
		}
	}
	return n
}

// close2 is whether a and b are the same to the cent of a billion, as tradingview.com writes them ("171.49 B").
func close2(a, b []float64) bool {
	return slices.EqualFunc(a, b, func(x, y float64) bool {
		return math.IsNaN(x) && math.IsNaN(y) || math.Round(x/1e7) == math.Round(y/1e7)
	})
}

// AAPL's fiscal 2026 and 2025 as Nasdaq has them (in dollars, as fromNasdaq makes them), and what
// tradingview.com showed for them on 17 Dec 2026 (measurements 49.4): EBIT is operating income (158.06 B and
// 133.05 B, not Nasdaq's 159.24 B pretax), EBITDA 171.49 B and 144.75 B, free cash flow 136.06 B and 98.77 B.
func nasdaqAAPL() []market.Statement {
	cols := []string{"9/26/2026", "9/27/2025"}
	return []market.Statement{
		{Name: "Income statement", Period: "FY", Columns: cols, Rows: []market.StatementRow{
			finRowOf("total_revenue", "Total Revenue", 478_834e6, 416_161e6),
			finRowOf("operating_income", "Operating Income", 158_063e6, 133_050e6),
			finRowOf("earnings_before_interest_and_tax", "Earnings Before Interest and Tax", 159_237e6, 132_729e6),
			finRowOf("earnings_before_tax", "Earnings Before Tax", 159_237e6, 132_729e6),
			finRowOf("net_income", "Net Income", 132_175e6, 112_010e6),
		}},
		{Name: "Balance sheet", Period: "FY", Columns: cols, Rows: []market.StatementRow{
			finRowOf("cash_and_cash_equivalents", "Cash and Cash Equivalents", 36_305e6, 35_934e6),
			finRowOf("total_assets", "Total Assets", 404_548e6, 359_241e6),
		}},
		{Name: "Cash flow", Period: "FY", Columns: cols, Rows: []market.StatementRow{
			finRowOf("net_income", "Net Income", 132_175e6, 112_010e6),
			finRowOf("depreciation", "Depreciation", 13_423e6, 11_698e6),
			finRowOf("net_cash_flow_operating", "Net Cash Flow-Operating", 145_097e6, 111_482e6),
			finRowOf("capital_expenditures", "Capital Expenditures", -9_041e6, -12_715e6),
		}},
	}
}

func TestFinDeriveNasdaq(t *testing.T) {
	src := nasdaqAAPL()
	got := finDerive(src)
	if v := finFind(t, got, "Income statement", "earnings_before_interest_and_tax"); !close2(v, []float64{158.06e9, 133.05e9}) {
		t.Errorf("EBIT %v, want operating income", v)
	}
	if v := finFind(t, got, "Income statement", "ebitda"); !close2(v, []float64{171.49e9, 144.75e9}) {
		t.Errorf("EBITDA %v", v)
	}
	if v := finFind(t, got, "Cash flow", "free_cash_flow"); !close2(v, []float64{136.06e9, 98.77e9}) {
		t.Errorf("free cash flow %v", v)
	}
	// Nasdaq's EBIT row is mended, not joined by another; no debt is guessed.
	if finCount(got, "ebit") != 0 || finCount(got, "total_debt") != 0 || finCount(got, "net_debt") != 0 {
		t.Errorf("rows %+v", got)
	}
	// The source's statements (a cache's) are as they were.
	if v := finFind(t, src, "Income statement", "earnings_before_interest_and_tax"); v[0] != 159_237e6 || finCount(src, "ebitda") != 0 {
		t.Errorf("the source's statements changed: %v", v)
	}
}

// A source that has EBITDA and free cash flow keeps its own; one without an EBIT row gets operating income
// as EBIT; a capital expenditure filed as a payment (positive) is still money out; a row whose inputs aren't
// there isn't made.
func TestFinDeriveOtherSources(t *testing.T) {
	fmp := []market.Statement{
		{Name: "Income statement", Columns: []string{"FY2025"}, Rows: []market.StatementRow{
			finRowOf("operatingIncome", "Operating income", 100), finRowOf("ebitda", "EBITDA", 130)}},
		{Name: "Cash flow", Columns: []string{"FY2025"}, Rows: []market.StatementRow{
			finRowOf("operatingCashFlow", "Operating cash flow", 90), finRowOf("capitalExpenditure", "Capital expenditure", -20),
			finRowOf("freeCashFlow", "Free cash flow", 71)}},
	}
	got := finDerive(fmp)
	if v := finFind(t, got, "Income statement", "ebitda"); v[0] != 130 || finCount(got, "ebitda") != 1 {
		t.Errorf("EBITDA %v", v)
	}
	if v := finFind(t, got, "Cash flow", "freeCashFlow"); v[0] != 71 || finCount(got, "free_cash_flow") != 0 {
		t.Errorf("free cash flow %v", v)
	}
	if v := finFind(t, got, "Income statement", "ebit"); v[0] != 100 {
		t.Errorf("EBIT %v", v)
	}

	finnhub := []market.Statement{
		{Name: "Income statement", Columns: []string{"FY2025", "FY2024"}, Rows: []market.StatementRow{
			finRowOf("us-gaap_OperatingIncomeLoss", "Operating income", 100, 80)}},
		{Name: "Cash flow", Columns: []string{"FY2025", "FY2024"}, Rows: []market.StatementRow{
			finRowOf("us-gaap_NetCashProvidedByUsedInOperatingActivities", "Cash from operations", 90, math.NaN()),
			finRowOf("us-gaap_PaymentsToAcquirePropertyPlantAndEquipment", "Payments for property", 20, 15)}},
	}
	got = finDerive(finnhub)
	if v := finFind(t, got, "Cash flow", "free_cash_flow"); v[0] != 70 || !math.IsNaN(v[1]) {
		t.Errorf("free cash flow %v: a year without cash from operations has none", v)
	}
	if finCount(got, "ebitda") != 0 {
		t.Error("EBITDA without depreciation")
	}
	// Depreciation over other periods than operating income's isn't added to it.
	other := nasdaqAAPL()
	other[2].Columns = []string{"9/27/2025", "9/28/2024"}
	if got := finDerive(other); finCount(got, "ebitda") != 0 {
		t.Error("EBITDA from another year's depreciation")
	}
}

func TestFinInARow(t *testing.T) {
	for cols, want := range map[[5]string]bool{
		{"9/26/2026", "6/27/2026", "3/28/2026", "12/27/2025"}: true,
		{"9/26/2026", "3/28/2026", "12/27/2025", "9/27/2025"}: false, // a quarter missing
		{"Q4 FY2026", "Q3 FY2026", "Q2 FY2026", "Q1 FY2026"}:  true,
		{"Q1 2026", "Q4 2025", "Q3 2025", "Q2 2025"}:          true,
		{"Q1 2026", "Q3 2025", "Q2 2025", "Q1 2025"}:          false, // Finnhub's quarters without a fourth
		{"FY2026", "FY2025", "FY2024", "FY2023"}:              false,
		{"9/26/2026", "6/27/2026", "3/28/2026"}:               false,
	} {
		var c []string
		for _, s := range cols {
			if s != "" {
				c = append(c, s)
			}
		}
		if got := finInARow(c); got != want {
			t.Errorf("%q: %v", c, got)
		}
	}
}

// The trailing twelve months are the newest four quarters' sum, first among the columns, for the income
// statement and the cash flow, and not for the balance sheet; a row without all four has none, and quarters
// that aren't four in a row give no column.
func TestFinTTM(t *testing.T) {
	q := []market.Statement{
		{Name: "Income statement", Columns: []string{"9/26/2026", "6/27/2026", "3/28/2026", "12/27/2025", "9/27/2025"}, Rows: []market.StatementRow{
			finRowOf("total_revenue", "Total Revenue", 114_477e6, 109_417e6, 111_184e6, 143_756e6, 102_466e6),
			finRowOf("other", "Other", 1, math.NaN(), 1, 1, 1)}},
		{Name: "Balance sheet", Columns: []string{"9/26/2026", "6/27/2026", "3/28/2026", "12/27/2025"}, Rows: []market.StatementRow{
			finRowOf("total_assets", "Total Assets", 1, 2, 3, 4)}},
	}
	years := []market.Statement{
		{Name: "Income statement", Columns: []string{"9/26/2026", "9/27/2025"}, Rows: []market.StatementRow{
			finRowOf("total_revenue", "Total Revenue", 478_834e6, 416_161e6), finRowOf("other", "Other", 4, 4)}},
		{Name: "Balance sheet", Columns: []string{"9/26/2026", "9/27/2025"}, Rows: []market.StatementRow{finRowOf("total_assets", "Total Assets", 1, 2)}},
	}
	got := finTTM(finClone(years), q)
	if !slices.Equal(got[0].Columns, []string{"TTM", "9/26/2026", "9/27/2025"}) || len(got[1].Columns) != 2 {
		t.Fatalf("columns %q and %q", got[0].Columns, got[1].Columns)
	}
	// tradingview.com: Total revenue TTM 478.83 B.
	if v := finFind(t, got, "Income statement", "total_revenue"); !close2(v, []float64{478.83e9, 478.83e9, 416.16e9}) {
		t.Errorf("revenue %v", v)
	}
	if v := finFind(t, got, "Income statement", "other"); !math.IsNaN(v[0]) {
		t.Errorf("a row without four quarters has %v", v[0])
	}
	q[0].Columns[1] = "3/28/2026"
	if got := finTTM(finClone(years), q); len(got[0].Columns) != 2 {
		t.Errorf("quarters not in a row: %q", got[0].Columns)
	}
}

func TestFinMarkKeys(t *testing.T) {
	got := finMarkKeys(finDerive(nasdaqAAPL()))
	var keys []string
	for _, st := range got {
		for _, r := range st.Rows {
			if r.Key {
				keys = append(keys, st.Name+": "+r.Metric.ID)
			}
		}
	}
	want := []string{"Income statement: total_revenue", "Income statement: operating_income", "Income statement: earnings_before_interest_and_tax",
		"Income statement: earnings_before_tax", "Income statement: net_income", "Income statement: ebitda", "Balance sheet: total_assets",
		"Cash flow: net_cash_flow_operating", "Cash flow: free_cash_flow"}
	if !slices.Equal(keys, want) {
		t.Errorf("keys %q", keys)
	}
}

// A coin's market cap, fully diluted value and volume, and a stock's market cap, come as bare numbers and are
// written as amounts (measurements 49.7, item 11); a rank, a price, a percent and a range are left alone.
func TestStatAmounts(t *testing.T) {
	in := []market.Stat{
		{Name: "Market cap", Value: "915458629452", Num: 915458629452, Unit: "USD"},
		{Name: "Market cap rank", Value: "#1", Num: 1},
		{Name: "Fully diluted value", Value: "915458629452", Num: 915458629452, Unit: "USD"},
		{Name: "24h volume", Value: "31234567890.5", Num: 31234567890.5, Unit: "USD"},
		{Name: "Circulating supply", Value: "19968746", Num: 19968746},
		{Name: "Market cap", Value: "4,745,048,066,640", Num: 4745048066640, Unit: "USD"},
		{Name: "Average volume", Value: "999,996", Num: 999996},
		{Name: "All-time high", Value: "126080.47 (2025-10-06)", Num: 126080.47, Unit: "USD"},
		{Name: "Max supply", Value: "No cap"},
		{Name: "Big", Value: "999999999", Num: 999999999},
	}
	got := statAmounts(in)
	want := []string{"915.46 B", "#1", "915.46 B", "31.23 B", "19.97 M", "4.75 T", "999,996", "126080.47 (2025-10-06)", "No cap", "1.00 B"}
	for i, s := range got {
		if s.Value != want[i] {
			t.Errorf("%s: %q, want %q", s.Name, s.Value, want[i])
		}
	}
	if in[0].Value != "915458629452" {
		t.Error("the source's stats changed")
	}
}
