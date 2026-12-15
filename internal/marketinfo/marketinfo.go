// Package marketinfo is earnings and dividend calendars, news, financial statements and key
// stats. Port of quant-terminal/lib/market-info.js: Nasdaq's public API for US stocks,
// CoinGecko's public API for coin stats, and Cointelegraph's and Decrypt's RSS feeds for crypto
// headlines.
//
// Upstream fields the Node app passes through as they came (names, dates, amounts) stay
// JSON-like values here (see js.go), so the replies match the Node app's, missing keys included.
package marketinfo

import (
	"context"
	"math"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/providers"
)

// Upstream addresses. Tests point them at fakes.
var (
	NasdaqAPI    = "https://api.nasdaq.com"
	CoinGeckoAPI = "https://api.coingecko.com"
	CryptoFeeds  = []Feed{
		{URL: "https://cointelegraph.com/rss", Name: "Cointelegraph"},
		{URL: "https://decrypt.co/feed", Name: "Decrypt"},
	}
)

// Feed is one RSS feed of crypto headlines.
type Feed struct{ URL, Name string }

// offline is QT_OFFLINE=1: every call answers empty without touching the network.
func offline() bool { return httpx.Offline }

func cached[T any](key string, ttl time.Duration, fn func() (T, error)) (T, error) {
	return httpx.Cached(httpx.Shared, key, ttl, fn)
}

// getJSON fetches url and parses the reply as JSON, keeping JavaScript's view of it.
func getJSON(ctx context.Context, url string, headers httpx.Headers) (any, error) {
	b, err := httpx.Get(ctx, url, headers)
	if err != nil {
		return nil, err
	}
	v, err := parseJSON(b)
	if err != nil {
		host := strings.SplitN(strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://"), "/", 2)[0]
		return nil, httpx.Upstream(0, "%s sent a reply that isn't JSON", host)
	}
	return v, nil
}

// num is the Node app's num(): "$1,234.5" or "-1.2%" as a number, nil (null) when unreadable.
func num(v any) *Num {
	s := ""
	if v != nil && v != Null {
		s = toString(v)
	}
	s = strings.Map(func(r rune) rune {
		if r == '$' || r == ',' || r == '%' || jsSpace(r) {
			return -1
		}
		return r
	}, s)
	f := parseFloat(s)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return numPtr(f)
}

// weekdays is the next n weekdays starting today (UTC), as YYYY-MM-DD.
func weekdays(n float64) []string {
	var out []string
	d := time.Now().UTC()
	for float64(len(out)) < n {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			out = append(out, d.Format("2006-01-02"))
		}
		d = d.AddDate(0, 0, 1)
	}
	return out
}

// calendarDays clamps the number of days to 1..10.
func calendarDays(days float64) []string {
	return weekdays(math.Min(10, math.Max(1, days)))
}

// perDay runs fn for each date at once and joins the rows in date order. A day that fails
// has no rows.
func perDay[T any](dates []string, fn func(date string) ([]T, error)) []T {
	got := make([][]T, len(dates))
	var wg sync.WaitGroup
	for i, date := range dates {
		wg.Go(func() {
			rows, err := fn(date)
			if err == nil {
				got[i] = rows
			}
		})
	}
	wg.Wait()
	out := []T{}
	for _, rows := range got {
		out = append(out, rows...)
	}
	return out
}

