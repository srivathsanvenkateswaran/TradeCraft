package alerts_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/market"
	"tradecraft/internal/store"
)

// source is a market.Source with recorded answers for what alerts ask of it.
type marketSource struct {
	market.Source // what alerts don't ask: nil, and a call of it panics
	details       map[string]market.Details
	series        map[string]market.MetricSeries // by symbol|metric|period
	earnings      []market.CalendarRow
}

func (s *marketSource) Details(_ context.Context, symbol string) (market.Details, error) {
	d, ok := s.details[symbol]
	if !ok {
		return market.Details{}, errors.New("unknown symbol")
	}
	return d, nil
}

func (s *marketSource) MetricSeries(_ context.Context, symbol, metric, period string) (market.MetricSeries, error) {
	ms, ok := s.series[symbol+"|"+metric+"|"+period]
	if !ok {
		return market.MetricSeries{}, errors.New("There is no figure \"" + metric + "\"")
	}
	return ms, nil
}

func (s *marketSource) Calendar(_ context.Context, q market.CalendarQuery) (market.CalendarPage, error) {
	if q.Kind != market.EarningsCalendar {
		return market.CalendarPage{}, errors.New("not earnings")
	}
	var out []market.CalendarRow
	for _, r := range s.earnings {
		if (len(q.Symbols) == 0 || r.Symbol == q.Symbols[0]) && !r.Time.Before(q.From) && !r.Time.After(q.To) {
			out = append(out, r)
		}
	}
	return market.CalendarPage{Rows: out}, nil
}

func newSource() *marketSource {
	return &marketSource{
		details: map[string]market.Details{
			"US:AAPL":  {Symbol: "US:AAPL", Exchange: "NASDAQ", Type: "stock"},
			"NSE:INFY": {Symbol: "NSE:INFY", Exchange: "NSE", Type: "stock"},
		},
		series: map[string]market.MetricSeries{},
	}
}

// A P/E alert on internal/market's figures: P/E is the close over the trailing diluted EPS.
func TestAValuationAlertOnTheMarket(t *testing.T) {
	m := setup(t)
	src := newSource()
	m.UseMarket(alerts.FromMarket(src))
	bars := daily(100, 120, 130)
	on(m, bars)
	src.series["US:AAPL|earnings_per_share_diluted|TTM"] = market.MetricSeries{Period: "TTM", Points: []market.MetricPoint{{Time: bars[0].Time - 86400, Value: 5}}}
	a := add(t, m, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"price_earnings","period":"TTM"},"op":"crossesAbove","right":25}`)
	evaluate(t, m)
	if n := len(firedFor(m, a)); n != 1 {
		t.Errorf("P/E 24 to 26 crossing 25 fired %d times; error %v", n, get(m, "error"))
	}
	y := add(t, m, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"earnings_yield","period":"TTM"},"op":"<","right":4,"trigger":"oncePerMinute"}`)
	evaluate(t, m)
	if n := len(firedFor(m, y)); n != 1 {
		t.Errorf("an earnings yield of 3.8 %% under 4 fired %d times", n)
	}
}

func TestAnEarningsAlertOnTheMarket(t *testing.T) {
	m := setup(t)
	src := newSource()
	m.UseMarket(alerts.FromMarket(src))
	report := time.Date(2027, 1, 28, 0, 0, 0, 0, time.UTC)
	move := at(m, report.Add(-48*time.Hour))
	a := add(t, m, `{"symbol":"US:AAPL","conditions":[{"figure":"eps","when":"beats","value":5}],"expires":"nextReport"}`)
	est, act := 1.0, 1.06
	src.earnings = []market.CalendarRow{{Time: report, AllDay: true, Symbol: "US:AAPL", EPSEstimate: &est, EPSActual: &act}}
	move(72 * time.Hour)
	evaluate(t, m)
	if n := len(firedFor(m, a)); n < 1 || backtest.Prop(firedFor(m, a)[len(firedFor(m, a))-1], "price") != 1.06 {
		t.Errorf("EPS 1.06 against 1.00 beating by 5 %%: %d entries", n)
	}
	if _, err := m.Add(obj(t, `{"symbol":"NSE:INFY","conditions":[{"figure":"eps","when":"published"}]}`)); err == nil || !strings.Contains(err.Error(), "NYSE, NASDAQ and AMEX") {
		t.Errorf("an earnings alert off the US exchanges: %v", err)
	}
}

