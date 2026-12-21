package paper

import (
	"fmt"
	"math"
	"slices"

	"tradecraft/internal/series"
)

// known is whether this model fills o. An order of another side or type is from a later version, or not
// from a page at all: it stays in the account, and is never filled (today's knownOrders). A market order is
// one only while it waits for its market to open (Price.Waits).
func known(o *Order) bool {
	return o.odd == nil && (o.Side == Buy || o.Side == Sell) && (o.Type == Limit || o.Type == Stop || o.Type == StopLimit || o.Type == Market)
}

// AtOpen is whether symbol has a market order that waits for its market to open.
func (a *Account) AtOpen(symbol string) bool {
	return slices.ContainsFunc(a.Orders, func(o Order) bool { return o.odd == nil && o.Symbol == symbol && o.Type == Market })
}

// working is whether an order with this id is in the account.
func (a *Account) working(id string) bool {
	return slices.ContainsFunc(a.Orders, func(o Order) bool { return o.odd == nil && o.ID == id })
}

// active is whether o may fill now: a bracket order waits for its parent to fill, as on TradingView.
func (a *Account) active(o *Order) bool {
	return known(o) && !(o.Parent != "" && a.working(o.Parent))
}

// level is the price at which o acts: a limit's or a stop's price, a stop limit's stop.
func level(o *Order) (float64, bool) {
	p := o.Price
	if o.Type == StopLimit {
		p = o.StopPrice
	}
	if p == nil || math.IsNaN(*p) {
		return 0, false
	}
	return *p, true
}

// fillMode is the price a limit fills at when the price is already through it where a move begins.
type fillMode int

const (
	atLimit fillMode = iota // at its own price: a path inside a bar that went through it
	atStart                 // at that price, the better one: a bar that opens through it, an order placed through it, or a live price that reached it through it (TradingView, measurements 50.1)
	atOpen                  // a waiting market order, at the first price of its market's session; nothing else acts
)

// trigger says whether o acts on the move from cur to to, how far along it (0 where it begins), and at what
// price it fills there.
func trigger(o *Order, cur, to float64, mode fillMode) (dist, px float64, ok bool) {
	if (o.Type == Market) != (mode == atOpen) {
		return 0, 0, false
	}
	if o.Type == Market {
		return 0, cur, true
	}
	l, ok := level(o)
	if !ok {
		return 0, 0, false
	}
	// A buy limit and a sell stop act on a price at or under theirs; a sell limit and a buy stop on one at
	// or over it. A stop limit's stop acts as a stop does.
	down := (o.Type == Limit) == (o.Side == Buy)
	start := cur
	if o.Type == Limit && mode == atLimit {
		start = l
	}
	switch {
	case down && cur <= l, !down && cur >= l:
		return 0, start, true
	case down && to <= l:
		return cur - l, l, true
	case !down && to >= l:
		return l - cur, l, true
	}
	return 0, 0, false
}

