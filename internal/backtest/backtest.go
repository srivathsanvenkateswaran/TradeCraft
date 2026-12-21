// Package backtest is the strategy tester: a Go port of quant-terminal/public/lib/backtest.js (the
// browser keeps its own JS copy for the tester panel). The server uses it for POST /api/backtest,
// POST /api/scan and alert conditions.
//
// A strategy is plain JSON (quant-terminal/README.md, "Strategy format"):
//
//	{ indicators: { fast: { id: 'ema', params: { length: 9 } }, ... },
//	  entryLong: [ { left: 'fast', op: 'crossesAbove', right: 'slow' } ], exitLong: [...],
//	  entryShort: [], exitShort: [], exitMatch: 'all', maxBarsInTrade: 0,
//	  stopLossPct: 0, takeProfitPct: 0, trailingStopPct: 0, initialCapital: 100000, positionPct: 100,
//	  feePct: 0, slippagePct: 0, spreadPct: 0, intrabar: 'worst', entryLongName: 'Long',
//	  entryShortName: 'Short' }
//
// It is read as decoded JSON (see value.go) with the JS coercions: numbers given as strings work,
// missing settings take the defaults, and a setting's truthiness decides whether it is on. Signals
// are read on a bar's close and filled at the next bar's open.
//
// # Matching the JS
//
// Arithmetic keeps the JS order of operations, and every product that can reach an addition, in the
// same expression or a later statement, is written float64(a*b) so the compiler can't fuse the two
// into an FMA (it does on arm64, across statements too; JS never does). Stats
// and trades then match the JS to the bit on the same indicator values. TestParityWithJS runs the
// JS under node to check. Where JS would concatenate a numeric string instead of adding it (an
// initialCapital of "10000" makes "100000" before the first trade), Go adds.
package backtest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/jsonx"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Ops are the comparison operators a rule can use.
var Ops = []string{">", "<", ">=", "<=", "crossesAbove", "crossesBelow", "crosses"}

// PriceFields are the bar fields an operand can name.
var PriceFields = []string{"open", "high", "low", "close", "volume", "hl2", "hlc3", "ohlc4", "hlcc4"}

func isPriceField(s string) bool {
	for _, f := range PriceFields {
		if f == s {
			return true
		}
	}
	return false
}

// Intrabar lists the fill settings for stops and targets inside a bar:
//
//	worst      stop first whenever a bar touches both (cautious)
//	ohlc       TradingView's broker emulator: open, then whichever of high or low is nearer the open,
//	           then the other, then close
//	magnifier  TradingView's bar magnifier: walk the real lower-timeframe bars inside each bar, each on
//	           the ohlc path. Pass them as Options.SubBars; bars without any use ohlc.
var Intrabar = []string{"worst", "ohlc", "magnifier"}

// ---------- operands ----------

// LinePrice is a drawn line as an operand: { t1, p1, t2, p2, extend: 'none' | 'right' | 'both' }.
// It returns the line's price at time t, NaN where the line doesn't reach (a trend line outside
// its two points, a ray behind its start).
func LinePrice(line any) func(t float64) float64 {
	t1v, p1v, t2v, p2v := Prop(line, "t1"), Prop(line, "p1"), Prop(line, "t2"), Prop(line, "p2")
	ext := "none"
	if e := Prop(line, "extend"); e != Undefined {
		ext, _ = e.(string) // null or a number is neither "none" nor "right": the line runs both ways
	}
	t1, p1, t2, p2 := Num(t1v), Num(p1v), Num(t2v), Num(p2v)
	same := StrictEqual(t1v, t2v)
	slope := 0.0
	if !same {
		slope = (p2 - p1) / (t2 - t1)
	}
	lo, hi := math.Min(t1, t2), math.Max(t1, t2)
	return func(t float64) float64 {
		if ext == "none" && (t < lo || t > hi) {
			return math.NaN()
		}
		if ext == "right" && !same && (t-t1)*(t2-t1) < 0 {
			return math.NaN()
		}
		return p1 + float64(slope*(t-t1))
	}
}

// Cache holds the price series and indicator results operands have used, so rules over the same
// bars compute each once. Not safe for concurrent use.
type Cache struct {
	// On is the bars' symbol and interval, which some indicators go by.
	On  ta.On
	src map[string][]float64
	ind map[string]*ta.Result
	// Compute, when set, computes the indicators the registry doesn't have (Options.Compute).
	Compute ComputeFunc
}

// ComputeFunc computes an indicator that the registry doesn't have on bars, as ta.ComputeOn does for one
// it has: a page's custom indicators, which its server computes.
type ComputeFunc func(id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error)

// On is an empty cache for bars of symbol, of the interval tf.
func On(symbol, tf string) *Cache {
	c := NewCache()
	c.On = ta.On{Symbol: symbol, Tf: tf}
	return c
}

// NewCache returns an empty cache.
func NewCache() *Cache {
	return &Cache{src: map[string][]float64{}, ind: map[string]*ta.Result{}}
}

const (
	kConst = iota
	kSeries
	kLine
)

// operand is one side of a rule, resolved against the bars.
type operand struct {
	kind int
	c    float64
	s    []float64
	line func(float64) float64
	bars []series.Candle
}

func (o *operand) at(i int) float64 {
	switch o.kind {
	case kConst:
		return o.c
	case kSeries:
		if i >= 0 && i < len(o.s) {
			return o.s[i]
		}
	default:
		if i >= 0 && i < len(o.bars) {
			return o.line(float64(o.bars[i].Time))
		}
	}
	return math.NaN()
}

// Object.prototype's keys: indicators["toString"] is a function in JS, so it is "found" with no id.
var protoKeys = map[string]bool{
	"constructor": true, "hasOwnProperty": true, "isPrototypeOf": true, "propertyIsEnumerable": true,
	"toString": true, "valueOf": true, "toLocaleString": true, "__proto__": true,
	"__defineGetter__": true, "__defineSetter__": true, "__lookupGetter__": true, "__lookupSetter__": true,
}

