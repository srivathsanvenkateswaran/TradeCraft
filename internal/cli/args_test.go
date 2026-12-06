package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	spec := flagSpec{"tf": true, "limit": true, "csv": false, "json": false, "param": true}
	cases := []struct {
		name  string
		argv  []string
		pos   []string
		flags map[string][]string
		err   string
	}{
		{"flags after positionals", []string{"BTCUSDT", "--tf", "1h", "--limit=50"}, []string{"BTCUSDT"},
			map[string][]string{"tf": {"1h"}, "limit": {"50"}}, ""},
		{"flags before positionals", []string{"--tf=4h", "-csv", "ETHUSDT"}, []string{"ETHUSDT"},
			map[string][]string{"tf": {"4h"}, "csv": {"true"}}, ""},
		{"repeated flag keeps every value", []string{"rsi", "--param", "length=2", "--param", "source=hl2"}, []string{"rsi"},
			map[string][]string{"param": {"length=2", "source=hl2"}}, ""},
		{"switch with explicit value", []string{"--json=false", "x"}, []string{"x"}, map[string][]string{"json": {"false"}}, ""},
		{"negative number is positional", []string{"-5", "--tf", "1D"}, []string{"-5"}, map[string][]string{"tf": {"1D"}}, ""},
		{"lone dash is positional", []string{"-"}, []string{"-"}, map[string][]string{}, ""},
		{"double dash ends flags", []string{"--tf", "1D", "--", "--csv"}, []string{"--csv"}, map[string][]string{"tf": {"1D"}}, ""},
		{"unknown flag", []string{"--nope"}, nil, nil, "unknown flag --nope"},
		{"missing value", []string{"x", "--tf"}, nil, nil, "--tf needs a value"},
		{"switch with a bad value", []string{"--csv=yes"}, nil, nil, "--csv is a switch"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, err := parseArgs(c.argv, spec)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("err = %v, want %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(a.pos, c.pos) {
				t.Errorf("pos = %q, want %q", a.pos, c.pos)
			}
			if !reflect.DeepEqual(a.flags, c.flags) {
				t.Errorf("flags = %v, want %v", a.flags, c.flags)
			}
		})
	}
}

func TestArgsAccessors(t *testing.T) {
	a, _ := parseArgs([]string{"--limit", "7", "--limit", "9", "--csv"}, flagSpec{"limit": true, "csv": false, "bars": true})
	if n, err := a.num("limit", 1); err != nil || n != 9 {
		t.Errorf("num(limit) = %d, %v; want the last value, 9", n, err)
	}
	if n, _ := a.num("bars", 500); n != 500 {
		t.Errorf("num(bars) = %d, want the default 500", n)
	}
	if !a.on("csv") || a.on("json") {
		t.Error("on() wrong")
	}
	b, _ := parseArgs([]string{"--limit", "ten"}, flagSpec{"limit": true})
	if _, err := b.num("limit", 1); err == nil {
		t.Error("want an error for --limit ten")
	}
}