// move fills what the price meets as it goes from from to to on symbol, in the order it meets them. only,
// when not nil, picks the orders that may act. kind is the fills' PriceKind.
func (a *Account) move(sym string, from, to float64, mode fillMode, kind string, at int64, f series.Freshness, gap bool, only func(*Order) bool) []Execution {
	var out []Execution
	cur := from
	a.expire(sym, cur, at)
	stopped := "" // a stop limit whose stop was just reached: its limit fills at that price or better
	for {
		best, bestDist, bestPx := -1, 0.0, 0.0
		for i := range a.Orders {
			o := &a.Orders[i]
			if o.Symbol != sym || !a.active(o) || only != nil && !only(o) {
				continue
			}
			if d, px, ok := trigger(o, cur, to, mode); ok && (best < 0 || d < bestDist) {
				best, bestDist, bestPx = i, d, px
			}
		}
		if best < 0 {
			return out
		}
		o := a.Orders[best]
		if o.ID == stopped && bestDist == 0 {
			bestPx = cur
		}
		if bestDist > 0 {
			cur, _ = level(&o) // the price is there now
		}
		if o.Type == StopLimit { // its stop is reached: it is a limit order from now on
			a.Orders[best].Type, a.Orders[best].StopPrice = Limit, nil
			stopped = o.ID
			continue
		}
		if o.Closes != "" {
			// A close or a reverse queued while the market waited: for what is held now, never more. It opens
			// nothing: one with nothing to close (a stop filled first, a second close) is cancelled.
			held := a.Positions[sym].Qty
			if held == 0 || (held > 0) == (o.Side == Buy) {
				what := "close"
				if o.Closes == ReverseOrder {
					what = "reverse"
				}
				a.drop(at, func(x *Order) bool { return x.ID == o.ID || x.Parent == o.ID })
				a.History = append([]Execution{{Time: at, Symbol: sym, Side: o.Side, Qty: o.Qty, Price: cur, Cancelled: true, CID: o.CID, OrderID: o.ID,
					Note: fmt.Sprintf("%s %s cancelled: there is no position to %s", o.Side, o.Type, what)}}, a.History...)
				if len(a.History) > maxHistory {
					a.History = a.History[:maxHistory]
				}
				a.changes++
				continue
			}
			if o.Closes == ReverseOrder {
				// Never more than the reverse the funds were checked for when it was placed: a position that
				// grew since is turned only as far as that allows.
				o.Qty = math.Min(o.Qty, 2*math.Abs(held))
			} else {
				o.Qty = math.Min(o.Qty, math.Abs(held))
			}
		}
		clamped := ""
		if a.untradable(sym) {
			// Such a symbol is only closed: an order is filled for no more than what is held, and one with
			// nothing to close is cancelled, so that two closing orders can't end in a position.
			held := a.Positions[sym].Qty
			if held == 0 || (held > 0) == (o.Side == Buy) {
				a.drop(at, func(x *Order) bool { return x.ID == o.ID || x.Parent == o.ID })
				a.History = append([]Execution{{Time: at, Symbol: sym, Side: o.Side, Qty: o.Qty, Price: cur, Cancelled: true, CID: o.CID, OrderID: o.ID,
					Note: fmt.Sprintf("%s %s cancelled: %s, and there is nothing held to close", o.Side, o.Type, NonTradable)}}, a.History...)
				if len(a.History) > maxHistory {
					a.History = a.History[:maxHistory]
				}
				a.changes++
				continue
			}
			if asked := o.Qty; asked > math.Abs(held) {
				// It fills for what is held, and the history and the log say what became of the rest.
				o.Qty = math.Abs(held)
				clamped = fmt.Sprintf("filled %s of %s: the rest cancelled, %s", plain(o.Qty), plain(asked), NonTradable)
			}
		}
		if pos := a.Positions[sym].Qty; pos != 0 && (pos > 0) == (o.Side == Buy) && !o.IsBracket && a.OldTerms(sym) {
			// It would add to a position opened on old terms, which can only be closed or reversed: placed
			// before the upgrade, it is cancelled rather than filled, with the brackets that wait for it.
			a.drop(at, func(x *Order) bool { return x.ID == o.ID || x.Parent == o.ID })
			a.History = append([]Execution{{Time: at, Symbol: sym, Side: o.Side, Qty: o.Qty, Price: cur, Cancelled: true, CID: o.CID, OrderID: o.ID,
				Note: fmt.Sprintf("%s %s cancelled: it can't add to a position opened before leverage and point values applied: close it first", o.Side, o.Type)}}, a.History...)
			if len(a.History) > maxHistory {
				a.History = a.History[:maxHistory]
			}
			a.changes++
			continue
		}
		var kids []string
		for i := range a.Orders {
			if x := &a.Orders[i]; x.odd == nil && x.Parent == o.ID {
				kids = append(kids, x.ID)
			}
		}
		a.entryExits(at, sym, o.Side, kids)
		a.Orders = slices.DeleteFunc(a.Orders, func(x Order) bool { return x.odd == nil && x.ID == o.ID })
		if o.OCO != "" {
			a.drop(at, func(x *Order) bool { return x.OCO == o.OCO && known(x) })
		}
		note := o.Note
		if note == "" {
			note = string(o.Type) + " order"
		}
		if clamped != "" {
			note += ": " + clamped
			a.log(at, "Order %s %s", o.ID, clamped)
		}
		out = append(out, a.ordered(a.fill(sym, o.Side, o.Qty, bestPx, kind, note, o.CID, at, f, gap), o.ID))
	}
}

// ordered is the fill e, the history's newest entry, with the id of the order that made it.
func (a *Account) ordered(e Execution, id string) Execution {
	e.OrderID = id
	if len(a.History) > 0 {
		a.History[0].OrderID = id
	}
	a.log(e.Time, "%s", executedText(e))
	return e
}

// drop cancels the working orders that gone picks, and says so in the log.
func (a *Account) drop(at int64, gone func(*Order) bool) {
	a.Orders = slices.DeleteFunc(a.Orders, func(x Order) bool {
		if x.odd != nil || !gone(&x) {
			return false
		}
		a.log(at, "Order %s successfully cancelled", x.ID)
		return true
	})
}

// expire cancels symbol's working orders whose Expiry is at or before at (Unix ms), with the brackets that
// wait for them: an order past its time in force isn't filled. The history says so, at the price px that came.
func (a *Account) expire(sym string, px float64, at int64) {
	var gone []Order
	for i := range a.Orders {
		if o := &a.Orders[i]; o.Symbol == sym && known(o) && o.Expiry > 0 && at >= o.Expiry {
			gone = append(gone, *o)
		}
	}
	for _, o := range gone {
		a.log(at, "Order %s expired: its time in force ended", o.ID)
		a.Orders = slices.DeleteFunc(a.Orders, func(x Order) bool { return x.odd == nil && x.ID == o.ID })
		a.drop(at, func(x *Order) bool { return x.Parent == o.ID })
		a.History = append([]Execution{{Time: at, Symbol: sym, Side: o.Side, Qty: o.Qty, Price: px, Cancelled: true, CID: o.CID, OrderID: o.ID,
			Note: fmt.Sprintf("%s %s expired: its time in force ended", o.Side, o.Type)}}, a.History...)
		a.changes++
	}
	if len(a.History) > maxHistory {
		a.History = a.History[:maxHistory]
	}
}

