package ta

import (
	"errors"
	"math"
	"strconv"

	"tradecraft/internal/series"
)

// ---------- metadata helpers (the JS src, len, line and hist) ----------

func fp(v float64) *float64 { return &v }

func srcIn(def string) Input {
	return Input{Key: "source", Label: "Source", Type: "source", Default: def}
}

func lenIn(def float64, label string) Input {
	if label == "" {
		label = "Length"
	}
	return Input{Key: "length", Label: label, Type: "int", Default: def, Min: fp(1)}
}

func intIn(key, label string, def float64) Input {
	return Input{Key: key, Label: label, Type: "int", Default: def}
}

func intMin(key, label string, def, min float64) Input {
	return Input{Key: key, Label: label, Type: "int", Default: def, Min: fp(min)}
}

func floatIn(key, label string, def float64) Input {
	return Input{Key: key, Label: label, Type: "float", Default: def}
}

func selIn(key, label string, options []string, def string) Input {
	return Input{Key: key, Label: label, Type: "select", Options: options, Default: def}
}

func timeIn(key, label string) Input {
	return Input{Key: key, Label: label, Type: "time", Default: 0.0}
}

func line(key, label, color string) Output {
	return Output{Key: key, Label: label, Kind: "line", Color: color}
}

func lineW(key, label, color string, width int) Output {
	o := line(key, label, color)
	o.LineWidth = width
	return o
}

func hist(key, label, color string) Output {
	return Output{Key: key, Label: label, Kind: "histogram", Color: color}
}

const maColor = "#2962ff"

// guppy: six fast EMAs in shades of cyan, six slow ones in shades of red.
var guppy = []struct {
	n     int
	color string
}{
	{3, "#80deea"}, {5, "#4dd0e1"}, {8, "#26c6da"}, {10, "#00bcd4"}, {12, "#00acc1"}, {15, "#0097a7"},
	{30, "#ef9a9a"}, {35, "#e57373"}, {40, "#ef5350"}, {45, "#e53935"}, {50, "#d32f2f"}, {60, "#b71c1c"},
}

func value(s []float64) (*Result, error) { return NewResult().Set("value", s), nil }

// mapf applies f to every value of s, in a new slice.
func mapf(s []float64, f func(i int, v float64) float64) []float64 {
	out := make([]float64, len(s))
	for i, v := range s {
		out[i] = f(i, v)
	}
	return out
}

// barsf builds a series from the bars.
func barsf(bars []series.Candle, f func(i int, b series.Candle) float64) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		out[i] = f(i, b)
	}
	return out
}

func maDef(id, name string, fn func(s []float64, n int, p Params, bars []series.Candle) []float64, extra ...Input) Def {
	// The lengths TradingView's help pages give; 20 where they give none.
	l := 20.0
	switch id {
	case "sma", "ema", "alma", "smma":
		l = 9
	case "lsma":
		l = 25
	}
	return Def{
		ID: id, Name: name, Group: "Moving averages", Overlay: true,
		Inputs:  append([]Input{lenIn(l, ""), srcIn("close")}, extra...),
		Outputs: []Output{line("value", name, maColor)},
		Calc: func(bars []series.Candle, p Params) (*Result, error) {
			return value(fn(Source(bars, p.String("source")), p.Int("length"), p, bars))
		},
	}
}

// fisherOf is the Fisher Transform of the middle of the bars over n of them.
func fisherOf(bars []series.Candle, n int) []float64 {
	h2 := Source(bars, "hl2")
	hi, lo := Highest(h2, n), Lowest(h2, n)
	fisher := nans(len(bars))
	val, fish := 0.0, 0.0
	for i := n - 1; i < len(bars); i++ {
		// A flat window counts as 0 on the 0..1 scale. (Before bar 0 JS compares undefined with
		// undefined, which is a flat window too.)
		ratio := 0.0
		if i >= 0 && hi[i] != lo[i] {
			ratio = (h2[i] - lo[i]) / (hi[i] - lo[i])
		}
		// TradingView snaps anything past 0.99 to 0.999 rather than clamping it.
		v := float64(0.66*(ratio-0.5)) + float64(0.67*val)
		switch {
		case v > 0.99:
			val = 0.999
		case v < -0.99:
			val = -0.999
		default:
			val = v
		}
		fish = float64(0.5*math.Log((1+val)/(1-val))) + float64(0.5*fish)
		if i >= 0 {
			fisher[i] = fish
		}
	}
	return fisher
}

// maTypes are the averages TradingView's ribbon offers for each of its lines.
var maTypes = []string{"SMA", "EMA", "SMMA (RMA)", "WMA", "VWMA"}

// maOf is the average typ, one of maTypes, of the source src over n bars; SMA for anything else.
func maOf(bars []series.Candle, src, typ string, n int) []float64 {
	s := Source(bars, src)
	switch typ {
	case "EMA":
		return EMA(s, n)
	case "SMMA (RMA)":
		return RMA(s, n)
	case "WMA":
		return WMA(s, n)
	case "VWMA":
		return VWMA(s, Source(bars, "volume"), n)
	}
	return SMA(s, n)
}

// adOf is the Accumulation/Distribution line.
func adOf(bars []series.Candle) []float64 {
	return cum(barsf(bars, func(_ int, b series.Candle) float64 { return closeLocation(b) }))
}

// closeLocation is where the close sits in the bar's range, -1..1, times the volume.
func closeLocation(b series.Candle) float64 {
	if b.High == b.Low {
		return 0
	}
	return ((2*b.Close - b.Low - b.High) / (b.High - b.Low)) * orZero(b.Volume)
}

// builtinCount is how many built-ins there are; Unregister never removes them.
var builtinCount int