// A figure the market doesn't serve, and one it has nothing of for the symbol, say why on the alert.
func TestAMissingMetricSaysWhy(t *testing.T) {
	m := setup(t)
	src := newSource()
	m.UseMarket(alerts.FromMarket(src))
	on(m, daily(100, 120, 130))
	// One saved before the rule still loads, and says why on each check.
	os.WriteFile(store.Path("alerts"), []byte(`[{"id":"mc","symbol":"US:AAPL","tf":"1D","left":{"financial":"market_cap","period":"FQ"},"op":">","right":1,"match":"all","indicators":{},"trigger":"once","webhook":"","message":"","active":true,"createdAt":"2027-01-01T00:00:00.000Z","lastBar":null,"fired":0}]`), 0o600)
	m.Load()
	evaluate(t, m)
	if e := backtest.String(get(m, "error")); !strings.Contains(e, "Market cap") || !strings.Contains(e, "P/E") {
		t.Errorf("market cap: error %q", e)
	}
	m2 := setup(t)
	src.series["US:AAPL|earnings_per_share_diluted|TTM"] = market.MetricSeries{Missing: &market.Missing{What: "Financials on the chart", Why: "Financial figures on the chart come from SEC EDGAR, which asks for your contact."}}
	m2.UseMarket(alerts.FromMarket(src))
	on(m2, daily(100, 120, 130))
	add(t, m2, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"price_earnings","period":"TTM"},"op":">","right":1}`)
	evaluate(t, m2)
	if e := backtest.String(get(m2, "error")); !strings.Contains(e, "SEC EDGAR") {
		t.Errorf("no EPS for the symbol: error %q", e)
	}
}

// A figure the market doesn't serve is refused when an alert is made or edited to use it, with the reason.
func TestAnUnservedFigureIsRefused(t *testing.T) {
	m := setup(t)
	m.UseMarket(alerts.FromMarket(newSource()))
	refused(t, m, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"market_cap","period":"FQ"},"op":">","right":1}`, "has no Market cap yet")
	a := add(t, m, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"price_earnings","period":"TTM"},"op":">","right":20}`)
	if _, err := m.Update(id(a), obj(t, `{"left":{"financial":"price_book","period":"FQ"}}`)); err == nil || !strings.Contains(err.Error(), "has no P/B yet") {
		t.Errorf("an edit to P/B: %v", err)
	}
}

// P/E and earnings yield are from the trailing EPS, whatever period the operand shows: a quarter's EPS alone
// would make P/E four times too high.
func TestPEIsAlwaysFromTrailingEPS(t *testing.T) {
	m := setup(t)
	src := newSource()
	m.UseMarket(alerts.FromMarket(src))
	bars := daily(100, 120, 130)
	on(m, bars)
	src.series["US:AAPL|earnings_per_share_diluted|TTM"] = market.MetricSeries{Period: "TTM", Points: []market.MetricPoint{{Time: bars[0].Time - 86400, Value: 5}}}
	src.series["US:AAPL|earnings_per_share_diluted|FQ"] = market.MetricSeries{Period: "FQ", Points: []market.MetricPoint{{Time: bars[0].Time - 86400, Value: 1.25}}}
	a := add(t, m, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"price_earnings","period":"FQ"},"op":"<","right":30}`)
	evaluate(t, m)
	if n := len(firedFor(m, a)); n != 1 {
		t.Errorf("P/E 26 under 30 with period FQ fired %d times; error %v", n, get(m, "error"))
	}
}