// OnPrice fills what px triggers for symbol, in the order a price path meets them, and returns the fills. A
// stop fills at px, and so does a limit that px is through: a live price that reached the limit through it
// fills it at that better price, as TradingView's paper account does (measurements 50.1). at is the time, in
// Unix ms.
func (a *Account) OnPrice(symbol string, px float64, at int64, f series.Freshness) []Execution {
	return a.move(symbol, px, px, atStart, "", at, f, false, nil)
}

// OnOpen fills symbol's market orders that wait for their market to open (Price.Waits) and were placed by
// at (Unix ms): a buy at px's ask and a sell at its bid, or both at its last price. The engine calls it with
// the first price of a pre- or post-market session; a regular session's first bar fills them by its open
// (OnBar, OnBars, OnForming).
func (a *Account) OnOpen(symbol string, px Price, at int64, f series.Freshness) []Execution {
	return a.opened(symbol, px, at, at, f, false)
}

// opened fills symbol's waiting market orders placed by since (Unix ms) at px, with time at.
func (a *Account) opened(sym string, px Price, since, at int64, f series.Freshness, gap bool) []Execution {
	if !a.AtOpen(sym) {
		return nil
	}
	var out []Execution
	for _, side := range []Side{Buy, Sell} {
		p, kind := px.For(side)
		if !(p > 0) {
			continue
		}
		out = append(out, a.move(sym, p, p, atOpen, kind, at, f, gap, func(o *Order) bool {
			return o.Type == Market && o.Side == side && o.Placed <= since
		})...)
	}
	return out
}

// OnBar is OnPrice along a bar's path: its open, the extreme nearer the open, the farther one, its close. A
// bar that opens through an order fills it at the open; otherwise at the order's price. The fills have the
// bar's time.
func (a *Account) OnBar(symbol string, b series.Candle, f series.Freshness) []Execution {
	return a.bar(symbol, b, 0, b.Time*1000, f, false)
}

// OnBars is OnBar on each of bars in turn. afterGap marks the fills as made on bars that came after the
// stream had been down or the app stopped.
func (a *Account) OnBars(symbol string, bars []series.Candle, f series.Freshness, afterGap bool) []Execution {
	var out []Execution
	for i, b := range bars {
		end := int64(math.MaxInt64 / 1000) // the last bar's close is the price now, after any order
		if i+1 < len(bars) {
			end = bars[i+1].Time
		}
		out = append(out, a.bar(symbol, b, end, b.Time*1000, f, afterGap)...)
	}
	return out
}

// bar fills along b's path the orders placed before it opened. end is when it closed (Unix seconds; 0 when
// that isn't known): an order placed while it was forming acts on its close, which came after the order, as
// TradingView fills on the prices after an order; the path before the order is unknown, so it isn't used.
func (a *Account) bar(sym string, b series.Candle, end, at int64, f series.Freshness, gap bool) []Execution {
	// An order placed after the bar opened wasn't there for its path.
	only := func(o *Order) bool { return o.Placed <= b.Time*1000 }
	// A market order that waited for its market fills at the open of the first bar after it was placed: the
	// session's first price.
	out := a.opened(sym, Price{Last: b.Open}, b.Time*1000, at, f, gap)
	// The open is a price with a time, the bar's: it fills what it reaches, and expires what was over by then.
	out = append(out, a.move(sym, b.Open, b.Open, atStart, "", at, f, gap, only)...)
	// Of the rest of a bar that is over only the path is known, not when in it a price came: an order whose
	// time in force ends inside the bar is cancelled before the path, since a fill on it could be from after
	// its expiry. The bar that is forming, and one whose end isn't known, expire by the time of their prices
	// (move).
	if end > 0 && end < math.MaxInt64/1000 {
		a.expire(sym, b.Open, end*1000)
	}
	path := []float64{b.High, b.Low, b.Close}
	if math.Abs(b.High-b.Open) > math.Abs(b.Open-b.Low) {
		path = []float64{b.Low, b.High, b.Close}
	}
	cur := b.Open
	for _, p := range path {
		out = append(out, a.move(sym, cur, p, atLimit, "", at, f, gap, only)...)
		cur = p
	}
	if end > 0 {
		inside := func(o *Order) bool { return o.Placed > b.Time*1000 && o.Placed < end*1000 }
		out = append(out, a.move(sym, b.Close, b.Close, atStart, "", at, f, gap, inside)...)
	}
	return out
}