type protoFn struct{}

// ResolveSeries returns a function that turns an operand into its value at bar i (NaN where it has
// none). Operands: a number or numeric string, a price field, an indicator key ("fast"), an
// indicator output ("macd.signal"), or a drawn line ({ line: {...} }). indicators is the
// strategy's indicators object; cache may be nil.
func ResolveSeries(bars []series.Candle, indicators any, cache *Cache) func(operand any) (func(i int) float64, error) {
	get := resolver(bars, indicators, cache)
	return func(v any) (func(int) float64, error) {
		o, err := get(v)
		if err != nil {
			return nil, err
		}
		return o.at, nil
	}
}

func resolver(bars []series.Candle, indicators any, cache *Cache) func(any) (*operand, error) {
	if cache == nil {
		cache = NewCache()
	}
	return func(v any) (*operand, error) {
		if IsObject(v) && Truthy(Prop(v, "line")) {
			return &operand{kind: kLine, line: LinePrice(Prop(v, "line")), bars: bars}, nil
		}
		if f, ok := number(v); ok {
			return &operand{kind: kConst, c: f}, nil
		}
		if s, ok := v.(string); ok {
			if strings.TrimSpace(s) != "" && !math.IsNaN(StrNum(s)) {
				return &operand{kind: kConst, c: StrNum(s)}, nil
			}
			if isPriceField(s) {
				src, ok := cache.src[s]
				if !ok {
					src = ta.Source(bars, s)
					cache.src[s] = src
				}
				return &operand{kind: kSeries, s: src}, nil
			}
		}
		parts := strings.Split(String(v), ".")
		key, out := parts[0], ""
		if len(parts) > 1 {
			out = parts[1]
		}
		var spec any
		found := false
		if IsObject(indicators) {
			if sv := Prop(indicators, key); sv != Undefined {
				spec, found = sv, Truthy(sv)
			} else if protoKeys[key] {
				spec, found = protoFn{}, true
			}
		} else if protoKeys[key] {
			spec, found = protoFn{}, true
		}
		if !found {
			return nil, fmt.Errorf("Unknown operand %q. Define it under indicators or use a price field or number.", String(v))
		}
		idv := Prop(spec, "id")
		id := String(idv)
		res, ok := cache.ind[key]
		if !ok {
			var err error
			if res, err = computeWith(id, bars, Prop(spec, "params"), cache.On, cache.Compute); err != nil {
				return nil, err
			}
			cache.ind[key] = res
		}
		outKey := out
		if outKey == "" {
			if o := Prop(spec, "output"); Truthy(o) {
				outKey = String(o)
			} else if def, ok := ta.Get(id); ok && len(def.Outputs) > 0 && def.Outputs[0].Key != "" {
				outKey = def.Outputs[0].Key
			} else {
				outKey = "value"
			}
		}
		s, ok := outputSeries(res, outKey)
		if !ok {
			return nil, fmt.Errorf("Indicator %q (%s) has no output %q", key, id, outKey)
		}
		return &operand{kind: kSeries, s: s}, nil
	}
}

// compute is the JS compute(spec.id, bars, spec.params || {}).
func compute(id string, bars []series.Candle, params any, on ta.On) (*ta.Result, error) {
	return computeWith(id, bars, params, on, nil)
}

// computeWith is compute that asks other, when it isn't nil, for an indicator the registry doesn't have.
func computeWith(id string, bars []series.Candle, params any, on ta.On, other ComputeFunc) (*ta.Result, error) {
	if protoKeys[id] {
		return nil, errors.New("def.calc is not a function")
	}
	p := map[string]any{}
	if Truthy(params) && IsObject(params) {
		plain, _ := Plain(params).(map[string]any)
		p = make(map[string]any, len(plain)) // a map[string]any is the caller's own
		maps.Copy(p, plain)
		capLengths(id, len(bars), p)
	}
	if _, known := ta.Get(id); !known && other != nil {
		return other(id, bars, p, on)
	}
	return ta.ComputeOn(id, bars, p, on)
}

// capLengths makes the lengths in a built-in indicator's params at most one more than there are bars. An
// indicator has no value on any of them then, as with every greater length, and some take time or memory
// that grows with the length. A custom indicator's numbers can mean anything and stay: its run has a limit
// of its own (customjs.Timeout).
func capLengths(id string, bars int, p map[string]any) {
	def, ok := ta.Get(id)
	if !ok || strings.HasPrefix(id, "custom:") {
		return
	}
	most := float64(bars + 1)
	for _, in := range def.Inputs {
		if !in.CountsBars() {
			continue
		}
		v := math.NaN()
		switch x := p[in.Key].(type) {
		case float64:
			v = x
		case string: // ta.Params reads these too
			if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
				v = f
			}
		}
		if v > most {
			p[in.Key] = most
		}
	}
}

// outputSeries is res[key] as a series, when it is an array. Arrays that aren't numbers (markers,
// colours) compare like JS would: never true, except null bar colours (0) and breaks (1 or 0).
func outputSeries(res *ta.Result, key string) ([]float64, bool) {
	if s, ok := res.Series[key]; ok {
		return s, true
	}
	switch key {
	case "markers":
		return []float64{}, res.Markers != nil
	case "colors":
		return []float64{}, res.Colors != nil
	case "barColors":
		if res.BarColors == nil {
			return nil, false
		}
		s := make([]float64, len(res.BarColors))
		for i, c := range res.BarColors {
			if c == "" {
				s[i] = 0
			} else {
				s[i] = math.NaN()
			}
		}
		return s, true
	case "breaks":
		if res.Breaks == nil {
			return nil, false
		}
		s := make([]float64, len(res.Breaks))
		for i, b := range res.Breaks {
			if b {
				s[i] = 1
			}
		}
		return s, true
	}
	if l, ok := res.Extra[key].([]any); ok {
		s := make([]float64, len(l))
		for i, e := range l {
			s[i] = Num(e)
		}
		return s, true
	}
	return nil, false
}

