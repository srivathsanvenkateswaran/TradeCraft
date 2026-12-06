package ptq

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf16"

	"tradecraft/internal/jsonx"
	"tradecraft/internal/ta"
)

// ---------- strategy translation: tester JSON -> PTQ composer manifest ----------
//
// A strategy is the strategy tester's JSON, decoded with encoding/json (maps, slices,
// float64, string, bool, nil for null). Anything PTQ can't evaluate exactly is refused with a
// reason, never approximated.

var ops = map[string]string{
	">":            ">",
	"<":            "<",
	">=":           ">=",
	"<=":           "<=",
	"crossesAbove": "crosses_above",
	"crossesBelow": "crosses_below",
}

var price = []string{"close", "open", "high", "low", "volume"}

var timeframes = map[string]string{"1m": "1m", "5m": "5m", "15m": "15m", "1h": "1h", "4h": "4h", "1D": "1d"}

var hoursPerBar = map[string]float64{"1m": 1.0 / 60, "5m": 1.0 / 12, "15m": 0.25, "1h": 1, "4h": 4, "1D": 24}

var bounds = map[string][2]float64{
	"length": {2, 400},
	"fast":   {2, 200},
	"slow":   {3, 400},
	"signal": {2, 100},
	"mult":   {0.1, 10},
}

const supported = "SMA, EMA, RSI, ATR, ROC, standard deviation, Bollinger Bands, MACD, Donchian highs and lows, MA Cross and volume"

// Param is one indicator setting in a PTQ term.
type Param struct {
	Key   string
	Value any
}

// Params are a term's settings, in the order PTQ's builder lists them.
type Params []Param

// MarshalJSON writes the params as an object in their order.
func (ps Params) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, p := range ps {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(p.Key)
		v, err := jsonx.Marshal(jsValue(p.Value))
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// jsValue makes a decoded value encode as JSON.stringify would (NaN and ±Inf as null).
func jsValue(v any) any {
	if f, ok := v.(float64); ok {
		if f == 0 {
			return 0
		}
		return jsonx.F(f)
	}
	return v
}

// Term is one side of a comparison: a price field, a constant or an indicator.
type Term struct {
	Indicator string   `json:"indicator"`
	Value     *jsonx.F `json:"value,omitempty"` // constants
	Params    Params   `json:"params,omitempty"`
}

// TermResult is ToTerm's answer: a term, or the reason PTQ can't take the operand.
type TermResult struct {
	Term  *Term
	Error string
	Notes []string
}

func checkBounds(params Params) string {
	for _, p := range params {
		b, ok := bounds[p.Key]
		if !ok {
			continue
		}
		v := toNumber(p.Value)
		if !(v >= b[0] && v <= b[1]) {
			return p.Key + " " + toString(p.Value) + " is outside PTQ's range (" + numberString(b[0]) + " to " + numberString(b[1]) + ")"
		}
	}
	return ""
}

// get reads key from a decoded JSON object: undefined when it isn't there (or v isn't an
// object), an error when v is null, as reading a property of null throws in JavaScript.
func get(v any, key string) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, errors.New("Cannot read properties of null (reading '" + key + "')")
	case undefinedT:
		return nil, errors.New("Cannot read properties of undefined (reading '" + key + "')")
	case map[string]any:
		if val, ok := x[key]; ok {
			return val, nil
		}
	}
	return undefined, nil
}

// ToTerm turns one operand of a condition (a number, a price field or "key.output" of one
// of the strategy's indicators) into a PTQ term. indicators is the strategy's indicators
// object; undefined (as from a nil map) means none.
func ToTerm(operand any, indicators any) (TermResult, error) {
	if indicators == nil {
		indicators = map[string]any{}
	}
	return toTerm(operand, indicators)
}

