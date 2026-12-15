package ta

import (
	"math"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// sessionBars is n bars of step seconds of a stock exchange: weekdays from 14:30 to 21:00 UTC, without a
// holiday, and some bars without volume.
func sessionBars(step int64, n int) []series.Candle {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	holiday := time.Date(2025, 7, 4, 0, 0, 0, 0, time.UTC).Unix() / 86400
	var out []series.Candle
	for _, c := range synthBars(n*6, start, step, 7, 13, 0) {
		at := time.Unix(c.Time, 0).UTC()
		if m := at.Hour()*60 + at.Minute(); at.Weekday() == time.Saturday || at.Weekday() == time.Sunday ||
			c.Time/86400 == holiday || m < 14*60+30 || m >= 21*60 {
			continue
		}
		if out = append(out, c); len(out) == n {
			break
		}
	}
	return out
}

// On a market with nights and weekends, the bars that a Need loads give the value that all the bars give, also
// when the first of them is the last of a session.
func TestTheNeedOnSessions(t *testing.T) {
	fromTheFirst := setOf("obv", "ad", "pvt", "markov")
	// Running sums keep the rounding of the values that have left their window, which these ratios of small
	// differences show in their fifth digit.
	rounded := setOf("bbpb", "bbtrend")
	for _, step := range []int64{300, 900, 3600} {
		all := sessionBars(step, 20000)
		for _, d := range All() {
			if fromTheFirst[d.ID] {
				continue
			}
			settings := []map[string]any{nil}
			for _, in := range d.Inputs {
				for _, o := range in.Options {
					settings = append(settings, map[string]any{in.Key: o})
				}
			}
			for _, p := range settings {
				n, _ := NeedOf(d.ID, p, step)
				hair := 1e-6
				if rounded[d.ID] {
					hair = 1e-3
				}
			ends:
				for end := 20000; end > 17000; end -= 37 {
					bars := all[:end]
					w := min(max(n.Load(step, bars[end-1].Time+30), 400), end)
					part := bars[end-w:]
					if !n.Covers(part, len(part)-1, false) {
						continue // the alert says that it has too few bars
					}
					whole, cut := mustCompute(t, d.ID, bars, p), mustCompute(t, d.ID, part, p)
					for key, a := range whole.Series {
						b := cut.Series[key]
						for j := 1; j <= 2; j++ {
							if x, y := a[end-j], b[w-j]; math.IsNaN(x) != math.IsNaN(y) || math.Abs(x-y) > hair*math.Max(math.Abs(x), 0.01) {
								t.Errorf("%s.%s %v on %d s, from %s: %v with %d bars, %v with all", d.ID, key, p, step,
									time.Unix(part[0].Time, 0).UTC().Format("Mon 01-02 15:04"), y, w, x)
								break ends
							}
						}
					}
				}
			}
		}
	}
}
