package marketinfo

// The calendars: economic (Forex Factory's week, with FRED's release dates and actual figures when its key is
// set), earnings (Finnhub's with estimates when its key is set, else Nasdaq's), dividends (Nasdaq's) and IPOs
// (Finnhub's). Forex Factory is the one place an unofficial source goes before an official one: FRED has no
// forecasts, and TradingView's calendar shows actual, forecast and previous.

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/providers"
)

// mostDays is the longest span a calendar is asked for at once: Nasdaq's are asked a day at a time.
const mostDays = 31

// Calendar is a calendar's rows between q.From and q.To (this week when they are left out), the earliest
// first.
func (l *Local) Calendar(ctx context.Context, q market.CalendarQuery) (market.CalendarPage, error) {
	ctx = panel(ctx, providers.PriorityScreener)
	zone := l.Zone
	if zone == nil {
		zone = time.Local
	}
	from, to := q.From, q.To
	now := l.now()
	if from.IsZero() {
		// This week's Monday where the user is.
		local := now.In(zone)
		y, m, d := local.Date()
		from = time.Date(y, m, d-int(local.Weekday()+6)%7, 0, 0, 0, 0, zone).UTC()
	}
	if to.IsZero() || !to.After(from) {
		to = from.AddDate(0, 0, 7)
	}
	for _, t := range []time.Time{from, to} {
		if t.Year() < 1990 || t.After(now.AddDate(2, 0, 0)) {
			return market.CalendarPage{}, statusError(400, "A calendar covers 1990 to two years from now")
		}
	}
	if to.Sub(from) > mostDays*24*time.Hour {
		to = from.AddDate(0, 0, mostDays)
	}
	var page market.CalendarPage
	switch q.Kind {
	case market.EconomicCalendar:
		page = economic(ctx, from, to)
	case market.EarningsCalendar, market.DividendCalendar, market.IPOCalendar:
		if len(q.Countries) > 0 && !slices.Contains(q.Countries, "US") {
			return market.CalendarPage{Rows: []market.CalendarRow{},
				Missing: &market.Missing{What: "This calendar outside the US", Why: "No free source has it for other countries yet."}}, nil
		}
		switch q.Kind {
		case market.EarningsCalendar:
			page = earnings(ctx, from, to)
		case market.DividendCalendar:
			page = dividends(ctx, from, to)
		default:
			page = ipos(ctx, from, to)
		}
	default:
		return market.CalendarPage{}, statusError(400, "There is no calendar "+strconv.Quote(string(q.Kind))+": economic, earnings, dividends and ipo are.")
	}
	rows := make([]market.CalendarRow, 0, len(page.Rows))
	fromDay, toDay := from.In(zone).Format("2006-01-02"), to.Add(-time.Nanosecond).In(zone).Format("2006-01-02")
	for _, r := range page.Rows {
		outside := r.Time.Before(from) || !r.Time.Before(to)
		if r.AllDay {
			// A whole day is in the span when its date is one of the span's days where the user is.
			date := r.Time.UTC().Format("2006-01-02")
			outside = date < fromDay || date > toDay
		}
		switch {
		case outside,
			len(q.Countries) > 0 && !slices.Contains(q.Countries, r.Country),
			r.Impact < q.MinImpact,
			len(q.Symbols) > 0 && !slices.Contains(q.Symbols, r.Symbol):
			continue
		}
		rows = append(rows, r)
	}
	slices.SortStableFunc(rows, func(a, b market.CalendarRow) int { return a.Time.Compare(b.Time) })
	page.Rows = rows
	if len(rows) == 0 && page.Missing == nil {
		page.Missing = &market.Missing{What: "Events", Why: "Nothing is on this calendar between those days."}
	}
	return page, nil
}

// ---------- economic ----------

// currencyCountry is the country of each of Forex Factory's currencies; "All" is every country's.
var currencyCountry = map[string]string{"USD": "US", "EUR": "EU", "GBP": "GB", "JPY": "JP", "CAD": "CA", "AUD": "AU", "NZD": "NZ",
	"CHF": "CH", "CNY": "CN", "INR": "IN"}

// fredRelease is what TradeCraft knows of one of FRED's followed releases: the words of Forex Factory's
// titles for it, its importance, and how its figure reads where it is the same figure Forex Factory's row
// has (the unemployment rate, weekly claims, GDP growth). CPI, PPI, retail sales, industrial production and
// PCE publish an index or a level on FRED, not the change Forex Factory's rows have, so they fill nothing.
type fredRelease struct {
	words  []string
	impact int
	title  string // the Forex Factory title the figure is, "" when none
	format func(v float64) string
}

