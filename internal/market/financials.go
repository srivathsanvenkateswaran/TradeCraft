package market

import "tradecraft/internal/series"

// Metric is a line of a statement, or a figure drawn on the chart: "total_revenue", "Total revenue",
// "Income statement", "USD".
type Metric struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	Category string `json:"category,omitempty"`
	Unit     string `json:"unit,omitempty"`
}

// MetricPoint is a metric's value from Time, the date it was reported (UTC seconds), with the period it is for
// as the company names it: "Q3 FY2025".
type MetricPoint struct {
	Time  int64   `json:"time"`
	Value float64 `json:"value"`
	Label string  `json:"label,omitempty"`
	// Derived is a figure worked out, not filed: a fourth quarter that is its year less three quarters.
	Derived bool `json:"derived,omitempty"`
}

// MetricSeries is a metric's values over time for a period ("FQ", "FY", "TTM"), the oldest first. It steps at
// report dates.
type MetricSeries struct {
	Metric Metric           `json:"metric"`
	Period string           `json:"period"`
	Points []MetricPoint    `json:"points"`
	Fresh  series.Freshness `json:"fresh,omitzero"`
	// Missing says why there are no points: the only source of report dates is SEC EDGAR, which needs a contact.
	Missing *Missing `json:"missing,omitempty"`
}

// Statement is an income statement, a balance sheet or a cash flow, a column per period, the newest first.
// The first column is "TTM", the trailing twelve months, where the source has the four quarters for it.
type Statement struct {
	Name    string         `json:"name"`
	Period  string         `json:"period"`
	Columns []string       `json:"columns"`
	Rows    []StatementRow `json:"rows"`
}

// TTM is the title of a statement's column of the trailing twelve months.
const TTM = "TTM"

// StatementRow is a metric's value in each of the statement's columns, nil where it isn't reported. Key is
// one of the statement's main lines, which tradingview.com shows with each period's change under its figure
// (revenue, gross profit, operating and pretax income, net income, EPS, EBITDA, EBIT; total assets,
// liabilities and equity; the three cash flows and free cash flow).
type StatementRow struct {
	Metric Metric     `json:"metric"`
	Values []*float64 `json:"values"`
	Key    bool       `json:"key,omitempty"`
}

// Financials is a company's statements for a period ("FQ" or "FY") and its key stats, or a coin's stats.
type Financials struct {
	Symbol      string           `json:"symbol"`
	Statements  []Statement      `json:"statements"`
	Stats       []Stat           `json:"stats,omitempty"`
	Fresh       series.Freshness `json:"fresh,omitzero"`
	Missing     *Missing         `json:"missing,omitempty"`
	Attribution string           `json:"attribution,omitempty"`
	// Note says how the figures are to be read where that isn't as usual: a source's quarters as filed.
	Note string `json:"note,omitempty"`
}
