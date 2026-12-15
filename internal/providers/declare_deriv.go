package providers

import (
	"time"

	"tradecraft/internal/series"
)

// Deriv's public socket (deriv.go): synthetic indices and Deriv's own forex, metals and OTC indices. Its
// dial stays in deriv.go; this file only declares it.

func init() {
	Register(&source{
		id: "deriv",
		declare: func(Plan) Declaration {
			return Declaration{
				Name:        "Deriv",
				Serves:      []Capability{{Class: Synthetic, Kind: Bars, Fresh: live}, {Class: Synthetic, Kind: Catalogue}},
				Limits:      []Limit{{Per: time.Second, N: 5}}, // (P): not checked
				Interactive: true,
				Rank:        10,
			}
		},
		bars: func(a barsAsk) []link {
			t := a.s.Ticker
			return []link{{name: "Deriv", noEnd: true, fn: func() ([]series.Candle, error) {
				return derivCandles(a.ctx, t, a.tf, a.limit)
			}}}
		},
	})
}
