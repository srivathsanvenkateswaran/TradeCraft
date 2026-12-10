package scale

import (
	"slices"
	"testing"
	"time"
)

func at(s string) int64 {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

func TestFutureBars(t *testing.T) {
	hours := func(market string, last string, count int) []int64 {
		return marketTimes(market, time.Hour, time.Unix(at(last), 0).UTC(), count, 0)
	}
	minutes := func(market string, last string, count int) []int64 {
		return marketTimes(market, time.Minute, time.Unix(at(last), 0).UTC(), count, 0)
	}
	for _, tc := range []struct {
		name  string
		times []int64
		every Bars
		want  []string
	}{
		{"a market that never closes", hours("BTC", "2026-12-09 23:00", 500), Bars{Sec: 3600}, []string{"2026-12-10 00:00", "2026-12-10 01:00", "2026-12-10 02:00"}},
		{"a day of it", hours("BTC", "2026-12-09 23:00", 30), Bars{Sec: 3600}, []string{"2026-12-10 00:00", "2026-12-10 01:00"}},
		{"one bar", []int64{at("2026-12-09 23:00")}, Bars{Sec: 3600}, []string{"2026-12-10 00:00", "2026-12-10 01:00"}},
		{"within a session", hours("AAPL", "2026-12-09 19:30", 500), Bars{Sec: 3600}, []string{"2026-12-09 20:30", "2026-12-10 14:30", "2026-12-10 15:30"}},
		{"before a weekend", hours("AAPL", "2026-12-11 20:30", 500), Bars{Sec: 3600}, []string{"2026-12-14 14:30", "2026-12-14 15:30"}},
		{"before a weekend, from less than a week", minutes("AAPL", "2026-12-11 20:59", 900), Bars{Sec: 60}, []string{"2026-12-14 14:30", "2026-12-14 14:31"}},
		{"days", marketTimes("AAPL", 24*time.Hour, time.Unix(at("2026-12-10 14:30"), 0).UTC(), 50, 0), Bars{Sec: 86400}, []string{"2026-12-11 14:30", "2026-12-14 14:30", "2026-12-15 14:30"}},
		{"weeks", []int64{at("2026-11-30 00:00"), at("2026-12-07 00:00")}, Bars{Sec: 7 * 86400}, []string{"2026-12-14 00:00", "2026-12-21 00:00"}},
		{"months", []int64{at("2026-11-01 00:00"), at("2026-12-01 00:00")}, Bars{Sec: 30 * 86400, Months: 1}, []string{"2027-01-01 00:00", "2027-02-01 00:00", "2027-03-01 00:00"}},
		{"not an interval", []int64{at("2026-11-01 00:00")}, Bars{}, nil},
		{"no bars", nil, Bars{Sec: 60}, nil},
	} {
		var want []int64
		for _, s := range tc.want {
			want = append(want, at(s))
		}
		if got := Future(nil, tc.times, tc.every, max(len(want), 1)); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", tc.name, got, want)
		}
	}
	// However many are asked for, they go on rising.
	got := Future(nil, hours("AAPL", "2026-12-11 20:30", 500), Bars{Sec: 3600}, 5000)
	if len(got) != 5000 || !slices.IsSorted(got) {
		t.Errorf("%d bars, sorted %v", len(got), slices.IsSorted(got))
	}
}
