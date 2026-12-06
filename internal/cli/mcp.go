package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tradecraft/internal/jsonx"
)

// The MCP server: the CLI's operations as tools for AI agents, over stdio. Every tool reads,
// except alerts_add and alerts_remove. Nothing places orders, arms strategies or touches the PTQ
// connector.

const mcpInstructions = `TradeCraft is a local trading terminal. These tools read market data (crypto, US stocks and ETFs, forex, futures, Deriv synthetics, the user's CSV imports), run TradeCraft's indicators, backtest rule-based strategies with quant checks, scan and screen markets, and read news, company financials and calendars. They are for research: nothing here places orders or trades. The only tools that change anything are alerts_add and alerts_remove.

Symbols are EXCHANGE:TICKER (BINANCE:BTCUSDT, US:AAPL, FX:EURUSD, CME:NQ1!, CSV:MYFILE) or plain tickers (btc, aapl, eurusd) that are resolved for you; search_symbols finds them. Timeframes: 1m 5m 15m 1h 4h 1D 1W 1M, or custom ones like 7m, 2h, 3D. Times in results are UTC: YYYY-MM-DD for daily and longer bars, YYYY-MM-DDTHH:MMZ for intraday ones. Results with columns and rows list one bar per row, oldest first.

To test an idea: list_indicators to find ids and inputs, compute_indicator to look at values, then backtest with quantChecks true. A backtest shows how rules did on past prices; it doesn't say whether the result was luck, which is what the quant checks are for.`

const strategyFormat = `The strategy is TradeCraft's JSON rule format, the one its tester's "Edit as JSON" shows:
{"indicators": {"fast": {"id": "ema", "params": {"length": 9}}, "slow": {"id": "ema", "params": {"length": 21}}},
 "entryLong": [{"left": "fast", "op": "crossesAbove", "right": "slow"}],
 "exitLong": [{"left": "fast", "op": "crossesBelow", "right": "slow"}],
 "stopLossPct": 5, "feePct": 0.1, "slippagePct": 0.05}
Entry conditions must all be true; exits too unless "exitMatch": "any". Also entryShort/exitShort, takeProfitPct, trailingStopPct, maxBarsInTrade, spreadPct, intrabar ("worst", "ohlc" or "magnifier"). Operators: > < >= <= crossesAbove crossesBelow crosses. Operands: a number, a price field (open high low close volume hl2 hlc3 ohlc4), an indicator key, or key.output such as macd.signal. Signals use a bar's close and fill at the next bar's open. Indicator ids and inputs come from list_indicators.`

var (
	readOnly = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(true)}
	local    = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)}
)

func ptr[T any](v T) *T { return &v }

// toolResult is a tool's answer as compact JSON text.
func toolResult(v any) (*mcp.CallToolResult, error) {
	var b []byte
	switch x := v.(type) {
	case json.RawMessage:
		b = x
	default:
		var err error
		if b, err = jsonx.Marshal(v); err != nil {
			return nil, err
		}
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil
}

// addTool registers a tool whose arguments the SDK decodes and checks against In's schema.
func addTool[In any](s *mcp.Server, t *mcp.Tool, fn func(ctx context.Context, in In) (any, error)) {
	mcp.AddTool(s, t, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		v, err := fn(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		res, err := toolResult(v)
		return res, nil, err
	})
}

// addRawTool registers a tool that gets its arguments as sent, so JSON objects keep their key
// order (a strategy's order decides which settings the quant checks vary). Schema is In's.
func addRawTool[In any](s *mcp.Server, t *mcp.Tool, fn func(ctx context.Context, args json.RawMessage) (any, error)) {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err)
	}
	t.InputSchema = schema
	s.AddTool(t, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.Params.Arguments
		if len(args) == 0 || string(args) == "null" {
			args = json.RawMessage("{}")
		}
		v, err := fn(ctx, args)
		if err != nil {
			res := &mcp.CallToolResult{}
			res.SetError(err)
			return res, nil
		}
		return toolResult(v)
	})
}