func builtins() []Def {
	d := []Def{
		maDef("sma", "Moving Average (SMA)", func(s []float64, n int, _ Params, _ []series.Candle) []float64 { return SMA(s, n) }),
		maDef("ema", "Exponential Moving Average (EMA)", func(s []float64, n int, _ Params, _ []series.Candle) []float64 { return EMA(s, n) }),
		maDef("wma", "Weighted Moving Average (WMA)", func(s []float64, n int, _ Params, _ []series.Candle) []float64 { return WMA(s, n) }),
		maDef("vwma", "Volume Weighted Moving Average (VWMA)", func(s []float64, n int, _ Params, bars []series.Candle) []float64 {
			return VWMA(s, Source(bars, "volume"), n)
		}),
		maDef("hma", "Hull Moving Average (HMA)", func(s []float64, n int, _ Params, _ []series.Candle) []float64 { return HMA(s, n) }),
		maDef("dema", "Double EMA (DEMA)", func(s []float64, n int, _ Params, _ []series.Candle) []float64 { return DEMA(s, n) }),
		maDef("tema", "Triple EMA (TEMA)", func(s []float64, n int, _ Params, _ []series.Candle) []float64 { return TEMA(s, n) }),
		maDef("smma", "Smoothed Moving Average (SMMA / RMA)", func(s []float64, n int, _ Params, _ []series.Candle) []float64 { return RMA(s, n) }),
		maDef("alma", "Arnaud Legoux Moving Average (ALMA)", func(s []float64, n int, p Params, _ []series.Candle) []float64 {
			return ALMA(s, n, p.Float("offset"), p.Float("sigma"))
		}, floatIn("offset", "Offset", 0.85), floatIn("sigma", "Sigma", 6)),
		maDef("lsma", "Least Squares Moving Average (LSMA)", func(s []float64, n int, _ Params, _ []series.Candle) []float64 { return LinReg(s, n, 0) }),
		{
			ID: "mcginley", Name: "McGinley Dynamic", Group: "Moving averages", Overlay: true,
			Inputs:  []Input{lenIn(14, ""), srcIn("close")},
			Outputs: []Output{line("value", "McGinley Dynamic", maColor)},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				// Starts on the first EMA, then chases price faster when price runs away from it.
				s := Source(bars, p.String("source"))
				e := EMA(s, p.Int("length"))
				l := float64(p.Int("length"))
				prev := nan
				return value(mapf(s, func(i int, v float64) float64 {
					if isNum(prev) {
						prev = prev + (v-prev)/(l*math.Pow(v/prev, 4))
					} else {
						prev = e[i]
					}
					return prev
				}))
			},
		},
		{
			ID: "macross", Name: "MA Cross", Group: "Moving averages", Overlay: true,
			Inputs: []Input{
				intMin("fast", "Fast length", 9, 1),
				intMin("slow", "Slow length", 21, 1),
				selIn("type", "Type", []string{"SMA", "EMA"}, "SMA"),
				srcIn("close"),
			},
			Outputs: []Output{line("fast", "Fast", "#2962ff"), line("slow", "Slow", "#ff6d00")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				s := Source(bars, p.String("source"))
				f := SMA
				if p.String("type") == "EMA" {
					f = EMA
				}
				fast, slow := f(s, p.Int("fast")), f(s, p.Int("slow"))
				up, dn := Crossover(fast, slow), Crossunder(fast, slow)
				r := NewResult().Set("fast", fast).Set("slow", slow)
				r.Markers = []Marker{}
				for i, b := range bars {
					if up[i] {
						r.Markers = append(r.Markers, Marker{Time: b.Time, Position: "belowBar", Shape: "arrowUp", Color: "#26a69a", Text: "Cross up"})
					}
					if dn[i] {
						r.Markers = append(r.Markers, Marker{Time: b.Time, Position: "aboveBar", Shape: "arrowDown", Color: "#ef5350", Text: "Cross down"})
					}
				}
				return r, nil
			},
		},
		{
			ID: "ribbon", Name: "Moving Average Ribbon", Group: "Moving averages", Overlay: true,
			Inputs: []Input{
				srcIn("close"),
				selIn("type1", "MA 20 type", maTypes, "SMA"), selIn("type2", "MA 50 type", maTypes, "SMA"),
				selIn("type3", "MA 100 type", maTypes, "SMA"), selIn("type4", "MA 200 type", maTypes, "SMA"),
			},
			Outputs: []Output{
				line("m20", "MA 20", "#f6c309"), line("m50", "MA 50", "#fb9800"),
				line("m100", "MA 100", "#fb6500"), line("m200", "MA 200", "#f60c0c"),
			},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				ma := func(typ string, n int) []float64 { return maOf(bars, p.String("source"), p.String(typ), n) }
				return NewResult().Set("m20", ma("type1", 20)).Set("m50", ma("type2", 50)).
					Set("m100", ma("type3", 100)).Set("m200", ma("type4", 200)), nil
			},
		},
		guppyDef(),
		{
			ID: "vwap", Name: "Volume Weighted Average Price (VWAP)", Group: "Volume", Overlay: true,
			Inputs: []Input{
				srcIn("hlc3"),
				selIn("anchor", "Anchor", []string{"day", "week", "month", "year"}, "day"),
			},
			Outputs: []Output{lineW("value", "VWAP", "#2962ff", 2)},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				s := Source(bars, p.String("source"))
				anchor := p.String("anchor")
				if anchor == "" {
					anchor = "day"
				}
				days := daysOf(bars, p.On())
				var key int64
				haveKey, start := false, 0
				pv, v := 0.0, 0.0
				breaks := make([]bool, len(bars))
				val := barsf(bars, func(i int, b series.Candle) float64 {
					k := days.period(b.Time, anchor)
					if !haveKey || k != key {
						breaks[i] = sessionBreak(haveKey, start, i) // new session: don't join it to yesterday's line
						key, haveKey, start = k, true, i
						pv, v = 0, 0
					}
					vol := orZero(b.Volume)
					pv += float64(s[i] * vol)
					v += vol
					if v != 0 && isNum(v) {
						return pv / v
					}
					return s[i]
				})
				r := NewResult().Set("value", val)
				r.Breaks = breaks
				return r, nil
			},
		},
		{
			// VWAP from a bar you pick instead of each session's start. Bands are volume-weighted standard
			// deviations around it.
			ID: "avwap", Name: "Anchored VWAP", Group: "Volume", Overlay: true,
			Inputs: []Input{
				timeIn("anchor", "Anchor"),
				srcIn("hlc3"),
				floatIn("band1", "Band 1 (StdDev, 0 = off)", 1),
				floatIn("band2", "Band 2 (StdDev, 0 = off)", 2),
			},
			Outputs: []Output{
				lineW("value", "Anchored VWAP", "#ff9800", 2),
				line("upper1", "Upper band 1", "#26a69a"), line("lower1", "Lower band 1", "#26a69a"),
				line("upper2", "Upper band 2", "#7e57c2"), line("lower2", "Lower band 2", "#7e57c2"),
			},
			Calc: avwapCalc,
		},
		{
			ID: "twap", Name: "Time Weighted Average Price (TWAP)", Group: "Volume", Overlay: true,
			Inputs:  []Input{selIn("anchor", "Anchor", []string{"day", "week", "month"}, "day")},
			Outputs: []Output{lineW("value", "TWAP", "#ff6d00", 2)},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				// Plain average of ohlc4 since the period began, volume ignored. Starts over at each new period.
				s := Source(bars, "ohlc4")
				anchor := p.String("anchor")
				days := daysOf(bars, p.On())
				var key int64
				haveKey, start := false, 0
				total, count := 0.0, 0.0
				breaks := make([]bool, len(bars))
				val := barsf(bars, func(i int, b series.Candle) float64 {
					k := days.period(b.Time, anchor)
					if !haveKey || k != key {
						breaks[i] = sessionBreak(haveKey, start, i)
						key, haveKey, start = k, true, i
						total, count = 0, 0
					}
					total += s[i]
					count++
					return total / count
				})
				r := NewResult().Set("value", val)
				r.Breaks = breaks
				return r, nil
			},
		},
		{
			ID: "bb", Name: "Bollinger Bands", Group: "Volatility", Overlay: true,
			Inputs:  []Input{lenIn(20, ""), srcIn("close"), floatIn("mult", "StdDev", 2)},
			Outputs: []Output{line("upper", "Upper", "#f23645"), line("basis", "Basis", "#2962ff"), line("lower", "Lower", "#089981")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				s := Source(bars, p.String("source"))
				basis, sd := SMA(s, p.Int("length")), Stdev(s, p.Int("length"))
				k := p.Float("mult")
				return NewResult().Set("basis", basis).
					Set("upper", mapf(basis, func(i int, v float64) float64 { return v + float64(k*sd[i]) })).
					Set("lower", mapf(basis, func(i int, v float64) float64 { return v - float64(k*sd[i]) })), nil
			},
		},
		{
			ID: "bbpb", Name: "Bollinger Bands %B", Group: "Volatility",
			Inputs:  []Input{lenIn(20, ""), srcIn("close"), floatIn("mult", "StdDev", 2)},
			Outputs: []Output{line("value", "%B", "#22ab94")},
			Levels:  []float64{0, 0.5, 1},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				s := Source(bars, p.String("source"))
				basis, sd := SMA(s, p.Int("length")), Stdev(s, p.Int("length"))
				k := p.Float("mult")
				return value(mapf(s, func(i int, v float64) float64 {
					return (v - (basis[i] - float64(k*sd[i]))) / (2 * k * sd[i])
				}))
			},
		},
		{
			ID: "bbw", Name: "Bollinger BandWidth", Group: "Volatility",
			Inputs:  []Input{lenIn(20, ""), srcIn("close"), floatIn("mult", "StdDev", 2)},
			Outputs: []Output{line("value", "BBW", "#2962ff")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				s := Source(bars, p.String("source"))
				basis, sd := SMA(s, p.Int("length")), Stdev(s, p.Int("length"))
				k := p.Float("mult")
				return value(mapf(basis, func(i int, b float64) float64 { return ((2 * k * sd[i]) / b) * 100 }))
			},
		},
		{
			ID: "bbtrend", Name: "BBTrend", Group: "Volatility",
			Inputs:  []Input{intIn("short", "Short length", 20), intIn("long", "Long length", 50), floatIn("mult", "StdDev", 2)},
			Outputs: []Output{hist("value", "BBTrend", "#26a69a")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				c := Source(bars, "close")
				k := p.Float("mult")
				type band struct{ mid, upper, lower []float64 }
				bands := func(n int) band {
					mid, sd := SMA(c, n), Stdev(c, n)
					return band{
						mid,
						mapf(mid, func(i int, v float64) float64 { return v + float64(k*sd[i]) }),
						mapf(mid, func(i int, v float64) float64 { return v - float64(k*sd[i]) }),
					}
				}
				s, l := bands(p.Int("short")), bands(p.Int("long"))
				val := mapf(s.mid, func(i int, m float64) float64 {
					return ((math.Abs(s.lower[i]-l.lower[i]) - math.Abs(s.upper[i]-l.upper[i])) / m) * 100
				})
				r := NewResult().Set("value", val)
				r.Colors = upDownColors(val, "#26a69a", "#ef5350")
				return r, nil
			},
		},
		{
			ID: "kc", Name: "Keltner Channels", Group: "Volatility", Overlay: true,
			Inputs: []Input{
				lenIn(20, ""), floatIn("mult", "Multiplier", 2), intIn("atrLength", "ATR length", 10), srcIn("close"),
			},
			Outputs: []Output{line("upper", "Upper", "#2962ff"), line("basis", "Basis", "#2962ff"), line("lower", "Lower", "#2962ff")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				basis := EMA(Source(bars, p.String("source")), p.Int("length"))
				a := ATR(bars, p.Int("atrLength"))
				k := p.Float("mult")
				return NewResult().Set("basis", basis).
					Set("upper", mapf(basis, func(i int, v float64) float64 { return v + float64(k*a[i]) })).
					Set("lower", mapf(basis, func(i int, v float64) float64 { return v - float64(k*a[i]) })), nil
			},
		},
		{
			ID: "donchian", Name: "Donchian Channels", Group: "Volatility", Overlay: true,
			Inputs:  []Input{lenIn(20, "")},
			Outputs: []Output{line("upper", "Upper", "#2962ff"), line("basis", "Basis", "#ff6d00"), line("lower", "Lower", "#2962ff")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				upper, lower := Highest(Source(bars, "high"), p.Int("length")), Lowest(Source(bars, "low"), p.Int("length"))
				return NewResult().Set("upper", upper).Set("lower", lower).
					Set("basis", mapf(upper, func(i int, v float64) float64 { return (v + lower[i]) / 2 })), nil
			},
		},
		{
			ID: "envelope", Name: "Envelope", Group: "Volatility", Overlay: true,
			Inputs:  []Input{lenIn(20, ""), floatIn("percent", "Percent", 10), srcIn("close")},
			Outputs: []Output{line("upper", "Upper", "#2962ff"), line("basis", "Basis", "#ff6d00"), line("lower", "Lower", "#2962ff")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				basis := SMA(Source(bars, p.String("source")), p.Int("length"))
				k := p.Float("percent") / 100
				return NewResult().Set("basis", basis).
					Set("upper", mapf(basis, func(_ int, v float64) float64 { return v * (1 + k) })).
					Set("lower", mapf(basis, func(_ int, v float64) float64 { return v * (1 - k) })), nil
			},
		},
		{
			ID: "atr", Name: "Average True Range (ATR)", Group: "Volatility",
			Inputs:  []Input{lenIn(14, "")},
			Outputs: []Output{line("value", "ATR", "#b71c1c")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				return value(ATR(bars, p.Int("length")))
			},
		},
		{
			ID: "stdev", Name: "Standard Deviation", Group: "Volatility",
			Inputs:  []Input{lenIn(20, ""), srcIn("close")},
			Outputs: []Output{line("value", "StdDev", "#2962ff")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				return value(Stdev(Source(bars, p.String("source")), p.Int("length")))
			},
		},
		{
			ID: "hv", Name: "Historical Volatility", Group: "Volatility",
			Inputs: []Input{lenIn(10, ""), intIn("annual", "Periods per year", 365),
				selIn("weekly", "Weekly and slower: 365 is", []string{"52.14", "365"}, "52.14")},
			Outputs: []Output{line("value", "HV", "#2962ff")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				lr := barsf(bars, func(i int, b series.Candle) float64 {
					if i == 0 {
						return nan
					}
					return math.Log(b.Close / bars[i-1].Close)
				})
				// The year's 365 days are over the bar's: one up to a daily bar, seven for every longer one, as in
				// TradingView's. Another number is the periods of a year as it was written, and so is 365 for who
				// says that it is to stay: layouts have it from before it was scaled, so it can't say so itself.
				annual := p.Float("annual")
				if annual == 365 && p.String("weekly") != "365" && stepOf(bars, p) > 36*3600 {
					annual /= 7
				}
				k := math.Sqrt(annual)
				return value(mapf(Stdev(lr, p.Int("length")), func(_ int, v float64) float64 { return 100 * v * k }))
			},
		},
		{
			ID: "rvi", Name: "Relative Volatility Index", Group: "Volatility",
			Inputs:  []Input{lenIn(10, "StdDev length"), intIn("smoothing", "Smoothing length", 14)},
			Outputs: []Output{line("value", "RVI", "#7e57c2")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				// Like RSI, but the up and down halves are the bar-by-bar standard deviation instead of the price change.
				c := Source(bars, "close")
				ch, sd := Change(c, 1), Stdev(c, p.Int("length"))
				up := EMA(mapf(ch, func(i int, v float64) float64 {
					if v <= 0 {
						return 0
					}
					return sd[i]
				}), p.Int("smoothing"))
				down := EMA(mapf(ch, func(i int, v float64) float64 {
					if v > 0 {
						return 0
					}
					return sd[i]
				}), p.Int("smoothing"))
				return value(mapf(up, func(i int, u float64) float64 { return (100 * u) / (u + down[i]) }))
			},
		},
		{
			ID: "rsi", Name: "Relative Strength Index (RSI)", Group: "Momentum",
			Inputs:  []Input{lenIn(14, ""), srcIn("close"), intMin("maLength", "Smoothing (SMA, 0 = off)", 14, 0)},
			Outputs: []Output{line("value", "RSI", "#7e57c2"), lineW("ma", "RSI-based MA", "#f7c600", 1)},
			Levels:  []float64{30, 50, 70},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				v := RSI(Source(bars, p.String("source")), p.Int("length"))
				ma := nans(len(v))
				if p.Float("maLength") > 0 {
					ma = SMA(v, p.Int("maLength"))
				}
				return NewResult().Set("value", v).Set("ma", ma), nil
			},
		},
		{
			// Pine's barcolor(): each candle takes the colour of the RSI zone it closed in.
			ID: "rsibars", Name: "RSI Candle Colours", Group: "Momentum", Overlay: true,
			Inputs: []Input{
				lenIn(14, ""), srcIn("close"),
				floatIn("z1", "Zone 1 below", 20), floatIn("z2", "Zone 2 below", 30), floatIn("z3", "Zone 3 below", 50),
				floatIn("z4", "Zone 4 below", 70), floatIn("z5", "Zone 5 below (zone 6 above)", 80),
			},
			Outputs: []Output{},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				zones := []string{"#1565c0", "#26c6da", "#ef9a9a", "#a5d6a7", "#ff9800", "#d500f9"}
				cuts := []float64{p.Float("z1"), p.Float("z2"), p.Float("z3"), p.Float("z4"), p.Float("z5")}
				rsi := RSI(Source(bars, p.String("source")), p.Int("length"))
				r := NewResult()
				r.BarColors = make([]string, len(rsi))
				for i, v := range rsi {
					if math.IsNaN(v) || math.IsInf(v, 0) {
						continue
					}
					z := 0
					for _, c := range cuts {
						if v >= c {
							z++
						}
					}
					r.BarColors[i] = zones[z]
				}
				return r, nil
			},
		},
		{
			ID: "crsi", Name: "Connors RSI", Group: "Momentum",
			Inputs: []Input{
				intIn("rsiLength", "RSI length", 3), intIn("streakLength", "Up/Down length", 2), intIn("rankLength", "ROC percent rank", 100),
			},
			Outputs: []Output{line("value", "CRSI", "#2962ff")},
			Levels:  []float64{30, 70},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				// The average of three readings: RSI of price, RSI of the up/down streak, and where today's 1-bar ROC ranks.
				c := Source(bars, "close")
				price := RSI(c, p.Int("rsiLength"))
				streak := RSI(updownStreak(c), p.Int("streakLength"))
				rank := percentRank(mapf(c, func(i int, v float64) float64 {
					if i == 0 {
						return nan
					}
					return (100 * (v - c[i-1])) / c[i-1]
				}), p.Int("rankLength"))
				return value(mapf(price, func(i int, v float64) float64 { return (v + streak[i] + rank[i]) / 3 }))
			},
		},
		{
			ID: "stoch", Name: "Stochastic", Group: "Momentum",
			Inputs:  []Input{intIn("k", "%K length", 14), intIn("smoothK", "%K smoothing", 1), intIn("d", "%D smoothing", 3)},
			Outputs: []Output{line("k", "%K", "#2962ff"), line("d", "%D", "#ff6d00")},
			Levels:  []float64{20, 50, 80},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				k := SMA(stochOf(Source(bars, "close"), Source(bars, "high"), Source(bars, "low"), p.Int("k")), p.Int("smoothK"))
				return NewResult().Set("k", k).Set("d", SMA(k, p.Int("d"))), nil
			},
		},
		{
			ID: "stochrsi", Name: "Stochastic RSI", Group: "Momentum",
			Inputs: []Input{
				intIn("smoothK", "K", 3), intIn("smoothD", "D", 3), intIn("rsiLength", "RSI length", 14),
				intIn("stochLength", "Stochastic length", 14), srcIn("close"),
			},
			Outputs: []Output{line("k", "K", "#2962ff"), line("d", "D", "#ff6d00")},
			Levels:  []float64{20, 50, 80},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				r := RSI(Source(bars, p.String("source")), p.Int("rsiLength"))
				k := SMA(stochOf(r, r, r, p.Int("stochLength")), p.Int("smoothK"))
				return NewResult().Set("k", k).Set("d", SMA(k, p.Int("smoothD"))), nil
			},
		},
		{
			ID: "macd", Name: "MACD", Group: "Momentum",
			Inputs: []Input{
				intIn("fast", "Fast length", 12), intIn("slow", "Slow length", 26), intIn("signal", "Signal smoothing", 9), srcIn("close"),
			},
			Outputs: []Output{hist("hist", "Histogram", "#26a69a"), line("macd", "MACD", "#2962ff"), line("signal", "Signal", "#ff6d00")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				m := MACD(Source(bars, p.String("source")), p.Int("fast"), p.Int("slow"), p.Int("signal"))
				r := NewResult().Set("macd", m.MACD).Set("signal", m.Signal).Set("hist", m.Hist)
				r.Colors = m.Colors
				return r, nil
			},
		},
		{
			ID: "cci", Name: "Commodity Channel Index (CCI)", Group: "Momentum",
			Inputs:  []Input{lenIn(20, ""), srcIn("hlc3")},
			Outputs: []Output{line("value", "CCI", "#2962ff")},
			Levels:  []float64{-100, 0, 100},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				s := Source(bars, p.String("source"))
				m, d := SMA(s, p.Int("length")), Dev(s, p.Int("length"))
				return value(mapf(s, func(i int, v float64) float64 { return (v - m[i]) / (0.015 * d[i]) }))
			},
		},
		{
			ID: "willr", Name: "Williams %R", Group: "Momentum",
			Inputs:  []Input{lenIn(14, "")},
			Outputs: []Output{line("value", "%R", "#7e57c2")},
			Levels:  []float64{-80, -50, -20},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				hh, ll := Highest(Source(bars, "high"), p.Int("length")), Lowest(Source(bars, "low"), p.Int("length"))
				return value(barsf(bars, func(i int, b series.Candle) float64 { return (100 * (b.Close - hh[i])) / (hh[i] - ll[i]) }))
			},
		},
		{
			ID: "fisher", Name: "Fisher Transform", Group: "Momentum",
			Inputs:  []Input{lenIn(9, "")},
			Outputs: []Output{line("fisher", "Fisher", "#2962ff"), line("trigger", "Trigger", "#ff6d00")},
			Levels:  []float64{-1.5, -0.75, 0, 0.75, 1.5},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				v := overPriced(bars, 2, func(bars []series.Candle) [][]float64 {
					fisher := fisherOf(bars, p.Int("length"))
					return [][]float64{fisher, mapf(fisher, func(i int, _ float64) float64 { return at(fisher, i-1) })}
				})
				return NewResult().Set("fisher", v[0]).Set("trigger", v[1]), nil
			},
		},
		{
			ID: "roc", Name: "Rate Of Change (ROC)", Group: "Momentum",
			Inputs:  []Input{lenIn(9, ""), srcIn("close")},
			Outputs: []Output{line("value", "ROC", "#2962ff")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				return value(rocOf(Source(bars, p.String("source")), p.Int("length")))
			},
		},
		{
			ID: "mom", Name: "Momentum", Group: "Momentum",
			Inputs:  []Input{lenIn(10, ""), srcIn("close")},
			Outputs: []Output{line("value", "Momentum", "#2962ff")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				return value(Change(Source(bars, p.String("source")), p.Int("length")))
			},
		},
		{
			ID: "mfi", Name: "Money Flow Index (MFI)", Group: "Volume",
			Inputs:  []Input{lenIn(14, "")},
			Outputs: []Output{line("value", "MFI", "#7e57c2")},
			Levels:  []float64{20, 50, 80},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				tp := Source(bars, "hlc3")
				ch := Change(tp, 1)
				flow := func(keep func(float64) bool) []float64 {
					return barsf(bars, func(i int, b series.Candle) float64 {
						switch {
						case !isNum(ch[i]):
							return nan
						case !keep(ch[i]):
							return 0
						}
						return orZero(b.Volume) * tp[i]
					})
				}
				up := Sum(flow(func(c float64) bool { return !(c <= 0) }), p.Int("length"))
				dn := Sum(flow(func(c float64) bool { return !(c >= 0) }), p.Int("length"))
				return value(mapf(up, func(i int, u float64) float64 {
					if dn[i] == 0 && u != 0 { // with no flow at all the index is 0 over 0: nothing
						return 100
					}
					return 100 - 100/(1+u/dn[i])
				}))
			},
		},
		{
			ID: "cmo", Name: "Chande Momentum Oscillator", Group: "Momentum",
			Inputs:  []Input{lenIn(9, ""), srcIn("close")},
			Outputs: []Output{line("value", "CMO", "#2962ff")},
			Levels:  []float64{-50, 0, 50},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				ch := Change(Source(bars, p.String("source")), 1)
				su := Sum(mapf(ch, func(_ int, v float64) float64 { return math.Max(v, 0) }), p.Int("length"))
				sd := Sum(mapf(ch, func(_ int, v float64) float64 { return math.Max(-v, 0) }), p.Int("length"))
				return value(mapf(su, func(i int, u float64) float64 { return (100 * (u - sd[i])) / (u + sd[i]) }))
			},
		},
		{
			ID: "rci", Name: "Rank Correlation Index", Group: "Momentum",
			Inputs:  []Input{lenIn(9, "")},
			Outputs: []Output{line("value", "RCI", "#2962ff")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				// Spearman correlation of time order against price order over the window, x100. Ties share an average rank.
				c := Source(bars, "close")
				n := p.Int("length")
				t := make([]float64, max(n, 0))
				for k := range t {
					t[k] = float64(k + 1)
				}
				ranks := make([]float64, len(t))
				return value(windowed(c, n, func(w []float64) float64 {
					avgRanks(w, ranks)
					return 100 * pearson(t, ranks)
				}))
			},
		},
		{
			ID: "trix", Name: "TRIX", Group: "Momentum",
			Inputs:  []Input{lenIn(18, "")},
			Outputs: []Output{line("value", "TRIX", "#f23645")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				l := barsf(bars, func(_ int, b series.Candle) float64 { return math.Log(b.Close) })
				n := p.Int("length")
				return value(mapf(Change(EMA(EMA(EMA(l, n), n), n), 1), func(_ int, v float64) float64 { return 10000 * v }))
			},
		},
		{
			ID: "ao", Name: "Awesome Oscillator", Group: "Momentum",
			Inputs:  []Input{},
			Outputs: []Output{hist("value", "AO", "#26a69a")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				hl2 := Source(bars, "hl2")
				slow := SMA(hl2, 34)
				v := mapf(SMA(hl2, 5), func(i int, x float64) float64 { return x - slow[i] })
				r := NewResult().Set("value", v)
				r.Colors = make([]string, len(v))
				for i, x := range v {
					if i > 0 && x >= v[i-1] {
						r.Colors[i] = "#26a69a"
					} else {
						r.Colors[i] = "#ef5350"
					}
				}
				return r, nil
			},
		},
		{
			ID: "uo", Name: "Ultimate Oscillator", Group: "Momentum",
			Inputs:  []Input{intIn("fast", "Fast", 7), intIn("middle", "Middle", 14), intIn("slow", "Slow", 28)},
			Outputs: []Output{line("value", "UO", "#f23645")},
			Levels:  []float64{30, 50, 70},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				bp := barsf(bars, func(i int, b series.Candle) float64 {
					if i == 0 {
						return nan
					}
					return b.Close - jsMin(b.Low, bars[i-1].Close)
				})
				trr := barsf(bars, func(i int, b series.Candle) float64 {
					if i == 0 {
						return nan
					}
					return jsMax(b.High, bars[i-1].Close) - jsMin(b.Low, bars[i-1].Close)
				})
				avg := func(n int) []float64 {
					t := Sum(trr, n)
					return mapf(Sum(bp, n), func(i int, v float64) float64 { return v / t[i] })
				}
				a, b, c := avg(p.Int("fast")), avg(p.Int("middle")), avg(p.Int("slow"))
				return value(mapf(a, func(i int, v float64) float64 { return (100 * (4*v + 2*b[i] + c[i])) / 7 }))
			},
		},
		{
			ID: "tsi", Name: "True Strength Index", Group: "Momentum",
			Inputs:  []Input{intIn("long", "Long length", 25), intIn("short", "Short length", 13), intIn("signal", "Signal length", 13)},
			Outputs: []Output{line("value", "TSI", "#2962ff"), line("signal", "Signal", "#f23645")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				pc := Change(Source(bars, "close"), 1)
				num := EMA(EMA(pc, p.Int("long")), p.Int("short"))
				den := EMA(EMA(absOf(pc), p.Int("long")), p.Int("short"))
				v := mapf(num, func(i int, x float64) float64 { return (100 * x) / den[i] })
				return NewResult().Set("value", v).Set("signal", EMA(v, p.Int("signal"))), nil
			},
		},
		{
			ID: "smiergodic", Name: "SMI Ergodic Indicator/Oscillator", Group: "Momentum",
			Inputs:  []Input{intIn("long", "Long length", 20), intIn("short", "Short length", 5), intIn("signal", "Signal length", 5)},
			Outputs: []Output{hist("osc", "Oscillator", "#26a69a"), line("smi", "SMI", "#2962ff"), line("signal", "Signal", "#ff6d00")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				// The true strength index on a -1..1 scale (not x100).
				pc := Change(Source(bars, "close"), 1)
				num := EMA(EMA(pc, p.Int("short")), p.Int("long"))
				den := EMA(EMA(absOf(pc), p.Int("short")), p.Int("long"))
				smi := mapf(num, func(i int, v float64) float64 { return v / den[i] })
				sig := EMA(smi, p.Int("signal"))
				return NewResult().Set("smi", smi).Set("signal", sig).
					Set("osc", mapf(smi, func(i int, v float64) float64 { return v - sig[i] })), nil
			},
		},
		{
			ID: "ppo", Name: "Price Oscillator (PPO)", Group: "Momentum",
			Inputs:  []Input{intIn("fast", "Fast", 12), intIn("slow", "Slow", 26), intIn("signal", "Signal", 9), srcIn("close")},
			Outputs: []Output{line("value", "PPO", "#2962ff"), line("signal", "Signal", "#ff6d00")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				s := Source(bars, p.String("source"))
				f, sl := EMA(s, p.Int("fast")), EMA(s, p.Int("slow"))
				v := mapf(f, func(i int, x float64) float64 { return ((x - sl[i]) / sl[i]) * 100 })
				return NewResult().Set("value", v).Set("signal", EMA(v, p.Int("signal"))), nil
			},
		},
		{
			ID: "coppock", Name: "Coppock Curve", Group: "Momentum",
			Inputs:  []Input{intIn("wma", "WMA length", 10), intIn("long", "Long ROC", 14), intIn("short", "Short ROC", 11)},
			Outputs: []Output{line("value", "Coppock", "#2962ff")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				c := Source(bars, "close")
				l, s := rocOf(c, p.Int("long")), rocOf(c, p.Int("short"))
				return value(WMA(mapf(l, func(i int, v float64) float64 { return v + s[i] }), p.Int("wma")))
			},
		},
		{
			ID: "kst", Name: "Know Sure Thing", Group: "Momentum",
			Inputs: []Input{
				intIn("roc1", "ROC 1", 10), intIn("roc2", "ROC 2", 15), intIn("roc3", "ROC 3", 20), intIn("roc4", "ROC 4", 30),
				intIn("sma1", "SMA 1", 10), intIn("sma2", "SMA 2", 10), intIn("sma3", "SMA 3", 10), intIn("sma4", "SMA 4", 15),
				intIn("signal", "Signal length", 9),
			},
			Outputs: []Output{line("kst", "KST", "#089981"), line("signal", "Signal", "#f23645")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				c := Source(bars, "close")
				smaRoc := func(r, s string) []float64 { return SMA(rocOf(c, p.Int(r)), p.Int(s)) }
				a, b, d, e := smaRoc("roc1", "sma1"), smaRoc("roc2", "sma2"), smaRoc("roc3", "sma3"), smaRoc("roc4", "sma4")
				kst := mapf(a, func(i int, v float64) float64 { return v + 2*b[i] + float64(3*d[i]) + 4*e[i] })
				return NewResult().Set("kst", kst).Set("signal", SMA(kst, p.Int("signal"))), nil
			},
		},
		{
			ID: "dpo", Name: "Detrended Price Oscillator", Group: "Momentum",
			Inputs:  []Input{lenIn(21, "Period"), selIn("centered", "Centered", []string{"Off", "On"}, "Off")},
			Outputs: []Output{line("value", "DPO", "#43a047")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				c := Source(bars, "close")
				n := p.Int("length")
				back := floorDiv(n, 2) + 1
				ma := SMA(c, n)
				// Off: today's close against the average from `back` bars ago. On: each close against the average
				// centred on it, which means looking `back` bars ahead, so the whole line is drawn `back` bars earlier.
				if p.String("centered") == "On" {
					return value(shiftForward(mapf(ma, func(i int, m float64) float64 { return at(c, i-back) - m }), -back))
				}
				return value(mapf(c, func(i int, v float64) float64 { return v - at(ma, i-back) }))
			},
		},
		{
			ID: "elder", Name: "Elder Ray (Bull/Bear Power)", Group: "Momentum",
			Inputs:  []Input{lenIn(13, "")},
			Outputs: []Output{hist("bull", "Bull power", "#26a69a"), hist("bear", "Bear power", "#ef5350")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				e := EMA(Source(bars, "close"), p.Int("length"))
				return NewResult().
					Set("bull", barsf(bars, func(i int, b series.Candle) float64 { return b.High - e[i] })).
					Set("bear", barsf(bars, func(i int, b series.Candle) float64 { return b.Low - e[i] })), nil
			},
		},
		{
			ID: "bop", Name: "Balance of Power", Group: "Momentum",
			Inputs:  []Input{},
			Outputs: []Output{line("value", "BOP", "#f23645")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				return value(barsf(bars, func(_ int, b series.Candle) float64 {
					if b.High == b.Low {
						return 0
					}
					return (b.Close - b.Open) / (b.High - b.Low)
				}))
			},
		},
		{
			ID: "rvgi", Name: "Relative Vigor Index", Group: "Momentum",
			Inputs:  []Input{lenIn(10, "")},
			Outputs: []Output{line("value", "RVGI", "#089981"), line("signal", "Signal", "#f23645")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				num := swma(barsf(bars, func(_ int, b series.Candle) float64 { return b.Close - b.Open }))
				den := swma(barsf(bars, func(_ int, b series.Candle) float64 { return b.High - b.Low }))
				sn, sd := Sum(num, p.Int("length")), Sum(den, p.Int("length"))
				v := mapf(sn, func(i int, x float64) float64 { return x / sd[i] })
				return NewResult().Set("value", v).Set("signal", swma(v)), nil
			},
		},
		{
			ID: "dmi", Name: "Directional Movement (DMI / ADX)", Group: "Trend",
			Inputs:  []Input{intIn("diLength", "DI length", 14), intIn("adxSmoothing", "ADX smoothing", 14)},
			Outputs: []Output{line("adx", "ADX", "#f23645"), line("plus", "+DI", "#2962ff"), line("minus", "-DI", "#ff6d00")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				d := DMI(bars, p.Int("diLength"), p.Int("adxSmoothing"))
				return NewResult().Set("plus", d.Plus).Set("minus", d.Minus).Set("adx", d.ADX), nil
			},
		},
		{
			ID: "adx", Name: "Average Directional Index (ADX)", Group: "Trend",
			Inputs:  []Input{intIn("diLength", "DI length", 14), intIn("adxSmoothing", "ADX smoothing", 14)},
			Outputs: []Output{line("adx", "ADX", "#f23645")},
			Levels:  []float64{20, 25},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				return NewResult().Set("adx", DMI(bars, p.Int("diLength"), p.Int("adxSmoothing")).ADX), nil
			},
		},
		{
			ID: "aroon", Name: "Aroon", Group: "Trend",
			Inputs:  []Input{lenIn(14, "")},
			Outputs: []Output{line("up", "Aroon up", "#ff6d00"), line("down", "Aroon down", "#2962ff")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				n := p.Int("length")
				fn := float64(n)
				hb := extremeBars(Source(bars, "high"), n+1, true)
				lb := extremeBars(Source(bars, "low"), n+1, false)
				f := func(_ int, v float64) float64 { return (100 * (v + fn)) / fn }
				return NewResult().Set("up", mapf(hb, f)).Set("down", mapf(lb, f)), nil
			},
		},
		{
			ID: "vortex", Name: "Vortex Indicator", Group: "Trend",
			Inputs:  []Input{lenIn(14, "")},
			Outputs: []Output{line("plus", "VI +", "#2962ff"), line("minus", "VI -", "#e91e63")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				n := p.Int("length")
				vmp := Sum(barsf(bars, func(i int, b series.Candle) float64 {
					if i == 0 {
						return nan
					}
					return math.Abs(b.High - bars[i-1].Low)
				}), n)
				vmm := Sum(barsf(bars, func(i int, b series.Candle) float64 {
					if i == 0 {
						return nan
					}
					return math.Abs(b.Low - bars[i-1].High)
				}), n)
				str := Sum(mapf(TR(bars), func(i int, v float64) float64 {
					if i == 0 {
						return nan
					}
					return v
				}), n)
				return NewResult().
					Set("plus", mapf(vmp, func(i int, v float64) float64 { return v / str[i] })).
					Set("minus", mapf(vmm, func(i int, v float64) float64 { return v / str[i] })), nil
			},
		},
		{
			ID: "chop", Name: "Choppiness Index", Group: "Trend",
			Inputs:  []Input{lenIn(14, "")},
			Outputs: []Output{line("value", "CHOP", "#2962ff")},
			Levels:  []float64{38.2, 61.8},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				n := p.Int("length")
				s := Sum(TR(bars), n)
				hh, ll := Highest(Source(bars, "high"), n), Lowest(Source(bars, "low"), n)
				ln := math.Log10(float64(n))
				return value(mapf(s, func(i int, v float64) float64 { return (100 * math.Log10(v/(hh[i]-ll[i]))) / ln }))
			},
		},
		{
			ID: "chopzone", Name: "Chop Zone", Group: "Trend",
			Inputs:  []Input{},
			Outputs: []Output{hist("value", "Chop Zone", "#fdd835")},
			Calc:    chopzoneCalc,
		},
		{
			ID: "trendstrength", Name: "Trend Strength Index", Group: "Trend",
			Inputs:  []Input{lenIn(14, "")},
			Outputs: []Output{line("value", "Trend strength", "#2962ff")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				// Correlation of price with the bar count: +1 a straight climb, -1 a straight fall, 0 no trend.
				n := p.Int("length")
				idx := make([]float64, max(n, 0))
				for k := range idx {
					idx[k] = float64(k)
				}
				return value(windowed(Source(bars, "close"), n, func(w []float64) float64 { return pearson(idx, w) }))
			},
		},
		{
			ID: "mass", Name: "Mass Index", Group: "Trend",
			Inputs:  []Input{lenIn(10, "")},
			Outputs: []Output{line("value", "Mass", "#2962ff")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				span := barsf(bars, func(_ int, b series.Candle) float64 { return b.High - b.Low })
				e1 := EMA(span, 9)
				e2 := EMA(e1, 9)
				return value(Sum(mapf(e1, func(i int, v float64) float64 { return v / e2[i] }), p.Int("length")))
			},
		},
		{
			ID: "psar", Name: "Parabolic SAR", Group: "Trend", Overlay: true,
			Inputs:  []Input{floatIn("start", "Start", 0.02), floatIn("inc", "Increment", 0.02), floatIn("max", "Max value", 0.2)},
			Outputs: []Output{{Key: "value", Label: "SAR", Kind: "line", Color: "#2962ff", Dots: true}},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				return value(PSAR(bars, p.Float("start"), p.Float("inc"), p.Float("max")))
			},
		},
		{
			ID: "supertrend", Name: "Supertrend", Group: "Trend", Overlay: true,
			Inputs:  []Input{intIn("atrLength", "ATR length", 10), floatIn("factor", "Factor", 3)},
			Outputs: []Output{lineW("up", "Up trend", "#26a69a", 2), lineW("down", "Down trend", "#ef5350", 2)},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				s := Supertrend(bars, p.Float("factor"), p.Int("atrLength"))
				return NewResult().
					Set("up", mapf(s.St, func(i int, v float64) float64 {
						if s.Dir[i] < 0 {
							return v
						}
						return nan
					})).
					Set("down", mapf(s.St, func(i int, v float64) float64 {
						if s.Dir[i] > 0 {
							return v
						}
						return nan
					})).
					Set("direction", s.Dir), nil
			},
		},
		{
			ID: "vstop", Name: "Volatility Stop", Group: "Trend", Overlay: true,
			Inputs:  []Input{lenIn(20, "ATR length"), floatIn("factor", "Factor", 2)},
			Outputs: []Output{lineW("up", "Up trend", "#26a69a", 2), lineW("down", "Down trend", "#ef5350", 2)},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				up, down := vstopOf(bars, p.Int("length"), p.Float("factor"))
				return NewResult().Set("up", up).Set("down", down), nil
			},
		},
		{
			ID: "cks", Name: "Chande Kroll Stop", Group: "Trend", Overlay: true,
			Inputs: []Input{
				intIn("p", "ATR length (p)", 10), floatIn("x", "ATR multiplier (x)", 1), intIn("q", "Stop length (q)", 9),
			},
			Outputs: []Output{line("stopLong", "Stop long", "#26a69a"), line("stopShort", "Stop short", "#ef5350")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				n, x, q := p.Int("p"), p.Float("x"), p.Int("q")
				a := ATR(bars, n)
				hh, ll := Highest(Source(bars, "high"), n), Lowest(Source(bars, "low"), n)
				firstHigh := mapf(hh, func(i int, v float64) float64 { return v - float64(x*a[i]) })
				firstLow := mapf(ll, func(i int, v float64) float64 { return v + float64(x*a[i]) })
				return NewResult().
					Set("stopShort", whole(Highest(firstHigh, q), firstHigh, q)).
					Set("stopLong", whole(Lowest(firstLow, q), firstLow, q)), nil
			},
		},
		{
			ID: "ichimoku", Name: "Ichimoku Cloud", Group: "Trend", Overlay: true,
			Inputs: []Input{
				intIn("conversion", "Conversion line", 9), intIn("base", "Base line", 26),
				intIn("spanB", "Leading span B", 52), intIn("displacement", "Lagging span", 26),
			},
			Outputs: []Output{
				line("conversion", "Conversion", "#2962ff"), line("base", "Base", "#b71c1c"), line("lagging", "Lagging span", "#43a047"),
				line("spanA", "Leading span A", "#a5d6a7"), line("spanB", "Leading span B", "#ef9a9a"),
			},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				hi, lo := Source(bars, "high"), Source(bars, "low")
				mid := func(n int) []float64 {
					ll := Lowest(lo, n)
					return mapf(Highest(hi, n), func(i int, v float64) float64 { return (v + ll[i]) / 2 })
				}
				conversion, base := mid(p.Int("conversion")), mid(p.Int("base"))
				a := mapf(conversion, func(i int, v float64) float64 { return (v + base[i]) / 2 })
				b := mid(p.Int("spanB"))
				off := p.Int("displacement") - 1
				r := NewResult().Set("conversion", conversion).Set("base", base).
					Set("lagging", shiftForward(Source(bars, "close"), -off)).
					Set("spanA", shiftForward(a, off)).Set("spanB", shiftForward(b, off))
				r.ExtendBars = &off
				return r, nil
			},
		},
		{
			ID: "alligator", Name: "Williams Alligator", Group: "Trend", Overlay: true,
			Inputs: []Input{
				intIn("jawLength", "Jaw length", 13), intIn("jawOffset", "Jaw offset", 8),
				intIn("teethLength", "Teeth length", 8), intIn("teethOffset", "Teeth offset", 5),
				intIn("lipsLength", "Lips length", 5), intIn("lipsOffset", "Lips offset", 3),
			},
			Outputs: []Output{line("jaw", "Jaw", "#2962ff"), line("teeth", "Teeth", "#e91e63"), line("lips", "Lips", "#66bb6a")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				// Three smoothed averages of the bar midpoint, each drawn a few bars ahead of the bar it was computed on.
				h2 := Source(bars, "hl2")
				r := NewResult().
					Set("jaw", shiftForward(RMA(h2, p.Int("jawLength")), p.Int("jawOffset"))).
					Set("teeth", shiftForward(RMA(h2, p.Int("teethLength")), p.Int("teethOffset"))).
					Set("lips", shiftForward(RMA(h2, p.Int("lipsLength")), p.Int("lipsOffset")))
				eb := max(p.Int("jawOffset"), p.Int("teethOffset"), p.Int("lipsOffset"))
				r.ExtendBars = &eb
				return r, nil
			},
		},
		{
			ID: "pivots", Name: "Pivot Points Standard", NoAutoscale: true, Group: "Trend", Overlay: true,
			Inputs: []Input{
				selIn("type", "Type", []string{"Traditional", "Fibonacci", "Woodie", "Classic", "DM", "Camarilla"}, "Traditional"),
				selIn("period", "Pivot period", []string{"auto", "day", "week", "month", "year"}, "auto"),
			},
			Outputs: []Output{
				lineW("r5", "R5", "#ef5350", 1), lineW("r4", "R4", "#ef5350", 1),
				lineW("r3", "R3", "#ef5350", 1), lineW("r2", "R2", "#ef5350", 1), lineW("r1", "R1", "#ef5350", 1),
				lineW("p", "P", "#ff9800", 1),
				lineW("s1", "S1", "#26a69a", 1), lineW("s2", "S2", "#26a69a", 1), lineW("s3", "S3", "#26a69a", 1),
				lineW("s4", "S4", "#26a69a", 1), lineW("s5", "S5", "#26a69a", 1),
			},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				return pivotsOf(bars, p.String("type"), p.String("period"), stepOf(bars, p), p.On()), nil
			},
		},
		{
			ID: "pdhl", Name: "Previous Day High/Low", NoAutoscale: true, Group: "Trend", Overlay: true,
			Inputs:  []Input{selIn("period", "Previous", []string{"day", "week", "month"}, "day")},
			Outputs: []Output{lineW("high", "Prev high", "#ef5350", 1), lineW("low", "Prev low", "#26a69a", 1)},
			Calc:    pdhlCalc,
		},
		{
			ID: "pivotshl", Name: "Pivot Points High Low", Group: "Trend", Overlay: true,
			Inputs:  []Input{intIn("left", "Bars to the left", 10), intIn("right", "Bars to the right", 10)},
			Outputs: []Output{},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				left, right := p.Int("left"), p.Int("right")
				if left < 0 && left+right < len(bars) {
					// JS reads bars[-1].high here and throws.
					return nil, errors.New("Cannot read properties of undefined (reading 'high')")
				}
				r := NewResult()
				r.Markers = pivotMarkers(bars, left, right)
				return r, nil
			},
		},
		{
			ID: "zigzag", Name: "Zig Zag", Group: "Trend", Overlay: true,
			Inputs: []Input{
				floatIn("deviation", "Price deviation for reversals (%)", 5), intIn("depth", "Pivot legs", 10),
				selIn("project", "Calculate projected pivots", []string{"On", "Off"}, "On"),
			},
			Outputs: []Output{
				lineW("value", "Zig Zag", "#2962ff", 2),
				{Key: "projected", Label: "Projected", Kind: "line", Color: "#2962ff", LineWidth: 2, Dash: "dashed"},
			},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				v, next := zigzagOf(bars, p.Float("deviation"), p.Float("depth"), p.String("project") != "Off")
				return NewResult().Set("value", v).Set("projected", next), nil
			},
		},
		{
			ID: "volume", Name: "Volume", VolumeFormat: true, Group: "Volume",
			Inputs:  []Input{intMin("maLength", "MA length (0 = off)", 20, 0)},
			Outputs: []Output{hist("value", "Volume", "#26a69a"), lineW("ma", "Volume MA", "#2962ff", 1)},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				v := Source(bars, "volume")
				ma := nans(len(v))
				if p.Float("maLength") > 0 {
					ma = SMA(v, p.Int("maLength"))
				}
				r := NewResult().Set("value", v).Set("ma", ma)
				r.Colors = make([]string, len(bars))
				for i, b := range bars {
					if b.Close >= b.Open {
						r.Colors[i] = "rgba(38,166,154,0.6)"
					} else {
						r.Colors[i] = "rgba(239,83,80,0.6)"
					}
				}
				return r, nil
			},
		},
		{
			ID: "obv", Name: "On Balance Volume (OBV)", VolumeFormat: true, Group: "Volume",
			Inputs:  []Input{},
			Outputs: []Output{line("value", "OBV", "#2962ff")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				return value(cum(barsf(bars, func(i int, b series.Candle) float64 {
					if i == 0 {
						return 0
					}
					return jsSign(b.Close-bars[i-1].Close) * orZero(b.Volume)
				})))
			},
		},
		{
			ID: "cmf", Name: "Chaikin Money Flow", Group: "Volume",
			Inputs:  []Input{lenIn(20, "")},
			Outputs: []Output{line("value", "CMF", "#43a047")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				ad := barsf(bars, func(_ int, b series.Candle) float64 { return closeLocation(b) })
				sv := Sum(Source(bars, "volume"), p.Int("length"))
				// Nothing until there are enough bars, and nothing where none of them traded (0 over 0).
				return value(mapf(Sum(ad, p.Int("length")), func(i int, v float64) float64 { return v / sv[i] }))
			},
		},
		{
			ID: "ad", Name: "Accumulation/Distribution", VolumeFormat: true, Group: "Volume",
			Inputs:  []Input{},
			Outputs: []Output{line("value", "A/D", "#999915")},
			Calc:    func(bars []series.Candle, p Params) (*Result, error) { return value(adOf(bars)) },
		},
		{
			ID: "chaikinosc", Name: "Chaikin Oscillator", VolumeFormat: true, Group: "Volume",
			Inputs:  []Input{intIn("fast", "Fast length", 3), intIn("slow", "Slow length", 10)},
			Outputs: []Output{line("value", "Chaikin Osc", "#2962ff")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				ad := adOf(bars)
				fast, slow := EMA(ad, p.Int("fast")), EMA(ad, p.Int("slow"))
				return value(mapf(fast, func(i int, v float64) float64 { return v - slow[i] }))
			},
		},
		{
			ID: "pvt", Name: "Price Volume Trend", VolumeFormat: true, Group: "Volume",
			Inputs:  []Input{},
			Outputs: []Output{line("value", "PVT", "#2962ff")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				return value(cum(barsf(bars, func(i int, b series.Candle) float64 {
					if i == 0 {
						return 0
					}
					pc := bars[i-1].Close
					return ((b.Close - pc) / pc) * orZero(b.Volume)
				})))
			},
		},
		{
			ID: "eom", Name: "Ease of Movement", Group: "Volume",
			Inputs:  []Input{lenIn(14, ""), intIn("divisor", "Divisor", 10000)},
			Outputs: []Output{line("value", "EOM", "#43a047")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				ch := Change(Source(bars, "hl2"), 1)
				div := p.Float("divisor")
				return value(SMA(barsf(bars, func(i int, b series.Candle) float64 {
					if b.Volume == 0 || math.IsNaN(b.Volume) {
						return 0
					}
					return (div * ch[i] * (b.High - b.Low)) / b.Volume
				}), p.Int("length")))
			},
		},
		{
			ID: "efi", Name: "Elder Force Index", VolumeFormat: true, Group: "Volume",
			Inputs:  []Input{lenIn(13, "")},
			Outputs: []Output{line("value", "EFI", "#26a69a")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				ch, vol := Change(Source(bars, "close"), 1), Source(bars, "volume")
				return value(EMA(mapf(ch, func(i int, v float64) float64 { return v * vol[i] }), p.Int("length")))
			},
		},
		{
			ID: "kvo", Name: "Klinger Oscillator", VolumeFormat: true, Group: "Volume",
			Inputs:  []Input{intIn("fast", "Fast length", 34), intIn("slow", "Slow length", 55), intIn("signal", "Signal length", 13)},
			Outputs: []Output{line("kvo", "KVO", "#2962ff"), line("signal", "Signal", "#43a047")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				// Volume counts for the bar when the typical price rose or held, against it when the price fell.
				ch, vol := Change(Source(bars, "hlc3"), 1), Source(bars, "volume")
				sv := mapf(ch, func(i int, v float64) float64 {
					if v >= 0 {
						return vol[i]
					}
					return -vol[i]
				})
				f, s := EMA(sv, p.Int("fast")), EMA(sv, p.Int("slow"))
				kvo := mapf(f, func(i int, v float64) float64 { return v - s[i] })
				return NewResult().Set("kvo", kvo).Set("signal", EMA(kvo, p.Int("signal"))), nil
			},
		},
		{
			ID: "volosc", Name: "Volume Oscillator", Group: "Volume",
			Inputs:  []Input{intIn("short", "Short length", 5), intIn("long", "Long length", 10)},
			Outputs: []Output{line("value", "Volume Osc", "#43a047")},
			Levels:  []float64{0},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				vol := Source(bars, "volume")
				s, l := EMA(vol, p.Int("short")), EMA(vol, p.Int("long"))
				return value(mapf(s, func(i int, v float64) float64 { return (100 * (v - l[i])) / l[i] }))
			},
		},
		{
			ID: "netvol", Name: "Net Volume", VolumeFormat: true, Group: "Volume",
			Inputs:  []Input{},
			Outputs: []Output{hist("value", "Net volume", "#26a69a")},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				ch, vol := Change(Source(bars, "close"), 1), Source(bars, "volume")
				v := mapf(ch, func(i int, c float64) float64 {
					switch {
					case c > 0:
						return vol[i]
					case c < 0:
						return -vol[i]
					}
					return 0
				})
				r := NewResult().Set("value", v)
				r.Colors = upDownColors(v, "rgba(38,166,154,0.6)", "rgba(239,83,80,0.6)")
				return r, nil
			},
		},
		{
			// Lewis's hedge fund method: label each bar bull, bear or sideways by its trailing return, count how
			// often each state follows each other one, and read tomorrow's odds from today's row. Walk-forward:
			// each bar only uses transitions that had already happened.
			ID: "markov", Name: "Markov Regime (bull, bear, sideways)", Group: "Quant (bonus)",
			Inputs: []Input{
				intMin("lookback", "Trailing return (bars)", 20, 2),
				floatIn("threshold", "Bull/bear threshold %", 5),
				intMin("minHistory", "Transitions before odds show", 50, 5),
			},
			Outputs: []Output{
				hist("signal", "Bull minus bear odds", "#9598a1"),
				line("pbull", "Odds of bull next", "#26a69a"),
				line("pbear", "Odds of bear next", "#ef5350"),
			},
			Levels: []float64{0},
			Calc:   markovCalc,
		},
		{
			ID: "vpvr", Name: "Volume Profile, visible range (VPVR)", Group: "Volume", Overlay: true,
			Inputs: []Input{
				intMin("rows", "Rows", 24, 4), intMin("width", "Width (% of chart)", 30, 5), intMin("valueArea", "Value area %", 70, 10),
			},
			Outputs: []Output{},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				r := NewResult()
				r.VolumeProfile = &VolumeProfileSettings{Rows: p.Float("rows"), Width: p.Float("width"), ValueArea: p.Float("valueArea")}
				return r, nil
			},
		},
		{
			ID: "svp", Name: "Session Volume Profile (SVP)", Group: "Volume", Overlay: true,
			Inputs: []Input{
				selIn("period", "Session", []string{"Auto", "Day", "Week", "Month"}, "Auto"),
				intMin("rows", "Rows", 24, 4), intMin("width", "Width (% of session)", 70, 5), intMin("valueArea", "Value area %", 70, 10),
			},
			Outputs: []Output{},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				r := NewResult()
				r.SessionProfile = &SessionProfileSettings{Period: p.String("period"), Rows: p.Float("rows"), Width: p.Float("width"), ValueArea: p.Float("valueArea")}
				return r, nil
			},
		},
		{
			// Fixed range volume profile (TradingView's FRVP). End left empty runs it to the latest bar, which
			// makes it an anchored volume profile.
			ID: "frvp", Name: "Volume Profile, fixed range / anchored (FRVP)", Group: "Volume", Overlay: true,
			Inputs: []Input{
				timeIn("from", "Start"), timeIn("to", "End (empty = latest bar)"),
				intMin("rows", "Rows", 24, 4), intMin("width", "Width (% of range)", 70, 5), intMin("valueArea", "Value area %", 70, 10),
			},
			Outputs: []Output{},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				r := NewResult()
				r.RangeProfile = &RangeProfileSettings{
					From: p.Float("from"), To: p.Float("to"), Rows: p.Float("rows"), Width: p.Float("width"), ValueArea: p.Float("valueArea"),
				}
				return r, nil
			},
		},
		{
			ID: "patterns", Name: "Candlestick Patterns", Group: "Patterns", Overlay: true,
			Inputs:  []Input{},
			Outputs: []Output{},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				r := NewResult()
				r.Markers = CandlePatterns(bars)
				return r, nil
			},
		},
		{
			ID: "fractals", Name: "Williams Fractals", Group: "Patterns", Overlay: true,
			Inputs:  []Input{intIn("periods", "Periods", 2)},
			Outputs: []Output{},
			Calc: func(bars []series.Candle, p Params) (*Result, error) {
				r := NewResult()
				r.Markers = fractalMarkers(bars, p.Int("periods"))
				return r, nil
			},
		},
	}
	builtinCount = len(d)
	return d
}