// ---------- conditions ----------

// Test reports whether a rule holds on bar i. Its only error is an unknown operator, and it gives
// that only on a bar where both sides have values (where the JS throws).
type Test func(i int) (bool, error)

// ConditionFn returns a builder of rule tests over bars (JS conditionFn). A rule is
// { left, op, right } as decoded JSON (*Object or map[string]any). Building fails for an operand
// that isn't a number, price field, drawn line or defined indicator, and when an indicator fails
// to compute. indicators may be nil; cache may be nil (one is made for this call).
func ConditionFn(bars []series.Candle, indicators any, cache *Cache) func(rule any) (Test, error) {
	get := resolver(bars, indicators, cache)
	return func(rule any) (Test, error) {
		switch rule.(type) {
		case nil:
			return nil, errors.New("Cannot read properties of null (reading 'left')")
		case undefined:
			return nil, errors.New("Cannot read properties of undefined (reading 'left')")
		}
		L, err := get(Prop(rule, "left"))
		if err != nil {
			return nil, err
		}
		R, err := get(Prop(rule, "right"))
		if err != nil {
			return nil, err
		}
		opv := Prop(rule, "op")
		op, _ := opv.(string)
		return func(i int) (bool, error) {
			l, r := L.at(i), R.at(i)
			if math.IsNaN(l) || math.IsNaN(r) {
				return false, nil
			}
			switch op {
			case ">":
				return l > r, nil
			case "<":
				return l < r, nil
			case ">=":
				return l >= r, nil
			case "<=":
				return l <= r, nil
			case "crossesAbove":
				return i > 0 && l > r && L.at(i-1) <= R.at(i-1), nil
			case "crossesBelow":
				return i > 0 && l < r && L.at(i-1) >= R.at(i-1), nil
			case "crosses":
				return i > 0 && ((l > r && L.at(i-1) <= R.at(i-1)) || (l < r && L.at(i-1) >= R.at(i-1))), nil
			}
			if _, isStr := opv.(string); !isStr {
				op = String(opv)
			}
			return false, fmt.Errorf("Unknown operator %q", op)
		}, nil
	}
}

// ---------- fills ----------

// Magnifier is the lower timeframe the bar magnifier walks.
type Magnifier struct {
	Tf      string `json:"tf"`
	Seconds int64  `json:"seconds"`
}

// MagnifierTf picks the finest lower timeframe that covers the whole test in at most max bars
// (20000 when max is 0). ok is false when there is none.
func MagnifierTf(tfSeconds, spanSeconds int64, max float64) (m Magnifier, ok bool) {
	if max == 0 {
		max = 20000
	}
	for _, c := range []Magnifier{{"1m", 60}, {"5m", 300}, {"15m", 900}, {"1h", 3600}, {"4h", 14400}} {
		if c.Seconds < tfSeconds && float64(spanSeconds)/float64(c.Seconds) <= max {
			return c, true
		}
	}
	return Magnifier{}, false
}

func pathOf(x series.Candle) [4]float64 {
	if math.Abs(x.Open-x.High) < math.Abs(x.Open-x.Low) {
		return [4]float64{x.Open, x.High, x.Low, x.Close}
	}
	return [4]float64{x.Open, x.Low, x.High, x.Close}
}

// ---------- results ----------

// Trade is one trade. Result.Trades are the closed ones; Result.Open is the position still open after the
// last bar, as if closed at that bar's close: its ExitTime and ExitPrice are that bar's and its PnL is the
// open P&L, with the exit's commission and without slippage, as TradingView's open P&L.
type Trade struct {
	Side        string  // long or short
	EntryTime   int64   // bar time of the fill
	ExitTime    int64   //
	EntryPrice  float64 // fill price, costs included
	ExitPrice   float64
	Qty         float64
	PnL         float64 // after fees, in account currency
	PnLPct      float64 // PnL over the money put in
	Bars        int     // bars held
	EntryReason string
	ExitReason  string
	// PointValue is what a move of 1 in the price is worth for one unit, in the symbol's currency: a futures
	// contract's multiplier (50 for ES), 1 for everything else. Qty × price × PointValue is a side's value.
	PointValue float64
}

// ValueAt is the trade's value at price, in money: its quantity × price × point value (a futures contract's
// notional). A trade without a point value counts 1.
func (t Trade) ValueAt(price float64) float64 {
	pv := t.PointValue
	if pv <= 0 {
		pv = 1
	}
	return t.Qty * price * pv
}

// MarshalJSON writes the JS trade object. Its pointValue is there only when it isn't 1, as the JS writes it.
func (t Trade) MarshalJSON() ([]byte, error) {
	var pv *jsonx.F
	if t.PointValue != 1 && t.PointValue != 0 {
		f := jsonx.F(t.PointValue)
		pv = &f
	}
	return jsonx.Marshal(struct {
		Side        string   `json:"side"`
		EntryTime   int64    `json:"entryTime"`
		ExitTime    int64    `json:"exitTime"`
		EntryPrice  jsonx.F  `json:"entryPrice"`
		ExitPrice   jsonx.F  `json:"exitPrice"`
		Qty         jsonx.F  `json:"qty"`
		PnL         jsonx.F  `json:"pnl"`
		PnLPct      jsonx.F  `json:"pnlPct"`
		Bars        int      `json:"bars"`
		EntryReason string   `json:"entryReason"`
		ExitReason  string   `json:"exitReason"`
		PointValue  *jsonx.F `json:"pointValue,omitempty"`
	}{t.Side, t.EntryTime, t.ExitTime, jf(t.EntryPrice), jf(t.ExitPrice), jf(t.Qty), jf(t.PnL), jf(t.PnLPct),
		t.Bars, t.EntryReason, t.ExitReason, pv})
}

