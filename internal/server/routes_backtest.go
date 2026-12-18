package server

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"runtime"
	"sync"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/providers"
	"tradecraft/internal/quant"
	"tradecraft/internal/series"
)

// The strategy tester on the server (POST /api/backtest, docs/api.md) and the screener's rule
// scan (POST /api/scan). Same rule format as the tester panel.
func init() {
	register(func(s *Server) {
		s.api("POST /api/scan", heavyRoute(Scan))
		s.api("POST /api/backtest", heavyRoute(Backtest))
	})
}

// A strategy or a scan has at most maxIndicators indicators and maxRules conditions.
const (
	maxIndicators = 50
	maxRules      = 200
)

// heavy has room for the backtests and scans that run at once: the host's, and those of the paired devices
// together, which then can't keep the host waiting. A paired device's run also ends after heavyTime.
var heavy = struct{ host, paired chan struct{} }{make(chan struct{}, max(4, runtime.GOMAXPROCS(0))), make(chan struct{}, 2)}

var heavyTime = 2 * time.Minute

// heavyRoute is run once there is room for it, with a context that ends with the request.
func heavyRoute(run func(context.Context, *backtest.Object) (any, error)) APIFunc {
	return func(r *http.Request) (any, error) {
		body, err := readObject(r, 2e6)
		if err != nil {
			return nil, err
		}
		return heavyRun(r, func(ctx context.Context) (any, error) { return run(ctx, body) })
	}
}

// heavyRun runs run once there is room for it, with a context that ends with the request, and for a paired
// browser after heavyTime.
func heavyRun(r *http.Request, run func(context.Context) (any, error)) (any, error) {
	ctx, slots := r.Context(), heavy.host
	if !fromHost(r) {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, heavyTime)
		defer cancel()
		slots = heavy.paired
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, errOverTime()
	}
	v, err := run(ctx)
	if err != nil && ctx.Err() != nil {
		return nil, errOverTime()
	}
	return v, err
}

// errOverTime is the answer to a run that its context ended. Only one that took too long still has a reader.
func errOverTime() error {
	return Errorf(503, "This took longer than the %.0f minutes a paired browser has, so it was stopped. Try fewer symbols or bars, or run it on the computer TradeCraft runs on", heavyTime.Minutes())
}

// tooMany refuses more indicators or conditions than a run takes.
func tooMany(indicators any, rules int) error {
	n := 0
	switch x := indicators.(type) {
	case *backtest.Object:
		n = x.Len()
	case []any:
		n = len(x)
	}
	if n > maxIndicators {
		return Errorf(400, "A strategy or a scan can have up to %d indicators, and this one has %d", maxIndicators, n)
	}
	if rules > maxRules {
		return Errorf(400, "A strategy or a scan can have up to %d conditions, and this one has %d", maxRules, rules)
	}
	return nil
}

// readObject reads a JSON object body as server.js's readBody does, keeping its key order (it
// decides which settings quantChecks varies). An empty body is {}.
func readObject(r *http.Request, limit int64) (*backtest.Object, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, Errorf(400, "Couldn't read the request")
	}
	if int64(len(b)) > limit {
		return nil, Errorf(413, "Request too large")
	}
	if len(b) == 0 {
		return backtest.NewObject(), nil
	}
	v, err := backtest.Decode(b)
	if err != nil {
		return nil, Errorf(400, "The request body isn't valid JSON")
	}
	o, ok := v.(*backtest.Object)
	if !ok {
		return nil, Errorf(400, "The request body must be a JSON object")
	}
	return o, nil
}

// orValue is a || b.
func orValue(a, b any) any {
	if backtest.Truthy(a) {
		return a
	}
	return b
}

// limitOf is Math.max(10, Math.min(Number(v) || 1500, 50000)), as getCandles takes it.
func limitOf(v any) int {
	n := backtest.Num(v)
	if math.IsNaN(n) || n == 0 {
		n = 1500
	}
	n = math.Max(10, math.Min(n, series.MaxBars))
	return int(n)
}

// scanRow is one symbol's result: { symbol, pass, passes, close } or { symbol, error }.
type scanRow struct {
	Symbol any      `json:"symbol"`
	Pass   *bool    `json:"pass,omitempty"`
	Passes []bool   `json:"passes,omitempty"`
	Close  *jsonx.F `json:"close,omitempty"`
	Error  *string  `json:"error,omitempty"`
}

