package scale

import (
	"math"
	"testing"
	"time"

	"tradecraft/internal/series"
)

func TestFormatPercentAndIndexed(t *testing.T) {
	for in, want := range map[float64]string{12.5: "12.50%", -3.25: "−3.25%", 0: "0.00%", 12345.6: "12345.60%"} {
		if got := FormatPercent(in); got != want {
			t.Errorf("%v: %q", in, got)
		}
	}
	if FormatIndexed(112.344) != "112.34" || FormatIndexed(-5) != "−5.00" {
		t.Fatal("indexed")
	}
}

func TestFormatVolume(t *testing.T) {
	for in, want := range map[float64]string{470820: "470.82 K", 1234567: "1.23 M", 812.4: "812", 0: "0", 0.4: "0", -0.4: "0", 533.39: "533", 3700: "3.7 K", 31080: "31.08 K", 2000: "2 K", math.NaN(): "—", 4.56e9: "4.56 B", 7.89e12: "7.89 T", 999999: "1 M", 999.999: "1 K", 999.4: "999", 999994: "999.99 K", 999999999: "1 B", 999999999999: "1 T", 1.5e15: "1500 T"} {
		if got := FormatVolume(in); got != want {
			t.Errorf("%v: %q, want %q", in, got, want)
		}
	}
}

func TestFormatChange(t *testing.T) {
	for _, c := range []struct {
		prev, cur float64
		want      string
	}{
		{60013.02, 46694.97, "−13,318.05 (−22.19%)"},
		{100, 102.5, "+2.50 (+2.50%)"},
		{100, 100, "0.00 (0.00%)"},
		{0, 5, ""},
		{math.NaN(), 5, ""},
		{100, 100.000000001, "0.00 (0.00%)"},
		{100, 99.999999999, "0.00 (0.00%)"},
		{1e6, 1e6 + 0.001, "+0.001 (+0.00%)"},
		{47572.27, 47572.26, "−0.01 (−0.00%)"}, // as on tradingview.com
		{0.001, 0.0010001, "+0.0000001 (+0.01%)"},
	} {
		if got := FormatChange(c.prev, c.cur); got != c.want {
			t.Errorf("(%v, %v): %q, want %q", c.prev, c.cur, got, c.want)
		}
	}
}

func TestVolumeUnit(t *testing.T) {
	for in, want := range map[string]string{"BTCUSDT": "BTC", "ETHBTC": "ETH", "BINANCE:SOLFDUSD": "SOL", "NASDAQ:AAPL": "", "BINANCE:BTCUSDT": "BTC",
		"COINBASE:DOTUSD": "DOT", "KRAKEN:BATUSD": "BAT", "DOTUSD": "DOT", "BINANCE:BTCTUSD": "BTC"} {
		if got := VolumeUnit(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestCountdown(t *testing.T) {
	h1 := series.MustParseTf("1h")
	open := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC).Unix()
	at := func(h, m, s int) time.Time { return time.Date(2026, 12, 6, h, m, s, 0, time.UTC) }
	if s, ok := Countdown(at(12, 20, 0), open, h1); !ok || s != "40:00" {
		t.Fatal(s)
	}
	if _, ok := Countdown(at(13, 0, 0), open, h1); ok {
		t.Fatal("closed bar shows a countdown")
	}
	w1 := series.MustParseTf("1W") // 2026-11-30 is a Monday
	wOpen := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC).Unix()
	if s, _ := Countdown(time.Date(2026, 12, 6, 12, 38, 57, 0, time.UTC), wOpen, w1); s != "11:21:03" {
		t.Fatal(s)
	} // spec section 4's sample
	if s, _ := Countdown(time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC), wOpen, w1); s != "5d 6h" {
		t.Fatal(s)
	}
	m1 := series.MustParseTf("1M")
	if s, _ := Countdown(time.Date(2027, 2, 27, 0, 0, 0, 0, time.UTC), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC).Unix(), m1); s != "2d 0h" {
		t.Fatal(s)
	}
}

// From a day on the hours are rounded up, so the text is never less than the time left. The first two
// were seen on TradingView.
func TestCountdownRoundsHoursUp(t *testing.T) {
	const day = 24 * time.Hour
	open := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	end := open.Add(14 * day)
	for _, tc := range []struct {
		left time.Duration
		want string
	}{
		{6*day + 9*time.Hour + 27*time.Minute, "6d 10h"},
		{4*day + 6*time.Hour + 21*time.Minute, "4d 7h"},
		{10 * day, "10d 0h"},
		{3*day + 23*time.Hour + 10*time.Minute, "4d 0h"},
		{day + 23*time.Hour + time.Second, "2d 0h"},
		{day + 23*time.Hour, "1d 23h"},
		{day + time.Second, "1d 1h"},
		{day, "1d 0h"},
		{day - time.Second, "23:59:59"},
	} {
		if got, _ := Countdown(end.Add(-tc.left), open.Unix(), series.MustParseTf("2W")); got != tc.want {
			t.Errorf("%v left: %q, want %q", tc.left, got, tc.want)
		}
	}
}

func TestPercentAndIndexedFormat(t *testing.T) {
	// Lightweight Charts' PriceFormatter: two decimals, no grouping, U+2212 for minus.
	cases := map[float64]string{
		0: "0.00", 100: "100.00", 12345.678: "12345.68", -2.5: "−2.50", 0.999: "1.00", 1.999: "2.00",
		0.125: "0.13", -0.05: "−0.05", 7.05: "7.05",
	}
	for v, want := range cases {
		if got := FormatIndexed(v); got != want {
			t.Errorf("FormatIndexed(%v) = %q, want %q", v, got, want)
		}
		if got := FormatPercent(v); got != want+"%" {
			t.Errorf("FormatPercent(%v) = %q, want %q", v, got, want+"%")
		}
	}
	if FormatPercent(math.NaN()) != "—" || FormatIndexed(math.Inf(1)) != "—" {
		t.Error("NaN or Inf")
	}
}

// BTCUSDT's 3D bar of 30 Dec 2026 is the year's short last one: it closes on 1 Jan.
func TestCountdownOfTheYearsLastDays(t *testing.T) {
	open := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC).Unix()
	s, ok := Countdown(time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC), open, series.MustParseTf("3D"))
	if !ok || s != "12:00:00" {
		t.Fatalf("countdown %q, want 12:00:00 to 1 Jan", s)
	}
}
