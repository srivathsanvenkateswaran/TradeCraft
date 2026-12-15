package ta

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tradecraft/internal/series"
)

// TestParityWithJS runs the JS engine (quant-terminal/public/lib/indicators.js) under node and the Go one
// on the same bars, params and interval, and compares every key of every result: series to 1e-9 relative, and
// markers, colours, bar colours, breaks and profile settings exactly. It covers every built-in on eight
// bar sets (the generated daily bars, 15-minute, hourly, weekly, flat bars with zero volume, the trial bars, a price
// that falls from ten million to 3, one that stands still for a while) with defaults, then sweeps each input on three of them. It also checks the metadata (inputs, outputs,
// levels and flags) of every built-in, and the GET /api/indicators bytes. Skipped when node isn't installed.
//
// The page has a copy of that file, and of the others the two apps share. They are one text: a formula changed in
// either copy alone fails here too.
func TestParityWithJS(t *testing.T) {
	for _, name := range []string{"indicators.js", "series.js", "backtest.js"} {
		page, err := os.ReadFile(filepath.Join(refDir, "..", "web", "lib", name))
		if err != nil {
			t.Fatal(err)
		}
		if old, err := os.ReadFile(filepath.Join(refDir, "public", "lib", name)); err != nil || !bytes.Equal(page, old) {
			t.Errorf("web/lib/%s and quant-terminal/public/lib/%s aren't the same (%v): the second is compared with Go, the first is what the page runs", name, name, err)
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	lib, _ := filepath.Abs(filepath.Join(refDir, "public", "lib", "indicators.js"))
	if _, err := os.Stat(lib); err != nil {
		t.Skip("quant-terminal is not here")
	}

	monday := int64(1767571200) // 2026-01-05 00:00 UTC
	sets := map[string][]series.Candle{
		"btc":   btc(t),
		"m15":   synthBars(2000, monday, 900, 1, 0, 0),
		"h1":    synthBars(900, monday, 3600, 2, 0, 0),
		"w1":    synthBars(260, monday-260*7*86400, 7*86400, 3, 0, 0),
		"flat":  synthBars(400, monday, 86400, 4, 7, 5),
		"trial": TrialBars(300),
		"fall":  fallBars(),
		"halt":  degenerateSets()["a halt"],
	}

	type tcase struct {
		ID     string         `json:"id"`
		Set    string         `json:"set"`
		Params map[string]any `json:"params"`
		Step   int64          `json:"step,omitempty"`
		Symbol string         `json:"-"`
		Days   []TradeDay     `json:"days,omitempty"` // what the server sends the page with the bars
	}
	var cases []tcase
	builtinDefs := All()[:builtinCount]
	for _, d := range builtinDefs {
		for _, s := range []string{"btc", "m15", "h1", "w1", "flat", "trial", "fall", "halt"} {
			cases = append(cases, tcase{ID: d.ID, Set: s, Params: map[string]any{}})
		}
		for _, s := range []string{"btc", "m15", "flat"} {
			bars := sets[s]
			for _, in := range d.Inputs {
				var vals []any
				switch in.Type {
				case "int":
					vals = []any{-1, 0, 1, 2, 3, 7, 33, 5000}
				case "float":
					vals = []any{-1, 0, 0.5, 1.7, 13}
				case "select":
					for _, o := range in.Options {
						vals = append(vals, o)
					}
				case "source":
					for _, f := range priceFields {
						vals = append(vals, f)
					}
				case "time":
					mid := bars[len(bars)/3].Time
					vals = []any{mid, mid + 1, 1, bars[len(bars)-1].Time + 86400}
				}
				for _, v := range vals {
					cases = append(cases, tcase{ID: d.ID, Set: s, Params: map[string]any{in.Key: v}})
				}
			}
		}
	}

	// Those that go by the interval, told one that isn't the bars' own, and on Renko bars.
	sets["renko"], _ = series.Renko(sets["h1"], 0)
	for _, id := range []string{"hv", "pivots"} {
		for _, s := range []string{"h1", "w1", "renko"} {
			for _, step := range []int64{0, 60, 900, 3600, 86400, 604800} {
				cases = append(cases, tcase{ID: id, Set: s, Params: map[string]any{}, Step: step})
			}
		}
	}

	// Those that begin anew with a trading day, on each exchange's bars and on Renko bars made from them.
	perDay := []tcase{}
	for _, id := range []string{"vwap", "twap", "pivots", "pdhl"} {
		d, _ := Get(id)
		for _, in := range d.Inputs {
			if in.Type == "select" && in.Key != "type" {
				for _, o := range in.Options {
					perDay = append(perDay, tcase{ID: id, Params: map[string]any{in.Key: o}})
				}
			}
		}
	}
	for _, m := range markets {
		for _, tf := range []string{"1m", "15m", "1h", "4h", "1D"} {
			step := series.MustParseTf(tf).Seconds
			bars := m.bars(t, tf)
			renko, _ := series.Renko(bars, 0)
			for set, bars := range map[string][]series.Candle{m.symbol + tf: bars, m.symbol + tf + "renko": renko, m.symbol + tf + "part": bars[len(bars)/7:]} {
				sets[set] = bars
				for _, c := range perDay {
					c.Set, c.Symbol, c.Step = set, m.symbol, step
					c.Days = TradeDays(bars, On{Symbol: m.symbol, Tf: tf})
					cases = append(cases, c)
				}
			}
		}
	}

	dir := t.TempDir()
	in, _ := json.Marshal(map[string]any{"barSets": sets, "cases": cases})
	inFile, outFile := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.json")
	if err := os.WriteFile(inFile, in, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, filepath.Join("testdata", "jsdump.mjs"), lib, inFile, outFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	var js struct {
		Meta    []map[string]any `json:"meta"`
		API     string           `json:"api"`
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(raw, &js); err != nil {
		t.Fatal(err)
	}

	// Metadata: every built-in's definition minus calc, JSON-equal to the JS one.
	if len(js.Meta) != len(builtinDefs) {
		t.Errorf("JS has %d built-ins, Go %d", len(js.Meta), len(builtinDefs))
	}
	for i := 0; i < len(js.Meta) && i < len(builtinDefs); i++ {
		g, w := normJSON(builtinDefs[i]), normJSON(js.Meta[i])
		if !reflect.DeepEqual(g, w) {
			gb, _ := json.Marshal(g)
			wb, _ := json.Marshal(w)
			t.Errorf("metadata of %s differs\n go: %s\n js: %s", builtinDefs[i].ID, gb, wb)
		}
	}

	// GET /api/indicators: the same bytes server.js sends for the built-ins.
	if api, _ := json.Marshal(Summaries()[:builtinCount]); string(api) != js.API {
		t.Errorf("GET /api/indicators differs from server.js\n go: %.400s\n js: %.400s", api, js.API)
	}

	var compared, exact, failures int
	worst := map[string]float64{}
	for k, c := range cases {
		want := js.Results[k]
		name := fmt.Sprintf("%s/%s%v", c.ID, c.Set, c.Params)
		got, err := ComputeOn(c.ID, sets[c.Set], c.Params, On{Symbol: c.Symbol, Step: c.Step})
		if msg, threw := want["error"]; threw {
			if err == nil {
				t.Errorf("%s: JS throws %q, Go doesn't", name, msg)
				failures++
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: Go fails: %v", name, err)
			failures++
			continue
		}
		g := got.Raw()
		var gk, wk []string
		for k := range g {
			gk = append(gk, k)
		}
		for k := range want {
			wk = append(wk, k)
		}
		sort.Strings(gk)
		sort.Strings(wk)
		if !reflect.DeepEqual(gk, wk) {
			t.Errorf("%s: keys %v, JS %v", name, gk, wk)
			failures++
			continue
		}
		for key, wv := range want {
			if s, isSeries := got.Series[key]; isSeries {
				wl, _ := wv.([]any)
				if len(wl) != len(s) {
					t.Errorf("%s.%s: %d values, JS %d", name, key, len(s), len(wl))
					failures++
					continue
				}
				for i, x := range wl {
					w := jsNumber(x)
					compared++
					switch {
					case s[i] == w || (math.IsNaN(s[i]) && math.IsNaN(w)): // JSON.stringify writes -0 as 0
						exact++
					case math.IsNaN(s[i]) || math.IsNaN(w) || math.IsInf(w, 0) || math.IsInf(s[i], 0) || !near(s[i], w, 1e-9):
						if failures < 40 {
							t.Errorf("%s.%s[%d] = %v, JS %v", name, key, i, s[i], w)
						}
						failures++
					default:
						d := math.Abs(s[i]-w) / math.Max(1, math.Abs(w))
						worst[c.ID] = math.Max(worst[c.ID], d)
					}
				}
				continue
			}
			if gv, wn := normJSON(g[key]), normJSON(wv); !reflect.DeepEqual(gv, wn) {
				gb, _ := json.Marshal(gv)
				wb, _ := json.Marshal(wn)
				t.Errorf("%s.%s differs\n go: %.300s\n js: %.300s", name, key, gb, wb)
				failures++
			}
		}
	}
	var ids []string
	for id := range worst {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var notes []string
	for _, id := range ids {
		notes = append(notes, fmt.Sprintf("%s %.1e", id, worst[id]))
	}
	t.Logf("%d cases, %d values compared, %d bit-identical (%.4f%%); not bit-identical, largest relative difference: %s",
		len(cases), compared, exact, 100*float64(exact)/float64(max(compared, 1)), strings.Join(notes, ", "))
}

// jsNumber reads a number jsdump.mjs wrote: a JSON number, null, or "NaN"/"Infinity"/"-Infinity"/"undefined".
func jsNumber(x any) float64 {
	switch v := x.(type) {
	case float64:
		return v
	case string:
		switch v {
		case "Infinity":
			return math.Inf(1)
		case "-Infinity":
			return math.Inf(-1)
		}
	}
	return math.NaN()
}

// normJSON round-trips v through JSON, so Go and JS values compare as plain JSON.
func normJSON(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("unmarshalable: %v", err)
	}
	var out any
	json.Unmarshal(b, &out)
	return out
}
