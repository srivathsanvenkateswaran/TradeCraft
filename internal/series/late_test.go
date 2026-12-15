package series

import "testing"

// Late is how far the last prices of a built bar are past its interval's end.
func TestLateness(t *testing.T) {
	const day = 1_704_153_600 // a Tuesday
	hours := func(first int64, n int) []Candle {
		var out []Candle
		for d := range int64(3) {
			for i := range int64(n) {
				out = append(out, Candle{Time: day + d*86400 + first*60 + i*3600, Open: 1, High: 1, Low: 1, Close: 1})
			}
		}
		return out
	}
	us, nse, crypto := hours(14*60+30, 7), hours(3*60+45, 7), hours(0, 24)
	for _, c := range []struct {
		name     string
		bars     []Candle
		base, tf string
		want     int64
	}{
		{"US 4h", us, "1h", "4h", 1800}, {"US 2h", us, "1h", "2h", 1800}, {"US 1h", us, "1h", "1h", 0},
		{"NSE 4h", nse, "1h", "4h", 2700}, {"NSE 2h", nse, "1h", "2h", 2700}, {"US day", us, "1h", "1D", 0},
		{"crypto 4h", crypto, "1h", "4h", 0}, {"a week of days", crypto, "1D", "1W", 0},
		// A newest bar at the time of the last trade.
		{"crypto, 23:47:12", append(hours(0, 24), Candle{Time: day + 3*86400 - 768}), "1h", "4h", 0},
		// The same when that is on a whole minute, 15:42.
		{"crypto, 15:42", append(hours(0, 24), Candle{Time: day + 3*86400 + 15*3600 + 42*60}), "1h", "4h", 0},
		{"US, 15:42", append(hours(14*60+30, 7), Candle{Time: day + 3*86400 + 15*3600 + 42*60}), "1h", "4h", 1800},
		{"US, its newest bar on time", us[:2], "1h", "4h", 1800},
	} {
		if got := Late(c.bars, MustParseTf(c.base), MustParseTf(c.tf)); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
