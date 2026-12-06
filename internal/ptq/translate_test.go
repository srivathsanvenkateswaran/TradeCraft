package ptq_test

// Ported from quant-terminal/test/ptq.test.js: translation to PTQ's composer format, and the
// check route against the fake PTQ in ptq_test.go.

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"tradecraft/internal/jsonx"
	"tradecraft/internal/ptq"
)

// examples is EXAMPLE_STRATEGIES from quant-terminal/public/lib/backtest.js.
var examples = func() map[string]map[string]any {
	var m map[string]map[string]any
	if err := json.Unmarshal([]byte(examplesJSON), &m); err != nil {
		panic(err)
	}
	return m
}()

const examplesJSON = `{
"EMA cross (9/21)":{"indicators":{"fast":{"id":"ema","params":{"length":9}},"slow":{"id":"ema","params":{"length":21}}},"entryLong":[{"left":"fast","op":"crossesAbove","right":"slow"}],"exitLong":[{"left":"fast","op":"crossesBelow","right":"slow"}]},
"RSI mean reversion (30/55)":{"indicators":{"rsi":{"id":"rsi","params":{"length":14}}},"entryLong":[{"left":"rsi","op":"crossesAbove","right":30}],"exitLong":[{"left":"rsi","op":"crossesAbove","right":55}],"stopLossPct":8},
"Supertrend follow":{"indicators":{"st":{"id":"supertrend","params":{"atrLength":10,"factor":3},"output":"direction"}},"entryLong":[{"left":"st","op":"<","right":0}],"exitLong":[{"left":"st","op":">","right":0}]},
"MACD + 200 EMA trend filter":{"indicators":{"macd":{"id":"macd","params":{}},"trend":{"id":"ema","params":{"length":200}}},"entryLong":[{"left":"macd.macd","op":"crossesAbove","right":"macd.signal"},{"left":"close","op":">","right":"trend"}],"exitLong":[{"left":"macd.macd","op":"crossesBelow","right":"macd.signal"}]},
"Bollinger breakout":{"indicators":{"bb":{"id":"bb","params":{"length":20,"mult":2}}},"entryLong":[{"left":"close","op":"crossesAbove","right":"bb.upper"}],"exitLong":[{"left":"close","op":"crossesBelow","right":"bb.basis"}],"trailingStopPct":10}
}`

func example(name string) map[string]any {
	var m map[string]any
	b, _ := json.Marshal(examples[name])
	json.Unmarshal(b, &m) // a fresh copy
	return m
}

