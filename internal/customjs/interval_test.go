package customjs

import (
	"math"
	"slices"
	"testing"

	"tradecraft/internal/ta"
)

// ta.interval is the chart's interval, and ta.compute takes it for granted on as many bars as the chart has. The
// browser does the same: web/test/interval.test.mjs.
func TestACustomIndicatorKnowsTheInterval(t *testing.T) {
	d := registerCode(t, "custom:interval", `export default {
  name: 'Interval', outputs: [{ key: 'told' }, { key: 'same' }, { key: 'part' }, { key: 'given' }],
  calc: (bars, p, ta) => ({
    told: bars.map(() => ta.interval ?? -1),
    inputs: Object.keys(p).length,
    same: ta.compute('hv', bars).value,
    part: [...ta.compute('hv', bars.slice(1)).value, NaN],
    given: ta.compute('hv', bars, {}, 604800).value,
  }),
};`)
	bars := synth(60) // an hour apart
	hv := func(step int64) float64 {
		r, err := ta.ComputeStep("hv", bars, nil, step)
		if err != nil {
			t.Fatal(err)
		}
		return r.Series["value"][59]
	}
	for _, c := range []struct {
		tf              string
		told            float64
		same, part, set float64
	}{{"1W", 604800, hv(604800), hv(3600), hv(604800)}, {"1h", 3600, hv(3600), hv(3600), hv(604800)}, {"", -1, hv(3600), hv(3600), hv(604800)}} {
		r, err := ta.ComputeOn(d.ID, bars, nil, c.tf)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := [4]float64{r.Series["told"][59], r.Series["same"][59], r.Series["part"][58], r.Series["given"][59]}, [4]float64{c.told, c.same, c.part, c.set}; slices.ContainsFunc([]int{0, 1, 2, 3}, func(k int) bool { return math.Abs(got[k]-want[k]) > 1e-9 }) {
			t.Errorf("%q: %v, want %v", c.tf, got, want)
		}
		if r.Extra["inputs"] != 0.0 && r.Extra["inputs"] != int64(0) {
			t.Errorf("%q: p has %v keys", c.tf, r.Extra["inputs"])
		}
	}
	if hv(3600) == hv(604800) {
		t.Error("the interval makes no difference")
	}
}
