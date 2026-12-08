package series_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/series"
)

// row is one bar, point or column as series.js returns it. Keys a function doesn't write
// are missing.
type row map[string]any

func candleRows(bars []series.Candle, volume bool, sizeKey string, size float64) []row {
	out := make([]row, len(bars))
	for i, b := range bars {
		out[i] = row{"time": float64(b.Time), "open": b.Open, "high": b.High, "low": b.Low, "close": b.Close}
		if volume {
			out[i]["volume"] = b.Volume
		} else if b.Volume != 0 {
			out[i]["volume"] = b.Volume // reported as a key JS doesn't have
		}
		if sizeKey != "" {
			out[i][sizeKey] = size
		}
	}
	return out
}

// runGo calls the Go port of a series.js function, with the JS default for each missing
// argument, and gives its result the shape of the JS one.
func runGo(t *testing.T, fn string, bars []series.Candle, args []float64) []row {
	t.Helper()
	arg := func(i int, def float64) float64 {
		if i < len(args) {
			return args[i]
		}
		return def
	}
	switch fn {
	case "heikinAshi":
		return candleRows(series.HeikinAshi(bars), true, "", 0)
	case "renko":
		out, box := series.Renko(bars, arg(0, 0))
		return candleRows(out, false, "box", box)
	case "lineBreak":
		return candleRows(series.LineBreak(bars, int(arg(0, 3))), false, "", 0)
	case "rangeBars":
		out, size := series.RangeBars(bars, arg(0, 0))
		return candleRows(out, true, "range", size)
	case "kagi":
		pts, size := series.Kagi(bars, arg(0, 0))
		out := make([]row, len(pts))
		for i, p := range pts {
			color := "#f23645"
			if p.Yang {
				color = "#089981"
			}
			out[i] = row{"time": float64(p.Time), "open": p.Value, "high": p.Value, "low": p.Value, "close": p.Value,
				"color": color, "reversal": size}
		}
		return out
	case "pointFigure":
		cols, box := series.PointFigure(bars, arg(0, 0), int(arg(1, 3)))
		out := candleRows(series.PFCandles(cols), false, "box", box)
		for i, c := range cols {
			dir := -1.0
			if c.Up {
				dir = 1
			}
			out[i]["dir"], out[i]["boxes"] = dir, float64(c.Boxes)
			if c.Lo != out[i]["low"] || c.Hi != out[i]["high"] {
				t.Errorf("column %d spans %v-%v, its candle %v-%v", i, c.Lo, c.Hi, out[i]["low"], out[i]["high"])
			}
		}
		return out
	}
	t.Fatalf("no Go port of %s", fn)
	return nil
}

// sameValue compares with ==, and NaN with NaN. seriesdump.mjs writes non-finite numbers as
// strings.
func sameValue(got, js any) bool {
	if g, ok := got.(float64); ok {
		switch js {
		case "NaN":
			return math.IsNaN(g)
		case "Infinity":
			return math.IsInf(g, 1)
		case "-Infinity":
			return math.IsInf(g, -1)
		}
	}
	return got == js
}

func diffRow(got, js row) string {
	for k, w := range js {
		if g, ok := got[k]; !ok || !sameValue(g, w) {
			return fmt.Sprintf("%s = %v, JS %v", k, g, w)
		}
	}
	for k, g := range got {
		if _, ok := js[k]; !ok {
			return fmt.Sprintf("%s = %v, JS has none", k, g)
		}
	}
	return ""
}