func (r scanRow) MarshalJSON() ([]byte, error) {
	if r.Error != nil {
		return backtest.Marshal(backtest.NewObject("symbol", r.Symbol, "error", *r.Error))
	}
	return jsonx.Marshal(struct {
		Symbol any     `json:"symbol"`
		Pass   bool    `json:"pass"`
		Passes []bool  `json:"passes"`
		Close  jsonx.F `json:"close"`
	}{rawJSON{r.Symbol}, *r.Pass, r.Passes, *r.Close})
}

// rawJSON writes a decoded JSON value as JSON.stringify would.
type rawJSON struct{ v any }

func (r rawJSON) MarshalJSON() ([]byte, error) { return backtest.Marshal(r.v) }

// mapLimit runs fn over n items with at most limit at a time, results in order.
func mapLimit[T any](n, limit int, fn func(i int) T) []T {
	out := make([]T, n)
	var mu sync.Mutex
	next := 0
	var wg sync.WaitGroup
	for w := 0; w < min(limit, n); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				k := next
				next++
				mu.Unlock()
				if k >= n {
					return
				}
				out[k] = fn(k)
			}
		}()
	}
	wg.Wait()
	return out
}

// Scan is POST /api/scan for a decoded body: { symbols, tf, indicators, rules }. tradecraft-cli
// calls it in-process. Errors carry the status the route answers with (*HTTPError).
func Scan(ctx context.Context, body *backtest.Object) (any, error) {
	symbols, ok := backtest.Prop(body, "symbols").([]any)
	rulesV := backtest.Prop(body, "rules")
	if backtest.IsNullish(rulesV) {
		rulesV = []any{}
	}
	rules, rulesOK := rulesV.([]any)
	if !ok || !rulesOK {
		return nil, Errorf(400, "Send { symbols: [...], rules: [...] }")
	}
	if len(symbols) > 150 {
		symbols = symbols[:150]
	}
	tf := backtest.String(orValue(backtest.Prop(body, "tf"), "1D"))
	var indicators any
	if v := backtest.Prop(body, "indicators"); backtest.Truthy(v) {
		indicators = v
	}
	if err := tooMany(indicators, len(rules)); err != nil {
		return nil, err
	}
	rows := mapLimit(len(symbols), 4, func(k int) scanRow {
		symbol := symbols[k]
		pass, passes, close, err := scanOne(ctx, symbol, tf, indicators, rules)
		if err != nil {
			msg := err.Error()
			return scanRow{Symbol: symbol, Error: &msg}
		}
		c := jsonx.F(close)
		return scanRow{Symbol: symbol, Pass: &pass, Passes: passes, Close: &c}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

// scanCandles loads a scan's bars; a test gives its own.
var scanCandles = providers.GetCandles

func scanOne(ctx context.Context, symbol any, tf string, indicators any, rules []any) (bool, []bool, float64, error) {
	if err := ctx.Err(); err != nil {
		return false, nil, 0, err
	}
	needs := alerts.NeedsOf(indicators, rules, backtest.String(symbol), tf)
	// Behind a chart on screen, live polls, the watchlist and the alerts: a scan can ask for many bars of many
	// symbols.
	chart, err := scanCandles(providers.WithPriority(ctx, providers.PriorityScreener), backtest.String(symbol), tf, needs.Load(time.Now()))
	if err != nil {
		return false, nil, 0, err
	}
	candles, needs := chart.Candles, needs.Of(chart.Symbol)
	build := backtest.ConditionFn(candles, indicators, backtest.On(chart.Symbol, tf))
	i := len(candles) - 1
	passes := make([]bool, len(rules))
	all := true
	for k, rule := range rules {
		if err := ctx.Err(); err != nil {
			return false, nil, 0, err
		}
		test, err := build(rule)
		if err != nil {
			return false, nil, 0, err
		}
		if why := needs.Short(rule, candles, i, chart.Reached, tf); why != "" {
			return false, nil, 0, errors.New(why)
		}
		ok, err := test(i)
		if err != nil {
			return false, nil, 0, err
		}
		passes[k] = ok
		all = all && ok
	}
	if i < 0 {
		return false, nil, 0, errors.New("Cannot read properties of undefined (reading 'close')")
	}
	return all, passes, candles[i].Close, nil
}

// backtestReply is POST /api/backtest's answer.
type backtestReply struct {
	Symbol      string           `json:"symbol"`
	Tf          rawJSON          `json:"tf"`
	Provider    string           `json:"provider"`
	Bars        int              `json:"bars"`
	From        int64            `json:"from"`
	To          int64            `json:"to"`
	Stats       *backtest.Stats  `json:"stats"`
	Trades      []backtest.Trade `json:"trades"`
	OpenTrade   *backtest.Trade  `json:"openTrade"` // the position still open after the last bar, or null
	Equity      []backtest.Point `json:"equity,omitempty"`
	QuantChecks *quantReply      `json:"quantChecks,omitempty"`
}

type quantGate struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Pass  bool   `json:"pass"`
}

type quantReply struct {
	Passed      int                     `json:"passed"`
	Total       int                     `json:"total"`
	Gates       []quantGate             `json:"gates"`
	WalkForward *quant.WalkForward      `json:"walkForward"`
	MonteCarlo  *quant.MonteCarloResult `json:"monteCarlo"`
}

// Backtest is POST /api/backtest for a decoded body (backtest.Decode keeps its key order, which
// decides the settings the quant checks vary). tradecraft-cli calls it in-process. Errors carry the
// status the route answers with (*HTTPError, or an upstream *httpx.Error).
func Backtest(ctx context.Context, body *backtest.Object) (any, error) {
	strategy, isObj := backtest.Prop(body, "strategy").(*backtest.Object)
	if !backtest.Truthy(backtest.Prop(body, "symbol")) || !isObj {
		return nil, Errorf(400, "Send { symbol, tf, strategy: { indicators, entryLong, exitLong, ... } }")
	}
	conditions := 0
	for _, k := range []string{"entryLong", "exitLong", "entryShort", "exitShort"} {
		list, _ := backtest.Prop(strategy, k).([]any)
		conditions += len(list)
	}
	if err := tooMany(backtest.Prop(strategy, "indicators"), conditions); err != nil {
		return nil, err
	}
	tfV := orValue(backtest.Prop(body, "tf"), "1D")
	tf := backtest.String(tfV)
	chart, err := providers.GetCandles(ctx, backtest.String(backtest.Prop(body, "symbol")), tf, limitOf(orValue(backtest.Prop(body, "limit"), 1500.0)))
	if err != nil {
		return nil, err
	}
	providers.Want(ctx, chart.Symbol, "backtest")
	candles := chart.Candles
	if len(candles) < 2 {
		return nil, Errorf(422, "Not enough bars to test on")
	}
	var sub []series.Candle
	if v, _ := strategy.Get("intrabar"); v == "magnifier" {
		sec := series.MustParseTf(tf).Seconds
		first, last := candles[0].Time, candles[len(candles)-1].Time
		span := last - first + sec
		if m, ok := backtest.MagnifierTf(sec, span, 0); ok {
			lim := int(math.Ceil(float64(span)/float64(m.Seconds))) + 10
			sc, err := providers.GetCandles(ctx, chart.Symbol, m.Tf, lim)
			if err != nil {
				return nil, err
			}
			for _, c := range sc.Candles {
				if c.Time >= first && c.Time < last+sec {
					sub = append(sub, c)
				}
			}
		}
	}
	res, err := backtest.Backtest(candles, strategy, backtest.Options{SubBars: sub, Symbol: chart.Symbol, Tf: tf, Ctx: ctx})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, Errorf(400, "%s", err.Error())
	}
	reply := backtestReply{
		Symbol: chart.Symbol, Tf: rawJSON{tfV}, Provider: chart.Provider, Bars: len(candles),
		From: candles[0].Time, To: candles[len(candles)-1].Time, Stats: res.Stats, Trades: res.Trades,
		OpenTrade: res.Open,
	}
	if backtest.Truthy(backtest.Prop(body, "equity")) {
		reply.Equity = res.Equity
	}
	if backtest.Truthy(backtest.Prop(body, "quantChecks")) {
		q, err := quant.QuantChecks(candles, strategy, quant.Options{SubBars: sub, Symbol: chart.Symbol, Tf: tf, Ctx: ctx})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, Errorf(400, "%s", err.Error())
		}
		gates := make([]quantGate, len(q.Gates))
		for k, g := range q.Gates {
			gates[k] = quantGate{g.Label, g.Value, g.Pass}
		}
		reply.QuantChecks = &quantReply{Passed: q.Passed, Total: len(q.Gates), Gates: gates, WalkForward: q.WalkForward, MonteCarlo: q.MonteCarlo}
	}
	return reply, nil
}
