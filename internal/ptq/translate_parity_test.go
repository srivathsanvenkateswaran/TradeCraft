package ptq

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tradecraft/internal/jsonx"
)

const parityExamples = `{
"ema":{"indicators":{"fast":{"id":"ema","params":{"length":9}},"slow":{"id":"ema","params":{"length":21}}},"entryLong":[{"left":"fast","op":"crossesAbove","right":"slow"}],"exitLong":[{"left":"fast","op":"crossesBelow","right":"slow"}]},
"rsi":{"indicators":{"rsi":{"id":"rsi","params":{"length":14}}},"entryLong":[{"left":"rsi","op":"crossesAbove","right":30}],"exitLong":[{"left":"rsi","op":"crossesAbove","right":55}],"stopLossPct":8},
"st":{"indicators":{"st":{"id":"supertrend","params":{"atrLength":10,"factor":3},"output":"direction"}},"entryLong":[{"left":"st","op":"<","right":0}],"exitLong":[{"left":"st","op":">","right":0}]},
"macd":{"indicators":{"macd":{"id":"macd","params":{}},"trend":{"id":"ema","params":{"length":200}}},"entryLong":[{"left":"macd.macd","op":"crossesAbove","right":"macd.signal"},{"left":"close","op":">","right":"trend"}],"exitLong":[{"left":"macd.macd","op":"crossesBelow","right":"macd.signal"}]},
"bb":{"indicators":{"bb":{"id":"bb","params":{"length":20,"mult":2}}},"entryLong":[{"left":"close","op":"crossesAbove","right":"bb.upper"}],"exitLong":[{"left":"close","op":"crossesBelow","right":"bb.basis"}],"trailingStopPct":10}
}`

// parityCases are [strategy, opts] pairs as JSON: a missing key is undefined.
func parityCases() []string {
	var ex map[string]json.RawMessage
	json.Unmarshal([]byte(parityExamples), &ex)
	var cases []string
	for _, name := range []string{"ema", "rsi", "st", "macd", "bb"} {
		for _, tf := range []string{`"1m"`, `"5m"`, `"15m"`, `"1h"`, `"4h"`, `"1D"`, `"7m"`, `null`, `5`, ``} {
			opts := `{"name":"` + name + `"}`
			if tf != "" {
				opts = `{"tf":` + tf + `,"name":"` + name + `"}`
			}
			cases = append(cases, `{"strategy":`+string(ex[name])+`,"opts":`+opts+`}`)
		}
	}
	ind := `"indicators":{"f":{"id":"ema","params":{"length":"9"}},"s":{"id":"sma"},"m":{"id":"macd","params":{"fast":1}},` +
		`"dc":{"id":"donchian","params":{"length":55}},"x":{"id":"macross","params":{"type":"SMA","slow":50}},"v":{"id":"volume","params":{"maLength":null}},` +
		`"r":{"id":"rsi","params":{"source":"open"}},"b":{"id":"bb","output":"lower"},"a":{"id":"atr","params":{"length":null}},"k":"text","n":null,"u":{"id":"nope"}}`
	rule := func(l, op, r string) string { return `{"left":` + l + `,"op":` + op + `,"right":` + r + `}` }
	for _, s := range []string{
		`{` + ind + `,"entryLong":[` + rule(`"f"`, `">"`, `"s"`) + `,` + rule(`"dc.upper"`, `"crossesAbove"`, `"dc.lower"`) + `,` + rule(`"x.slow"`, `"<="`, `"x"`) + `]}`,
		`{` + ind + `,"entryLong":[` + rule(`"v.ma"`, `">="`, `"v"`) + `,` + rule(`"m.hist"`, `">"`, `"0x10"`) + `,` + rule(`" 12 "`, `"<"`, `"Infinity"`) + `]}`,
		`{` + ind + `,"entryLong":[` + rule(`"r"`, `">"`, `"b"`) + `,` + rule(`"a"`, `">"`, `"k"`) + `,` + rule(`"n"`, `">"`, `"u"`) + `]}`,
		`{` + ind + `,"entryLong":[` + rule(`"dc.basis"`, `"crosses"`, `1`) + `,` + rule(`"hlc3"`, `">"`, `""`) + `,` + rule(`true`, `">"`, `null`) + `,{"op":">"}]}`,
		`{` + ind + `,"entryLong":[` + rule(`"f.value.extra"`, `">"`, `"m."`) + `],"exitLong":[` + rule(`"dc.upper"`, `"crossesBelow"`, `"close"`) + `],"exitMatch":"any"}`,
		`{` + ind + `,"entryShort":[` + rule(`"f"`, `">"`, `"s"`) + `],"exitShort":[` + rule(`"f"`, `"<"`, `"s"`) + `],"maxBarsInTrade":"10","spreadPct":0.1,"takeProfitPct":5}`,
		`{` + ind + `,"entryLong":[` + rule(`"f"`, `">"`, `"s"`) + `],"entryShort":[` + rule(`"f"`, `"<"`, `"s"`) + `],"maxBarsInTrade":2.5}`,
		`{` + ind + `,"entryLong":[` + rule(`"f"`, `">"`, `"s"`) + `],"maxBarsInTrade":7}`,
		`{` + ind + `,"entryLong":[` + rule(`"f"`, `">"`, `"s"`) + `],"maxBarsInTrade":-3}`,
		`{` + ind + `,"entryLong":[` + rule(`"f"`, `">"`, `"s"`) + `],"maxBarsInTrade":[12]}`,
		`{"entryLong":null}`,
		`{"entryLong":[],"entryShort":null}`,
		`{"entryLong":[null]}`,
		`{"entryLong":"abc"}`,
		`{"entryLong":[` + rule(`"a"`, `">"`, `1`) + `],"indicators":null}`,
		`{"entryLong":[` + rule(`"a"`, `">"`, `1`) + `],"exitLong":5}`,
		`"just text"`,
		`null`,
		`[1,2]`,
	} {
		for _, opts := range []string{`{"tf":"1h"}`, `{"tf":"15m","name":"` + strings.Repeat("Long name é ", 10) + `"}`, `{"tf":"5m","name":0}`, `{"tf":"1D","name":"名前😀名前"}`} {
			cases = append(cases, `{"strategy":`+s+`,"opts":`+opts+`}`)
		}
	}
	cases = append(cases, `{"opts":{"tf":"1h"}}`)
	return cases
}