func toTerm(operand any, indicators any) (TermResult, error) {
	constant := func(f float64) TermResult {
		v := jsonx.F(f)
		return TermResult{Term: &Term{Indicator: "constant", Value: &v}}
	}
	switch x := operand.(type) {
	case float64:
		return constant(x), nil
	case int:
		return constant(float64(x)), nil
	case string:
		if strings.TrimFunc(x, jsSpace) != "" && !math.IsNaN(toNumber(x)) {
			return constant(toNumber(x)), nil
		}
		for _, p := range price {
			if x == p {
				return TermResult{Term: &Term{Indicator: x}}, nil
			}
		}
		switch x {
		case "hl2", "hlc3", "ohlc4", "hlcc4":
			return TermResult{Error: "PTQ compares close, open, high, low or volume, not " + x}, nil
		}
	}
	parts := strings.Split(toString(operand), ".")
	key := parts[0]
	var outRaw any = undefined
	if len(parts) > 1 {
		outRaw = parts[1]
	}
	spec, err := get(indicators, key)
	if err != nil {
		return TermResult{}, err
	}
	unknown := TermResult{Error: `"` + toString(operand) + `" isn't a known indicator`}
	if !truthy(spec) {
		return unknown, nil
	}
	specMap, _ := spec.(map[string]any)
	id := any(undefined)
	if v, ok := specMap["id"]; ok {
		id = v
	}
	def, ok := ta.Get(toString(id))
	if !ok {
		return unknown, nil
	}
	p := map[string]any{}
	for k, v := range ta.Defaults(def.ID) {
		p[k] = v
	}
	if params, ok := specMap["params"].(map[string]any); ok {
		for k, v := range params {
			p[k] = v
		}
	}
	param := func(k string) any {
		if v, ok := p[k]; ok {
			return v
		}
		return undefined
	}
	out := outRaw
	if !truthy(out) {
		out = undefined
		if v, ok := specMap["output"]; ok {
			out = v
		}
	}
	if !truthy(out) && len(def.Outputs) > 0 {
		out = def.Outputs[0].Key
	}
	if src := param("source"); truthy(src) && src != "close" {
		return TermResult{Error: def.Name + " on " + toString(src) + ": PTQ computes indicators on the close"}, nil
	}
	t := func(indicator string, params Params, notes ...string) TermResult {
		if bad := checkBounds(params); bad != "" {
			return TermResult{Error: def.Name + ": " + bad}
		}
		return TermResult{Term: &Term{Indicator: indicator, Params: params}, Notes: notes}
	}
	length := Params{{"length", param("length")}}
	switch def.ID {
	case "sma", "ema", "rsi", "atr", "roc", "stdev":
		return t(def.ID, length), nil
	case "bb":
		switch out {
		case "upper":
			return t("bb_upper", Params{{"length", param("length")}, {"mult", param("mult")}}), nil
		case "lower":
			return t("bb_lower", Params{{"length", param("length")}, {"mult", param("mult")}}), nil
		}
		return t("sma", length), nil
	case "macd":
		switch out {
		case "signal":
			return t("macd_signal", Params{{"fast", param("fast")}, {"slow", param("slow")}, {"signal", param("signal")}}), nil
		case "hist":
			return t("macd_hist", Params{{"fast", param("fast")}, {"slow", param("slow")}, {"signal", param("signal")}}), nil
		}
		return t("macd", Params{{"fast", param("fast")}, {"slow", param("slow")}}), nil
	case "donchian":
		const note = "PTQ's channel uses the bars before the current one, so a breakout means beating the previous high or low."
		switch out {
		case "upper":
			return t("highest", length, note), nil
		case "lower":
			return t("lowest", length, note), nil
		}
		return TermResult{Error: "Donchian middle line isn't in PTQ's strategy builder yet"}, nil
	case "macross":
		kind := "ema"
		if param("type") == "SMA" {
			kind = "sma"
		}
		if out == "slow" {
			return t(kind, Params{{"length", param("slow")}}), nil
		}
		return t(kind, Params{{"length", param("fast")}}), nil
	case "volume":
		if out == "ma" {
			ma := param("maLength")
			if !truthy(ma) {
				ma = 20.0
			}
			return t("volume_sma", Params{{"length", ma}}), nil
		}
		return TermResult{Term: &Term{Indicator: "volume"}}, nil
	}
	return TermResult{Error: def.Name + " isn't in PTQ's strategy builder yet (it takes " + supported + ")"}, nil
}