func percent1(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) + "%" }

func thousandsK(v float64) string { return strconv.FormatFloat(v/1000, 'f', 0, 64) + "K" }

var fredReleases = map[int]fredRelease{
	9:   {words: []string{"Retail Sales"}, impact: 3},
	10:  {words: []string{"CPI"}, impact: 3},
	13:  {words: []string{"Industrial Production"}, impact: 1},
	46:  {words: []string{"PPI"}, impact: 2},
	50:  {words: []string{"Unemployment Rate", "Non-Farm"}, impact: 3, title: "Unemployment Rate", format: percent1},
	53:  {words: []string{"GDP"}, impact: 3, title: "GDP q/q", format: percent1},
	54:  {words: []string{"PCE", "Personal"}, impact: 2},
	180: {words: []string{"Unemployment Claims"}, impact: 2, title: "Unemployment Claims", format: thousandsK},
}

// newYorkDate is t's date in New York, where the US releases are dated.
func newYorkDate(t time.Time) string {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		return t.UTC().Format("2006-01-02")
	}
	return t.In(ny).Format("2006-01-02")
}

// weeks is from and to widened to whole UTC weeks, Monday to Monday, so that the spans a reader asks for share
// their answers (and their files in the reference cache) with any other span in the same weeks.
func weeks(from, to time.Time) (time.Time, time.Time) {
	monday := func(t time.Time) time.Time { d := day(t); return d.AddDate(0, 0, -int(d.Weekday()+6)%7) }
	return monday(from), monday(lastDay(to)).AddDate(0, 0, 7)
}

func economic(ctx context.Context, from, to time.Time) market.CalendarPage {
	ff := ask(ctx, chainOf(providers.Economic, providers.Calendar, true), map[string]func(context.Context) ([]market.CalendarRow, error){
		"forexfactory": func(ctx context.Context) ([]market.CalendarRow, error) {
			return refCached(ctx, "forexfactory", "week", calendarAge, func(ctx context.Context) ([]market.CalendarRow, error) {
				events, err := providers.ForexFactoryWeek(ctx)
				if err != nil {
					return nil, err
				}
				return fromForexFactory(events), nil
			})
		},
	}, nil)
	page := market.CalendarPage{Rows: ff.value}
	if ff.by != "" {
		page.Fresh = providers.FreshnessOf(ff.by, providers.Economic, providers.Calendar)
	}
	fred := ask(ctx, chainOf(providers.Economic, providers.Calendar, true), map[string]func(context.Context) ([]providers.ReleaseDate, error){
		"fred": func(ctx context.Context) ([]providers.ReleaseDate, error) {
			wf, wt := weeks(from, to)
			dates, err := refCached(ctx, "fred", "releases:"+wf.Format("2006-01-02")+":"+wt.Format("2006-01-02"), calendarAge, func(ctx context.Context) ([]providers.ReleaseDate, error) {
				return providers.FREDReleaseDates(ctx, wf, wt.AddDate(0, 0, -1))
			})
			if err != nil {
				return nil, err
			}
			// The figures aren't kept with the dates: one not out yet is asked again within minutes.
			dates = slices.Clone(dates)
			now := time.Now()
			var wg sync.WaitGroup
			for i := range dates {
				r := &dates[i]
				if _, followed := fredReleases[r.ID]; !followed || r.Series == "" || r.Date.After(now) {
					continue
				}
				wg.Go(func() {
					if v, err := providers.FREDActual(shared(ctx), r.Series, r.Date); err == nil {
						r.Actual = v
					}
				})
			}
			wg.Wait()
			return dates, nil
		},
	}, nil)
	if fred.by != "" {
		page.Rows = mergeFRED(page.Rows, fred.value)
		if ff.by == "" {
			page.Fresh = providers.FreshnessOf("fred", providers.Economic, providers.Calendar)
		}
	}
	inWeek := false
	for _, r := range ff.value {
		if !r.Time.Before(from) && r.Time.Before(to) {
			inWeek = true
			break
		}
	}
	switch {
	case ff.by == "":
		page.Missing = ff.missing("This week's economic calendar", "Forex Factory's calendar didn't answer.", "")
	case !inWeek:
		why := "Forex Factory's file covers this week only."
		if fred.by != "" {
			why += " FRED's US release dates are shown."
		} else {
			why += " A free FRED key adds US releases' dates for other weeks."
		}
		page.Missing = lacking("Economic events of other weeks", why, "fred")
	case fred.by == "":
		page.Missing = fred.missing("Actual figures", "Forex Factory's file has forecasts and previous figures, not actual ones. "+
			"A free FRED key adds US releases' dates and actual figures.", "fred")
	}
	return page
}

