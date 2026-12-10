package scale

import (
	"slices"
	"time"
)

// Bars says when the bars of an interval start: sec seconds after each other, or, with months, that many
// months.
type Bars struct {
	Sec    int64
	Months int
}

const (
	daySec  = 86400
	weekSec = 7 * daySec
)

// Future appends to dst the times of n bars after the last of times, which are those of an interval's bars.
// They are for the time axis and the crosshair right of the last bar. tradingview.com has the hours of each
// market for them. Here the market is taken to open in the coming weeks as in the last one, or as in the last day
// where times has less than a week, without weekends if times has none. Holidays to come aren't known.
func Future(dst []int64, times []int64, every Bars, n int) []int64 {
	if len(times) == 0 || every.Sec <= 0 || n <= 0 {
		return dst
	}
	last := times[len(times)-1]
	if every.Months > 0 {
		t := time.Unix(last, 0).UTC()
		for k := 1; k <= n; k++ {
			dst = append(dst, t.AddDate(0, k*every.Months, 0).Unix())
		}
		return dst
	}
	var period int64
	var pattern []int64
	if every.Sec < weekSec {
		for _, p := range []int64{weekSec, daySec} {
			if times[0] <= last-p && every.Sec < p {
				from, _ := slices.BinarySearch(times, last-p+1)
				period, pattern = p, times[from:]
				break
			}
		}
	}
	if int64(len(pattern))*every.Sec >= period { // no pattern, or a market that never closes
		for k := range int64(n) {
			dst = append(dst, last+(k+1)*every.Sec)
		}
		return dst
	}
	weekends := period == weekSec || slices.ContainsFunc(times, weekend)
	for by, end := period, len(dst)+n; ; by += period {
		for _, t := range pattern {
			if len(dst) == end {
				return dst
			}
			if t += by; weekends || !weekend(t) {
				dst = append(dst, t)
			}
		}
	}
}

// weekend is whether t is on a Saturday or a Sunday.
func weekend(t int64) bool {
	d := time.Unix(t, 0).UTC().Weekday()
	return d == time.Saturday || d == time.Sunday
}