func translate(t *testing.T, s any, tf, name any) ptq.Translation {
	t.Helper()
	tr, err := ptq.Translate(s, tf, name)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := jsonx.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func anyMatch(list []string, re string) bool {
	for _, s := range list {
		if regexp.MustCompile(re).MatchString(s) {
			return true
		}
	}
	return false
}

func TestEMACrossBecomesComposerManifest(t *testing.T) {
	tr := translate(t, example("EMA cross (9/21)"), "1D", "EMA")
	m := tr.Manifest
	if len(tr.Problems) != 0 || m.EntryLogic != "composed" || m.SignalTimeframe != "1d" || m.Name != "Quant Terminal: EMA" {
		t.Fatalf("%+v", tr)
	}
	if got := toJSON(t, m.Composed.Entry.Conditions[0]); got != `{"kind":"comparison","left":{"indicator":"ema","params":{"length":9}},"op":"crosses_above","right":{"indicator":"ema","params":{"length":21}}}` {
		t.Fatal(got)
	}
	if m.Composed.Exit.Conditions[0].Op != "crosses_below" {
		t.Fatal(m.Composed.Exit)
	}
	if !regexp.MustCompile(`^strat_qt_[0-9a-f]{10}$`).MatchString(m.ID) {
		t.Fatal(m.ID)
	}
	got := toJSON(t, m)
	want := `{"id":"` + m.ID + `","name":"Quant Terminal: EMA","version":"1.0.0","status":"research","assetClass":null,"instrument":null,"direction":"long","entryLogic":"composed","creationMode":"composer",` +
		`"composed":{"entry":{"kind":"group","op":"AND","conditions":[{"kind":"comparison","left":{"indicator":"ema","params":{"length":9}},"op":"crosses_above","right":{"indicator":"ema","params":{"length":21}}}]},` +
		`"exit":{"kind":"group","op":"AND","conditions":[{"kind":"comparison","left":{"indicator":"ema","params":{"length":9}},"op":"crosses_below","right":{"indicator":"ema","params":{"length":21}}}]}},` +
		`"signalTimeframe":"1d","session":{"enabled":false,"label":"24/7"},"newsGuard":false,"maxHoldingHours":0,"risk":{"riskPerTradePct":0.5,"stopAtr":2,"maxTradesPerDay":3,"requireBracket":true},` +
		`"validation":{"walkForward":true,"transactionCosts":true,"overfittingCheck":true,"minOutOfSampleMonths":12},"createdAt":0,"updatedAt":0}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestTermsMapToPTQ(t *testing.T) {
	for _, c := range []struct {
		operand    any
		indicators map[string]any
		want       string
	}{
		{"macd.signal", map[string]any{"macd": map[string]any{"id": "macd"}}, `{"indicator":"macd_signal","params":{"fast":12,"slow":26,"signal":9}}`},
		{"bb.upper", map[string]any{"bb": map[string]any{"id": "bb", "params": map[string]any{"length": 20.0, "mult": 2.0}}}, `{"indicator":"bb_upper","params":{"length":20,"mult":2}}`},
		{30, nil, `{"indicator":"constant","value":30}`},
		{" 12.5 ", nil, `{"indicator":"constant","value":12.5}`},
		{"close", nil, `{"indicator":"close"}`},
		{"vol.ma", map[string]any{"vol": map[string]any{"id": "volume", "params": map[string]any{"maLength": 0.0}}}, `{"indicator":"volume_sma","params":{"length":20}}`},
		{"vol", map[string]any{"vol": map[string]any{"id": "volume"}}, `{"indicator":"volume"}`},
		{"x.slow", map[string]any{"x": map[string]any{"id": "macross", "params": map[string]any{"type": "SMA"}}}, `{"indicator":"sma","params":{"length":21}}`},
		{"dc.lower", map[string]any{"dc": map[string]any{"id": "donchian"}}, `{"indicator":"lowest","params":{"length":20}}`},
		{"m.hist", map[string]any{"m": map[string]any{"id": "macd", "params": map[string]any{"fast": "8"}}}, `{"indicator":"macd_hist","params":{"fast":"8","slow":26,"signal":9}}`},
	} {
		r, err := ptq.ToTerm(c.operand, c.indicators)
		if err != nil || r.Error != "" {
			t.Errorf("%v: %v %s", c.operand, err, r.Error)
			continue
		}
		if got := toJSON(t, r.Term); got != c.want {
			t.Errorf("%v: %s, want %s", c.operand, got, c.want)
		}
	}
	r, _ := ptq.ToTerm("dc.upper", map[string]any{"dc": map[string]any{"id": "donchian"}})
	if len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "previous high or low") {
		t.Fatal(r.Notes)
	}
}

func TestRefusesWhatPTQCannotEvaluate(t *testing.T) {
	st := translate(t, example("Supertrend follow"), "1D", nil)
	if !anyMatch(st.Problems, `Supertrend isn't in PTQ's strategy builder`) {
		t.Fatal(st.Problems)
	}
	if p := translate(t, example("EMA cross (9/21)"), "7m", nil).Problems; !anyMatch(p, `PTQ tests on`) {
		t.Fatal(p)
	}
	for _, c := range []struct {
		operand    any
		indicators map[string]any
		want       string
	}{
		{"hl2", nil, "PTQ compares close, open, high, low or volume, not hl2"},
		{"fast", map[string]any{"fast": map[string]any{"id": "ema", "params": map[string]any{"length": 900.0}}}, "Exponential Moving Average (EMA): length 900 is outside PTQ's range (2 to 400)"},
		{"b", map[string]any{"b": map[string]any{"id": "bb", "params": map[string]any{"mult": 0.05}}}, "Bollinger Bands: mult 0.05 is outside PTQ's range (0.1 to 10)"},
		{"r", map[string]any{"r": map[string]any{"id": "rsi", "params": map[string]any{"source": "hl2"}}}, "Relative Strength Index (RSI) on hl2: PTQ computes indicators on the close"},
		{"dc.basis", map[string]any{"dc": map[string]any{"id": "donchian"}}, "Donchian middle line isn't in PTQ's strategy builder yet"},
		{"nope", nil, `"nope" isn't a known indicator`},
		{"x", map[string]any{"x": map[string]any{"id": "nope"}}, `"x" isn't a known indicator`},
	} {
		r, err := ptq.ToTerm(c.operand, c.indicators)
		if err != nil || r.Error != c.want {
			t.Errorf("%v: %v %q", c.operand, err, r.Error)
		}
	}
	crosses := translate(t, map[string]any{"indicators": map[string]any{}, "entryLong": []any{map[string]any{"left": "close", "op": "crosses", "right": 10.0}}}, "1D", nil)
	if len(crosses.Problems) != 1 || crosses.Problems[0] != `Entry condition 1: "crosses" isn't one PTQ uses (it takes above, below, crosses above, crosses below)` {
		t.Fatal(crosses.Problems)
	}
	empty := translate(t, map[string]any{}, nil, nil)
	if strings.Join(empty.Problems, "|") != "Add at least one entry condition.|PTQ tests on 1m, 5m, 15m, 1h, 4h or 1D, not null." {
		t.Fatal(empty.Problems)
	}
}

