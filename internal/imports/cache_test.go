package imports

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tradecraft/internal/store"
)

// ownFolder is an empty data folder and an empty cache for one test.
func ownFolder(t *testing.T) {
	t.Helper()
	dir := store.DataDir
	store.DataDir = t.TempDir()
	forget := func() {
		mu.Lock()
		defer mu.Unlock()
		clear(parsed)
		clear(lists)
	}
	forget()
	t.Cleanup(func() { store.DataDir = dir; forget() })
}

// minuteCSV is n bars of a minute.
func minuteCSV(n int) string {
	var b strings.Builder
	b.WriteString("time,open,high,low,close,volume")
	for i := range n {
		fmt.Fprintf(&b, "\n%d,1,2,0.5,1.5,10", 1_700_000_040+60*i)
	}
	return b.String()
}

// held is how many bars the cache has.
func held() (n int) {
	mu.Lock()
	defer mu.Unlock()
	for _, c := range parsed {
		n += len(c.Bars.Bars)
		for _, b := range c.byTf {
			n += len(b.bars)
		}
	}
	return n
}

// The cache keeps what was used last, however many files and timeframes are asked for, and an answer from a
// file that was forgotten is the same as before.
func TestTheCacheIsBounded(t *testing.T) {
	ownFolder(t)
	old := maxCached
	maxCached = 5000
	t.Cleanup(func() { maxCached = old })
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		if _, err := ImportBars(name, minuteCSV(1000)); err != nil {
			t.Fatal(err)
		}
	}
	first, err := CSVCandles("A", "5m", 0)
	if err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 300; n++ {
		if _, err := CSVCandles("A", fmt.Sprintf("%dm", n), 0); err != nil {
			t.Fatal(err)
		}
		if got := held(); got > maxCached {
			t.Fatalf("after %d timeframes the cache has %d bars", n, got)
		}
	}
	if list := ListImports(); len(list) != 6 || list[5].Bars != 1000 {
		t.Errorf("the list is %+v", list)
	}
	again, err := CSVCandles("A", "5m", 0)
	if err != nil || len(again.Candles) != len(first.Candles) || again.Candles[7] != first.Candles[7] {
		t.Errorf("5m again: %d bars, %d at first, %v", len(again.Candles), len(first.Candles), err)
	}
	// A file that is larger than the cache still charts.
	if _, err := ImportBars("large", minuteCSV(9000)); err != nil {
		t.Fatal(err)
	}
	if ch, err := CSVCandles("LARGE", "1m", 0); err != nil || len(ch.Candles) != 9000 {
		t.Errorf("%d bars, %v", len(ch.Candles), err)
	}
}

// The folder takes files up to its limits. One that replaces another counts once.
func TestTheFolderHasAQuota(t *testing.T) {
	ownFolder(t)
	csv := minuteCSV(100)
	bytes, files := maxBytes, maxFiles
	maxBytes = int64(len(csv)*2 + 10)
	t.Cleanup(func() { maxBytes, maxFiles = bytes, files })
	for _, name := range []string{"one", "two", "two", "one"} {
		if _, err := ImportBars(name, csv); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := ImportBars("three", csv); err == nil || !strings.Contains(err.Error(), "data/imports") {
		t.Errorf("over the size: %v", err)
	}
	maxBytes, maxFiles = bytes, 2
	if _, err := ImportBars("three", csv); err == nil {
		t.Error("a third file of two")
	}
	if list := ListImports(); len(list) != 2 {
		t.Errorf("the folder has %+v", list)
	}
}

// Imported files are for their owner only, also one that replaces a file with another mode.
func TestImportsAreTheirOwners(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file modes")
	}
	ownFolder(t)
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(Dir(), "X.csv")
	if err := os.WriteFile(file, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportBars("x", minuteCSV(10)); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", st.Mode(), err)
	}
	if left, _ := filepath.Glob(filepath.Join(Dir(), ".import-*")); len(left) > 0 {
		t.Errorf("%q is left", left)
	}
}

// The cache holds no more room than it counts: not for a long timeframe of a long file, nor for a file with
// many empty lines.
func TestTheCacheCountsWhatItHolds(t *testing.T) {
	ownFolder(t)
	if _, err := ImportBars("long", minuteCSV(5000)); err != nil {
		t.Fatal(err)
	}
	if _, err := CSVCandles("LONG", "1D", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportBars("sparse", minuteCSV(10)+strings.Repeat("\n", 100_000)); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		for name, c := range parsed {
			if have, want := cap(c.Bars.Bars), len(c.Bars.Bars); have > want+want/8+1 {
				t.Errorf("%s: room for %d bars, and it has %d", name, have, want)
			}
			for tf, b := range c.byTf {
				if cap(b.bars) != len(b.bars) {
					t.Errorf("%s at %v: room for %d bars, and it has %d", name, tf, cap(b.bars), len(b.bars))
				}
			}
		}
	}
	check()
	mu.Lock()
	clear(parsed) // and the same read from the files
	mu.Unlock()
	for _, name := range []string{"LONG", "SPARSE"} {
		if _, err := CSVCandles(name, "1D", 0); err != nil {
			t.Fatal(err)
		}
	}
	check()
}