func guppyDef() Def {
	outs := make([]Output, len(guppy))
	for i, g := range guppy {
		n := strconv.Itoa(g.n)
		outs[i] = lineW("ema"+n, "EMA "+n, g.color, 1)
	}
	return Def{
		ID: "guppy", Name: "Guppy Multiple Moving Average", Group: "Moving averages", Overlay: true,
		Inputs:  []Input{},
		Outputs: outs,
		Calc: func(bars []series.Candle, p Params) (*Result, error) {
			c := Source(bars, "close")
			r := NewResult()
			for _, g := range guppy {
				r.Set("ema"+strconv.Itoa(g.n), EMA(c, g.n))
			}
			return r, nil
		},
	}
}

func avwapCalc(bars []series.Candle, p Params) (*Result, error) {
	s := Source(bars, p.String("source"))
	n := len(bars)
	// No anchor yet: start 150 bars back so the line shows straight away. An anchor before the loaded
	// history starts at the first bar; one after the last bar draws nothing.
	anchor := p.Float("anchor")
	var a int
	switch {
	case !p.truthy("anchor"):
		a = max(0, n-150)
	case n > 0 && anchor <= float64(bars[0].Time):
		a = 0
	default:
		a = n
		for i, b := range bars {
			if float64(b.Time) >= anchor {
				a = i
				break
			}
		}
	}
	val, u1, l1, u2, l2 := nans(n), nans(n), nans(n), nans(n), nans(n)
	band1, band2 := p.Float("band1"), p.Float("band2")
	on1, on2 := p.truthy("band1"), p.truthy("band2")
	pv, pv2, v := 0.0, 0.0, 0.0
	for i := a; i < n; i++ {
		vol := orZero(bars[i].Volume)
		pv += float64(s[i] * vol)
		pv2 += float64(float64(s[i]*s[i]) * vol)
		v += vol
		vw, sd := s[i], 0.0
		if v != 0 && isNum(v) {
			vw = pv / v
			sd = math.Sqrt(jsMax(0, pv2/v-float64(vw*vw)))
		}
		val[i] = vw
		if on1 {
			u1[i], l1[i] = vw+float64(band1*sd), vw-float64(band1*sd)
		}
		if on2 {
			u2[i], l2[i] = vw+float64(band2*sd), vw-float64(band2*sd)
		}
	}
	return NewResult().Set("value", val).Set("upper1", u1).Set("lower1", l1).Set("upper2", u2).Set("lower2", l2), nil
}