func TestStopLossIsNotSent(t *testing.T) {
	tr := translate(t, example("RSI mean reversion (30/55)"), "1D", nil)
	if strings.Contains(toJSON(t, tr.Manifest), "stopPct") || !anyMatch(tr.Notes, `stop-loss %`) {
		t.Fatalf("%+v", tr)
	}
	if tr.Manifest.Name != "Quant Terminal: strategy" {
		t.Fatal(tr.Manifest.Name)
	}
}

func TestOrExitsAndHourlyTimeExits(t *testing.T) {
	s := example("EMA cross (9/21)")
	s["exitLong"] = []any{
		map[string]any{"left": "fast", "op": "crossesBelow", "right": "slow"},
		map[string]any{"left": "close", "op": "<", "right": "slow"},
	}
	s["exitMatch"] = "any"
	s["maxBarsInTrade"] = 10.0
	h := translate(t, s, "1h", nil)
	if h.Manifest.Composed.Exit.Op != "OR" || h.Manifest.MaxHoldingHours != 10 || len(h.Notes) != 0 {
		t.Fatalf("%+v", h)
	}
	q := translate(t, s, "15m", nil)
	if q.Manifest.MaxHoldingHours != 3 || !anyMatch(q.Notes, `3 hours`) {
		t.Fatalf("%+v", q)
	}
	if q.Notes[0] != "PTQ holds by whole hours, so the 10-bar time exit is sent as 3 hours." {
		t.Fatal(q.Notes)
	}
	plain := translate(t, example("EMA cross (9/21)"), "1h", nil)
	if plain.Manifest.Composed.Exit.Op != "AND" || plain.Manifest.MaxHoldingHours != 0 {
		t.Fatalf("%+v", plain)
	}
	// Short-only strategies go short; with both sides, the long side is sent.
	short := example("EMA cross (9/21)")
	short["entryShort"], short["exitShort"], short["entryLong"], short["exitLong"] = short["entryLong"], short["exitLong"], []any{}, []any{}
	if tr := translate(t, short, "4h", nil); tr.Manifest.Direction != "short" || tr.Manifest.SignalTimeframe != "4h" {
		t.Fatalf("%+v", tr)
	}
	both := example("EMA cross (9/21)")
	both["entryShort"] = both["entryLong"]
	if tr := translate(t, both, "1h", nil); tr.Manifest.Direction != "long" || !anyMatch(tr.Notes, `one direction`) {
		t.Fatalf("%+v", tr)
	}
}

