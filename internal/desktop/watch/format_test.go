package watch

import (
	"math"
	"testing"
)

// The expected strings are what web/js/api.js prints in Node 24 (en-US): fmtPrice rounds with
// toLocaleString, which rounds the number's shortest decimal form half away from zero; fmtNum and fmtPct
// round with toFixed, which rounds the exact binary value.
func TestFormatPrice(t *testing.T) {
	for _, c := range []struct {
		v    float64
		want string
	}{
		{67000.5, "67,000.50"},
		{1.23456, "1.2346"},
		{0.012345678, "0.012346"},
		{0.00001234, "0.00001234"},
		{1234567, "1.23M"},
		{math.NaN(), "—"},
		{math.Inf(1), "—"},
		{math.Inf(-1), "—"},
		{0, "0.00"},
		{math.Copysign(0, -1), "-0.00"},
		{1, "1.00"},
		{1.5, "1.50"},
		{0.1, "0.10"},
		{0.01, "0.01"},
		{12.5, "12.50"},
		{100, "100.00"},
		{1234.5, "1,234.50"},
		{-1234.5, "-1,234.50"},
		{-0.0031, "-0.0031"},
		{1.005, "1.005"},
		{2.675, "2.675"},
		{1.0000049999, "1.00"},
		{1e-9, "0.00"},
		{-1e-9, "-0.00"},
		{5e-9, "0.00000001"},
		{-5e-9, "-0.00000001"},
		{1.5e-8, "0.00000002"},
		{5e-324, "0.00"},
		// Ties of the shortest form go away from zero, though 100.005 is a little under it in binary.
		{100.005, "100.01"},
		{100.125, "100.13"},
		{1.00005, "1.0001"},
		{1.23455, "1.2346"},
		{0.0123455, "0.012346"},
		{0.123456785, "0.123457"},
		{1000.125, "1,000.13"},
		{123456.785, "123,456.79"},
		{999.995, "1,000.00"},
		{99.99995, "100.00"},
		{999999.995, "1,000,000.00"},
		{999999.999, "1,000,000.00"},
		// From a million up, fmtNum: toFixed on the exact quotient, so 1.005 (just under) goes down and
		// 1.125 (exact) goes up.
		{1005000, "1.00M"},
		{1015000, "1.01M"},
		{1125000, "1.13M"},
		{-1125000, "-1.13M"},
		{-1005000, "-1.00M"},
		{-2.5e6, "-2.50M"},
		{23450000, "23.45M"},
		{9999995, "10.00M"},
		{4.56e9, "4.56B"},
		{7.89e12, "7.89T"},
		{999999999999999, "1000.00T"},
		{1e15, "1000.00T"},
	} {
		if got := FormatPrice(c.v); got != c.want {
			t.Errorf("FormatPrice(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}

func TestFormatChange(t *testing.T) {
	for _, c := range []struct {
		v    float64
		want string
	}{
		{12.5, "+12.50"},
		{-0.0031, "-0.0031"},
		{1234.5, "+1,234.50"},
		{-1234.5, "-1,234.50"},
		{1.23456, "+1.2346"},
		{0, "+0.00"},
		{math.Copysign(0, -1), "+0.00"},
		{-1e-9, "-0.00"},
		{2.5e6, "+2.50M"},
		{-2.5e6, "-2.50M"},
		{math.NaN(), "—"},
		{math.Inf(-1), "—"},
	} {
		if got := FormatChange(c.v); got != c.want {
			t.Errorf("FormatChange(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}

func TestFormatPct(t *testing.T) {
	for _, c := range []struct {
		v    float64
		want string
	}{
		{1.234, "+1.23%"},
		{-0.5, "-0.50%"},
		{0, "+0.00%"},
		{math.Copysign(0, -1), "+0.00%"},
		{-0.001, "-0.00%"},
		{0.005, "+0.01%"},
		{1.005, "+1.00%"},
		{0.125, "+0.13%"},
		{-0.125, "-0.13%"},
		{0.015, "+0.01%"},
		{-0.015, "-0.01%"},
		{-12.345, "-12.35%"},
		{100, "+100.00%"},
		{12345.678, "+12345.68%"},
		{-1e-20, "-0.00%"},
		{math.NaN(), "—"},
		{math.Inf(1), "—"},
	} {
		if got := FormatPct(c.v); got != c.want {
			t.Errorf("FormatPct(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}

// A change has its price's decimals, as tradingview.com's watchlist shows it.
func TestFormatChangeAs(t *testing.T) {
	for _, tc := range []struct {
		v          float64
		last, want string
	}{
		{-74.4291, "7,222.54", "-74.43"},
		{1.5905, "23.26", "+1.59"},
		{-0.000634, "1.08645", "-0.00063"},
		{1455.578, "47,884.32", "+1,455.58"},
		{0, "100.00", "+0.00"},
		{-0.004, "100.00", "-0.00"},
		{12.5, "0.00001234", "+12.50000000"},
		{25000, "1.25M", "+25,000.00"}, // the short form has no decimals to go by
		{-170.6, "12,705", "-171"},
		{1034.2, "56,475", "+1,034"},
		{1.5, "—", "+1.50"},
		{math.NaN(), "100.00", "—"},
		{math.Inf(1), "100.00", "—"},
	} {
		if got := FormatChangeAs(tc.v, tc.last); got != tc.want {
			t.Errorf("FormatChangeAs(%v, %q) = %q, want %q", tc.v, tc.last, got, tc.want)
		}
	}
}