func clamp(v, def, lo, hi int) int {
	if v == 0 {
		v = def
	}
	return max(lo, min(v, hi))
}

// ---------- tool inputs ----------

type noArgs struct{}

type searchIn struct {
	Query string `json:"query" jsonschema:"what to look for: a ticker, a company or coin name (apple, bitcoin, vol 75)"`
}

type resolveIn struct {
	Symbol string `json:"symbol" jsonschema:"a symbol as a person would type it (btc, aapl, BINANCE:ETHUSDT, NQ, BTCUSDT/ETHUSDT)"`
}

type quotesIn struct {
	Symbols []string `json:"symbols" jsonschema:"symbols to quote, up to 200"`
}

type candlesIn struct {
	Symbol string `json:"symbol" jsonschema:"symbol, e.g. BTCUSDT or AAPL"`
	Tf     string `json:"tf,omitempty" jsonschema:"timeframe (default 1D)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"the most recent N bars, 1 to 1000 (default 100)"`
}

type listIndicatorsIn struct {
	Query string `json:"query,omitempty" jsonschema:"only indicators whose id or name contains this (e.g. rsi, moving average, volume); empty lists all"`
}

type computeIn struct {
	Indicator string         `json:"indicator" jsonschema:"indicator id from list_indicators (rsi, ema, macd, bb, supertrend, custom:<file>)"`
	Symbol    string         `json:"symbol" jsonschema:"symbol, e.g. BTCUSDT or AAPL"`
	Tf        string         `json:"tf,omitempty" jsonschema:"timeframe (default 1D)"`
	Params    map[string]any `json:"params,omitempty" jsonschema:"input values by key, e.g. {\"length\": 21}; anything left out keeps its default"`
	Bars      int            `json:"bars,omitempty" jsonschema:"bars to load and compute on, 10 to 5000 (default 500); more bars warm up long lookbacks"`
	Last      int            `json:"last,omitempty" jsonschema:"rows to return from the end, 1 to 500 (default 30)"`
}

// backtestSchema is backtest's input, for its schema; the handler reads the arguments raw.
type backtestSchema struct {
	Symbol      string         `json:"symbol" jsonschema:"symbol to test on, e.g. BTCUSDT or AAPL"`
	Tf          string         `json:"tf,omitempty" jsonschema:"timeframe (default 1D)"`
	Limit       int            `json:"limit,omitempty" jsonschema:"bars to test on, 10 to 50000 (default 1500)"`
	Strategy    map[string]any `json:"strategy" jsonschema:"the strategy as a JSON object (format in the tool description)"`
	QuantChecks bool           `json:"quantChecks,omitempty" jsonschema:"also run walk-forward, overfitting (PBO), deflated Sharpe, cost stress, nearby settings and Monte Carlo"`
	MaxTrades   int            `json:"maxTrades,omitempty" jsonschema:"most recent trades to list, 0 to 500 (default 20)"`
}

type backtestArgs struct {
	Symbol      string          `json:"symbol"`
	Tf          string          `json:"tf"`
	Limit       int             `json:"limit"`
	Strategy    json.RawMessage `json:"strategy"`
	QuantChecks bool            `json:"quantChecks"`
	MaxTrades   *int            `json:"maxTrades"`
}

type ruleSchema struct {
	Left  any    `json:"left" jsonschema:"a number, price field (close, high, hl2...), indicator key or key.output"`
	Op    string `json:"op" jsonschema:"one of > < >= <= crossesAbove crossesBelow crosses"`
	Right any    `json:"right" jsonschema:"a number, price field, indicator key or key.output"`
}

