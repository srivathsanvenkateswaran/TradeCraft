package cli

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/customjs"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/version"
)

// globalFlags work with every command, before or after it.
var globalFlags = flagSpec{"json": false, "connect": true, "headless": false, "root": true, "help": false, "h": false, "version": false}

// env is what a command runs with.
type env struct {
	ctx    context.Context
	b      Backend
	paths  Paths
	json   bool
	in     io.Reader
	out    io.Writer
	errOut io.Writer
}

type command struct {
	name    string
	args    string // usage after the name
	summary string
	flags   flagSpec
	help    string // more detail for `help <command>`
	run     func(e *env, a args) error
}

var commands []*command

func init() {
	commands = []*command{
		{name: "health", summary: "Show whether TradeCraft and its data sources are working", run: runHealth},
		{name: "search", args: "<query>", summary: "Find symbols (crypto, stocks, forex, futures, your CSV files)", run: runSearch},
		{name: "resolve", args: "<symbol>...", summary: "Show what a typed symbol means (btc -> BINANCE:BTCUSDT)", run: runResolve},
		{name: "quote", args: "<symbol>...", summary: "Latest price, day change and volume", run: runQuote},
		{name: "candles", args: "<symbol>", summary: "OHLCV bars, oldest first",
			flags: flagSpec{"tf": true, "limit": true, "csv": false},
			help:  "  --tf TF        timeframe: 1m 5m 15m 1h 4h 1D 1W 1M, or custom like 7m 2h 3D (default 1D)\n  --limit N      the most recent N bars, at least 1 (default 100, up to 50000)\n  --csv          CSV: time,open,high,low,close,volume (Unix seconds), the format the app imports\n  --json         the API's JSON: { symbol, tf, provider, candles, notes }",
			run:   runCandles},
		{name: "indicators", args: "[filter]", summary: "List indicators with their inputs and outputs", run: runIndicators},
		{name: "compute", args: "<indicator> <symbol>", summary: "Run an indicator on a symbol and show its last values",
			flags: flagSpec{"tf": true, "param": true, "p": true, "bars": true, "last": true},
			help:  "  --tf TF          timeframe (default 1D)\n  --param k=v      an input, repeatable or comma-separated: --param length=21 --param source=hl2\n  --bars N         bars to load and compute on (default 500)\n  --last N         rows to show (default 20)\n\nExample: tradecraft-cli compute rsi BTCUSDT --tf 4h --param length=14",
			run:   runCompute},
		{name: "backtest", args: "<symbol>", summary: "Test a strategy (README \"Strategy format\") on past bars",
			flags: flagSpec{"tf": true, "limit": true, "strategy": true, "quant-checks": false, "trades": true},
			help:  "  --strategy FILE   strategy JSON, the format the tester's Edit as JSON shows (- reads stdin)\n  --tf TF           timeframe (default 1D)\n  --limit N         bars to test on (default 1500)\n  --quant-checks    also run walk-forward, overfitting, deflated Sharpe, cost stress, nearby settings and Monte Carlo\n  --trades N        trades to list (default 10; --json always has them all)",
			run:   runBacktest},
		{name: "scan", args: "<symbol>...", summary: "Check rules on the latest bar of many symbols",
			flags: flagSpec{"tf": true, "file": true, "rule": true, "indicator": true, "i": true},
			help:  "  --rule 'L OP R'          a condition, repeatable: --rule 'rsi < 30' --rule 'close > sma'\n  --indicator key=id,k=v   an indicator the rules name: --indicator rsi=rsi,length=14\n  --file FILE              JSON { indicators, rules }, or a strategy (its entryLong are the rules)\n  --tf TF                  timeframe (default 1D)\n\nOperators: > < >= <= crossesAbove crossesBelow crosses. Up to 150 symbols.",
			run:   runScan},
		{name: "screener", args: "<crypto|stocks|etf|india>", summary: "Screener rows for a market",
			flags: flagSpec{"limit": true, "sort": true, "asc": false, "filter": true},
			help:  "  --sort COL     sort by changePct, volume, price or marketCap (largest first)\n  --asc          smallest first\n  --filter TEXT  keep rows whose ticker, name or sector contains TEXT\n  --limit N      rows to show (default 25 in a table, all with --json; 0 for all)",
			run:   runScreener},
		{name: "news", args: "<symbol>", summary: "Recent headlines for a coin or US stock", flags: flagSpec{"limit": true}, run: runNews},
		{name: "financials", args: "<symbol>", summary: "Key stats and statements for a US company, market stats for a coin",
			flags: flagSpec{"frequency": true, "quarterly": false},
			help:  "  --quarterly    quarterly statements instead of annual",
			run:   runFinancials},
		{name: "calendar", args: "[economic|earnings|dividends]", summary: "This week's economic events, or US earnings and dividends",
			flags: flagSpec{"days": true, "impact": true},
			help:  "  --impact LEVEL   economic events of this impact only: High, Medium, Low, Holiday\n  --days N         earnings and dividends for the next N trading days (default 5)",
			run:   runCalendar},
		{name: "alerts", args: "list|log|add|rm", summary: "List, add or remove alerts",
			flags: flagSpec{"tf": true, "when": true, "match": true, "indicator": true, "i": true, "trigger": true, "message": true, "webhook": true, "watchlist": true, "file": true},
			help: "  alerts list\n  alerts log                       the last times an alert fired\n  alerts add <symbol> --when 'close crossesAbove 100000' [--tf 1h] [--trigger once|oncePerBar|oncePerBarClose|oncePerMinute]\n             [--when ...] [--match all|any] [--indicator rsi=rsi,length=14] [--message TEXT] [--webhook URL]\n  alerts add --watchlist NAME --when ...      every symbol on a watchlist\n  alerts add --file alert.json                the body POST /api/alerts takes (docs/api.md)\n  alerts rm <id>...\n\n" +
				"Headless, an alert change goes to the TradeCraft app running on the same data folder when there is\none (it checks alerts every 15 s), and into the data folder's alerts.json when there isn't.",
			run: runAlerts},
		{name: "pairing", args: "[list|revoke <id>|revoke all|resume|host-code]", summary: "Show the code that pairs a browser on another machine, and revoke paired browsers",
			help: pairingHelp, run: runPairing},
		{name: "keys", args: "list|set|remove|test|login [source]", summary: "Your own data keys: which are set, adding, removing and trying one", help: keysHelp, run: runKeys},
		{name: "mcp", summary: "Run the MCP server on stdin/stdout for AI agents (Claude Code, Codex, ...)", run: runMCP},
		{name: "version", summary: "Print the version", run: func(e *env, a args) error {
			fmt.Fprintln(e.out, version.Line("tradecraft-cli"))
			return nil
		}},
	}
}

