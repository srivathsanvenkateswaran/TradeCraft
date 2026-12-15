// Package mcpserver is tradecraft-cli's mcp command: the CLI's operations as tools for AI agents, over stdio. It is
// apart from package cli so that a program which takes only a command of that package doesn't link the MCP SDK.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tradecraft/internal/cli"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/version"
)

// Every tool reads, except alerts_add and alerts_remove. Nothing places orders, arms strategies or touches the PTQ
// connector.

func init() { cli.ServeMCP = ServeMCP }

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

// rawTool tunes a raw tool's schema and checks.
type rawTool struct {
	// schema adjusts the schema generated from the input struct.
	schema func(*jsonschema.Schema)
	// check runs on the decoded arguments before the schema is checked, for a clearer message.
	check func(args map[string]any) error
}

// addRawTool registers a tool that gets its arguments as sent, so JSON objects keep their key
// order (a strategy's order decides which settings the quant checks vary). Its schema is In's,
// and the arguments are checked against it before fn runs, as the SDK does for typed tools.
func addRawTool[In any](s *mcp.Server, t *mcp.Tool, opts rawTool, fn func(ctx context.Context, args json.RawMessage) (any, error)) {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err)
	}
	if opts.schema != nil {
		opts.schema(schema)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		panic(err)
	}
	t.InputSchema = schema
	s.AddTool(t, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.Params.Arguments
		if len(args) == 0 || string(args) == "null" {
			args = json.RawMessage("{}")
		}
		v, err := func() (any, error) {
			var m map[string]any
			if err := json.Unmarshal(args, &m); err != nil {
				return nil, errors.New("the arguments must be a JSON object")
			}
			if opts.check != nil {
				if err := opts.check(m); err != nil {
					return nil, err
				}
			}
			if err := resolved.Validate(m); err != nil {
				return nil, fmt.Errorf("invalid arguments: %w", err)
			}
			return fn(ctx, args)
		}()
		if err != nil {
			res := &mcp.CallToolResult{}
			res.SetError(err)
			return res, nil
		}
		return toolResult(v)
	})
}

// requireList makes a list property non-null with at least one item.
func requireList(s *jsonschema.Schema, keys ...string) {
	for _, k := range keys {
		p := s.Properties[k]
		p.Type, p.Types = "array", nil
		p.MinItems = ptr(1)
	}
}

// openRules lets rule objects carry keys beyond left, op and right (an alert's drawn line).
func openRules(s *jsonschema.Schema, keys ...string) {
	for _, k := range keys {
		if items := s.Properties[k].Items; items != nil {
			items.AdditionalProperties = nil
		}
	}
}

// Result caps keep a reply within an agent's context. A capped result says so with "truncated"
// and the total it was cut from.
const (
	maxRows     = 200 // screener and calendar rows
	maxTrades   = 200 // backtest trades listed
	maxBars     = 1000
	allowHooks  = "TRADECRAFT_MCP_ALLOW_WEBHOOKS"
	hookRefused = "alerts_add takes no webhook: an agent could make the app send requests to any URL. Add the webhook in the app, or start the MCP server with " + allowHooks + "=1"
)

// lookupIP resolves a webhook's host; a variable so tests can stub DNS.
var lookupIP = net.DefaultResolver.LookupIPAddr

// checkWebhook refuses a webhook URL that points into this machine or the local network
// (loopback, private, link-local, unspecified or multicast addresses, by IP or by what the name
// resolves to), where an MCP client could reach the app's own API or other local services.
func checkWebhook(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("webhook must be an http(s) URL")
	}
	host := u.Hostname()
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
			return fmt.Errorf("webhook host %s is this machine", host)
		}
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		addrs, err := lookupIP(ctx, host)
		if err != nil {
			return fmt.Errorf("webhook host %s doesn't resolve: %w", host, err)
		}
		for _, a := range addrs {
			ips = append(ips, a.IP)
		}
	}
	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
			ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() || isSharedOrReserved(ip) {
			return fmt.Errorf("webhook host %s is a local or private address (%s); use a public URL", host, ip)
		}
	}
	return nil
}