func TestParseRule(t *testing.T) {
	cases := map[string]map[string]any{
		"rsi < 30":                {"left": "rsi", "op": "<", "right": 30.0},
		"close>100000":            {"left": "close", "op": ">", "right": 100000.0},
		"close >= sma":            {"left": "close", "op": ">=", "right": "sma"},
		"a<=b":                    {"left": "a", "op": "<=", "right": "b"},
		"fast crossesAbove slow":  {"left": "fast", "op": "crossesAbove", "right": "slow"},
		"macd.macd crosses 0":     {"left": "macd.macd", "op": "crosses", "right": 0.0},
		" close crossesBelow 5.5": {"left": "close", "op": "crossesBelow", "right": 5.5},
	}
	for in, want := range cases {
		got, err := parseRule(in)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q = %v, want %v", in, got, want)
		}
	}
	for _, bad := range []string{"", "rsi", "rsi below 30", "rsi < ", "a b < c", "close == 5"} {
		if _, err := parseRule(bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func TestParseIndicatorAndParams(t *testing.T) {
	for _, in := range []string{"fast=ema,length=9", "fast=ema:length=9"} {
		k, v, err := parseIndicator(in)
		if err != nil || k != "fast" || !reflect.DeepEqual(v, map[string]any{"id": "ema", "params": map[string]any{"length": 9.0}}) {
			t.Errorf("%q = %q %v %v", in, k, v, err)
		}
	}
	if k, v, err := parseIndicator("vol=volume"); err != nil || k != "vol" || !reflect.DeepEqual(v["params"], map[string]any{}) {
		t.Errorf("no params: %q %v %v", k, v, err)
	}
	for _, bad := range []string{"ema", "=ema", "fast=", "fast=ema,length"} {
		if _, _, err := parseIndicator(bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
	p, err := parseParams([]string{"length=21,source=hl2", "show=false", "x=null"})
	want := map[string]any{"length": 21.0, "source": "hl2", "show": false, "x": nil}
	if err != nil || !reflect.DeepEqual(p, want) {
		t.Errorf("parseParams = %v, %v", p, err)
	}
	if got := splitSymbols([]string{"btc,eth", " aapl ", ","}); !reflect.DeepEqual(got, []string{"btc", "eth", "aapl"}) {
		t.Errorf("splitSymbols = %q", got)
	}
}

func TestObjJSONKeepsOrder(t *testing.T) {
	strategy := json.RawMessage(`{"z":1,"a":{"y":2,"b":3}}`)
	got := string(objJSON("symbol", "BTC", "skip", nil, "empty", json.RawMessage(nil), "strategy", strategy, "q", true))
	want := `{"symbol":"BTC","strategy":{"z":1,"a":{"y":2,"b":3}},"q":true}`
	if got != want {
		t.Errorf("objJSON = %s, want %s", got, want)
	}
}

func TestNormalizeStrategy(t *testing.T) {
	plain := `{"indicators":{},"entryLong":[]}`
	for in, want := range map[string]string{
		plain: plain,
		`{"symbol":"BTC","strategy":` + plain + `}`: plain,
		`"{\"entryLong\":[]}"`:                      `{"entryLong":[]}`,
	} {
		got, err := normalizeStrategy([]byte(in))
		if err != nil || string(got) != want {
			t.Errorf("%s = %s, %v; want %s", in, got, err, want)
		}
	}
	for _, bad := range []string{``, `[]`, `"text"`, `{"a":`} {
		if _, err := normalizeStrategy([]byte(bad)); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func TestMainFindsCommandAmongGlobalFlags(t *testing.T) {
	// Global flags may come first, and --connect's value isn't the command.
	out, _, code := run(t, "", "--json", "resolve", "btc")
	if code != 0 || !strings.Contains(out, `"id": "BINANCE:BTCUSDT"`) {
		t.Fatalf("code %d, out %s", code, out)
	}
	out, _, code = run(t, "", "--headless", "resolve", "eth", "--json")
	if code != 0 || !strings.Contains(out, `"BINANCE:ETHUSDT"`) {
		t.Fatalf("code %d, out %s", code, out)
	}
	_, errOut, code := run(t, "", "--connect", "http://127.0.0.1:1", "health")
	if code != 1 || !strings.Contains(errOut, "can't reach TradeCraft at http://127.0.0.1:1") {
		t.Fatalf("connect: code %d, stderr %s", code, errOut)
	}
}

func TestMainUsageErrors(t *testing.T) {
	cases := []struct {
		argv []string
		code int
		msg  string
	}{
		{[]string{"nope"}, 2, `unknown command "nope"`},
		{[]string{"candles"}, 2, "missing symbol"},
		{[]string{"candles", "btc", "--bogus"}, 2, "unknown flag --bogus"},
		{[]string{"backtest", "btc"}, 2, "missing --strategy"},
		{[]string{"screener", "moon"}, 2, `unknown universe "moon"`},
		{[]string{"scan", "btc"}, 2, "give the rules"},
		{[]string{"alerts", "frobnicate"}, 2, `unknown alerts command "frobnicate"`},
		{[]string{"compute", "nosuch", "btc"}, 1, `unknown indicator "nosuch"`},
	}
	for _, c := range cases {
		_, errOut, code := run(t, "", c.argv...)
		if code != c.code || !strings.Contains(errOut, c.msg) {
			t.Errorf("%q: code %d, stderr %q; want %d and %q", c.argv, code, errOut, c.code, c.msg)
		}
	}
	out, _, code := run(t, "", "help", "backtest")
	if code != 0 || !strings.Contains(out, "--quant-checks") {
		t.Errorf("help backtest: %d %s", code, out)
	}
	out, _, code = run(t, "", "candles", "--help")
	if code != 0 || !strings.Contains(out, "--csv") {
		t.Errorf("candles --help: %d %s", code, out)
	}
}