func findCommand(name string) *command {
	for _, c := range commands {
		if c.name == name {
			return c
		}
	}
	return nil
}

// Main runs tradecraft-cli with argv (without the program name) and returns the exit code.
func Main(argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(argv) == 0 {
		usage(stdout)
		return 0
	}
	// The command is the first argument that isn't a global flag or its value.
	var cmd *command
	cmdAt := -1
	for i := 0; i < len(argv); i++ {
		s := argv[i]
		if strings.HasPrefix(s, "-") {
			name, _, hasVal := strings.Cut(strings.TrimLeft(s, "-"), "=")
			if takes, ok := globalFlags[name]; ok && takes && !hasVal {
				i++
			}
			continue
		}
		if s == "help" {
			if i+1 < len(argv) {
				if c := findCommand(argv[i+1]); c != nil {
					commandHelp(stdout, c)
					return 0
				}
			}
			usage(stdout)
			return 0
		}
		cmd = findCommand(s)
		if cmd == nil {
			fmt.Fprintf(stderr, "tradecraft-cli: unknown command %q (tradecraft-cli help lists them)\n", s)
			return 2
		}
		cmdAt = i
		break
	}
	rest := append(append([]string{}, argv[:max(cmdAt, 0)]...), argv[cmdAt+1:]...)
	if cmd == nil {
		rest = argv
	}
	spec := flagSpec{}
	for k, v := range globalFlags {
		spec[k] = v
	}
	if cmd != nil {
		for k, v := range cmd.flags {
			spec[k] = v
		}
	}
	a, err := parseArgs(rest, spec)
	if err != nil && cmd != nil && cmd.name == "keys" {
		fmt.Fprintln(stderr, "tradecraft-cli keys: "+noKeyArgs)
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "tradecraft-cli: %v\n", err)
		return 2
	}
	if a.on("version") && !a.on("help") && !a.on("h") {
		fmt.Fprintln(stdout, version.Line("tradecraft-cli"))
		return 0
	}
	if a.on("help") || a.on("h") {
		if cmd != nil {
			commandHelp(stdout, cmd)
		} else {
			usage(stdout)
		}
		return 0
	}
	if cmd == nil {
		usage(stderr)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	paths := FindPaths(a.str("root", ""))
	if paths.Root == "" && (a.str("root", "") != "" || os.Getenv("TRADECRAFT_ROOT") != "") {
		fmt.Fprintf(stderr, "tradecraft-cli: %s\n", paths.Problem)
		return 2
	}
	e := &env{ctx: ctx, b: pickBackend(a, paths), paths: paths, json: a.on("json"), in: stdin, out: stdout, errOut: stderr}
	if err := cmd.run(e, a); err != nil {
		var ue usageError
		if errors.As(err, &ue) {
			fmt.Fprintf(stderr, "tradecraft-cli %s: %v\nUsage: tradecraft-cli %s %s\n", cmd.name, err, cmd.name, cmd.args)
			return 2
		}
		fmt.Fprintf(stderr, "tradecraft-cli %s: %v\n", cmd.name, err)
		return 1
	}
	return 0
}

// pickBackend is headless unless --connect or TRADECRAFT_URL names a running app (--headless
// overrides TRADECRAFT_URL).
func pickBackend(a args, paths Paths) Backend {
	url := a.str("connect", "")
	if url == "" && !a.on("headless") {
		url = os.Getenv("TRADECRAFT_URL")
	}
	if url != "" {
		return NewRemote(url)
	}
	return NewLocal(paths, version.Short())
}

type usageError struct{ msg string }

func (u usageError) Error() string { return u.msg }

func needArgs(a args, n int, what string) error {
	if len(a.pos) < n {
		return usageError{"missing " + what}
	}
	return nil
}

func usage(w io.Writer) {
	fmt.Fprintf(w, "tradecraft-cli %s: TradeCraft from the command line, and an MCP server for AI agents.\n\n", version.Short())
	fmt.Fprintln(w, "Usage: tradecraft-cli <command> [arguments] [flags]")
	fmt.Fprintln(w, "\nCommands:")
	tw := newTable(w)
	for _, c := range commands {
		tw.row("  "+strings.TrimSpace(c.name+" "+c.args), c.summary)
	}
	tw.flush()
	fmt.Fprint(w, `
Flags for every command:
  --json             machine-readable JSON instead of tables
  --connect URL      use a running TradeCraft (http://127.0.0.1:3777) instead of working headless;
                     TRADECRAFT_URL sets it too, --headless ignores TRADECRAFT_URL
  --root DIR         the TradeCraft folder (custom/, data/); TRADECRAFT_ROOT sets it too
  --version          print the version, as the version command does

Headless (the default) runs everything in this process and uses the app's data folder: QT_DATA_DIR,
else data/ in the TradeCraft folder. QT_OFFLINE=1 serves the bundled test data.

tradecraft-cli help <command> shows a command's flags. Nothing here places orders.
`)
}

func commandHelp(w io.Writer, c *command) {
	fmt.Fprintf(w, "tradecraft-cli %s %s\n\n%s\n", c.name, c.args, c.summary)
	if c.help != "" {
		fmt.Fprintf(w, "\n%s\n", c.help)
	}
	fmt.Fprintln(w, "\nAlso: --json, --connect URL, --headless, --root DIR")
}

// ---------- output ----------

func (e *env) printJSON(raw []byte) error {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		_, err = e.out.Write(raw)
		return err
	}
	buf.WriteByte('\n')
	_, err := e.out.Write(buf.Bytes())
	return err
}

func (e *env) printValue(v any) error {
	b, err := jsonx.Marshal(v)
	if err != nil {
		return err
	}
	return e.printJSON(b)
}

