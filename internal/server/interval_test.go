package server_test

import (
	"strings"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// stepProbe registers an indicator whose value is the interval it was told, in seconds, and returns its id.
func stepProbe(t *testing.T) string {
	t.Helper()
	const id = "custom:step-probe"
	_, err := ta.RegisterSpec(map[string]any{"id": id, "name": "Step", "outputs": []any{map[string]any{"key": "value"}},
		"calc": ta.RawCalcFunc(func(bars []series.Candle, p ta.Params) (any, error) {
			v := make([]any, len(bars))
			for i := range v {
				v[i] = float64(p.Step())
			}
			return map[string]any{"value": v}, nil
		})})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ta.Unregister(id) })
	return id
}

func TestTheRoutesSayTheInterval(t *testing.T) {
	_, do := testServer(t)
	id := stepProbe(t)
	if st, b := do("POST", "/api/scan", `{"symbols":["BTCUSDT"],"tf":"1W","indicators":{"s":{"id":"`+id+`"}},"rules":[{"left":"s","op":"<","right":604801},{"left":"s","op":">","right":604799}]}`); st != 200 || !strings.Contains(string(b), `,true]`) {
		t.Errorf("scan: %d %s", st, b)
	}
	if st, b := do("POST", "/api/backtest", `{"symbol":"BTCUSDT","tf":"1W","quantChecks":true,"strategy":{"indicators":{"s":{"id":"`+id+`"}},"entryLong":[{"left":"s","op":">","right":604799}],"exitLong":[{"left":"close","op":"<","right":0}]}}`); st != 200 || !strings.Contains(string(b), `"entryTime"`) {
		t.Errorf("backtest: %d %.300s", st, b)
	}
	bars := `"bars":[[1700000000,1,2,1,2,5]]`
	for body, want := range map[string]string{`,"tf":"4h"`: "14400", ``: "0"} {
		if st, b := do("POST", "/api/indicators/compute", `{"id":"`+id+`","params":{}`+body+`,`+bars+`}`); st != 200 || !strings.Contains(string(b), `"value":[`+want+`]`) {
			t.Errorf("compute %s: %d %s", body, st, b)
		}
	}
}
