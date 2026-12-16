package backtest

import (
	"errors"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// An indicator the registry doesn't have is asked of Options.Compute when there is one: a page's custom
// indicators, which its server computes. The registry's own are computed as without it, so the numbers of
// a strategy on built-in indicators are the same with the hook and without.
func TestComputeHookIsAskedForWhatTheRegistryDoesntHave(t *testing.T) {
	bars := make([]series.Candle, 300)
	for i := range bars {
		p := 100 + float64(i%40)
		bars[i] = series.Candle{Time: int64(3600 * i), Open: p, High: p + 1, Low: p - 1, Close: p + 0.5, Volume: 1}
	}
	strat, err := Decode([]byte(`{"indicators":{"sig":{"id":"custom:mine","params":{"n":3}},"fast":{"id":"ema","params":{"length":5}}},` +
		`"entryLong":[{"left":"sig","op":">","right":0}],"exitLong":[{"left":"sig","op":"<=","right":0}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Backtest(bars, strat, Options{Tf: "1h"}); err == nil {
		t.Fatal("a custom indicator nobody has computed without a hook")
	}
	var asked []string
	hook := func(id string, b []series.Candle, params map[string]any, on ta.On) (*ta.Result, error) {
		asked = append(asked, id)
		if id != "custom:mine" || params["n"] != 3.0 || len(b) != len(bars) || on.Tf != "1h" {
			return nil, errors.New("asked with the wrong arguments")
		}
		out := make([]float64, len(b))
		for i := range out {
			out[i] = float64(i%40) - 20
		}
		return &ta.Result{Series: map[string][]float64{"value": out}}, nil
	}
	res, err := Backtest(bars, strat, Options{Tf: "1h", Compute: hook})
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "custom:mine" || len(res.Trades) == 0 {
		t.Errorf("the hook was asked for %q, and the run has %d trades", asked, len(res.Trades))
	}
	// Built-in indicators: the same result, and the hook isn't asked.
	asked = nil
	plain, err := Backtest(bars, Example("EMA cross (9/21)"), Options{Tf: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	hooked, err := Backtest(bars, Example("EMA cross (9/21)"), Options{Tf: "1h", Compute: hook})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := Marshal(plain.Stats)
	b, _ := Marshal(hooked.Stats)
	if string(a) != string(b) || len(asked) != 0 {
		t.Errorf("with the hook the stats are %s, without %s; it was asked for %q", b, a, asked)
	}
}
