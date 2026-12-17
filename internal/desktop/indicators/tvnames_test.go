package indicators

import (
	"strings"
	"testing"
	"unicode"

	"tradecraft/internal/ta"
)

// Every indicator of the library has a name for the Indicators dialog, in sentence case: its first letter
// is a capital or a digit, and a word after the first starts small unless it is a name or an abbreviation.
func TestEveryIndicatorHasATitle(t *testing.T) {
	names := map[string]bool{
		"Legoux": true, "Bands": true, "BandWidth": true, "Kroll": true, "RSI": true, "SAR": true, "VWAP": true,
		"(VPVR)": true, "(SVP)": true, "(FRVP)": true,
	}
	for _, d := range ta.All() {
		title, ok := titles[d.ID]
		if !ok {
			t.Errorf("%s (%q) has no title", d.ID, d.Name)
			continue
		}
		if Title(d) != title {
			t.Errorf("Title(%s) = %q", d.ID, Title(d))
		}
		for i, w := range strings.Fields(title) {
			r := []rune(w)[0]
			if i == 0 && !unicode.IsUpper(r) && !unicode.IsDigit(r) {
				t.Errorf("%q doesn't start with a capital", title)
			}
			if i > 0 && unicode.IsUpper(r) && !names[w] {
				t.Errorf("%q has %q in title case", title, w)
			}
		}
	}
	for id := range titles {
		if _, ok := ta.Get(id); !ok {
			t.Errorf("a title for %q, which the library doesn't have", id)
		}
	}
	if got := Title(ta.Def{ID: "custom:mine", Name: "My Own Thing"}); got != "My Own Thing" {
		t.Errorf("a custom indicator is listed as %q", got)
	}
}

// TradingView's names, as its Indicators dialog had them on 2026-12-17 (measurements 49.2).
func TestTitlesAreTradingViews(t *testing.T) {
	for id, want := range map[string]string{
		"rsi": "Relative strength index", "macd": "Moving average convergence divergence",
		"ema": "Exponential moving average", "sma": "Simple moving average",
		"vwap": "Volume-weighted average price", "bb": "Bollinger Bands",
	} {
		d, _ := ta.Get(id)
		if got := Title(d); got != want {
			t.Errorf("Title(%s) = %q, want %q", id, got, want)
		}
	}
}

// A study's head in the Data Window is TradingView's: the short name and the inputs in brackets (49.2).
func TestWindowTitle(t *testing.T) {
	lib := Registry{}
	rsi := spec("r", "rsi", nil)
	onRSI := spec("s", "sma", map[string]any{"length": 5.0, "source": "ind:r:value"})
	rsiDay := spec("d", "rsi", nil)
	rsiDay.TF = "1D"
	all := []Spec{rsi, onRSI, rsiDay}
	for _, c := range []struct {
		sp   Spec
		want string
	}{
		{rsi, "RSI (14, close)"},
		{spec("m", "macd", nil), "MACD (close, 12, 26, 9)"},
		{spec("b", "bb", nil), "BB (20, SMA, close, 2)"},
		{spec("e", "ema", map[string]any{"length": 20.0}), "EMA (20, close)"},
		{spec("a", "sma", map[string]any{"length": 50.0}), "SMA (50, close)"},
		{spec("v", "vwap", nil), "VWAP (Session)"},
		{spec("w", "vwap", map[string]any{"anchor": "week"}), "VWAP (Week)"},
		{spec("o", "volume", nil), "Volume (20)"},
		{onRSI, "SMA (5, on RSI 14 close)"},
		{rsiDay, "RSI (14, close, 1D)"},
	} {
		if got := WindowTitle(lib, c.sp, all, "1h"); got != c.want {
			t.Errorf("WindowTitle(%s %v) = %q, want %q", c.sp.ID, c.sp.Params, got, c.want)
		}
	}
	if got := WindowTitle(lib, spec("x", "nothing", nil), nil, "1h"); got != "" {
		t.Errorf("an unknown indicator's head is %q", got)
	}
}

// An input TradingView's label leaves out shows while it isn't the indicator's own value: an RSI with
// another smoothing, a VWAP of another source.
func TestTheLegendShowsAChangedHiddenInput(t *testing.T) {
	lib := Registry{}
	for _, c := range []struct {
		sp   Spec
		want string
	}{
		{spec("r", "rsi", map[string]any{"maLength": 14.0}), "14 close"},
		{spec("r", "rsi", map[string]any{"maLength": 21.0}), "14 close 21"},
		{spec("r", "rsi", map[string]any{"maLength": 0.0}), "14 close 0"},
		{spec("v", "vwap", nil), "Session"},
		{spec("v", "vwap", map[string]any{"source": "close", "anchor": "week"}), "close Week"},
	} {
		if got := LegendArgs(lib, c.sp, nil, "1h"); got != c.want {
			t.Errorf("LegendArgs(%s %v) = %q, want %q", c.sp.ID, c.sp.Params, got, c.want)
		}
	}
	if got := WindowTitle(lib, spec("r", "rsi", map[string]any{"maLength": 21.0}), nil, "1h"); got != "RSI (14, close, 21)" {
		t.Errorf("the window's head is %q", got)
	}
}
