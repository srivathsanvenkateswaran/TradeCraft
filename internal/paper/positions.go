package paper

import (
	"fmt"
	"math"
	"slices"
)

// A position's take profit and stop loss, set on the position itself: TradingView's modify_position
// (measurements 50.3 and 51), which the TP and SL tabs dragged out of a position's line and the position's
// form in the ticket send. A level that the price has reached already is refused, as TradingView refuses it
// ("Take profit must be above current bid."): a long's take profit must be above the bid and its stop loss
// below it, a short's take profit below the ask and its stop loss above it. They are measured against the
// price, not the entry: a long's stop may be above its entry once the price is above it.

// exitCrossed refuses a take profit or a stop loss at p for a position of qty (negative is short) that the
// price px has reached already. Without a price there is nothing to refuse it by.
func exitCrossed(qty float64, takeProfit bool, p float64, px Price) error {
	ref, kind := px.Mark(qty)
	if !(ref > 0) {
		return nil
	}
	name, what := "current "+kind, "stop loss"
	if kind == "last" {
		name = "the last price"
	}
	if takeProfit {
		what = "take profit"
	}
	above := (qty > 0) == takeProfit // a long's take profit and a short's stop loss are above the price
	switch {
	case above && !(p > ref):
		return invalid("%s must be above %s", what, name)
	case !above && !(p < ref):
		return invalid("%s must be below %s", what, name)
	}
	return nil
}

// closing is whether o is on the side that closes its symbol's position: a sell for a long, a buy for a short.
// An order on the side that opens is never an exit, whatever its note says: one placed with the note "take
// profit" is an entry, and moving it as the position's take profit would add to the position.
func (a *Account) closing(o *Order) bool {
	pos := a.Positions[o.Symbol].Qty
	return pos != 0 && (o.Side == Sell) == (pos > 0)
}

// exitIndex is where symbol's position has its working take profit (Limit) or stop loss (Stop) among the
// orders, -1 for none: the first of its brackets whose entry has filled, as Exits reads them.
func (a *Account) exitIndex(symbol string, typ OrderType) int {
	return slices.IndexFunc(a.Orders, func(o Order) bool {
		return o.Symbol == symbol && known(&o) && isExit(&o) && a.active(&o) && o.Type == typ && a.closing(&o)
	})
}

// CheckExits says why symbol's position can't have the take profit and the stop loss x while the price is px,
// nil when it can: there is no position, a price isn't above 0, or the price has reached a level that x
// changes. A level left as it is isn't looked at again.
func (a *Account) CheckExits(symbol string, x Bracket, px Price) error {
	pos := a.Positions[symbol]
	if pos.Qty == 0 {
		return invalid("there is no position in %s", symbol)
	}
	for _, e := range []struct {
		want       *float64
		typ        OrderType
		takeProfit bool
		name       string
	}{{x.TakeProfit, Limit, true, "take profit"}, {x.StopLoss, Stop, false, "stop loss"}} {
		if e.want == nil {
			continue
		}
		if !positive(e.want) {
			return invalid("a %s needs a price above 0", e.name)
		}
		if i := a.exitIndex(symbol, e.typ); i >= 0 && a.Orders[i].Price != nil && *a.Orders[i].Price == *e.want {
			continue
		}
		if ref, _ := px.Mark(pos.Qty); !(ref > 0) {
			return invalid("there is no price for %s to check its %s against", symbol, e.name)
		}
		if err := exitCrossed(pos.Qty, e.takeProfit, *e.want, px); err != nil {
			return err
		}
	}
	return nil
}

