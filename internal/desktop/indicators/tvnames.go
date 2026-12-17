package indicators

import (
	"strings"

	"tradecraft/internal/ta"
)

// TradingView's names for what the library has, read from tradingview.com signed in on 2026-12-17
// (measurements 49.2 and 49.8). The library's own names stay as they are: the browser version, the command
// line and saved state go by them and by the ids.

// titles is each indicator's name in tradingview.com's Indicators dialog, which writes them in sentence
// case ("Relative strength index"), by the library's id. One TradingView has no counterpart of has the
// library's name in the same case.
var titles = map[string]string{
	"sma": "Simple moving average", "ema": "Exponential moving average", "wma": "Weighted moving average",
	"vwma": "Volume-weighted moving average", "hma": "Hull moving average", "dema": "Double exponential moving average",
	"tema": "Triple exponential moving average", "smma": "Smoothed moving average", "alma": "Arnaud Legoux moving average",
	"lsma": "Least squares moving average", "mcginley": "McGinley dynamic",
	"macross": "Moving average crossover", "ribbon": "Moving average ribbon", "guppy": "Guppy multiple moving average",
	"vwap": "Volume-weighted average price", "avwap": "Anchored VWAP", "twap": "Time-weighted average price",
	"bb": "Bollinger Bands", "bbpb": "Bollinger Bands %b", "bbw": "Bollinger BandWidth", "bbtrend": "BBTrend",
	"kc": "Keltner channels", "donchian": "Donchian channels", "envelope": "Envelope", "atr": "Average true range",
	"stdev": "Standard deviation", "hv": "Historical volatility", "rvi": "Relative volatility index",
	"rsi": "Relative strength index", "rsibars": "RSI candle colours", "crsi": "Connors RSI", "stoch": "Stochastic",
	"stochrsi": "Stochastic RSI", "macd": "Moving average convergence divergence", "cci": "Commodity channel index",
	"willr": "Williams percent range", "fisher": "Fisher transform", "roc": "Rate of change", "mom": "Momentum",
	"mfi": "Money flow index", "cmo": "Chande momentum oscillator", "rci": "Rank correlation index", "trix": "TRIX",
	"ao": "Awesome oscillator", "uo": "Ultimate oscillator", "tsi": "True strength index",
	"smiergodic": "SMI ergodic indicator/oscillator", "ppo": "Price oscillator", "coppock": "Coppock curve",
	"kst": "Know sure thing", "dpo": "Detrended price oscillator", "elder": "Bull bear power", "bop": "Balance of power",
	"rvgi": "Relative vigor index", "dmi": "Directional movement index", "adx": "Average directional index",
	"aroon": "Aroon", "vortex": "Vortex indicator", "chop": "Choppiness index", "chopzone": "Chop zone",
	"trendstrength": "Trend strength index", "mass": "Mass index", "psar": "Parabolic SAR", "supertrend": "Supertrend",
	"vstop": "Volatility stop", "cks": "Chande Kroll stop", "ichimoku": "Ichimoku cloud", "alligator": "Williams alligator",
	"pivots": "Pivot points standard", "pdhl": "Previous day high/low", "pivotshl": "Pivot points high low",
	"zigzag": "Zigzag", "volume": "Volume", "obv": "On-balance volume", "cmf": "Chaikin money flow",
	"ad": "Accumulation/distribution", "chaikinosc": "Chaikin oscillator", "pvt": "Price-volume trend",
	"eom": "Ease of movement", "efi": "Elder's force index", "kvo": "Klinger oscillator", "volosc": "Volume oscillator",
	"netvol": "Net volume", "markov": "Markov regime (bull, bear, sideways)",
	"vpvr": "Volume profile, visible range (VPVR)", "svp": "Session volume profile (SVP)",
	"frvp": "Volume profile, fixed range / anchored (FRVP)", "patterns": "Candlestick patterns", "fractals": "Williams fractal",
}

// Title is the name the Indicators dialog lists d by: TradingView's for a library indicator, and d's own
// name for anything else, such as a custom indicator.
func Title(d ta.Def) string {
	if t, ok := titles[d.ID]; ok {
		return t
	}
	return d.Name
}

// shortNames are the short names TradingView's legend has where the library's name gives another.
var shortNames = map[string]string{"bb": "BB"}

// legendOrder is the inputs TradingView's legend and Data Window show for an indicator, in its order, where
// that isn't every input in the library's order: "RSI 14 close" without the smoothing's length, "MACD close
// 12 26 9" with the source first, "BB 20 SMA close 2" with the basis' kind, which is always SMA here, and
// "VWAP Session" with the anchor alone. A key with "=" before it is a word that is always there. One with "?"
// before it is an input TradingView's label leaves out, which is there only while it isn't the indicator's
// own value, so that two RSIs with other smoothings, or a VWAP of another source, can be told apart.
var legendOrder = map[string][]string{
	"rsi":  {"length", "source", "?maLength"},
	"macd": {"source", "fast", "slow", "signal"},
	"bb":   {"length", "=SMA", "source", "mult"},
	"vwap": {"?source", "anchor"},
}

// legendWords are TradingView's words for an input's values in those labels.
var legendWords = map[string]map[string]string{
	"vwap": {"day": "Session", "week": "Week", "month": "Month", "year": "Year"},
}

// WindowTitle is a study's head in the Data Window: the short name, then the legend's inputs in brackets
// with commas between them, as tradingview.com writes "RSI (14, close)", "MACD (close, 12, 26, 9)" and "BB
// (20, SMA, close, 2)" (measurements 49.2). What the study is built on and a timeframe that isn't the
// chart's are the last entries in the brackets (P: TradingView's weren't read). It is "" for an indicator lib
// doesn't have.
func WindowTitle(lib Lib, sp Spec, all []Spec, chartTf string) string {
	d, ok := lib.Get(sp.ID)
	if !ok {
		return ""
	}
	parts, on, tf, _ := labelParts(lib, sp, all, chartTf, map[string]bool{sp.UID: true}, true)
	if on != "" {
		parts = append(parts, on)
	}
	if tf != "" {
		parts = append(parts, tf)
	}
	if len(parts) == 0 {
		return ShortName(d)
	}
	return ShortName(d) + " (" + strings.Join(parts, ", ") + ")"
}

// outputOrder is the order TradingView's legend and Data Window have an indicator's plots in where the
// library's is another (49.2: Bollinger Bands' are Basis, Upper, Lower), and outputLabels its names for
// plots the library names otherwise (MACD's "Signal line"), by the outputs' keys.
var (
	outputOrder  = map[string][]string{"bb": {"basis", "upper", "lower"}}
	outputLabels = map[string]map[string]string{"macd": {"signal": "Signal line"}}
)

// Shown is d as the chart shows it: its outputs in TradingView's order and with TradingView's names. The
// keys, the inputs and what is computed are the library's. Shown of what it returns is the same again.
func Shown(d ta.Def) ta.Def {
	order, labels := outputOrder[d.ID], outputLabels[d.ID]
	if order == nil && labels == nil {
		return d
	}
	outs := make([]ta.Output, 0, len(d.Outputs))
	for _, key := range order {
		for _, o := range d.Outputs {
			if o.Key == key {
				outs = append(outs, o)
			}
		}
	}
	for _, o := range d.Outputs { // the rest, and all of them without an order
		at := -1
		for i := range outs {
			if outs[i].Key == o.Key {
				at = i
			}
		}
		if at < 0 {
			outs = append(outs, o)
		}
	}
	for i := range outs {
		if l, ok := labels[outs[i].Key]; ok {
			outs[i].Label = l
		}
	}
	d.Outputs = outs
	return d
}
