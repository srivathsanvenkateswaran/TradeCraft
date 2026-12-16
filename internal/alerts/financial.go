package alerts

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
)

// Market is what alerts ask of a source of company data: where a symbol lists, a valuation metric's values
// by report date, and the earnings rows of a calendar. internal/market's Source serves it (stage 4's PR 5),
// through an adapter, once that package is on main.
type Market interface {
	Listing(ctx context.Context, symbol string) (Listing, error)
	MetricSeries(ctx context.Context, symbol, metric, period string) ([]MetricPoint, error)
	Earnings(ctx context.Context, symbol string, from, to time.Time) ([]Earnings, error)
}

// Listing is where a symbol lists ("NASDAQ", "NYSE", "AMEX", "NSE") and what it is ("stock", "fund", "crypto").
type Listing struct{ Exchange, Type string }

// MetricPoint is a metric's value from Time, the date it was reported (UTC seconds).
type MetricPoint struct {
	Time  int64
	Value float64
}

// Earnings is one company's earnings report: the estimates, and the actual figures once published.
type Earnings struct {
	Time                                                   time.Time
	EPSActual, EPSEstimate, RevenueActual, RevenueEstimate *float64
}

// UseMarket says where financial operands and earnings alerts read their figures. Without one they are
// refused.
func (m *Manager) UseMarket(s Market) {
	m.mu.Lock()
	m.market = s
	m.mu.Unlock()
}

// Valuation is the metrics a financial operand can name (from TradingView's help pages, section 34.3): the
// eleven valuation and size metrics, by internal/market's ids (P until PR 5's ids are on main).
var Valuation = []string{"market_cap", "price_earnings", "price_earnings_growth", "price_book", "price_tangible_book",
	"price_sales", "price_cash_flow", "price_free_cash_flow", "dividend_yield", "buyback_yield", "earnings_yield"}

var valuationNames = map[string]string{
	"market_cap": "Market cap", "price_earnings": "P/E", "price_earnings_growth": "PEG", "price_book": "P/B",
	"price_tangible_book": "Price to tangible book", "price_sales": "P/S", "price_cash_flow": "Price to cash flow",
	"price_free_cash_flow": "Price to free cash flow", "dividend_yield": "Dividend yield %",
	"buyback_yield": "Buyback yield %", "earnings_yield": "Earnings yield %",
}

// derived are the valuation figures worked out on each bar from the trailing earnings per share that the
// market serves ("earnings_per_share_diluted", TradingView's id): P/E is the close over it, and the earnings
// yield it over the close, in percent. No P/E is given where the earnings are 0 or less, as TradingView shows
// none there.
var derived = []string{"price_earnings", "earnings_yield"}

// epsMetric is the market's id of the diluted earnings per share.
const epsMetric = "earnings_per_share_diluted"

// periods are the periods a financial operand can be for.
var periods = []string{"FQ", "FY", "TTM"}

func validFinancial(v any) error {
	id, _ := backtest.Prop(v, "financial").(string)
	if !slices.Contains(Valuation, id) {
		return bad("An alert on a financial figure takes one of the valuation metrics (%s), and %q isn't one: statement lines take no alert, and EPS and revenue have an earnings alert of their own", strings.Join(Valuation, ", "), backtest.String(backtest.Prop(v, "financial")))
	}
	if p, _ := backtest.Prop(v, "period").(string); !slices.Contains(periods, p) {
		return bad("A financial figure's period is FQ, FY or TTM")
	}
	return nil
}

// usesFinancial is whether an alert has a financial operand, and figure whether it is an earnings alert.
func usesFinancial(a *backtest.Object) (financial, figure bool) {
	for _, c := range ConditionsOf(a) {
		if backtest.IsNullish(c) {
			continue
		}
		if backtest.Prop(c, "figure") != backtest.Undefined {
			figure = true
		}
		for _, side := range []string{"left", "right", "right2"} {
			if kind(backtest.Prop(c, side)) == "financial" {
				financial = true
			}
		}
	}
	return financial, figure
}

// usExchanges are where an earnings alert's symbol can list (from TradingView's help pages, section 34.3).
var usExchanges = []string{"NYSE", "NASDAQ", "AMEX"}

