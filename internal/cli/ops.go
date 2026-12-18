package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/jsonx"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Operations shared by the commands and the MCP tools. They sit on top of a Backend, so they work
// the same headless and against a running app.

// ObjJSON writes a JSON object with its keys in the order given, skipping nil values. A
// json.RawMessage value goes in as it is, so a strategy keeps its own key order.
func ObjJSON(kv ...any) []byte {
	var b bytes.Buffer
	b.WriteByte('{')
	first := true
	for i := 0; i+1 < len(kv); i += 2 {
		v := kv[i+1]
		if v == nil {
			continue
		}
		if r, ok := v.(json.RawMessage); ok && len(r) == 0 {
			continue
		}
		val, err := jsonx.Marshal(v)
		if err != nil {
			continue
		}
		if !first {
			b.WriteByte(',')
		}
		first = false
		key, _ := json.Marshal(kv[i])
		b.Write(key)
		b.WriteByte(':')
		b.Write(val)
	}
	b.WriteByte('}')
	return b.Bytes()
}

// NormalizeStrategy accepts a strategy as the app writes it, a whole /api/backtest request (its
// "strategy" is used), or either one encoded as a JSON string (agents sometimes send that).
func NormalizeStrategy(raw []byte) (json.RawMessage, error) {
	raw = bytes.TrimSpace(raw)
	var s string
	if len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &s) == nil {
		raw = bytes.TrimSpace([]byte(s))
	}
	if len(raw) == 0 || raw[0] != '{' || !json.Valid(raw) {
		return nil, errors.New("the strategy must be a JSON object: { indicators, entryLong, exitLong, ... } (README, Strategy format)")
	}
	var wrapper struct {
		Strategy json.RawMessage `json:"strategy"`
	}
	if json.Unmarshal(raw, &wrapper) == nil && len(wrapper.Strategy) > 0 && wrapper.Strategy[0] == '{' {
		return wrapper.Strategy, nil
	}
	return raw, nil
}

// fmtTime is a bar time as a date for daily and longer bars, and a UTC time for intraday ones.
func fmtTime(t int64, tf string) string {
	tm := time.Unix(t, 0).UTC()
	if series.IsIntraday(tf) {
		return tm.Format("2006-01-02T15:04Z")
	}
	return tm.Format("2006-01-02")
}

// chart is GET /api/candles.
type chart struct {
	Symbol   string          `json:"symbol"`
	Tf       string          `json:"tf"`
	Provider string          `json:"provider"`
	Candles  []series.Candle `json:"candles"`
	Notes    []string        `json:"notes"`
}

// LoadCandles fetches bars and keeps the last limit (the API fetches at least 10).
func LoadCandles(ctx context.Context, b Backend, symbol, tf string, limit int) (*chart, error) {
	if strings.TrimSpace(symbol) == "" {
		return nil, errors.New("give a symbol, e.g. BTCUSDT, AAPL or BINANCE:ETHUSDT")
	}
	if tf == "" {
		tf = "1D"
	}
	raw, err := b.Candles(ctx, symbol, tf, max(limit, 10))
	if err != nil {
		return nil, err
	}
	var c chart
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	if limit > 0 && len(c.Candles) > limit {
		c.Candles = c.Candles[len(c.Candles)-limit:]
	}
	if c.Tf == "" {
		c.Tf = tf
	}
	return &c, nil
}

// Candles is the compact form of a chart for agents: one row per bar, oldest first.
type Candles struct {
	Symbol   string   `json:"symbol"`
	Tf       string   `json:"tf"`
	Provider string   `json:"provider"`
	Notes    []string `json:"notes,omitempty"`
	Columns  []string `json:"columns"`
	Rows     [][]any  `json:"rows"`
	// Truncated is set when more bars were asked for than get_candles returns.
	Truncated bool `json:"truncated,omitempty"`
}

func CompactCandles(c *chart) Candles {
	out := Candles{Symbol: c.Symbol, Tf: c.Tf, Provider: c.Provider, Notes: c.Notes,
		Columns: []string{"time", "open", "high", "low", "close", "volume"}, Rows: [][]any{}}
	for _, k := range c.Candles {
		out.Rows = append(out.Rows, []any{fmtTime(k.Time, c.Tf), jsonx.F(k.Open), jsonx.F(k.High), jsonx.F(k.Low), jsonx.F(k.Close), jsonx.F(k.Volume)})
	}
	return out
}