// jf is a jsonx.F with -0 as 0 (JSON.stringify writes -0 as 0).
func jf(v float64) jsonx.F {
	if v == 0 {
		return 0
	}
	return jsonx.F(v)
}

// Point is one equity value, marked to market on a bar's close.
type Point struct {
	Time  int64
	Value float64
}

// MarshalJSON writes { time, value }.
func (p Point) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, 48)
	b = append(b, `{"time":`...)
	b = append(b, NumString(float64(p.Time))...)
	b = append(b, `,"value":`...)
	b = append(b, numJSON(p.Value)...)
	return append(b, '}'), nil
}

// Stats is the summary of a test. NaN fields are null in JSON (JS null).
//
// NetProfit is the closed trades' profit, as TradingView's Net profit; OpenPnL is an open trade's P&L
// (0 without one), and TotalPnL their sum, as TradingView's Total PnL. The percentages are of the initial
// capital. Total trades, the win rate, the averages, the largest win and loss and the CAGR are of the
// closed trades; the drawdown and the Sharpe and Sortino ratios are of the equity, which has the open
// trade marked to market, and the time in market counts its bars.
type Stats struct {
	NetProfit       jsonx.F `json:"netProfit"`
	NetProfitPct    jsonx.F `json:"netProfitPct"`
	OpenPnL         jsonx.F `json:"openPnl"`
	TotalPnL        jsonx.F `json:"totalPnl"`
	TotalPnLPct     jsonx.F `json:"totalPnlPct"`
	BuyHoldPct      jsonx.F `json:"buyHoldPct"`
	CagrPct         jsonx.F `json:"cagrPct"`
	TotalTrades     int     `json:"totalTrades"`
	WinRatePct      jsonx.F `json:"winRatePct"`
	ProfitFactor    jsonx.F `json:"profitFactor"`
	MaxDrawdownPct  jsonx.F `json:"maxDrawdownPct"`
	AvgTradePct     jsonx.F `json:"avgTradePct"`
	AvgWinPct       jsonx.F `json:"avgWinPct"`
	AvgLossPct      jsonx.F `json:"avgLossPct"`
	LargestWin      jsonx.F `json:"largestWin"`
	LargestLoss     jsonx.F `json:"largestLoss"`
	Sharpe          jsonx.F `json:"sharpe"`
	Sortino         jsonx.F `json:"sortino"`
	ExposurePct     jsonx.F `json:"exposurePct"`
	FeesAndSlippage string  `json:"feesAndSlippage"`
	// Fills describes the intrabar setting; set by Backtest.
	Fills string `json:"fills"`
	// IntrabarCovered counts the bars the magnifier had lower-timeframe bars for.
	IntrabarCovered int `json:"intrabarCovered"`
	// Unfilled counts the entries of a futures contract that weren't filled because the order size came to
	// less than one contract: TradingView truncates a percent-of-equity size to whole contracts.
	Unfilled int `json:"unfilled,omitempty"`
}

// Result is one backtest. A position still open after the last bar isn't one of Trades: it is Open (nil
// without one), as TradingView keeps an open trade out of its trades' counts and averages.
type Result struct {
	Trades []Trade `json:"trades"`
	Open   *Trade  `json:"openTrade"`
	Equity []Point `json:"equity"`
	Stats  *Stats  `json:"stats"`
}

// Options are Backtest's extras.
type Options struct {
	// SubBars are the lower-timeframe bars for intrabar 'magnifier'.
	SubBars []series.Candle
	// Symbol is whose bars they are and Tf their interval, "1D" for one, for the indicators that go by its trading
	// days and by the interval.
	Symbol, Tf string
	// Ctx ends the run early, between two indicators or bars; nil never does. The error is Ctx's then.
	Ctx context.Context
	// Compute, when set, is asked for the indicators the registry doesn't have, which are unknown without it.
	// The registry's own are computed as ever.
	Compute ComputeFunc
	// PointValue is what a move of 1 in the price is worth for one unit, TradingView's syminfo.pointvalue: a
	// futures contract's multiplier. 0 takes it from Symbol (PointValueOf); a negative one is unknown, and
	// counted as 1 with the costs line saying so.
	PointValue float64
}

// PointValueOf is symbol's point value as the paper account counts it (paper.TermsOf): a futures contract's
// multiplier (50 for CME_MINI:ES1!, 1,000 for NYMEX:CL1!), paper.UnknownPointValue for a futures contract
// whose multiplier TradeCraft doesn't know, and 1 for everything else.
func PointValueOf(symbol string) float64 {
	if pv := paper.TermsOf(symbol).PointValue; pv != 0 {
		return pv
	}
	return 1
}

// pointValue is the point value a run counts, what its costs line says of it ("" for 1), and whether its
// orders are in whole contracts: a futures contract's are, as TradingView truncates a percent-of-equity size
// to the symbol's minimum quantity, one contract.
func (o Options) pointValue() (pv float64, note string, whole bool) {
	pv = o.PointValue
	if pv == 0 {
		pv = PointValueOf(o.Symbol)
	}
	switch {
	case pv < 0:
		return 1, "point value unknown, counted as 1", true
	case pv == 1:
		return 1, "", false
	}
	return pv, NumString(pv) + " a point", true
}

// UnfilledNote is what a run says when a futures contract's entries weren't filled because one contract was
// worth more than the order size: unfilled is Stats.Unfilled, traded whether any entry was filled, and pv the
// symbol's point value (PointValueOf). It is "" when every entry was filled. The count isn't in it: it counts
// the signal bars that wanted an entry, and a condition that stays true asks again on every bar, so it isn't
// a number of trades missed.
func UnfilledNote(unfilled int, traded bool, pv float64) string {
	if unfilled <= 0 {
		return ""
	}
	worth := "one contract"
	if pv > 0 && pv != 1 {
		worth += " (its price × " + NumString(pv) + ")"
	}
	if traded {
		return "Some entries weren't filled: " + worth + " was worth more than the order size then. Raise the initial capital or the order size."
	}
	return "No entry was filled: " + worth + " is worth more than the order size. Raise the initial capital or the order size."
}