// OnForming fills from the change in the forming bar since prev: a new high above prev.High or a new low
// below prev.Low that isn't the close is a wick, which the market went through between two updates, so it
// fills a limit or a stop at its price; then the close, the price now, as OnPrice: a limit that it is through
// fills at it. A now that is another bar than prev is its whole path (OnBar). at is the time of the fills, in
// Unix ms.
func (a *Account) OnForming(symbol string, prev, now series.Candle, at int64, f series.Freshness) []Execution {
	return a.forming(symbol, prev, now, math.MaxInt64/1000, at, f, nil)
}

// OnFormingBy is OnForming for a bar that ended at by (Unix ms) and is seen again: a poll of a market that
// is closed, or between its sessions, repeats its last bar. An order placed after the bar ended doesn't act
// on it, as no price of the bar came after the order; it waits for the next bar.
func (a *Account) OnFormingBy(symbol string, prev, now series.Candle, at int64, f series.Freshness, by int64) []Execution {
	return a.forming(symbol, prev, now, by/1000, at, f, func(o *Order) bool { return o.Placed <= by })
}

// OnPriceBy is OnPrice with the close of a bar that ended at by (Unix ms): only orders placed by then act.
func (a *Account) OnPriceBy(symbol string, px float64, at int64, f series.Freshness, by int64) []Execution {
	return a.move(symbol, px, px, atStart, "", at, f, false, func(o *Order) bool { return o.Placed <= by })
}

