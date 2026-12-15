package backtest

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"tradecraft/internal/ta"
)

// A length past the last bar gives what one more than there are bars gives: no value on any bar. So the
// cap changes no result, for any whole number of any built-in indicator.
func TestALengthEndsAtTheBars(t *testing.T) {
	bars := ta.TrialBars(120)
	for _, def := range ta.All() {
		for _, in := range def.Inputs {
			if in.Type != "int" {
				continue
			}
			capped := map[string]any{in.Key: 5000.0}
			capLengths(def.ID, len(bars), capped)
			if notLengths[in.Key] {
				if capped[in.Key] != 5000.0 {
					t.Errorf("%s.%s isn't a length and became %v", def.ID, in.Key, capped[in.Key])
				}
				continue
			}
			if capped[in.Key] != 121.0 {
				t.Errorf("%s.%s is %v", def.ID, in.Key, capped[in.Key])
				continue
			}
			want, err := ta.Compute(def.ID, bars, map[string]any{in.Key: 5000.0})
			if err != nil {
				t.Fatalf("%s.%s: %v", def.ID, in.Key, err)
			}
			got, err := ta.Compute(def.ID, bars, capped)
			if err != nil {
				t.Fatalf("%s.%s capped: %v", def.ID, in.Key, err)
			}
			for key, w := range want.Series {
				g := got.Series[key]
				for i := range min(len(w), len(bars)) {
					if i >= len(g) || w[i] != g[i] && !(math.IsNaN(w[i]) && math.IsNaN(g[i])) {
						t.Errorf("%s.%s: %s differs at bar %d", def.ID, in.Key, key, i)
						break
					}
				}
			}
		}
	}
}

// A condition on an enormous length is an answer, soon.
func TestAnEnormousLengthIsQuick(t *testing.T) {
	bars := ta.TrialBars(400)
	done := make(chan error, 1)
	go func() {
		for id, key := range map[string]string{"ichimoku": "spanB", "alligator": "jawOffset", "trendstrength": "length"} {
			for _, length := range []any{1e9, "1e9"} {
				inds := NewObject("x", NewObject("id", id, "params", NewObject(key, length)))
				if _, err := ConditionFn(bars, inds, nil)(NewObject("left", "x", "op", ">", "right", 1.0)); err != nil {
					done <- err
					return
				}
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still computing after 10 seconds")
	}
}

// What a strategy says of a length stays as it was sent.
func TestTheCapLeavesTheStrategy(t *testing.T) {
	params := map[string]any{"length": 1e9}
	if _, err := compute("sma", ta.TrialBars(50), params, ta.On{}); err != nil || params["length"] != 1e9 {
		t.Errorf("%v, %v", params, err)
	}
}

// A run ends with its context, in the middle of the indicators or of the bars.
func TestARunEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	bars := ta.TrialBars(2000)
	s := Example("EMA cross (9/21)")
	if _, err := Backtest(bars, s, Options{Ctx: ctx}); err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := Backtest(bars, s, Options{Ctx: ctx}); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}
