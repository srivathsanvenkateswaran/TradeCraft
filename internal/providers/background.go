package providers

// The background fill's sources (barstore.Filler): Tiingo's and Massive's daily bars, asked at backfill
// priority, so that they wait for every chart and stop short of each budget.

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"tradecraft/internal/barstore"
	"tradecraft/internal/series"
)

// BackgroundSources is the background fill's sources whose keys are set, Tiingo first.
func BackgroundSources() []barstore.BackgroundSource {
	var out []barstore.BackgroundSource
	if hasKey("tiingo")() {
		out = append(out, tiingoFill{})
	}
	if feedConfig().polygon != nil {
		out = append(out, massiveFill{})
	}
	return out
}

// backfill is ctx for a request of the fill to source.
func backfill(ctx context.Context, source string) context.Context {
	return WithSource(WithPriority(ctx, PriorityBackfill), source)
}

type tiingoFill struct{}

func (tiingoFill) ID() string { return "tiingo" }

// Daily is Tiingo's daily bars, adjusted for the splits up to today. Tiingo has a symbol's whole history, so
// what it doesn't send before the first bar isn't there.
func (tiingoFill) Daily(ctx context.Context, symbol string, from, to int64) (barstore.DailyAnswer, error) {
	var end time.Time
	if to > 0 {
		end = time.Unix(to-1, 0) // tiingoDaily keeps the day of its end
	}
	bars, _, splits, err := tiingoDaily(backfill(ctx, "tiingo"), symbol, time.Unix(from, 0), end)
	if err != nil {
		return barstore.DailyAnswer{}, unknownOn404(err)
	}
	a := barstore.DailyAnswer{Answer: barstore.Answer{From: from, To: to, NoEnd: to <= 0, Bars: bars,
		Fresh: series.Freshness{Kind: series.EndOfDay, Source: "Tiingo"}}}
	for _, s := range splits {
		a.Splits = append(a.Splits, s.Time)
	}
	return a, nil
}

// tiingoChartSymbols is how many of Tiingo's 500 symbols a month are kept for the fills of charts and
// watchlists: a screen of many rows, or many backtests, can't spend them all.
const tiingoChartSymbols = 200

// Room is whether symbol may be asked of Tiingo for reason this month: always for a chart or a watchlist,
// and for anything else while it leaves tiingoChartSymbols of the month's symbols. A symbol counted this
// month already costs none.
func (tiingoFill) Room(symbol, reason string) bool {
	if reason == "chart" || reason == "watchlist" {
		return true
	}
	u := ActiveLimiter().Usage()
	if u == nil {
		return true
	}
	ticker := strings.ReplaceAll(strings.ToUpper(symbol), ".", "-")
	n := u.symbols("tiingo", ticker, time.Now())
	if n < u.symbols("tiingo", "", time.Now()) {
		return true // counted already
	}
	return n < 500-tiingoChartSymbols
}

// unknownOn404 is err as barstore.ErrUnknownSymbol when the source answered 404: it hasn't the symbol.
func unknownOn404(err error) error {
	if err != nil && errStatus(err) == 404 {
		return fmt.Errorf("%w: %v", barstore.ErrUnknownSymbol, err)
	}
	return err
}

type massiveFill struct{}

func (massiveFill) ID() string { return "massive" }

// Daily is Massive's daily aggregates, adjusted for splits. Its free plan reaches back two years only, so an
// answer may be cut at its old end; Massive's aggregates say nothing of splits.
func (massiveFill) Daily(ctx context.Context, symbol string, from, to int64) (barstore.DailyAnswer, error) {
	k := feedConfig().polygon
	if k == nil {
		return barstore.DailyAnswer{}, fmt.Errorf("no Massive key is set")
	}
	until := time.Now().Add(24 * time.Hour)
	if to > 0 {
		until = time.Unix(to-1, 0)
	}
	u := fmt.Sprintf("%s/v2/aggs/ticker/%s/range/1/day/%s/%s?adjusted=true&sort=asc&limit=50000", polygonURL,
		encodeURIComponent(symbol), time.Unix(from, 0).UTC().Format("2006-01-02"), until.UTC().Format("2006-01-02"))
	var j struct {
		Results []struct {
			T, O, H, L, C, V float64
		} `json:"results"`
		NextURL string `json:"next_url"`
	}
	headers := map[string]string{"Authorization": "Bearer " + k.APIKey}
	if err := getFeed(backfill(ctx, "massive"), "Polygon", u, headers, &j); err != nil {
		return barstore.DailyAnswer{}, unknownOn404(err)
	}
	a := barstore.Answer{From: from, To: to, NoEnd: to <= 0, CutOld: true, CutNew: j.NextURL != "",
		Fresh: series.Freshness{Kind: series.EndOfDay, Source: "Massive"}}
	for _, r := range j.Results {
		a.Bars = append(a.Bars, series.Candle{Time: dayOf(int64(math.Floor(r.T / 1000))), Open: r.O, High: r.H, Low: r.L, Close: r.C, Volume: r.V})
	}
	return barstore.DailyAnswer{Answer: a}, nil
}
