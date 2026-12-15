package marketinfo

// The marks on the chart's time scale (Settings › Events): earnings, dividends and splits from the chains that
// serve them, economic events from the calendar, headlines from the news; and dividends and splits alone for
// adjusting bars (ADJ): Yahoo's chart events, then Nasdaq's dividend history, then Tiingo's daily fields.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/providers"
)

// Dividends is symbol's dividends and splits, the oldest first: a dividend's Value is its amount, a split's
// the new shares for one old one.
func (l *Local) Dividends(ctx context.Context, symbol string) ([]market.ChartEvent, error) {
	ctx = panel(ctx, providers.PriorityAlerts)
	sym, class, err := resolve(ctx, symbol)
	if err != nil {
		return nil, err
	}
	actions := func(divs []providers.Dividend, splits []providers.Split) []market.ChartEvent {
		var out []market.ChartEvent
		for _, d := range divs {
			out = append(out, market.ChartEvent{Kind: market.DividendEvent, Time: d.Time, Title: "Dividend", Value: d.Amount,
				Detail: "Amount " + strconv.FormatFloat(d.Amount, 'f', -1, 64)})
		}
		for _, s := range splits {
			out = append(out, market.ChartEvent{Kind: market.SplitEvent, Time: s.Time, Title: "Split", Value: s.Ratio, Detail: splitText(s.Ratio)})
		}
		return out
	}
	t := sym.Ticker
	got := ask(ctx, chainOf(class, providers.Actions, false), map[string]func(context.Context) ([]market.ChartEvent, error){
		"yahoo": func(ctx context.Context) ([]market.ChartEvent, error) {
			divs, splits, err := providers.YahooActions(shared(ctx), providers.YahooName(sym))
			return actions(divs, splits), err
		},
		"nasdaq": func(ctx context.Context) ([]market.ChartEvent, error) {
			return refCached(ctx, "nasdaq", "dividends:"+t, fundamentalsAge, func(ctx context.Context) ([]market.ChartEvent, error) { return nasdaqDividendHistory(ctx, t) })
		},
		"tiingo": func(ctx context.Context) ([]market.ChartEvent, error) {
			return refCached(ctx, "tiingo", "actions:"+t, fundamentalsAge, func(ctx context.Context) ([]market.ChartEvent, error) {
				divs, splits, err := providers.TiingoActions(ctx, t, time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC))
				return actions(divs, splits), err
			})
		},
	}, func(ev []market.ChartEvent) bool { return len(ev) == 0 })
	out := slices.Clone(got.value)
	slices.SortStableFunc(out, func(a, b market.ChartEvent) int { return int(a.Time - b.Time) })
	if out == nil {
		out = []market.ChartEvent{}
	}
	return out, nil
}

// splitText is a split's ratio as TradingView's card has it: "4:1", "1:10".
func splitText(r float64) string {
	if r >= 1 {
		return strconv.FormatFloat(r, 'f', -1, 64) + ":1"
	}
	return "1:" + strconv.FormatFloat(1/r, 'f', -1, 64)
}

// nasdaqDividendHistory is ticker's cash dividends as Nasdaq lists them.
func nasdaqDividendHistory(ctx context.Context, ticker string) ([]market.ChartEvent, error) {
	var j struct {
		Data struct {
			Dividends struct {
				Rows []struct{ ExOrEffDate, Type, Amount string }
			}
		}
	}
	if err := nasdaqGet(ctx, "/api/quote/"+ticker+"/dividends?assetclass=stocks", &j); err != nil {
		return nil, err
	}
	var out []market.ChartEvent
	for _, r := range j.Data.Dividends.Rows {
		t := usDate(r.ExOrEffDate)
		n := num(r.Amount)
		if t.IsZero() || n == nil || !strings.EqualFold(r.Type, "cash") {
			continue
		}
		out = append(out, market.ChartEvent{Kind: market.DividendEvent, Time: t.Unix(), Title: "Dividend", Value: float64(*n), Detail: "Amount " + r.Amount})
	}
	return out, nil
}