// ---------- commands ----------

type healthReply struct {
	OK        bool                       `json:"ok"`
	Version   string                     `json:"version"`
	Root      string                     `json:"root"`
	DataDir   string                     `json:"dataDir"`
	Problem   string                     `json:"problem"`
	Offline   bool                       `json:"offline"`
	Providers map[string]json.RawMessage `json:"providers"`
	Feeds     []string                   `json:"feeds"`
	Yahoo     string                     `json:"yahoo"`
	Alerts    *int                       `json:"alerts"`
	Custom    []struct {
		File  string  `json:"file"`
		ID    string  `json:"id"`
		Error *string `json:"error"`
	} `json:"custom"`
}

func runHealth(e *env, a args) error {
	raw, err := e.b.Health(e.ctx)
	if err != nil {
		return err
	}
	if e.json {
		return e.printJSON(raw)
	}
	var h healthReply
	if err := json.Unmarshal(raw, &h); err != nil {
		return err
	}
	mode := e.b.Mode()
	if mode != "headless" {
		mode = "connected to " + mode
	}
	fmt.Fprintf(e.out, "TradeCraft %s, %s\n", h.Version, mode)
	t := newTable(e.out)
	if h.Root != "" {
		t.row("Folder", h.Root)
	} else {
		t.row("Folder", "none: "+h.Problem)
	}
	if h.DataDir != "" {
		t.row("Data", h.DataDir)
	}
	if h.Offline {
		t.row("Offline", "yes: bundled test data, no network")
	}
	feeds := "none (public sources only)"
	if len(h.Feeds) > 0 {
		feeds = strings.Join(h.Feeds, ", ")
	}
	t.row("Your feeds", feeds)
	if h.Yahoo != "" {
		t.row("Yahoo", h.Yahoo)
	}
	if h.Alerts != nil {
		t.row("Active alerts", strconv.Itoa(*h.Alerts))
	}
	for _, c := range h.Custom {
		status := "loaded"
		if c.Error != nil {
			status = "error: " + *c.Error
		}
		t.row("Custom indicator", c.ID+": "+status)
	}
	t.flush()
	if len(h.Providers) > 0 {
		fmt.Fprintln(e.out, "\nSources used so far:")
		names := make([]string, 0, len(h.Providers))
		for k := range h.Providers {
			names = append(names, k)
		}
		sort.Strings(names)
		t := newTable(e.out)
		for _, n := range names {
			var p struct {
				OK    bool   `json:"ok"`
				At    string `json:"at"`
				Error string `json:"error"`
			}
			json.Unmarshal(h.Providers[n], &p)
			st := "ok"
			if !p.OK {
				st = "failing: " + p.Error
			}
			t.row("  "+n, st, p.At)
		}
		t.flush()
	}
	return nil
}

func runSearch(e *env, a args) error {
	if err := needArgs(a, 1, "query"); err != nil {
		return err
	}
	raw, err := e.b.Search(e.ctx, strings.Join(a.pos, " "))
	if err != nil {
		return err
	}
	if e.json {
		return e.printJSON(raw)
	}
	var rows []struct{ Symbol, Name, Type, Exchange string }
	if err := json.Unmarshal(raw, &rows); err != nil {
		return err
	}
	if len(rows) == 0 {
		fmt.Fprintln(e.errOut, "No matches.")
		return nil
	}
	t := newTable(e.out)
	t.row("SYMBOL", "NAME", "TYPE", "EXCHANGE")
	for _, r := range rows {
		t.row(r.Symbol, r.Name, r.Type, r.Exchange)
	}
	t.flush()
	return nil
}

func runResolve(e *env, a args) error {
	if err := needArgs(a, 1, "symbol"); err != nil {
		return err
	}
	var all []json.RawMessage
	t := newTable(e.out)
	if !e.json {
		t.row("INPUT", "ID", "EXCHANGE", "TICKER")
	}
	for _, s := range splitSymbols(a.pos) {
		raw, err := e.b.Resolve(e.ctx, s)
		if err != nil {
			return fmt.Errorf("%s: %w", s, err)
		}
		all = append(all, raw)
		var r struct{ ID, Exchange, Ticker string }
		json.Unmarshal(raw, &r)
		t.row(s, r.ID, r.Exchange, r.Ticker)
	}
	if e.json {
		if len(all) == 1 {
			return e.printJSON(all[0])
		}
		return e.printValue(all)
	}
	t.flush()
	return nil
}

type quote struct {
	Price     *float64 `json:"price"`
	ChangePct *float64 `json:"changePct"`
	Volume    *float64 `json:"volume"`
	Error     string   `json:"error"`
	// The trade outside a US stock's regular hours, when there is one (providers.Quote).
	ExtPrice     *float64 `json:"extPrice"`
	ExtChangePct *float64 `json:"extChangePct"`
	Session      string   `json:"session"`
}

// extText is q's trade outside the regular session for the table: "337.67 -0.03% pre", "" without one.
func (q quote) extText() string {
	if q.ExtPrice == nil {
		return ""
	}
	return fmtNum(*q.ExtPrice) + " " + fmtPctP(q.ExtChangePct) + " " + q.Session
}

func runQuote(e *env, a args) error {
	syms := splitSymbols(a.pos)
	if len(syms) == 0 {
		return usageError{"missing symbol"}
	}
	raw, err := e.b.Quotes(e.ctx, syms)
	if err != nil {
		return err
	}
	var qs map[string]quote
	if err := json.Unmarshal(raw, &qs); err != nil {
		return err
	}
	keys := make([]string, 0, len(qs))
	var failed []string
	for k, q := range qs {
		keys = append(keys, k)
		if q.Error != "" {
			failed = append(failed, k)
		}
	}
	sort.Strings(keys)
	sort.Strings(failed)
	// Exit 1 when any symbol failed, after printing the ones that worked.
	var fail error
	if len(failed) > 0 {
		fail = fmt.Errorf("no quote for %s", strings.Join(failed, ", "))
	}
	if e.json {
		if err := e.printJSON(raw); err != nil {
			return err
		}
		return fail
	}
	// PRICE and CHANGE are the regular session's; a US stock outside its regular hours has the pre- or
	// post-market trade in EXT HOURS, with its change from that close, as --json has it (extPrice).
	ext := false
	for _, q := range qs {
		ext = ext || q.ExtPrice != nil
	}
	t := newTable(e.out)
	if ext {
		t.row("SYMBOL", "PRICE", "CHANGE", "VOLUME", "EXT HOURS")
	} else {
		t.row("SYMBOL", "PRICE", "CHANGE", "VOLUME")
	}
	for _, k := range keys {
		q := qs[k]
		if q.Error != "" {
			t.row(k, "-", "-", "-", q.Error)
			continue
		}
		if ext {
			t.row(k, fmtNumP(q.Price), fmtPctP(q.ChangePct), fmtBigP(q.Volume), q.extText())
		} else {
			t.row(k, fmtNumP(q.Price), fmtPctP(q.ChangePct), fmtBigP(q.Volume))
		}
	}
	t.flush()
	return fail
}