// forming is OnForming for a bar that ends at end (Unix seconds), with only, when not nil, picking the
// orders of the move within one bar.
func (a *Account) forming(symbol string, prev, now series.Candle, end, at int64, f series.Freshness, only func(*Order) bool) []Execution {
	if prev.Time != now.Time || prev == (series.Candle{}) {
		return a.bar(symbol, now, end, at, f, false) // its close is the price now
	}
	var path []float64
	// A new extreme that is the close is the last price, not a wick: the price went there last.
	hi, lo := now.High > prev.High && now.High != now.Close, now.Low < prev.Low && now.Low != now.Close
	switch {
	case hi && lo && math.Abs(now.High-prev.Close) <= math.Abs(prev.Close-now.Low):
		path = []float64{now.High, now.Low}
	case hi && lo:
		path = []float64{now.Low, now.High}
	case hi:
		path = []float64{now.High}
	case lo:
		path = []float64{now.Low}
	}
	var out []Execution
	cur := prev.Close
	for _, p := range path {
		out = append(out, a.move(symbol, cur, p, atLimit, "", at, f, false, only)...)
		cur = p
	}
	// From the last wick to the close the price went through a limit or a stop on the way; from the last
	// update's close, with no wick between, it was seen only where it is now, which fills a limit that it is
	// through at that better price.
	if len(path) > 0 {
		out = append(out, a.move(symbol, cur, now.Close, atLimit, "", at, f, false, only)...)
	}
	return append(out, a.move(symbol, now.Close, now.Close, atStart, "", at, f, false, only)...)
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func positive(p *float64) bool { return p != nil && *p > 0 && !math.IsInf(*p, 0) }

// check refuses an order that can't be placed as it is. A stop's trigger sent as stopPrice is moved to price,
// where today's browser keeps it.
func check(o *Order) error {
	if o.Type == Stop && o.Price == nil && o.StopPrice != nil {
		o.Price, o.StopPrice = o.StopPrice, nil
	}
	switch {
	case o.Symbol == "":
		return invalid("an order needs a symbol")
	case o.Side != Buy && o.Side != Sell:
		return invalid("side must be buy or sell, not %q", o.Side)
	case !(o.Qty > 0) || math.IsInf(o.Qty, 0):
		return invalid("the quantity must be more than 0")
	}
	switch o.Type {
	case Market:
	case Limit, Stop:
		if !positive(o.Price) {
			return invalid("a %s order needs a price above 0", o.Type)
		}
	case StopLimit:
		if !positive(o.Price) || !positive(o.StopPrice) {
			return invalid("a stop limit order needs a stop price and a limit price above 0")
		}
	default:
		return invalid("unknown order type %q: use market, limit, stop or stopLimit", o.Type)
	}
	return nil
}

// afford refuses opening q of symbol at px when its margin and fee are more than the buying power (P until
// TM2: working orders reserve nothing, and an order that only reduces a position is never refused), or when
// the symbol's currency has no rate to count them in. more says what is asked: "it" or "the new quantity".
// at (Unix ms; 0 when not known) is when: a rate older than MaxRateAge then is refused too.
func (a *Account) afford(symbol string, q, px float64, at int64, more string) error {
	if !(q > 0) {
		return nil
	}
	margin, fee, ok := a.marginOf(symbol, q, px)
	t := a.MarketTerms(symbol)
	switch {
	case t.PointValue == UnknownPointValue:
		return fmt.Errorf("%w: TradeCraft doesn't know the contract multiplier (point value) of %s, so it can't count the money of a position in it", ErrRejected, symbol)
	case !ok && t.Currency == Unknown:
		return fmt.Errorf("%w: TradeCraft can't tell which currency %s is priced in, so it can't count the margin of a position in it", ErrRejected, symbol)
	case !ok:
		return fmt.Errorf("%w: there is no %s to %s rate yet to count this order's margin in, so it isn't placed: try again in a moment", ErrRejected, t.Currency, a.currency())
	case at > 0 && a.RateAge(t.Currency, at) > MaxRateAge:
		return fmt.Errorf("%w: the %s to %s rate is %s old, too old to count this order's margin in, so it isn't placed: try again once it is renewed", ErrRejected, t.Currency, a.currency(), Age(a.RateAge(t.Currency, at)))
	}
	if bp := a.buyingPower(); margin+fee > bp+1e-9 {
		lev := ""
		if t.Leverage != 1 {
			lev = fmt.Sprintf(" at %gx", t.Leverage)
		}
		return fmt.Errorf("%w: %s needs %.2f %s of margin%s and the account's buying power (its available funds) is %.2f %s", ErrRejected, more, margin+fee, a.currency(), lev, bp, a.currency())
	}
	return nil
}

// affordOrder refuses an order on side of qty at entry that adds to a position opened on old terms (close it
// first), or whose opening part's margin, on today's terms, is more than the buying power that closing the
// position it crosses leaves (TM2).
func (a *Account) affordOrder(symbol string, side Side, qty, entry float64, kind string, at int64, f series.Freshness, more string) error {
	pos := a.Positions[symbol].Qty
	adds := pos != 0 && (pos > 0) == (side == Buy)
	if adds && a.OldTerms(symbol) {
		return fmt.Errorf("%w: the position in %s was opened before leverage and point values applied to it, so it can't be added to: close it first, then open a new one", ErrRejected, symbol)
	}
	q := a.opening(symbol, side, qty)
	if q <= 0 || pos == 0 || adds {
		return a.afford(symbol, q, entry, at, more)
	}
	// It crosses the position: the margin of the part it opens must fit in what closing the rest leaves.
	closed := a.Clone()
	closed.fill(symbol, side, math.Abs(pos), entry, kind, "", "", at, f, false)
	return closed.afford(symbol, q, entry, at, more)
}

// opening is how much of an order on side of qty opens or adds to the symbol's position.
func (a *Account) opening(sym string, side Side, qty float64) float64 {
	pos := a.Positions[sym].Qty
	if pos == 0 || (pos > 0) == (side == Buy) {
		return qty
	}
	return math.Max(0, qty-math.Abs(pos))
}

func (a *Account) newID(at int64) string {
	base := fmt.Sprintf("o%d", at)
	id := base
	// Neither a working order's id nor one the history has: a market order and a close in the same
	// millisecond are two orders.
	taken := func(id string) bool {
		for _, x := range []string{id, id + "s", id + "t"} {
			if a.working(x) || slices.ContainsFunc(a.History, func(e Execution) bool { return e.OrderID == x }) {
				return true
			}
		}
		return false
	}
	for n := 2; taken(id); n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id
}

// hasCID is whether an order or a fill of the account came from a Place with this client id.
func (a *Account) hasCID(cid string) bool {
	return slices.Contains(a.CIDs, cid) || slices.ContainsFunc(a.Orders, func(o Order) bool { return o.CID == cid }) ||
		slices.ContainsFunc(a.History, func(e Execution) bool { return e.CID == cid })
}

// maxCIDs is how many client ids an account keeps.
const maxCIDs = 1000

// seen keeps cid among the account's client ids.
func (a *Account) seen(cid string) {
	if cid == "" {
		return
	}
	a.CIDs = append(a.CIDs, cid)
	if n := len(a.CIDs); n > maxCIDs {
		a.CIDs = slices.Clone(a.CIDs[n-maxCIDs:])
	}
}

// followed is the symbols the account's working orders and positions follow.
func (a *Account) followed() map[string]bool {
	out := map[string]bool{}
	for i := range a.Orders {
		if o := &a.Orders[i]; o.odd == nil && known(o) {
			out[o.Symbol] = true
		}
	}
	for s, p := range a.Positions {
		if p.Qty != 0 {
			out[s] = true
		}
	}
	return out
}

// limited refuses an order past MaxWorkingOrders or MaxSymbols.
func (a *Account) limited(o *Order, children int, waits bool) error {
	if err := a.CanFollow(o.Symbol); err != nil {
		return err
	}
	add := children // a market order's brackets are working orders too
	if o.Type != Market || waits {
		add++
	}
	if add == 0 {
		return nil
	}
	n := 0
	for i := range a.Orders {
		if x := &a.Orders[i]; x.odd == nil && known(x) {
			n++
		}
	}
	if n+add > MaxWorkingOrders {
		return fmt.Errorf("%w: the account has %d working orders, the most it can", ErrRejected, MaxWorkingOrders)
	}
	return nil
}

// Place is PlaceAt with the last price only.
func (a *Account) Place(o Order, last float64, at int64, f series.Freshness) ([]Execution, error) {
	return a.PlaceAt(o, Price{Last: last}, at, f)
}

// PlaceAt places o, with the brackets it asks for, at time at (Unix ms) while the symbol's price is px, and
// returns what filled at once. A market order fills at the ask for a buy and the bid for a sell, or at the
// last price when px has no quote; a limit or stop order that that price is already through fills at it, as
// TradingView fills a marketable order. While px.Waits (the market is closed) nothing fills at once: a market
// order waits for the next session's first price and a limit or stop for that session's first bar. A Place whose CID the account has seen, in a working order or in the
// history, changes nothing and returns nothing: it is a retry of that one. An order past the buying power is
// ErrRejected, and one that can't be placed as it is ErrInvalid.
func (a *Account) PlaceAt(o Order, px Price, at int64, f series.Freshness) ([]Execution, error) {
	if o.CID != "" && a.hasCID(o.CID) {
		return nil, nil
	}
	o = o.clone()
	if err := check(&o); err != nil {
		return nil, err
	}
	if err := a.refuseOpening(o.Symbol, o.Side, o.Qty); err != nil { // closing what is held is still allowed
		return nil, err
	}
	if pos := a.Positions[o.Symbol].Qty; a.untradable(o.Symbol) && pos != 0 && (pos > 0) != (o.Side == Buy) && !o.IsBracket && o.Qty > math.Abs(pos) {
		o.Qty = math.Abs(pos) // past the position by rounding only: it closes it, with no dust the other way
	}
	switch {
	case o.Type == Market || o.IsBracket:
		o.Expiry = 0 // only an order that waits has a time in force
	case o.Expiry != 0 && o.Expiry <= at:
		return nil, invalid("the order's expiry is not after now")
	}
	last, kind := px.For(o.Side)
	entry := last
	if o.Type != Market {
		entry = *o.Price
	} else if !(last > 0) {
		return nil, invalid("there is no price for %s to fill a market order at", o.Symbol)
	}
	children, err := bracketsOf(o, entry)
	if err != nil {
		return nil, err
	}
	waits := o.Type == Market && px.Waits && !o.IsBracket
	if err := a.limited(&o, len(children), waits); err != nil {
		return nil, err
	}
	if !o.IsBracket {
		if err := a.affordOrder(o.Symbol, o.Side, o.Qty, entry, kind, at, f, "it"); err != nil {
			return nil, err
		}
	}
	if o.ID == "" || a.working(o.ID) {
		o.ID = a.newID(at)
	}
	if o.Placed == 0 {
		o.Placed = at
	}
	o.Bracket = Bracket{}
	for i := range children {
		children[i].ID, children[i].Placed = o.ID+children[i].ID, at
		if len(children) == 2 {
			children[i].OCO = "oco" + o.ID
		}
	}
	a.seen(o.CID)
	a.now = at
	if !o.IsBracket {
		a.log(at, "%s", placeText(o, children))
	}
	if o.Type == Market && !waits {
		if len(children) > 0 && a.Positions[o.Symbol].Qty != 0 && (a.Positions[o.Symbol].Qty > 0) == (o.Side == Buy) {
			// The position's exits that the order's replace go before its fill, as TradingView logs it.
			kinds := map[OrderType]bool{}
			for _, c := range children {
				kinds[c.Type] = true
			}
			a.drop(at, func(x *Order) bool {
				return x.Symbol == o.Symbol && known(x) && isExit(x) && kinds[x.Type] && a.active(x) && a.closing(x)
			})
		}
		ex := []Execution{a.ordered(a.fill(o.Symbol, o.Side, o.Qty, last, kind, o.Note, o.CID, at, f, false), o.ID)}
		if len(children) > 0 {
			a.Orders = append(a.Orders, children...)
			for _, c := range children {
				a.log(at, "Order %s successfully placed", c.ID)
			}
			a.SyncBrackets(o.Symbol)
		}
		return ex, nil
	}
	for i := range children {
		children[i].Parent = o.ID
	}
	a.Orders = append(a.Orders, o)
	a.Orders = append(a.Orders, children...)
	a.log(at, "Order %s successfully placed", o.ID)
	for _, c := range children {
		a.log(at, "Order %s successfully placed", c.ID)
	}
	if waits {
		why := px.Why
		if why == "" {
			why = "the market is closed"
		}
		a.log(at, "Order %s waits: %s; it fills at the next price of the market's session", o.ID, why)
	}
	if !(last > 0) || px.Waits {
		// Nothing trades while the market is closed: a market order waits for the next session's first price
		// (OnOpen), and a limit or stop that the last price is through for the first bar of that session.
		return nil, nil
	}
	id := o.ID
	return a.move(o.Symbol, last, last, atStart, kind, at, f, false, func(x *Order) bool { return x.ID == id || x.Parent == id }), nil
}

// Modify is ModifyAt at no known time: the age of the rate isn't checked.
func (a *Account) Modify(id string, o Order) error { return a.ModifyAt(id, o, 0) }

// ModifyAt changes the price, stop price, quantity and note of a working order to those o has (a field o
// leaves empty stays), at time at (Unix ms). A new quantity of an entry is its brackets' too.
func (a *Account) ModifyAt(id string, o Order, at int64) error {
	i := slices.IndexFunc(a.Orders, func(x Order) bool { return x.odd == nil && x.ID == id && known(&x) })
	if i < 0 {
		return invalid("there is no working order %q", id)
	}
	m := a.Orders[i].clone()
	if o.Price != nil {
		m.Price = clonePtr(o.Price)
	}
	if o.StopPrice != nil {
		if m.Type == Stop {
			m.Price = clonePtr(o.StopPrice)
		} else {
			m.StopPrice = clonePtr(o.StopPrice)
		}
	}
	if o.Qty != 0 {
		m.Qty = o.Qty
	}
	if o.Note != "" {
		m.Note = o.Note
	}
	if err := check(&m); err != nil {
		return err
	}
	if err := a.bracketsHold(&m); err != nil {
		return err
	}
	if m.Qty > a.Orders[i].Qty && !m.IsBracket {
		if err := a.refuseOpening(m.Symbol, m.Side, m.Qty); err != nil {
			return err
		}
	}
	if old := a.Orders[i]; m.Qty > old.Qty && !m.IsBracket {
		if px, ok := level(&m); ok {
			if pos := a.Positions[m.Symbol].Qty; pos != 0 && (pos > 0) == (m.Side == Buy) && a.OldTerms(m.Symbol) {
				return fmt.Errorf("%w: the position in %s was opened before leverage and point values applied to it, so it can't be added to: close it first, then open a new one", ErrRejected, m.Symbol)
			}
			q := a.opening(m.Symbol, m.Side, m.Qty) - a.opening(m.Symbol, m.Side, old.Qty)
			if err := a.afford(m.Symbol, q, px, at, "the new quantity"); err != nil {
				return err
			}
		}
	}
	if m.Qty != a.Orders[i].Qty {
		for j := range a.Orders {
			if a.Orders[j].IsBracket && a.Orders[j].Parent == id {
				a.Orders[j].Qty = m.Qty
			}
		}
	}
	a.Orders[i] = m
	a.log(at, "%s", modifiedText(m, a))
	a.log(at, "Order %s modification confirmed", m.ID)
	return nil
}

// MoveGroupAt moves the working order id to price and the brackets that wait for it by as much, at time at
// (Unix ms): TradingView's drag of the entire group, with the Shift key held. A stop limit's limit goes with
// its stop. Each bracket stays as far from its entry as it was, so none changes side.
func (a *Account) MoveGroupAt(id string, price float64, at int64) error {
	i := slices.IndexFunc(a.Orders, func(x Order) bool { return x.odd == nil && x.ID == id && known(&x) })
	if i < 0 {
		return invalid("there is no working order %q", id)
	}
	// Only an entry with brackets that wait for it is a group: a position's own exit is moved by Modify, with
	// its check against the price.
	if tp, sl := a.BracketsOf(id); isExit(&a.Orders[i]) || tp == nil && sl == nil {
		return invalid("the order %q has no take profit or stop loss that waits for it to move with it", id)
	}
	cur, ok := level(&a.Orders[i])
	if !ok || !(price > 0) || math.IsInf(price, 0) {
		return invalid("a %s order needs a price above 0", a.Orders[i].Type)
	}
	moved := func(p float64) float64 { return math.Round((p+price-cur)*1e10) / 1e10 }
	for j := range a.Orders {
		if c := &a.Orders[j]; (j == i || c.Parent == id && known(c)) && c.Price != nil && !(moved(*c.Price) > 0) {
			return invalid("the group can't be moved to %s: its %s would be at or under 0", plain(price), c.Note)
		}
	}
	for j := range a.Orders {
		c := &a.Orders[j]
		if j != i && !(c.Parent == id && known(c)) {
			continue
		}
		c.Price = clonePtr(c.Price)
		if c.Price != nil {
			*c.Price = moved(*c.Price)
		}
		if j == i && c.Type == StopLimit {
			c.StopPrice = &price
		}
	}
	a.log(at, "%s", modifiedText(a.Orders[i], a))
	a.log(at, "Order %s modification confirmed", id)
	return nil
}

// bracketsHold refuses a change that leaves m, as it would be, with a take profit or a stop loss on the wrong
// side of an entry that still waits: m's own, when it is an entry with brackets, or the entry m is a bracket
// of. A position's exits are checked against the price there is (CheckModify), which this has none of.
func (a *Account) bracketsHold(m *Order) error {
	for i := range a.Orders {
		o := &a.Orders[i]
		if o.odd != nil || !known(o) || o.ID == m.ID {
			continue
		}
		switch {
		case o.Parent == m.ID && isExit(o) && m.Price != nil && o.Type != StopLimit:
			if err := bracketSide(m.Side, o.Type == Limit, o.Price, *m.Price); err != nil {
				return err
			}
		case m.Parent == o.ID && isExit(m) && o.Price != nil && m.Type != StopLimit:
			if err := bracketSide(o.Side, m.Type == Limit, m.Price, *o.Price); err != nil {
				return err
			}
		}
	}
	return nil
}

// Cancel removes a working order and the brackets that wait for it.
func (a *Account) Cancel(id string) error { return a.CancelAt(id, 0) }

// CancelAt is Cancel at time at (Unix ms), which the log's entries have.
func (a *Account) CancelAt(id string, at int64) error {
	if !a.working(id) {
		return invalid("there is no working order %q", id)
	}
	a.drop(at, func(o *Order) bool { return o.ID == id })
	a.drop(at, func(o *Order) bool { return o.Parent == id })
	return nil
}

// ClosePosition is CloseAt with the last price only.
func (a *Account) ClosePosition(symbol string, qty, last float64, at int64, f series.Freshness) ([]Execution, error) {
	return a.CloseAt(symbol, qty, Price{Last: last}, at, f)
}

// CloseAt closes qty of symbol's position (all of it for 0 or more than there is) at px, as a market order:
// a long at the bid and a short at the ask, or at the last price without a quote. Its stop loss and take
// profit shrink to what is left or go; other working orders stay, as on TradingView.
func (a *Account) CloseAt(symbol string, qty float64, px Price, at int64, f series.Freshness) ([]Execution, error) {
	pos, ok := a.Positions[symbol]
	if !ok || pos.Qty == 0 {
		return nil, invalid("there is no position in %s", symbol)
	}
	q := math.Abs(pos.Qty)
	if qty > 0 && qty < q {
		q = qty
	}
	side := Buy
	if pos.Qty > 0 {
		side = Sell
	}
	last, kind := px.For(side)
	if !(last > 0) {
		return nil, invalid("there is no price for %s to close at", symbol)
	}
	// A close is a market order, as on TradingView: it has an id, and the log says so.
	id := a.newID(at)
	a.log(at, "%s", placeText(Order{Symbol: symbol, Side: side, Type: Market, Qty: q}, nil))
	return []Execution{a.ordered(a.fill(symbol, side, q, last, kind, "closed", "", at, f, false), id)}, nil
}

// Reverse is ReverseAt with the last price only.
func (a *Account) Reverse(symbol string, last float64, at int64, f series.Freshness) ([]Execution, error) {
	return a.ReverseAt(symbol, Price{Last: last}, at, f)
}

// ReverseAt turns symbol's position the other way at px, as one market order of twice its size: a sell at
// the bid or a buy at the ask, or at the last price without a quote. Its stop loss and take profit go.
func (a *Account) ReverseAt(symbol string, px Price, at int64, f series.Freshness) ([]Execution, error) {
	pos, ok := a.Positions[symbol]
	if !ok || pos.Qty == 0 {
		return nil, invalid("there is no position in %s", symbol)
	}
	side := Buy
	if pos.Qty > 0 {
		side = Sell
	}
	if a.untradable(symbol) { // a reverse opens the position on the other side
		return nil, fmt.Errorf("%w: %s: %s", ErrRejected, NonTradable, symbol)
	}
	last, kind := px.For(side)
	if !(last > 0) {
		return nil, invalid("there is no price for %s to reverse at", symbol)
	}
	// The new position, on the other side, must be within what closing the old one leaves.
	closed := a.Clone()
	closed.fill(symbol, side, math.Abs(pos.Qty), last, kind, "", "", at, f, false)
	if err := closed.afford(symbol, math.Abs(pos.Qty), last, at, "the reversed position"); err != nil {
		return nil, err
	}
	id := a.newID(at)
	a.log(at, "%s", placeText(Order{Symbol: symbol, Side: side, Type: Market, Qty: 2 * math.Abs(pos.Qty)}, nil))
	return []Execution{a.ordered(a.fill(symbol, side, 2*math.Abs(pos.Qty), last, kind, "reversed", "", at, f, false), id)}, nil
}

// Marketable is MarketableAt with the last price only.
func (a *Account) Marketable(id string, last float64, at int64, f series.Freshness) []Execution {
	return a.MarketableAt(id, Price{Last: last}, at, f)
}

// MarketableAt fills the working order id, and what waits for it, where its side's price in px (the ask for
// a buy, the bid for a sell, else the last) is already through it: at that price, as PlaceAt fills a
// marketable order. For an order that Modify moved through the price.
func (a *Account) MarketableAt(id string, px Price, at int64, f series.Freshness) []Execution {
	i := slices.IndexFunc(a.Orders, func(x Order) bool { return x.odd == nil && x.ID == id })
	if i < 0 {
		return nil
	}
	last, kind := px.For(a.Orders[i].Side)
	if !(last > 0) || px.Waits { // a closed market fills nothing
		return nil
	}
	return a.move(a.Orders[i].Symbol, last, last, atStart, kind, at, f, false, func(x *Order) bool { return x.ID == id || x.Parent == id })
}

// MaxWorkingOrders and MaxSymbols are how many working orders an account can have, and how many symbols its
// orders and positions can follow: each followed symbol is a live stream or a poll of the app's.
const (
	MaxWorkingOrders = 500
	MaxSymbols       = 100
)