func chopzoneCalc(bars []series.Candle, p Params) (*Result, error) {
	// Colours the bar by the angle of the 34 EMA: cyan and green for a rising trend, orange and red for a
	// falling one, yellow when it is going nowhere.
	e := EMA(Source(bars, "close"), 34)
	avg := Source(bars, "hlc3")
	hh, ll := Highest(Source(bars, "high"), 30), Lowest(Source(bars, "low"), 30)
	colors := make([]string, len(bars))
	val := nans(len(bars))
	for i := range bars {
		colors[i] = "#FDD835"
		if i == 0 || !isNum(e[i-1]) || !isNum(e[i]) {
			continue
		}
		span := (25 / (hh[i] - ll[i])) * ll[i]
		y2 := ((e[i-1] - e[i]) / avg[i]) * span
		a1 := jsRound((180 * math.Acos(1/math.Sqrt(1+float64(y2*y2)))) / math.Pi)
		a := a1
		if y2 > 0 {
			a = -a1
		}
		switch {
		case a >= 5:
			colors[i] = "#26C6DA"
		case a >= 3.57:
			colors[i] = "#43A047"
		case a >= 2.14:
			colors[i] = "#A5D6A7"
		case a >= 0.71:
			colors[i] = "#009688"
		case a <= -5:
			colors[i] = "#D50000"
		case a <= -3.57:
			colors[i] = "#E91E63"
		case a <= -2.14:
			colors[i] = "#FF6D00"
		case a <= -0.71:
			colors[i] = "#FFB74D"
		}
		val[i] = 1
	}
	r := NewResult().Set("value", val)
	r.Colors = colors
	return r, nil
}

