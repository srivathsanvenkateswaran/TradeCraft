package indicators

import (
	"testing"
	"time"

	"tradecraft/internal/ta"
)

func TestShortName(t *testing.T) {
	for name, want := range map[string]string{
		"Exponential Moving Average (EMA)":              "EMA",
		"MACD":                                          "MACD",
		"Volume Profile, visible range (VPVR)":          "VPVR",
		"Volume Profile, fixed range / anchored (FRVP)": "FRVP",
		"Bands (BB / Width)":                            "BB",
		"Foo (bar) baz":                                 "Foo (bar) baz",
		"Empty ( / x)":                                  "Empty ( / x)",
		"Two (a) (b)":                                   "b",
	} {
		if got := ShortName(ta.Def{Name: name}); got != want {
			t.Errorf("ShortName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestParamsLabel(t *testing.T) {
	lib := Registry{}
	ema := spec("e", "ema", map[string]any{"length": 21.0})
	rsi := spec("r", "rsi", nil)
	sma := spec("s", "sma", map[string]any{"length": 5.0, "source": "ind:r:value"})
	rsiDay := spec("d", "rsi", map[string]any{"length": 14.0, "maLength": 14.0})
	rsiDay.TF = "1D"
	rsiSame := spec("h", "rsi", nil)
	rsiSame.TF = "1h"
	orphan := spec("o", "sma", map[string]any{"source": "ind:gone:value"})
	gone := spec("gone", "custom:gone", nil)
	onGone := spec("g", "sma", map[string]any{"length": 9.0, "source": "ind:gone:value"})
	frac := spec("f", "bb", map[string]any{"mult": 2.5})
	avwap := spec("a", "avwap", nil)
	anchored := spec("a2", "avwap", map[string]any{"anchor": float64(time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local).Unix())})
	frvp := spec("v", "frvp", nil)
	all := []Spec{ema, rsi, sma, rsiDay, orphan, gone, onGone}

	for _, c := range []struct {
		sp   Spec
		want string
	}{
		{ema, "21"},
		{rsi, "14 14"},
		{sma, "5 on RSI 14 14"},
		{rsiDay, "14 14 (1D)"},
		{rsiSame, "14 14"},
		{orphan, "20 on (missing)"},
		{onGone, "9 on (missing)"},
		{gone, ""},
		{frac, "20 2.5"},
		{avwap, "pick a bar 1 2"},
		{anchored, "7 Dec 2026 1 2"},
		{frvp, "pick a bar latest 24 70 70"},
	} {
		if got := ParamsLabel(lib, c.sp, all, "1h"); got != c.want {
			t.Errorf("ParamsLabel(%s %v) = %q, want %q", c.sp.ID, c.sp.Params, got, c.want)
		}
	}
}

func TestALabelCycleReadsOneRound(t *testing.T) {
	a := spec("a", "sma", map[string]any{"length": 5.0, "source": "ind:b:value"})
	b := spec("b", "sma", map[string]any{"length": 7.0, "source": "ind:a:value"})
	self := spec("s", "sma", map[string]any{"source": "ind:s:value"})
	all := []Spec{a, b, self}
	for _, c := range []struct {
		sp   Spec
		want string
	}{
		{a, "5 on SMA 7 on SMA"},
		{b, "7 on SMA 5 on SMA"},
		{self, "20 on SMA"},
	} {
		if got := ParamsLabel(Registry{}, c.sp, all, "1h"); got != c.want {
			t.Errorf("ParamsLabel(%s) = %q, want %q", c.sp.UID, got, c.want)
		}
	}
}

func TestJSNumbers(t *testing.T) {
	for v, want := range map[float64]string{21: "21", 2.5: "2.5", 0.1: "0.1", 1e21: "1e+21", 1.5e-7: "1.5e-7", -3: "-3"} {
		if got := jsString(v); got != want {
			t.Errorf("jsString(%v) = %q, want %q", v, got, want)
		}
	}
}
