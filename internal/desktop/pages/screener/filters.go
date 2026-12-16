package screener

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"tradecraft/internal/backtest"
	"tradecraft/internal/market"
)

// customName is the name of our own pill, which keeps the rule scan of today's screener.
const customName = "Custom condition"

// preset is a row of a pill's menu: a name over a hint, as tradingview.com's two-line options (32.9).
type preset struct {
	Name, Hint string
	Filter     market.ScreenFilter
}

// filterDef is a filter pill and its menu: the column it filters, its name as TradingView's pill has it,
// the operators "Manual setup" offers, and the presets. Column "" is the custom condition.
//
// The pills' names and the market cap's presets are TradingView's; the other presets are proposals (P):
// their menus weren't read one by one (32.9 has the Price menu's only).
type filterDef struct {
	Column, Name string
	Ops          []string
	Presets      []preset
	// Kind is how the column's numbers read, as market.Column's: "price", "percent", "number", "money",
	// "rating", "text".
	Kind string
}

// The operators of a number's and a text's Manual setup.
var (
	scrNumberOps = []string{">", ">=", "<", "<=", "between"}
	scrTextOps   = []string{"is"}
)

func scrAbove(col string, v float64) market.ScreenFilter {
	return market.ScreenFilter{Column: col, Op: ">", Value: v}
}
func scrBelow(col string, v float64) market.ScreenFilter {
	return market.ScreenFilter{Column: col, Op: "<", Value: v}
}
func scrAtMost(col string, v float64) market.ScreenFilter {
	return market.ScreenFilter{Column: col, Op: "<=", Value: v}
}
func scrAtLeast(col string, v float64) market.ScreenFilter {
	return market.ScreenFilter{Column: col, Op: ">=", Value: v}
}
func scrBetween(col string, a, b float64) market.ScreenFilter {
	return market.ScreenFilter{Column: col, Op: "between", Value: a, Value2: b}
}

// scrFilterDefs is the pills, in TradingView's order where it has them (32.9: Price, Chg %, Mkt cap, …,
// Sector), then ours for the columns it has under other pills.
var scrFilterDefs = []filterDef{
	{Column: "close", Name: "Price", Kind: "price", Ops: scrNumberOps, Presets: []preset{
		{"Above 100", "", scrAbove("close", 100)},
		{"10 to 100", "", scrBetween("close", 10, 100)},
		{"10 and below", "", scrAtMost("close", 10)},
		{"5 and below", "", scrAtMost("close", 5)},
	}},
	{Column: "change", Name: "Chg %", Kind: "percent", Ops: scrNumberOps, Presets: []preset{
		{"Above 5%", "", scrAbove("change", 5)},
		{"0% to 5%", "", scrBetween("change", 0, 5)},
		{"−5% to 0%", "", scrBetween("change", -5, 0)},
		{"Below −5%", "", scrBelow("change", -5)},
	}},
	{Column: "market_cap", Name: "Mkt cap", Kind: "money", Ops: scrNumberOps, Presets: []preset{
		{"Mega", "200B USD and above", scrAtLeast("market_cap", 2e11)},
		{"Large", "10B to 200B USD", scrBetween("market_cap", 1e10, 2e11)},
		{"Mid", "2B to 10B USD", scrBetween("market_cap", 2e9, 1e10)},
		{"Small", "300M to 2B USD", scrBetween("market_cap", 3e8, 2e9)},
		{"Micro", "50M to 300M USD", scrBetween("market_cap", 5e7, 3e8)},
		{"Nano", "50M USD and below", scrAtMost("market_cap", 5e7)},
	}},
	{Column: "sector", Name: "Sector", Kind: "text", Ops: scrTextOps},
	{Column: "volume", Name: "Vol", Kind: "number", Ops: scrNumberOps, Presets: []preset{
		{"Above 10M", "", scrAbove("volume", 1e7)},
		{"1M to 10M", "", scrBetween("volume", 1e6, 1e7)},
		{"Below 1M", "", scrBelow("volume", 1e6)},
	}},
	{Column: "rsi", Name: "RSI (14)", Kind: "number", Ops: scrNumberOps, Presets: []preset{
		{"Overbought", "Above 70", scrAbove("rsi", 70)},
		{"Neutral", "30 to 70", scrBetween("rsi", 30, 70)},
		{"Oversold", "Below 30", scrBelow("rsi", 30)},
	}},
	{Column: "rating", Name: "Tech rating", Kind: "rating", Ops: scrNumberOps, Presets: []preset{
		{"Strong buy", "", scrAtLeast("rating", 0.5)},
		{"Buy", "", scrBetween("rating", 0.1, 0.5)},
		{"Neutral", "", scrBetween("rating", -0.1, 0.1)},
		{"Sell", "", scrBetween("rating", -0.5, -0.1)},
		{"Strong sell", "", scrAtMost("rating", -0.5)},
	}},
	{Column: "ema50_dist", Name: "EMA (50)", Kind: "percent", Ops: scrNumberOps, Presets: []preset{
		{"Price above", "The price is over its 50-day average", scrAbove("ema50_dist", 0)},
		{"Price below", "The price is under its 50-day average", scrBelow("ema50_dist", 0)},
	}},
	{Column: "sma200_dist", Name: "SMA (200)", Kind: "percent", Ops: scrNumberOps, Presets: []preset{
		{"Price above", "The price is over its 200-day average", scrAbove("sma200_dist", 0)},
		{"Price below", "The price is under its 200-day average", scrBelow("sma200_dist", 0)},
	}},
	{Column: "macd", Name: "MACD level", Kind: "number", Ops: scrNumberOps, Presets: []preset{
		{"Above 0", "", scrAbove("macd", 0)},
		{"Below 0", "", scrBelow("macd", 0)},
	}},
}