// wholeTol is how far under a whole number of contracts an order size may be and still be that number: the
// rounding of capital that buys exactly one contract with its commission.
const wholeTol = 1e-9

// over is the error of a run that should end early.
func (o Options) over() error {
	if o.Ctx == nil {
		return nil
	}
	return o.Ctx.Err()
}

// ---------- the tester ----------

var defaultSettings = []struct {
	key string
	val func() any
}{
	// TradingView's Properties: 100,000 of capital, no commission and no slippage (measurements 49.3).
	{"initialCapital", func() any { return 100000.0 }},
	{"positionPct", func() any { return 100.0 }},
	{"feePct", func() any { return 0.0 }},
	{"slippagePct", func() any { return 0.0 }},
	{"spreadPct", func() any { return 0.0 }},
	{"intrabar", func() any { return "worst" }},
	{"stopLossPct", func() any { return 0.0 }},
	{"takeProfitPct", func() any { return 0.0 }},
	{"trailingStopPct", func() any { return 0.0 }},
	{"exitMatch", func() any { return "all" }},
	{"maxBarsInTrade", func() any { return 0.0 }},
	// The names of the entries, TradingView's order ids: an entry's signal in the list of trades, and the
	// signal of the exit of the other side's position that it reverses.
	{"entryLongName", func() any { return "Long" }},
	{"entryShortName", func() any { return "Short" }},
	{"entryLong", func() any { return []any{} }},
	{"exitLong", func() any { return []any{} }},
	{"entryShort", func() any { return []any{} }},
	{"exitShort", func() any { return []any{} }},
}

// Settings is { ...defaults, ...strategy }: the strategy with every missing setting filled in.
func Settings(strategy any) *Object {
	s := &Object{vals: map[string]any{}}
	for _, d := range defaultSettings {
		s.Set(d.key, d.val())
	}
	var src *Object
	switch x := strategy.(type) {
	case *Object:
		src = x
	case map[string]any:
		src = ToObject(x)
	}
	for _, k := range src.Keys() {
		s.Set(k, src.vals[k])
	}
	return s
}

// thrown carries a JS throw out of the bar loop.
type thrown struct{ err error }

func throw(err error) { panic(thrown{err}) }

// rules builds s[name].map(cond).
func rules(s *Object, name string, cond func(any) (Test, error)) ([]Test, error) {
	v, _ := s.Get(name)
	list, ok := v.([]any)
	if !ok {
		if v == nil {
			return nil, errors.New("Cannot read properties of null (reading 'map')")
		}
		return nil, fmt.Errorf("s.%s.map is not a function", name)
	}
	tests := make([]Test, len(list))
	for i, r := range list {
		t, err := cond(r)
		if err != nil {
			return nil, err
		}
		tests[i] = t
	}
	return tests, nil
}

func allOf(ts []Test) func(int) bool {
	return func(i int) bool {
		if len(ts) == 0 {
			return false
		}
		for _, t := range ts {
			ok, err := t(i)
			if err != nil {
				throw(err)
			}
			if !ok {
				return false
			}
		}
		return true
	}
}

func anyOf(ts []Test) func(int) bool {
	return func(i int) bool {
		for _, t := range ts {
			ok, err := t(i)
			if err != nil {
				throw(err)
			}
			if ok {
				return true
			}
		}
		return false
	}
}

type position struct {
	side       float64 // 1 long, -1 short
	qty        float64
	entry      float64
	entryTime  int64
	entryIndex int
	reason     string
	peak       float64
	stop       float64
	hasStop    bool
	target     float64
	hasTarget  bool
}

type order struct {
	close  bool
	reason string
	side   float64
}