func pdhlCalc(bars []series.Candle, p Params) (*Result, error) {
	// Each bar shows the high and low of the whole period before the one it's in.
	n := len(bars)
	high, low := nans(n), nans(n)
	breaks := make([]bool, n)
	period := p.String("period")
	type hl struct{ h, l float64 }
	var key int64
	var cur, prev hl
	days := daysOf(bars, p.On())
	haveKey, haveCur, havePrev := false, false, false
	for i, b := range bars {
		k := days.period(b.Time, period)
		if !haveKey || k != key {
			prev, havePrev = cur, haveCur
			cur, haveCur = hl{b.High, b.Low}, true
			key, haveKey = k, true
			breaks[i] = true
		} else {
			cur.h = jsMax(cur.h, b.High)
			cur.l = jsMin(cur.l, b.Low)
		}
		if havePrev {
			high[i], low[i] = prev.h, prev.l
		}
	}
	r := NewResult().Set("high", high).Set("low", low)
	r.Breaks = breaks
	return r, nil
}

func markovCalc(bars []series.Candle, p Params) (*Result, error) {
	n := len(bars)
	lookback, minHistory := p.Int("lookback"), p.Float("minHistory")
	th := p.Float("threshold") / 100
	state, signal, pbull, pbear := nans(n), nans(n), nans(n), nans(n)
	colors := make([]string, n)
	for i := range colors {
		colors[i] = "#9598a1"
	}
	var counts [3][3]int // rows: from bear, sideways, bull
	seen := 0
	for i := lookback; i < n; i++ {
		if i < 0 {
			continue
		}
		r := bars[i].Close/bars[i-lookback].Close - 1
		switch {
		case r >= th:
			state[i] = 1
		case r <= -th:
			state[i] = -1
		default:
			state[i] = 0
		}
		if prev := at(state, i-1); isNum(prev) {
			counts[int(prev)+1][int(state[i])+1]++
			seen++
		}
		row := counts[int(state[i])+1]
		total := row[0] + row[1] + row[2]
		switch state[i] {
		case 1:
			colors[i] = "#26a69a"
		case -1:
			colors[i] = "#ef5350"
		}
		if float64(seen) >= minHistory && total > 0 {
			pbull[i] = float64(row[2]) / float64(total)
			pbear[i] = float64(row[0]) / float64(total)
			signal[i] = pbull[i] - pbear[i]
		}
	}
	r := NewResult().Set("signal", signal).Set("pbull", pbull).Set("pbear", pbear).Set("state", state)
	r.Colors = colors
	return r, nil
}

// rocOf is the rate of change over n bars, in percent.
func rocOf(c []float64, n int) []float64 {
	return mapf(c, func(i int, v float64) float64 {
		if i >= n {
			prev := at(c, i-n)
			return (100 * (v - prev)) / prev
		}
		return nan
	})
}

func absOf(s []float64) []float64 {
	return mapf(s, func(_ int, v float64) float64 { return math.Abs(v) })
}

// upDownColors is up where v >= 0, else down (NaN included).
func upDownColors(v []float64, up, down string) []string {
	out := make([]string, len(v))
	for i, x := range v {
		if x >= 0 {
			out[i] = up
		} else {
			out[i] = down
		}
	}
	return out
}

// windowed applies f to each full window of n values that are all real; NaN elsewhere. w is reused.
func windowed(src []float64, n int, f func(w []float64) float64) []float64 {
	out := nans(len(src))
	if n <= 0 {
		return out
	}
	run := 0
	for i, v := range src {
		if isNum(v) {
			run++
		} else {
			run = 0
		}
		if i >= n-1 && run >= n {
			out[i] = f(src[i-n+1 : i+1])
		}
	}
	return out
}
