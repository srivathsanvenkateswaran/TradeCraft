package providers

// Financial Modeling Prep, with the user's free key: US companies' statements, five years back, where neither
// the SEC's figures nor Finnhub's are there. 250 requests a day, so an answer is kept a day.
//
// The key goes in the URL, as FMP's documentation has it: every URL here passes Redact before anybody sees it,
// and ask never repeats one (keyask.go).

import (
	"context"
	"strings"
	"time"

	"tradecraft/internal/series"
)

const fmpURL = "https://financialmodelingprep.com/stable"

func init() {
	Register(&source{
		id: "fmp",
		declare: func(Plan) Declaration {
			return Declaration{
				Name:   "FMP",
				Serves: []Capability{{Class: USStock, Kind: Fundamentals, Fresh: series.Freshness{Kind: series.EndOfDay}}},
				Limits: []Limit{
					{Per: time.Second, N: 5, PerKey: true}, // (P)
					{Per: 24 * time.Hour, N: 250, PerKey: true, Budget: true},
					{Per: 30 * 24 * time.Hour, N: 500_000_000, PerKey: true, Budget: true, Bytes: true},
				},
				Terms:       Terms{PersonalOnly: true},
				Interactive: true,
				Rank:        40,
				Hosts:       []string{"financialmodelingprep.com"},
				SignUp:      "https://site.financialmodelingprep.com/developer/docs",
				Adds:        "US companies' statements, five years back, as a second source",
			}
		},
		fields: []KeyField{{Name: "apiKey", Label: "API key", Secret: true}},
		keySet: hasKey("fmp"),
		probe:  func(ctx context.Context) error { return fmp(ctx, nil, "/profile", "symbol", "AAPL") },
	})
}

func fmp(ctx context.Context, out any, path string, kv ...string) error {
	kv = append(kv, "apikey", keyOf("fmp", "apiKey"))
	return askNew(ctx, keyAsk{id: "fmp", name: "FMP", url: fmpURL + path + "?" + queryOf(kv...)}, out)
}

// fmpLines are the lines of each statement that TradeCraft shows, by FMP's names.
var fmpLines = []struct {
	name, path string
	lines      [][2]string
}{
	{"Income statement", "/income-statement", [][2]string{{"revenue", "Revenue"}, {"costOfRevenue", "Cost of revenue"}, {"grossProfit", "Gross profit"},
		{"operatingExpenses", "Operating expenses"}, {"operatingIncome", "Operating income"}, {"ebitda", "EBITDA"}, {"netIncome", "Net income"},
		{"eps", "Basic EPS"}, {"epsDiluted", "Diluted EPS"}}},
	{"Balance sheet", "/balance-sheet-statement", [][2]string{{"cashAndCashEquivalents", "Cash and equivalents"}, {"totalCurrentAssets", "Total current assets"},
		{"totalAssets", "Total assets"}, {"totalCurrentLiabilities", "Total current liabilities"}, {"totalDebt", "Total debt"},
		{"totalLiabilities", "Total liabilities"}, {"totalStockholdersEquity", "Total equity"}}},
	{"Cash flow", "/cash-flow-statement", [][2]string{{"operatingCashFlow", "Operating cash flow"}, {"capitalExpenditure", "Capital expenditure"},
		{"freeCashFlow", "Free cash flow"}, {"netDividendsPaid", "Dividends paid"}}},
}

// fmpStatements is ticker's three statements, period "annual" or "quarter".
func fmpStatements(ctx context.Context, ticker, period string) ([]Statement, error) {
	ticker = strings.ReplaceAll(strings.ToUpper(ticker), ".", "-")
	return cached("fmp:statements:"+ticker+":"+period, 24*time.Hour, func() ([]Statement, error) {
		var out []Statement
		for _, s := range fmpLines {
			var rows []map[string]any
			if err := fmp(ctx, &rows, s.path, "symbol", ticker, "period", period, "limit", "5"); err != nil {
				return nil, err
			}
			st := Statement{Name: s.name, Period: "FY"}
			unit := ""
			for _, r := range rows {
				p, _ := r["period"].(string)
				year, _ := r["fiscalYear"].(string)
				if p == "FY" {
					st.Columns = append(st.Columns, "FY"+year)
				} else {
					st.Period = "FQ"
					st.Columns = append(st.Columns, p+" "+year)
				}
				if c, ok := r["reportedCurrency"].(string); ok {
					unit = c
				}
			}
			for _, l := range s.lines {
				row := StatementRow{Metric: Metric{ID: l[0], Name: l[1], Category: s.name, Unit: unit}, Values: make([]*float64, len(rows))}
				any := false
				for i, r := range rows {
					if v, ok := r[l[0]].(float64); ok {
						row.Values[i], any = &v, true
					}
				}
				if any {
					st.Rows = append(st.Rows, row)
				}
			}
			out = append(out, st)
		}
		return out, nil
	})
}