func runCandles(e *env, a args) error {
	if err := needArgs(a, 1, "symbol"); err != nil {
		return err
	}
	limit, err := a.num("limit", 100)
	if err != nil {
		return err
	}
	if limit < 1 {
		return usageError{fmt.Sprintf("--limit must be at least 1, not %d", limit)}
	}
	tf := a.str("tf", "1D")
	if e.json {
		raw, err := e.b.Candles(e.ctx, a.pos[0], tf, max(limit, 10))
		if err != nil {
			return err
		}
		if limit < 10 { // the API's minimum is 10 bars
			c, err := LoadCandles(e.ctx, e.b, a.pos[0], tf, limit)
			if err != nil {
				return err
			}
			return e.printValue(c)
		}
		return e.printJSON(raw)
	}
	c, err := LoadCandles(e.ctx, e.b, a.pos[0], tf, limit)
	if err != nil {
		return err
	}
	if a.on("csv") {
		w := csv.NewWriter(e.out)
		w.Write([]string{"time", "open", "high", "low", "close", "volume"})
		for _, k := range c.Candles {
			w.Write([]string{strconv.FormatInt(k.Time, 10), fnum(k.Open), fnum(k.High), fnum(k.Low), fnum(k.Close), fnum(k.Volume)})
		}
		w.Flush()
		fmt.Fprintf(e.errOut, "%s %s, %d bars from %s\n", c.Symbol, c.Tf, len(c.Candles), c.Provider)
		return w.Error()
	}
	fmt.Fprintf(e.out, "%s %s from %s\n", c.Symbol, c.Tf, c.Provider)
	for _, n := range c.Notes {
		fmt.Fprintf(e.out, "Note: %s\n", n)
	}
	t := newTable(e.out)
	t.row("TIME", "OPEN", "HIGH", "LOW", "CLOSE", "VOLUME")
	for _, k := range c.Candles {
		t.row(fmtTime(k.Time, c.Tf), fmtNum(k.Open), fmtNum(k.High), fmtNum(k.Low), fmtNum(k.Close), fmtBig(k.Volume))
	}
	t.flush()
	return nil
}

type IndicatorSummary struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Inputs []struct {
		Key     string   `json:"key"`
		Type    string   `json:"type"`
		Default any      `json:"default"`
		Options []string `json:"options,omitempty"`
	} `json:"inputs"`
	Outputs []string `json:"outputs"`
}

func FilterIndicators(raw json.RawMessage, query string) ([]IndicatorSummary, error) {
	var all []IndicatorSummary
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return all, nil
	}
	var out []IndicatorSummary
	for _, s := range all {
		if strings.Contains(strings.ToLower(s.ID+" "+s.Name), q) {
			out = append(out, s)
		}
	}
	return out, nil
}

func runIndicators(e *env, a args) error {
	raw, err := e.b.Indicators(e.ctx)
	if err != nil {
		return err
	}
	list, err := FilterIndicators(raw, strings.Join(a.pos, " "))
	if err != nil {
		return err
	}
	if e.json {
		if len(a.pos) == 0 {
			return e.printJSON(raw)
		}
		return e.printValue(list)
	}
	t := newTable(e.out)
	t.row("ID", "NAME", "INPUTS", "OUTPUTS")
	for _, s := range list {
		var in []string
		for _, i := range s.Inputs {
			in = append(in, i.Key+"="+fmt.Sprint(i.Default))
		}
		t.row(s.ID, s.Name, strings.Join(in, " "), strings.Join(s.Outputs, " "))
	}
	t.flush()
	return nil
}

func runCompute(e *env, a args) error {
	if err := needArgs(a, 2, "indicator and symbol"); err != nil {
		return err
	}
	params, err := parseParams(append(a.all("param"), a.all("p")...))
	if err != nil {
		return err
	}
	bars, err := a.num("bars", 500)
	if err != nil {
		return err
	}
	last, err := a.num("last", 20)
	if err != nil {
		return err
	}
	c, err := Compute(e.ctx, e.b, e.paths, a.pos[0], a.pos[1], a.str("tf", "1D"), params, bars, last)
	var pe paramError
	if errors.As(err, &pe) {
		return usageError{pe.msg}
	}
	if err != nil {
		return err
	}
	if e.json {
		return e.printValue(c)
	}
	var ps []string
	for k, v := range c.Params {
		ps = append(ps, k+"="+fmt.Sprint(v))
	}
	sort.Strings(ps)
	fmt.Fprintf(e.out, "%s (%s) on %s %s from %s, %d bars", c.Name, c.Indicator, c.Symbol, c.Tf, c.Provider, c.Bars)
	if len(ps) > 0 {
		fmt.Fprintf(e.out, "; %s", strings.Join(ps, " "))
	}
	fmt.Fprintln(e.out)
	t := newTable(e.out)
	head := make([]string, len(c.Columns))
	for i, col := range c.Columns {
		head[i] = strings.ToUpper(col)
	}
	t.row(head...)
	for _, r := range c.Rows {
		cells := []string{fmt.Sprint(r[0])}
		for _, v := range r[1:] {
			cells = append(cells, fmtAny(v))
		}
		t.row(cells...)
	}
	t.flush()
	if len(c.Markers) > 0 {
		fmt.Fprintln(e.out, "\nMarkers:")
		for _, m := range c.Markers {
			fmt.Fprintf(e.out, "  %s  %s %s  %s\n", m.Time, m.Shape, m.Position, m.Text)
		}
	}
	return nil
}

