package replay

import "tradecraft/internal/series"

// Forming is the bar of a longer interval that opened at open as it stood at the moment at, built from the
// lower interval's bars that opened at or after open and ended by at: the open of the first, the high and the
// low of them all, the close of the last and the sum of their volumes (decision 7; how it looks and moves is
// (P), section 33.8). It is false when none of them has ended. The caller keeps at before the longer bar's
// end, so that every lower bar counted is the longer bar's.
func Forming(lower []series.Candle, lowerTF string, open int64, at int64) (series.Candle, bool) {
	i := after(lower, open-1)
	var f series.Candle
	ok := false
	for ; i < len(lower) && End(lower[i].Time, lowerTF) <= at; i++ {
		b := lower[i]
		if !ok {
			f = series.Candle{Time: open, Open: b.Open, High: b.High, Low: b.Low}
			ok = true
		}
		f.High, f.Low = max(f.High, b.High), min(f.Low, b.Low)
		f.Close = b.Close
		f.Volume += b.Volume
	}
	return f, ok
}
