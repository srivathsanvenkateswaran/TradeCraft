package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"tradecraft/internal/jsonx"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Operations shared by the commands and the MCP tools. They sit on top of a Backend, so they work
// the same headless and against a running app.

// objJSON writes a JSON object with its keys in the order given, skipping nil values. A
// json.RawMessage value goes in as it is, so a strategy keeps its own key order.
func objJSON(kv ...any) []byte {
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

// normalizeStrategy accepts a strategy as the app writes it, a whole /api/backtest request (its
// "strategy" is used), or either one encoded as a JSON string (agents sometimes send that).
func normalizeStrategy(raw []byte) (json.RawMessage, error) {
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

// loadCandles fetches bars and keeps the last limit (the API fetches at least 10).
func loadCandles(ctx context.Context, b Backend, symbol, tf string, limit int) (*chart, error) {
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
}

func compactCandles(c *chart) Candles {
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

// compute loads bars and runs indicator id on them in this process (there's no compute route in
// the HTTP API). Custom indicators come from this checkout's custom/ folder.
func compute(ctx context.Context, b Backend, customDir, id, symbol, tf string, params map[string]any, bars, last int) (*Computed, error) {
	loadCustom(customDir)
	def, ok := ta.Get(id)
	if !ok {
		if d, ok2 := ta.Get("custom:" + id); ok2 {
			def, ok = d, true
		}
	}
	if !ok {
		return nil, fmt.Errorf("unknown indicator %q (list them with the indicators command or list_indicators tool)", id)
	}
	inputs := map[string]bool{}
	var keys []string
	for _, in := range def.Inputs {
		inputs[in.Key] = true
		keys = append(keys, in.Key)
	}
	for k := range params {
		if !inputs[k] {
			if len(keys) == 0 {
				return nil, fmt.Errorf("%s takes no inputs", def.ID)
			}
			return nil, fmt.Errorf("%s has no input %q; its inputs are %s", def.ID, k, strings.Join(keys, ", "))
		}
	}
	if bars <= 0 {
		bars = 500
	}
	if last <= 0 {
		last = 20
	}
	c, err := loadCandles(ctx, b, symbol, tf, bars)
	if err != nil {
		return nil, err
	}
	if len(c.Candles) == 0 {
		return nil, fmt.Errorf("no bars for %s %s", c.Symbol, c.Tf)
	}
	res, err := ta.Compute(def.ID, c.Candles, params)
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
	Note        string          `json:"note,omitempty"`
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

func summarizeBacktest(raw json.RawMessage, maxTrades int) (*BacktestSummary, error) {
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
	if from > 0 {
		s.Note = fmt.Sprintf("showing the last %d of %d trades", len(s.Trades), len(r.Trades))
	}
	return s, nil
}

// screenerRows sorts, filters and trims screener rows. sortBy is any numeric column (changePct,
// volume, marketCap, price); query matches ticker, name or sector.
func screenerRows(raw json.RawMessage, sortBy string, asc bool, query string, limit int) ([]map[string]any, int, error) {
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
	return objJSON("symbol", str(symbol), "watchlist", str(watchlist), "tf", str(tf), "conditions", conds,
		"match", str(match), "indicators", ind, "trigger", str(trigger), "message", str(message), "webhook", str(webhook))
}