// checkListing refuses a financial operand on a symbol that isn't a stock, and an earnings alert on one that
// doesn't list on NYSE, NASDAQ or AMEX, by asking the market where it lists. Call without m.mu.
func (m *Manager) checkListing(a *backtest.Object) error {
	financial, figure := usesFinancial(a)
	if !financial && !figure {
		return nil
	}
	m.mu.Lock()
	mk := m.market
	m.mu.Unlock()
	if mk == nil {
		return bad("Alerts on financial figures and earnings need company data, and TradeCraft has no source of it here")
	}
	// A figure the market doesn't give is refused here; an alert saved before keeps it, with the reason as its
	// error at each check.
	if sv, ok := mk.(interface{ Serves(string) bool }); ok {
		for _, id := range financialIDs(a) {
			if !sv.Serves(id) {
				return bad("%s", errUnserved(id).Error())
			}
		}
	}
	symbol := backtest.String(backtest.Prop(a, "symbol"))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	l, err := mk.Listing(ctx, symbol)
	if err != nil {
		return bad("Couldn't find where %s lists, which an alert on its financial figures needs: %v", symbol, err)
	}
	if financial && l.Type != "stock" {
		what := l.Type
		if what == "" {
			what = "not a stock"
		}
		return bad("Alerts on financial figures are for stocks only, and %s is %s", symbol, what)
	}
	if figure && !slices.Contains(usExchanges, strings.ToUpper(l.Exchange)) {
		return bad("Earnings alerts are for symbols on NYSE, NASDAQ and AMEX, and %s lists on %s", symbol, orValue(l.Exchange, "an exchange that isn't known"))
	}
	return nil
}

// figures and whens are an earnings condition's figure and when.
var (
	figures = []string{"eps", "revenue"}
	whens   = []string{"published", "beats", "misses", "greater", "less"}
)

// validFigure refuses an earnings condition that can't be checked. conds is all of the alert's conditions.
func validFigure(a *backtest.Object, c any, conds []any) error {
	if f, _ := backtest.Prop(c, "figure").(string); !slices.Contains(figures, f) {
		return bad(`An earnings alert's figure is "eps" or "revenue"`)
	}
	w, _ := backtest.Prop(c, "when").(string)
	if !slices.Contains(whens, w) {
		return bad("An earnings alert's when is one of %s", strings.Join(whens, ", "))
	}
	if w != "published" {
		if v, ok := backtest.Prop(c, "value").(float64); !ok || math.IsNaN(v) {
			return bad("An earnings alert's %s needs a value", w)
		}
	}
	if len(conds) != 1 {
		return bad("An earnings alert has its condition alone: it can't be one of several")
	}
	if backtest.Truthy(backtest.Prop(a, "watchlist")) {
		return bad("An earnings alert is on one symbol, not on a watchlist")
	}
	if e := backtest.Prop(a, "expires"); e != backtest.Undefined && e != nil && e != "nextReport" {
		return bad(`An earnings alert expires at the Next report ("nextReport") or never (null)`)
	}
	return nil
}

var whenWords = map[string]string{"published": "Published", "beats": "Beats estimates by", "misses": "Misses estimates by", "greater": "Greater Than", "less": "Less Than"}

func describeFigure(c any) string {
	f := "EPS"
	if backtest.Prop(c, "figure") == "revenue" {
		f = "Revenue"
	}
	w := backtest.String(backtest.Prop(c, "when"))
	text := f + " " + orValue(whenWords[w], w).(string)
	switch w {
	case "beats", "misses":
		text += " " + backtest.String(backtest.Prop(c, "value")) + " %"
	case "greater", "less":
		text += " " + backtest.String(backtest.Prop(c, "value"))
	}
	return text
}

// isEarnings is whether a is an earnings alert.
func isEarnings(a *backtest.Object) bool {
	_, figure := usesFinancial(a)
	return figure
}