type scanSchema struct {
	Symbols     []string       `json:"symbols" jsonschema:"symbols to check, up to 150"`
	Tf          string         `json:"tf,omitempty" jsonschema:"timeframe (default 1D)"`
	Indicators  map[string]any `json:"indicators,omitempty" jsonschema:"indicators the rules name, as in a strategy: {\"rsi\": {\"id\": \"rsi\", \"params\": {\"length\": 14}}}"`
	Rules       []ruleSchema   `json:"rules" jsonschema:"conditions checked on each symbol's latest bar; a symbol passes when all are true"`
	OnlyPassing bool           `json:"onlyPassing,omitempty" jsonschema:"return only the symbols that pass"`
}

type scanArgs struct {
	Symbols     json.RawMessage `json:"symbols"`
	Tf          string          `json:"tf"`
	Indicators  json.RawMessage `json:"indicators"`
	Rules       json.RawMessage `json:"rules"`
	OnlyPassing bool            `json:"onlyPassing"`
}

type screenerIn struct {
	Universe  string `json:"universe" jsonschema:"crypto (Binance USDT pairs), stocks (US), etf (US) or india (NSE's 100 largest)"`
	SortBy    string `json:"sortBy,omitempty" jsonschema:"sort by changePct, volume, price or marketCap, largest first"`
	Ascending bool   `json:"ascending,omitempty" jsonschema:"smallest first instead"`
	Query     string `json:"query,omitempty" jsonschema:"keep rows whose ticker, name, sector or industry contains this"`
	Limit     int    `json:"limit,omitempty" jsonschema:"rows to return, 1 to 500 (default 30)"`
}

type newsIn struct {
	Symbol string `json:"symbol" jsonschema:"a coin or US stock, e.g. BTCUSDT or AAPL"`
	Limit  int    `json:"limit,omitempty" jsonschema:"headlines to return, 1 to 50 (default 10)"`
}

type financialsIn struct {
	Symbol    string `json:"symbol" jsonschema:"a US company (AAPL) or a coin (BTCUSDT)"`
	Frequency string `json:"frequency,omitempty" jsonschema:"annual (default) or quarterly"`
}

type calendarIn struct {
	Kind   string `json:"kind,omitempty" jsonschema:"economic (this week's events, the default), earnings or dividends (US, the next trading days)"`
	Days   int    `json:"days,omitempty" jsonschema:"earnings and dividends: trading days ahead, 1 to 10 (default 5)"`
	Impact string `json:"impact,omitempty" jsonschema:"economic: only events of this impact (High, Medium, Low, Holiday)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"rows to return, 1 to 500 (default 100)"`
}

type alertsListIn struct {
	History bool `json:"history,omitempty" jsonschema:"also return the last 50 times an alert fired"`
}

type alertAddSchema struct {
	Symbol     string         `json:"symbol,omitempty" jsonschema:"symbol to watch (or give watchlist)"`
	Watchlist  string         `json:"watchlist,omitempty" jsonschema:"name of one of the user's watchlists: the alert checks every symbol on it"`
	Tf         string         `json:"tf,omitempty" jsonschema:"timeframe the conditions are checked on (default 1m)"`
	Conditions []ruleSchema   `json:"conditions" jsonschema:"1 to 5 conditions in the strategy rule format"`
	Match      string         `json:"match,omitempty" jsonschema:"all (default) or any"`
	Indicators map[string]any `json:"indicators,omitempty" jsonschema:"indicators the conditions name, as in a strategy"`
	Trigger    string         `json:"trigger,omitempty" jsonschema:"once (default; then it switches off), oncePerBar or oncePerBarClose"`
	Message    string         `json:"message,omitempty" jsonschema:"text shown when it fires"`
	Webhook    string         `json:"webhook,omitempty" jsonschema:"http(s) URL the app POSTs to when it fires (Discord, Slack and Telegram URLs get their own format)"`
}

type alertRemoveIn struct {
	ID string `json:"id" jsonschema:"the alert's id, from alerts_list"`
}

