package alerts_test

import (
	"fmt"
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

func TestAnAlertsIndicatorsAreToldItsSymbolAndInterval(t *testing.T) {
	m := setup(t)
	id := stepProbe(t)
	for tf, step := range map[string]int{"1h": 3600, "1W": 604800} {
		a := add(t, m, fmt.Sprintf(`{"symbol":"US:AAPL","tf":%q,"indicators":{"s":{"id":%q}},"conditions":[{"left":"s","op":">","right":%d},{"left":"s","op":"<","right":%d},{"left":"s.symbol","op":">","right":6}]}`, tf, id, step-1, step+1))
		evaluate(t, m)
		if len(firedFor(m, a)) != 1 {
			t.Errorf("%s: the alert didn't fire", tf)
		}
	}
}
