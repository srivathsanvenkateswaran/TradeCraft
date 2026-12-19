package paper

import (
	"fmt"
	"slices"
	"strings"
)

// The Activity log, as TradingView's account panel has it (measurements 50.3 and 51): a line for each call
// of the account and for what came of it, "Call to place market order to buy 1 units of symbol
// BINANCE:BTCUSDT", "Order o1 successfully placed", "Order o1 for symbol BINANCE:BTCUSDT has been executed
// at price 45810.01 for 1 units". The sentences are TradingView's; the prices are written with the decimals
// they have, where TradingView writes the symbol's ("47160.00").

// Activity is a line of the log.
type Activity struct {
	Time int64  `json:"time"` // Unix ms
	Text string `json:"text"`
}

// maxActivity is how many lines the log keeps.
const maxActivity = 500

// log writes a line at time at (Unix ms; 0 is the time of the line before it).
func (a *Account) log(at int64, format string, args ...any) {
	if at == 0 && len(a.Activity) > 0 {
		at = a.Activity[0].Time
	}
	a.Activity = append([]Activity{{Time: at, Text: fmt.Sprintf(format, args...)}}, a.Activity...)
	if len(a.Activity) > maxActivity {
		a.Activity = a.Activity[:maxActivity]
	}
}

// typeWords is an order type as the log says it.
func typeWords(t OrderType) string {
	if t == StopLimit {
		return "stop limit"
	}
	return string(t)
}

// exitsText is the end of a line that names an order's or a position's exits: " with SL 45780 and TP 45900".
func exitsText(takeProfit, stopLoss *float64) string {
	switch {
	case stopLoss != nil && takeProfit != nil:
		return " with SL " + plain(*stopLoss) + " and TP " + plain(*takeProfit)
	case stopLoss != nil:
		return " with SL " + plain(*stopLoss)
	case takeProfit != nil:
		return " with TP " + plain(*takeProfit)
	}
	return ""
}

// bracketPrices is the take profit and the stop loss among an entry's bracket orders.
func bracketPrices(children []Order) (takeProfit, stopLoss *float64) {
	for i := range children {
		switch c := &children[i]; c.Type {
		case Limit:
			takeProfit = c.Price
		case Stop:
			stopLoss = c.Price
		}
	}
	return takeProfit, stopLoss
}

// placeText is the log's line for a call that places o with its bracket orders.
func placeText(o Order, children []Order) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Call to place %s order to %s %s units of symbol %s", typeWords(o.Type), o.Side, plain(o.Qty), o.Symbol)
	if o.Type != Market && o.Price != nil {
		b.WriteString(" at price " + plain(*o.Price))
	}
	if o.Type == StopLimit && o.StopPrice != nil {
		b.WriteString(" and stop price " + plain(*o.StopPrice))
	}
	b.WriteString(exitsText(bracketPrices(children)))
	return b.String()
}

// executedText is the log's line for a fill: the order's when it has an id.
func executedText(e Execution) string {
	if e.OrderID == "" {
		return fmt.Sprintf("Market order to %s for symbol %s has been executed at price %s for %s units", e.Side, e.Symbol, plain(e.Price), plain(e.Qty))
	}
	return fmt.Sprintf("Order %s for symbol %s has been executed at price %s for %s units", e.OrderID, e.Symbol, plain(e.Price), plain(e.Qty))
}

// modifiedText is the log's line for the working order m as a change left it, with the brackets that wait
// for it in a.
func modifiedText(m Order, a *Account) string {
	text := "Modified order " + m.ID + " for symbol " + m.Symbol
	if m.Price != nil {
		text += " with price " + plain(*m.Price)
	}
	if m.Type == StopLimit && m.StopPrice != nil {
		text += " and stop price " + plain(*m.StopPrice)
	}
	text += " for " + plain(m.Qty) + " units"
	return text + exitsText(a.BracketsOf(m.ID))
}

// ActivityLog is the account's Activity log, newest first. What the history has from before the log was
// kept, or from an account that keeps none (today's browser version's replay account), is read from the
// history: a line for each fill and for each order the account cancelled.
func (a *Account) ActivityLog() []Activity {
	out := slices.Clone(a.Activity)
	oldest := int64(0)
	if n := len(a.Activity); n > 0 {
		oldest = a.Activity[n-1].Time
	}
	for _, e := range a.History {
		if e.Conversion != 0 || len(a.Activity) > 0 && e.Time >= oldest {
			continue
		}
		switch {
		case e.Cancelled && e.OrderID != "":
			out = append(out, Activity{Time: e.Time, Text: "Order " + e.OrderID + " successfully cancelled"})
		case !e.Cancelled && e.Qty > 0:
			out = append(out, Activity{Time: e.Time, Text: executedText(e)})
		}
	}
	return out
}
