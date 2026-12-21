package paper

import (
	"fmt"
	"math"
	"slices"
	"strconv"
)

// The account's books as TradingView's account panel reads them (measurements 50.3): the Balance history,
// with a sentence for each move of the balance and the rate it was counted at, the Trade history, one row a
// round trip, and what an order in the ticket would take. They are read from the account and change nothing.

// BalanceEntry is a row of the Balance history: a fill that moved the balance or closed some of a position.
type BalanceEntry struct {
	Time          int64
	Before, After float64 // the balance, in the account's currency
	Realized      float64 // what the fill moved it by: the P&L less the commission
	Action        string
	Symbol        string
}

// moved is what the entry changed the balance by: nothing of a P&L that had no rate to be counted at, and,
// for a conversion, what came into the balance when the rate did.
func (e Execution) moved() float64 {
	switch {
	case e.Cancelled:
		return 0
	case e.Conversion != 0:
		return e.Realized
	case e.Currency != "" && e.Rate == 0:
		return 0 - e.AccountFee // not −0
	}
	return e.Realized
}

// num is a figure of an Action as TradingView writes them: six decimals.
func num(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }

// plain is a price or quantity with no more decimals than it has.
func plain(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Action is the Balance history's sentence for the fill, TradingView's: "Close long position for symbol
// BINANCE:BTCUSDT at price 45791.05 for 1 units. Position AVG Price was 45810.010000, currency: USDT, rate:
// 0.998840, point value: 1.000000". closed is how much of it closed a position (0: it only opened one, and
// the sentence is for its commission) and avg that position's average price, which an entry written before
// it was kept doesn't have itself. account is the account's currency.
func (e Execution) Action(closed, avg float64, account string) string {
	if e.Conversion != 0 {
		return fmt.Sprintf("Conversion of %s %s realized without a rate, rate: %s", num(e.Conversion), e.Currency, num(e.Rate))
	}
	pv := e.PointValue
	if !(pv > 0) {
		pv = 1
	}
	cur, rate := e.Currency, "rate: "+num(e.Rate)
	switch {
	case cur == "":
		cur, rate = account, "rate: "+num(1)
	case cur == Unknown:
		cur, rate = "the symbol's", "no rate"
	case e.Rate == 0:
		rate = "no rate: kept in " + cur
	}
	terms := fmt.Sprintf("currency: %s, %s, point value: %s", cur, rate, num(pv))
	if !(closed > 0) {
		side := "long"
		if e.Side == Sell {
			side = "short"
		}
		return fmt.Sprintf("Commission for: Enter %s position for symbol %s at price %s for %s units, %s", side, e.Symbol, plain(e.Price), plain(e.Qty), terms)
	}
	side := "long" // a sell closes a long
	if e.Side == Buy {
		side = "short"
	}
	return fmt.Sprintf("Close %s position for symbol %s at price %s for %s units. Position AVG Price was %s, %s", side, e.Symbol, plain(e.Price), plain(closed), num(avg), terms)
}

// walked is an entry of the history with what the fills before it say of the position it met.
type walked struct {
	Execution
	closed     float64 // how much of it closed the position
	entryAvg   float64 // that position's average price, 0 when the history doesn't say
	entryTime  int64   // when that position was opened, 0 when the history doesn't reach back to it
	entryOrder string
	// closeFee is the part of the fill's commission that is the closing part's, in what the fill's Fee is in.
	// entryFee is the part of the commissions paid to open the position that falls to the quantity this fill
	// closed: what of it was counted in the account's currency, and entryFeeQ what was paid while the
	// symbol's currency had no rate, in that currency.
	closeFee, entryFee, entryFeeQ float64
}

// walk is the history's fills and conversions, oldest first, each fill with the position it met. An entry
// written before Closed, Avg and CloseFee were kept has them from the fills before it (a crossing fill's
// commission is then split by quantity); the history keeps the last maxHistory entries, so the oldest
// position can have begun before it.
func (a *Account) walk() []walked {
	type held struct {
		qty, avg float64
		at       int64
		order    string
		fee      float64 // the commissions paid to open what is held, in the account's currency
		feeQ     float64 // those paid while the symbol's currency had no rate, in it
	}
	pos := map[string]held{}
	out := make([]walked, 0, len(a.History))
	for i := len(a.History) - 1; i >= 0; i-- {
		e := a.History[i]
		if e.Conversion != 0 {
			out = append(out, walked{Execution: e})
			continue
		}
		if e.Cancelled || !(e.Qty > 0) {
			continue
		}
		signed := e.Qty
		if e.Side == Sell {
			signed = -e.Qty
		}
		p := pos[e.Symbol]
		w := walked{Execution: e}
		opposite := p.qty != 0 && sign(p.qty) != sign(signed)
		switch {
		case e.Closed > 0:
			w.closed = e.Closed
		case opposite:
			w.closed = math.Min(e.Qty, math.Abs(p.qty))
		case e.Avg != 0 || p.qty == 0 && (e.Realized+e.Fee != 0):
			// It closed a position that began before the history does.
			w.closed = e.Qty
		}
		// A fill without a rate has its percent commission in the symbol's currency, as its P&L, and a fixed
		// one in the account's (AccountFee), which a trade counted in the symbol's currency leaves out.
		fee := e.Fee
		rest := e.Qty - w.closed
		openFee := fee // of a fill that opens or adds
		if w.closed > 0 {
			w.closeFee = fee
			if rest > 0 {
				w.closeFee = e.CloseFee
				if w.closeFee == 0 {
					w.closeFee = fee * w.closed / e.Qty
				}
			}
			openFee = fee - w.closeFee
			w.entryAvg = e.Avg
			if opposite {
				w.entryTime, w.entryOrder = p.at, p.order
				if w.entryAvg == 0 {
					w.entryAvg = p.avg
				}
				if held := math.Abs(p.qty); held > 0 {
					part := math.Min(w.closed, held) / held
					w.entryFee, w.entryFeeQ = p.fee*part, p.feeQ*part
				}
			}
		}
		// The position after it. What opening costs is in the account's currency, or in the symbol's when
		// the fill had no rate.
		openA, openQ := openFee, 0.0
		if e.Currency != "" && e.Rate == 0 {
			openA, openQ = 0, openFee
		}
		switch {
		case w.closed > 0 && rest > 0: // it crossed: the rest is a new position on its side
			pos[e.Symbol] = held{sign(signed) * rest, e.Price, e.Time, e.OrderID, openA, openQ}
		case w.closed > 0:
			p.qty -= sign(p.qty) * math.Min(w.closed, math.Abs(p.qty))
			p.fee -= w.entryFee
			p.feeQ -= w.entryFeeQ
			if math.Abs(p.qty) <= 1e-12*e.Qty {
				p = held{}
			}
			pos[e.Symbol] = p
		case p.qty == 0:
			pos[e.Symbol] = held{signed, e.Price, e.Time, e.OrderID, openA, openQ}
		default:
			p.avg = (p.qty*p.avg + signed*e.Price) / (p.qty + signed)
			p.qty += signed
			p.fee += openA
			p.feeQ += openQ
			pos[e.Symbol] = p
		}
		out = append(out, w)
	}
	return out
}

// BalanceHistory is the account's Balance history, newest first. Each entry's balance after is the one the
// fill wrote; an entry from before it was kept has it from the entries after it, back from today's balance.
func (a *Account) BalanceHistory() []BalanceEntry {
	ws := a.walk()
	out := make([]BalanceEntry, 0, len(ws))
	after := a.Balance
	for i := len(ws) - 1; i >= 0; i-- {
		w := ws[i]
		if w.Balance != nil {
			after = *w.Balance
		}
		m := w.moved()
		if w.closed > 0 || m != 0 {
			out = append(out, BalanceEntry{Time: w.Time, Before: after - m, After: after, Realized: m, Symbol: w.Symbol, Action: w.Action(w.closed, w.entryAvg, a.currency())})
		}
		after -= m
	}
	return out
}

// Trade is a row of the Trade history: a part of a position from its entry to the fill that closed it.
type Trade struct {
	Symbol                string
	Long                  bool
	Qty                   float64
	EntryTime, ExitTime   int64 // EntryTime is 0 when the history doesn't reach back to the entry
	EntryPrice, ExitPrice float64
	EntryOrder, ExitOrder string
	// Value is its trade value at the entry, Net what it made, the P&L less the commission of closing it and
	// its share of the commissions that opened the position, as TradingView's Net PnL, and Return Net as a
	// percent of Value: in the account's currency when Converted, else, for want of a rate, in Currency. The
	// Nets of an account that holds nothing add up to its realized P&L.
	Value, Net, Return float64
	Currency           string
	Converted          bool
	// own is, of a trade that waits for a rate, the part of its net that is in the account's currency
	// already (its share of an entry commission paid when there was a rate): it joins Net when the rate comes.
	own float64
}

// Trades is the account's Trade history, newest first.
func (a *Account) Trades() []Trade {
	ws := a.walk()
	out := make([]Trade, 0, len(ws))
	for _, w := range ws {
		if w.Conversion != 0 {
			// The rate came: the trades that waited for it in this currency are counted at it.
			for i := range out {
				if t := &out[i]; !t.Converted && t.Currency == w.Currency {
					t.Value, t.Net, t.own, t.Converted = t.Value*w.Rate, t.Net*w.Rate+t.own, 0, true
					if t.Value > 0 {
						t.Return = t.Net / t.Value * 100
					}
				}
			}
			continue
		}
		if !(w.closed > 0) {
			continue
		}
		t := Trade{Symbol: w.Symbol, Long: w.Side == Sell, Qty: w.closed, EntryTime: w.entryTime, ExitTime: w.Time,
			EntryPrice: w.entryAvg, ExitPrice: w.Price, EntryOrder: w.entryOrder, ExitOrder: w.OrderID,
			Currency: w.Currency, Converted: w.Currency == "" || w.Rate > 0}
		// The fill's Realized has all of its commission off it: the part that opened a position on the other
		// side is that position's, and the entry's share comes off this one.
		t.Net = w.Realized + (w.Fee - w.closeFee)
		if t.Converted {
			r := w.Rate
			if w.Currency == "" {
				r = 1
			}
			t.Net -= w.entryFee + w.entryFeeQ*r
		} else {
			t.Net -= w.entryFeeQ
			t.own = -w.entryFee
		}
		pv, rate := w.PointValue, w.Rate
		if !(pv > 0) {
			pv = 1
		}
		if !(rate > 0) {
			rate = 1 // the account's own currency, or none to count in
		}
		t.Value = w.closed * w.entryAvg * pv * rate
		if t.Value > 0 {
			t.Return = t.Net / t.Value * 100
		}
		out = append(out, t)
	}
	slices.Reverse(out)
	return out
}

// Cost is what an order that opens a position would take, in the account's currency.
type Cost struct {
	Currency   string  // the symbol's, "" for the account's
	Rate       float64 // to the account's, 0 when there is none
	Leverage   float64
	PointValue float64
	Value      float64 // the trade value: the quantity at the price
	Margin     float64 // the value over the leverage
	Fee        float64 // the fill's commission
	Available  float64 // the account's Available funds at mark
	Share      float64 // Margin and Fee, what the account must have for the order, as a part of Available: 0 to 1 and more
	OK         bool    // false without a rate, or with an unknown point value: Value, Margin and Fee are then in Currency
}

// CostOf is what qty of symbol at px would take as a new position, on today's terms, beside the funds the
// account has with its positions at mark.
func (a *Account) CostOf(symbol string, qty, px float64, mark func(symbol string, qty float64) (float64, bool)) Cost {
	t := a.MarketTerms(symbol)
	pv := t.pointValue()
	c := Cost{Currency: t.Currency, Leverage: t.Leverage, PointValue: pv, Available: a.Summary(mark).Available}
	r, ok := a.RateOf(t.Currency)
	if !ok || t.Currency == Unknown {
		r = 1
	} else {
		c.Rate, c.OK = r, true
	}
	if t.PointValue == UnknownPointValue {
		// No figure is right without the multiplier: the order is refused (afford), and the ticket says why.
		c.PointValue, c.OK = UnknownPointValue, false
	}
	if !(qty > 0) || !(px > 0) {
		return c
	}
	feeQ, feeA := a.feeParts(qty, px*pv)
	c.Value = qty * px * pv * r
	c.Margin = c.Value / t.Leverage
	c.Fee = feeQ*r + feeA
	if c.OK && c.Available > 0 {
		c.Share = (c.Margin + c.Fee) / c.Available
	}
	return c
}

// QtyFor is the quantity of symbol at px that takes share (0 to 1) of the account's Available funds at mark,
// its margin and its commission together, which is what an order is checked against: the ticket's slider. At
// 1 it is the largest order the account takes. It is 0 without a rate or a price, and when a fixed
// commission alone is more than the share.
func (a *Account) QtyFor(symbol string, px, share float64, mark func(symbol string, qty float64) (float64, bool)) float64 {
	one := a.CostOf(symbol, 1, px, mark)
	if !one.OK || !(one.Margin > 0) || !(one.Available > 0) || !(share > 0) {
		return 0
	}
	// The commission is so much a unit (a percent of the value, or an amount a contract) and so much an order.
	unit := a.CostOf(symbol, 2, px, mark).Fee - one.Fee
	fixed := one.Fee - unit
	return math.Max(0, (math.Min(share, 1)*one.Available-fixed)/(one.Margin+unit))
}

// Exits is the prices of the take profit and the stop loss that work for symbol's position, nil for none:
// its brackets whose entry has filled.
func (a *Account) Exits(symbol string) (takeProfit, stopLoss *float64) {
	for i := range a.Orders {
		o := &a.Orders[i]
		if o.Symbol != symbol || !known(o) || !isExit(o) || !a.active(o) || !a.closing(o) {
			continue
		}
		switch {
		case o.Type == Limit && takeProfit == nil:
			takeProfit = clonePtr(o.Price)
		case o.Type == Stop && stopLoss == nil:
			stopLoss = clonePtr(o.Price)
		}
	}
	return takeProfit, stopLoss
}

// BracketsOf is the prices of the take profit and stop loss that wait for the working order id to fill.
func (a *Account) BracketsOf(id string) (takeProfit, stopLoss *float64) {
	for i := range a.Orders {
		o := &a.Orders[i]
		if o.Parent != id || id == "" || !known(o) {
			continue
		}
		switch o.Type {
		case Limit:
			takeProfit = clonePtr(o.Price)
		case Stop:
			stopLoss = clonePtr(o.Price)
		}
	}
	return takeProfit, stopLoss
}

// Waiting is whether the working order id is a bracket whose entry hasn't filled: TradingView's Inactive.
func (a *Account) Waiting(id string) bool {
	i := slices.IndexFunc(a.Orders, func(o Order) bool { return o.odd == nil && o.ID == id })
	return i >= 0 && known(&a.Orders[i]) && !a.active(&a.Orders[i])
}

// Analytics is the account panel's Analytics tab (measurements 51): what the Trade history's round trips
// add up to. Only trades counted in the account's currency are in it; Waiting is how many are left out for
// want of a rate.
type Analytics struct {
	Trades, Profitable int
	// ProfitablePct is Profitable as a percent of Trades, 0 without trades.
	ProfitablePct float64
	// ProfitFactor is what the winning trades made over what the losing ones lost; HasProfitFactor is false
	// while no trade has lost.
	ProfitFactor    float64
	HasProfitFactor bool
	// Expectancy is what a trade made on average.
	Expectancy float64
	// AverageRR is the average win over the average loss; HasRR is false without a win or without a loss.
	AverageRR float64
	HasRR     bool
	// Net is what all of them made, and Curve that sum after each trade, oldest first: the Cumulative PnL.
	Net     float64
	Curve   []CurvePoint
	Waiting int
}

// CurvePoint is the Cumulative PnL after a trade.
type CurvePoint struct {
	Time int64   // when the trade was closed, Unix ms
	Net  float64 // what it made
	Sum  float64 // what the trades up to it made
}

// Analytics is the account's Analytics, from its Trade history.
func (a *Account) Analytics() Analytics {
	var out Analytics
	won, lost := 0.0, 0.0
	wins, losses := 0, 0
	rows := a.Trades()
	for i := len(rows) - 1; i >= 0; i-- {
		t := rows[i]
		if !t.Converted {
			out.Waiting++
			continue
		}
		out.Trades++
		out.Net += t.Net
		switch {
		case t.Net > 0:
			wins++
			won += t.Net
		case t.Net < 0:
			losses++
			lost -= t.Net
		}
		out.Curve = append(out.Curve, CurvePoint{Time: t.ExitTime, Net: t.Net, Sum: out.Net})
	}
	out.Profitable = wins
	if out.Trades > 0 {
		out.ProfitablePct = float64(wins) / float64(out.Trades) * 100
		out.Expectancy = out.Net / float64(out.Trades)
	}
	if lost > 0 {
		out.ProfitFactor, out.HasProfitFactor = won/lost, true
		if wins > 0 {
			out.AverageRR, out.HasRR = (won/float64(wins))/(lost/float64(losses)), true
		}
	}
	return out
}
