package paper

// bracketsOf is the stop loss and take profit orders that o asks for, as today's browser makes them: on the
// other side, for o's quantity, marked bracket. Their ids are the suffix to put after o's. A take profit
// must be on the side of entry that gains and a stop loss on the side that loses.
func bracketsOf(o Order, entry float64) ([]Order, error) {
	exit, dir := Sell, 1.0
	if o.Side == Sell {
		exit, dir = Buy, -1
	}
	var out []Order
	if p := o.Bracket.StopLoss; p != nil {
		if !positive(p) || (*p-entry)*dir >= 0 {
			return nil, invalid("a %s order's stop loss must be %s its price", o.Side, map[Side]string{Buy: "under", Sell: "over"}[o.Side])
		}
		out = append(out, Order{ID: "s", Symbol: o.Symbol, Side: exit, Type: Stop, Price: clonePtr(p), Qty: o.Qty, IsBracket: true, Note: "stop loss"})
	}
	if p := o.Bracket.TakeProfit; p != nil {
		if !positive(p) || (*p-entry)*dir <= 0 {
			return nil, invalid("a %s order's take profit must be %s its price", o.Side, map[Side]string{Buy: "over", Sell: "under"}[o.Side])
		}
		out = append(out, Order{ID: "t", Symbol: o.Symbol, Side: exit, Type: Limit, Price: clonePtr(p), Qty: o.Qty, IsBracket: true, Note: "take profit"})
	}
	return out, nil
}

// isExit is whether o is a position's stop loss or take profit.
func isExit(o *Order) bool { return o.IsBracket || o.Note == "stop loss" || o.Note == "take profit" }

// SyncBrackets keeps symbol's stop loss and take profit orders the size of its position, as web/js/paper.js
// does: scale out of part of it and they shrink to what is left; close it and they go. An exit on the side
// that doesn't close the position goes too. One whose parent order is still working is left alone.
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
	for _, t := range []OrderType{Stop, Limit} {
		total := 0.0
		for _, i := range exits {
			if o := &a.Orders[i]; o.Type == t && closes(o) {
				total += o.Qty
			}
		}
		if total > held {
			for _, i := range exits {
				if o := &a.Orders[i]; o.Type == t && closes(o) {
					o.Qty *= held / total
				}
			}
		}
	}
	drop := map[int]bool{}
	for _, i := range exits {
		if !closes(&a.Orders[i]) {
			drop[i] = true
		}
	}
	kept := a.Orders[:0]
	for i, o := range a.Orders {
		if !drop[i] {
			kept = append(kept, o)
		}
	}
	clear(a.Orders[len(kept):])
	a.Orders = kept
}