// Backtest runs a strategy over bars. It fails where the JS throws: an unknown operand or
// operator, an indicator that fails, rules that aren't lists.
func Backtest(bars []series.Candle, strategy any, opt Options) (res *Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			if t, ok := r.(thrown); ok {
				res, err = nil, t.err
				return
			}
			panic(r)
		}
	}()
	s := Settings(strategy)
	var inds any
	if v, _ := s.Get("indicators"); Truthy(v) {
		inds = v
	}
	cache := On(opt.Symbol, opt.Tf)
	cache.Compute = opt.Compute
	build := ConditionFn(bars, inds, cache)
	cond := func(rule any) (Test, error) {
		if err := opt.over(); err != nil {
			return nil, err
		}
		return build(rule)
	}
	exits := allOf
	if v, _ := s.Get("exitMatch"); v == "any" {
		exits = anyOf
	}
	var eL, xL, eS, xS func(int) bool
	for _, r := range []struct {
		name string
		dst  *func(int) bool
		comb func([]Test) func(int) bool
	}{{"entryLong", &eL, allOf}, {"exitLong", &xL, exits}, {"entryShort", &eS, allOf}, {"exitShort", &xS, exits}} {
		ts, err := rules(s, r.name, cond)
		if err != nil {
			return nil, err
		}
		*r.dst = r.comb(ts)
	}
	num := func(k string) float64 { return Num(Prop(s, k)) }
	on := func(k string) bool { return Truthy(Prop(s, k)) }
	fee, slip, half := num("feePct")/100, num("slippagePct")/100, num("spreadPct")/200
	positionPct := num("positionPct")
	stopLoss, takeProfit, trailing := num("stopLossPct"), num("takeProfitPct"), num("trailingStopPct")
	hasSL, hasTP, hasTrail := on("stopLossPct"), on("takeProfitPct"), on("trailingStopPct")
	maxBars := num("maxBarsInTrade")
	longName, shortName := nameOf(Prop(s, "entryLongName"), "Long"), nameOf(Prop(s, "entryShortName"), "Short")
	intrabar, _ := s.vals["intrabar"].(string)
	pv, pvNote, whole := opt.pointValue()
	unfilled := 0

	// Sub-bars inside each bar, for the magnifier: subAt[i] = [from, to) into SubBars.
	sub := opt.SubBars
	var subAt [][2]int
	covered := 0
	if intrabar == "magnifier" && len(sub) > 0 {
		j := 0
		subAt = make([][2]int, len(bars))
		for i := range bars {
			var end int64
			if i+1 < len(bars) {
				end = bars[i+1].Time
			} else if i > 0 {
				end = bars[i].Time + (bars[i].Time - bars[i-1].Time)
			} else {
				end = bars[i].Time + 86400
			}
			for j < len(sub) && sub[j].Time < bars[i].Time {
				j++
			}
			from := j
			for j < len(sub) && sub[j].Time < end {
				j++
			}
			subAt[i] = [2]int{from, j}
			if j > from {
				covered++
			}
		}
	}

	cash := num("initialCapital")
	var pos *position
	trades := []Trade{}
	equity := make([]Point, 0, len(bars))
	var pending *order

	// What the position would really fill at: the ask to buy, the bid to sell (price is the mid).
	exitQuote := func(price float64) float64 { return float64(price * (1 - float64(pos.side*half))) }
	openPos := func(i int, side, price float64, reason string) {
		fill := float64(price * (1 + float64(side*half)) * (1 + float64(side*slip)))
		alloc := (cash * positionPct) / 100
		// The order's size is of the contracts' notional, the price times the point value, as TradingView's.
		notional := float64(fill * pv)
		qty := alloc / (notional * (1 + fee))
		if whole && qty > 0 {
			if qty = math.Floor(qty + wholeTol); qty == 0 {
				unfilled++
				return
			}
		}
		if qty <= 0 {
			return
		}
		cash -= float64(qty * notional * (1 + fee))
		pos = &position{side: side, qty: qty, entry: fill, entryTime: bars[i].Time, entryIndex: i, reason: reason, peak: fill}
		if hasSL {
			pos.stop, pos.hasStop = float64(fill*(1-(side*stopLoss)/100)), true
		}
		if hasTP {
			pos.target, pos.hasTarget = float64(fill*(1+(side*takeProfit)/100)), true
		}
	}
	// settle is the position closed at fill: what comes back to the cash, and the trade. Each side pays its
	// commission on what it trades, as TradingView: the entry on qty × entry (in cost), the exit on qty × fill.
	// A short's cash comes back as the money it was opened with plus its gain, qty × (2 × entry − fill).
	// Money is the price times the point value.
	settle := func(i int, fill float64, reason string) (float64, Trade) {
		var net float64
		out, in := float64(fill*pv), float64(pos.entry*pv)
		if pos.side == 1 {
			net = float64(float64(pos.qty*out) * (1 - fee))
		} else {
			proceeds := float64(pos.qty * (float64(2*in) - out))
			net = proceeds - float64(float64(pos.qty*out)*fee)
		}
		cost := float64(pos.qty * in * (1 + fee))
		side := "short"
		if pos.side == 1 {
			side = "long"
		}
		return net, Trade{
			Side: side, EntryTime: pos.entryTime, ExitTime: bars[i].Time, EntryPrice: pos.entry, ExitPrice: fill,
			Qty: pos.qty, PnL: net - cost, PnLPct: float64(((net - cost) / cost) * 100), Bars: i - pos.entryIndex,
			EntryReason: pos.reason, ExitReason: reason, PointValue: pv,
		}
	}
	closePos := func(i int, price float64, reason string) {
		net, t := settle(i, float64(price*(1-float64(pos.side*slip))), reason)
		cash += net
		trades = append(trades, t)
		pos = nil
	}
	trail := func(p float64) {
		if pos.side == 1 {
			pos.peak = math.Max(pos.peak, p)
		} else {
			pos.peak = math.Min(pos.peak, p)
		}
		t := float64(pos.peak * (1 - (pos.side*trailing)/100))
		switch {
		case !pos.hasStop:
			pos.stop = t
		case pos.side == 1:
			pos.stop = math.Max(pos.stop, t)
		default:
			pos.stop = math.Min(pos.stop, t)
		}
		pos.hasStop = true
	}
	beyond := func(p, level float64, has, favour bool) bool {
		if !has {
			return false
		}
		if (pos.side == 1) == favour {
			return p >= level
		}
		return p <= level
	}
	// 'worst': one look at the bar, stop first when both are touched.
	worstExit := func(i int, b series.Candle) {
		hi, lo, op := exitQuote(b.High), exitQuote(b.Low), exitQuote(b.Open)
		long := pos.side == 1
		if hasTrail {
			if long {
				trail(hi)
			} else {
				trail(lo)
			}
		}
		if long && beyond(lo, pos.stop, pos.hasStop, false) {
			closePos(i, math.Min(pos.stop, op), "Stop")
		} else if !long && beyond(hi, pos.stop, pos.hasStop, false) {
			closePos(i, math.Max(pos.stop, op), "Stop")
		} else if long && beyond(hi, pos.target, pos.hasTarget, true) {
			closePos(i, math.Max(pos.target, op), "Target")
		} else if !long && beyond(lo, pos.target, pos.hasTarget, true) {
			closePos(i, math.Min(pos.target, op), "Target")
		}
	}
	// 'ohlc' and 'magnifier': walk each segment's open, near extreme, far extreme, close in order.
	walkExit := func(i int, segs []series.Candle) {
		for _, seg := range segs {
			pts := pathOf(seg)
			for k := range pts {
				pts[k] = exitQuote(pts[k])
			}
			for k, p := range pts {
				if k == 0 {
					// A segment that opens past a level gapped through it: filled at the open.
					if hasTrail {
						trail(p)
					}
					if beyond(p, pos.stop, pos.hasStop, false) {
						closePos(i, p, "Stop")
						return
					}
					if beyond(p, pos.target, pos.hasTarget, true) {
						closePos(i, p, "Target")
						return
					}
					continue
				}
				favour := p < pts[k-1]
				if pos.side == 1 {
					favour = p > pts[k-1]
				}
				if favour {
					if beyond(p, pos.target, pos.hasTarget, true) {
						closePos(i, pos.target, "Target")
						return
					}
					if hasTrail {
						trail(p)
					}
				} else if beyond(p, pos.stop, pos.hasStop, false) {
					closePos(i, pos.stop, "Stop")
					return
				}
			}
		}
	}

	walk := intrabar == "ohlc" || intrabar == "magnifier"
	for i, b := range bars {
		if i%256 == 0 {
			if err := opt.over(); err != nil {
				return nil, err
			}
		}
		// 1. fill orders decided on the previous close
		if pending != nil {
			if pending.close && pos != nil {
				closePos(i, exitQuote(b.Open), pending.reason)
			}
			if pending.side != 0 && pos == nil {
				name := longName
				if pending.side == -1 {
					name = shortName
				}
				openPos(i, pending.side, b.Open, name)
			}
			pending = nil
		}
		// 2. stops and targets inside this bar (see Intrabar)
		if pos != nil && (pos.hasStop || pos.hasTarget || hasTrail) {
			if walk {
				if i < len(subAt) && subAt[i][1] > subAt[i][0] {
					walkExit(i, sub[subAt[i][0]:subAt[i][1]])
				} else {
					walkExit(i, []series.Candle{b})
				}
			} else {
				worstExit(i, b)
			}
		}
		// 3. signals on this close -> orders for the next open
		if i < len(bars)-1 {
			switch {
			// A reversal's exit is named after the entry that reverses it, as TradingView's.
			case pos != nil && pos.side == 1 && (xL(i) || eS(i)):
				o := &order{close: true, reason: shortName}
				if xL(i) {
					o.reason = "Exit long"
				}
				if eS(i) {
					o.side = -1
				}
				pending = o
			case pos != nil && pos.side == -1 && (xS(i) || eL(i)):
				o := &order{close: true, reason: longName}
				if xS(i) {
					o.reason = "Exit short"
				}
				if eL(i) {
					o.side = 1
				}
				pending = o
			// Time exit: the position has been open maxBarsInTrade bars at this close, so it goes at the next open.
			case pos != nil && maxBars > 0 && float64(i-pos.entryIndex+1) >= maxBars:
				pending = &order{close: true, reason: "Time exit"}
			case pos == nil && eL(i):
				pending = &order{side: 1, reason: longName}
			case pos == nil && eS(i):
				pending = &order{side: -1, reason: shortName}
			}
		}
		// 4. mark to market
		mtm := 0.0
		if pos != nil {
			if c := float64(b.Close * pv); pos.side == 1 {
				mtm = float64(pos.qty * c)
			} else {
				mtm = float64(pos.qty * (float64(2*float64(pos.entry*pv)) - c))
			}
		}
		equity = append(equity, Point{Time: b.Time, Value: cash + mtm})
	}
	// A position still open is TradingView's open trade: valued at the last close, its exit's commission
	// paid, and not one of the trades.
	var open *Trade
	if pos != nil {
		net, t := settle(len(bars)-1, exitQuote(bars[len(bars)-1].Close), "")
		open = &t
		cash += net
		pos = nil
	}
	if len(equity) > 0 {
		equity[len(equity)-1].Value = cash
	}

	st := StatsWithOpen(bars, trades, open, equity, s)
	if pvNote != "" {
		st.FeesAndSlippage += ", " + pvNote
	}
	switch intrabar {
	case "magnifier":
		st.Fills = fmt.Sprintf("Bar magnifier: lower-timeframe bars inside %d of %d bars", covered, len(bars))
		if covered < len(bars) {
			st.Fills += ", the rest on the OHLC path"
		}
	case "ohlc":
		st.Fills = "OHLC path: open, nearer extreme, far extreme, close"
	default:
		st.Fills = "Stop first when a bar touches both"
	}
	st.IntrabarCovered = covered
	st.Unfilled = unfilled
	return &Result{Trades: trades, Open: open, Equity: equity, Stats: st}, nil
}