// Group is the conditions of an entry or exit, all of which (AND) or any of which (OR) must hold.
type Group struct {
	Kind       string      `json:"kind"`
	Op         string      `json:"op"`
	Conditions []Condition `json:"conditions"`
}

// Condition is one comparison of two terms.
type Condition struct {
	Kind  string `json:"kind"`
	Left  *Term  `json:"left"`
	Op    string `json:"op"`
	Right *Term  `json:"right"`
}

func group(rules any, indicators any, problems, notes *[]string, label, op string) (*Group, error) {
	list, ok := rules.([]any)
	if !ok {
		return nil, errors.New("rules.forEach is not a function")
	}
	var conditions []Condition
	for i, r := range list {
		n := numberString(float64(i + 1))
		rawOp, err := get(r, "op")
		if err != nil {
			return nil, err
		}
		cmp, ok := ops[toString(rawOp)]
		if !ok {
			*problems = append(*problems, label+" condition "+n+`: "`+toString(rawOp)+`" isn't one PTQ uses (it takes above, below, crosses above, crosses below)`)
			continue
		}
		left, _ := get(r, "left")
		right, _ := get(r, "right")
		L, err := toTerm(left, indicators)
		if err != nil {
			return nil, err
		}
		R, err := toTerm(right, indicators)
		if err != nil {
			return nil, err
		}
		for _, x := range []TermResult{L, R} {
			if x.Error != "" {
				*problems = append(*problems, label+" condition "+n+": "+x.Error)
			}
			for _, note := range x.Notes {
				if !contains(*notes, note) {
					*notes = append(*notes, note)
				}
			}
		}
		if L.Error == "" && R.Error == "" {
			conditions = append(conditions, Condition{Kind: "comparison", Left: L.Term, Op: cmp, Right: R.Term})
		}
	}
	if len(conditions) == 0 {
		return nil, nil
	}
	return &Group{Kind: "group", Op: op, Conditions: conditions}, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Manifest is a PTQ composer strategy.
type Manifest struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Version         string     `json:"version"`
	Status          string     `json:"status"`
	AssetClass      *string    `json:"assetClass"`
	Instrument      *string    `json:"instrument"`
	Direction       string     `json:"direction"`
	EntryLogic      string     `json:"entryLogic"`
	CreationMode    string     `json:"creationMode"`
	Composed        Composed   `json:"composed"`
	SignalTimeframe string     `json:"signalTimeframe,omitempty"`
	Session         Session    `json:"session"`
	NewsGuard       bool       `json:"newsGuard"`
	MaxHoldingHours jsonx.F    `json:"maxHoldingHours"`
	Risk            Risk       `json:"risk"`
	Validation      Validation `json:"validation"`
	CreatedAt       int        `json:"createdAt"`
	UpdatedAt       int        `json:"updatedAt"`
}

// Composed is the entry group and, when there is one, the exit group.
type Composed struct {
	Entry *Group `json:"entry"`
	Exit  *Group `json:"exit,omitempty"`
}

// Session is when the strategy trades (always: 24/7).
type Session struct {
	Enabled bool   `json:"enabled"`
	Label   string `json:"label"`
}

// Risk is PTQ's own sizing and stop settings for the strategy.
type Risk struct {
	RiskPerTradePct float64 `json:"riskPerTradePct"`
	StopATR         float64 `json:"stopAtr"`
	MaxTradesPerDay int     `json:"maxTradesPerDay"`
	RequireBracket  bool    `json:"requireBracket"`
}

