package alerts

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
)

// ChannelOps are TradingView's channel operators: right and right2 bound the channel, in either order, and
// its edges are inside it.
var ChannelOps = []string{"enteringChannel", "exitingChannel", "insideChannel", "outsideChannel"}

// MovingOps are TradingView's Moving Up and Moving Down, by a value or a percentage (right) within a number
// of bars (bars): from the lowest (or highest) of the bars before, to this one.
var MovingOps = []string{"movingUp", "movingDown", "movingUpPct", "movingDownPct"}

// Ops are the operators an alert condition can use: the strategy tester's, then TradingView's channel and
// moving ones.
var Ops = slices.Concat(backtest.Ops, ChannelOps, MovingOps)

// opWords are the operators as TradingView's Create Alert dialog names them. Ours that it hasn't (>= and <=)
// are in our words.
var opWords = map[string]string{
	">": "Greater Than", "<": "Less Than", ">=": "Greater Than Or Equal To", "<=": "Less Than Or Equal To",
	"crossesAbove": "Crossing Up", "crossesBelow": "Crossing Down", "crosses": "Crossing",
	"enteringChannel": "Entering Channel", "exitingChannel": "Exiting Channel", "insideChannel": "Inside Channel",
	"outsideChannel": "Outside Channel", "movingUp": "Moving Up", "movingDown": "Moving Down",
	"movingUpPct": "Moving Up %", "movingDownPct": "Moving Down %",
}

// env is where an alert's operands that the strategy tester doesn't know are read from, at a check. nil (as
// in Validate) gives such an operand no values, so that only its shape is checked.
type env struct {
	// compare is a compare symbol's bars of the alert's interval, the oldest first.
	compare func(symbol string) ([]series.Candle, error)
	// metric is a valuation metric's values by report date.
	metric func(metric, period string) ([]MetricPoint, error)
}

// kind is what an operand is: "" for one the strategy tester resolves.
func kind(v any) string {
	if !backtest.IsObject(v) {
		return ""
	}
	switch {
	case backtest.Prop(v, "financial") != backtest.Undefined:
		return "financial"
	case backtest.Truthy(backtest.Prop(v, "line")):
		return ""
	case backtest.Prop(v, "symbol") != backtest.Undefined:
		return "compare"
	}
	return ""
}

// priceFields are the fields of a compare symbol's bars that an operand can name.
var priceFields = []string{"open", "high", "low", "close", "volume", "hl2", "hlc3", "ohlc4"}

// stepped is values that step at times, on bars: each bar has the last value from at or before its time, NaN
// before the first.
func stepped(bars []series.Candle, times []int64, values []float64) []float64 {
	out := make([]float64, len(bars))
	j := -1
	for i, b := range bars {
		for j+1 < len(times) && times[j+1] <= b.Time {
			j++
		}
		if j < 0 {
			out[i] = math.NaN()
		} else {
			out[i] = values[j]
		}
	}
	return out
}

// field is f of bar b.
func field(b series.Candle, f string) float64 {
	switch f {
	case "open":
		return b.Open
	case "high":
		return b.High
	case "low":
		return b.Low
	case "volume":
		return b.Volume
	case "hl2":
		return (b.High + b.Low) / 2
	case "hlc3":
		return (b.High + b.Low + b.Close) / 3
	case "ohlc4":
		return (b.Open + b.High + b.Low + b.Close) / 4
	}
	return b.Close
}