// earningsHit is whether report r fires condition c, and the published figure. ok is false when r has no
// actual figure yet.
func earningsHit(c any, r Earnings) (hit bool, actual float64, ok bool) {
	act, est := r.EPSActual, r.EPSEstimate
	if backtest.Prop(c, "figure") == "revenue" {
		act, est = r.RevenueActual, r.RevenueEstimate
	}
	if act == nil {
		return false, 0, false
	}
	v := backtest.Num(backtest.Prop(c, "value"))
	diff := func() float64 {
		if est == nil || *est == 0 {
			return math.NaN()
		}
		return (*act - *est) / math.Abs(*est) * 100
	}
	switch backtest.Prop(c, "when") {
	case "published":
		hit = true
	case "beats":
		hit = diff() >= v
	case "misses":
		hit = -diff() >= v
	case "greater":
		hit = *act > v
	case "less":
		hit = *act < v
	}
	return hit, *act, true
}

// checkEarnings checks the earnings alerts against the reports published since each was made: one fires
// once on a report, and one that expires at the next report is turned off after it. Call without m.mu.
func (m *Manager) checkEarnings(ctx context.Context) {
	m.mu.Lock()
	mk := m.market
	var list []*backtest.Object
	for _, a := range m.alerts {
		if backtest.Truthy(backtest.Prop(a, "active")) && isEarnings(a) {
			list = append(list, a)
		}
	}
	m.mu.Unlock()
	if mk == nil {
		return
	}
	for _, a := range list {
		m.mu.Lock()
		symbol := backtest.String(backtest.Prop(a, "symbol"))
		from, _ := time.Parse(time.RFC3339Nano, backtest.String(backtest.Prop(a, "createdAt")))
		m.mu.Unlock()
		now := m.now()
		rows, err := mk.Earnings(ctx, symbol, from, now)
		if ctx.Err() != nil {
			return // stopping: what wasn't asked isn't an error of the alert
		}
		m.mu.Lock()
		if !backtest.Truthy(backtest.Prop(a, "active")) || !slices.Contains(m.alerts, a) {
			m.mu.Unlock()
			continue
		}
		if err != nil {
			setError(a, err)
			m.mu.Unlock()
			continue
		}
		setError(a, nil)
		sort.Slice(rows, func(i, j int) bool { return rows[i].Time.Before(rows[j].Time) })
		c := ConditionsOf(a)[0]
		last, seen := lastFired(a, false, symbol)
		for _, r := range rows {
			hit, actual, published := earningsHit(c, r)
			t := float64(r.Time.Unix())
			if !published || seen && t <= last {
				continue
			}
			a.Set("lastBar", t)
			if hit {
				m.fireFresh(a, series.Candle{Time: r.Time.Unix(), Close: actual}, symbol, series.Freshness{})
			}
			if backtest.Prop(a, "expires") == "nextReport" && backtest.Truthy(backtest.Prop(a, "active")) {
				m.stopLocked(a, "expired", "Earnings alert turned off: "+symbol+" published the report it was for")
			}
			m.save()
			break // one report a check
		}
		m.mu.Unlock()
	}
}

// metricSeries is a valuation metric's values for symbol, kept for metricFor between checks.
func (m *Manager) metricSeries(ctx context.Context, symbol, metric, period string) ([]MetricPoint, error) {
	m.mu.Lock()
	mk := m.market
	key := symbol + "|" + metric + "|" + period
	if c, ok := m.metrics[key]; ok && m.now().Sub(c.at) < metricFor {
		m.mu.Unlock()
		return c.points, c.err
	}
	m.mu.Unlock()
	if mk == nil {
		return nil, fmt.Errorf("TradeCraft has no source of company data here for %s", metric)
	}
	points, err := mk.MetricSeries(ctx, symbol, metric, period)
	m.mu.Lock()
	if m.metrics == nil {
		m.metrics = map[string]metricCache{}
	}
	m.metrics[key] = metricCache{points: points, err: err, at: m.now()}
	m.mu.Unlock()
	return points, err
}

// metricFor is how long a metric's values are kept: they change at a report, a few times a year.
const metricFor = time.Hour

type metricCache struct {
	points []MetricPoint
	err    error
	at     time.Time
}

// financialIDs is the metrics of a's financial operands.
func financialIDs(a *backtest.Object) []string {
	var out []string
	for _, c := range ConditionsOf(a) {
		if backtest.IsNullish(c) {
			continue
		}
		for _, side := range []string{"left", "right", "right2"} {
			if v := backtest.Prop(c, side); kind(v) == "financial" {
				out = append(out, backtest.String(backtest.Prop(v, "financial")))
			}
		}
	}
	return out
}