// Validation is which of PTQ's checks the strategy must pass.
type Validation struct {
	WalkForward          bool `json:"walkForward"`
	TransactionCosts     bool `json:"transactionCosts"`
	OverfittingCheck     bool `json:"overfittingCheck"`
	MinOutOfSampleMonths int  `json:"minOutOfSampleMonths"`
}

// Translation is the manifest, what stops PTQ from testing it as written (Problems) and
// what PTQ does differently from the tester (Notes).
type Translation struct {
	Manifest Manifest
	Problems []string
	Notes    []string
}

// Translate turns a strategy tester strategy into a PTQ composer manifest for timeframe tf,
// named name. A Go nil strategy, tf or name reads as JSON null.
func Translate(strategy, tf, name any) (Translation, error) {
	return translate(strategy, tf, name)
}

// lengthOf is v.length as the translation uses it: an error when v is null.
func lengthOf(v any) (int, error) {
	switch x := v.(type) {
	case nil:
		return 0, errors.New("Cannot read properties of null (reading 'length')")
	case []any:
		return len(x), nil
	case string:
		return len(utf16.Encode([]rune(x))), nil
	}
	return 0, nil
}

func translate(strategy, tf, name any) (Translation, error) {
	s := func(k string) any {
		if m, ok := strategy.(map[string]any); ok {
			if v, ok := m[k]; ok {
				return v
			}
		}
		switch k {
		case "entryLong", "exitLong", "entryShort", "exitShort":
			return []any{}
		case "indicators":
			return map[string]any{}
		}
		return undefined
	}
	problems, notes := []string{}, []string{}
	direction, entryRules, exitRules := "long", s("entryLong"), s("exitLong")
	longs, err := lengthOf(s("entryLong"))
	if err != nil {
		return Translation{}, err
	}
	shorts, err := lengthOf(s("entryShort"))
	if err != nil {
		return Translation{}, err
	}
	entries := longs
	if longs == 0 && shorts > 0 {
		direction, entryRules, exitRules = "short", s("entryShort"), s("exitShort")
		entries = shorts
	}
	if longs > 0 && shorts > 0 {
		notes = append(notes, "PTQ runs one direction per strategy, so this sends the long side.")
	}
	if entries == 0 {
		problems = append(problems, "Add at least one entry condition.")
	}
	tfKey := toString(tf)
	timeframe, ok := timeframes[tfKey]
	if !ok {
		problems = append(problems, "PTQ tests on 1m, 5m, 15m, 1h, 4h or 1D, not "+tfKey+".")
	}
	entry, err := group(entryRules, s("indicators"), &problems, &notes, "Entry", "AND")
	if err != nil {
		return Translation{}, err
	}
	exitOp := "AND"
	if s("exitMatch") == "any" {
		exitOp = "OR"
	}
	exit, err := group(exitRules, s("indicators"), &problems, &notes, "Exit", exitOp)
	if err != nil {
		return Translation{}, err
	}
	// PTQ caps a trade by hours, not bars; round up so it never exits earlier than the test did here.
	maxBars := s("maxBarsInTrade")
	maxHoldingHours := 0.0
	if h := hoursPerBar[tfKey]; toNumber(maxBars) > 0 && h != 0 {
		maxHoldingHours = math.Ceil(toNumber(maxBars) * h)
		if maxHoldingHours != 0 && maxHoldingHours != toNumber(maxBars)*h {
			notes = append(notes, "PTQ holds by whole hours, so the "+toString(maxBars)+"-bar time exit is sent as "+numberString(maxHoldingHours)+" hours.")
		}
	}
	if truthy(s("trailingStopPct")) {
		notes = append(notes, "PTQ sizes and stops each trade by its own risk settings; the trailing stop isn't sent.")
	}
	if truthy(s("stopLossPct")) {
		notes = append(notes, "PTQ stops each trade at 2 ATR under its own risk settings; the stop-loss % isn't sent.")
	}
	if truthy(s("spreadPct")) {
		notes = append(notes, "PTQ applies its own trading costs; the spread isn't sent.")
	}
	if truthy(s("takeProfitPct")) {
		notes = append(notes, "PTQ sets the take-profit from its own risk settings; the take-profit % isn't sent.")
	}
	label := "strategy"
	if truthy(name) {
		label = toString(name)
	}
	id := make([]byte, 5)
	rand.Read(id)
	m := Manifest{
		ID:              "strat_qt_" + hex.EncodeToString(id),
		Name:            sliceUTF16(NamePrefix+label, 80),
		Version:         "1.0.0",
		Status:          "research",
		Direction:       direction,
		EntryLogic:      "composed",
		CreationMode:    "composer",
		Composed:        Composed{Entry: entry, Exit: exit},
		SignalTimeframe: timeframe,
		Session:         Session{Enabled: false, Label: "24/7"},
		MaxHoldingHours: jsonx.F(maxHoldingHours),
		Risk:            Risk{RiskPerTradePct: 0.5, StopATR: 2, MaxTradesPerDay: 3, RequireBracket: true},
		Validation:      Validation{WalkForward: true, TransactionCosts: true, OverfittingCheck: true, MinOutOfSampleMonths: 12},
	}
	return Translation{Manifest: m, Problems: problems, Notes: notes}, nil
}

