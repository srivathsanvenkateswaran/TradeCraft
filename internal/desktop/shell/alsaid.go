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

// alEngineText takes the engine's frame off a log entry's text: "Alert: " before it and " (price 1.5)"
// after it.
var alEnginePrice = regexp.MustCompile(` \(price [^()]*\)$`)

func alEngineText(text string) string {
	return alEnginePrice.ReplaceAllString(strings.TrimPrefix(text, "Alert: "), "")
}

// alPlainNum is a number as the engine writes it.
var alPlainNum = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// alEventText is what a log entry and a toast say of a fire, in tradingview.com's words (50.2): "BTCUSDT
// Crossing 46,144.41". It is made of the entry's own text, which the engine wrote when the alert fired, so an
// entry keeps the level it fired at when the alert is moved or deleted later. The engine's text of an alert
// without a message is "BINANCE:BTCUSDT 1m: close Crossing 46144.41": the symbol and the interval go, the
// price is the ticker, and the numbers are written as a row writes them. A message its owner wrote, and what
// the engine says when it turns an alert off, are as they are.
func (s *Shell) alEventText(e *alertEvent) string {
	text := alEngineText(e.Text)
	if e.StopReason != "" || e.Symbol == "" {
		return text
	}
	rest, ok := strings.CutPrefix(text, e.Symbol+" "+e.TF+": ")
	if !ok {
		return text
	}
	name := e.Symbol
	if strings.Contains(name, ":") {
		name = ticker(name)
	}
	words := strings.Split(rest, " ")
	for i, w := range words {
		switch {
		case w == "close":
			words[i] = name
		case i+1 < len(words) && words[i+1] == "bars": // "within 5 bars"
		case alPlainNum.MatchString(w):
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
