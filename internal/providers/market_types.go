package providers

import "time"

// What the new sources' panels data is returned as, with the fields stage 4's PR 5 gives internal/market, which
// takes these over.

// Stat is one figure: Value as it is shown, Num as it is counted.
type Stat struct {
	Name, Value string
	Num         float64
	Unit        string
}

// NewsItem is a headline with its link.
type NewsItem struct {
	ID, Title, Summary, Source, URL string
	Time                            time.Time
	Symbols                         []string
}

// CalendarRow is one event of a calendar: earnings, or an IPO.
type CalendarRow struct {
	Time                                                   time.Time
	Country, Title, Symbol                                 string
	Impact                                                 int
	Actual, Forecast, Previous                             string
	EPSEstimate, EPSActual, RevenueEstimate, RevenueActual *float64
	Amount                                                 *float64
	ExDate, PayDate                                        time.Time
	Price, Shares                                          string
}

// Metric is a line of a statement.
type Metric struct{ ID, Name, Category, Unit string }

// StatementRow is a metric's value in each of the statement's columns, nil where it isn't reported.
type StatementRow struct {
	Metric Metric
	Values []*float64
}

// Statement is an income statement, a balance sheet or a cash flow, a column per period, the newest first.
type Statement struct {
	Name, Period string
	Columns      []string
	Rows         []StatementRow
}

// Dividend is a cash dividend on its ex-date, adjusted for the splits after it.
type Dividend struct {
	Time   int64
	Amount float64
}

// Split is a split on its ex-date: Ratio new shares for an old one.
type Split struct {
	Time  int64
	Ratio float64
}

// CoinRow is a coin's market figures.
type CoinRow struct {
	ID, Symbol, Name                            string
	Price, MarketCap, Volume, ChangePct, Supply float64
	Rank                                        int
}
