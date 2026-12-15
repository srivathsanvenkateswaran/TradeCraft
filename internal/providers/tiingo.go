package providers

// Tiingo, with the user's free key: decades of daily bars for US stocks and ETFs, with their dividends and
// splits. Its quota (50 requests an hour, 500 symbols a month) is too small for a chart on screen, so it
// fills the store in the background only.

import (
	"context"
	"slices"
	"strings"
	"time"

	"tradecraft/internal/series"
)

const tiingoURL = "https://api.tiingo.com"

func init() {
	Register(&source{
		id: "tiingo",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Tiingo",
				Serves: []Capability{{Class: USStock, Kind: Bars, Tf: "daily", Fresh: series.Freshness{Kind: series.EndOfDay}},
					{Class: USStock, Kind: Actions, Rank: 30}},
				// 50 an hour, a burst and what comes after it together.
				Limits: []Limit{
					{Per: time.Hour, N: 40, Burst: 10, PerKey: true},
					{Per: 24 * time.Hour, N: 1000, PerKey: true, Budget: true},
					{Per: 30 * 24 * time.Hour, N: 500, PerKey: true, Budget: true, Symbols: true},
					{Per: 30 * 24 * time.Hour, N: 1_000_000_000, PerKey: true, Budget: true, Bytes: true},
				},
				Terms:  Terms{PersonalOnly: true},
				Rank:   60,
				Hosts:  []string{"api.tiingo.com"},
				SignUp: "https://www.tiingo.com/account/api/token",
				Adds:   "30 years of daily bars for US stocks and ETFs, filled in the background",
			}
		},
		fields: []KeyField{{Name: "token", Label: "API token", Secret: true}},
		keySet: hasKey("tiingo"),
		probe: func(ctx context.Context) error {
			return tiingo(ctx, nil, "/api/test")
		},
	})
}

func tiingo(ctx context.Context, out any, path string) error {
	return askNew(ctx, keyAsk{id: "tiingo", name: "Tiingo", url: tiingoURL + path,
		headers: map[string]string{"Authorization": "Token " + keyOf("tiingo", "token")}}, out)
}

// tiingoDaily is ticker's daily bars between two days, adjusted for splits and not for dividends, with both. It asks
// up to today whatever to is: a split after to changes the bars before it.
func tiingoDaily(ctx context.Context, ticker string, from, to time.Time) ([]series.Candle, []Dividend, []Split, error) {
	var rows []struct {
		Date                           time.Time
		Open, High, Low, Close, Volume float64
		DivCash, SplitFactor           float64
	}
	ticker = strings.ReplaceAll(strings.ToUpper(ticker), ".", "-") // BRK.B is BRK-B there
	path := "/tiingo/daily/" + encodeURIComponent(ticker) + "/prices?" + queryOf("startDate", ymdOf(from), "format", "json")
	if err := tiingo(withSymbol(ctx, ticker), &rows, path); err != nil {
		return nil, nil, nil, err
	}
	bars := make([]series.Candle, len(rows))
	var divs []Dividend
	var splits []Split
	// From the newest back: a split's own day trades at the new price, the days before it at the old one.
	f := 1.0
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		t := dayOf(r.Date.Unix())
		bars[i] = series.Candle{Time: t, Open: r.Open / f, High: r.High / f, Low: r.Low / f, Close: r.Close / f, Volume: r.Volume * f}
		if r.DivCash != 0 {
			divs = append(divs, Dividend{Time: t, Amount: r.DivCash / f})
		}
		if r.SplitFactor != 0 && r.SplitFactor != 1 {
			splits = append(splits, Split{Time: t, Ratio: r.SplitFactor})
			f *= r.SplitFactor
		}
	}
	if !to.IsZero() {
		after := func(t int64) bool { return t > dayOf(to.Unix()) }
		for len(bars) > 0 && after(bars[len(bars)-1].Time) {
			bars = bars[:len(bars)-1]
		}
		divs = slices.DeleteFunc(divs, func(d Dividend) bool { return after(d.Time) })
		splits = slices.DeleteFunc(splits, func(s Split) bool { return after(s.Time) })
	}
	slices.Reverse(divs)
	slices.Reverse(splits)
	return bars, divs, splits, nil
}
