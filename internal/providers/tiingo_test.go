package providers

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func withTiingo(t *testing.T) {
	t.Helper()
	withKeys(t, testKeys{"tiingo/token": madeUpKey})
	old := ActiveLimiter()
	SetLimiter(NewLimiter(nil))
	t.Cleanup(func() { SetLimiter(old) })
	setHandlerFile(t, "/tiingo/daily/", "tiingo/daily.json")
}

func TestTiingoDailyAdjusted(t *testing.T) {
	withTiingo(t)
	bars, divs, splits, err := tiingoDaily(context.Background(), "BRK.B", ymd("2020-08-01"), ymd("2020-09-01"))
	if err != nil || len(bars) != 3 {
		t.Fatalf("%d bars, %v", len(bars), err)
	}
	// Adjusted for the split, not for the dividend: 444 before a 4:1 split is 111.
	if b := bars[0]; b.Close != 111 || b.Open != 113 || b.Volume != 49511403*4 || b.Time != ymd("2020-08-07").Unix() {
		t.Errorf("the first bar is %+v", b)
	}
	if b := bars[2]; b.Close != 129 || b.Volume != 225702688 {
		t.Errorf("the split's own day is %+v", b)
	}
	if len(divs) != 1 || divs[0].Amount != 0.205 || divs[0].Time != ymd("2020-08-07").Unix() {
		t.Errorf("dividends: %+v", divs)
	}
	if len(splits) != 1 || splits[0].Ratio != 4 || splits[0].Time != ymd("2020-08-31").Unix() {
		t.Errorf("splits: %+v", splits)
	}
	c := callList()[0]
	if !strings.HasPrefix(c.url, "https://api.tiingo.com/tiingo/daily/BRK-B/prices?") || strings.Contains(c.url, madeUpKey) ||
		c.headers.Get("Authorization") != "Token "+madeUpKey {
		t.Errorf("asked %s", c.url)
	}
}

func TestTiingoCountsDistinctSymbols(t *testing.T) {
	withTiingo(t)
	u, err := OpenUsage(filepath.Join(t.TempDir(), "usage.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := range 500 {
		u.addSymbol("tiingo", fmt.Sprintf("S%d", i), now)
	}
	SetLimiter(NewLimiter(u))
	ask := func(ticker string) error {
		_, _, _, err := tiingoDaily(context.Background(), ticker, ymd("2020-08-01"), ymd("2020-09-01"))
		return err
	}
	if err := ask("S7"); err != nil {
		t.Errorf("one of this month's 500: %v", err)
	}
	if err := ask("NEW"); err == nil || !strings.Contains(err.Error(), "500 symbols a month") {
		t.Errorf("the 501st symbol: %v", err)
	}
	if n := len(callList()); n != 1 {
		t.Errorf("%d requests, want S7's alone", n)
	}
	// A restart keeps the count.
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := OpenUsage(u.path)
	if err != nil {
		t.Fatal(err)
	}
	SetLimiter(NewLimiter(again))
	if err := ask("NEW"); err == nil {
		t.Error("after a restart the 501st symbol goes through")
	}
	// The next month starts again.
	if again.symbols("tiingo", "NEW", now.AddDate(0, 1, 3)) != 0 {
		t.Error("the next month still has this one's symbols")
	}
}

// Two commands of the CLI, which write under the lock one after the other, count each other's symbols.
func TestSymbolsOfTwoProcessesAreJoined(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.json")
	now := time.Now()
	for _, s := range []string{"A", "B"} {
		u, err := OpenUsage(path)
		if err != nil {
			t.Fatal(err)
		}
		u.SetReadOnly(true)
		u.addSymbol("tiingo", s, now)
		if s == "B" { // written by the other meanwhile
			v, _ := OpenUsage(path)
			v.SetReadOnly(true)
			v.addSymbol("tiingo", "C", now)
			v.Flush()
		}
		if err := u.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	u, _ := OpenUsage(path)
	if n := u.symbols("tiingo", "NEW", now); n != 3 {
		t.Errorf("%d symbols, want 3", n)
	}
}

func TestTiingoIsNotInteractive(t *testing.T) {
	withTiingo(t)
	if got := ids(ChainFor(USStock, Bars, true)); slices.Contains(got, "tiingo") {
		t.Errorf("charts ask %v", got)
	}
	if got := ids(ChainFor(USStock, Bars, false)); !slices.Contains(got, "tiingo") {
		t.Errorf("the background asks %v", got)
	}
}