// sliceUTF16 is s.slice(0, n) on UTF-16 code units; a surrogate pair cut in half is dropped.
func sliceUTF16(s string, n int) string {
	units := 0
	for i, r := range s {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if units+w > n {
			return s[:i]
		}
		units += w
	}
	return s
}

// ---------- check ----------

// CheckLinks are PTQ's pages for the checked strategy.
type CheckLinks struct {
	Strategy     string `json:"strategy"`
	Autopilot    string `json:"autopilot"`
	Integrations string `json:"integrations"`
}

// CheckReply is POST /api/ptq/check: PTQ's backtest and validation of the strategy. Fields
// PTQ supplies are passed on as PTQ sent them.
type CheckReply struct {
	StrategyID      json.RawMessage `json:"strategyId,omitempty"`
	StrategyName    json.RawMessage `json:"strategyName,omitempty"`
	Instrument      string          `json:"instrument"`
	Timeframe       string          `json:"timeframe,omitempty"`
	Provenance      json.RawMessage `json:"provenance,omitempty"`
	Metrics         json.RawMessage `json:"metrics"`
	Validation      any             `json:"validation"`
	ValidationError *string         `json:"validationError"`
	Notes           []string        `json:"notes"`
	Links           CheckLinks      `json:"links"`
}

type checkValidation struct {
	Verdict        json.RawMessage `json:"verdict,omitempty"`
	Gates          []checkGate     `json:"gates"`
	PboPct         json.RawMessage `json:"pboPct,omitempty"`
	DeflatedSharpe json.RawMessage `json:"deflatedSharpe,omitempty"`
}

type checkGate struct {
	Key   json.RawMessage `json:"key,omitempty"`
	Label json.RawMessage `json:"label,omitempty"`
	Value json.RawMessage `json:"value,omitempty"`
	Pass  json.RawMessage `json:"pass,omitempty"`
}