// TestTranslateParityWithJS runs quant-terminal/lib/ptq.js's translate under node on the same
// strategies and compares manifests (id aside), problems, notes and thrown errors.
func TestTranslateParityWithJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	lib, _ := filepath.Abs(filepath.Join("..", "..", "quant-terminal", "lib", "ptq.js"))
	if _, err := os.Stat(lib); err != nil {
		t.Skip("quant-terminal is not here")
	}
	cases := parityCases()
	dir := t.TempDir()
	in := filepath.Join(dir, "cases.json")
	b, _ := json.Marshal(cases)
	os.WriteFile(in, b, 0o644)
	script := filepath.Join(dir, "translate.mjs")
	os.WriteFile(script, []byte(`
import fs from "node:fs";
const { translate } = await import(process.argv[2]);
const cases = JSON.parse(fs.readFileSync(process.argv[3], "utf8")).map((c) => JSON.parse(c));
console.log(JSON.stringify(cases.map((c) => {
  try {
    const r = translate(c.strategy, c.opts);
    r.manifest.id = "X";
    return JSON.stringify({ manifest: r.manifest, problems: r.problems, notes: r.notes });
  } catch (e) {
    return JSON.stringify({ error: e.message });
  }
})));
`), 0o644)
	out, err := exec.Command(node, script, lib, in).Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var want []string
	if err := json.Unmarshal(out, &want); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d cases", len(cases))
	// The reference names strategies "Quant Terminal: ..."; compare with that prefix.
	defer func(p string) { NamePrefix = p }(NamePrefix)
	NamePrefix = "Quant Terminal: "
	for i, c := range cases {
		var m map[string]any
		json.Unmarshal([]byte(c), &m)
		strategy, ok := m["strategy"]
		if !ok {
			strategy = undefined
		}
		opts := m["opts"].(map[string]any)
		arg := func(k string) any {
			if v, ok := opts[k]; ok {
				return v
			}
			return undefined
		}
		var got []byte
		if tr, err := translate(strategy, arg("tf"), arg("name")); err != nil {
			got, _ = jsonx.Marshal(map[string]string{"error": err.Error()})
		} else {
			tr.Manifest.ID = "X"
			got, _ = jsonx.Marshal(struct {
				Manifest Manifest `json:"manifest"`
				Problems []string `json:"problems"`
				Notes    []string `json:"notes"`
			}{tr.Manifest, tr.Problems, tr.Notes})
		}
		w := want[i]
		if string(got) != w {
			t.Errorf("case %s\ngo   %s\nnode %s", c, got, w)
		}
	}
}