// TestTransformsMatchSeriesJS runs the transforms of web/lib/series.js under node and the Go
// ports on the same bars, and compares every field of every bar exactly. Skipped when node
// isn't installed.
func TestTransformsMatchSeriesJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	lib, err := filepath.Abs(filepath.Join("..", "..", "web", "lib", "series.js"))
	if err != nil {
		t.Fatal(err)
	}
	btc, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}

	flat := make([]series.Candle, 400)
	for i := range flat {
		flat[i] = series.Candle{Time: int64(i * 3600), Open: 100, High: 100, Low: 100, Close: 100, Volume: 1}
	}
	gap := append([]series.Candle(nil), btc[:300]...)
	for i := 150; i < len(gap); i++ {
		b := &gap[i]
		b.Open, b.High, b.Low, b.Close = b.Open*0.7, b.High*0.7, b.Low*0.7, b.Close*0.7
	}
	zerovol := append([]series.Candle(nil), btc[1000:1500]...)
	for i := range zerovol {
		zerovol[i].Volume = 0
	}
	sets := map[string][]series.Candle{
		"btc":     btc,
		"btc3k":   btc[len(btc)-3000:],
		"flat":    flat,
		"gap":     gap,
		"zerovol": zerovol,
		"short1":  btc[:1],
		"short2":  btc[:2],
	}

	type tcase struct {
		Fn   string    `json:"fn"`
		Set  string    `json:"set"`
		Args []float64 `json:"args"`
	}
	var cases []tcase
	for _, set := range []string{"btc", "btc3k", "flat", "gap", "zerovol", "short1", "short2"} {
		for _, c := range []tcase{
			{Fn: "heikinAshi", Args: []float64{}},
			{Fn: "renko", Args: []float64{}},
			{Fn: "renko", Args: []float64{250}},
			{Fn: "renko", Args: []float64{1000}},
			{Fn: "lineBreak", Args: []float64{}},
			{Fn: "lineBreak", Args: []float64{2}},
			{Fn: "lineBreak", Args: []float64{3}},
			{Fn: "lineBreak", Args: []float64{5}},
			{Fn: "rangeBars", Args: []float64{}},
			{Fn: "rangeBars", Args: []float64{500}},
			{Fn: "kagi", Args: []float64{}},
			{Fn: "kagi", Args: []float64{800}},
			{Fn: "pointFigure", Args: []float64{}},
			{Fn: "pointFigure", Args: []float64{500, 3}},
			{Fn: "pointFigure", Args: []float64{500, 1}},
			{Fn: "pointFigure", Args: []float64{0, 2}},
		} {
			c.Set = set
			cases = append(cases, c)
		}
	}
	// slice(-0) is the whole array in JS, and slice(-(-1)) drops the first line.
	cases = append(cases, tcase{"lineBreak", "btc3k", []float64{0}}, tcase{"lineBreak", "btc3k", []float64{-1}})

	in, err := json.Marshal(map[string]any{"barSets": sets, "cases": cases})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	inFile, outFile := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.json")
	if err := os.WriteFile(inFile, in, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, filepath.Join("testdata", "seriesdump.mjs"), lib, inFile, outFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	var js [][]row
	if err := json.Unmarshal(raw, &js); err != nil {
		t.Fatal(err)
	}
	if len(js) != len(cases) {
		t.Fatalf("%d results for %d cases", len(js), len(cases))
	}

	rows, largest := 0, 0
	for i, c := range cases {
		name := fmt.Sprintf("%s(%s, %v)", c.Fn, c.Set, c.Args)
		got, want := runGo(t, c.Fn, sets[c.Set], c.Args), js[i]
		if c.Set == "btc" && len(want) < 100 {
			t.Errorf("%s: only %d rows, too few to compare anything", name, len(want))
		}
		largest = max(largest, len(want))
		if len(got) != len(want) {
			t.Errorf("%s: %d rows, JS %d", name, len(got), len(want))
		}
		for j := 0; j < min(len(got), len(want)); j++ {
			if d := diffRow(got[j], want[j]); d != "" {
				t.Errorf("%s row %d: %s", name, j, d) // the first difference is enough
				break
			}
			rows++
		}
	}
	// series.js has no cap, so a case near it would stop comparing like with like.
	if largest > series.MaxStepBars/10 {
		t.Errorf("the largest case has %d rows, too close to the cap of %d", largest, series.MaxStepBars)
	}
	t.Logf("%d cases, %d rows identical, the largest case %d", len(cases), rows, largest)
}
