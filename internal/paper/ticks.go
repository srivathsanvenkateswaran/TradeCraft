package paper

import (
	"slices"
	"strings"
)

// tickSizes are the futures contracts' least price steps by root, as the exchanges list them and
// TradingView's ticket steps them: ES moves in quarters, YM in whole points, the bonds in 32nds.
var tickSizes = map[string]float64{
	"ES": 0.25, "MES": 0.25, "NQ": 0.25, "MNQ": 0.25, "YM": 1, "MYM": 1, "RTY": 0.1, "M2K": 0.1,
	"CL": 0.01, "MCL": 0.01, "QM": 0.025, "NG": 0.001, "QG": 0.005, "RB": 0.0001, "HO": 0.0001,
	"GC": 0.1, "MGC": 0.1, "SI": 0.005, "SIL": 0.005, "HG": 0.0005, "PL": 0.1, "PA": 0.5,
	"ZB": 1.0 / 32, "ZN": 1.0 / 64, "ZF": 1.0 / 128, "ZT": 1.0 / 256, "UB": 1.0 / 32,
	"ZC": 0.25, "ZS": 0.25, "ZW": 0.25, "ZL": 0.01, "ZM": 0.1, "LE": 0.025, "HE": 0.025, "GF": 0.025,
	"6E": 0.00005, "6J": 0.0000005, "6B": 0.0001, "6A": 0.00005, "6C": 0.00005, "6S": 0.00005,
	"BTC": 5, "MBT": 5, "ETH": 0.5, "MET": 0.5,
}

// futuresExchanges are the exchanges whose symbols are futures contracts.
var futuresExchanges = []string{"CME", "CME_MINI", "CBOT", "CBOT_MINI", "NYMEX", "COMEX"}

// TickOf is symbol's least price step where it is known apart from its decimals: a futures contract's, by
// its root (CME_MINI:ES1! and Yahoo's ES=F step 0.25). It is 0 for any other symbol, whose step is the last
// decimal its prices are written with.
func TickOf(symbol string) float64 {
	ex, ticker, ok := strings.Cut(symbol, ":")
	if !ok {
		return 0
	}
	ticker = strings.ToUpper(ticker)
	if !slices.Contains(futuresExchanges, ex) && !(ex == "YAHOO" && strings.HasSuffix(ticker, "=F")) {
		return 0
	}
	return tickSizes[futuresRoot(ticker)]
}