// isSharedOrReserved covers 100.64.0.0/10 (carrier-grade NAT) and 0.0.0.0/8, which IsPrivate leaves out.
func isSharedOrReserved(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		return v4[0] == 0 || (v4[0] == 100 && v4[1]&0xc0 == 64)
	}
	return false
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
	MaxTrades   int            `json:"maxTrades,omitempty" jsonschema:"most recent trades to list, 0 to 200 (default 20)"`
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
	Limit     int    `json:"limit,omitempty" jsonschema:"rows to return, 1 to 200 (default 30)"`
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
	Limit  int    `json:"limit,omitempty" jsonschema:"rows to return, 1 to 200 (default 100)"`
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
func NewMCPServer(b cli.Backend, paths cli.Paths) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "tradecraft", Title: "TradeCraft", Version: version.Short()},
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
		Description: "OHLCV bars for a symbol, oldest first, as columns [time, open, high, low, close, volume] and one row per bar, plus the source (provider) and notes such as delays. 100 bars by default and at most 1000: a larger limit returns the last 1000 with truncated true. For longer history use compute_indicator or backtest, which load bars themselves."},
		func(ctx context.Context, in candlesIn) (any, error) {
			c, err := cli.LoadCandles(ctx, b, in.Symbol, in.Tf, clamp(in.Limit, 100, 1, maxBars))
			if err != nil {
				return nil, err
			}
			out := cli.CompactCandles(c)
			out.Truncated = in.Limit > maxBars
			return out, nil
		})

	addTool(s, &mcp.Tool{Name: "list_indicators", Annotations: local,
		Description: "Indicators TradeCraft can compute (89 built-ins and the user's custom ones): id, name, inputs (key, type, default, options) and output keys. Use the ids and output keys in compute_indicator, strategies, scans and alerts."},
		func(ctx context.Context, in listIndicatorsIn) (any, error) {
			raw, err := b.Indicators(ctx)
			if err != nil {
				return nil, err
			}
			list, err := cli.FilterIndicators(raw, in.Query)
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
			return cli.Compute(ctx, b, paths, in.Indicator, in.Symbol, in.Tf, in.Params,
				clamp(in.Bars, 500, 10, 5000), clamp(in.Last, 30, 1, 500))
		})

	addRawTool[backtestSchema](s, &mcp.Tool{Name: "backtest", Annotations: readOnly,
		Description: "Backtest a rule-based strategy on a symbol's past bars and return the stats (net profit %, buy-and-hold %, max drawdown %, trades, win rate, profit factor, Sharpe, Sortino...), the most recent trades (20 by default, at most 200; totalTrades and truncated say when there were more) and, with quantChecks, the robustness gates. Research only: it places no orders.\n\n" + strategyFormat},
		rawTool{schema: func(s *jsonschema.Schema) {
			// A strategy may come as a JSON string; cli.NormalizeStrategy reads both.
			st := s.Properties["strategy"]
			st.Type, st.Types = "", []string{"object", "string"}
		}},
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in backtestArgs
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, fmt.Errorf("arguments: %w", err)
			}
			if strings.TrimSpace(in.Symbol) == "" {
				return nil, errors.New("symbol is required")
			}
			strategy, err := cli.NormalizeStrategy(in.Strategy)
			if err != nil {
				return nil, err
			}
			tf := in.Tf
			if tf == "" {
				tf = "1D"
			}
			body := cli.ObjJSON("symbol", in.Symbol, "tf", tf, "limit", clamp(in.Limit, 1500, 10, 50000),
				"strategy", strategy, "quantChecks", in.QuantChecks)
			res, err := b.Backtest(ctx, body)
			if err != nil {
				return nil, err
			}
			n := 20
			if in.MaxTrades != nil {
				n = max(0, min(*in.MaxTrades, maxTrades))
			}
			return cli.SummarizeBacktest(res, n)
		})

	addRawTool[scanSchema](s, &mcp.Tool{Name: "scan", Annotations: readOnly,
		Description: "Check rules on the latest bar of up to 150 symbols at once. Returns [{symbol, pass, passes (one per rule), close}] or {symbol, error}. Rules use the strategy format: {left, op, right} with indicators defined as in a strategy, e.g. indicators {\"rsi\": {\"id\": \"rsi\", \"params\": {\"length\": 14}}} and rules [{\"left\": \"rsi\", \"op\": \"<\", \"right\": 30}]."},
		rawTool{schema: func(s *jsonschema.Schema) {
			requireList(s, "symbols", "rules")
			s.Properties["symbols"].MaxItems = ptr(150)
			openRules(s, "rules")
		}},
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in scanArgs
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, fmt.Errorf("arguments: %w", err)
			}
			var syms []string
			if json.Unmarshal(in.Symbols, &syms) != nil || len(syms) == 0 {
				return nil, errors.New("symbols must be a list of at least one symbol")
			}
			var rules []json.RawMessage
			if json.Unmarshal(in.Rules, &rules) != nil || len(rules) == 0 {
				return nil, errors.New("rules must be a list of at least one {left, op, right} condition")
			}
			tf := in.Tf
			if tf == "" {
				tf = "1D"
			}
			body := cli.ObjJSON("symbols", syms, "tf", tf, "indicators", in.Indicators, "rules", in.Rules)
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
		Description: "Screener rows for a market: ticker, symbol, name, price, changePct, volume, sector (stocks also marketCap, industry). Sort, filter and limit them here (30 rows by default, at most 200); total says how many matched and truncated is true when rows were left out."},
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
			rows, total, err := cli.ScreenerRows(raw, in.SortBy, in.Ascending, in.Query, clamp(in.Limit, 30, 1, maxRows))
			if err != nil {
				return nil, err
			}
			return map[string]any{"universe": in.Universe, "total": total, "truncated": total > len(rows), "rows": rows}, nil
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
		Description: "This week's economic calendar (title, country, date, impact, forecast, previous), or US earnings or dividends for the next trading days. 100 rows by default, at most 200; total and truncated say when there were more."},
		func(ctx context.Context, in calendarIn) (any, error) {
			rows, err := cli.CalendarRows(ctx, b, in.Kind, clamp(in.Days, 5, 1, 10), in.Impact)
			if err != nil {
				return nil, err
			}
			total := len(rows)
			if lim := clamp(in.Limit, 100, 1, maxRows); len(rows) > lim {
				rows = rows[:lim]
			}
			kind := in.Kind
			if kind == "" {
				kind = "economic"
			}
			return map[string]any{"kind": kind, "total": total, "truncated": total > len(rows), "rows": rows}, nil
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

	hooks := os.Getenv(allowHooks) == "1"
	addDesc := "Add a price or indicator alert. It only notifies (desktop pop-up, sound); it never trades. Example: {\"symbol\": \"BTCUSDT\", \"tf\": \"1h\", \"conditions\": [{\"left\": \"close\", \"op\": \"crossesAbove\", \"right\": 100000}], \"trigger\": \"oncePerBarClose\", \"message\": \"BTC closed above 100k\"}. Returns the saved alert with its id."
	if hooks {
		addDesc += " A webhook must be a public http(s) URL."
	}
	addRawTool[alertAddSchema](s, &mcp.Tool{Name: "alerts_add",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(false), OpenWorldHint: ptr(false)},
		Description: addDesc},
		rawTool{
			schema: func(s *jsonschema.Schema) {
				requireList(s, "conditions")
				s.Properties["conditions"].MaxItems = ptr(5)
				openRules(s, "conditions")
				if !hooks {
					delete(s.Properties, "webhook")
				}
			},
			check: func(args map[string]any) error {
				w, ok := args["webhook"]
				if !ok || w == nil || w == "" {
					return nil
				}
				if !hooks {
					return errors.New(hookRefused)
				}
				ws, _ := w.(string)
				return checkWebhook(context.Background(), ws)
			},
		},
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			res, where, err := cli.AddAlert(ctx, b, raw)
			if err != nil {
				return nil, err
			}
			if note := where.Note("Added"); note != "" {
				return map[string]any{"alert": res, "note": note}, nil
			}
			return res, nil
		})

	addTool(s, &mcp.Tool{Name: "alerts_remove",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(true), IdempotentHint: true, OpenWorldHint: ptr(false)},
		Description: "Delete one alert by id (alerts_list shows the ids)."},
		func(ctx context.Context, in alertRemoveIn) (any, error) {
			_, where, err := cli.RemoveAlert(ctx, b, in.ID)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"ok": true, "removed": in.ID}
			if note := where.Note("Removed"); note != "" {
				out["note"] = note
			}
			return out, nil
		})

	return s
}

// ServeMCP runs the MCP server on in and out (stdin and stdout) until the client disconnects.
func ServeMCP(ctx context.Context, b cli.Backend, paths cli.Paths, in io.Reader, out io.Writer) error {
	rc, ok := in.(io.ReadCloser)
	if !ok {
		rc = io.NopCloser(in)
	}
	wc, ok := out.(io.WriteCloser)
	if !ok {
		wc = nopWriteCloser{out}
	}
	return NewMCPServer(b, paths).Run(ctx, &mcp.IOTransport{Reader: rc, Writer: wc})
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
