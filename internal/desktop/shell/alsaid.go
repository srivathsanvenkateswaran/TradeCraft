package shell

import (
	"regexp"
	"strconv"
	"strings"
)

// What an alert says, in tradingview.com's words (measurements 50.2): "BTCUSDT Crossing 46,020.00", the
// price with its thousands apart and two decimals at least. An alert keeps an empty message until its owner
// writes one, so this text follows the alert's price when its line is dragged, as TradingView's message does.

// alNum is a condition's number as a row, a line's label and a toast write it: thousands apart, and no
// fewer than two decimals.
func alNum(v float64) string {
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if _, frac, _ := strings.Cut(text, "."); len(frac) < 2 {
		text = strconv.FormatFloat(v, 'f', 2, 64)
	}
	return grouped(text)
}

// alGroupedText is a number as it was typed, written as alNum writes it; anything else as it is.
func alGroupedText(text string) string {
	t := strings.ReplaceAll(strings.TrimSpace(text), ",", "")
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || t == "" {
		return text
	}
	return alNum(v)
}

// alEnginePrice is the end the engine puts on a fire's text: " (price 1.5)".
var alEnginePrice = regexp.MustCompile(`^(.*) \(price ([^()]*)\)$`)

// alEngineText takes the engine's frame off a log entry's text: "Alert: " before it, and after it the
// " (price 1.5)" of the entry's own price. A message that ends in such words of its owner's keeps them: only
// the end that says the entry's price is the engine's.
func alEngineText(e *alertEvent) string {
	text := strings.TrimPrefix(e.Text, "Alert: ")
	if m := alEnginePrice.FindStringSubmatch(text); m != nil && parseObj(e.Raw).has("price") {
		if v, err := strconv.ParseFloat(m[2], 64); err == nil && v == e.Price {
			return m[1]
		}
	}
	return text
}

// alPlainNum is a number as the engine writes it.
var alPlainNum = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// alEventText is what a log entry and a toast say of a fire, in tradingview.com's words (50.2): "BTCUSDT
// Crossing 46,144.41". It is made of what the entry has of the fire, never of the alert as it is now, so an
// entry keeps the level it fired at when the alert is moved or deleted later.
//
// An entry of an alert without a message has the conditions it fired on (the engine writes them into it), and
// says them as the alert's row does. An entry from before the engine wrote them has only its text,
// "BINANCE:BTCUSDT 1m: close Crossing 46144.41": the symbol and the interval go, a condition that starts
// with the price starts with the ticker, and a number that ends a condition is written as a row writes it.
// Nothing else of such a text is touched: another symbol's "BINANCE:ETHUSDT close" and a ticker of digits
// stay as they are. A message its owner wrote, and what the engine says when it turns an alert off, are as
// they are.
func (s *Shell) alEventText(e *alertEvent) string {
	text := alEngineText(e)
	if e.StopReason != "" || e.Symbol == "" {
		return text
	}
	if parseObj(e.Raw).has("conditions") {
		was := readAlert(e.Raw)
		was.Name, was.Message, was.Watchlist = "", "", ""
		if said := alertSummary(&was); said != "" {
			return said
		}
	}
	rest, ok := strings.CutPrefix(text, e.Symbol+" "+e.TF+": ")
	if !ok {
		return text
	}
	name := e.Symbol
	if strings.Contains(name, ":") {
		name = ticker(name)
	}
	joins := func(w string) bool { return w == "and" || w == "or" }
	words := strings.Split(rest, " ")
	for i, w := range words {
		switch {
		case w == "close" && (i == 0 || joins(words[i-1])):
			words[i] = name
		case alPlainNum.MatchString(w) && i > 0 && (i+1 == len(words) || joins(words[i+1]) || words[i+1] == "within"):
			if v, err := strconv.ParseFloat(w, 64); err == nil {
				words[i] = alNum(v)
			}
		}
	}
	return strings.Join(words, " ")
}

// alertSaid is an alert's message, else its conditions in words: what its row's first line, its line's
// label and its toast say.
func alertSaid(a *alertView) string {
	if a.Message != "" {
		return a.Message
	}
	named := *a
	named.Name = ""
	return alertSummary(&named)
}