// operandFn resolves an operand into its value at bar i (NaN where it has none).
func operandFn(bars []series.Candle, get func(any) (func(int) float64, error), e *env) func(any) (func(int) float64, error) {
	none := func(int) float64 { return math.NaN() }
	return func(v any) (func(int) float64, error) {
		switch kind(v) {
		case "financial":
			if e == nil || e.metric == nil {
				return none, nil
			}
			id, period := backtest.String(backtest.Prop(v, "financial")), backtest.String(backtest.Prop(v, "period"))
			asked := id
			if slices.Contains(derived, id) {
				asked, period = epsMetric, "TTM" // P/E and earnings yield are on the trailing year, as TradingView's are
			}
			points, err := e.metric(asked, period)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", id, err)
			}
			times, values := make([]int64, len(points)), make([]float64, len(points))
			for i, p := range points {
				times[i], values[i] = p.Time, p.Value
			}
			s := stepped(bars, times, values)
			switch id {
			case "price_earnings":
				for i, eps := range s {
					if s[i] = math.NaN(); eps > 0 {
						s[i] = bars[i].Close / eps
					}
				}
			case "earnings_yield":
				for i, eps := range s {
					if s[i] = math.NaN(); bars[i].Close > 0 && !math.IsNaN(eps) {
						s[i] = eps / bars[i].Close * 100
					}
				}
			}
			return func(i int) float64 { return s[i] }, nil
		case "compare":
			if e == nil || e.compare == nil {
				return none, nil
			}
			other, err := e.compare(backtest.String(backtest.Prop(v, "symbol")))
			if err != nil {
				return nil, err
			}
			f := backtest.String(orValue(backtest.Prop(v, "field"), "close"))
			times, values := make([]int64, len(other)), make([]float64, len(other))
			for i, b := range other {
				times[i], values[i] = b.Time, field(b, f)
			}
			s := stepped(bars, times, values)
			return func(i int) float64 { return s[i] }, nil
		}
		return get(v)
	}
}

// conditionFn builds an alert's condition tests over bars: the strategy tester's for its operators and
// operands, and the alerts' own for the channel and moving operators and the financial and compare operands.
func conditionFn(bars []series.Candle, indicators any, cache *backtest.Cache, e *env) func(rule any) (backtest.Test, error) {
	tester := backtest.ConditionFn(bars, indicators, cache)
	get := operandFn(bars, backtest.ResolveSeries(bars, indicators, cache), e)
	return func(rule any) (backtest.Test, error) {
		if backtest.IsNullish(rule) {
			return tester(rule) // its error
		}
		op, _ := backtest.Prop(rule, "op").(string)
		left, right := backtest.Prop(rule, "left"), backtest.Prop(rule, "right")
		if slices.Contains(backtest.Ops, op) && kind(left) == "" && kind(right) == "" {
			return tester(rule)
		}
		L, err := get(left)
		if err != nil {
			return nil, err
		}
		R, err := get(right)
		if err != nil {
			return nil, err
		}
		switch {
		case slices.Contains(ChannelOps, op):
			R2, err := get(backtest.Prop(rule, "right2"))
			if err != nil {
				return nil, err
			}
			return channel(op, L, R, R2), nil
		case slices.Contains(MovingOps, op):
			return moving(op, L, R, int(backtest.Num(backtest.Prop(rule, "bars")))), nil
		case slices.Contains(backtest.Ops, op):
			return compareTest(op, L, R), nil
		}
		return func(int) (bool, error) {
			return false, fmt.Errorf("Unknown operator %q", backtest.String(backtest.Prop(rule, "op")))
		}, nil
	}
}

// compareTest is the strategy tester's operators on series it doesn't resolve itself, as it works them out.
func compareTest(op string, L, R func(int) float64) backtest.Test {
	return func(i int) (bool, error) {
		l, r := L(i), R(i)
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
			return i > 0 && l > r && L(i-1) <= R(i-1), nil
		case "crossesBelow":
			return i > 0 && l < r && L(i-1) >= R(i-1), nil
		}
		return i > 0 && ((l > r && L(i-1) <= R(i-1)) || (l < r && L(i-1) >= R(i-1))), nil
	}
}

