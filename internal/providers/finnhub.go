package providers

// Finnhub, with the user's free key: live US quotes, company and market news, the earnings and IPO calendars,
// basic and reported financials, and market holidays. Its candles, economic calendar, dividends and splits
// are for paying users and aren't asked.

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

const finnhubURL = "https://finnhub.io/api/v1"

func init() {
	Register(&source{
		id: "finnhub",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Finnhub",
				Serves: []Capability{
					{Class: USStock, Kind: Quotes, Fresh: live},
					{Class: USStock, Kind: News, Fresh: series.Freshness{Kind: series.Live}},
					{Class: USStock, Kind: Calendar},
					{Class: USStock, Kind: Fundamentals},
					// Market news: the forex and futures panels have no other source.
					{Class: Forex, Kind: News, Fresh: series.Freshness{Kind: series.Live}},
					{Class: CMEFutures, Kind: News, Fresh: series.Freshness{Kind: series.Live}},
				},
				// 60 a minute and 30 a second, a burst and what comes after it together.
				Limits:      []Limit{{Per: time.Minute, N: 40, Burst: 20, PerKey: true}, {Per: time.Second, N: 15, Burst: 15, PerKey: true}},
				Terms:       Terms{PersonalOnly: true, DeleteOnRemoval: true},
				Interactive: true,
				Rank:        15,
				Hosts:       []string{"finnhub.io"},
				SignUp:      "https://finnhub.io/register",
				Adds:        "Live US quotes, company news, the earnings calendar with estimates, and fundamentals",
				Sockets:     50, // the free plan's symbols on its trades socket
			}
		},
		fields: []KeyField{{Name: "key", Label: "API key", Secret: true}},
		keySet: hasKey("finnhub"),
		probe: func(ctx context.Context) error {
			_, err := finnhubQuote(ctx, "AAPL")
			return err
		},
	})
}

// finnhub asks path with its parameters; the key goes in a header.
func finnhub(ctx context.Context, out any, path string, kv ...string) error {
	return askNew(ctx, keyAsk{id: "finnhub", name: "Finnhub", url: finnhubURL + path + "?" + queryOf(kv...),
		headers: map[string]string{"X-Finnhub-Token": keyOf("finnhub", "key")}}, out)
}

func finnhubQuote(ctx context.Context, ticker string) (Quote, error) {
	var j struct{ C, Dp float64 }
	if err := finnhub(ctx, &j, "/quote", "symbol", ticker); err != nil {
		return Quote{}, err
	}
	if j.C == 0 {
		return Quote{Error: "Finnhub has no price for " + ticker}, nil
	}
	return Quote{Price: j.C, ChangePct: j.Dp}, nil
}

// finnhubNews is ticker's headlines between two days, or the market's latest for "".
func finnhubNews(ctx context.Context, ticker string, from, to time.Time) ([]NewsItem, error) {
	var rows []struct {
		ID                             int64
		Datetime                       int64
		Headline, Related, Source, URL string
		Summary                        string
	}
	var err error
	if ticker == "" {
		err = finnhub(ctx, &rows, "/news", "category", "general")
	} else {
		err = finnhub(ctx, &rows, "/company-news", "symbol", ticker, "from", ymdOf(from), "to", ymdOf(to))
	}
	if err != nil {
		return nil, err
	}
	out := make([]NewsItem, 0, len(rows))
	for _, r := range rows {
		n := NewsItem{ID: "finnhub:" + strconv.FormatInt(r.ID, 10), Title: r.Headline, Summary: r.Summary, Source: r.Source,
			URL: safeLink(r.URL), Time: time.Unix(r.Datetime, 0).UTC()}
		for _, s := range strings.Split(r.Related, ",") {
			if s = strings.TrimSpace(s); s != "" {
				n.Symbols = append(n.Symbols, "US:"+s)
			}
		}
		out = append(out, n)
	}
	return out, nil
}

func finnhubEarnings(ctx context.Context, from, to time.Time) ([]CalendarRow, error) {
	var j struct {
		EarningsCalendar []struct {
			Date, Symbol, Hour                                     string
			EpsActual, EpsEstimate, RevenueActual, RevenueEstimate *float64
		}
	}
	if err := finnhub(ctx, &j, "/calendar/earnings", "from", ymdOf(from), "to", ymdOf(to)); err != nil {
		return nil, err
	}
	var out []CalendarRow
	for _, r := range j.EarningsCalendar {
		if t, err := time.Parse("2006-01-02", r.Date); err == nil {
			row := CalendarRow{Time: t, Country: "US", Symbol: "US:" + r.Symbol, EPSActual: r.EpsActual, EPSEstimate: r.EpsEstimate,
				RevenueActual: r.RevenueActual, RevenueEstimate: r.RevenueEstimate}
			switch r.Hour { // "bmo", "amc", "dmh" (during the session, which says no more than none)
			case "bmo":
				row.Hour = market.BeforeOpen
			case "amc":
				row.Hour = market.AfterClose
			}
			out = append(out, row)
		}
	}
	slices.SortStableFunc(out, func(a, b CalendarRow) int { return a.Time.Compare(b.Time) })
	return out, nil
}