// Computed is an indicator run on a symbol: the last rows of its outputs, with the bar's close.
type Computed struct {
	Indicator string         `json:"indicator"`
	Name      string         `json:"name"`
	Symbol    string         `json:"symbol"`
	Tf        string         `json:"tf"`
	Provider  string         `json:"provider"`
	Params    map[string]any `json:"params"`
	Bars      int            `json:"bars"` // bars the indicator ran on
	Columns   []string       `json:"columns"`
	Rows      [][]any        `json:"rows"`
	Markers   []markerOut    `json:"markers,omitempty"`
}

type markerOut struct {
	Time     string `json:"time"`
	Position string `json:"position"`
	Shape    string `json:"shape"`
	Text     string `json:"text,omitempty"`
}

// paramError is a parameter that doesn't fit the indicator's inputs (a usage error on the command
// line, a tool error over MCP).
type paramError struct{ msg string }

func (e paramError) Error() string { return e.msg }

// checkParams checks params against def's inputs (their type, min, max and options, from the
// indicator's own metadata) and returns them with numbers given as text turned into numbers.
func checkParams(def ta.Def, params map[string]any) (map[string]any, error) {
	byKey := map[string]ta.Input{}
	var keys []string
	for _, in := range def.Inputs {
		byKey[in.Key] = in
		keys = append(keys, in.Key)
	}
	bad := func(format string, a ...any) error { return paramError{fmt.Sprintf(format, a...)} }
	out := make(map[string]any, len(params))
	for k, v := range params {
		in, ok := byKey[k]
		if !ok {
			if len(keys) == 0 {
				return nil, bad("%s takes no inputs", def.ID)
			}
			return nil, bad("%s has no input %q; its inputs are %s", def.ID, k, strings.Join(keys, ", "))
		}
		if v == nil { // null keeps the default
			out[k] = v
			continue
		}
		switch in.Type {
		case "int", "float", "time":
			f, ok := v.(float64)
			if s, isStr := v.(string); isStr {
				if g, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
					f, ok = g, true
				}
			}
			if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, bad("%s's %s must be a number, not %s", def.ID, k, describe(v))
			}
			if in.Type == "int" && f != math.Trunc(f) {
				return nil, bad("%s's %s must be a whole number, not %v", def.ID, k, f)
			}
			if in.Min != nil && f < *in.Min {
				return nil, bad("%s's %s must be at least %v, not %v", def.ID, k, *in.Min, f)
			}
			if in.Max != nil && f > *in.Max {
				return nil, bad("%s's %s must be at most %v, not %v", def.ID, k, *in.Max, f)
			}
			v = f
		case "select", "source":
			opts := in.Options
			if in.Type == "source" && len(opts) == 0 {
				opts = ta.PriceFields()
			}
			s, ok := v.(string)
			if !ok || (len(opts) > 0 && !slices.Contains(opts, s)) {
				return nil, bad("%s's %s must be one of %s, not %s", def.ID, k, strings.Join(opts, ", "), describe(v))
			}
		}
		out[k] = v
	}
	return out, nil
}

