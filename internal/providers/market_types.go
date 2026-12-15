package providers

import "tradecraft/internal/market"

// The panels' types of internal/market, under the names the providers' functions have used since PR 2.
type (
	Stat         = market.Stat
	NewsItem     = market.NewsItem
	CalendarRow  = market.CalendarRow
	Metric       = market.Metric
	StatementRow = market.StatementRow
	Statement    = market.Statement
)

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
