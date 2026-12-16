package pages

import "testing"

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
