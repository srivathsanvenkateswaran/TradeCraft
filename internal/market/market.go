// Package market is every panel's data as one set of types, with Source, the interface that serves them: a
// symbol's details and key stats, news, the calendars, the screener and the heatmap, fundamentals and their
// series, chart events, dividends and splits. The server implements Source in process (internal/marketinfo),
// the page's client over HTTP (internal/webclient), and the shell reads it either way.
//
// It imports only internal/series of this module, so that the page's wasm build may link it.
package market

import (
	"context"
	"time"

	"tradecraft/internal/series"
)

// Missing says what an answer lacks and why, in our words. Every answer that is empty or partial has one: no
// panel shows an empty list without a reason (the data design's "Missing data").
type Missing struct {
	What string `json:"what"` // "News for NSE stocks"
	Why  string `json:"why"`  // "No free source has news for Indian stocks yet."
	// Provider is a provider id whose key would fill it, "" when no key would.
	Provider string `json:"provider,omitempty"`
	// Until is when a resting source comes back, zero when none rests.
	Until time.Time `json:"until,omitzero"`
}

// Stat is one figure: Value as it is shown, Num as it is counted.
type Stat struct {
	Name  string  `json:"name"`
	Value string  `json:"value,omitempty"`
	Num   float64 `json:"num"`
	Unit  string  `json:"unit,omitempty"`
}

// MarketStatus is what a symbol's market is doing, with the names of internal/sessions' states.
type MarketStatus string

const (
	Open       MarketStatus = "Open"
	PreMarket  MarketStatus = "PreMarket"
	PostMarket MarketStatus = "PostMarket"
	Closed     MarketStatus = "Closed"
	Holiday    MarketStatus = "Holiday"
	// StatusUnknown is a day the exchange's tables don't cover, or a symbol without trading hours.
	StatusUnknown MarketStatus = "Unknown"
)

// Details is a symbol's name, listing, price and key stats: the watchlist's details and the symbol's page.
type Details struct {
	Symbol      string       `json:"symbol"`
	Name        string       `json:"name,omitempty"`
	Exchange    string       `json:"exchange,omitempty"` // NASDAQ, NYSE, NSE: where it lists, for a US id that doesn't say
	Type        string       `json:"type,omitempty"`     // "stock", "fund", "crypto", "forex", "futures", "index"
	Currency    string       `json:"currency,omitempty"`
	Sector      string       `json:"sector,omitempty"`
	Industry    string       `json:"industry,omitempty"`
	Price       float64      `json:"price,omitempty"`
	Change      float64      `json:"change,omitempty"`
	ChangePct   float64      `json:"changePct,omitempty"`
	Volume      float64      `json:"volume,omitempty"`
	AvgVolume30 float64      `json:"avgVolume30,omitempty"`
	Status      MarketStatus `json:"status,omitempty"`
	NextChange  time.Time    `json:"nextChange,omitzero"` // when Status next changes, zero when it isn't known
	// Stats are market cap, P/E, EPS, dividend yield, the 52-week range and the rest, as the source has them.
	Stats       []Stat           `json:"stats,omitempty"`
	Fresh       series.Freshness `json:"fresh,omitzero"`
	Missing     *Missing         `json:"missing,omitempty"`
	Attribution string           `json:"attribution,omitempty"` // "Data from CoinGecko"
}

// NewsQuery asks for headlines: a symbol's, or a category's ("general", "forex", "crypto") when Symbol is "".
type NewsQuery struct {
	Symbol   string    `json:"symbol,omitempty"`
	Category string    `json:"category,omitempty"`
	Before   time.Time `json:"before,omitzero"` // the next page: items older than this
	Limit    int       `json:"limit,omitempty"`
}

// NewsItem is a headline with its link. TradeCraft shows headline, source, time and summary only; the story is
// the publisher's page.
type NewsItem struct {
	ID      string    `json:"id,omitempty"`
	Title   string    `json:"title"`
	Summary string    `json:"summary,omitempty"`
	Source  string    `json:"source,omitempty"`
	URL     string    `json:"url,omitempty"`
	Time    time.Time `json:"time,omitzero"`
	Symbols []string  `json:"symbols,omitempty"`
}

// NewsPage is headlines, the newest first.
type NewsPage struct {
	Items   []NewsItem       `json:"items"`
	Fresh   series.Freshness `json:"fresh,omitzero"`
	Missing *Missing         `json:"missing,omitempty"`
}

// EventKind is a kind of mark on the chart's time scale.
type EventKind string

const (
	EarningsEvent EventKind = "earnings"
	DividendEvent EventKind = "dividend"
	SplitEvent    EventKind = "split"
	EconomicEvent EventKind = "economic"
	HeadlineEvent EventKind = "headline"
)

// ChartEvent is one mark on the time scale with its card. Time is in UTC seconds.
type ChartEvent struct {
	Kind   EventKind `json:"kind"`
	Time   int64     `json:"time"`
	Title  string    `json:"title"`
	Detail string    `json:"detail,omitempty"`
	URL    string    `json:"url,omitempty"`
	Impact int       `json:"impact,omitempty"` // economic events: 1 low, 2 medium, 3 high
	// Value is a number the card shows: a dividend's amount, a split's new shares for one old one.
	Value float64 `json:"value,omitempty"`
	// An earnings report's figures, nil where the source has none: EPS and revenue as reported and as
	// estimated, and the fiscal quarter the report is for, as its last month ("Sep 2025").
	EPSActual       *float64 `json:"epsActual,omitempty"`
	EPSEstimate     *float64 `json:"epsEstimate,omitempty"`
	RevenueActual   *float64 `json:"revenueActual,omitempty"`
	RevenueEstimate *float64 `json:"revenueEstimate,omitempty"`
	Period          string   `json:"period,omitempty"`
}

// Source is every panel's data. Each answer carries its freshness and, where it is empty or partial, what is
// missing and why. An error is for a request that can't be answered at all (an unknown symbol, a bad query).
type Source interface {
	Details(ctx context.Context, symbol string) (Details, error)
	News(ctx context.Context, q NewsQuery) (NewsPage, error)
	Calendar(ctx context.Context, q CalendarQuery) (CalendarPage, error)
	Screen(ctx context.Context, q ScreenQuery) (ScreenPage, error)
	Heatmap(ctx context.Context, q HeatmapQuery) (HeatmapPage, error)
	Metrics(ctx context.Context, symbol string) ([]Metric, error)
	MetricSeries(ctx context.Context, symbol, metric, period string) (MetricSeries, error)
	Financials(ctx context.Context, symbol, period string) (Financials, error)
	Events(ctx context.Context, symbol string, from, to int64, kinds []EventKind) ([]ChartEvent, error)
	// Dividends is a symbol's dividends and splits, oldest first, for adjusting its bars (ADJ).
	Dividends(ctx context.Context, symbol string) ([]ChartEvent, error)
}
