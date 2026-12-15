package state

import (
	"bytes"
	"encoding/json"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parse(t *testing.T, in string) *State {
	t.Helper()
	s, err := Parse([]byte(in))
	if err != nil {
		t.Fatalf("%s: %v", in, err)
	}
	return s
}

func marshal(t *testing.T, s *State) []byte {
	t.Helper()
	b, err := s.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// roundTrip checks that in comes out of Parse and Marshal as the same JSON.
func roundTrip(t *testing.T, name string, in []byte) {
	t.Helper()
	s, err := Parse(in)
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	out, err := s.Marshal()
	want := in
	if len(bytes.TrimSpace(in)) == 0 {
		want = []byte("{}")
	}
	if same, cmpErr := SameJSON(want, out); err != nil || cmpErr != nil || !same {
		t.Errorf("%s: not the same after a round trip (%v, %v)\n%s", name, err, cmpErr, out)
	}
}

type object = map[string]any

func decode(t *testing.T, in []byte) object {
	t.Helper()
	var v object
	if err := json.Unmarshal(in, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// levels calls fn for every object of a decoded state that has an Extra, with the level's name.
// Drawings without a style get an empty one first.
func levels(s object, fn func(level string, o object)) {
	fn("state", s)
	fn("settings", s["settings"].(object))
	for _, p := range s["panes"].([]any) {
		fn("pane", p.(object))
		for _, i := range p.(object)["indicators"].([]any) {
			fn("indicator", i.(object))
		}
	}
	for _, list := range s["drawings"].(object) {
		for _, d := range list.([]any) {
			d := d.(object)
			fn("drawing", d)
			if d["style"] == nil {
				d["style"] = object{}
			}
			fn("style", d["style"].(object))
			for _, p := range d["points"].([]any) {
				fn("point", p.(object))
			}
		}
	}
}

// withUnknownKeys adds "x-unknown" to the state, every pane, every indicator, the settings, every
// drawing, every point and every drawing's style (making an empty style where there is none).
func withUnknownKeys(t *testing.T, in []byte) []byte {
	t.Helper()
	s := decode(t, in)
	levels(s, func(_ string, o object) {
		o["x-unknown"] = json.RawMessage(`{"a":[1,{"b":null}],"n":1e21}`)
	})
	out, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRoundTrip(t *testing.T) {
	full := read(t, "browser-full.json")
	for name, in := range map[string][]byte{
		"the browser's file":          full,
		"schema v2's drawings":        read(t, "drawings-v2.json"),
		"unknown keys at every level": withUnknownKeys(t, full),
		"empty file":                  nil,
		"blank file":                  []byte(" \n"),
		"empty object":                []byte("{}"),
		"wrong types":                 []byte(`{"active":"x","panes":{"0":1},"settings":null,"layout":null,"watchlists":{"A":[1]},"drawings":{"S":[{"points":"no","rr":"2"}]}}`),
	} {
		roundTrip(t, name, in)
	}
}

// Values that don't fit their field, at every level. Each must come back as it was, also a null where
// Go's own decoder would leave "", 0 or an empty element.
func TestRoundTripOfWhatDoesNotFit(t *testing.T) {
	for _, in := range []string{
		`{"active":1.5,"activeWatchlist":3,"watchlistShowAll":"yes","paper":null,"replayPaper":null,"strategies":null}`,
		`{"active":-1,"layout":7,"panes":null,"watchlists":null,"drawings":null}`,
		`{"active":1e400,"settings":[]}`,
		`{"panes":[null]}`,
		`{"panes":[{"symbol":"A"},3]}`,
		`{"panes":[{"symbol":null,"tf":5,"type":[],"indicators":null,"compare":["A",null],"log":null}]}`,
		`{"panes":[{"indicators":[null]}]}`,
		`{"panes":[{"indicators":[{"uid":1,"id":null,"params":null,"tf":null,"hidden":0,"colors":null}]}]}`,
		`{"settings":{"theme":null,"volume":1,"bars":3000.5,"utc":null,"stayInDrawMode":"","syncCrosshair":{},"syncSymbol":[],"syncReplay":2}}`,
		`{"settings":{"bars":12345678901234567890}}`,
		`{"watchlists":{"A":["X",null]}}`,
		`{"watchlists":{"A":null,"B":["X"]}}`,
		`{"watchlists":[]}`,
		`{"drawings":{"S":null}}`,
		`{"drawings":{"S":[null]}}`,
		`{"drawings":{"S":[{"id":4,"type":null,"points":[null],"text":null,"color":1,"rr":null,"style":null}]}}`,
		`{"drawings":{"S":[{"points":[{"time":null,"price":"1"},{"time":1.5e-7,"price":-0.25}],"style":[1]}]}}`,
		`{"":1,"a b":{"c":""},"<&>":"<b> & \"q\" \\ \u0001"}`,
	} {
		roundTrip(t, in, []byte(in))
	}
}

// A string cut in the middle of an emoji is JSON, and JSON.stringify writes it, but it has no Go
// string. This compares bytes, not values.
func TestHalfAnEmojiSurvives(t *testing.T) {
	for _, in := range []string{
		`{"layout":"\ud83d"}`,
		`{"layout":"a\\\ude80b"}`,
		`{"activeWatchlist":"\ud83dA"}`,
		`{"panes":[{"compare":["A","\ud83d"]}]}`,
		`{"watchlists":{"\ud83d":["A"],"\ud83e":["B"]}}`,
		`{"drawings":{"S":[{"text":"\ud83d"}]}}`,
		`{"layout":"\ud83d\ud83d"}`,
		`{"\ud83d":1,"\ud83e":2}`,
		`{"drawings":{"\ud83d":[],"S":[{"\ude80":1,"\ude81":2}],"\ud83e":[]}}`,
		"{\"layout\":\"\xff\"}",
		"{\"layout\":\"\xed\xa0\xbd\xed\xba\x80\"}",
		"{\"\xfe\":1,\"\xff\":2}",
	} {
		var out bytes.Buffer
		if err := json.Compact(&out, marshal(t, parse(t, in))); err != nil {
			t.Fatal(err)
		}
		if out.String() != in {
			t.Errorf("%s came back as %s", in, &out)
		}
	}
	for in, want := range map[string]string{
		`{"layout":"\ud83d\uDE80"}`:                 "\U0001F680",
		`{"layout":"a\ud83d\ude80b"}`:               "a\U0001F680b",
		`{"layout":"\\ud83d"}`:                      `\ud83d`,
		`{"layout":"\ufffd"}`:                       "\uFFFD",
		"{\"layout\":\"\uFFFD\"}":                   "\uFFFD",
		`{"layout":"\"\\\/\b\f\n\r\t\u0041\u20b9"}`: "\"\\/\b\f\n\r\tA\u20b9",
	} {
		if s := parse(t, in); s.Layout == nil || *s.Layout != want {
			t.Errorf("%s: %v; want %q", in, s.Layout, want)
		}
	}
}

func has(o object, keys ...string) (missing []string) {
	for _, k := range keys {
		if _, ok := o[k]; !ok {
			missing = append(missing, k)
		}
	}
	return missing
}

func TestFixtureCoversWhatTheBrowserWrites(t *testing.T) {
	s := decode(t, read(t, "browser-full.json"))
	want := func(what string, o object, keys ...string) {
		t.Helper()
		if m := has(o, keys...); m != nil {
			t.Errorf("%s: no %s", what, strings.Join(m, ", "))
		}
	}
	want("state", s, "layout", "panes", "active", "watchlists", "activeWatchlist", "watchlistShowAll",
		"drawings", "settings", "paper", "replayPaper", "strategies")
	want("settings", s["settings"].(object), "theme", "volume", "bars", "utc", "stayInDrawMode",
		"syncCrosshair", "syncSymbol", "syncReplay", "look", "csv")
	// The tester's settings are saved with each strategy, not in "settings".
	if len(s["strategies"].(object)) == 0 {
		t.Error("no strategy")
	}
	for name, v := range s["strategies"].(object) {
		want("strategy "+name, v.(object), "intrabar", "exitMatch")
	}
	for _, k := range []string{"paper", "replayPaper"} {
		want(k, s[k].(object), "cash", "positions", "orders", "history")
	}
	if n := len(s["watchlists"].(object)); n < 2 {
		t.Errorf("%d watchlists", n)
	}
	want("a pane", s["panes"].([]any)[0].(object), "symbol", "tf", "type", "indicators", "compare", "log")

	seen := map[string]object{"indicator": {}, "drawing": {}}
	types := object{}
	levels(s, func(level string, o object) {
		if level == "indicator" {
			want(level, o, "uid", "id", "params")
		}
		if level == "drawing" {
			want(level, o, "id", "type", "points")
			types[o["type"].(string)] = true
		}
		for k := range o {
			if seen[level] != nil {
				seen[level][k] = true
			}
		}
	})
	want("the indicators", seen["indicator"], "tf", "hidden", "colors")
	want("the drawings", seen["drawing"], "text", "color", "rr")
	want("the drawings' types", types, "trend", "ray", "extended", "hline", "hray", "vline", "channel",
		"rect", "fib", "measure", "long", "short", "text")
}

func TestWithUnknownKeysReachesEveryLevel(t *testing.T) {
	count := map[string]int{}
	levels(decode(t, withUnknownKeys(t, read(t, "browser-full.json"))), func(level string, o object) {
		if o["x-unknown"] == nil {
			t.Errorf("a %s without x-unknown", level)
		}
		count[level]++
	})
	for _, level := range []string{"state", "pane", "indicator", "settings", "drawing", "point", "style"} {
		if count[level] == 0 {
			t.Errorf("no %s", level)
		}
	}
}

func TestTypedFields(t *testing.T) {
	in := read(t, "browser-full.json")
	s, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	p := s.Panes[0]
	if *s.Layout != "4" || *s.Active != 0 || len(s.Panes) != 4 || !*s.WatchlistShowAll || *s.ActiveWatchlist != "Crypto" {
		t.Errorf("state: %+v", s)
	}
	if *p.Symbol != "BINANCE:BTCUSDT" || *p.TF != "4h" || *p.Type != "heikin" || !*p.Log || !slices.Equal(p.Compare, []string{"BINANCE:ETHUSDT"}) {
		t.Errorf("pane: %+v", p)
	}
	if i := p.Indicators[0]; *i.ID != "ema" || *i.UID == "" || i.Params == nil || i.Colors == nil {
		t.Errorf("EMA: %+v", i)
	}
	if i := p.Indicators[1]; *i.ID != "rsi" || !*i.Hidden {
		t.Errorf("hidden RSI: %+v", i)
	}
	if i := p.Indicators[3]; *i.ID != "rsi" || *i.TF != "1D" {
		t.Errorf("RSI on 1D: %+v", i)
	}
	if c := s.Settings; *c.Theme != "light" || *c.Volume || *c.Bars != 2500 || !*c.UTC || !*c.StayInDrawMode ||
		!*c.SyncCrosshair || !*c.SyncSymbol || !*c.SyncReplay || c.Look == nil || *c.Look.Grid != "horz" ||
		c.Look.Extra["wicks"] == nil || c.Extra["csv"] == nil {
		t.Errorf("settings: %+v", c)
	}
	if got := s.Watchlists.Keys(); !slices.Equal(got, []string{"Main", "Swing", "Crypto"}) {
		t.Errorf("watchlists: %q", got)
	}
	ds, ok := s.Drawings.Get("BINANCE:BTCUSDT")
	if !ok || len(ds) != 14 {
		t.Fatalf("drawings: %+v", ds)
	}
	if d := ds[0]; *d.ID != "old1" || *d.Type != "long" || *d.Color != "#9c27b0" || *d.RR != 3.5 ||
		*d.Points[0].Time != 1796000000 || *d.Points[0].Price != 64000 {
		t.Errorf("drawing: %+v", d)
	}
	if text := ds[13].Text; text == nil || !strings.HasPrefix(*text, `Breakout <retest> & "hold"`) {
		t.Errorf("note: %+v", ds[13])
	}
	if s.Paper == nil || s.ReplayPaper == nil || s.Strategies == nil {
		t.Error("an account or the strategies are missing")
	}
	if s.Extra != nil || p.Extra != nil || ds[0].Extra != nil || ds[0].Points[0].Extra != nil {
		t.Error("a key the browser writes today landed in Extra")
	}
}

func TestAbsentStaysAbsent(t *testing.T) {
	roundTrip(t, "one pane", []byte(`{"panes":[{"symbol":"X"}]}`))

	// A v1 drawing reads as one without any of schema v2's keys, and none of them is written back.
	const v1 = `{"drawings":{"S":[{"id":"a","type":"trend","points":[{"time":1,"price":2},{"time":3,"price":4}]}]}}`
	s := parse(t, v1)
	d := s.Drawings.vals["S"][0]
	if d.Style != nil || d.Inputs != nil || d.Locked != nil || d.Hidden != nil || d.Target != nil ||
		d.Anchors != nil || d.VisibleOn != nil || d.Extra != nil {
		t.Errorf("a v1 trend has v2 fields: %+v", d)
	}
	var out bytes.Buffer
	if err := json.Compact(&out, marshal(t, s)); err != nil {
		t.Fatal(err)
	}
	if out.String() != v1 {
		t.Errorf("a v1 trend is written as %s", &out)
	}
}

func TestEmptyStaysEmpty(t *testing.T) {
	for _, in := range []string{
		`{"panes":[],"watchlists":{},"drawings":{},"settings":{},"strategies":{}}`,
		`{"panes":[{"indicators":[],"compare":[]}]}`,
		`{"panes":[{"indicators":[{"params":{},"colors":{}}]}]}`,
		`{"watchlists":{"A":[]},"drawings":{"S":[],"T":[{"points":[],"style":{},"text":""}]}}`,
	} {
		roundTrip(t, in, []byte(in))
	}
}

func TestKeyOrderOfListsSurvives(t *testing.T) {
	s := parse(t, `{"watchlists":{"Zed":["A"],"Main":["B"],"Alpha":[]}}`)
	s.Watchlists.Set("New", []string{"C"})
	s.Watchlists.Delete("Main")
	out := marshal(t, s)
	z, a, n := bytes.Index(out, []byte(`"Zed"`)), bytes.Index(out, []byte(`"Alpha"`)), bytes.Index(out, []byte(`"New"`))
	if !(z >= 0 && z < a && a < n) || bytes.Contains(out, []byte(`"Main"`)) {
		t.Fatalf("%s", out)
	}
}

// Raw values keep their own key order: strategies are listed in it, and a strategy's order decides
// which settings the quant checks vary.
func TestKeyOrderInRawValuesSurvives(t *testing.T) {
	const raw = `{"Z":{"b":1,"a":2},"A":{}}`
	for _, key := range []string{"strategies", "paper", "replayPaper", "x-new"} {
		var out bytes.Buffer
		json.Compact(&out, marshal(t, parse(t, `{"`+key+`":`+raw+`}`)))
		if !strings.Contains(out.String(), raw) {
			t.Errorf("%s: %s", key, &out)
		}
	}
}

// As in JSON.parse, the last of two equal keys counts, also when only one of them fits the field.
func TestRepeatedKeys(t *testing.T) {
	for in, want := range map[string]string{
		`{"active":1,"active":"x"}`:                     `{"active":"x"}`,
		`{"active":"x","active":1}`:                     `{"active":1}`,
		`{"watchlists":{"A":["1"],"B":[],"A":["2"]}}`:   `{"watchlists":{"A":["2"],"B":[]}}`,
		`{"panes":[{"symbol":"A","symbol":"B","x":1}]}`: `{"panes":[{"symbol":"B","x":1}]}`,
	} {
		if same, err := SameJSON([]byte(want), marshal(t, parse(t, in))); err != nil || !same {
			t.Errorf("%s: %s", in, marshal(t, parse(t, in)))
		}
	}
	if got := parse(t, `{"watchlists":{"A":["1"],"B":[],"A":["2"]}}`).Watchlists.Keys(); !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("order: %q", got)
	}
}

// Setting a field whose key was kept in Extra writes the key once, with the new value.
func TestAFieldBeatsExtra(t *testing.T) {
	s := parse(t, `{"active":"x","settings":{"bars":3000.5}}`)
	one, bars := 1, 5000
	s.Active, s.Settings.Bars = &one, &bars
	var out bytes.Buffer
	json.Compact(&out, marshal(t, s))
	if out.String() != `{"active":1,"settings":{"bars":5000}}` {
		t.Errorf("%s", &out)
	}
}

func TestMarshalFormat(t *testing.T) {
	s := parse(t, `{"x-b":1,"x-a":[],"layout":"<&>","panes":[{"log":true,"symbol":"A"}]}`)
	want := `{
  "layout": "<&>",
  "panes": [
    {
      "symbol": "A",
      "log": true
    }
  ],
  "x-a": [],
  "x-b": 1
}`
	if got := string(marshal(t, s)); got != want {
		t.Errorf("%s", got)
	}
	if got := string(marshal(t, &State{})); got != "{}" {
		t.Errorf("empty: %s", got)
	}
}

// JSON has no NaN. JSON.stringify writes null, and one bad number must not stop the rest from being
// saved.
func TestMarshalNaN(t *testing.T) {
	nan := math.NaN()
	s := &State{Drawings: NewOrdered[[]Drawing]()}
	s.Drawings.Set("S", []Drawing{{Points: []Point{{Price: &nan}}}})
	if same, err := SameJSON([]byte(`{"drawings":{"S":[{"points":[{"price":null}]}]}}`), marshal(t, s)); err != nil || !same {
		t.Errorf("%s", marshal(t, s))
	}
}

func TestMarshalRefusesBrokenRawJSON(t *testing.T) {
	for _, s := range []*State{
		{Paper: json.RawMessage(`{`)},
		{Extra: map[string]json.RawMessage{"x": json.RawMessage(`1,"y":2`)}},
		{Panes: []Pane{{Indicators: []Indicator{{Params: json.RawMessage(`}`)}}}}},
	} {
		if out, err := s.Marshal(); err == nil {
			t.Errorf("no error, but %s", out)
		}
	}
}

func TestParseRejectsWhatIsNoObject(t *testing.T) {
	for _, in := range []string{`[1]`, `"x"`, `{"a":`, `{} {}`, `null`, `{"a":1,}`} {
		if s, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: no error, but %+v", in, s)
		}
	}
}

func TestParseKeepsNothingOfItsInput(t *testing.T) {
	in := []byte(`{"layout":"4","paper":{"cash":1},"x":[1]}`)
	s, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	want := marshal(t, s)
	for i := range in {
		in[i] = '!'
	}
	if got := marshal(t, s); !bytes.Equal(got, want) {
		t.Errorf("%s", got)
	}
}

func TestSameJSON(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{`{"a":1.0,"b":[1,2]}`, `{"b":[1, 2], "a":1}`, true},
		{`[1,2]`, `[2,1]`, false},
		{`[1,2]`, `[1,2,3]`, false},
		{`1e2`, `100`, true},
		{`0.1`, `0.10000000000000001`, true},
		{`"1"`, `1`, false},
		{`1e400`, `1e400`, true},
		{`1e400`, `2e400`, false},
		{`{"a":null}`, `{}`, false},
		{`{"a":null}`, `{"b":null}`, false},
		{`null`, `false`, false},
		{`{}`, `[]`, false},
		{`[]`, `{}`, false},
		{` [1] `, `[1]`, true},
		{`true`, `true`, true},
		{`{"\ud83d":1,"\ud83e":2}`, `{"\ud83e":2,"\ud83d":1}`, true},
		{`"\ud83d"`, `"\ud83e"`, false},
		{`"<"`, `"<"`, true},
	} {
		if got, err := SameJSON([]byte(c.a), []byte(c.b)); err != nil || got != c.want {
			t.Errorf("%s and %s: %v, %v", c.a, c.b, got, err)
		}
	}
	for _, bad := range []string{``, `{`, `1 2`} {
		if _, err := SameJSON([]byte(bad), []byte(`{}`)); err == nil {
			t.Errorf("%q: no error", bad)
		}
		if _, err := SameJSON([]byte(`{}`), []byte(bad)); err == nil {
			t.Errorf("%q as the second: no error", bad)
		}
	}
}

func TestClone(t *testing.T) {
	s, err := Parse(withUnknownKeys(t, withLayouts(t)))
	if err != nil {
		t.Fatal(err)
	}
	// With stage 4's keys.
	s4 := parse(t, string(read(t, "stage4.json")))
	s.WatchlistFlags, s.Screens = s4.WatchlistFlags, s4.Screens
	s.Settings.Trading, s.Settings.Alerts, s.Settings.Events = s4.Settings.Trading, s4.Settings.Alerts, s4.Settings.Events
	s.Settings.ExtendedHours, s.Settings.Adjust, s.Settings.BarStoreGB = s4.Settings.ExtendedHours, s4.Settings.Adjust, s4.Settings.BarStoreGB
	before := marshal(t, s)
	c := s.Clone()
	if !reflect.DeepEqual(s, c) {
		t.Fatal("the clone isn't equal")
	}
	if got := marshal(t, c); !bytes.Equal(got, before) {
		t.Fatalf("the clone is written as %s", got)
	}
	shared(t, "State", reflect.ValueOf(s).Elem(), reflect.ValueOf(c).Elem())

	*c.Panes[0].Symbol = "Y"
	c.Watchlists.Set("Main", nil)
	c.Watchlists.Delete("Swing")
	c.Extra["x-unknown"][0] = '!'
	delete(c.Settings.Extra, "look")
	if got := marshal(t, s); !bytes.Equal(got, before) {
		t.Errorf("a change to the clone reached the original: %s", got)
	}
	if empty := parse(t, `{"panes":[],"watchlists":{}}`).Clone(); empty.Panes == nil || empty.Watchlists == nil || empty.Drawings != nil {
		t.Errorf("%+v", empty)
	}
	var none *State
	if none.Clone() != nil {
		t.Error("the clone of nil isn't nil")
	}
}

// shared fails when a and b hold the same memory anywhere, or when a field of the fixture is nil and
// so says nothing about Clone.
func shared(t *testing.T, path string, a, b reflect.Value) {
	t.Helper()
	switch a.Kind() {
	case reflect.Pointer:
		if !a.IsNil() {
			if a.Pointer() == b.Pointer() {
				t.Errorf("%s is shared", path)
			}
			shared(t, path, a.Elem(), b.Elem())
		}
	case reflect.Slice:
		if a.Len() > 0 && a.Pointer() == b.Pointer() {
			t.Errorf("%s is shared", path)
		}
		for i := range a.Len() {
			shared(t, path+"[]", a.Index(i), b.Index(i))
		}
	case reflect.Map:
		if a.Len() > 0 && a.Pointer() == b.Pointer() {
			t.Errorf("%s is shared", path)
		}
		for _, k := range a.MapKeys() {
			shared(t, path+"."+k.String(), a.MapIndex(k), b.MapIndex(k))
		}
	case reflect.Struct:
		for i := range a.NumField() {
			f := a.Type().Field(i)
			if path == "State" && a.Field(i).IsZero() {
				t.Errorf("the fixture has no %s", f.Name)
			}
			shared(t, path+"."+f.Name, a.Field(i), b.Field(i))
		}
	}
}

func TestOrdered(t *testing.T) {
	var none *Ordered[int]
	if _, ok := none.Get("a"); ok || none.Len() != 0 || len(none.Keys()) != 0 {
		t.Error("a nil Ordered isn't empty")
	}
	o := NewOrdered[int]()
	o.Set("b", 1)
	o.Set("a", 2)
	o.Set("b", 3)
	o.Delete("c")
	if v, ok := o.Get("b"); !ok || v != 3 || o.Len() != 2 || !slices.Equal(o.Keys(), []string{"b", "a"}) {
		t.Errorf("%+v", o)
	}
	o.Keys()[0] = "x"
	o.Delete("b")
	o.Set("b", 4)
	if !slices.Equal(o.Keys(), []string{"a", "b"}) {
		t.Errorf("%+v", o)
	}
}

func TestOrderedRenameAndMove(t *testing.T) {
	const in = `{"watchlists":{"A":["1"],"odd1":1,"B":["2"],"odd2":2,"C":["3"]}}`
	type lists = Ordered[[]string]
	for _, c := range []struct {
		name string
		do   func(*lists) bool
		want string // "" for false and no change
	}{
		{"rename in place", func(o *lists) bool { return o.Rename("B", "X") }, `{"A":["1"],"odd1":1,"X":["2"],"odd2":2,"C":["3"]}`},
		{"rename to itself", func(o *lists) bool { return o.Rename("B", "B") }, ""},
		{"rename to another list", func(o *lists) bool { return o.Rename("B", "A") }, ""},
		{"rename what isn't there", func(o *lists) bool { return o.Rename("X", "Y") }, ""},
		{"rename an odd one", func(o *lists) bool { return o.Rename("odd1", "Y") }, ""},
		{"rename over an odd one", func(o *lists) bool { return o.Rename("C", "odd1") }, `{"A":["1"],"B":["2"],"odd2":2,"odd1":["3"]}`},
		{"move to the front", func(o *lists) bool { return o.Move("C", 0) }, `{"C":["3"],"A":["1"],"odd1":1,"B":["2"],"odd2":2}`},
		{"move down", func(o *lists) bool { return o.Move("A", 1) }, `{"odd1":1,"B":["2"],"odd2":2,"A":["1"],"C":["3"]}`},
		{"move to the end", func(o *lists) bool { return o.Move("A", 2) }, `{"odd1":1,"B":["2"],"odd2":2,"C":["3"],"A":["1"]}`},
		{"move past the end", func(o *lists) bool { return o.Move("B", 9) }, `{"A":["1"],"odd1":1,"odd2":2,"C":["3"],"B":["2"]}`},
		{"move to where it is", func(o *lists) bool { return o.Move("B", 1) }, ""},
		{"move before the front", func(o *lists) bool { return o.Move("A", -1) }, ""},
		{"move what isn't there", func(o *lists) bool { return o.Move("odd1", 0) }, ""},
	} {
		s := parse(t, in)
		did := c.do(s.Watchlists)
		want := `{"watchlists":` + c.want + `}`
		if c.want == "" {
			want = in
		}
		var out bytes.Buffer
		json.Compact(&out, marshal(t, s))
		if did != (c.want != "") || out.String() != want {
			t.Errorf("%s: %v, %s", c.name, did, &out)
		}
		if again := parse(t, out.String()).Watchlists; !slices.Equal(again.Keys(), s.Watchlists.Keys()) {
			t.Errorf("%s: %q", c.name, s.Watchlists.Keys())
		}
	}
	var none *lists
	if none.Rename("A", "B") || none.Move("A", 0) || none.Clone(slices.Clone) != nil {
		t.Error("a nil Ordered has something")
	}
}

// Windows editors put a byte order mark in front of UTF-8.
func TestParseSkipsAByteOrderMark(t *testing.T) {
	if s := parse(t, "\ufeff{\"layout\":\"4\"}"); s.Layout == nil || *s.Layout != "4" {
		t.Errorf("%+v", s)
	}
	parse(t, "\ufeff")
}

// One odd value doesn't hide the others, and stays in its place.
func TestOddValuesInLists(t *testing.T) {
	s := parse(t, `{"watchlists":{"A":["1"],"Old":null,"Odd":[1],"B":["2"]}}`)
	w := s.Watchlists
	if !slices.Equal(w.Keys(), []string{"A", "B"}) || w.Len() != 2 {
		t.Fatalf("%q, %d", w.Keys(), w.Len())
	}
	if _, ok := w.Get("Old"); ok {
		t.Error("Get has an odd value")
	}
	w.Set("C", []string{"3"})
	w.Delete("Odd")
	w.Delete("A")
	for range 2 { // the same from a clone
		var out bytes.Buffer
		json.Compact(&out, marshal(t, s))
		if want := `{"watchlists":{"Old":null,"Odd":[1],"B":["2"],"C":["3"]}}`; out.String() != want {
			t.Errorf("%s", &out)
		}
		s = s.Clone()
	}
	s.Watchlists.Set("Old", []string{})
	if got := s.Watchlists.Keys(); !slices.Equal(got, []string{"Old", "B", "C"}) {
		t.Errorf("%q", got)
	}
}

// Taken counts a member that isn't a V, which Get and Keys don't have.
func TestOrderedTaken(t *testing.T) {
	s := parse(t, `{"watchlists":{"Main":["US:AAPL"],"Odd":{"x":1},"Zero":0}}`)
	for name, want := range map[string]bool{"Main": true, "Odd": true, "Zero": true, "main": false, "": false} {
		if got := s.Watchlists.Taken(name); got != want {
			t.Errorf("Taken(%q) = %v, want %v", name, got, want)
		}
	}
	var none *Ordered[[]string]
	if none.Taken("Main") || NewOrdered[[]string]().Taken("Main") {
		t.Error("an object without members has Main taken")
	}
}

// A pane's scale and inverted are the desktop's keys. Values that don't fit them stay in the file as they
// are, and an absent key stays absent.
func TestPaneScaleAndInverted(t *testing.T) {
	const in = `{"panes":[{"scale":"percent","inverted":true},{"scale":7,"inverted":"yes"},{"log":true}]}`
	s := parse(t, in)
	if p := s.Panes[0]; p.Scale == nil || *p.Scale != "percent" || p.Inverted == nil || !*p.Inverted || p.Extra != nil {
		t.Errorf("pane 0: %+v", p)
	}
	if p := s.Panes[1]; p.Scale != nil || p.Inverted != nil || string(p.Extra["scale"]) != "7" || string(p.Extra["inverted"]) != `"yes"` {
		t.Errorf("pane 1: %+v", p)
	}
	if p := s.Panes[2]; p.Scale != nil || p.Inverted != nil {
		t.Errorf("pane 2: %+v", p)
	}
	if out := marshal(t, s); !sameJSON(t, out, in) {
		t.Errorf("written as %s", out)
	}
	c := s.Clone()
	*c.Panes[0].Scale, *c.Panes[0].Inverted = "x", false
	if *s.Panes[0].Scale != "percent" || !*s.Panes[0].Inverted {
		t.Error("the clone shares the pane's scale or inverted")
	}
	s.Panes[0].Scale, s.Panes[0].Inverted = nil, nil
	if out := marshal(t, s); !sameJSON(t, out, `{"panes":[{},{"scale":7,"inverted":"yes"},{"log":true}]}`) {
		t.Errorf("without them the state is written as %s", out)
	}
}

// sameJSON is SameJSON of got and want, which have to be JSON.
func sameJSON(t *testing.T, got []byte, want string) bool {
	t.Helper()
	same, err := SameJSON(got, []byte(want))
	if err != nil {
		t.Fatal(err)
	}
	return same
}

func TestPartsAndMergeRoundTrip(t *testing.T) {
	full := withUnknownKeys(t, read(t, "browser-full.json"))
	from := parse(t, string(full))
	keys, keyed, err := from.Parts()
	drawings := keyed["drawings"]
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := keys["drawings"]; ok || len(drawings) < 2 {
		t.Fatalf("the drawings are by symbol only: %d symbols", len(drawings))
	}
	for k, v := range keys {
		if !json.Valid(v) || bytes.ContainsAny(v, "\n") {
			t.Errorf("%s: %s", k, v)
		}
	}
	patch := maps.Clone(keys)
	patch["drawings"] = Join(drawings)
	to := &State{}
	if err := to.Merge(patch); err != nil {
		t.Fatal(err)
	}
	if !sameJSON(t, marshal(t, to), string(full)) {
		t.Error("the parts, merged into an empty state, aren't the state")
	}
	// Merge keeps nothing of the patch.
	for _, v := range patch {
		for i := range v {
			v[i] = 'x'
		}
	}
	if !sameJSON(t, marshal(t, to), string(full)) {
		t.Error("the state shares bytes with the patch")
	}

	// Drawings go symbol by symbol: null removes one, a list replaces one, the others stay where they are.
	st := parse(t, `{"layout":"1","mine":[1],"drawings":{"A":[{"id":"a"}],"B":[],"C":[{"id":"c"}]}}`)
	merge := func(body string) {
		t.Helper()
		var p map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatal(err)
		}
		if err := st.Merge(p); err != nil {
			t.Fatal(err)
		}
	}
	merge(`{"drawings":{"B":null,"C":[],"D":[{"id":"d"}]}}`)
	if got := string(marshalCompact(t, st)); got != `{"layout":"1","drawings":{"A":[{"id":"a"}],"C":[],"D":[{"id":"d"}]},"mine":[1]}` {
		t.Errorf("%s", got)
	}
	if st.Drawings.Len() != 3 {
		t.Errorf("the drawings are typed: %v", st.Drawings.Keys())
	}
	// null is a value, as it is for Store.Patch; a nil value removes the key.
	merge(`{"layout":null,"mine":null}`)
	if got := string(marshalCompact(t, st)); st.Layout != nil || got != `{"drawings":{"A":[{"id":"a"}],"C":[],"D":[{"id":"d"}]},"layout":null,"mine":null}` {
		t.Errorf("%s", got)
	}
	if err := st.Merge(map[string]json.RawMessage{"layout": nil, "mine": nil, "drawings": nil, "never": nil}); err != nil {
		t.Fatal(err)
	}
	if got := string(marshalCompact(t, st)); got != `{}` || st.Drawings != nil {
		t.Errorf("%s", got)
	}
	// Spaces in what was sent don't stay.
	merge("{\"mine\" : { \"a\" : [ 1 , 2 ] },\n\"paper\": { \"cash\": 1 }}")
	if got := string(marshalCompact(t, st)); got != `{"paper":{"cash":1},"mine":{"a":[1,2]}}` {
		t.Errorf("%s", got)
	}

	// A value that isn't JSON is an error, and nothing of the patch is taken.
	before := marshal(t, st)
	err = st.Merge(map[string]json.RawMessage{"layout": json.RawMessage(`"2"`), "bad": json.RawMessage(`{"a":`)})
	if err == nil || err.Error() != "bad isn't valid JSON" {
		t.Errorf("%v", err)
	}
	if !bytes.Equal(marshal(t, st), before) {
		t.Errorf("changed by a patch that failed: %s", marshal(t, st))
	}

	// Parts says which raw value isn't JSON.
	st.Paper = json.RawMessage(`{"cash":`)
	if _, _, err := st.Parts(); err == nil || !strings.HasPrefix(err.Error(), "paper: ") {
		t.Errorf("%v", err)
	}
	// Drawings that aren't an object are in neither map.
	keys, keyed, err = parse(t, `{"drawings":null,"layout":"1"}`).Parts()
	drawings = keyed["drawings"]
	if err != nil || len(keys) != 1 || len(drawings) != 0 {
		t.Errorf("%v %v %v", keys, drawings, err)
	}
}

func marshalCompact(t *testing.T, s *State) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := json.Compact(&out, marshal(t, s)); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestSettleForgetsWhatWasReplaced(t *testing.T) {
	const in = `{"layout":5,"active":"x","drawings":{"A":{"old":1},"B":[{"id":7,"points":[]}],"C":3},"watchlists":{"Main":7,"Other":[]},"settings":{"theme":1}}`
	// Parts changes nothing.
	st := parse(t, in)
	st.Layout = ptr("2")
	st.Drawings.Set("A", []Drawing{})
	if _, _, err := st.Parts(); err != nil {
		t.Fatal(err)
	}
	st.Layout = nil
	st.Drawings.Delete("A")
	if !sameJSON(t, marshal(t, st), in) {
		t.Errorf("after Parts: %s", marshal(t, st))
	}

	st = parse(t, in)
	st.Layout = ptr("2")
	st.Drawings.Set("A", []Drawing{{ID: ptr("a")}})
	ds, _ := st.Drawings.Get("B")
	ds[0].ID = ptr("b")
	st.Watchlists.Set("Main", []string{"US:AAPL"})
	st.Settings.Theme = ptr("dark")
	keys, keyed, err := st.Settle()
	drawings := keyed["drawings"]
	if err != nil {
		t.Fatal(err)
	}
	keys["drawings"] = Join(drawings)
	const want = `{"layout":"2","active":"x","drawings":{"A":[{"id":"a"}],"B":[{"id":"b","points":[]}],"C":3},"watchlists":{"Main":["US:AAPL"],"Other":[]},"settings":{"theme":"dark"}}`
	if !sameJSON(t, Join(keys), want) || !sameJSON(t, marshal(t, st), want) {
		t.Errorf("%s\n%s", Join(keys), marshal(t, st))
	}
	// What was replaced doesn't come back, and what wasn't is still there.
	st.Layout, st.Settings.Theme = nil, nil
	st.Drawings.Delete("A")
	ds, _ = st.Drawings.Get("B")
	ds[0].ID = nil
	st.Watchlists.Delete("Main")
	if got := marshal(t, st); !sameJSON(t, got, `{"active":"x","drawings":{"B":[{"points":[]}],"C":3},"watchlists":{"Other":[]},"settings":{}}`) {
		t.Errorf("%s", got)
	}
	// An error leaves the state as it was.
	st = parse(t, in)
	st.Layout = ptr("2")
	st.Paper = json.RawMessage(`{"cash":`)
	if _, _, err := st.Settle(); err == nil {
		t.Fatal("no error")
	}
	st.Layout, st.Paper = nil, nil
	if !sameJSON(t, marshal(t, st), in) {
		t.Errorf("after an error: %s", marshal(t, st))
	}
}

// drawingsV2 is the fixture's drawings, by id.
func drawingsV2(t *testing.T) (*State, map[string]*Drawing) {
	t.Helper()
	s := parse(t, string(read(t, "drawings-v2.json")))
	ds, ok := s.Drawings.Get("BINANCE:BTCUSDT")
	if !ok {
		t.Fatal("no drawings on BINANCE:BTCUSDT")
	}
	byID := map[string]*Drawing{}
	for i := range ds {
		byID[*ds[i].ID] = &s.Drawings.vals["BINANCE:BTCUSDT"][i]
	}
	return s, byID
}

func TestDrawingV2Fields(t *testing.T) {
	_, ds := drawingsV2(t)
	tr := ds["i1k9x2a0"]
	if st := tr.Style; st == nil || *st.Width != 2 || *st.Dash != "dashed" || *st.Fill != "rgba(41,98,255,0.2)" ||
		*st.TextColor != "#131722" || *st.FontSize != 14 || *st.TextAlign != "top" || st.Levels != nil || st.Extra != nil {
		t.Errorf("trend's style: %+v", tr.Style)
	}
	if tr.Locked == nil || *tr.Locked || tr.Hidden == nil || *tr.Hidden || tr.Inputs == nil || tr.Inputs.Extra != nil {
		t.Errorf("trend: %+v", tr)
	}
	if !sameJSON(t, tr.VisibleOn, `{"minutes":true,"hours":true,"days":true}`) || string(tr.Anchors) != "{}" {
		t.Errorf("trend's visibleOn %s, anchors %s", tr.VisibleOn, tr.Anchors)
	}
	if tr.Extra != nil {
		t.Errorf("trend's extra: %v", tr.Extra)
	}

	long := ds["v2lng0001"]
	if long.Target == nil || *long.Target != 68500 || *long.RR != 3 {
		t.Errorf("long: %+v", long)
	}
	if in := long.Inputs; in == nil || *in.AccountSize != 1000 || *in.LotSize != 1 || *in.Risk != 1 ||
		*in.RiskUnit != "percent" || *in.Leverage != 1 || *in.QtyPrecision != 2 || in.Extra != nil {
		t.Errorf("long's inputs: %+v", long.Inputs)
	}
	if st := long.Style; st == nil || *st.StopColor != "rgba(242,54,69,0.2)" || *st.TargetColor != "rgba(8,153,129,0.2)" {
		t.Errorf("long's style: %+v", long.Style)
	}

	// The drawing with a key this build doesn't know at every level.
	odd := ds["v2unk0001"]
	if odd.Extra["x-unknown"] == nil || odd.Points[0].Extra["x-unknown"] == nil || odd.Style.Extra["x-unknown"] == nil ||
		odd.Inputs.Extra["x-unknown"] == nil {
		t.Errorf("an unknown key went missing: %+v", odd)
	}
	if lv := odd.Style.Levels; len(lv) != 1 || *lv[0].Value != 0.5 || *lv[0].Color != "#ff9800" || !*lv[0].Visible ||
		string(lv[0].Extra["x-unknown"]) != `"level"` {
		t.Errorf("levels: %+v", lv)
	}
	if p := ds["v2pfk0001"]; *p.Type != "pitchfork" || len(p.Points) != 3 {
		t.Errorf("pitchfork: %+v", p)
	}
}

// Values in another type than their field's are kept where they were, at each of schema v2's levels.
func TestStyleKeepsWhatDoesntFit(t *testing.T) {
	const in = `{"drawings":{"S":[{"style":{"width":"2","levels":{}}}]}}`
	s := parse(t, in)
	st := s.Drawings.vals["S"][0].Style
	if st == nil || st.Width != nil || st.Levels != nil || string(st.Extra["width"]) != `"2"` || string(st.Extra["levels"]) != "{}" {
		t.Errorf("style: %+v", st)
	}
	if out := marshal(t, s); !sameJSON(t, out, in) {
		t.Errorf("written as %s", out)
	}
	for _, in := range []string{
		`{"drawings":{"S":[{"style":{"dash":1,"fill":null,"textColor":[],"fontSize":"14","textAlign":0,"stopColor":{},"targetColor":true}}]}}`,
		`{"drawings":{"S":[{"style":{"levels":[1]}}]}}`,
		`{"drawings":{"S":[{"style":{"levels":[{"value":"0.5","color":1,"visible":"yes"}]}}]}}`,
		`{"drawings":{"S":[{"inputs":[],"locked":"yes","hidden":0,"target":"1","anchors":null,"visibleOn":null}]}}`,
		`{"drawings":{"S":[{"inputs":{"accountSize":"1","lotSize":null,"risk":{},"riskUnit":1,"leverage":[],"qtyPrecision":true}}]}}`,
		`{"drawings":{"S":[{"style":null,"inputs":null}]}}`,
	} {
		roundTrip(t, in, []byte(in))
	}
	s = parse(t, `{"drawings":{"S":[{"locked":"yes","target":"1","inputs":[]}]}}`)
	if d := s.Drawings.vals["S"][0]; d.Locked != nil || d.Target != nil || d.Inputs != nil || len(d.Extra) != 3 {
		t.Errorf("drawing: %+v", d)
	}
}

func TestCloneCopiesV2(t *testing.T) {
	s, _ := drawingsV2(t)
	before := marshal(t, s)
	c := s.Clone()
	if !reflect.DeepEqual(s, c) {
		t.Fatal("the clone isn't equal")
	}
	shared(t, "Drawings", reflect.ValueOf(s.Drawings).Elem(), reflect.ValueOf(c.Drawings).Elem())

	ds := c.Drawings.vals["BINANCE:BTCUSDT"]
	var odd, trend, long *Drawing
	for i := range ds {
		switch *ds[i].ID {
		case "v2unk0001":
			odd = &ds[i]
		case "i1k9x2a0":
			trend = &ds[i]
		case "v2lng0001":
			long = &ds[i]
		}
	}
	*odd.Style.Levels[0].Color = "#000000"
	odd.Style.Levels[0].Extra["x-unknown"][1] = '!'
	*odd.Inputs.Risk = 5
	odd.Inputs.Extra["x-unknown"][0] = '2'
	*trend.Style.Width = 4
	*trend.Locked = true
	trend.VisibleOn[1] = ' '
	trend.Anchors[0] = '['
	*long.Target = 1
	*long.Inputs.RiskUnit = "money"
	if got := marshal(t, s); !bytes.Equal(got, before) {
		t.Errorf("a change to the clone reached the original: %s", got)
	}
}

// A drawing in an indicator's pane keeps "pane", the indicator's uid, and is written back to the byte (Task
// D68b).
func TestDrawingKeepsPane(t *testing.T) {
	s, ds := drawingsV2(t)
	d := ds["v2pan0001"]
	if d == nil || d.Pane == nil || *d.Pane != "r1" || d.Extra != nil {
		t.Fatalf("the pane's drawing: %+v", d)
	}
	if c := d.clone(); c.Pane == d.Pane || *c.Pane != "r1" {
		t.Error("clone shares the pane, or lost it")
	}
	if got := marshal(t, s); !sameJSON(t, got, string(read(t, "drawings-v2.json"))) {
		t.Errorf("the fixture doesn't round-trip:\n%s", got)
	}
}

// A pane that isn't a string is kept as it was, in Extra.
func TestAPaneOfAnotherTypeStaysInExtra(t *testing.T) {
	s := parse(t, `{"drawings":{"X":[{"id":"a","type":"trend","pane":3}]}}`)
	ds, _ := s.Drawings.Get("X")
	if ds[0].Pane != nil || string(ds[0].Extra["pane"]) != "3" {
		t.Errorf("the drawing is %+v", ds[0])
	}
	if got := string(marshal(t, s)); !strings.Contains(got, `"pane":3`) && !strings.Contains(got, `"pane": 3`) {
		t.Errorf("written back: %s", got)
	}
}

// A Fib's Trend line check is the style's "trendLine", a typed field: read, written back as it was, copied by
// Clone; a value of another type is kept where it was.
func TestTrendLineIsAStyleField(t *testing.T) {
	const in = `{"drawings":{"S":[{"type":"fib","color":"#808080","style":{"trendLine":false}}]}}`
	s := parse(t, in)
	st := s.Drawings.vals["S"][0].Style
	if st == nil || st.TrendLine == nil || *st.TrendLine || st.Extra != nil {
		t.Fatalf("style: %+v", st)
	}
	if out := marshal(t, s); !sameJSON(t, out, in) {
		t.Errorf("written as %s", out)
	}
	c := s.Clone()
	*c.Drawings.vals["S"][0].Style.TrendLine = true
	if *st.TrendLine {
		t.Error("the clone shares trendLine")
	}
	odd := `{"drawings":{"S":[{"style":{"trendLine":"no"}}]}}`
	if st := parse(t, odd).Drawings.vals["S"][0].Style; st.TrendLine != nil || string(st.Extra["trendLine"]) != `"no"` {
		t.Errorf("a trendLine of text: %+v", st)
	}
	roundTrip(t, odd, []byte(odd))
}