// channel is a channel operator's test.
func channel(op string, L, R, R2 func(int) float64) backtest.Test {
	// in is whether bar i is inside the channel, and whether that can be said at all.
	in := func(i int) (inside, known bool) {
		l, a, b := L(i), R(i), R2(i)
		if math.IsNaN(l) || math.IsNaN(a) || math.IsNaN(b) {
			return false, false
		}
		return l >= min(a, b) && l <= max(a, b), true
	}
	return func(i int) (bool, error) {
		now, ok := in(i)
		if !ok {
			return false, nil
		}
		switch op {
		case "insideChannel":
			return now, nil
		case "outsideChannel":
			return !now, nil
		}
		if i == 0 {
			return false, nil
		}
		was, ok := in(i - 1)
		if !ok {
			return false, nil
		}
		if op == "enteringChannel" {
			return now && !was, nil
		}
		return !now && was, nil
	}
}

// moving is a moving operator's test: by right, as a value or a percentage, from the lowest (up) or highest
// (down) of the n bars before.
func moving(op string, L, R func(int) float64, n int) backtest.Test {
	return func(i int) (bool, error) {
		if n < 1 || i-n < 0 {
			return false, nil
		}
		l, r := L(i), R(i)
		if math.IsNaN(l) || math.IsNaN(r) {
			return false, nil
		}
		up := op == "movingUp" || op == "movingUpPct"
		from := math.NaN()
		for k := i - n; k < i; k++ {
			v := L(k)
			if math.IsNaN(v) {
				continue
			}
			if math.IsNaN(from) || up && v < from || !up && v > from {
				from = v
			}
		}
		if math.IsNaN(from) {
			return false, nil
		}
		by := l - from
		if !up {
			by = from - l
		}
		if strings.HasSuffix(op, "Pct") {
			if from == 0 {
				return false, nil
			}
			by = by / math.Abs(from) * 100
		}
		return by >= r, nil
	}
}

// validOperands refuses a condition whose operator needs what it hasn't got, or an operand of the alerts' own
// in a shape that can't be read.
func validOperands(c any) error {
	op, _ := backtest.Prop(c, "op").(string)
	if slices.Contains(ChannelOps, op) {
		if r2 := backtest.Prop(c, "right2"); backtest.IsNullish(r2) || r2 == "" {
			return bad("A channel needs its other bound in right2")
		}
	}
	if slices.Contains(MovingOps, op) {
		n, ok := backtest.Prop(c, "bars").(float64)
		if !ok || n < 1 || n != math.Trunc(n) || n > 5000 {
			return bad("%s needs the number of bars it moves within, in bars: a whole number from 1 to 5000", opWords[op])
		}
	}
	for _, side := range []string{"left", "right", "right2"} {
		v := backtest.Prop(c, side)
		switch kind(v) {
		case "financial":
			if err := validFinancial(v); err != nil {
				return err
			}
		case "compare":
			s, ok := backtest.Prop(v, "symbol").(string)
			if !ok || strings.TrimSpace(s) == "" {
				return bad("A compare symbol's operand needs the symbol")
			}
			if f := backtest.Prop(v, "field"); f != backtest.Undefined && !slices.Contains(priceFields, backtest.String(f)) {
				return bad("A compare symbol's field is one of %s", strings.Join(priceFields, ", "))
			}
		}
	}
	return nil
}

// IntervalDependent is false for a price alert: one condition, the symbol's price (close) against a number,
// no indicator, drawing, compare or financial operand. Such an alert offers Only Once and Every Time.
func IntervalDependent(a *backtest.Object) bool {
	conds := ConditionsOf(a)
	if len(conds) != 1 {
		return true
	}
	c := conds[0]
	if backtest.IsNullish(c) || backtest.Prop(c, "figure") != backtest.Undefined {
		return true
	}
	if l := backtest.Prop(c, "left"); l != "close" && l != backtest.Undefined {
		return true
	}
	isNumber := func(v any) bool {
		switch x := v.(type) {
		case float64:
			return true
		case string:
			return strings.TrimSpace(x) != "" && !math.IsNaN(backtest.StrNum(x))
		}
		return false
	}
	if !isNumber(backtest.Prop(c, "right")) {
		return true
	}
	op, _ := backtest.Prop(c, "op").(string)
	if slices.Contains(ChannelOps, op) && !isNumber(backtest.Prop(c, "right2")) {
		return true
	}
	return false
}

