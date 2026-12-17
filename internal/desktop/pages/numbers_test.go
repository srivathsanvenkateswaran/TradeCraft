package pages

import (
	"math"
	"testing"
)

func TestNumbers(t *testing.T) {
	for v, want := range map[float64]string{189.84: "189.84", 47884.32: "47,884.32", 0.00002314: "0.00002314", 0.3141: "0.3141", 1.0865: "1.0865", 5.5: "5.50", 12: "12.00", -3.5: "−3.50", 0: "0.00"} {
		if got := Price(v); got != want {
			t.Errorf("Price(%v) = %q, want %q", v, got, want)
		}
	}
	for v, want := range map[float64]string{1.2e12: "1.2T", 3.4e11: "340B", 5.61e7: "56.1M", 12345: "12.3K", 950: "950", 54.321: "54.3", -0.5321: "−0.53", 1e10: "10B", 2.5e3: "2.5K", 0: "0"} {
		if got := Amount(v); got != want {
			t.Errorf("Amount(%v) = %q, want %q", v, got, want)
		}
	}
	for v, want := range map[float64]string{1.234: "+1.23%", -10.356: "−10.36%", 0: "0.00%", 0.001: "0.00%", -0.004: "0.00%"} {
		if got, _ := Percent(v); got != want {
			t.Errorf("Percent(%v) = %q, want %q", v, got, want)
		}
	}
	// A statement's figures: always two decimals, a narrow space before the letter.
	for v, want := range map[float64]string{394.33e9: "394.33\u202fB", 97e9: "97.00\u202fB", -565e6: "−565.00\u202fM", 6.11: "6.11", 0: "0.00",
		-245.232e9: "−245.23\u202fB", 999_999e6: "1.00\u202fT", 4.2e12: "4.20\u202fT", -0.001: "0.00", 12_345: "12.35\u202fK", math.NaN(): "—"} {
		if got := Figure(v); got != want {
			t.Errorf("Figure(%v) = %q, want %q", v, got, want)
		}
	}
	// A number that rounds up to a thousand of its unit is written in the next one.
	for v, want := range map[float64]string{999_950: "1M", 999.7: "1K", 999_999_999_999.9: "1T", -999_960_000: "−1B", 999_400: "999K"} {
		if got := Amount(v); got != want {
			t.Errorf("Amount(%v) = %q, want %q", v, got, want)
		}
	}
	// No value is written as the app's other tables write none.
	if got, d := Percent(math.NaN()); got != "—" || d != 0 {
		t.Errorf("Percent(NaN) = %q, %d, want \"—\", 0", got, d)
	}
	if _, d := Percent(2); d != 1 {
		t.Error("a rise isn't up")
	}
	if _, d := Percent(-2); d != -1 {
		t.Error("a fall isn't down")
	}
	if Ticker("US:AAPL") != "AAPL" || Ticker("BTCUSDT") != "BTCUSDT" || Grouped("1234567.5") != "1,234,567.5" {
		t.Error("Ticker or Grouped is wrong")
	}
}

// A statement's or a report's figure is written as tradingview.com's legend writes a volume (measurements 29.1:
// up to two decimals and a space before the letter, "37.18 K", "4.49 T"), and one under a thousand with two
// decimals, as an EPS is.
func TestMoney(t *testing.T) {
	for v, want := range map[float64]string{416.2e9: "416.2 B", 124.3e9: "124.3 B", 391e9: "391 B", 3.88e12: "3.88 T", -1.5e6: "−1.5 M", 6.08: "6.08",
		-0.05: "−0.05", 0: "0.00", 37180: "37.18 K", 999.996: "1 K", 999_996_000: "1 B", math.NaN(): "—"} {
		if got := Money(v); got != want {
			t.Errorf("Money(%v) = %q, want %q", v, got, want)
		}
	}
}
