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
		{orphan, "9 on (missing)"},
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
		{self, "9 on SMA"},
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

// The legend's inputs have the price source among them, in the definition's order, as TradingView's legend
// has "EMA 9 close" (measurements file, 20.3), or in TradingView's own where that was read: "RSI 14 close",
// "MACD close 12 26 9" (49.2). An indicator source stays " on" its parent.
func TestLegendArgs(t *testing.T) {
	lib := Registry{}
	ema := spec("e", "ema", map[string]any{"length": 21.0})
	emaHigh := spec("h", "ema", map[string]any{"length": 9.0, "source": "high"})
	rsi := spec("r", "rsi", nil)
	sma := spec("s", "sma", map[string]any{"length": 5.0, "source": "ind:r:value"})
	macd := spec("m", "macd", nil)
	rsiDay := spec("d", "rsi", nil)
	rsiDay.TF = "1D"
	all := []Spec{ema, emaHigh, rsi, sma, macd, rsiDay}
	for _, c := range []struct {
		sp   Spec
		want string
	}{
		{ema, "21 close"},
		{emaHigh, "9 high"},
		{rsi, "14 close"},
		{sma, "5 on RSI 14 close"},
		{macd, "close 12 26 9"},
		{rsiDay, "14 close (1D)"},
	} {
		if got := LegendArgs(lib, c.sp, all, "1h"); got != c.want {
			t.Errorf("LegendArgs(%s %v) = %q, want %q", c.sp.ID, c.sp.Params, got, c.want)
		}
	}
	// The settings' list of sources keeps the browser's label, without the source.
	if got := ParamsLabel(lib, ema, all, "1h"); got != "21" {
		t.Errorf("ParamsLabel(ema) = %q", got)
	}
}

// Ruling 1b-AD: an indicator on the price pane has the symbol's precision (0), an oscillator such as the
// RSI 2 decimals, and one in prices in its own pane (MACD) the symbol's too.
func TestPrecision(t *testing.T) {
	for id, want := range map[string]int{"ema": 0, "bb": 0, "vwap": 0, "rsi": 2, "stoch": 2, "cci": 2, "mfi": 2, "willr": 2, "macd": 0, "atr": 0, "mom": 0} {
		d, ok := Registry{}.Get(id)
		if !ok {
			t.Fatalf("no %s", id)
		}
		if got := Precision(d); got != want {
			t.Errorf("Precision(%s) = %d, want %d", id, got, want)
		}
	}
	for id := range fixedPrecision {
		if d, ok := (Registry{}).Get(id); !ok || d.Overlay || d.VolumeFormat {
			t.Errorf("%s in fixedPrecision: known %v, overlay %v, volumes %v", id, ok, d.Overlay, d.VolumeFormat)
		}
	}
	if got := Precision(ta.Def{ID: "custom:mine"}); got != 0 {
		t.Errorf("a custom indicator's precision is %d, want the symbol's", got)
	}
}

// What 365 becomes on weekly charts is in the settings, not in the legend.
func TestTheLabelOfHistoricalVolatility(t *testing.T) {
	for want, params := range map[string]map[string]any{"10 365": nil, "20 365": {"length": 20.0, "weekly": "365"}} {
		sp := spec("h", "hv", params)
		if got, args := ParamsLabel(Registry{}, sp, nil, "1W"), LegendArgs(Registry{}, sp, nil, "1W"); got != want || args != want {
			t.Errorf("%q and %q, want %q", got, args, want)
		}
	}
}
