package providers

import "testing"

// The votes follow TradingView's help, "Technical Ratings".
func TestTheRatingsVotesAreTradingViews(t *testing.T) {
	// ADX: buy with +DI over -DI, ADX over 20 and rising; sell with +DI under -DI, over 20 and falling.
	for _, c := range []struct {
		adx, prev, plus, minus float64
		want                   int
	}{
		{25, 24, 30, 20, 1}, {25, 24, 20, 30, 0}, {25, 26, 20, 30, -1}, {25, 26, 30, 20, 0}, {15, 14, 30, 20, 0},
	} {
		if got := adxVote(c.adx, c.prev, c.plus, c.minus); got != c.want {
			t.Errorf("ADX %+v: %d", c, got)
		}
	}
	// AO: buy as it crosses over 0, or above 0 two bars running and turning up after a dip (a saucer).
	for _, c := range []struct {
		v    []float64
		want int
	}{
		{[]float64{-1, -1, 1}, 1}, {[]float64{3, 2, 2.5}, 1}, {[]float64{1, 2, 3}, 0},
		{[]float64{1, 1, -1}, -1}, {[]float64{-3, -2, -2.5}, -1}, {[]float64{-1, -2, -3}, 0},
	} {
		if got := aoVote(c.v); got != c.want {
			t.Errorf("AO %v: %d", c.v, got)
		}
	}
	// Ichimoku: buy with span A over B, the base line over span A, the conversion line over the base and the price
	// over the conversion line; sell the other way round.
	if ichimokuVote(10, 9, 8, 7, 6) != 1 || ichimokuVote(5, 6, 7, 8, 9) != -1 || ichimokuVote(10, 9, 8, 9, 6) != 0 {
		t.Error("Ichimoku")
	}
}

// Ichimoku votes on today's spans as worked out from today's bars, as TradingView's script compares them, not on
// the cloud drawn under today's bar, which is 26 bars old.
func TestIchimokuVotesOnTodaysSpans(t *testing.T) {
	c, b, a, bb, ok := ichimokuNow(trend(100, 100, 1))
	if !ok || c != 194.75 || b != 186.25 || a != 190.5 || bb != 173.25 {
		t.Errorf("%v %v %v %v %v", c, b, a, bb, ok)
	}
}
