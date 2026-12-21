package live

import (
	"tradecraft/internal/series"
)

// FoldsDays is whether a chart of tf is streamed as Binance's days (kline_1d) folded into its bars: a bar of
// several days (2D, 3D, ...), which Binance doesn't stream on TradingView's grid (series.BucketStart).
func FoldsDays(tf string) bool {
	t, err := series.ParseTf(tf)
	return err == nil && t.Unit == "D" && t.N > 1
}

// SeedDays is how many days a Folder is seeded with for tf: enough for the bar that is forming.
func SeedDays(tf string) int {
	t, err := series.ParseTf(tf)
	if err != nil {
		return 1
	}
	return int(t.N) + 1
}

// Folder makes a chart's bars of several days from a stream of days: each message is the day that is trading,
// and the bar it is in is the bucket's earlier days (from Seed, and the days the stream has finished) with it.
// TradingView's 3D bar moves with every trade in the same way. The zero Folder isn't usable: use NewFolder.
type Folder struct {
	tf     series.TF
	seeded bool
	bucket int64         // the forming bar's start
	prior  series.Candle // the bucket's days before cur, merged; Time 0 when none
	cur    series.Candle // the newest day seen
}

// NewFolder is a Folder for the chart interval tf (FoldsDays).
func NewFolder(tf string) *Folder { return &Folder{tf: series.MustParseTf(tf)} }

// Seed starts the folder from days, ascending daily bars that end with the one trading now. Until it is
// seeded, Fold folds nothing.
func (f *Folder) Seed(days []series.Candle) {
	if len(days) == 0 {
		return
	}
	last := days[len(days)-1]
	f.seeded, f.cur, f.prior = true, last, series.Candle{}
	f.bucket = series.BucketStart(last.Time, f.tf)
	for _, d := range days[:len(days)-1] {
		if series.BucketStart(d.Time, f.tf) == f.bucket {
			f.prior = merge(f.prior, d)
		}
	}
}

// Seeded is whether Seed has had days.
func (f *Folder) Seeded() bool { return f.seeded }

// Fold is the chart's bar that the stream's day d updates. It is false before Seed, and for a day older than
// the newest seen.
func (f *Folder) Fold(d series.Candle) (series.Candle, bool) {
	if !f.seeded || d.Time < f.cur.Time {
		return series.Candle{}, false
	}
	if d.Time > f.cur.Time {
		if b := series.BucketStart(d.Time, f.tf); b == f.bucket {
			f.prior = merge(f.prior, f.cur) // the day before is over
		} else {
			f.bucket, f.prior = b, series.Candle{}
		}
	}
	f.cur = d
	out := merge(f.prior, d)
	out.Time = f.bucket
	return out, true
}

// merge is the bar of a's days followed by b's; a with Time 0 is none.
func merge(a, b series.Candle) series.Candle {
	if a.Time == 0 {
		return b
	}
	a.High, a.Low = max(a.High, b.High), min(a.Low, b.Low)
	a.Close = b.Close
	a.Volume += b.Volume
	return a
}
