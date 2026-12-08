package shell

import (
	"slices"
	"testing"
)

// A number alone is minutes, written as hours when it is a whole number of them and refused over 1440,
// as tradingview.com's change-interval box reads it (measurements file, sections 2.5 and 4.1).
func TestNormalizeTf(t *testing.T) {
	for in, want := range map[string]string{
		"4h": "4h", "4H": "4h", "1d": "1D", "D": "1D", "W": "1W", "M": "1M", "d": "1D", "2w": "2W", "2W": "2W",
		"240": "4h", "90": "90m", "1440": "24h", "60": "1h", "5": "5m", "59": "59m", "720": "12h",
		"3M": "3M", "5m": "5m", "30s": "30s", "30S": "30s", " 15m ": "15m", "12M": "12M",
		// tradingview.com's box: H is 1 hour and S 1 second, a 0 in front changes nothing, and each unit has a limit.
		"H": "1h", "h": "1h", "S": "1s", "05": "5m", "01D": "1D", "299s": "299s", "24h": "24h", "365D": "365D",
		"52W": "52W",
		// Minutes with an m are written as the number alone is.
		"60m": "1h", "1440m": "24h", "120m": "2h", "90m": "90m", "05m": "5m", "1M": "1M",
	} {
		if got, err := normalizeTf(in); err != nil || got != want {
			t.Errorf("normalizeTf(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", " ", "x", "0m", "0", "1441", "2880", "5.5", "m", "5x", "m5", "-5", "5 m", "99999999999999999999",
		"300s", "25h", "366D", "53W", "13M", "1441m", "0h", "1T", "10R", "60M"} {
		if got, err := normalizeTf(in); err == nil {
			t.Errorf("normalizeTf(%q) = %q, want an error", in, got)
		}
	}
}

func TestTicker(t *testing.T) {
	for in, want := range map[string]string{
		"BINANCE:BTCUSDT": "BTCUSDT", "US:AAPL": "AAPL", "AAPL": "AAPL", "": "",
		"SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT": "BTCUSDT/ETHUSDT",
		"SPREAD:US:AAPL - 2 * US:MSFT":             "AAPL-2*MSFT",
	} {
		if got := ticker(in); got != want {
			t.Errorf("ticker(%q) = %q, want %q", in, got, want)
		}
	}
}

// The header's buttons say an interval as tradingview.com's do, and tooltips and the menu in words.
func TestIntervalNames(t *testing.T) {
	for _, tc := range []struct{ tf, label, name string }{
		{"1m", "1m", "1 minute"}, {"45m", "45m", "45 minutes"}, {"1h", "1h", "1 hour"}, {"4h", "4h", "4 hours"},
		{"1D", "D", "1 day"}, {"2D", "2D", "2 days"}, {"1W", "W", "1 week"}, {"1M", "M", "1 month"},
		{"3M", "3M", "3 months"}, {"30s", "30s", "30 seconds"}, {"1s", "1s", "1 second"}, {"7m", "7m", "7 minutes"},
		{"bad", "bad", "bad"},
	} {
		if got := tfLabel(tc.tf); got != tc.label {
			t.Errorf("tfLabel(%q) = %q, want %q", tc.tf, got, tc.label)
		}
		if got := tfName(tc.tf); got != tc.name {
			t.Errorf("tfName(%q) = %q, want %q", tc.tf, got, tc.name)
		}
	}
}

func TestSortTfs(t *testing.T) {
	got := []string{"1W", "4h", "1m", "1D", "30s", "45m", "1M", "1h"}
	sortTfs(got)
	if want := []string{"30s", "1m", "45m", "1h", "4h", "1D", "1W", "1M"}; !slices.Equal(got, want) {
		t.Errorf("sorted: %v, want %v", got, want)
	}
}
