package series

import (
	"testing"
	"time"
)

func day(s string) int64 {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

// TradingView's N-day bars of BINANCE:BTCUSDT count in days from 1 January, UTC, and the year's last is short
// (Pine probe on tradingview.com, 21 Dec 2026).
func TestDaysCountFromNewYear(t *testing.T) {
	for _, c := range []struct {
		tf     string
		starts []string
	}{
		{"2D", []string{"2026-12-15", "2026-12-17", "2026-12-19", "2026-12-21", "2026-12-31", "2027-01-01", "2027-01-03"}},
		{"3D", []string{"2026-12-12", "2026-12-15", "2026-12-18", "2026-12-21", "2026-12-27", "2026-12-30", "2027-01-01", "2027-01-04", "2027-01-07"}},
		{"4D", []string{"2026-12-11", "2026-12-15", "2026-12-19", "2026-12-27", "2026-12-31", "2027-01-01", "2027-01-05"}},
		{"5D", []string{"2026-12-12", "2026-12-17", "2026-12-22", "2026-12-27", "2027-01-01", "2027-01-06"}},
	} {
		tf := MustParseTf(c.tf)
		for _, s := range c.starts {
			for d := int64(0); d < tf.N; d++ {
				at := day(s) + d*86400 + 3600
				if s == "2026-12-30" || s == "2026-12-31" || s == "2026-12-27" && c.tf == "5D" {
					if time.Unix(at, 0).UTC().Year() != 2026 {
						break
					}
				}
				if got := BucketStart(at, tf); got != day(s) {
					t.Errorf("%s: %s is in the bar of %s, want %s", c.tf, time.Unix(at, 0).UTC().Format(time.DateOnly),
						time.Unix(got, 0).UTC().Format(time.DateOnly), s)
				}
			}
		}
	}
	if e := BarEnd(day("2026-12-30"), MustParseTf("3D")); e != day("2027-01-01") {
		t.Errorf("the 3D bar of 30 Dec ends %s, want 1 Jan", time.Unix(e, 0).UTC())
	}
}