// Events is the marks of kinds (every kind when none) for symbol between from and to (UTC seconds), in time
// order.
func (l *Local) Events(ctx context.Context, symbol string, from, to int64, kinds []market.EventKind) ([]market.ChartEvent, error) {
	ctx = panel(ctx, providers.PriorityAlerts)
	sym, class, err := resolve(ctx, symbol)
	if err != nil {
		return nil, err
	}
	// A span no source has is cut to one that can be asked: 1990 to a year from now.
	from = max(from, time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC).Unix())
	to = min(to, l.now().AddDate(1, 0, 0).Unix())
	if to <= from {
		return []market.ChartEvent{}, nil
	}
	want := func(k market.EventKind) bool { return len(kinds) == 0 || slices.Contains(kinds, k) }
	in := func(t int64) bool { return t >= from && t < to }
	out := []market.ChartEvent{}
	if want(market.DividendEvent) || want(market.SplitEvent) {
		actions, err := l.Dividends(ctx, sym.ID)
		if err != nil {
			return nil, err
		}
		for _, e := range actions {
			if want(e.Kind) && in(e.Time) {
				out = append(out, e)
			}
		}
	}
	if want(market.EarningsEvent) && class == providers.USStock {
		for _, e := range earningsEvents(ctx, sym, time.Unix(from, 0), time.Unix(to, 0)) {
			if in(e.Time) {
				out = append(out, e)
			}
		}
	}
	if want(market.EconomicEvent) {
		// The calendar's span at most, up to to.
		end := time.Unix(to, 0).UTC()
		start := time.Unix(max(from, end.AddDate(0, 0, -mostDays).Unix()), 0).UTC()
		page, err := l.Calendar(ctx, market.CalendarQuery{Kind: market.EconomicCalendar, From: start, To: end, Countries: countriesOf(sym, class), MinImpact: 2})
		if err == nil {
			for _, r := range page.Rows {
				detail := strings.TrimSpace(fmt.Sprintf("Actual %s  Forecast %s  Prior %s", dash(r.Actual), dash(r.Forecast), dash(r.Previous)))
				out = append(out, market.ChartEvent{Kind: market.EconomicEvent, Time: r.Time.Unix(), Title: r.Country + " " + r.Title, Detail: detail, Impact: r.Impact})
			}
		}
	}
	if want(market.HeadlineEvent) {
		page, err := l.News(ctx, market.NewsQuery{Symbol: sym.ID, Limit: 100})
		if err == nil {
			for _, n := range page.Items {
				if in(n.Time.Unix()) {
					out = append(out, market.ChartEvent{Kind: market.HeadlineEvent, Time: n.Time.Unix(), Title: n.Title, Detail: n.Source, URL: n.URL})
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b market.ChartEvent) int { return int(a.Time - b.Time) })
	return out, nil
}

// rawText is a JSON string or number as it reads, "—" for none.
func rawText(raw json.RawMessage) string {
	return dash(strings.Trim(strings.TrimSpace(string(raw)), `"`))
}

func dash(s string) string {
	if s == "null" {
		s = ""
	}
	if s == "" {
		return "—"
	}
	return s
}

// countriesOf is the countries whose economic events a symbol's chart shows: a pair's two, an Indian stock's
// India, everything else's the US.
func countriesOf(sym providers.Symbol, class providers.AssetClass) []string {
	switch {
	case class == providers.INStock:
		return []string{"IN"}
	case class == providers.Forex && len(sym.Ticker) == 6:
		var out []string
		for _, c := range []string{sym.Ticker[:3], sym.Ticker[3:]} {
			if country, ok := currencyCountry[c]; ok {
				out = append(out, country)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return []string{"US"}
}

// earningsEvents is a US company's reports between from and to: Finnhub's calendar with its key, else Nasdaq's
// last four surprises.
func earningsEvents(ctx context.Context, sym providers.Symbol, from, to time.Time) []market.ChartEvent {
	t := sym.Ticker
	f := func(v *float64) string {
		if v == nil {
			return "—"
		}
		return strconv.FormatFloat(*v, 'f', -1, 64)
	}
	got := ask(ctx, chainOf(providers.USStock, providers.Calendar, true), map[string]func(context.Context) ([]market.ChartEvent, error){
		"finnhub": func(ctx context.Context) ([]market.ChartEvent, error) {
			// Whole months, so that a chart scrolled a little asks nothing new.
			mf := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC)
			mt := time.Date(to.Year(), to.Month()+1, 1, 0, 0, 0, 0, time.UTC)
			rows, err := refCached(ctx, "finnhub", "earnings:"+mf.Format("2006-01")+":"+mt.Format("2006-01"), calendarAge, func(ctx context.Context) ([]market.CalendarRow, error) {
				return providers.FinnhubEarnings(ctx, mf, lastDay(mt))
			})
			var out []market.ChartEvent
			for _, r := range rows {
				if r.Symbol == sym.ID {
					e := market.ChartEvent{Kind: market.EarningsEvent, Time: r.Time.Unix(), Title: "Earnings", Detail: "EPS " + f(r.EPSActual) + " (estimate " + f(r.EPSEstimate) + ")"}
					if r.EPSActual != nil {
						e.Value = *r.EPSActual
					}
					out = append(out, e)
				}
			}
			return out, err
		},
		"nasdaq": func(ctx context.Context) ([]market.ChartEvent, error) {
			return refCached(ctx, "nasdaq", "surprise:"+t, calendarAge, func(ctx context.Context) ([]market.ChartEvent, error) {
				var j struct {
					Data struct {
						EarningsSurpriseTable struct {
							Rows []struct {
								FiscalQtrEnd, DateReported string
								EPS                        json.RawMessage
								ConsensusForecast          json.RawMessage
							}
						}
					}
				}
				if err := nasdaqGet(ctx, "/api/company/"+t+"/earnings-surprise", &j); err != nil {
					return nil, err
				}
				var out []market.ChartEvent
				for _, r := range j.Data.EarningsSurpriseTable.Rows {
					d := usDate(r.DateReported)
					if d.IsZero() {
						continue
					}
					e := market.ChartEvent{Kind: market.EarningsEvent, Time: d.Unix(), Title: "Earnings, " + r.FiscalQtrEnd,
						Detail: "EPS " + rawText(r.EPS) + " (estimate " + rawText(r.ConsensusForecast) + ")"}
					if n := num(rawText(r.EPS)); n != nil {
						e.Value = float64(*n)
					}
					out = append(out, e)
				}
				return out, nil
			})
		},
	}, func(ev []market.ChartEvent) bool { return len(ev) == 0 })
	return got.value
}
