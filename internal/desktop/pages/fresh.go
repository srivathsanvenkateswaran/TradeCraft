package pages

import (
	"strconv"
	"strings"

	"tradecraft/internal/series"
)

// How an answer's freshness is said on screen (the data design's "Delays, gaps and how the app shows them";
// measurements 6.1, 32.1 and 32.8). The watchlist has a letter after the symbol and the legend a word in its
// status pill; both have a tooltip. Live data, one venue's live data and an answer nobody said anything about
// show nothing: TradingView's "R" for real-time is in its details only.

// FreshMark is the watchlist's data-mode letter for f, and whether there is one: "D" for a delay, a delay
// nobody has measured and end-of-day data, as TradingView's, and (P) "S" for a stand-in and "I" for prices
// that aren't an exchange's trades (indicative, a broker's own).
func FreshMark(f series.Freshness) (letter string, show bool) {
	switch f.Kind {
	case series.Delayed, series.EndOfDay, series.UnknownDelay:
		return "D", true
	case series.StandIn:
		return "S", true
	case series.Indicative, series.NotExchange:
		return "I", true
	}
	return "", false // live, live from one venue, nothing said, or a kind of a later version
}

// FreshPill is the word of the legend's data item for f, "" when it has none. "10 min delayed" and
// "Indicative data" are TradingView's (32.1); the others are ours (P).
func FreshPill(f series.Freshness) string {
	switch f.Kind {
	case series.Delayed:
		return strconv.Itoa(f.DelayMin) + " min delayed"
	case series.EndOfDay:
		return "End of day"
	case series.UnknownDelay:
		return "Delayed"
	case series.StandIn:
		return "Stand-in"
	case series.Indicative:
		return "Indicative data"
	case series.NotExchange:
		return "Not exchange data"
	}
	return ""
}

// FreshTip is the tooltip of f's mark, "" when it has none: our sentence, which says what the data is, who
// sent it and why, and whose key would make it better. A source whose terms ask for a notice where its data
// shows has it after the sentence.
func FreshTip(f series.Freshness) string {
	var what string
	switch f.Kind {
	case series.Delayed:
		what = "Delayed " + strconv.Itoa(f.DelayMin) + " minutes"
		if f.DelayMin == 1 {
			what = "Delayed 1 minute"
		}
	case series.EndOfDay:
		what = "The last close only"
	case series.UnknownDelay:
		what = "Delayed by a time nobody has measured"
	case series.StandIn:
		what = "Another instrument's prices"
	case series.Indicative:
		what = "Indicative prices"
	case series.NotExchange:
		what = "Not exchange data"
	default:
		return ""
	}
	if f.Source != "" {
		what += ", from " + f.Source
	}
	if f.Reason != "" {
		what += ": " + f.Reason
	}
	what += "."
	if f.Fix != "" {
		name := ProviderName(f.Fix)
		if name == "" {
			name = f.Fix
		}
		what += " A key from " + name + " makes it live."
	}
	if n := sourceNotices[f.Source]; n != "" {
		what += " " + n
	}
	return what
}

// QuoteTip is the tooltip of the watchlist's letter: TradingView's words for a delay of minutes that are
// known (32.8), and FreshTip's sentence for the rest.
func QuoteTip(f series.Freshness) string {
	if f.Kind == series.Delayed {
		return "Quotes are delayed by " + strconv.Itoa(f.DelayMin) + " min"
	}
	return FreshTip(f)
}

// TriedText is the sources a chart's failed load tried, each with how it went, for the chart's message:
// "Upstox (not set), Yahoo (no such symbol)".
func TriedText(tried []series.Tried) string {
	var b strings.Builder
	for i, t := range tried {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(t.Source)
		if t.Why != "" {
			b.WriteString(" (" + t.Why + ")")
		}
	}
	return b.String()
}

// providerNames is the providers' display names by id. The shell and the page can't import
// internal/providers, where they are declared (the wasm import rule), and a Freshness names its fix by id
// only; fresh_test.go holds this table to the declarations.
var providerNames = map[string]string{
	"alpaca":          "Alpaca",
	"angelone":        "Angel One",
	"binance":         "Binance",
	"binance-futures": "Binance futures",
	"binance-us":      "Binance.US",
	"binance-vision":  "Binance Vision",
	"blofin":          "BloFin",
	"bybit":           "Bybit",
	"coinbase":        "Coinbase",
	"coingecko":       "CoinGecko",
	"csv":             "CSV import",
	"deriv":           "Deriv",
	"finnhub":         "Finnhub",
	"fmp":             "FMP",
	"forexfactory":    "Forex Factory",
	"fred":            "FRED",
	"kraken":          "Kraken",
	"massive":         "Massive",
	"nasdaq":          "Nasdaq",
	"oanda":           "OANDA",
	"rss":             "News feeds",
	"sec":             "SEC EDGAR",
	"tiingo":          "Tiingo",
	"upstox":          "Upstox",
	"yahoo":           "Yahoo",
}

// ProviderName is the display name of the provider with the id, "" for one this version doesn't know.
func ProviderName(id string) string { return providerNames[id] }

// sourceNotices is what a source's terms ask the app to show where its data is, by the source's display
// name, in the words its provider declares (Declaration.Terms.Attribution; fresh_test.go holds them equal).
var sourceNotices = map[string]string{
	"FRED": "This product uses the FRED® API but is not endorsed or certified by the Federal Reserve Bank of St. Louis.",
}
