package series

import (
	"bytes"
	"math"
	"strconv"
	"strings"
)

// maxDecimals is the most that a price of a market has. One with more was worked out, as an exchange rate from
// another, or went through arithmetic on the way here.
const maxDecimals = 8

// Decimals is how many decimals the prices of symbol have: its market's MarketDecimals at the last close, or as many
// as write all but a few of the last bars' prices. The sources don't give the size of a price's steps. A few bars have
// at least 2. ok is false when neither says: there are no bars, or their prices aren't a market's.
func Decimals(symbol string, bars []Candle) (n int, ok bool) {
	last := math.NaN()
	for i := len(bars) - 1; i >= 0 && !(math.Abs(last) <= math.MaxFloat64); i-- {
		last = bars[i].Close
	}
	if n, ok := MarketDecimals(symbol, last); ok {
		return n, true
	}
	const enough, look = 20, 300
	bars = bars[max(0, len(bars)-look):]
	least := 0
	if len(bars) < enough { // which can all have round prices
		least = 2
	}
	if len(bars) == 0 {
		return 0, false
	}
	var with [maxDecimals + 2]int // prices by their decimals, the last one for more than maxDecimals
	all := 0
	for i := range bars {
		for _, p := range [4]float64{bars[i].Open, bars[i].High, bars[i].Low, bars[i].Close} {
			if !math.IsNaN(p) && !math.IsInf(p, 0) {
				with[min(decimalsOf(p), maxDecimals+1)]++
				all++
			}
		}
	}
	// A market with steps of 0.01 has a price with two decimals nine times in ten, so a fiftieth isn't a step.
	more := all
	for n = range maxDecimals + 1 {
		if more -= with[n]; more*50 <= all {
			return max(n, least), all > 0
		}
	}
	return 0, false
}

// decimalsOf is how many decimals p was written with. A source that keeps prices as float32 gives 353.3 as
// 353.29998779296875, which is 353.3 as a float32 too. With more than 4 decimals such a number is at the end of what
// a float32 can hold, and then it has none that can be counted.
func decimalsOf(p float64) int {
	bits := 64
	if float64(float32(p)) == p {
		bits = 32
	}
	var buf [32]byte
	s := strconv.AppendFloat(buf[:0], p, 'f', -1, bits)
	n := len(s) - 1 - bytes.IndexByte(s, '.')
	switch {
	case n == len(s): // no point
		return 0
	case bits == 32 && n > 4:
		return maxDecimals + 1
	}
	return n
}

// MarketDecimals is how many decimals a price of symbol has by its market's rule, as tradingview.com writes it
// (measurements file, section 29.1). The prices themselves don't say it for a share: American ones are also traded at
// parts of a cent, which the sources report. ok is false for a market without a rule here, and without a price where
// the rule needs one.
func MarketDecimals(symbol string, price float64) (n int, ok bool) {
	if n, ok := forexDecimals(symbol); ok {
		return n, true
	}
	ticker, yahoo := strings.CutPrefix(symbol, "YAHOO:")
	// One share has two names, NSE:TCS and YAHOO:TCS.NS. The NSE's indices have no rule, under either.
	nse := yahoo && strings.HasSuffix(ticker, ".NS") || strings.HasPrefix(symbol, "NSE:") && !strings.Contains(symbol, "NIFTY")
	switch {
	case yahoo && strings.HasSuffix(ticker, ".BO"), strings.HasPrefix(symbol, "BSE:"): // Bombay, in steps of 0.05
		return 2, true
	case math.IsNaN(price) || math.IsInf(price, 0):
		return 0, false
	case strings.HasPrefix(symbol, "US:"): // in cents from a dollar on
		if price < 1 {
			return 4, true
		}
		return 2, true
	case nse && price < 1000: // the National Stock Exchange of India, whose steps grow with the price
		return 2, true
	case nse && price < 10000:
		return 1, true
	case nse:
		return 0, true
	}
	return 0, false
}

// forexDecimals is how many decimals an exchange rate (FX:EURUSD) has, as a rule of that market: 5, or 3 when it
// is in yen. ok is false for other symbols, also for the metals and the oil that FX: has.
func forexDecimals(symbol string) (n int, ok bool) {
	pair, ok := strings.CutPrefix(symbol, "FX:")
	if !ok || len(pair) != 6 || !currencies[pair[:3]] || !currencies[pair[3:]] {
		return 0, false
	}
	if pair[3:] == "JPY" {
		return 3, true
	}
	return 5, true
}

var currencies = func() map[string]bool {
	m := map[string]bool{}
	for _, c := range strings.Fields("USD EUR GBP JPY CHF AUD NZD CAD SEK NOK DKK PLN CZK HUF TRY ZAR MXN SGD HKD CNH CNY INR KRW BRL ILS THB") {
		m[c] = true
	}
	return m
}()