// fromForexFactory is Forex Factory's events as calendar rows.
func fromForexFactory(events []providers.CalendarEvent) []market.CalendarRow {
	str := func(raw json.RawMessage) string {
		var s string
		json.Unmarshal(raw, &s)
		return strings.TrimSpace(s)
	}
	out := make([]market.CalendarRow, 0, len(events))
	for _, e := range events {
		t, err := time.Parse(time.RFC3339, str(e.Date))
		if err != nil {
			continue
		}
		row := market.CalendarRow{Time: t.UTC(), Title: str(e.Title), Country: currencyCountry[str(e.Country)],
			Forecast: str(e.Forecast), Previous: str(e.Previous)}
		switch str(e.Impact) {
		case "High":
			row.Impact = 3
		case "Medium":
			row.Impact = 2
		default: // Low, and holidays
			row.Impact = 1
		}
		out = append(out, row)
	}
	return out
}

// mergeFRED adds FRED's followed releases to Forex Factory's rows: a release Forex Factory has that day fills
// its row's actual figure where they are the same figure; one it hasn't is a row of its own, dated the day
// (FRED gives no time).
func mergeFRED(rows []market.CalendarRow, releases []providers.ReleaseDate) []market.CalendarRow {
	rows = slices.Clone(rows)
	for _, r := range releases {
		known, ok := fredReleases[r.ID]
		if !ok {
			continue
		}
		date := r.Date.Format("2006-01-02")
		had := false
		for i := range rows {
			row := &rows[i]
			if row.Country != "US" || newYorkDate(row.Time) != date || !slices.ContainsFunc(known.words, func(w string) bool { return strings.Contains(row.Title, w) }) {
				continue
			}
			had = true
			if known.title != "" && strings.Contains(row.Title, known.title) && r.Actual != nil && row.Actual == "" {
				row.Actual = known.format(*r.Actual)
			}
		}
		if had {
			continue
		}
		row := market.CalendarRow{Time: r.Date, AllDay: true, Country: "US", Title: r.Name, Impact: known.impact}
		if known.format != nil && r.Actual != nil {
			row.Actual = known.format(*r.Actual)
		}
		rows = append(rows, row)
	}
	return rows
}

// ---------- earnings, dividends, IPOs ----------

// weekdaysBetween is the weekdays from from up to to, as YYYY-MM-DD.
func weekdaysBetween(from, to time.Time) []string {
	var out []string
	for d := day(from); d.Before(to); d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			out = append(out, d.Format("2006-01-02"))
		}
	}
	return out
}

// everyDay is fn's rows for each of dates, asked at once; an error when every day failed.
func everyDay[T any](dates []string, fn func(date string) ([]T, error)) ([]T, error) {
	var mu sync.Mutex
	var failed int
	var first error
	rows := perDay(dates, func(date string) ([]T, error) {
		r, err := fn(date)
		if err != nil {
			mu.Lock()
			failed++
			first = cmp.Or(first, err)
			mu.Unlock()
		}
		return r, err
	})
	if len(dates) > 0 && failed == len(dates) {
		return nil, first
	}
	return rows, nil
}

// allDay marks rows that have a date and no time.
func allDay(rows []market.CalendarRow, err error) ([]market.CalendarRow, error) {
	for i := range rows {
		rows[i].AllDay = true
	}
	return rows, err
}

func noRows(rows []market.CalendarRow) bool { return len(rows) == 0 }

// lastDay is the last day of [from, to), as the providers' inclusive ranges take it.
func lastDay(to time.Time) time.Time { return day(to.Add(-time.Second)) }