func readInput(e *env, file string) ([]byte, error) {
	if file == "-" {
		return io.ReadAll(e.in)
	}
	return os.ReadFile(file)
}

type statsView struct {
	NetProfitPct    *float64 `json:"netProfitPct"`
	OpenPnL         *float64 `json:"openPnl"`
	TotalPnLPct     *float64 `json:"totalPnlPct"`
	BuyHoldPct      *float64 `json:"buyHoldPct"`
	CagrPct         *float64 `json:"cagrPct"`
	TotalTrades     int      `json:"totalTrades"`
	WinRatePct      *float64 `json:"winRatePct"`
	ProfitFactor    *float64 `json:"profitFactor"`
	MaxDrawdownPct  *float64 `json:"maxDrawdownPct"`
	AvgTradePct     *float64 `json:"avgTradePct"`
	Sharpe          *float64 `json:"sharpe"`
	Sortino         *float64 `json:"sortino"`
	ExposurePct     *float64 `json:"exposurePct"`
	FeesAndSlippage string   `json:"feesAndSlippage"`
	Fills           string   `json:"fills"`
	Unfilled        int      `json:"unfilled,omitempty"`
}

type quantView struct {
	Passed int `json:"passed"`
	Total  int `json:"total"`
	Gates  []struct {
		Label string `json:"label"`
		Value string `json:"value"`
		Pass  bool   `json:"pass"`
	} `json:"gates"`
}

func runBacktest(e *env, a args) error {
	if err := needArgs(a, 1, "symbol"); err != nil {
		return err
	}
	file := a.str("strategy", "")
	if file == "" {
		return usageError{"missing --strategy FILE (the strategy JSON; - reads stdin)"}
	}
	b, err := readInput(e, file)
	if err != nil {
		return err
	}
	strategy, err := NormalizeStrategy(b)
	if err != nil {
		return err
	}
	limit, err := a.num("limit", 1500)
	if err != nil {
		return err
	}
	nTrades, err := a.num("trades", 10)
	if err != nil {
		return err
	}
	body := ObjJSON("symbol", a.pos[0], "tf", a.str("tf", "1D"), "limit", limit, "strategy", strategy, "quantChecks", a.on("quant-checks"))
	raw, err := e.b.Backtest(e.ctx, body)
	if err != nil {
		return err
	}
	if e.json {
		return e.printJSON(raw)
	}
	s, err := SummarizeBacktest(raw, nTrades)
	if err != nil {
		return err
	}
	var st statsView
	json.Unmarshal(s.Stats, &st)
	fmt.Fprintf(e.out, "%s %v from %s: %d bars, %s to %s\n\n", s.Symbol, s.Tf, s.Provider, s.Bars, s.From, s.To)
	t := newTable(e.out)
	t.row("Net profit", fmtPctP(st.NetProfitPct), "buy and hold "+fmtPctP(st.BuyHoldPct))
	if s.OpenTrade != nil {
		t.row("Open P&L", fmtNumP(st.OpenPnL), "total P&L "+fmtPctP(st.TotalPnLPct))
	}
	t.row("CAGR", fmtPctP(st.CagrPct))
	t.row("Max drawdown", fmtPctU(st.MaxDrawdownPct))
	t.row("Trades", strconv.Itoa(st.TotalTrades), "win rate "+fmtPctU(st.WinRatePct))
	t.row("Profit factor", fmtNumP(st.ProfitFactor))
	t.row("Avg trade", fmtPctP(st.AvgTradePct))
	t.row("Sharpe", fmtNumP(st.Sharpe), "Sortino "+fmtNumP(st.Sortino))
	t.row("Exposure", fmtPctU(st.ExposurePct))
	if st.FeesAndSlippage != "" {
		t.row("Costs", st.FeesAndSlippage)
	}
	if st.Fills != "" {
		t.row("Fills", st.Fills)
	}
	if u := backtest.UnfilledNote(st.Unfilled, st.TotalTrades > 0 || s.OpenTrade != nil, backtest.PointValueOf(s.Symbol)); u != "" {
		t.row("Unfilled", u)
	}
	t.flush()
	if len(s.QuantChecks) > 0 && string(s.QuantChecks) != "null" {
		var q quantView
		json.Unmarshal(s.QuantChecks, &q)
		fmt.Fprintf(e.out, "\nQuant checks: %d of %d passed\n", q.Passed, q.Total)
		t := newTable(e.out)
		for _, g := range q.Gates {
			mark := "FAIL"
			if g.Pass {
				mark = "pass"
			}
			t.row("  "+mark, g.Label, g.Value)
		}
		t.flush()
	}
	if len(s.Trades) > 0 {
		fmt.Fprintf(e.out, "\nTrades (last %d of %d):\n", len(s.Trades), s.TotalTrades)
		t := newTable(e.out)
		t.row("  SIDE", "ENTRY", "EXIT", "ENTRY PRICE", "EXIT PRICE", "P&L", "BARS", "EXIT REASON")
		for _, tr := range s.Trades {
			t.row("  "+tr.Side, tr.Entry, tr.Exit, fmtNumP(tr.EntryPrice), fmtNumP(tr.ExitPrice), fmtPctP(tr.PnLPct), strconv.Itoa(tr.Bars), tr.ExitReason)
		}
		t.flush()
	}
	if tr := s.OpenTrade; tr != nil {
		fmt.Fprintln(e.out, "\nOpen trade, valued at the last close:")
		t := newTable(e.out)
		t.row("  "+tr.Side, tr.Entry, tr.Exit, fmtNumP(tr.EntryPrice), fmtNumP(tr.ExitPrice), fmtPctP(tr.PnLPct), strconv.Itoa(tr.Bars), tr.ExitReason)
		t.flush()
	}
	fmt.Fprintln(e.out, "\nA backtest shows how rules did on past prices. It doesn't tell you whether the result was luck.")
	return nil
}