func finnhubIPOs(ctx context.Context, from, to time.Time) ([]CalendarRow, error) {
	var j struct {
		IpoCalendar []struct {
			Date, Name, Price, Symbol string
			NumberOfShares            *float64
		}
	}
	if err := finnhub(ctx, &j, "/calendar/ipo", "from", ymdOf(from), "to", ymdOf(to)); err != nil {
		return nil, err
	}
	var out []CalendarRow
	for _, r := range j.IpoCalendar {
		t, err := time.Parse("2006-01-02", r.Date)
		if err != nil {
			continue
		}
		row := CalendarRow{Time: t, Country: "US", Title: r.Name, Price: r.Price}
		if r.Symbol != "" {
			row.Symbol = "US:" + r.Symbol
		}
		if r.NumberOfShares != nil {
			row.Shares = thousands(int(*r.NumberOfShares))
		}
		out = append(out, row)
	}
	slices.SortStableFunc(out, func(a, b CalendarRow) int { return a.Time.Compare(b.Time) })
	return out, nil
}

// finnhubStats are the figures of Finnhub's basic financials that TradeCraft shows, with what one counts for
// (it sends market cap in millions).
var finnhubStats = []struct {
	id, name, unit string
	times          float64
}{
	{"marketCapitalization", "Market cap", "USD", 1e6},
	{"peTTM", "P/E (TTM)", "", 1},
	{"epsTTM", "EPS (TTM)", "USD", 1},
	{"pbQuarterly", "Price to book", "", 1},
	{"psTTM", "Price to sales (TTM)", "", 1},
	{"dividendYieldIndicatedAnnual", "Dividend yield", "%", 1},
	{"beta", "Beta", "", 1},
	{"52WeekHigh", "52-week high", "USD", 1},
	{"52WeekLow", "52-week low", "USD", 1},
}

func finnhubBasics(ctx context.Context, ticker string) ([]Stat, error) {
	var j struct{ Metric map[string]any }
	if err := finnhub(ctx, &j, "/stock/metric", "symbol", ticker, "metric", "all"); err != nil {
		return nil, err
	}
	var out []Stat
	for _, s := range finnhubStats {
		if v, ok := j.Metric[s.id].(float64); ok {
			v *= s.times
			// Finnhub's millions times a million aren't a whole number in floating point: a figure is as precise
			// as it is meant, whole above a million and to four places below.
			if math.Abs(v) >= 1e6 {
				v = math.Round(v)
			} else {
				v = math.Round(v*1e4) / 1e4
			}
			out = append(out, Stat{Name: s.name, Value: strconv.FormatFloat(v, 'f', -1, 64), Num: v, Unit: s.unit})
		}
	}
	return out, nil
}

// finnhubReported is ticker's statements as the company filed them, freq "annual" or "quarterly".
func finnhubReported(ctx context.Context, ticker, freq string) ([]Statement, error) {
	type line struct {
		Concept, Label, Unit string
		Value                json.RawMessage
	}
	var j struct {
		Data []struct {
			Year, Quarter int
			Report        struct{ Ic, Bs, Cf []line }
		}
	}
	if err := finnhub(ctx, &j, "/stock/financials-reported", "symbol", ticker, "freq", freq); err != nil {
		return nil, err
	}
	const most = 12 // periods
	data := j.Data[:min(most, len(j.Data))]
	out := []Statement{{Name: "Income statement"}, {Name: "Balance sheet"}, {Name: "Cash flow"}}
	for i := range out {
		st := &out[i]
		st.Period = "FY"
		rows := map[string]int{}
		for col, d := range data {
			if d.Quarter == 0 {
				st.Columns = append(st.Columns, "FY"+strconv.Itoa(d.Year))
			} else {
				st.Period = "FQ"
				st.Columns = append(st.Columns, "Q"+strconv.Itoa(d.Quarter)+" "+strconv.Itoa(d.Year))
			}
			for _, l := range [][]line{d.Report.Ic, d.Report.Bs, d.Report.Cf}[i] {
				at, ok := rows[l.Concept]
				if !ok {
					at = len(st.Rows)
					rows[l.Concept] = at
					st.Rows = append(st.Rows, StatementRow{Metric: Metric{ID: l.Concept, Name: l.Label, Category: st.Name, Unit: l.Unit},
						Values: make([]*float64, len(data))})
				}
				var v float64
				if json.Unmarshal(l.Value, &v) == nil && string(l.Value) != "null" { // "N/A" for a line without a figure
					st.Rows[at].Values[col] = &v
				}
			}
		}
	}
	return out, nil
}

// finnhubHolidays is the days the US exchanges are closed; half days aren't among them.
func finnhubHolidays(ctx context.Context) ([]time.Time, error) {
	var j struct {
		Data []struct{ AtDate, TradingHour string }
	}
	if err := finnhub(ctx, &j, "/stock/market-holiday", "exchange", "US"); err != nil {
		return nil, err
	}
	var out []time.Time
	for _, d := range j.Data {
		if t, err := time.Parse("2006-01-02", d.AtDate); err == nil && d.TradingHour == "" {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, time.Time.Compare)
	return out, nil
}