// SetExitsAt gives symbol's position the take profit and the stop loss x at time at (Unix ms) while the price
// is px: a level that x has and the position doesn't is a new order for the whole position, one that both
// have is moved, and one that x leaves nil is cancelled. The position ends with at most one of each, for all
// of it: other working exits of the kind are cancelled. Nothing fills: a level the price has reached is
// refused (CheckExits).
func (a *Account) SetExitsAt(symbol string, x Bracket, px Price, at int64) error {
	if err := a.CheckExits(symbol, x, px); err != nil {
		return err
	}
	pos := a.Positions[symbol]
	side, held := Sell, math.Abs(pos.Qty)
	if pos.Qty < 0 {
		side = Buy
	}
	levels := []struct {
		want         *float64
		typ          OrderType
		note, suffix string
	}{{x.StopLoss, Stop, "stop loss", "s"}, {x.TakeProfit, Limit, "take profit", "t"}}
	add, changed := 0, false
	for _, l := range levels {
		ids := a.exitIDs(symbol, l.typ)
		switch {
		case l.want != nil && len(ids) == 0:
			add++
			changed = true
		case l.want == nil:
			changed = changed || len(ids) > 0
		default:
			o := &a.Orders[a.exitIndex(symbol, l.typ)]
			changed = changed || len(ids) > 1 || o.Price == nil || *o.Price != *l.want || o.Qty != held
		}
	}
	if !changed {
		return nil
	}
	if add > 0 {
		n := 0
		for i := range a.Orders {
			if o := &a.Orders[i]; o.odd == nil && known(o) {
				n++
			}
		}
		if n+add > MaxWorkingOrders {
			return fmt.Errorf("%w: the account has %d working orders, the most it can", ErrRejected, MaxWorkingOrders)
		}
	}
	a.now = at
	a.log(at, "Modify position for symbol %s%s", symbol, exitsText(x.TakeProfit, x.StopLoss))
	// One take profit and one stop loss for the whole position: the first of each kind is kept, moved and
	// made the position's size, and every other working exit of the kind is cancelled. A position built by
	// several bracketed orders, or grown past its brackets, would otherwise keep an exit that x doesn't name,
	// or be left partly without one when the pair's smaller side fills.
	base := ""
	var pair [2]string
	for k, l := range levels {
		ids := a.exitIDs(symbol, l.typ)
		keep := ""
		if l.want != nil && len(ids) > 0 {
			keep = ids[0]
		}
		a.drop(at, func(o *Order) bool { return o.ID != keep && slices.Contains(ids, o.ID) })
		switch {
		case keep != "":
			o := &a.Orders[a.exitIndex(symbol, l.typ)]
			o.Price, o.Qty = clonePtr(l.want), held
		case l.want != nil:
			if base == "" {
				base = a.newID(at)
			}
			keep = base + l.suffix
			a.Orders = append(a.Orders, Order{ID: keep, Symbol: symbol, Side: side, Type: l.typ, Price: clonePtr(l.want),
				Qty: held, IsBracket: true, Note: l.note, Placed: at})
			a.log(at, "Order %s successfully placed", keep)
		}
		pair[k] = keep
	}
	// The two cancel each other, as an order's brackets do; one alone has nothing to cancel.
	oco := ""
	if pair[0] != "" && pair[1] != "" {
		oco = "oco" + pair[1]
	}
	for i := range a.Orders {
		if o := &a.Orders[i]; o.odd == nil && (o.ID == pair[0] || o.ID == pair[1]) && o.ID != "" {
			o.OCO = oco
		}
	}
	return nil
}

// exitIDs is the ids of symbol's position's working exits of a kind, take profits (Limit) or stop losses
// (Stop), in the orders' order.
func (a *Account) exitIDs(symbol string, typ OrderType) []string {
	var ids []string
	for i := range a.Orders {
		if o := &a.Orders[i]; o.Symbol == symbol && known(o) && isExit(o) && a.active(o) && o.Type == typ && a.closing(o) {
			ids = append(ids, o.ID)
		}
	}
	return ids
}

// CheckModify says why the working order id can't be changed to what o sets while the price is px, nil when
// it can as far as the price goes: a position's take profit or stop loss can't be moved to a level the price
// has reached, which would fill it at once (TradingView refuses it). Other orders are not its business: a
// limit moved through the price fills, as a marketable order does.
func (a *Account) CheckModify(id string, o Order, px Price) error {
	i := slices.IndexFunc(a.Orders, func(x Order) bool { return x.odd == nil && x.ID == id && known(&x) })
	if i < 0 {
		return nil
	}
	x := &a.Orders[i]
	pos := a.Positions[x.Symbol].Qty
	if !isExit(x) || !a.active(x) || x.Type == StopLimit || pos == 0 || (x.Side == Sell) != (pos > 0) {
		return nil
	}
	// A stop's trigger sent as stopPrice is the one ModifyAt takes, over a price sent with it.
	p := o.Price
	if x.Type == Stop && o.StopPrice != nil {
		p = o.StopPrice
	}
	if p == nil || x.Price != nil && *p == *x.Price {
		return nil
	}
	return exitCrossed(pos, x.Type == Limit, *p, px)
}
