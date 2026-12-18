package engine

import (
	"context"
	"fmt"
	"slices"

	"tradecraft/internal/paper"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// A currency's rate to the account's dollars comes from the free sources TradeCraft charts from: a stable
// coin's from its own dollar pair on Kraken or Coinbase (TradingView's 0.998840 for USDT at 12:30 UTC on
// 2026-12-17 sat between their two; measurements 50.6), another coin's from Coinbase's dollar pair, and a
// country's currency from its forex pair on Yahoo. A pair quoted the other way (USDJPY) is turned over.

// rateSymbols is where each currency's rate is read, in turn: the symbol and whether its price is dollars
// for one of the currency (false: the currency for one dollar).
func rateSymbols(currency string) []rateSymbol {
	switch currency {
	case "USDT", "USDC":
		return []rateSymbol{{"KRAKEN:" + currency + "USD", true, 1}, {"COINBASE:" + currency + "-USD", true, 1}}
	case "FDUSD", "BUSD", "TUSD", "USDE", "DAI", "BTC", "ETH", "BNB":
		return []rateSymbol{{"COINBASE:" + currency + "-USD", true, 1}, {"KRAKEN:" + currency + "USD", true, 1}}
	case "GBX": // pence
		return []rateSymbol{{"FX:GBPUSD", true, 100}}
	case "ZAC": // South African cents
		return []rateSymbol{{"FX:USDZAR", false, 100}}
	case "EUR", "GBP", "AUD", "NZD":
		return []rateSymbol{{"FX:" + currency + "USD", true, 1}}
	}
	if len(currency) == 3 {
		return []rateSymbol{{"FX:USD" + currency, false, 1}}
	}
	return nil
}

type rateSymbol struct {
	id      string
	direct  bool    // the price is dollars for one of the currency
	subunit float64 // how many of the currency make one of the pair's (100 pence to the pound)
}

// LoadRate is what one of currency is worth in dollars, from the last bar of its pair: the 1 minute bars,
// else the daily ones. Its Source is the pair's id.
func LoadRate(ctx context.Context, currency string) (paper.Rate, error) {
	if currency == "" || currency == paper.AccountCurrency {
		return paper.Rate{Rate: 1}, nil
	}
	pairs := rateSymbols(currency)
	if len(pairs) == 0 {
		return paper.Rate{}, fmt.Errorf("TradeCraft has no source for a %s rate", currency)
	}
	var last error
	for _, p := range pairs {
		for _, tf := range []string{"1m", "1D"} {
			c, err := providers.LoadCandles(ctx, p.id, tf, 2)
			if err != nil {
				last = err
				continue
			}
			px := lastClose(c.Candles)
			if !(px > 0) {
				last = fmt.Errorf("%s has no price", p.id)
				continue
			}
			r := px
			if !p.direct {
				r = 1 / px
			}
			return paper.Rate{Rate: r / p.subunit, Source: p.id}, nil
		}
	}
	return paper.Rate{}, fmt.Errorf("no %s rate: %w", currency, last)
}

func lastClose(bars []series.Candle) float64 {
	for _, b := range slices.Backward(bars) {
		if b.Close > 0 {
			return b.Close
		}
	}
	return 0
}