// rowsOf maps list (an array, else nothing) with fn; a row that isn't an object fails the
// whole list, as reading its fields would throw in JavaScript.
func rowsOf[T any](list any, fn func(r any) (T, error)) ([]T, error) {
	if !truthy(list) {
		return []T{}, nil
	}
	arr, ok := list.([]any)
	if !ok {
		return nil, errString(".map is not a function")
	}
	out := make([]T, 0, len(arr))
	for _, r := range arr {
		row, err := fn(r)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

type errString string

func (e errString) Error() string { return string(e) }

// fields reads several properties of r: an error when r is null or undefined.
func fields(r any, names ...string) ([]any, error) {
	out := make([]any, len(names))
	for i, n := range names {
		v, err := prop(r, n)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// ---------- earnings ----------

// Earning is one company reporting on a day (GET /api/earnings).
type Earning struct {
	Date        string `json:"date"`
	Symbol      string `json:"symbol"`
	Ticker      any    `json:"ticker,omitempty"`
	Name        any    `json:"name,omitempty"`
	When        string `json:"when"`
	MarketCap   *Num   `json:"marketCap"`
	EPSForecast any    `json:"epsForecast"`
	Quarter     any    `json:"quarter"`
	LastYearEPS any    `json:"lastYearEps"`
}

// Earnings lists the companies reporting over the next days weekdays (1 to 10), from Nasdaq.
func Earnings(ctx context.Context, days float64) []Earning {
	if offline() {
		return []Earning{}
	}
	ctx = context.WithoutCancel(ctx)
	return perDay(calendarDays(days), func(date string) ([]Earning, error) { return earningsOn(ctx, date) })
}

// earningsOn is the companies Nasdaq lists as reporting on date (YYYY-MM-DD).
func earningsOn(ctx context.Context, date string) ([]Earning, error) {
	return cached("earnings:"+date, 30*time.Minute, func() ([]Earning, error) {
		j, err := getJSON(ctx, NasdaqAPI+"/api/calendar/earnings?date="+date, providers.NQ)
		if err != nil {
			return nil, err
		}
		return rowsOf(opt(j, "data", "rows"), func(r any) (Earning, error) {
			f, err := fields(r, "symbol", "name", "time", "marketCap", "epsForecast", "fiscalQuarterEnding", "lastYearEPS")
			if err != nil {
				return Earning{}, err
			}
			when := "Time not given"
			switch f[2] {
			case "time-pre-market":
				when = "Before the open"
			case "time-after-hours":
				when = "After the close"
			}
			return Earning{
				Date:        date,
				Symbol:      "US:" + toString(f[0]),
				Ticker:      f[0],
				Name:        f[1],
				When:        when,
				MarketCap:   num(f[3]),
				EPSForecast: or(f[4], ""),
				Quarter:     or(f[5], ""),
				LastYearEPS: or(f[6], ""),
			}, nil
		})
	})
}

// ---------- dividends ----------

// Dividend is one stock going ex-dividend on a day (GET /api/dividends).
type Dividend struct {
	Date       string `json:"date"`
	Symbol     string `json:"symbol"`
	Ticker     any    `json:"ticker,omitempty"`
	Name       any    `json:"name,omitempty"`
	ExDate     any    `json:"exDate,omitempty"`
	PayDate    any    `json:"payDate,omitempty"`
	RecordDate any    `json:"recordDate,omitempty"`
	Amount     any    `json:"amount,omitempty"`
	Annual     any    `json:"annual,omitempty"`
}

// Dividends lists the stocks going ex-dividend over the next days weekdays (1 to 10), from Nasdaq.
func Dividends(ctx context.Context, days float64) []Dividend {
	if offline() {
		return []Dividend{}
	}
	ctx = context.WithoutCancel(ctx)
	return perDay(calendarDays(days), func(date string) ([]Dividend, error) { return dividendsOn(ctx, date) })
}

// dividendsOn is the stocks Nasdaq lists as going ex-dividend on date (YYYY-MM-DD).
func dividendsOn(ctx context.Context, date string) ([]Dividend, error) {
	return cached("dividends:"+date, 30*time.Minute, func() ([]Dividend, error) {
		j, err := getJSON(ctx, NasdaqAPI+"/api/calendar/dividends?date="+date, providers.NQ)
		if err != nil {
			return nil, err
		}
		return rowsOf(opt(j, "data", "calendar", "rows"), func(r any) (Dividend, error) {
			f, err := fields(r, "symbol", "companyName", "dividend_Ex_Date", "payment_Date", "record_Date", "dividend_Rate", "indicated_Annual_Dividend")
			if err != nil {
				return Dividend{}, err
			}
			return Dividend{
				Date: date, Symbol: "US:" + toString(f[0]), Ticker: f[0], Name: f[1],
				ExDate: f[2], PayDate: f[3], RecordDate: f[4], Amount: f[5], Annual: f[6],
			}, nil
		})
	})
}