// field reads obj[key] from a raw JSON value: nil when absent (or obj isn't an object), an
// error when obj is null.
func field(obj json.RawMessage, key string) (json.RawMessage, error) {
	if string(bytes.TrimSpace(obj)) == "null" {
		return nil, errors.New("Cannot read properties of null (reading '" + key + "')")
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(obj, &m) != nil {
		return nil, nil
	}
	return m[key], nil
}

func rawTruthy(raw json.RawMessage) bool {
	if raw == nil {
		return false
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	return truthy(v)
}

func rawString(raw json.RawMessage) string {
	if raw == nil {
		return "undefined"
	}
	var v any
	json.Unmarshal(raw, &v)
	return toString(v)
}

// Check sends a strategy to PTQ for its own backtest and luck checks. args is the request
// body: strategy, symbol, tf and name. It creates the strategy in PTQ (status research),
// backtests and validates it there. It never arms the strategy or places an order.
func Check(ctx context.Context, args map[string]any) (CheckReply, error) {
	arg := func(k string) any {
		if v, ok := args[k]; ok {
			return v
		}
		return undefined
	}
	tr, err := translate(arg("strategy"), arg("tf"), arg("name"))
	if err != nil {
		return CheckReply{}, err
	}
	if len(tr.Problems) > 0 {
		e := fail("PTQ can't test this strategy as written.", 422, "translate")
		e.Problems, e.Notes = tr.Problems, tr.Notes
		return CheckReply{}, e
	}
	inst, err := ResolveInstrument(ctx, toString(arg("symbol")))
	if err != nil {
		return CheckReply{}, err
	}
	m := tr.Manifest
	m.Instrument, m.AssetClass = &inst.ID, &inst.AssetClass
	saved, err := Call(ctx, "POST", "/strategies", m, DefaultTimeout)
	if err != nil {
		return CheckReply{}, err
	}
	savedID, err := field(saved, "id")
	if err != nil {
		return CheckReply{}, err
	}
	run, err := Call(ctx, "POST", "/backtest/run", struct {
		StrategyID json.RawMessage `json:"strategyId,omitempty"`
	}{savedID}, 240*time.Second)
	if err != nil {
		return CheckReply{}, err
	}
	runID, err := field(run, "id")
	if err != nil {
		return CheckReply{}, err
	}
	var validation json.RawMessage
	var validationError *string
	if v, err := Call(ctx, "POST", "/backtest/"+rawString(runID)+"/validate", nil, 240*time.Second); err != nil {
		msg := err.Error()
		validationError = &msg
	} else {
		validation = v
	}

	reply := CheckReply{
		StrategyID: savedID,
		Instrument: inst.ID,
		Timeframe:  m.SignalTimeframe,
		Metrics:    json.RawMessage("{}"),
		Validation: json.RawMessage("null"),
		Notes:      tr.Notes,
		Links: CheckLinks{
			Strategy:     URL + "/strategy?strategyId=" + EncodeURIComponent(rawString(savedID)),
			Autopilot:    URL + "/autopilot",
			Integrations: URL + "/integrations",
		},
		ValidationError: validationError,
	}
	reply.StrategyName, _ = field(saved, "name")
	reply.Provenance, _ = field(run, "provenance")
	if metrics, _ := field(run, "metrics"); rawTruthy(metrics) {
		reply.Metrics = metrics
	}
	if validation != nil {
		if !rawTruthy(validation) {
			reply.Validation = validation // validation && {...} is the falsy value itself
		} else {
			cv := checkValidation{Gates: []checkGate{}}
			cv.Verdict, _ = field(validation, "verdict")
			cv.PboPct, _ = field(validation, "pboPct")
			cv.DeflatedSharpe, _ = field(validation, "deflatedSharpe")
			if gates, _ := field(validation, "gates"); rawTruthy(gates) {
				var list []json.RawMessage
				if json.Unmarshal(gates, &list) != nil {
					return CheckReply{}, errors.New("(validation.gates || []).map is not a function")
				}
				for _, g := range list {
					var cg checkGate
					if cg.Key, err = field(g, "key"); err != nil {
						return CheckReply{}, err
					}
					cg.Label, _ = field(g, "label")
					cg.Value, _ = field(g, "value")
					cg.Pass, _ = field(g, "pass")
					cv.Gates = append(cv.Gates, cg)
				}
			}
			reply.Validation = cv
		}
	}
	return reply, nil
}

// NamePrefix starts the name of every strategy TradeCraft sends to PTQ.
var NamePrefix = "TradeCraft: "