// scanBody builds POST /api/scan from --file, --rule and --indicator.
func scanBody(e *env, a args, symbols []string) ([]byte, error) {
	var indicators, rules json.RawMessage
	if file := a.str("file", ""); file != "" {
		b, err := readInput(e, file)
		if err != nil {
			return nil, err
		}
		var f struct {
			Indicators json.RawMessage `json:"indicators"`
			Rules      json.RawMessage `json:"rules"`
			EntryLong  json.RawMessage `json:"entryLong"`
			Strategy   *struct {
				Indicators json.RawMessage `json:"indicators"`
				EntryLong  json.RawMessage `json:"entryLong"`
			} `json:"strategy"`
		}
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		indicators, rules = f.Indicators, f.Rules
		if len(rules) == 0 {
			rules = f.EntryLong
		}
		if len(rules) == 0 && f.Strategy != nil {
			indicators, rules = f.Strategy.Indicators, f.Strategy.EntryLong
		}
	}
	var extraRules []any
	for _, r := range a.all("rule") {
		rule, err := parseRule(r)
		if err != nil {
			return nil, err
		}
		extraRules = append(extraRules, rule)
	}
	inds := append(a.all("indicator"), a.all("i")...)
	if len(extraRules) > 0 || len(inds) > 0 {
		var ruleList []any
		if len(rules) > 0 {
			json.Unmarshal(rules, &ruleList)
		}
		ruleList = append(ruleList, extraRules...)
		rb, _ := json.Marshal(ruleList)
		rules = rb
		indMap := map[string]any{}
		if len(indicators) > 0 {
			json.Unmarshal(indicators, &indMap)
		}
		for _, s := range inds {
			k, v, err := parseIndicator(s)
			if err != nil {
				return nil, err
			}
			indMap[k] = v
		}
		ib, _ := json.Marshal(indMap)
		indicators = ib
	}
	if len(rules) == 0 || string(rules) == "null" || string(rules) == "[]" {
		return nil, usageError{"give the rules with --rule 'rsi < 30' or --file"}
	}
	return ObjJSON("symbols", symbols, "tf", a.str("tf", "1D"), "indicators", indicators, "rules", rules), nil
}

type ScanRow struct {
	Symbol string   `json:"symbol"`
	Pass   bool     `json:"pass"`
	Passes []bool   `json:"passes"`
	Close  *float64 `json:"close"`
	Error  string   `json:"error"`
}

func runScan(e *env, a args) error {
	symbols := splitSymbols(a.pos)
	if len(symbols) == 0 {
		return usageError{"missing symbols"}
	}
	body, err := scanBody(e, a, symbols)
	if err != nil {
		return err
	}
	raw, err := e.b.Scan(e.ctx, body)
	if err != nil {
		return err
	}
	if e.json {
		return e.printJSON(raw)
	}
	var rows []ScanRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return err
	}
	t := newTable(e.out)
	t.row("SYMBOL", "PASS", "CLOSE", "RULES")
	n := 0
	for _, r := range rows {
		if r.Error != "" {
			t.row(r.Symbol, "error", "-", r.Error)
			continue
		}
		var marks []string
		for _, p := range r.Passes {
			if p {
				marks = append(marks, "yes")
			} else {
				marks = append(marks, "no")
			}
		}
		pass := "no"
		if r.Pass {
			pass = "YES"
			n++
		}
		t.row(r.Symbol, pass, fmtNumP(r.Close), strings.Join(marks, " "))
	}
	t.flush()
	fmt.Fprintf(e.out, "\n%d of %d pass\n", n, len(rows))
	return nil
}

func runScreener(e *env, a args) error {
	universe := "crypto"
	if len(a.pos) > 0 {
		universe = a.pos[0]
	}
	switch universe {
	case "crypto", "stocks", "etf", "india":
	default:
		return usageError{fmt.Sprintf("unknown universe %q: crypto, stocks, etf or india", universe)}
	}
	// Tables show 25 rows by default; --json gives every row unless --limit says otherwise.
	def := 25
	if e.json {
		def = 0
	}
	limit, err := a.num("limit", def)
	if err != nil {
		return err
	}
	if limit < 0 {
		return usageError{fmt.Sprintf("--limit must be 0 (all) or more, not %d", limit)}
	}
	raw, err := e.b.Screener(e.ctx, universe)
	if err != nil {
		return err
	}
	rows, total, err := ScreenerRows(raw, a.str("sort", ""), a.on("asc"), a.str("filter", ""), limit)
	if err != nil {
		return err
	}
	if e.json {
		if total > len(rows) {
			fmt.Fprintf(e.errOut, "%d of %d rows (--limit 0 for all)\n", len(rows), total)
		}
		if a.str("sort", "") == "" && a.str("filter", "") == "" && limit == 0 {
			return e.printJSON(raw)
		}
		return e.printValue(rows)
	}
	hasCap := false
	for _, r := range rows {
		if _, ok := r["marketCap"]; ok {
			hasCap = true
			break
		}
	}
	t := newTable(e.out)
	head := []string{"TICKER", "NAME", "PRICE", "CHANGE", "VOLUME"}
	if hasCap {
		head = append(head, "MKT CAP")
	}
	t.row(append(head, "SECTOR")...)
	for _, r := range rows {
		cells := []string{str(r["ticker"]), trunc(str(r["name"]), 32), fmtAny(r["price"]), fmtPctAny(r["changePct"]), fmtBigAny(r["volume"])}
		if hasCap {
			cells = append(cells, fmtBigAny(r["marketCap"]))
		}
		t.row(append(cells, str(r["sector"]))...)
	}
	t.flush()
	if total > len(rows) {
		fmt.Fprintf(e.out, "\n%d of %d rows (--limit 0 for all)\n", len(rows), total)
	}
	return nil
}

type newsReply struct {
	Items []struct {
		Title   any      `json:"title"`
		URL     string   `json:"url"`
		Source  any      `json:"source"`
		Time    *float64 `json:"time"`
		Summary any      `json:"summary"`
	} `json:"items"`
	Note string `json:"note"`
}

