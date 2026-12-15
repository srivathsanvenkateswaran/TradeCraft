package barstore

import (
	"fmt"
	"runtime"
	"testing"
	"time"
)

// A year of 1m bars, eleven months of it compressed, as a backtest reads it: at most 50 ms on the reference
// Mac with the files in the system's cache (the overview's "Performance budgets").
func BenchmarkReadAYearOfMinutes(b *testing.B) {
	s, _ := openAt(b, b.TempDir(), 0, "2026-12-15 00:00")
	from, to := at("2025-12-15 00:00"), at("2026-12-15 00:00")
	put(b, s, btc, walk(from, int(to-from)/60, 60, 1))
	if err := s.Evict(); err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(s.Size())/(1<<20), "MB-on-disk")
	for b.Loop() {
		bars, holes, err := s.Read(btc, from, to)
		if err != nil || len(bars) != 525600 || holes != nil {
			b.Fatal(len(bars), holes, err)
		}
	}
}

// The last day of a chart.
func BenchmarkReadADayOfMinutes(b *testing.B) {
	s, _ := openAt(b, b.TempDir(), 0, "2026-12-15 00:00")
	from, to := at("2026-11-01 00:00"), at("2026-12-15 00:00")
	put(b, s, btc, walk(from, int(to-from)/60, 60, 1))
	for b.Loop() {
		if bars, _, _ := s.Read(btc, to-86400, to); len(bars) != 1440 {
			b.Fatal(len(bars))
		}
	}
}

// All of a symbol's daily bars, as a chart reads them: 360 files.
func BenchmarkReadThirtyYearsOfDays(b *testing.B) {
	s, _ := openAt(b, b.TempDir(), 0, "2026-12-15 00:00")
	k, from := Key{"tiingo", "US:AAPL", "1D"}, at("1996-12-15 00:00")
	put(b, s, k, walk(from, 30*365, 86400, 1))
	for b.Loop() {
		if bars, _, _ := s.Read(k, from, at("2026-12-15 00:00")); len(bars) != 30*365 {
			b.Fatal(len(bars))
		}
	}
}

// One closed minute, with the wait for the disk that a write is.
func BenchmarkAppendAMinute(b *testing.B) {
	s, _ := openAt(b, b.TempDir(), 0, "2026-12-15 00:00")
	from := at("2026-12-01 00:00")
	bars := walk(from, 44000, 60, 1)
	put(b, s, btc, bars[:1000])
	i := 1000
	for b.Loop() {
		put(b, s, btc, bars[i:i+1])
		if i++; i == len(bars) {
			i = 1000
		}
	}
}

// Thirty years of daily bars, a background fill's answer: 360 files.
func BenchmarkWriteThirtyYearsOfDays(b *testing.B) {
	s, _ := openAt(b, b.TempDir(), 0, "2026-12-15 00:00")
	bars := walk(at("1996-12-15 00:00"), 30*365, 86400, 1)
	i := 0
	for b.Loop() {
		i++
		put(b, s, Key{"tiingo", fmt.Sprintf("US:S%d", i), "1D"}, bars)
	}
}

// The index of 2 GB of minutes, whose months take about a megabyte each, and of as many days as 2,000 symbols
// with thirty years have, stays small.
func TestTheIndexIsSmall(t *testing.T) {
	for _, x := range []struct {
		what            string
		symbols, months int
		size            int64
		most            uint64
	}{
		{"2 GB of minutes", 85, 24, 1 << 20, 300 << 10},
		{"2,000 symbols' days", 2000, 360, 1 << 10, 40 << 20},
	} {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&before)
		idx := &index{series: map[string][]info{}, bad: map[string]int64{}}
		for i := range x.symbols {
			p, _ := Key{"binance", fmt.Sprintf("BINANCE:SYM%dUSDT", i), "1m"}.place()
			for m := range x.months {
				idx.set(p.dir, month(24000+m), x.size, time.Now().UnixNano())
			}
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		n := after.HeapAlloc - before.HeapAlloc
		t.Logf("%s (%d files, %d MB): %d KB", x.what, x.symbols*x.months, idx.size>>20, n>>10)
		if n > x.most {
			t.Errorf("%s take %d bytes, want at most %d", x.what, n, x.most)
		}
		runtime.KeepAlive(idx)
	}
}
