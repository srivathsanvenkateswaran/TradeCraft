package market

import (
	"time"

	"tradecraft/internal/series"
)

// CalendarKind is one of the calendars' tabs.
type CalendarKind string

const (
	EconomicCalendar CalendarKind = "economic"
	EarningsCalendar CalendarKind = "earnings"
	DividendCalendar CalendarKind = "dividends"
	IPOCalendar      CalendarKind = "ipo"
)

// CalendarQuery asks a calendar for the rows between From and To. Countries ("US", "IN"; none for all),
// MinImpact (economic, 1 to 3) and Symbols (earnings and dividends) narrow it.
type CalendarQuery struct {
	Kind      CalendarKind `json:"kind"`
	From      time.Time    `json:"from,omitzero"`
	To        time.Time    `json:"to,omitzero"`
	Countries []string     `json:"countries,omitempty"`
	MinImpact int          `json:"minImpact,omitempty"`
	Symbols   []string     `json:"symbols,omitempty"`
}

// CalendarRow is one event of a calendar: an economic release, a company's earnings, a dividend or an IPO.
type CalendarRow struct {
	Time time.Time `json:"time"`
	// AllDay is a row with a date and no time (a FRED release, a company's earnings or dividend day): Time is
	// that date at midnight UTC, and is shown as the date, whatever the reader's zone.
	AllDay  bool   `json:"allDay,omitempty"`
	Country string `json:"country,omitempty"`
	Title   string `json:"title,omitempty"`
	Symbol  string `json:"symbol,omitempty"`
	Impact  int    `json:"impact,omitempty"` // 1 low, 2 medium, 3 high
	// Actual, Forecast and Previous are as published, units kept: "0.3%", "227K".
	Actual   string `json:"actual,omitempty"`
	Forecast string `json:"forecast,omitempty"`
	Previous string `json:"previous,omitempty"`

	// Hour is when in the day a company reports, where its source says: BeforeOpen or AfterClose.
	Hour      ReportHour `json:"hour,omitempty"`
	MarketCap *float64   `json:"marketCap,omitempty"` // the company's, in its currency

	EPSEstimate     *float64 `json:"epsEstimate,omitempty"`
	EPSActual       *float64 `json:"epsActual,omitempty"`
	RevenueEstimate *float64 `json:"revenueEstimate,omitempty"`
	RevenueActual   *float64 `json:"revenueActual,omitempty"`

	Amount  *float64  `json:"amount,omitempty"` // a dividend's
	ExDate  time.Time `json:"exDate,omitzero"`
	PayDate time.Time `json:"payDate,omitzero"`

	Price  string `json:"price,omitempty"`  // an IPO's range: "$17.00-19.00"
	Shares string `json:"shares,omitempty"` // an IPO's offered shares
}

// ReportHour is when in the day earnings come out.
type ReportHour string

const (
	BeforeOpen ReportHour = "before-open"
	AfterClose ReportHour = "after-close"
)

// CalendarPage is a calendar's rows, the earliest first.
type CalendarPage struct {
	Rows    []CalendarRow    `json:"rows"`
	Fresh   series.Freshness `json:"fresh,omitzero"`
	Missing *Missing         `json:"missing,omitempty"`
}
