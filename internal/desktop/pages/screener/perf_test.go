package screener

import (
	"image"
	"os"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/market"
)

// The screener's bounds (overview, "Performance budgets": with 6,000 rows, sorting under 20 ms and a frame
// of scrolling at most 8 ms at the 99th percentile, on the reference Mac), twice that on GitHub's runners.
var scrBudgets = map[string]struct{ sort, frame time.Duration }{
	"mac": {20 * time.Millisecond, 8 * time.Millisecond},
	"ci":  {40 * time.Millisecond, 16 * time.Millisecond},
}

func scrBudget(t *testing.T) struct{ sort, frame time.Duration } {
	t.Helper()
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	b, ok := scrBudgets[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	return b
}

// scrAllIn opens the page on n rows and has every one of them in memory.
func scrAllIn(t *testing.T, n int) *scrHarness {
	t.Helper()
	fake := &scrFake{rows: map[string][]market.ScreenRow{mktUS: scrManyRows(n)}}
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(2)
	for c := 0; c*scrChunk < n; c++ {
		h.p.ask(c)
	}
	h.frames(1)
	if !h.p.allIn() || len(h.p.rows) != n {
		t.Fatalf("%d of %d rows are in memory", len(h.p.rows), n)
	}
	return h
}

// Sorting 6,000 rows that are in memory.
func TestSortingSixThousandRows(t *testing.T) {
	bound := scrBudget(t)
	h := scrAllIn(t, 6000)
	var worst time.Duration
	for i, col := range []string{"change", "close", "sector", "volume", "market_cap", "change"} {
		start := time.Now()
		scrSortRows(h.p.rows, col, i%2 == 1 || col == "change", col == "sector")
		worst = max(worst, time.Since(start))
	}
	t.Logf("sorting 6,000 rows takes %v at most, of %v", worst, bound.sort)
	if worst > bound.sort {
		t.Errorf("sorting 6,000 rows takes %v, over %v", worst, bound.sort)
	}
	if !slices.IsSortedFunc(h.p.rows, func(a, b market.ScreenRow) int {
		switch x, y := a.Values["change"], b.Values["change"]; {
		case x > y:
			return -1
		case x < y:
			return 1
		}
		return 0
	}) {
		t.Error("the rows aren't sorted")
	}
}

// Scrolling through 6,000 rows: 120 frames, each a wheel step, and one of them a sort.
func TestScrollingSixThousandRowsStaysInAFrame(t *testing.T) {
	bound := scrBudget(t)
	h := scrAllIn(t, 6000)
	x, y := float32(600), float32(h.p.tableRect.Min.Y+200)
	for range 10 { // warm up: the shaper's cache
		h.w.Scroll(x, y, 0, 300)
		h.w.Frame()
	}
	h.took = h.took[:0]
	for i := range 120 {
		if i == 60 {
			h.pressHeader("Chg %")
		}
		h.w.Scroll(x, y, 0, 900)
		h.w.Frame()
	}
	slices.Sort(h.took)
	p50, p99 := h.took[len(h.took)/2], h.took[len(h.took)*99/100]
	t.Logf("%d frames of scrolling 6,000 rows: p50 %v, p99 %v, of at most %v", len(h.took), p50, p99, bound.frame)
	if p99 > bound.frame {
		t.Errorf("a frame of scrolling takes %v at the 99th percentile, over %v", p99, bound.frame)
	}
}