// scrCustomRules are the custom pill's presets, in the rule builder's format.
var scrCustomRules = []struct{ name, hint, rules string }{
	{"RSI below 30", "On the last daily bar", `{"indicators":{"rsi":{"id":"rsi","params":{"length":14}}},"rules":[{"left":"rsi","op":"<","right":30}]}`},
	{"RSI above 70", "On the last daily bar", `{"indicators":{"rsi":{"id":"rsi","params":{"length":14}}},"rules":[{"left":"rsi","op":">","right":70}]}`},
	{"Price crossed above its 50-day EMA", "On the last daily bar", `{"indicators":{"ema":{"id":"ema","params":{"length":50}}},"rules":[{"left":"close","op":"crossesAbove","right":"ema"}]}`},
	{"MACD crossed above its signal", "On the last daily bar", `{"indicators":{"macd":{"id":"macd","params":{}}},"rules":[{"left":"macd.macd","op":"crossesAbove","right":"macd.signal"}]}`},
}

// scrCustomDef is the Custom condition pill.
func scrCustomDef() filterDef {
	d := filterDef{Name: customName}
	for _, r := range scrCustomRules {
		d.Presets = append(d.Presets, preset{r.name, r.hint, market.ScreenFilter{Rules: []byte(r.rules)}})
	}
	return d
}

// scrFilterDef is the pill of the column, "" for the custom condition.
func scrFilterDef(column string) (filterDef, bool) {
	if column == "" {
		return scrCustomDef(), true
	}
	for _, d := range scrFilterDefs {
		if d.Column == column {
			return d, true
		}
	}
	return filterDef{}, false
}

// scrFiltersFor is the pills a market is offered: those whose column a source of the market fills and no
// answer came without (lacking), and the custom condition last.
func scrFiltersFor(mkt string, lacking map[string]bool) []filterDef {
	var out []filterDef
	for _, d := range scrFilterDefs {
		if scrFills(mkt, d.Column) && !lacking[d.Column] {
			out = append(out, d)
		}
	}
	return append(out, scrCustomDef())
}

// manual is Manual setup's filter: the column with the operator and what was typed, b for the other end of
// "between". A number may end in K, M, B or T and in %, and have its minus typed either way.
func (d filterDef) manual(op, a, b string) (market.ScreenFilter, error) {
	if !slices.Contains(d.Ops, op) {
		return market.ScreenFilter{}, errors.New("This filter has no " + strconv.Quote(op) + ".")
	}
	if d.Kind == "text" {
		text := strings.TrimSpace(a)
		if text == "" {
			return market.ScreenFilter{}, errors.New("Type what the " + strings.ToLower(d.Name) + " is.")
		}
		return market.ScreenFilter{Column: d.Column, Op: op, Text: text}, nil
	}
	v, err := scrParseAmount(a)
	if err != nil {
		return market.ScreenFilter{}, err
	}
	f := market.ScreenFilter{Column: d.Column, Op: op, Value: v}
	if op == "between" {
		if f.Value2, err = scrParseAmount(b); err != nil {
			return market.ScreenFilter{}, err
		}
		if f.Value > f.Value2 {
			f.Value, f.Value2 = f.Value2, f.Value
		}
	}
	return f, nil
}

