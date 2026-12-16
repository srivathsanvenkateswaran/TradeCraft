package screener

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"tradecraft/internal/backtest"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// A pill's menu builds a filter: a preset as TradingView's, and Manual setup with an operator and what was
// typed, where 10B is ten billion and a minus may be typed either way.
func TestAPillsMenuBuildsAFilter(t *testing.T) {
	cap, ok := scrFilterDef("market_cap")
	if !ok || cap.Name != "Mkt cap" {
		t.Fatalf("no Mkt cap pill: %+v", cap)
	}
	f, err := cap.manual(">", "10B", "")
	if err != nil || !reflect.DeepEqual(f, market.ScreenFilter{Column: "market_cap", Op: ">", Value: 1e10}) {
		t.Errorf("Market cap > 10B is %+v, %v", f, err)
	}
	if got := scrPillText(cap, &f); got != "Mkt cap > 10B" {
		t.Errorf("the pill says %q", got)
	}
	chg, _ := scrFilterDef("change")
	f, err = chg.manual("between", "−2", "2")
	if err != nil || !reflect.DeepEqual(f, market.ScreenFilter{Column: "change", Op: "between", Value: -2, Value2: 2}) {
		t.Errorf("Change %% between −2 and 2 is %+v, %v", f, err)
	}
	if got := scrPillText(chg, &f); got != "Chg % −2 to 2" {
		t.Errorf("the pill says %q", got)
	}
	if got := scrPillText(chg, nil); got != "Chg %" {
		t.Errorf("a pill without a filter says %q", got)
	}
	// TradingView's presets for the market cap, each a filter.
	var names []string
	for _, p := range cap.Presets {
		names = append(names, p.Name)
		if p.Filter.Column != "market_cap" || !slices.Contains(cap.Ops, p.Filter.Op) {
			t.Errorf("the preset %q is %+v", p.Name, p.Filter)
		}
	}
	if !slices.Equal(names, []string{"Mega", "Large", "Mid", "Small", "Micro", "Nano"}) {
		t.Errorf("the presets are %v", names)
	}
	if p := cap.Presets[1]; p.Hint != "10B to 200B USD" || p.Filter.Value != 1e10 || p.Filter.Value2 != 2e11 || p.Filter.Op != "between" {
		t.Errorf("Large is %+v", p)
	}
	// What can't be read is said, and builds nothing.
	for _, bad := range [][3]string{{">", "", ""}, {">", "ten", ""}, {"between", "1", ""}, {"~", "1", ""}} {
		if _, err := cap.manual(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("%v built a filter", bad)
		}
	}
	// A text column is filtered by is.
	sec, _ := scrFilterDef("sector")
	if f, err := sec.manual("is", " Technology ", ""); err != nil || !reflect.DeepEqual(f, market.ScreenFilter{Column: "sector", Op: "is", Text: "Technology"}) {
		t.Errorf("Sector is Technology: %+v, %v", f, err)
	}
	// A pill is offered only for a column the market fills.
	var crypto []string
	for _, d := range scrFiltersFor("crypto-pairs", nil) {
		crypto = append(crypto, d.Name)
	}
	if slices.Contains(crypto, "Mkt cap") || slices.Contains(crypto, "Sector") || !slices.Contains(crypto, "Price") || crypto[len(crypto)-1] != customName {
		t.Errorf("the crypto pairs' pills are %v", crypto)
	}
	// And not for one a source's answer came without.
	for _, d := range scrFiltersFor("us", map[string]bool{"market_cap": true}) {
		if d.Column == "market_cap" {
			t.Error("a pill for a column the source didn't fill")
		}
	}
}

// scrRSIBars is n daily bars that fall (or rise) by step a day, so that the RSI ends low (or high).
func scrRSIBars(n int, start, step float64) []series.Candle {
	bars := make([]series.Candle, n)
	p := start
	for i := range bars {
		// A small wiggle, so that the RSI has gains and losses to average.
		w := 0.3 * math.Sin(float64(i))
		bars[i] = series.Candle{Time: int64(1700000000 + i*86400), Open: p, High: p + 1, Low: p - 1, Close: p + step + w, Volume: 1000}
		p += step
	}
	return bars
}

// The Custom condition pill, which is ours, holds the rule builder's { indicators, rules } as today's
// screener and /api/scan take them. Its "RSI below 30" passes the bars that /api/scan's own test passes:
// both build the rule with backtest.ConditionFn.
func TestTheCustomConditionPill(t *testing.T) {
	def := scrCustomDef()
	if def.Column != "" || def.Name != customName || len(def.Presets) == 0 || def.Presets[0].Name != "RSI below 30" {
		t.Fatalf("the custom pill is %+v", def)
	}
	f := def.Presets[0].Filter
	if f.Column != "" || len(f.Rules) == 0 {
		t.Fatalf("the preset is %+v", f)
	}
	if got := scrPillText(def, &f); got != customName {
		t.Errorf("the pill says %q", got)
	}
	body, err := backtest.Decode(f.Rules)
	if err != nil {
		t.Fatal(err)
	}
	rules, _ := backtest.Prop(body, "rules").([]any)
	if len(rules) != 1 {
		t.Fatalf("the rules are %s", f.Rules)
	}
	pass := func(bars []series.Candle) bool {
		test, err := backtest.ConditionFn(bars, backtest.Prop(body, "indicators"), backtest.On("X", "1D"))(rules[0])
		if err != nil {
			t.Fatal(err)
		}
		ok, err := test(len(bars) - 1)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	// /api/scan's body for rsi < 30, written as its documentation does.
	scan, _ := backtest.Decode([]byte(`{"indicators":{"rsi":{"id":"rsi","params":{"length":14}}},"rules":[{"left":"rsi","op":"<","right":30}]}`))
	scanRules := backtest.Prop(scan, "rules").([]any)
	scanPass := func(bars []series.Candle) bool {
		test, err := backtest.ConditionFn(bars, backtest.Prop(scan, "indicators"), backtest.On("X", "1D"))(scanRules[0])
		if err != nil {
			t.Fatal(err)
		}
		ok, _ := test(len(bars) - 1)
		return ok
	}
	falling, rising := scrRSIBars(120, 400, -2), scrRSIBars(120, 100, 2)
	if !pass(falling) || pass(rising) || pass(falling) != scanPass(falling) || pass(rising) != scanPass(rising) {
		t.Errorf("RSI below 30: falling %v (scan %v), rising %v (scan %v)", pass(falling), scanPass(falling), pass(rising), scanPass(rising))
	}

	// What is typed in "Edit as JSON" is checked as the source checks it, before it is sent.
	if _, err := scrCustomFilter(`{"rules":[{"left":"close","op":">","right":10}]}`); err != nil {
		t.Errorf("a plain rule isn't taken: %v", err)
	}
	for _, bad := range []string{``, `{`, `{"rules":[]}`, `{"indicators":{}}`, `{"rules":[{"left":"nope","op":">","right":1}]}`} {
		if _, err := scrCustomFilter(bad); err == nil {
			t.Errorf("%q was taken as a custom condition", bad)
		}
	}
}