func describe(v any) string {
	if s, ok := v.(string); ok {
		return strconv.Quote(s)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// Compute loads bars and runs indicator id on them in this process (there's no compute route in
// the HTTP API). Custom indicators come from the checkout's custom/ folder; customDir is "" when
// there is no checkout, and then custom: ids are refused.
func Compute(ctx context.Context, b Backend, paths Paths, id, symbol, tf string, params map[string]any, bars, last int) (*Computed, error) {
	loadCustom(paths.CustomDir())
	def, ok := ta.Get(id)
	if !ok {
		if d, ok2 := ta.Get("custom:" + id); ok2 {
			def, ok = d, true
		}
	}
	if !ok {
		if paths.Root == "" && strings.HasPrefix(id, "custom:") {
			return nil, paths.errNoCustom()
		}
		return nil, fmt.Errorf("unknown indicator %q (list them with the indicators command or list_indicators tool)", id)
	}
	params, err := checkParams(def, params)
	if err != nil {
		return nil, err
	}
	if bars <= 0 {
		bars = 500
	}
	if last <= 0 {
		last = 20
	}
	c, err := LoadCandles(ctx, b, symbol, tf, bars)
	if err != nil {
		return nil, err
	}
	if len(c.Candles) == 0 {
		return nil, fmt.Errorf("no bars for %s %s", c.Symbol, c.Tf)
	}
	res, err := ta.ComputeOn(def.ID, c.Candles, params, ta.On{Symbol: c.Symbol, Tf: c.Tf})
	if err != nil {
		return nil, err
	}
	used := ta.Defaults(def.ID)
	for k, v := range params {
		used[k] = v
	}
	var cols []string
	seen := map[string]bool{}
	for _, o := range def.Outputs {
		if _, ok := res.Series[o.Key]; ok && !seen[o.Key] {
			cols = append(cols, o.Key)
			seen[o.Key] = true
		}
	}
	var extra []string
	for k, v := range res.Series {
		if !seen[k] && len(v) >= len(c.Candles) {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	cols = append(cols, extra...)

	n := len(c.Candles)
	from := max(0, n-last)
	out := &Computed{Indicator: def.ID, Name: def.Name, Symbol: c.Symbol, Tf: c.Tf, Provider: c.Provider,
		Params: used, Bars: n, Columns: append([]string{"time", "close"}, cols...), Rows: [][]any{}}
	for i := from; i < n; i++ {
		row := []any{fmtTime(c.Candles[i].Time, c.Tf), jsonx.F(c.Candles[i].Close)}
		for _, k := range cols {
			v := math.NaN()
			if s := res.Series[k]; i < len(s) {
				v = s[i]
			}
			row = append(row, jsonx.F(v))
		}
		out.Rows = append(out.Rows, row)
	}
	firstTime := c.Candles[from].Time
	for _, m := range res.Markers {
		if m.Time >= firstTime {
			out.Markers = append(out.Markers, markerOut{fmtTime(m.Time, c.Tf), m.Position, m.Shape, m.Text})
		}
	}
	return out, nil
}

// backtestReply is POST /api/backtest's answer, with the parts the formatters read.
type backtestReply struct {
	Symbol      string            `json:"symbol"`
	Tf          any               `json:"tf"`
	Provider    string            `json:"provider"`
	Bars        int               `json:"bars"`
	From        int64             `json:"from"`
	To          int64             `json:"to"`
	Stats       json.RawMessage   `json:"stats"`
	Trades      []json.RawMessage `json:"trades"`
	OpenTrade   json.RawMessage   `json:"openTrade"`
	QuantChecks json.RawMessage   `json:"quantChecks,omitempty"`
}

type tradeRow struct {
	Side        string   `json:"side"`
	EntryTime   int64    `json:"entryTime"`
	ExitTime    int64    `json:"exitTime"`
	EntryPrice  *float64 `json:"entryPrice"`
	ExitPrice   *float64 `json:"exitPrice"`
	PnLPct      *float64 `json:"pnlPct"`
	Bars        int      `json:"bars"`
	EntryReason string   `json:"entryReason"`
	ExitReason  string   `json:"exitReason"`
}

// BacktestSummary is a backtest for agents: the stats and quant checks whole, the trades trimmed
// to the most recent ones, with readable times.
type BacktestSummary struct {
	Symbol      string          `json:"symbol"`
	Tf          any             `json:"tf"`
	Provider    string          `json:"provider"`
	Bars        int             `json:"bars"`
	From        string          `json:"from"`
	To          string          `json:"to"`
	Stats       json.RawMessage `json:"stats"`
	QuantChecks json.RawMessage `json:"quantChecks,omitempty"`
	TotalTrades int             `json:"totalTrades"`
	Trades      []tradeOut      `json:"trades"`
	// OpenTrade is the position still open after the last bar, valued at its close; it isn't one of the
	// trades or counted in TotalTrades, as TradingView's open trade.
	OpenTrade *tradeOut `json:"openTrade,omitempty"`
	Truncated bool      `json:"truncated,omitempty"` // older trades left out
	Note      string    `json:"note,omitempty"`
}

type tradeOut struct {
	Side        string   `json:"side"`
	Entry       string   `json:"entry"`
	Exit        string   `json:"exit"`
	EntryPrice  *float64 `json:"entryPrice"`
	ExitPrice   *float64 `json:"exitPrice"`
	PnLPct      *float64 `json:"pnlPct"`
	Bars        int      `json:"bars"`
	EntryReason string   `json:"entryReason,omitempty"`
	ExitReason  string   `json:"exitReason,omitempty"`
}

func tfString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func SummarizeBacktest(raw json.RawMessage, maxTrades int) (*BacktestSummary, error) {
	var r backtestReply
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	tf := tfString(r.Tf)
	s := &BacktestSummary{Symbol: r.Symbol, Tf: r.Tf, Provider: r.Provider, Bars: r.Bars,
		From: fmtTime(r.From, tf), To: fmtTime(r.To, tf), Stats: r.Stats, QuantChecks: r.QuantChecks,
		TotalTrades: len(r.Trades), Trades: []tradeOut{}}
	from := max(0, len(r.Trades)-max(maxTrades, 0))
	for _, t := range r.Trades[from:] {
		var tr tradeRow
		if json.Unmarshal(t, &tr) != nil {
			continue
		}
		s.Trades = append(s.Trades, tradeOut{tr.Side, fmtTime(tr.EntryTime, tf), fmtTime(tr.ExitTime, tf),
			tr.EntryPrice, tr.ExitPrice, tr.PnLPct, tr.Bars, tr.EntryReason, tr.ExitReason})
	}
	if len(r.OpenTrade) > 0 && string(r.OpenTrade) != "null" {
		var tr tradeRow
		if json.Unmarshal(r.OpenTrade, &tr) == nil {
			s.OpenTrade = &tradeOut{tr.Side, fmtTime(tr.EntryTime, tf), fmtTime(tr.ExitTime, tf),
				tr.EntryPrice, tr.ExitPrice, tr.PnLPct, tr.Bars, tr.EntryReason, "Open"}
		}
	}
	if from > 0 {
		s.Truncated = true
		s.Note = fmt.Sprintf("showing the last %d of %d trades", len(s.Trades), len(r.Trades))
	}
	return s, nil
}

// ScreenerRows sorts, filters and trims screener rows. sortBy is any numeric column (changePct,
// volume, marketCap, price); query matches ticker, name or sector.
func ScreenerRows(raw json.RawMessage, sortBy string, asc bool, query string, limit int) ([]map[string]any, int, error) {
	switch sortBy {
	case "", "changePct", "volume", "price", "marketCap":
	default:
		return nil, 0, fmt.Errorf("can't sort by %q: changePct, volume, price or marketCap", sortBy)
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, 0, err
	}
	if q := strings.ToLower(strings.TrimSpace(query)); q != "" {
		kept := rows[:0]
		for _, r := range rows {
			hay := strings.ToLower(fmt.Sprint(r["ticker"], " ", r["symbol"], " ", r["name"], " ", r["sector"], " ", r["industry"]))
			if strings.Contains(hay, q) {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	if sortBy != "" {
		num := func(r map[string]any) float64 {
			if f, ok := r[sortBy].(float64); ok {
				return f
			}
			return math.Inf(-1)
		}
		sort.SliceStable(rows, func(i, j int) bool {
			a, b := num(rows[i]), num(rows[j])
			if asc {
				if math.IsInf(a, -1) != math.IsInf(b, -1) {
					return !math.IsInf(a, -1) // missing values last either way
				}
				return a < b
			}
			return a > b
		})
	}
	total := len(rows)
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, total, nil
}

// alertBody builds POST /api/alerts from flag-style parts: conditions as "left op right".
func alertBody(symbol, watchlist, tf string, conds []map[string]any, match string, indicators map[string]any, trigger, message, webhook string) []byte {
	var ind any
	if len(indicators) > 0 {
		ind = indicators
	}
	str := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	return ObjJSON("symbol", str(symbol), "watchlist", str(watchlist), "tf", str(tf), "conditions", conds,
		"match", str(match), "indicators", ind, "trigger", str(trigger), "message", str(message), "webhook", str(webhook))
}