// scrParseAmount reads a typed number: "10B", "1.5k", "−2", "3%", "1,200".
func scrParseAmount(s string) (float64, error) {
	s = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), " ", "")
	s = strings.TrimSuffix(strings.ReplaceAll(s, "−", "-"), "%")
	if s == "" {
		return 0, errors.New("Type a number.")
	}
	mult := 1.0
	switch s[len(s)-1] {
	case 'k', 'K':
		mult = 1e3
	case 'm', 'M':
		mult = 1e6
	case 'b', 'B':
		mult = 1e9
	case 't', 'T':
		mult = 1e12
	}
	if mult != 1 {
		s = s[:len(s)-1]
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errors.New("That isn't a number: 10B, 1.5M, 250 and −2 are.")
	}
	return v * mult, nil
}

// scrCustomFilter is the custom condition for what was typed in "Edit as JSON": the rule builder's
// { indicators, rules }, checked as the source checks it, so that what can't be read is said before
// anything is asked.
func scrCustomFilter(text string) (market.ScreenFilter, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return market.ScreenFilter{}, errors.New("Type the condition: { \"indicators\": {…}, \"rules\": […] }.")
	}
	body, err := backtest.Decode([]byte(text))
	if err != nil {
		return market.ScreenFilter{}, errors.New("That isn't JSON.")
	}
	rules, ok := backtest.Prop(body, "rules").([]any)
	if !ok || len(rules) == 0 {
		return market.ScreenFilter{}, errors.New("A condition needs { \"indicators\": {…}, \"rules\": […] } with a rule.")
	}
	var indicators any
	if v := backtest.Prop(body, "indicators"); backtest.Truthy(v) {
		indicators = v
	}
	trial := backtest.ConditionFn(nil, indicators, backtest.On("", "1D"))
	for _, rule := range rules {
		if _, err := trial(rule); err != nil {
			return market.ScreenFilter{}, errors.New("A rule can't be read: " + err.Error())
		}
	}
	return market.ScreenFilter{Rules: []byte(text)}, nil
}

// scrPillText is what a pill says: its name, and with a filter what the filter keeps ("Mkt cap > 10B").
func scrPillText(d filterDef, f *market.ScreenFilter) string {
	if f == nil || d.Column == "" {
		return d.Name
	}
	num := func(v float64) string { return scrFilterNumber(d.Kind, v) }
	switch f.Op {
	case "between":
		return d.Name + " " + num(f.Value) + " to " + num(f.Value2)
	case "is", "=":
		if d.Kind == "text" {
			return d.Name + " " + f.Text
		}
		return d.Name + " = " + num(f.Value)
	case ">=":
		return d.Name + " ≥ " + num(f.Value)
	case "<=":
		return d.Name + " ≤ " + num(f.Value)
	}
	return d.Name + " " + f.Op + " " + num(f.Value)
}

// scrFilterNumber is a filter's number as its pill and its field write it: 10B, 1.5M, −2.
func scrFilterNumber(kind string, v float64) string {
	if kind == "money" || kind == "number" {
		return scrAmount(v)
	}
	return scrMinus(strconv.FormatFloat(v, 'f', -1, 64))
}

// scrMinus writes a number's minus as tradingview.com does, with U+2212.
func scrMinus(s string) string {
	if strings.HasPrefix(s, "-") {
		return "−" + s[1:]
	}
	return s
}

// scrAmount is a large number as the table writes it: 1.2T, 340B, 5.61M, 12.3K, and 950 as it is.
func scrAmount(v float64) string {
	a := math.Abs(v)
	unit, suffix := 1.0, ""
	switch {
	case a >= 1e12:
		unit, suffix = 1e12, "T"
	case a >= 1e9:
		unit, suffix = 1e9, "B"
	case a >= 1e6:
		unit, suffix = 1e6, "M"
	case a >= 1e3:
		unit, suffix = 1e3, "K"
	}
	x := a / unit
	decimals := 2
	switch {
	case x >= 100:
		decimals = 0
	case x >= 10:
		decimals = 1
	}
	s := strconv.FormatFloat(x, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if v < 0 && s != "0" {
		s = "−" + s
	}
	return s + suffix
}
