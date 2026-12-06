package marketinfo

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var dateStrings = []string{
	"Sun, 06 Dec 2026 10:40:00 +0000",
	"Sat, 05 Dec 2026 17:01:02 +0000",
	"Sat, 5 Dec 2026 17:01:02 GMT",
	"Sat, 05 Dec 2026 17:01:02 EST",
	"Sat, 05 Dec 2026 17:01:02 PDT",
	"Sat, 05 Dec 2026 17:01:02 -0500",
	"Sat, 05 Dec 2026 17:01:02 +05:30",
	"Sat, 05 Dec 2026 17:01 +0100",
	"05 Dec 2026 17:01:02 Z",
	"Dec 6, 2026",
	"Dec 6, 2026 3:04 PM",
	"Dec 6, 2026 12:30 am",
	"December 6, 2026",
	"Dec 6",
	"6 Dec 26",
	"6 Dec 76",
	"12/6/2026",
	"12/6/2026 15:04:05.123",
	"2026/12/06",
	"2026-12-06",
	"2026-12",
	"2026",
	"2026-12-06T10:40:00Z",
	"2026-12-06T10:40:00.5+01:00",
	"2026-12-06T10:40:00.123456-0330",
	"2026-12-06T10:40",
	"2026-12-06T24:00:00Z",
	"2026-12-06T24:01:00Z",
	"2026-12-06 10:40:00",
	"2026-12-06 10:40:00 GMT+0200",
	"+002026-12-06T00:00:00Z",
	"-000000-01-01T00:00:00Z",
	"Thu Jan 01 1970 00:00:00 GMT+0000 (Coordinated Universal Time)",
	"Thu, 01 Jan 1970 00:00:00 GMT",
	"Mon, 30 Feb 2026 10:00:00 +0000",
	"Mon, 31 Apr 2026 10:00:00 +0000",
	"Tue, 13 Mon 2026",
	"",
	"undefined",
	"null",
	"not a date",
	"2026-13-01",
	"10:40 Dec 6 2026",
	"Dec 6 2026 10:40:00.",
	"Dec 6 2026 10.40",
	"Sat, 05 Dec 2026 25:00:00 +0000",
	"Sat 05 Dec 2026 10:00:00 UTC+3",
	"   Dec 6 2026   ",
	"Dec-6-2026",
	"6-Dec-2026",
	"Saturday, December 5, 2026 at 10:00",
	"2026-12-06T10:40:00+24:00",
	"999999999-01-01",
	"Dec 6 1000000",
}

var fixedNums = []float64{0, -0.0, 1.005, 1.125, 2.5, -2.5, 0.045, 41.383786864, 44.600406602, 4.195492514,
	-10.95669, -76.1498, 1e21, 1.5e-7, -0.001, 123456789.125, 0.000001, 99.995, 1.45, 8.345}

var localeNums = []float64{69.96, 0.000012345678, 1234567.89, 293.31, 1.0000005, 2.0000045, 99999.95, 999999.5,
	0.1 + 0.2, 1e21, 123456789, 1.152921504606847e18, 0.5, 591573675.7, 637554667.4, 21000000, -1234.5, 0.000001}

// TestJSParity checks Date.parse, toFixed and toLocaleString against node, when it's installed.
func TestJSParity(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "js.mjs")
	os.WriteFile(script, []byte(`
const [dates, fixed, loc] = JSON.parse(process.argv[2]);
const out = {
  dates: dates.map((s) => { const v = Date.parse(s); return Number.isNaN(v) ? "NaN" : v; }),
  fixed: fixed.map((x) => [x.toFixed(0), x.toFixed(1), x.toFixed(2)]),
  loc: loc.map((x) => [x.toLocaleString("en-US", { maximumSignificantDigits: 6 }), Math.round(x).toLocaleString("en-US")]),
  round: [-0.4, -0.5, -2.5, 2.5, 0.49999999999999994, -0].map((x) => Math.round(x).toLocaleString("en-US")),
};
console.log(JSON.stringify(out));
`), 0o644)
	in, _ := json.Marshal([]any{dateStrings, fixedNums, localeNums})
	b, err := exec.Command(node, script, string(in)).Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var want struct {
		Dates []any
		Fixed [][3]string
		Loc   [][2]string
		Round []string
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	for i, s := range dateStrings {
		got := DateParse(s)
		w := want.Dates[i]
		if f, ok := w.(float64); ok {
			if got != f {
				t.Errorf("Date.parse(%q) = %v, node says %v", s, got, f)
			}
		} else if !math.IsNaN(got) {
			t.Errorf("Date.parse(%q) = %v, node says NaN", s, got)
		}
	}
	for i, x := range fixedNums {
		for d := 0; d < 3; d++ {
			if got := toFixed(x, d); got != want.Fixed[i][d] {
				t.Errorf("(%v).toFixed(%d) = %s, node says %s", x, d, got, want.Fixed[i][d])
			}
		}
	}
	for i, x := range localeNums {
		if got := locale(x, 6); got != want.Loc[i][0] {
			t.Errorf("(%v).toLocaleString 6 digits = %s, node says %s", x, got, want.Loc[i][0])
		}
		if got := locale(jsRound(x), 0); got != want.Loc[i][1] {
			t.Errorf("Math.round(%v).toLocaleString = %s, node says %s", x, got, want.Loc[i][1])
		}
	}
	for i, x := range []float64{-0.4, -0.5, -2.5, 2.5, 0.49999999999999994, math.Copysign(0, -1)} {
		if got := locale(jsRound(x), 0); got != want.Round[i] {
			t.Errorf("Math.round(%v) = %s, node says %s", x, got, want.Round[i])
		}
	}
}

func TestNumberAndParseFloat(t *testing.T) {
	nan := math.NaN()
	for s, want := range map[string]float64{
		"": 0, " 3 ": 3, "2.5": 2.5, "0x10": 16, "1e1": 10, "Infinity": math.Inf(1), "-Infinity": math.Inf(-1),
		"abc": nan, "1.": 1, ".5": 0.5, ".": nan, "1_0": nan, "0b101": 5, "-0x10": nan, "\u00a07\ufeff": 7,
	} {
		if got := Number(s); got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("Number(%q) = %v, want %v", s, got, want)
		}
	}
	for s, want := range map[string]float64{
		"13265481700": 13265481700, "1.5abc": 1.5, "-.5e1x": -5, "abc": nan, "1e": 1, "  42": 42, "0x10": 0, "Infinityx": math.Inf(1),
	} {
		if got := parseFloat(s); got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("parseFloat(%q) = %v, want %v", s, got, want)
		}
	}
	for in, want := range map[string]string{`"$13,265,481,700"`: "13265481700", `"N/A"`: "null", `""`: "null", `null`: "null", `"-1.2 %"`: "-1.2", `5`: "5"} {
		v, _ := parseJSON([]byte(in))
		got := "null"
		if n := num(v); n != nil {
			b, _ := json.Marshal(*n)
			got = string(b)
		}
		if got != want {
			t.Errorf("num(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestParseJSONKeepsJavaScriptOrder(t *testing.T) {
	v, err := parseJSON([]byte(`{"b":1,"2":"two","a":[1,null,{"z":true,"y":1e400}],"10":0,"b":-0,"x":1.50}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if string(b) != `{"2":"two","10":0,"b":0,"a":[1,null,{"z":true,"y":null}],"x":1.5}` {
		t.Fatal(string(b))
	}
	if _, err := parseJSON([]byte(`{} x`)); err == nil {
		t.Fatal("trailing text should fail")
	}
}