func runNews(e *env, a args) error {
	if err := needArgs(a, 1, "symbol"); err != nil {
		return err
	}
	limit, err := a.num("limit", 10)
	if err != nil {
		return err
	}
	raw, err := e.b.News(e.ctx, a.pos[0])
	if err != nil {
		return err
	}
	if e.json {
		return e.printJSON(raw)
	}
	var n newsReply
	if err := json.Unmarshal(raw, &n); err != nil {
		return err
	}
	for i, it := range n.Items {
		if limit > 0 && i >= limit {
			break
		}
		when := "          "
		if it.Time != nil {
			when = time.UnixMilli(int64(*it.Time)).UTC().Format("2006-01-02 15:04")
		}
		fmt.Fprintf(e.out, "%s  %s  %s\n    %s\n", when, str(it.Source), str(it.Title), it.URL)
	}
	if len(n.Items) == 0 {
		fmt.Fprintln(e.out, "No headlines.")
	}
	if n.Note != "" {
		fmt.Fprintf(e.out, "\n%s\n", n.Note)
	}
	return nil
}

type finTable struct {
	Periods []any `json:"periods"`
	Rows    []struct {
		Label  any   `json:"label"`
		Values []any `json:"values"`
	} `json:"rows"`
}

func runFinancials(e *env, a args) error {
	if err := needArgs(a, 1, "symbol"); err != nil {
		return err
	}
	freq := a.str("frequency", "annual")
	if a.on("quarterly") {
		freq = "quarterly"
	}
	raw, err := e.b.Financials(e.ctx, a.pos[0], freq)
	if err != nil {
		return err
	}
	if e.json {
		return e.printJSON(raw)
	}
	var f struct {
		Symbol       string `json:"symbol"`
		Frequency    string `json:"frequency"`
		Stats        []struct{ Label, Value any }
		NextEarnings string    `json:"nextEarnings"`
		Income       *finTable `json:"income"`
		Balance      *finTable `json:"balance"`
		Cashflow     *finTable `json:"cashflow"`
		Ratios       *finTable `json:"ratios"`
		Note         string    `json:"note"`
		Source       string    `json:"source"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "%s (%s)\n", f.Symbol, f.Frequency)
	t := newTable(e.out)
	for _, s := range f.Stats {
		t.row("  "+str(s.Label), str(s.Value))
	}
	if f.NextEarnings != "" {
		t.row("  Next earnings", f.NextEarnings)
	}
	t.flush()
	for _, sec := range []struct {
		name string
		t    *finTable
	}{{"Income statement", f.Income}, {"Balance sheet", f.Balance}, {"Cash flow", f.Cashflow}, {"Ratios", f.Ratios}} {
		if sec.t == nil || len(sec.t.Rows) == 0 {
			continue
		}
		fmt.Fprintf(e.out, "\n%s\n", sec.name)
		t := newTable(e.out)
		head := []string{""}
		for _, p := range sec.t.Periods {
			head = append(head, str(p))
		}
		t.row(head...)
		for _, r := range sec.t.Rows {
			cells := []string{"  " + str(r.Label)}
			for _, v := range r.Values {
				cells = append(cells, str(v))
			}
			t.row(cells...)
		}
		t.flush()
	}
	if f.Note != "" {
		fmt.Fprintf(e.out, "\n%s\n", f.Note)
	}
	if f.Source != "" {
		fmt.Fprintf(e.out, "Source: %s\n", f.Source)
	}
	return nil
}

// CalendarRows fetches one of the calendars as rows of plain values.
func CalendarRows(ctx context.Context, b Backend, kind string, days int, impact string) ([]map[string]any, error) {
	var raw json.RawMessage
	var err error
	switch kind {
	case "", "economic":
		raw, err = b.Calendar(ctx)
	case "earnings":
		raw, err = b.Earnings(ctx, days)
	case "dividends":
		raw, err = b.Dividends(ctx, days)
	default:
		return nil, fmt.Errorf("unknown calendar %q: economic, earnings or dividends", kind)
	}
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	if impact != "" {
		kept := rows[:0]
		for _, r := range rows {
			if strings.EqualFold(str(r["impact"]), impact) {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	return rows, nil
}

func runCalendar(e *env, a args) error {
	kind := "economic"
	if len(a.pos) > 0 {
		kind = a.pos[0]
	}
	days, err := a.num("days", 5)
	if err != nil {
		return err
	}
	rows, err := CalendarRows(e.ctx, e.b, kind, days, a.str("impact", ""))
	if err != nil {
		return err
	}
	if e.json {
		return e.printValue(rows)
	}
	t := newTable(e.out)
	switch kind {
	case "earnings":
		t.row("DATE", "SYMBOL", "NAME", "WHEN", "EPS FORECAST", "MKT CAP")
		for _, r := range rows {
			t.row(str(r["date"]), str(r["symbol"]), trunc(str(r["name"]), 32), str(r["when"]), str(r["epsForecast"]), fmtBigAny(r["marketCap"]))
		}
	case "dividends":
		t.row("DATE", "SYMBOL", "NAME", "EX-DATE", "PAY DATE", "AMOUNT")
		for _, r := range rows {
			t.row(str(r["date"]), str(r["symbol"]), trunc(str(r["name"]), 32), str(r["exDate"]), str(r["payDate"]), str(r["amount"]))
		}
	default:
		t.row("DATE", "COUNTRY", "IMPACT", "EVENT", "FORECAST", "PREVIOUS")
		for _, r := range rows {
			t.row(str(r["date"]), str(r["country"]), str(r["impact"]), str(r["title"]), str(r["forecast"]), str(r["previous"]))
		}
	}
	t.flush()
	if len(rows) == 0 {
		fmt.Fprintln(e.out, "Nothing listed.")
	}
	return nil
}

func runAlerts(e *env, a args) error {
	sub := "list"
	if len(a.pos) > 0 {
		sub = a.pos[0]
	}
	switch sub {
	case "list", "ls":
		raw, err := e.b.Alerts(e.ctx)
		if err != nil {
			return err
		}
		if e.json {
			return e.printJSON(raw)
		}
		v, err := backtest.Decode(raw)
		if err != nil {
			return err
		}
		list, _ := v.([]any)
		if len(list) == 0 {
			fmt.Fprintln(e.out, "No alerts.")
			return nil
		}
		t := newTable(e.out)
		t.row("ID", "ACTIVE", "TRIGGER", "FIRED", "ALERT")
		for _, x := range list {
			o, ok := x.(*backtest.Object)
			if !ok {
				continue
			}
			target := backtest.Prop(o, "symbol")
			if w := backtest.Prop(o, "watchlist"); backtest.Truthy(w) {
				target = "watchlist " + backtest.String(w)
			}
			active := "no"
			if backtest.Truthy(backtest.Prop(o, "active")) {
				active = "yes"
			}
			t.row(backtest.String(backtest.Prop(o, "id")), active, backtest.String(backtest.Prop(o, "trigger")),
				backtest.String(backtest.Prop(o, "fired")), alerts.Describe(o, target))
		}
		t.flush()
		return nil
	case "log", "history":
		raw, err := e.b.AlertLog(e.ctx)
		if err != nil {
			return err
		}
		if e.json {
			return e.printJSON(raw)
		}
		var log []struct {
			At, Text, Webhook string
		}
		json.Unmarshal(raw, &log)
		if len(log) == 0 {
			fmt.Fprintln(e.out, "No alert has fired yet.")
		}
		for _, l := range log {
			fmt.Fprintf(e.out, "%s  %s\n", l.At, l.Text)
		}
		return nil
	case "add":
		body, err := alertAddBody(e, a)
		if err != nil {
			return err
		}
		raw, where, err := AddAlert(e.ctx, e.b, body)
		if err != nil {
			return err
		}
		if note := where.Note("Added"); note != "" {
			fmt.Fprintln(e.errOut, note)
		}
		if e.json {
			return e.printJSON(raw)
		}
		v, _ := backtest.Decode(raw)
		o, _ := v.(*backtest.Object)
		target := backtest.Prop(o, "symbol")
		if w := backtest.Prop(o, "watchlist"); backtest.Truthy(w) {
			target = "watchlist " + backtest.String(w)
		}
		fmt.Fprintf(e.out, "Added alert %s: %s\n", backtest.String(backtest.Prop(o, "id")), alerts.Describe(o, target))
		return nil
	case "rm", "remove", "delete":
		if len(a.pos) < 2 {
			return usageError{"alerts rm needs an alert id (alerts list shows them)"}
		}
		var where WriteResult
		for _, id := range a.pos[1:] {
			var err error
			if _, where, err = RemoveAlert(e.ctx, e.b, id); err != nil {
				return err
			}
			if !e.json {
				fmt.Fprintf(e.out, "Removed alert %s\n", id)
			}
		}
		if note := where.Note("Removed"); note != "" {
			fmt.Fprintln(e.errOut, note)
		}
		if e.json {
			return e.printValue(map[string]any{"ok": true, "removed": a.pos[1:]})
		}
		return nil
	}
	return usageError{fmt.Sprintf("unknown alerts command %q: list, log, add or rm", sub)}
}

// AddAlert adds an alert and says where it went (headless only; connected, it's the app).
func AddAlert(ctx context.Context, b Backend, body []byte) (json.RawMessage, WriteResult, error) {
	if l, ok := b.(*Local); ok {
		return l.AddAlertTo(ctx, body)
	}
	raw, err := b.AddAlert(ctx, body)
	return raw, WriteResult{}, err
}

// RemoveAlert deletes an alert and says where.
func RemoveAlert(ctx context.Context, b Backend, id string) (json.RawMessage, WriteResult, error) {
	if l, ok := b.(*Local); ok {
		return l.RemoveAlertFrom(ctx, id)
	}
	raw, err := b.RemoveAlert(ctx, id)
	return raw, WriteResult{}, err
}

// Note tells a headless user where an alert change went: "" when connected (it's obvious).
func (w WriteResult) Note(did string) string {
	switch {
	case w.URL != "":
		return fmt.Sprintf("%s through the TradeCraft app running at %s, which uses this data folder.", did, w.URL)
	case w.File != "":
		return fmt.Sprintf("Saved to %s. No TradeCraft app was running on this data folder; the app loads it when it starts.", w.File)
	}
	return ""
}

func alertAddBody(e *env, a args) ([]byte, error) {
	if file := a.str("file", ""); file != "" {
		b, err := readInput(e, file)
		if err != nil {
			return nil, err
		}
		if !json.Valid(b) {
			return nil, fmt.Errorf("%s isn't valid JSON", file)
		}
		return b, nil
	}
	symbol := ""
	if len(a.pos) > 1 {
		symbol = a.pos[1]
	}
	watchlist := a.str("watchlist", "")
	if symbol == "" && watchlist == "" {
		return nil, usageError{"alerts add needs a symbol (or --watchlist NAME, or --file)"}
	}
	var conds []map[string]any
	for _, w := range a.all("when") {
		c, err := parseRule(w)
		if err != nil {
			return nil, err
		}
		conds = append(conds, c)
	}
	if len(conds) == 0 {
		return nil, usageError{"alerts add needs a condition: --when 'close crossesAbove 100000'"}
	}
	inds := map[string]any{}
	for _, s := range append(a.all("indicator"), a.all("i")...) {
		k, v, err := parseIndicator(s)
		if err != nil {
			return nil, err
		}
		inds[k] = v
	}
	return alertBody(symbol, watchlist, a.str("tf", ""), conds, a.str("match", ""), inds, a.str("trigger", ""), a.str("message", ""), a.str("webhook", "")), nil
}

// ServeMCP runs the MCP server on in and out until the client disconnects. Package mcpserver sets it: the server
// program takes its keys command from this package, and the MCP SDK isn't to come with it.
var ServeMCP func(ctx context.Context, b Backend, paths Paths, in io.Reader, out io.Writer) error

// runMCP serves MCP on e.in and e.out. Nothing else may write to the protocol stream: custom
// indicators' console output goes to stderr, and when e.out is the process's stdout, os.Stdout
// points at stderr while the server runs, so a stray print can't corrupt a JSON-RPC frame.
func runMCP(e *env, a args) error {
	if ServeMCP == nil {
		return errors.New("this program has no MCP server: tradecraft-cli has it")
	}
	customjs.SetConsole(e.errOut, e.errOut)
	defer customjs.SetConsole(os.Stdout, os.Stderr)
	if f, ok := e.out.(*os.File); ok && f == os.Stdout {
		os.Stdout = os.Stderr
		defer func() { os.Stdout = f }()
	}
	return ServeMCP(e.ctx, e.b, e.paths, e.in, e.out)
}