func periodsPerYear(bars []series.Candle) float64 {
	if len(bars) < 2 {
		return 252
	}
	step := float64(bars[len(bars)-1].Time-bars[0].Time) / float64(len(bars)-1)
	return (365 * 86400) / step
}

// nameOf is an entry's name: the setting when it is a string with something in it, or else def.
func nameOf(v any, def string) string {
	if n, ok := v.(string); ok && strings.TrimSpace(n) != "" {
		return n
	}
	return def
}

// StatsOf summarises a test without an open trade (JS stats). s holds the settings it reads
// (initialCapital, feePct, slippagePct, spreadPct): the strategy after Settings.
func StatsOf(bars []series.Candle, trades []Trade, equity []Point, s any) *Stats {
	return StatsWithOpen(bars, trades, nil, equity, s)
}

// StatsWithOpen is StatsOf for a test that ends with the position open (nil for none): equity's last
// value has the open P&L in it, which counts in Total PnL and not in Net profit.
func StatsWithOpen(bars []series.Candle, trades []Trade, open *Trade, equity []Point, s any) *Stats {
	start := Num(Prop(s, "initialCapital"))
	end := start
	if len(equity) > 0 {
		end = equity[len(equity)-1].Value
	}
	openPnL, openBars := 0.0, 0
	if open != nil {
		openPnL, openBars = open.PnL, open.Bars
	}
	closed := end - openPnL
	peak, maxDd := math.Inf(-1), 0.0
	for _, e := range equity {
		peak = math.Max(peak, e.Value)
		maxDd = math.Max(maxDd, (peak-e.Value)/peak)
	}
	n := len(equity) - 1
	if n < 0 {
		n = 0
	}
	div := float64(n)
	if n == 0 {
		div = 1
	}
	rets := make([]float64, n)
	sum := 0.0
	for i := range rets {
		rets[i] = equity[i+1].Value/equity[i].Value - 1
		sum += rets[i]
	}
	mean := sum / div
	sq, down := 0.0, 0.0
	for _, r := range rets {
		d := r - mean
		sq += float64(d * d)
		m := math.Min(r, 0)
		down += float64(m * m)
	}
	sd := math.Sqrt(sq / div)
	downside := math.Sqrt(down / div)
	ppy := periodsPerYear(bars)
	var wins, losses []Trade
	grossWin, lossSum := 0.0, 0.0
	for _, t := range trades {
		if t.PnL > 0 {
			wins = append(wins, t)
			grossWin += t.PnL
		} else if t.PnL <= 0 {
			losses = append(losses, t)
			lossSum += t.PnL
		}
	}
	grossLoss := -lossSum
	years := 0.0
	if len(bars) > 1 {
		years = float64(bars[len(bars)-1].Time-bars[0].Time) / (365 * 86400)
	}
	inMarket := openBars
	for _, t := range trades {
		inMarket += t.Bars
	}
	nan := math.NaN()
	r2 := func(v float64) jsonx.F { return jsonx.F(Round(v, 2)) }
	avgPct := func(ts []Trade) jsonx.F {
		if len(ts) == 0 {
			return jsonx.F(nan)
		}
		a := 0.0
		for _, t := range ts {
			a += t.PnLPct
		}
		return r2(a / float64(len(ts)))
	}
	st := &Stats{
		NetProfit:      r2(closed - start),
		NetProfitPct:   r2(((closed - start) / start) * 100),
		OpenPnL:        r2(openPnL),
		TotalPnL:       r2(end - start),
		TotalPnLPct:    r2(((end - start) / start) * 100),
		BuyHoldPct:     jsonx.F(nan),
		CagrPct:        jsonx.F(nan),
		TotalTrades:    len(trades),
		WinRatePct:     jsonx.F(nan),
		MaxDrawdownPct: r2(maxDd * 100),
		AvgTradePct:    avgPct(trades),
		AvgWinPct:      avgPct(wins),
		AvgLossPct:     avgPct(losses),
		LargestWin:     jsonx.F(nan),
		LargestLoss:    jsonx.F(nan),
		Sharpe:         jsonx.F(nan),
		Sortino:        jsonx.F(nan),
		ExposurePct:    jsonx.F(nan),
	}
	if len(bars) > 0 {
		first, last := bars[0].Close, bars[len(bars)-1].Close
		st.BuyHoldPct = r2(((last - first) / first) * 100)
		st.ExposurePct = r2((float64(inMarket) / float64(len(bars))) * 100)
	}
	if years > 0 && closed > 0 { // of the net profit, as the open P&L is in Total PnL alone
		st.CagrPct = r2((math.Pow(closed/start, 1/years) - 1) * 100)
	}
	if len(trades) > 0 {
		st.WinRatePct = r2((float64(len(wins)) / float64(len(trades))) * 100)
	}
	switch {
	case grossLoss > 0:
		st.ProfitFactor = r2(grossWin / grossLoss)
	case len(wins) > 0 || len(trades) == 0: // no loss to divide by, or no closed trade at all: none
		st.ProfitFactor = jsonx.F(nan)
	default:
		st.ProfitFactor = 0
	}
	if len(wins) > 0 {
		m := math.Inf(-1)
		for _, t := range wins {
			m = math.Max(m, t.PnL)
		}
		st.LargestWin = r2(m)
	}
	if len(losses) > 0 {
		m := math.Inf(1)
		for _, t := range losses {
			m = math.Min(m, t.PnL)
		}
		st.LargestLoss = r2(m)
	}
	if sd > 0 {
		st.Sharpe = r2((mean / sd) * math.Sqrt(ppy))
	}
	if downside > 0 {
		st.Sortino = r2((mean / downside) * math.Sqrt(ppy))
	}
	st.FeesAndSlippage = String(Prop(s, "feePct")) + "% fee + " + String(Prop(s, "slippagePct")) + "% slippage per side"
	if sp := Prop(s, "spreadPct"); Truthy(sp) {
		st.FeesAndSlippage += " + " + String(sp) + "% spread"
	}
	return st
}

