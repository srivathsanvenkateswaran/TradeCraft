package backtest_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tradecraft/internal/backtest"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/quant"
	"tradecraft/internal/series"
)

type parityCase struct {
	Set      string `json:"set"`
	Strategy string `json:"strategy"` // JSON text, so both sides see the same key order
	Sub      string `json:"sub,omitempty"`
	Quant    bool   `json:"quant,omitempty"`
	MCRuns   int    `json:"mcRuns,omitempty"`
	CSV      bool   `json:"csv,omitempty"`
	// PointValue is the symbol's point value (0 for 1): both sides are told it.
	PointValue float64 `json:"pointValue,omitempty"`
}

// TestParityWithJS runs the JS tester (quant-terminal/public/lib/backtest.js and quant.js) under node
// and the Go one on the same bars and strategies: every example strategy on every fill setting,
// stops, targets, trailing stops, spreads, shorts, time exits, settings given as strings, drawn
// lines, and the errors bad strategies throw. Backtest results must match the JS JSON byte for
// byte, and so must the trades CSV. Quant check reports must match exactly in everything but
// numbers that pass through Math.pow (skew, kurtosis and what is built on them), which are held to
// 1e-9. Skipped when node isn't installed.
func TestParityWithJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	lib, _ := filepath.Abs(filepath.Join(refDir, "public", "lib"))
	if _, err := os.Stat(filepath.Join(lib, "backtest.js")); err != nil {
		t.Skip("quant-terminal is not here")
	}
	daily := btc(t)
	h1 := walk(1500, 1767571200, 3600, 11, 2500)
	sets := map[string][]series.Candle{
		"btc":    daily,
		"btcSub": subBarsOf(daily, 6, 7, 3),
		"h1":     h1,
		"h1Sub":  subBarsOf(h1, 4, 0, 5),
		"short":  walk(120, 1700000000, 86400, 21, 100),
	}
	ex := backtest.ExampleStrategies()
	var cases []parityCase
	add := func(set, strategy, sub string, quant bool) {
		cases = append(cases, parityCase{Set: set, Strategy: strategy, Sub: sub, Quant: quant, MCRuns: 300, CSV: true})
	}
	exJSON := func(name string) string {
		v, _ := ex.Get(name)
		b, _ := backtest.Marshal(v)
		return string(b)
	}
	patch := func(name, extra string) string {
		s := exJSON(name)
		return s[:len(s)-1] + "," + extra + "}"
	}
	for _, name := range ex.Keys() {
		s := exJSON(name)
		add("btc", s, "", true)
		add("btc", patch(name, `"intrabar":"ohlc","stopLossPct":3,"takeProfitPct":6`), "", false)
		add("btc", patch(name, `"intrabar":"magnifier","stopLossPct":3,"takeProfitPct":6`), "btcSub", false)
		add("h1", s, "", true)
		add("h1", patch(name, `"intrabar":"magnifier","trailingStopPct":2,"spreadPct":0.1`), "h1Sub", true)
	}
	ema := exJSON("EMA cross (9/21)")
	for _, extra := range []string{
		`"stopLossPct":2,"feePct":0,"slippagePct":0`,
		`"takeProfitPct":4`,
		`"trailingStopPct":3,"intrabar":"ohlc"`,
		`"trailingStopPct":3,"stopLossPct":1.5,"takeProfitPct":8`,
		`"spreadPct":0.2,"stopLossPct":2`,
		`"exitMatch":"any","exitLong":[{"left":"fast","op":"crossesBelow","right":"slow"},{"left":"close","op":"<","right":"slow"}]`,
		`"maxBarsInTrade":7`,
		`"positionPct":40,"initialCapital":2500`,
		`"entryShort":[{"left":"fast","op":"crossesBelow","right":"slow"}],"exitShort":[{"left":"fast","op":"crossesAbove","right":"slow"}]`,
		`"entryShort":[{"left":"fast","op":"crossesBelow","right":"slow"}],"exitShort":[],"stopLossPct":4,"intrabar":"ohlc","spreadPct":0.05`,
		`"feePct":"0.2","slippagePct":"0.1","stopLossPct":"3","positionPct":"50","maxBarsInTrade":"20"`,
		`"stopLossPct":"0"`,
		`"spreadPct":"0","takeProfitPct":null,"intrabar":"bogus"`,
		`"feePct":null`,
		// TradingView's RSI strategy's reversals, its order ids and a commission on both sides of a short.
		`"entryShort":[{"left":"fast","op":"crossesBelow","right":"slow"}],"entryLongName":"RsiLE","entryShortName":"RsiSE","feePct":0.1`,
		`"entryShort":[{"left":"fast","op":"crossesBelow","right":"slow"}],"entryLongName":" ","entryShortName":7,"slippagePct":0.05,"feePct":0.1`,
		// Names the CSV has to quote.
		`"entryShort":[{"left":"fast","op":"crossesBelow","right":"slow"}],"entryLongName":"Rsi, \"LE\"","entryShortName":"Rsi\nSE"`,
	} {
		add("btc", ema[:len(ema)-1]+","+extra+"}", "", false)
	}
	// A futures contract's point value: ES's 50 and CL's 1,000, longs and shorts, costs, stops and an open trade,
	// and an unknown one.
	for _, pv := range []float64{50, 1000, 0.5, -1} {
		for _, extra := range []string{
			`"feePct":0.1,"slippagePct":0.05,"stopLossPct":2,"takeProfitPct":4,"positionPct":"50","initialCapital":200000000`,
			`"entryShort":[{"left":"fast","op":"crossesBelow","right":"slow"}],"spreadPct":0.2,"trailingStopPct":3,"intrabar":"ohlc","feePct":0.1,"initialCapital":300000000`,
			// Too little for one contract: no trades, each entry counted as unfilled.
			`"initialCapital":1000`,
		} {
			cases = append(cases, parityCase{Set: "btc", Strategy: ema[:len(ema)-1] + "," + extra + "}", CSV: true, PointValue: pv})
		}
	}
	for _, s := range []string{
		`{"indicators":{},"entryShort":[{"left":"close","op":"<","right":"95"}],"exitShort":[{"left":"close","op":"<","right":50}],"feePct":0,"slippagePct":0}`,
		`{"entryLong":[{"left":"close","op":"crosses","right":{"line":{"t1":1700000000,"p1":95,"t2":1705000000,"p2":110,"extend":"right"}}}],"exitLong":[{"left":"hl2","op":"<=","right":"ohlc4"}]}`,
		`{"entryLong":[{"left":"close","op":"crossesAbove","right":{"line":{"t1":1700000000,"p1":90,"t2":1702000000,"p2":100,"extend":"both"}}}],"exitLong":[{"left":"hlcc4","op":">=","right":" 120 "}]}`,
		`{"indicators":{"m":{"id":"macd","params":{"fast":"8","slow":21}}},"entryLong":[{"left":"m.histogram","op":"crossesAbove","right":0}],"exitLong":[{"left":"m","op":"crossesBelow","right":"m.signal"}],"entryShort":[{"left":"m.histogram","op":"crossesBelow","right":0}]}`,
	} {
		add("short", s, "", false)
		add("btc", s, "", true)
	}
	// errors
	for _, s := range []string{
		`{"entryLong":[{"left":"nope","op":">","right":1}]}`,
		`{"entryLong":[{"left":"close","op":"bogus","right":1}]}`,
		`{"entryLong":[{"left":"close","right":1}]}`,
		`{"entryLong":[{"left":"close","op":"bogus","right":"x"}],"indicators":{"x":{"id":"ema","params":{"length":5000}}}}`,
		`{"entryLong":null}`,
		`{"entryLong":"close > 1"}`,
		`{"entryLong":[null]}`,
		`{"entryLong":[7]}`,
		`{"entryLong":[{"left":{"a":1},"op":">","right":1}]}`,
		`{"entryLong":[{"left":["a","b"],"op":">","right":1}]}`,
		`{"entryLong":[{"left":true,"op":">","right":1}]}`,
		`{"entryLong":[{"left":"toString","op":">","right":1}]}`,
		`{"indicators":{"f":{"id":"nope"}},"entryLong":[{"left":"f","op":">","right":1}]}`,
		`{"indicators":{"f":{"id":"constructor"}},"entryLong":[{"left":"f","op":">","right":1}]}`,
		`{"indicators":{"f":{"id":"ema"}},"entryLong":[{"left":"f.nope","op":">","right":1}]}`,
		`{"indicators":{"f":{"id":"ema","output":"nope"}},"entryLong":[{"left":"f","op":">","right":1}]}`,
		`{"indicators":{"f":0},"entryLong":[{"left":"f","op":">","right":1}]}`,
		`{"indicators":{"f":"ema"},"entryLong":[{"left":"f","op":">","right":1}]}`,
		`{"indicators":{"st":{"id":"supertrend"}},"entryLong":[{"left":"st.direction","op":"<","right":0}],"exitLong":[{"left":"st.markers","op":">","right":0}]}`,
		`{"indicators":{"x":null,"f":{"id":"ema"}},"entryLong":[{"left":"f","op":">","right":1}]}`,
		`{"indicators":{"f":{"id":"ema","params":{"length":12}},"g":{"id":"sma","params":{"length":30}}},"entryLong":[{"left":"f","op":"crossesAbove","right":"g"}],"exitLong":[{"left":"f","op":"crossesBelow","right":"g"}]}`,
	} {
		add("btc", s, "", true)
	}

	dir := t.TempDir()
	in, _ := json.Marshal(map[string]any{"barSets": sets, "cases": cases})
	inFile, outFile := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.json")
	if err := os.WriteFile(inFile, in, 0o644); err != nil {
		t.Fatal(err)
	}
	script, _ := filepath.Abs(filepath.Join("testdata", "btdump.mjs"))
	if out, err := exec.Command(node, script, lib, inFile, outFile).CombinedOutput(); err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	var js struct {
		Examples string `json:"examples"`
		Results  []struct {
			Backtest      string `json:"backtest"`
			BacktestError string `json:"backtestError"`
			CSV           string `json:"csv"`
			Quant         string `json:"quant"`
			QuantError    string `json:"quantError"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &js); err != nil {
		t.Fatal(err)
	}
	if b, _ := backtest.Marshal(backtest.ExampleStrategies()); string(b) != js.Examples {
		t.Errorf("EXAMPLE_STRATEGIES differ:\n go %s\n js %s", b, js.Examples)
	}
	exact, close := 0, 0
	for k, c := range cases {
		want := js.Results[k]
		name := fmt.Sprintf("case %d (%s, sub %q): %s", k, c.Set, c.Sub, c.Strategy)
		strat, err := backtest.Decode([]byte(c.Strategy))
		if err != nil {
			t.Fatal(err)
		}
		opt := backtest.Options{SubBars: sets[c.Sub], PointValue: c.PointValue}
		r, err := backtest.Backtest(sets[c.Set], strat, opt)
		switch {
		case want.BacktestError != "":
			if err == nil || err.Error() != want.BacktestError {
				t.Errorf("%s\n go error %v\n js error %s", name, err, want.BacktestError)
			}
		case err != nil:
			t.Errorf("%s\n go error %v, js ran", name, err)
		default:
			got, _ := jsonx.Marshal(r)
			if string(got) != want.Backtest {
				t.Errorf("%s\n%s", name, firstDiff(string(got), want.Backtest))
			}
			if csv := backtest.TradesCSV(r.Trades); csv != want.CSV {
				t.Errorf("%s: CSV\n%s", name, firstDiff(csv, want.CSV))
			}
		}
		if !c.Quant {
			continue
		}
		q, err := quant.QuantChecks(sets[c.Set], strat, quant.Options{MCRuns: c.MCRuns, SubBars: sets[c.Sub]})
		switch {
		case want.QuantError != "":
			if err == nil || err.Error() != want.QuantError {
				t.Errorf("%s: quant\n go error %v\n js error %s", name, err, want.QuantError)
			}
		case err != nil:
			t.Errorf("%s: quant\n go error %v, js ran", name, err)
		default:
			got, _ := jsonx.Marshal(q)
			if string(got) == want.Quant {
				exact++
				continue
			}
			var a, b any
			json.Unmarshal(got, &a)
			json.Unmarshal([]byte(want.Quant), &b)
			if d := diffJSON("", a, b); d != "" {
				t.Errorf("%s: quant %s", name, d)
				continue
			}
			close++
			paths := map[string]bool{}
			inexact("", a, b, paths)
			for p := range paths {
				if !powDerived[p] {
					t.Errorf("%s: quant %s differs in the last bits; only values built on Math.pow may", name, p)
				}
			}
		}
	}
	t.Logf("%d cases; quant reports: %d byte-identical, %d within 1e-9 (in psr/dsr only)", len(cases), exact, close)
}

// powDerived are the quant report values built on skew and kurtosis (sd ** 3, sd ** 4), where Go's
// math.Pow and V8's can differ by an ulp.
var powDerived = map[string]bool{".psr": true, ".dsr": true}

// inexact collects the paths of numbers that differ at all.
func inexact(path string, a, b any, out map[string]bool) {
	switch x := a.(type) {
	case map[string]any:
		y, _ := b.(map[string]any)
		for k := range x {
			inexact(path+"."+k, x[k], y[k], out)
		}
	case []any:
		y, _ := b.([]any)
		for i := range x {
			if i < len(y) {
				inexact(path+"[]", x[i], y[i], out)
			}
		}
	case float64:
		if y, ok := b.(float64); !ok || x != y {
			out[path] = true
		}
	}
}

// diffJSON compares decoded JSON: strings, bools and structure exactly, numbers to 1e-9 relative.
func diffJSON(path string, a, b any) string {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return fmt.Sprintf("%s: go %v, js %v", path, a, b)
		}
		for k := range x {
			if d := diffJSON(path+"."+k, x[k], y[k]); d != "" {
				return d
			}
		}
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return fmt.Sprintf("%s: go %v, js %v", path, a, b)
		}
		for i := range x {
			if d := diffJSON(fmt.Sprintf("%s[%d]", path, i), x[i], y[i]); d != "" {
				return d
			}
		}
	case float64:
		y, ok := b.(float64)
		if !ok || math.Abs(x-y) > 1e-9*math.Max(1, math.Abs(y)) {
			return fmt.Sprintf("%s: go %v, js %v", path, a, b)
		}
	default:
		if !reflect.DeepEqual(a, b) {
			return fmt.Sprintf("%s: go %v, js %v", path, a, b)
		}
	}
	return ""
}

func firstDiff(a, b string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	lo := max(0, i-120)
	return fmt.Sprintf(" go ...%s\n js ...%s", clip(a[lo:], 300), clip(b[lo:], 300))
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return strings.TrimSpace(s)
}
