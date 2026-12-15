package server_test

import (
	"strings"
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

func TestTheRoutesSayTheSymbolAndTheInterval(t *testing.T) {
	_, do := testServer(t)
	id := stepProbe(t)
	if st, b := do("POST", "/api/scan", `{"symbols":["BTCUSDT"],"tf":"1W","indicators":{"s":{"id":"`+id+`"}},"rules":[{"left":"s","op":"<","right":604801},{"left":"s","op":">","right":604799},{"left":"s.symbol","op":">","right":14},{"left":"s.symbol","op":"<","right":16}]}`); st != 200 || !strings.Contains(string(b), `[true,true,true,true]`) {
		t.Errorf("scan: %d %s", st, b)
	}
	if st, b := do("POST", "/api/backtest", `{"symbol":"BTCUSDT","tf":"1W","quantChecks":true,"strategy":{"indicators":{"s":{"id":"`+id+`"}},"entryLong":[{"left":"s","op":">","right":604799},{"left":"s.symbol","op":">","right":14}],"exitLong":[{"left":"close","op":"<","right":0}]}}`); st != 200 || !strings.Contains(string(b), `"entryTime"`) {
		t.Errorf("backtest: %d %.300s", st, b)
	}
	bars := `"bars":[[1700000000,1,2,1,2,5]]`
	for body, want := range map[string]string{`,"symbol":"US:AAPL","tf":"4h"`: `"symbol":[7],"value":[14400]`, ``: `"symbol":[0],"value":[0]`} {
		if st, b := do("POST", "/api/indicators/compute", `{"id":"`+id+`","params":{}`+body+`,`+bars+`}`); st != 200 || !strings.Contains(string(b), want) {
			t.Errorf("compute %s: %d %s", body, st, b)
		}
	}
}