// errPriceTrigger is why a price alert can't fire once per bar.
var errPriceTrigger = errors.New("A price alert fires Only Once or Every Time (oncePerMinute). Once Per Bar and Once Per Bar Close are for alerts on an indicator, a drawing, another symbol or a financial figure, which go by an interval")

// operandName is an operand in an alert's description.
func operandName(o any) string {
	switch kind(o) {
	case "financial":
		id := backtest.String(backtest.Prop(o, "financial"))
		name := valuationNames[id]
		if name == "" {
			name = id
		}
		return name + " (" + backtest.String(backtest.Prop(o, "period")) + ")"
	case "compare":
		return backtest.String(backtest.Prop(o, "symbol")) + " " + backtest.String(orValue(backtest.Prop(o, "field"), "close"))
	}
	if backtest.IsObject(o) && backtest.Truthy(backtest.Prop(o, "line")) {
		return "your drawn line"
	}
	return backtest.String(o)
}

// describeCondition is one condition in TradingView's words.
func describeCondition(c any) string {
	if backtest.Prop(c, "figure") != backtest.Undefined {
		return describeFigure(c)
	}
	op := backtest.Prop(c, "op")
	word := backtest.String(op)
	s, _ := op.(string)
	if opWords[s] != "" {
		word = opWords[s]
	}
	text := operandName(backtest.Prop(c, "left")) + " " + word + " " + operandName(backtest.Prop(c, "right"))
	switch {
	case slices.Contains(ChannelOps, s):
		text += " and " + operandName(backtest.Prop(c, "right2"))
	case slices.Contains(MovingOps, s):
		text += " within " + backtest.String(backtest.Prop(c, "bars")) + " bars"
	}
	return text
}

// checking is the data of one check's operands that the strategy tester doesn't resolve, fetched once. With
// offline set (the caller holds m.mu), only what was fetched is given.
type checking struct {
	m       *Manager
	ctx     context.Context
	symbol  string
	tf      string
	bars    func(symbol string) []series.Candle // a stream's own window of a compare symbol, or nil
	offline bool
	compare map[string]fetched[[]series.Candle]
	metric  map[string]fetched[[]MetricPoint]
}

type fetched[T any] struct {
	v   T
	err error
}

// checkEnv is the operands' data for a check of symbol on tf. bars gives a compare symbol's bars that a
// stream holds; without them they are loaded.
func (m *Manager) checkEnv(ctx context.Context, symbol, tf string, bars func(string) []series.Candle) *checking {
	return &checking{m: m, ctx: ctx, symbol: symbol, tf: tf, bars: bars,
		compare: map[string]fetched[[]series.Candle]{}, metric: map[string]fetched[[]MetricPoint]{}}
}

var errNotFetched = errors.New("its data is being fetched: the next check has it")

func (c *checking) env() *env {
	return &env{
		compare: func(symbol string) ([]series.Candle, error) {
			if f, ok := c.compare[symbol]; ok {
				return f.v, f.err
			}
			if c.offline {
				return nil, errNotFetched
			}
			var f fetched[[]series.Candle]
			if c.bars != nil {
				f.v = c.bars(symbol)
			}
			if f.v == nil {
				ch, err := c.m.candles(c.ctx, symbol, c.tf, MinBars)
				f.v, f.err = ch.Candles, err
				if err != nil {
					f.err = fmt.Errorf("couldn't load %s to compare with: %w", symbol, err)
				}
			}
			c.compare[symbol] = f
			return f.v, f.err
		},
		metric: func(metric, period string) ([]MetricPoint, error) {
			k := metric + "|" + period
			if f, ok := c.metric[k]; ok {
				return f.v, f.err
			}
			if c.offline {
				return nil, errNotFetched
			}
			v, err := c.m.metricSeries(c.ctx, c.symbol, metric, period)
			c.metric[k] = fetched[[]MetricPoint]{v, err}
			return v, err
		},
	}
}
