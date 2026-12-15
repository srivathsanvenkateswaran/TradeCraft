package quant_test

import (
	"testing"

	"tradecraft/internal/quant"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// The strategy's indicators are told the symbol and the interval in every one of the checks' runs.
func TestTheChecksSayTheSymbol(t *testing.T) {
	seen := map[ta.On]int{}
	const id = "custom:on-probe"
	_, err := ta.RegisterSpec(map[string]any{"id": id, "name": "On", "outputs": []any{map[string]any{"key": "value"}},
		"calc": ta.RawCalcFunc(func(bars []series.Candle, p ta.Params) (any, error) {
			seen[p.On()]++
			v := make([]any, len(bars))
			for i := range v {
				v[i] = float64(i % 2)
			}
			return map[string]any{"value": v}, nil
		})})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ta.Unregister(id) })
	clear(seen) // registering tries it out
	bars := make([]series.Candle, 400)
	for i := range bars {
		p := 100 + float64(i*i%17)
		bars[i] = series.Candle{Time: int64(i) * 3600, Open: p, High: p + 1, Low: p - 1, Close: p, Volume: 1}
	}
	rule := func(op string) []any { return []any{map[string]any{"left": "s", "op": op, "right": 0.5}} }
	s := map[string]any{"indicators": map[string]any{"s": map[string]any{"id": id}}, "entryLong": rule(">"), "exitLong": rule("<")}
	if _, err := quant.QuantChecks(bars, s, quant.Options{MCRuns: 10, Symbol: "CME:NQ1!", Tf: "1h"}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[ta.On{Symbol: "CME:NQ1!", Tf: "1h"}] == 0 {
		t.Errorf("told %v", seen)
	}
}