func checkBody(t *testing.T, v map[string]any) string {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCheckCreatesBacktestsAndValidates(t *testing.T) {
	r := do(t, "POST", "/api/ptq/check", checkBody(t, map[string]any{"strategy": example("EMA cross (9/21)"), "symbol": "BINANCE:BTCUSDT", "tf": "1D", "name": "EMA"}), true)
	if r.status != 200 {
		t.Fatalf("%+v", r)
	}
	var created *seenReq
	reqs := fake.requests()
	for i := range reqs {
		if reqs[i].url == "/api/strategies" && reqs[i].method == "POST" {
			created = &reqs[i]
		}
	}
	if created == nil {
		t.Fatal("no strategy created")
	}
	body := created.body.(map[string]any)
	id := body["id"].(string)
	if body["instrument"] != "BITGET:SPOT:BTCUSDT" || body["assetClass"] != "crypto" || body["status"] != "research" {
		t.Fatalf("%v", body)
	}
	want := `{"strategyId":"` + id + `","strategyName":"Quant Terminal: EMA","instrument":"BITGET:SPOT:BTCUSDT","timeframe":"1d","provenance":"real-engine",` +
		`"metrics":{"maxDrawdownPct":5,"netReturnPct":4.2,"sharpe":0.6,"trades":30},` +
		`"validation":{"verdict":"block","gates":[{"key":"pbo","label":"Overfitting (PBO)","value":"71%","pass":false}],"pboPct":71,"deflatedSharpe":0.5},` +
		`"validationError":null,"notes":[],"links":{"strategy":"` + ptq.URL + `/strategy?strategyId=` + url.QueryEscape(id) + `","autopilot":"` + ptq.URL + `/autopilot","integrations":"` + ptq.URL + `/integrations"}}`
	if r.body != want {
		t.Fatalf("got  %s\nwant %s", r.body, want)
	}
	// The run went to the strategy PTQ saved, and nothing was armed.
	for _, q := range fake.requests() {
		if q.url == "/api/backtest/run" && q.body.(map[string]any)["strategyId"] != id {
			t.Fatalf("run %v", q.body)
		}
		if (strings.HasSuffix(q.url, "arm") || strings.Contains(q.url, "submit")) && !strings.Contains(q.url, "disarm") {
			t.Fatalf("PTQ was asked %s %s", q.method, q.url)
		}
	}
	// A validation that fails is reported beside the backtest, not instead of it.
	fake.set("/api/backtest/bt_1/validate", 500, map[string]any{"error": "validator down"})
	defer fake.set("/api/backtest/bt_1/validate", 0, nil)
	r = do(t, "POST", "/api/ptq/check", checkBody(t, map[string]any{"strategy": example("Bollinger breakout"), "symbol": "US:AAPL", "tf": "1h"}), true)
	v := r.json(t)
	if r.status != 200 || v["validation"] != nil || v["validationError"] != "validator down" || v["instrument"] != "YAHOO:STOCKS:AAPL" {
		t.Fatalf("%+v", r)
	}
	if notes := v["notes"].([]any); len(notes) != 1 || !strings.Contains(notes[0].(string), "trailing stop") {
		t.Fatal(notes)
	}
}

func TestCheckRefusals(t *testing.T) {
	// An untranslatable strategy answers 422 with the reasons.
	r := do(t, "POST", "/api/ptq/check", checkBody(t, map[string]any{"strategy": example("Supertrend follow"), "symbol": "BINANCE:BTCUSDT", "tf": "1D"}), true)
	if r.status != 422 {
		t.Fatalf("%+v", r)
	}
	want := `{"error":"PTQ can't test this strategy as written.","code":"translate","problems":["Entry condition 1: Supertrend isn't in PTQ's strategy builder yet (it takes SMA, EMA, RSI, ATR, ROC, standard deviation, Bollinger Bands, MACD, Donchian highs and lows, MA Cross and volume)","Exit condition 1: Supertrend isn't in PTQ's strategy builder yet (it takes SMA, EMA, RSI, ATR, ROC, standard deviation, Bollinger Bands, MACD, Donchian highs and lows, MA Cross and volume)"],"notes":[]}`
	if r.body != want {
		t.Fatalf("got  %s\nwant %s", r.body, want)
	}
	for _, c := range []struct {
		body   string
		status int
		want   string
	}{
		{`{}`, 422, `{"error":"PTQ can't test this strategy as written.","code":"translate","problems":["Add at least one entry condition.","PTQ tests on 1m, 5m, 15m, 1h, 4h or 1D, not undefined."],"notes":[]}`},
		{``, 422, `{"error":"PTQ can't test this strategy as written.","code":"translate","problems":["Add at least one entry condition.","PTQ tests on 1m, 5m, 15m, 1h, 4h or 1D, not undefined."],"notes":[]}`},
		{`{"strategy":` + checkBody(t, example("EMA cross (9/21)")) + `,"tf":"1D"}`, 422, `{"error":"PTQ can't test undefined from here. Use a crypto pair, a US stock or a forex pair.","code":"instrument","problems":[],"notes":[]}`},
		{`{"strategy":{"entryLong":null},"tf":"1D"}`, 502, `{"error":"Cannot read properties of null (reading 'length')","problems":[],"notes":[]}`},
		{`{"strategy":{"entryLong":[null],"tf":"1D"}}`, 502, `{"error":"Cannot read properties of null (reading 'op')","problems":[],"notes":[]}`},
		{`{"strategy":{"entryLong":[{"op":">","left":"a","right":1}],"indicators":null}}`, 502, `{"error":"Cannot read properties of null (reading 'a')","problems":[],"notes":[]}`},
		{`not json`, 400, `{"error":"The request body isn't valid JSON","problems":[],"notes":[]}`},
		{`[1]`, 400, `{"error":"The request body must be a JSON object","problems":[],"notes":[]}`},
	} {
		if r := do(t, "POST", "/api/ptq/check", c.body, true); r.status != c.status || r.body != c.want {
			t.Errorf("%s: %d %s", c.body, r.status, r.body)
		}
	}
	if r := do(t, "POST", "/api/ptq/check", "{}", false); r.status != 403 {
		t.Fatalf("without x-qt: %d", r.status)
	}
	if r := do(t, "GET", "/api/ptq/check", "", false); r.status != 404 {
		t.Fatalf("GET check: %d", r.status)
	}
}

// With PTQ not running, the check says so with its code.
func TestCheckNotRunning(t *testing.T) {
	saved := ptq.URL
	ptq.URL = "http://127.0.0.1:9"
	defer func() { ptq.URL = saved }()
	r := do(t, "POST", "/api/ptq/check", checkBody(t, map[string]any{"strategy": example("EMA cross (9/21)"), "symbol": "BINANCE:BTCUSDT", "tf": "1D"}), true)
	if r.status != 503 || r.body != "{\"error\":\"PTQ isn't running on this computer. Start it with `ptq serve`, then try again.\",\"code\":\"not_running\",\"problems\":[],\"notes\":[]}" {
		t.Fatalf("%+v", r)
	}
}
