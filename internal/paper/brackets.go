package paper

import (
	"encoding/json"
	"maps"
	"slices"
)

// bracketsOf is the stop loss and take profit orders that o asks for, as today's browser makes them: on the
// other side, for o's quantity, marked bracket. Their ids are the suffix to put after o's. A take profit
// must be on the side of entry that gains and a stop loss on the side that loses.
func bracketsOf(o Order, entry float64) ([]Order, error) {
	exit := Sell
	if o.Side == Sell {
		exit = Buy
	}
	var out []Order
	if p := o.Bracket.StopLoss; p != nil {
		if err := bracketSide(o.Side, false, p, entry); err != nil {
			return nil, err
		}
		out = append(out, Order{ID: "s", Symbol: o.Symbol, Side: exit, Type: Stop, Price: clonePtr(p), Qty: o.Qty, IsBracket: true, Note: "stop loss"})
	}
	if p := o.Bracket.TakeProfit; p != nil {
		if err := bracketSide(o.Side, true, p, entry); err != nil {
			return nil, err
		}
		out = append(out, Order{ID: "t", Symbol: o.Symbol, Side: exit, Type: Limit, Price: clonePtr(p), Qty: o.Qty, IsBracket: true, Note: "take profit"})
	}
	return out, nil
}

// bracketSide refuses a take profit that isn't on the side of entry that gains for an order on side, and a stop
// loss that isn't on the side that loses.
func bracketSide(side Side, takeProfit bool, p *float64, entry float64) error {
	dir := 1.0
	if side == Sell {
		dir = -1
	}
	switch {
	case takeProfit && (!positive(p) || (*p-entry)*dir <= 0):
		return invalid("a %s order's take profit must be %s its price", side, map[Side]string{Buy: "over", Sell: "under"}[side])
	case !takeProfit && (!positive(p) || (*p-entry)*dir >= 0):
		return invalid("a %s order's stop loss must be %s its price", side, map[Side]string{Buy: "under", Sell: "over"}[side])
	}
	return nil
}

// isExit is whether o is a position's stop loss or take profit.
func isExit(o *Order) bool { return o.IsBracket || o.Note == "stop loss" || o.Note == "take profit" }

// SyncBrackets keeps symbol's position to one take profit and one stop loss, each for the whole position,
// after any fill: an entry that adds to it, a partial close, a fill of another order. Its exits grow and
// shrink with it, so a stop that is hit leaves nothing open without one (dogfood 2026-12-21, S1-6; the safe
// reading of TradingView's "one position per symbol, all new orders are merged into a single position",
// whose handling of merged brackets its help doesn't describe). Where an entry's brackets join exits the
// position has already, the newest of each kind is kept: the levels the trader asked for last. The kept pair
// cancel each other. Close the position and they go. An exit on the side that doesn't close the position
// goes too. One whose parent order is still working is left alone, and so is a stop limit.
func (a *Account) SyncBrackets(symbol string) {
	var exits []int
	for i := range a.Orders {
		o := &a.Orders[i]
		if o.Symbol == symbol && known(o) && o.Type != StopLimit && isExit(o) && !(o.Parent != "" && a.working(o.Parent)) {
			exits = append(exits, i)
		}
	}
	if len(exits) == 0 {
		return
	}
	pos := a.Positions[symbol].Qty
	held := max(pos, -pos)
	closes := func(o *Order) bool { return held > 0 && (o.Side == Sell) == (pos > 0) }
	drop := map[int]bool{}
	keep := map[OrderType]int{}
	for _, i := range exits {
		o := &a.Orders[i]
		if !closes(o) {
			drop[i] = true
			continue
		}
		if j, has := keep[o.Type]; has {
			drop[j] = true
		}
		keep[o.Type] = i
	}
	sl, hasSL := keep[Stop]
	tp, hasTP := keep[Limit]
	oco := ""
	if hasSL && hasTP {
		oco = a.Orders[sl].OCO
		if oco == "" || oco != a.Orders[tp].OCO {
			oco = "oco" + a.Orders[tp].ID
		}
	}
	for _, i := range keep {
		a.Orders[i].Qty, a.Orders[i].OCO = held, oco
	}
	kept := a.Orders[:0]
	for i, o := range a.Orders {
		if !drop[i] {
			kept = append(kept, o)
		} else {
			a.log(a.now, "Order %s successfully cancelled", o.ID)
		}
	}
	clear(a.Orders[len(kept):])
	a.Orders = kept
}

// SyncAllBrackets is SyncBrackets for every symbol with a position or exits, for an account as it was
// read: one saved before exits followed the position's size (a 0.5 stop on a 1.5 long, dogfood 2026-12-21)
// is covered at once, not only at its next fill, which would be the stop's for 0.5. It says whether any
// order changed.
func (a *Account) SyncAllBrackets() bool {
	before, err := json.Marshal(a.Orders)
	syms := map[string]bool{}
	for sym, p := range a.Positions {
		if p.Qty != 0 {
			syms[sym] = true
		}
	}
	for i := range a.Orders {
		if o := &a.Orders[i]; known(o) && isExit(o) {
			syms[o.Symbol] = true
		}
	}
	for _, sym := range slices.Sorted(maps.Keys(syms)) {
		a.SyncBrackets(sym)
	}
	after, err2 := json.Marshal(a.Orders)
	return err != nil || err2 != nil || string(before) != string(after)
}

// entryExits makes way for the take profit and stop loss of an entry on side in symbol that fills now, as
// TradingView does: they become the position's, so the position's working exits of the same kinds are
// cancelled before the fill (its log says so before the fill's line), and the entry's own, ids, are moved to
// the end of the orders, where SyncBrackets keeps the newest. Newest is the entry that filled last, not the
// one placed last. An entry on the side that closes the position replaces nothing: its exits would open.
func (a *Account) entryExits(at int64, symbol string, side Side, ids []string) {
	if len(ids) == 0 {
		return
	}
	if pos := a.Positions[symbol].Qty; pos != 0 && (pos > 0) == (side == Buy) {
		kinds := map[OrderType]bool{}
		for i := range a.Orders {
			if o := &a.Orders[i]; slices.Contains(ids, o.ID) {
				kinds[o.Type] = true
			}
		}
		a.drop(at, func(o *Order) bool {
			return o.Symbol == symbol && known(o) && isExit(o) && kinds[o.Type] && !slices.Contains(ids, o.ID) &&
				a.active(o) && a.closing(o)
		})
	}
	var mine, rest []Order
	for _, o := range a.Orders {
		if o.odd == nil && slices.Contains(ids, o.ID) {
			mine = append(mine, o)
		} else {
			rest = append(rest, o)
		}
	}
	a.Orders = append(rest, mine...)
}
