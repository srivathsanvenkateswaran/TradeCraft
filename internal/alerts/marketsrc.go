package alerts

import (
	"context"
	"fmt"
	"slices"
	"time"

	"tradecraft/internal/market"
)

// FromMarket is s, the app's market data (internal/market), as the alerts' Market. A symbol's listing is its
// Details; a metric's values are its MetricSeries, and a series with nothing in it for the symbol is an error
// that says why; the earnings reports are the rows of the earnings calendar.
func FromMarket(s market.Source) Market { return marketSource{s} }

type marketSource struct{ s market.Source }

func (m marketSource) Listing(ctx context.Context, symbol string) (Listing, error) {
	d, err := m.s.Details(ctx, symbol)
	if err != nil {
		return Listing{}, err
	}
	return Listing{Exchange: d.Exchange, Type: d.Type}, nil
}

func (m marketSource) MetricSeries(ctx context.Context, symbol, metric, period string) ([]MetricPoint, error) {
	if !m.Serves(metric) {
		return nil, errUnserved(metric)
	}
	ms, err := m.s.MetricSeries(ctx, symbol, metric, period)
	if err != nil {
		return nil, err
	}
	if ms.Missing != nil {
		return nil, fmt.Errorf("%s has no %s here: %s", symbol, metric, ms.Missing.Why)
	}
	out := make([]MetricPoint, len(ms.Points))
	for i, p := range ms.Points {
		out[i] = MetricPoint{Time: p.Time, Value: p.Value}
	}
	return out, nil
}

func (m marketSource) Earnings(ctx context.Context, symbol string, from, to time.Time) ([]Earnings, error) {
	page, err := m.s.Calendar(ctx, market.CalendarQuery{Kind: market.EarningsCalendar, From: from, To: to, Symbols: []string{symbol}})
	if err != nil {
		return nil, err
	}
	out := make([]Earnings, 0, len(page.Rows))
	for _, r := range page.Rows {
		out = append(out, Earnings{Time: r.Time, EPSActual: r.EPSActual, EPSEstimate: r.EPSEstimate, RevenueActual: r.RevenueActual, RevenueEstimate: r.RevenueEstimate})
	}
	return out, nil
}

// Serves is whether the market gives metric: of the valuation figures, those worked out from its EPS.
func (m marketSource) Serves(metric string) bool {
	return !slices.Contains(Valuation, metric) || slices.Contains(derived, metric)
}

// errUnserved is why an alert can't have metric.
func errUnserved(metric string) error {
	return fmt.Errorf("TradeCraft's company data has no %s yet: of the valuation figures it has P/E and earnings yield, worked out from the diluted EPS that SEC EDGAR files", valuationNames[metric])
}