// NewMCPServer builds the MCP server over a backend. customDir is the custom indicator folder
// compute_indicator loads.
func NewMCPServer(b Backend, paths Paths) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "tradecraft", Title: "TradeCraft", Version: Version},
		&mcp.ServerOptions{Instructions: mcpInstructions})

	addTool(s, &mcp.Tool{Name: "health", Annotations: local,
		Description: "Is TradeCraft working: version, mode (headless or the running app's URL), data folder, which data sources answered, the user's own data feeds, active alert count."},
		func(ctx context.Context, _ noArgs) (any, error) {
			raw, err := b.Health(ctx)
			if err != nil {
				return nil, err
			}
			var h map[string]any
			if err := json.Unmarshal(raw, &h); err != nil {
				return nil, err
			}
			h["mode"] = b.Mode()
			return h, nil
		})

	addTool(s, &mcp.Tool{Name: "search_symbols", Annotations: readOnly,
		Description: "Find symbols by ticker or name across crypto exchanges, US stocks and ETFs, forex, futures, Deriv synthetics and the user's CSV imports. Returns up to 30 {symbol, name, type, exchange}."},
		func(ctx context.Context, in searchIn) (any, error) { return b.Search(ctx, in.Query) })

	addTool(s, &mcp.Tool{Name: "resolve_symbol", Annotations: readOnly,
		Description: "What a typed symbol means: {id, exchange, ticker}, e.g. btc -> BINANCE:BTCUSDT."},
		func(ctx context.Context, in resolveIn) (any, error) { return b.Resolve(ctx, in.Symbol) })

	addTool(s, &mcp.Tool{Name: "get_quotes", Annotations: readOnly,
		Description: "Latest price, day change in percent and volume for up to 200 symbols, keyed by resolved symbol id. A symbol that can't be quoted has {error}."},
		func(ctx context.Context, in quotesIn) (any, error) {
			if len(in.Symbols) == 0 {
				return nil, errors.New("give at least one symbol")
			}
			return b.Quotes(ctx, in.Symbols)
		})

	addTool(s, &mcp.Tool{Name: "get_candles", Annotations: readOnly,
		Description: "OHLCV bars for a symbol, oldest first, as columns [time, open, high, low, close, volume] and one row per bar, plus the source (provider) and notes such as delays. At most 1000 bars; for longer history use compute_indicator or backtest, which load bars themselves."},
		func(ctx context.Context, in candlesIn) (any, error) {
			c, err := loadCandles(ctx, b, in.Symbol, in.Tf, clamp(in.Limit, 100, 1, 1000))
			if err != nil {
				return nil, err
			}
			return compactCandles(c), nil
		})

	addTool(s, &mcp.Tool{Name: "list_indicators", Annotations: local,
		Description: "Indicators TradeCraft can compute (89 built-ins and the user's custom ones): id, name, inputs (key, type, default, options) and output keys. Use the ids and output keys in compute_indicator, strategies, scans and alerts."},
		func(ctx context.Context, in listIndicatorsIn) (any, error) {
			raw, err := b.Indicators(ctx)
			if err != nil {
				return nil, err
			}
			list, err := filterIndicators(raw, in.Query)
			if err != nil {
				return nil, err
			}
			if list == nil {
				return nil, fmt.Errorf("no indicator matches %q", in.Query)
			}
			return list, nil
		})

	addTool(s, &mcp.Tool{Name: "compute_indicator", Annotations: readOnly,
		Description: "Run an indicator on a symbol and return its last values: columns [time, close, <outputs>...] with one row per bar, the inputs used, and any markers (signals, patterns) in those rows. null means no value yet (warm-up)."},
		func(ctx context.Context, in computeIn) (any, error) {
			return compute(ctx, b, paths.CustomDir(), in.Indicator, in.Symbol, in.Tf, in.Params,
				clamp(in.Bars, 500, 10, 5000), clamp(in.Last, 30, 1, 500))
		})

	addRawTool[backtestSchema](s, &mcp.Tool{Name: "backtest", Annotations: readOnly,
		Description: "Backtest a rule-based strategy on a symbol's past bars and return the stats (net profit %, buy-and-hold %, max drawdown %, trades, win rate, profit factor, Sharpe, Sortino...), the most recent trades and, with quantChecks, the robustness gates. Research only: it places no orders.\n\n" + strategyFormat},
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in backtestArgs
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, fmt.Errorf("arguments: %w", err)
			}
			if strings.TrimSpace(in.Symbol) == "" {
				return nil, errors.New("symbol is required")
			}
			strategy, err := normalizeStrategy(in.Strategy)
			if err != nil {
				return nil, err
			}
			tf := in.Tf
			if tf == "" {
				tf = "1D"
			}
			body := objJSON("symbol", in.Symbol, "tf", tf, "limit", clamp(in.Limit, 1500, 10, 50000),
				"strategy", strategy, "quantChecks", in.QuantChecks)
			res, err := b.Backtest(ctx, body)
			if err != nil {
				return nil, err
			}
			maxTrades := 20
			if in.MaxTrades != nil {
				maxTrades = max(0, min(*in.MaxTrades, 500))
			}
			return summarizeBacktest(res, maxTrades)
		})

	addRawTool[scanSchema](s, &mcp.Tool{Name: "scan", Annotations: readOnly,
		Description: "Check rules on the latest bar of up to 150 symbols at once. Returns [{symbol, pass, passes (one per rule), close}] or {symbol, error}. Rules use the strategy format: {left, op, right} with indicators defined as in a strategy, e.g. indicators {\"rsi\": {\"id\": \"rsi\", \"params\": {\"length\": 14}}} and rules [{\"left\": \"rsi\", \"op\": \"<\", \"right\": 30}]."},
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in scanArgs
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, fmt.Errorf("arguments: %w", err)
			}
			var syms []string
			if json.Unmarshal(in.Symbols, &syms) != nil || len(syms) == 0 {
				return nil, errors.New("symbols must be a list of at least one symbol")
			}
			tf := in.Tf
			if tf == "" {
				tf = "1D"
			}
			body := objJSON("symbols", syms, "tf", tf, "indicators", in.Indicators, "rules", in.Rules)
			res, err := b.Scan(ctx, body)
			if err != nil || !in.OnlyPassing {
				return res, err
			}
			var rows []map[string]any
			if err := json.Unmarshal(res, &rows); err != nil {
				return nil, err
			}
			kept := []map[string]any{}
			for _, r := range rows {
				if p, _ := r["pass"].(bool); p {
					kept = append(kept, r)
				}
			}
			return map[string]any{"checked": len(rows), "passing": kept}, nil
		})

	addTool(s, &mcp.Tool{Name: "screener", Annotations: readOnly,
		Description: "Screener rows for a market: ticker, symbol, name, price, changePct, volume, sector (stocks also marketCap, industry). Sort, filter and limit them here; total says how many matched before the limit."},
		func(ctx context.Context, in screenerIn) (any, error) {
			switch in.Universe {
			case "crypto", "stocks", "etf", "india":
			default:
				return nil, fmt.Errorf("universe must be crypto, stocks, etf or india, not %q", in.Universe)
			}
			raw, err := b.Screener(ctx, in.Universe)
			if err != nil {
				return nil, err
			}
			rows, total, err := screenerRows(raw, in.SortBy, in.Ascending, in.Query, clamp(in.Limit, 30, 1, 500))
			if err != nil {
				return nil, err
			}
			return map[string]any{"universe": in.Universe, "total": total, "rows": rows}, nil
		})

	addTool(s, &mcp.Tool{Name: "news", Annotations: readOnly,
		Description: "Recent headlines for a coin or US stock: title, url, source, time (ms since the epoch), summary, and a note on where they came from."},
		func(ctx context.Context, in newsIn) (any, error) {
			raw, err := b.News(ctx, in.Symbol)
			if err != nil {
				return nil, err
			}
			var n struct {
				Items []json.RawMessage `json:"items"`
				Note  string            `json:"note"`
			}
			if err := json.Unmarshal(raw, &n); err != nil {
				return nil, err
			}
			if lim := clamp(in.Limit, 10, 1, 50); len(n.Items) > lim {
				n.Items = n.Items[:lim]
			}
			return n, nil
		})

	addTool(s, &mcp.Tool{Name: "financials", Annotations: readOnly,
		Description: "A US company's key stats, next earnings date, income statement, balance sheet, cash flow and ratios (Nasdaq), or a coin's market stats (market cap, supply, volume, all-time high)."},
		func(ctx context.Context, in financialsIn) (any, error) {
			f := in.Frequency
			if f != "" && f != "annual" && f != "quarterly" {
				return nil, errors.New("frequency must be annual or quarterly")
			}
			return b.Financials(ctx, in.Symbol, f)
		})

	addTool(s, &mcp.Tool{Name: "calendar", Annotations: readOnly,
		Description: "This week's economic calendar (title, country, date, impact, forecast, previous), or US earnings or dividends for the next trading days."},
		func(ctx context.Context, in calendarIn) (any, error) {
			rows, err := calendarRows(ctx, b, in.Kind, clamp(in.Days, 5, 1, 10), in.Impact)
			if err != nil {
				return nil, err
			}
			total := len(rows)
			if lim := clamp(in.Limit, 100, 1, 500); len(rows) > lim {
				rows = rows[:lim]
			}
			kind := in.Kind
			if kind == "" {
				kind = "economic"
			}
			return map[string]any{"kind": kind, "total": total, "rows": rows}, nil
		})

	addTool(s, &mcp.Tool{Name: "alerts_list", Annotations: local,
		Description: "The user's alerts: id, symbol or watchlist, tf, conditions, trigger, active, how often each has fired. The app checks them every 15 seconds while it runs."},
		func(ctx context.Context, in alertsListIn) (any, error) {
			list, err := b.Alerts(ctx)
			if err != nil || !in.History {
				return list, err
			}
			logRaw, err := b.AlertLog(ctx)
			if err != nil {
				return nil, err
			}
			var log []json.RawMessage
			json.Unmarshal(logRaw, &log)
			if len(log) > 50 {
				log = log[:50]
			}
			return map[string]any{"alerts": list, "history": log}, nil
		})

	addRawTool[alertAddSchema](s, &mcp.Tool{Name: "alerts_add",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(false), OpenWorldHint: ptr(false)},
		Description: "Add a price or indicator alert. It only notifies (desktop pop-up, sound, optional webhook); it never trades. Example: {\"symbol\": \"BTCUSDT\", \"tf\": \"1h\", \"conditions\": [{\"left\": \"close\", \"op\": \"crossesAbove\", \"right\": 100000}], \"trigger\": \"oncePerBarClose\", \"message\": \"BTC closed above 100k\"}. Returns the saved alert with its id."},
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			res, err := b.AddAlert(ctx, raw)
			if err != nil {
				return nil, err
			}
			if b.Mode() == "headless" {
				return map[string]any{"alert": res, "note": "Saved in the data folder (" + paths.DataDir + "). A TradeCraft app that is already running reads it when it restarts."}, nil
			}
			return res, nil
		})

	addTool(s, &mcp.Tool{Name: "alerts_remove",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(true), IdempotentHint: true, OpenWorldHint: ptr(false)},
		Description: "Delete one alert by id (alerts_list shows the ids)."},
		func(ctx context.Context, in alertRemoveIn) (any, error) {
			if _, err := b.RemoveAlert(ctx, in.ID); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true, "removed": in.ID}, nil
		})

	return s
}

// ServeMCP runs the MCP server on in and out (stdin and stdout) until the client disconnects.
func ServeMCP(ctx context.Context, b Backend, paths Paths, in io.ReadCloser, out io.WriteCloser) error {
	return NewMCPServer(b, paths).Run(ctx, &mcp.IOTransport{Reader: in, Writer: out})
}
