package ta

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"tradecraft/internal/series"
)

// Def is one indicator: its settings (Inputs), the lines it draws (Outputs) and Calc. The JSON tags
// are the JS field names.
type Def struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group,omitempty"`
	// Overlay draws on the price pane; false gives the indicator its own pane.
	Overlay bool `json:"overlay"`
	// NoAutoscale keeps the price scale from stretching to fit the lines (pivot levels).
	NoAutoscale bool `json:"noAutoscale,omitempty"`
	// VolumeFormat formats the pane's numbers as volumes (1.2M).
	VolumeFormat bool     `json:"volumeFormat,omitempty"`
	Inputs       []Input  `json:"inputs"`
	Outputs      []Output `json:"outputs"`
	// Levels are dashed horizontal lines in the indicator's pane.
	Levels []float64 `json:"levels,omitempty"`
	Calc   CalcFunc  `json:"-"`
}

// Input is one setting. Default is a float64 for int, float and time inputs and a string for select
// and source inputs.
type Input struct {
	Key     string   `json:"key"`
	Label   string   `json:"label,omitempty"`
	Type    string   `json:"type"` // int, float, select, source or time
	Default any      `json:"default"`
	Options []string `json:"options,omitempty"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
}

// Output is one series the chart draws.
type Output struct {
	Key       string `json:"key"`
	Label     string `json:"label,omitempty"`
	Kind      string `json:"kind,omitempty"` // line or histogram
	Color     string `json:"color,omitempty"`
	LineWidth int    `json:"lineWidth,omitempty"`
	Dash      string `json:"dash,omitempty"` // dashed or dotted; "" is solid
	Dots      bool   `json:"dots,omitempty"` // drawn as dots (Parabolic SAR)
}

// CalcFunc computes an indicator. p holds every input, defaults already merged in, and the interval of the bars
// (Params.Step).
type CalcFunc func(bars []series.Candle, p Params) (*Result, error)

// Result mirrors the object a JS calc returns: { outputKey: number[], markers?, colors?, barColors?,
// breaks?, extendBars?, volumeProfile?, sessionProfile?, rangeProfile? }.
type Result struct {
	// Series holds every numeric array, keyed as in JS: the outputs plus extras such as supertrend's
	// "direction" and markov's "state".
	Series map[string][]float64
	// Markers are arrows, circles and labels on bars (crosses, pivots, candle patterns).
	Markers []Marker
	// Colors is one histogram colour per bar.
	Colors []string
	// BarColors is one candle colour per bar; "" keeps the candle's normal colour (null in JS).
	BarColors []string
	// Breaks[i] starts a new segment at bar i, so session lines (VWAP, pivots) aren't joined.
	Breaks []bool
	// ExtendBars is how many bars the longest series runs past the last bar (Ichimoku, Alligator).
	// nil when the indicator doesn't set it (JS only sets it for those two).
	ExtendBars *int
	// The volume profiles are drawn by the chart; calc only passes their settings through.
	VolumeProfile  *VolumeProfileSettings
	SessionProfile *SessionProfileSettings
	RangeProfile   *RangeProfileSettings
	// Extra holds any other key a custom indicator returns, as plain JSON-like values.
	Extra map[string]any
}

// Marker is one marker on a bar. Text is empty for markers JS gives no text (fractals).
type Marker struct {
	Time     int64  `json:"time"`
	Position string `json:"position"` // aboveBar, belowBar or inBar
	Shape    string `json:"shape"`    // arrowUp, arrowDown, circle or square
	Color    string `json:"color,omitempty"`
	Text     string `json:"text,omitempty"`
}

// VolumeProfileSettings is vpvr's result.
type VolumeProfileSettings struct {
	Rows      float64 `json:"rows"`
	Width     float64 `json:"width"`
	ValueArea float64 `json:"valueArea"`
}

// SessionProfileSettings is svp's result.
type SessionProfileSettings struct {
	Period    string  `json:"period"`
	Rows      float64 `json:"rows"`
	Width     float64 `json:"width"`
	ValueArea float64 `json:"valueArea"`
}

// RangeProfileSettings is frvp's result. From and To are bar times in seconds (0 = not set).
type RangeProfileSettings struct {
	From      float64 `json:"from"`
	To        float64 `json:"to"`
	Rows      float64 `json:"rows"`
	Width     float64 `json:"width"`
	ValueArea float64 `json:"valueArea"`
}

// NewResult returns an empty result ready for series.
func NewResult() *Result { return &Result{Series: map[string][]float64{}} }

// Set stores a series under key and returns r.
func (r *Result) Set(key string, s []float64) *Result {
	if r.Series == nil {
		r.Series = map[string][]float64{}
	}
	r.Series[key] = s
	return r
}

// Get returns the series under key, or nil.
func (r *Result) Get(key string) []float64 { return r.Series[key] }

// MarshalJSON writes the JS shape: NaN and ±Inf as null, "" bar colours as null. Series keys are sorted.
func (r *Result) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	first := true
	field := func(k string) {
		if !first {
			b.WriteByte(',')
		}
		first = false
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
	}
	put := func(k string, v any) error {
		field(k)
		enc, err := json.Marshal(v)
		if err != nil {
			return err
		}
		b.Write(enc)
		return nil
	}
	keys := make([]string, 0, len(r.Series))
	for k := range r.Series {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		field(k)
		b.WriteByte('[')
		for i, v := range r.Series[k] {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(jsonNum(v))
		}
		b.WriteByte(']')
	}
	if r.Markers != nil {
		if err := put("markers", r.Markers); err != nil {
			return nil, err
		}
	}
	if r.Colors != nil {
		if err := put("colors", r.Colors); err != nil {
			return nil, err
		}
	}
	if r.BarColors != nil {
		bc := make([]*string, len(r.BarColors))
		for i := range r.BarColors {
			if r.BarColors[i] != "" {
				bc[i] = &r.BarColors[i]
			}
		}
		if err := put("barColors", bc); err != nil {
			return nil, err
		}
	}
	if r.Breaks != nil {
		if err := put("breaks", r.Breaks); err != nil {
			return nil, err
		}
	}
	if r.ExtendBars != nil {
		if err := put("extendBars", *r.ExtendBars); err != nil {
			return nil, err
		}
	}
	if r.VolumeProfile != nil {
		if err := put("volumeProfile", r.VolumeProfile); err != nil {
			return nil, err
		}
	}
	if r.SessionProfile != nil {
		if err := put("sessionProfile", r.SessionProfile); err != nil {
			return nil, err
		}
	}
	if r.RangeProfile != nil {
		if err := put("rangeProfile", r.RangeProfile); err != nil {
			return nil, err
		}
	}
	ek := make([]string, 0, len(r.Extra))
	for k := range r.Extra {
		ek = append(ek, k)
	}
	sort.Strings(ek)
	for _, k := range ek {
		if err := put(k, r.Extra[k]); err != nil {
			return nil, err
		}
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// ---------- params ----------

// Params are an indicator's input values by key.
type Params map[string]any

// Float returns p[key] as a number: NaN when it is missing or not a number.
func (p Params) Float(key string) float64 {
	v, ok := toNumber(p[key])
	if !ok {
		return math.NaN()
	}
	return v
}

// Int returns p[key] truncated toward zero, or 0 when it is missing, not a number or out of range.
func (p Params) Int(key string) int {
	v := p.Float(key)
	if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1<<52 {
		return 0
	}
	return int(v)
}

// String returns p[key] when it is a string, else "".
func (p Params) String(key string) string {
	s, _ := p[key].(string)
	return s
}

// stepKey is where ComputeOn keeps the bars' interval in a calc's Params. No input can have the name, and a
// custom indicator's p doesn't show it.
const stepKey = "\x00step"

// Step is the interval of the bars a calc was given, in seconds, as whoever asked for the indicator said. It is 0
// when nobody did.
func (p Params) Step() int64 {
	s, _ := p[stepKey].(int64)
	return s
}

// Inputs is p without what isn't an input: the interval.
func (p Params) Inputs() Params {
	if _, ok := p[stepKey]; !ok {
		return p
	}
	out := make(Params, len(p))
	for k, v := range p {
		if k != stepKey {
			out[k] = v
		}
	}
	return out
}

// truthy is JS truthiness for a numeric param: 0, NaN and missing are false.
func (p Params) truthy(key string) bool {
	switch v := p[key].(type) {
	case nil:
		return false
	case string:
		return v != ""
	case bool:
		return v
	}
	f := p.Float(key)
	return f != 0 && !math.IsNaN(f)
}

// toNumber reads any Go number, or a numeric string, as a float64.
func toNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

// isNumber reports whether v is a Go number (JS typeof v === "number"), not a string.
func isNumber(v any) bool {
	if _, ok := v.(string); ok {
		return false
	}
	_, ok := toNumber(v)
	return ok
}

// ---------- registry ----------

var (
	regMu sync.RWMutex
	defs  []Def          // built-ins in their JS order, then custom indicators in the order added
	byID  map[string]int // index into defs
)

func init() {
	defs = builtins()
	byID = make(map[string]int, len(defs))
	for i, d := range defs {
		byID[d.ID] = i
	}
}

// All returns every indicator, built-ins first, in the JS INDICATORS order.
func All() []Def {
	regMu.RLock()
	defer regMu.RUnlock()
	return append([]Def(nil), defs...)
}

// Custom returns the registered indicators that aren't built in, in the order they were loaded. It isn't
// nil when there are none.
func Custom() []Def {
	regMu.RLock()
	defer regMu.RUnlock()
	return append([]Def{}, defs[builtinCount:]...)
}

// Get returns the indicator with this id (JS BY_ID[id]).
func Get(id string) (Def, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	i, ok := byID[id]
	if !ok {
		return Def{}, false
	}
	return defs[i], true
}

// Defaults returns the default value of every input of indicator id; empty for an unknown id.
func Defaults(id string) Params {
	d, _ := Get(id)
	return defaultsOf(d)
}

func defaultsOf(d Def) Params {
	p := make(Params, len(d.Inputs))
	for _, in := range d.Inputs {
		p[in.Key] = in.Default
	}
	return p
}

// Compute runs indicator id on bars. params override the defaults; unknown keys pass through to calc.
// It fails for an unknown id, and when calc fails or panics (where JS calc would throw).
//
// Compute doesn't say what interval the bars have, and the few indicators that go by it infer it from them.
// Whoever knows it calls ComputeOn: the times of Renko and range bars don't tell.
func Compute(id string, bars []series.Candle, params map[string]any) (*Result, error) {
	return ComputeStep(id, bars, params, 0)
}

// ComputeOn is Compute on bars of the interval tf, "4h" for one: the chart's also where the chart draws Renko
// or another type made from its bars. A tf that can't be read counts as none.
func ComputeOn(id string, bars []series.Candle, params map[string]any, tf string) (*Result, error) {
	t, _ := series.ParseTf(tf)
	return ComputeStep(id, bars, params, t.Seconds)
}

// ComputeStep is ComputeOn with the interval in seconds, 0 when it isn't known.
func ComputeStep(id string, bars []series.Candle, params map[string]any, step int64) (res *Result, err error) {
	d, ok := Get(id)
	if !ok {
		return nil, fmt.Errorf("Unknown indicator: %s", id)
	}
	p := defaultsOf(d)
	for k, v := range params {
		if v != nil {
			p[k] = v
		}
	}
	delete(p, stepKey)
	if step > 0 {
		p[stepKey] = step
	}
	if res, err = runCalc(d.Calc, bars, p); err == nil && !strings.HasPrefix(id, "custom:") {
		// A built-in that divides by nothing has no value there: an infinity would count as a number in an
		// alert or a rule, and stretch the scale.
		for _, s := range res.Series {
			for i, v := range s {
				if math.IsInf(v, 0) {
					s[i] = nan
				}
			}
		}
	}
	return res, err
}

// runCalc calls calc, turning a panic into an error.
func runCalc(calc CalcFunc, bars []series.Candle, p Params) (res *Result, err error) {
	if calc == nil {
		return nil, errors.New("calc is not a function")
	}
	defer func() {
		if r := recover(); r != nil {
			res = nil
			if e, ok := r.(error); ok {
				err = e
			} else {
				err = fmt.Errorf("%v", r)
			}
		}
	}()
	res, err = calc(bars, p)
	if err == nil && res == nil {
		res = NewResult()
	}
	return res, err
}

// Register adds a custom indicator, or replaces the one with the same id (JS registerIndicator).
// Missing fields get the JS defaults: group "Custom", no inputs, and one orange "value" line. Overlay is
// taken as given (the JS default is true; RegisterSpec applies it for a raw JS definition). The
// definition is checked with Problems, trial run included, and refused with every problem listed.
func Register(def Def) (Def, error) {
	if def.ID == "" {
		return Def{}, errors.New("A custom indicator needs an id")
	}
	if def.Group == "" {
		def.Group = "Custom"
	}
	if def.Inputs == nil {
		def.Inputs = []Input{}
	}
	if def.Outputs == nil {
		label := def.Name
		if label == "" {
			label = def.ID
		}
		def.Outputs = []Output{{Key: "value", Label: label, Kind: "line", Color: "#ff9800"}}
	}
	if err := Validate(def.Spec(), true); err != nil {
		return Def{}, err
	}
	put(def)
	return def, nil
}

func put(def Def) {
	regMu.Lock()
	defer regMu.Unlock()
	if i, ok := byID[def.ID]; ok {
		defs[i] = def
		return
	}
	byID[def.ID] = len(defs)
	defs = append(defs, def)
}

// Unregister removes a custom indicator (a deleted custom file). Built-ins can't be removed.
func Unregister(id string) bool {
	regMu.Lock()
	defer regMu.Unlock()
	i, ok := byID[id]
	if !ok || i < builtinCount {
		return false
	}
	defs = append(defs[:i], defs[i+1:]...)
	delete(byID, id)
	for j := i; j < len(defs); j++ {
		byID[defs[j].ID] = j
	}
	return true
}

// ---------- GET /api/indicators ----------

// Summary is one entry of GET /api/indicators, as server.js builds it.
type Summary struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Inputs  []InputSummary `json:"inputs"`
	Outputs []string       `json:"outputs"`
}

// InputSummary is an input in GET /api/indicators: options only when the input has them.
type InputSummary struct {
	Key     string   `json:"key"`
	Type    string   `json:"type"`
	Default any      `json:"default"`
	Options []string `json:"options,omitempty"`
}

// Summaries lists every indicator for GET /api/indicators.
func Summaries() []Summary {
	all := All()
	out := make([]Summary, len(all))
	for i, d := range all {
		s := Summary{ID: d.ID, Name: d.Name, Inputs: make([]InputSummary, len(d.Inputs)), Outputs: make([]string, len(d.Outputs))}
		for j, in := range d.Inputs {
			s.Inputs[j] = InputSummary{Key: in.Key, Type: in.Type, Default: in.Default, Options: in.Options}
		}
		for j, o := range d.Outputs {
			s.Outputs[j] = o.Key
		}
		out[i] = s
	}
	return out
}