// csvField is a CSV field as RFC 4180 writes it: in double quotes, with each of its own doubled, when it
// has a comma, a double quote or a line break; as it is otherwise.
func csvField(s string) string {
	if !strings.ContainsAny(s, ",\"\r\n") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// csvPointValue is a trade's point value in the CSV: 1 for one without (a share's, a coin's).
func csvPointValue(pv float64) float64 {
	if pv == 0 {
		return 1
	}
	return pv
}

// TradesCSV is the trade list as CSV, one row per trade. A field with a comma, a quote or a line break, as
// an entry's name can have, is quoted (csvField).
func TradesCSV(trades []Trade) string {
	var b strings.Builder
	b.WriteString("side,entry_time,exit_time,entry_price,exit_price,qty,pnl,pnl_pct,bars,entry_reason,exit_reason,point_value")
	iso := func(t int64) string { return time.Unix(t, 0).UTC().Format("2006-01-02T15:04:05.000Z") }
	for _, t := range trades {
		b.WriteByte('\n')
		b.WriteString(strings.Join([]string{
			t.Side, iso(t.EntryTime), iso(t.ExitTime), NumString(t.EntryPrice), NumString(t.ExitPrice),
			NumString(t.Qty), ToFixed(t.PnL, 2), ToFixed(t.PnLPct, 2), NumString(float64(t.Bars)),
			csvField(t.EntryReason), csvField(t.ExitReason), NumString(csvPointValue(t.PointValue)),
		}, ","))
	}
	return b.String()
}