func earnings(ctx context.Context, from, to time.Time) market.CalendarPage {
	wf, wt := weeks(from, to)
	span := wf.Format("2006-01-02") + ":" + wt.Format("2006-01-02")
	got := ask(ctx, chainOf(providers.USStock, providers.Calendar, true), map[string]func(context.Context) ([]market.CalendarRow, error){
		"finnhub": func(ctx context.Context) ([]market.CalendarRow, error) {
			return refCached(ctx, "finnhub", "earnings:"+span, calendarAge, func(ctx context.Context) ([]market.CalendarRow, error) {
				return allDay(providers.FinnhubEarnings(ctx, wf, lastDay(wt)))
			})
		},
		"nasdaq": func(ctx context.Context) ([]market.CalendarRow, error) {
			return everyDay(weekdaysBetween(from, to), func(date string) ([]market.CalendarRow, error) {
				es, err := earningsOn(shared(ctx), date)
				if err != nil {
					return nil, err
				}
				out := make([]market.CalendarRow, 0, len(es))
				for _, e := range es {
					t, _ := time.Parse("2006-01-02", e.Date)
					row := market.CalendarRow{Time: t, AllDay: true, Country: "US", Symbol: e.Symbol, Title: toString(or(e.Name, ""))}
					if n := num(e.EPSForecast); n != nil {
						v := float64(*n)
						row.EPSEstimate = &v
					}
					if e.MarketCap != nil {
						v := float64(*e.MarketCap)
						row.MarketCap = &v
					}
					switch e.When {
					case "Before the open":
						row.Hour = market.BeforeOpen
					case "After the close":
						row.Hour = market.AfterClose
					}
					out = append(out, row)
				}
				return out, nil
			})
		},
	}, noRows)
	if got.by == "" {
		return market.CalendarPage{Rows: []market.CalendarRow{}, Missing: got.missing("Earnings", "No source has earnings between those days.", "finnhub")}
	}
	page := market.CalendarPage{Rows: got.value, Fresh: sourced(got.by, providers.Calendar)}
	if got.by == "nasdaq" {
		page.Missing = lacking("Revenue estimates and reported figures", "Nasdaq's calendar has EPS forecasts only. A free Finnhub key adds revenue estimates and what companies reported.", "finnhub")
	}
	return page
}

// usDate is one of Nasdaq's dates, "12/14/2026", at UTC midnight; zero when it isn't one.
func usDate(v any) time.Time {
	t, err := time.Parse("1/2/2006", toString(or(v, "")))
	if err != nil {
		return time.Time{}
	}
	return t
}

func dividends(ctx context.Context, from, to time.Time) market.CalendarPage {
	got := ask(ctx, chainOf(providers.USStock, providers.Calendar, true), map[string]func(context.Context) ([]market.CalendarRow, error){
		"nasdaq": func(ctx context.Context) ([]market.CalendarRow, error) {
			return everyDay(weekdaysBetween(from, to), func(date string) ([]market.CalendarRow, error) {
				ds, err := dividendsOn(shared(ctx), date)
				if err != nil {
					return nil, err
				}
				out := make([]market.CalendarRow, 0, len(ds))
				for _, d := range ds {
					row := market.CalendarRow{AllDay: true, Country: "US", Symbol: d.Symbol, Title: toString(or(d.Name, "")), ExDate: usDate(d.ExDate), PayDate: usDate(d.PayDate)}
					row.Time = row.ExDate
					if row.Time.IsZero() {
						row.Time, _ = time.Parse("2006-01-02", d.Date)
					}
					if n := num(d.Amount); n != nil {
						v := float64(*n)
						row.Amount = &v
					}
					out = append(out, row)
				}
				return out, nil
			})
		},
	}, noRows)
	if got.by == "" {
		return market.CalendarPage{Rows: []market.CalendarRow{}, Missing: got.missing("Dividends", "No source has dividends between those days.", "")}
	}
	return market.CalendarPage{Rows: got.value, Fresh: sourced(got.by, providers.Calendar)}
}

func ipos(ctx context.Context, from, to time.Time) market.CalendarPage {
	wf, wt := weeks(from, to)
	span := wf.Format("2006-01-02") + ":" + wt.Format("2006-01-02")
	got := ask(ctx, chainOf(providers.USStock, providers.Calendar, true), map[string]func(context.Context) ([]market.CalendarRow, error){
		"finnhub": func(ctx context.Context) ([]market.CalendarRow, error) {
			return refCached(ctx, "finnhub", "ipo:"+span, calendarAge, func(ctx context.Context) ([]market.CalendarRow, error) {
				return allDay(providers.FinnhubIPOs(ctx, wf, lastDay(wt)))
			})
		},
	}, nil)
	if got.by == "" {
		return market.CalendarPage{Rows: []market.CalendarRow{}, Missing: got.missing("The IPO calendar", "Only Finnhub has a free IPO calendar, and it needs a free key.", "finnhub")}
	}
	return market.CalendarPage{Rows: got.value, Fresh: sourced(got.by, providers.Calendar)}
}
