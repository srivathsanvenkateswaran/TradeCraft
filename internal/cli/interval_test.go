package cli

import (
	"encoding/json"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// stepProbe registers an indicator whose value is the interval it was told, in seconds, and whose symbol is the
// length of the symbol it was told, and returns its id.
func stepProbe(t *testing.T) string {
	t.Helper()
	const id = "custom:step-probe"
	_, err := ta.RegisterSpec(map[string]any{"id": id, "name": "Step", "outputs": []any{map[string]any{"key": "value"}, map[string]any{"key": "symbol"}},
		"calc": ta.RawCalcFunc(func(bars []series.Candle, p ta.Params) (any, error) {
			v, n := make([]any, len(bars)), make([]any, len(bars))
			for i := range v {
				v[i], n[i] = float64(p.Step()), float64(len(p.On().Symbol))
			}
			return map[string]any{"value": v, "symbol": n}, nil
		})})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ta.Unregister(id) })
	return id
}

func TestComputeSaysTheSymbolAndTheInterval(t *testing.T) {
	id := stepProbe(t)
	for tf, want := range map[string]float64{"1D": 86400, "1W": 604800} {
		out, errOut, code := run(t, "", "compute", id, "btc", "--tf", tf, "--last", "1", "--json")
		var c Computed
		if err := json.Unmarshal([]byte(out), &c); code != 0 || err != nil || len(c.Rows) != 1 || c.Rows[0][2] != want || c.Rows[0][3] != 15.0 {
			t.Errorf("%s: %d %s %s", tf, code, out, errOut)
		}
	}
}
