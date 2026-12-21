// Package paper is the paper trading account as pure Go: orders, brackets, fills and P&L, in the model of
// TradingView's Paper Trading (overview decision 12) and with the JSON that today's browser keeps under the
// state's "paper" key (web/js/panels.js and web/js/paper.js). The server's paper engine fills the live
// account with it, and the shell's replay trading can use it too: it reads no files and asks no network.
//
// Times are Unix milliseconds, as the browser's history has them. Prices and quantities are float64, as
// they are in the browser, and the fill arithmetic is its own, step for step.
package paper

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"tradecraft/internal/series"
)

// Side is "buy" or "sell".
type Side string

// OrderType is how an order fills.
type OrderType string

const (
	Buy  Side = "buy"
	Sell Side = "sell"

	Market    OrderType = "market"
	Limit     OrderType = "limit"     // Price
	Stop      OrderType = "stop"      // its trigger in Price, as today's browser keeps it
	StopLimit OrderType = "stopLimit" // the trigger in StopPrice, the limit in Price
)

// Bracket is the take profit and stop loss that come with an order, in prices. It is what a request asks
// for; the account keeps them as orders of their own, as today's browser does (Place).
type Bracket struct{ TakeProfit, StopLoss *float64 }

// Order is a working order, or one being placed.
type Order struct {
	ID        string    `json:"id"`
	Symbol    string    `json:"symbol"`
	Side      Side      `json:"side"`
	Type      OrderType `json:"type"`
	Price     *float64  `json:"price,omitempty"`
	StopPrice *float64  `json:"stopPrice,omitempty"`
	Qty       float64   `json:"qty"`
	Bracket   Bracket   `json:"-"` // read from a request's takeProfit and stopLoss; never kept
	// IsBracket marks a take profit or stop loss that came with an entry. With Parent set it waits for that
	// order to fill; Parent is empty for one that came with a market order.
	IsBracket bool   `json:"bracket,omitempty"`
	Parent    string `json:"parent,omitempty"`
	OCO       string `json:"oco,omitempty"` // the orders that share it cancel each other: one fills, the rest go
	Note      string `json:"note,omitempty"`
	Placed    int64  `json:"placed,omitempty"`
	// Expiry is when the order stops waiting (Unix ms), TradingView's time in force: at the first price of
	// its symbol at or after it the order is cancelled, not filled. 0 is good till cancelled.
	Expiry int64 `json:"expiry,omitempty"`
	// CID is the client's id for this order: a second Place with the same CID is the first order.
	CID string `json:"cid,omitempty"`
	// Closes marks a market order that a Close (CloseOrder) or a Reverse (ReverseOrder) placed while its
	// market waited (Price.Waits). It is reduce-only, as TradingView's Close is: it is sized when it fills, for
	// what is held then on the other side (twice that for a reverse), and cancelled, with a history line, when
	// nothing is. A request can't set it (the routes clear it).
	Closes string `json:"closes,omitempty"`
	// Extra is the fields that this model doesn't know, written back as they were.
	Extra map[string]json.RawMessage `json:"-"`

	nulls []string        // known fields that were null when read, and are written back so
	odd   json.RawMessage // an entry that isn't an object, kept as it was
}

// Position is what is held of a symbol: a negative Qty is short. Currency and Leverage are the terms it was
// opened on (Terms): the currency its prices are in ("" for the account's) and its market's leverage.
type Position struct {
	Qty        float64                    `json:"qty"`
	Avg        float64                    `json:"avg"`
	Currency   string                     `json:"currency,omitempty"`
	Leverage   float64                    `json:"leverage,omitempty"`
	PointValue float64                    `json:"pointValue,omitempty"` // a futures contract's multiplier; none is 1
	Extra      map[string]json.RawMessage `json:"-"`
	nulls      []string
}

// Execution is one fill, the history's entry.
type Execution struct {
	Time     int64   `json:"time"`
	Symbol   string  `json:"symbol"`
	Side     Side    `json:"side"`
	Qty      float64 `json:"qty"`
	Price    float64 `json:"price"`
	Fee      float64 `json:"fee"`
	Realized float64 `json:"realized"` // the realized P&L less the fee, as today's browser counts it
	Note     string  `json:"note"`
	// Currency is the symbol's currency when it isn't the account's, and Rate what one of it was worth in the
	// account's at the fill (TradingView's "currency: USDT, rate: 0.998840"): Fee and Realized are in the
	// account's currency. Without a rate (Rate 0) they are in Currency, and AccountFee is the part of the
	// commission that is in the account's.
	Currency   string  `json:"currency,omitempty"`
	Rate       float64 `json:"rate,omitempty"`
	AccountFee float64 `json:"accountFee,omitempty"`
	// PriceKind is which price a market order filled at: "ask", "bid" or "last" (no quote was had); "" for
	// a working order that the price reached.
	PriceKind string `json:"priceKind,omitempty"`
	// Avg is the position's average price before a fill that closed some of it (TradingView's "Position AVG
	// Price was").
	Avg float64 `json:"avg,omitempty"`
	// PointValue is a futures contract's multiplier, by which its price moves were counted (TradingView's
	// "point value: 50.000000"); none is 1.
	PointValue float64 `json:"pointValue,omitempty"`
	// Cancelled marks an entry that isn't a fill: a working order the account cancelled when it was reached
	// (Note says why), at the price that reached it.
	Cancelled bool   `json:"cancelled,omitempty"`
	CID       string `json:"cid,omitempty"`
	// OrderID is the order that filled, or that was cancelled.
	OrderID string `json:"orderId,omitempty"`
	// Closed is how much of the fill closed the position there was; the rest opened one.
	Closed float64 `json:"closed,omitempty"`
	// CloseFee is, of a fill that closed a position and opened one on the other side, the part of Fee that is
	// the closing part's: the rest is the commission of the position it opened. A fill that only closes or
	// only opens has none, and its Fee is all of the one or the other.
	CloseFee float64 `json:"closeFee,omitempty"`
	// Conversion is, in an entry that is no fill (Qty 0), what the account had realized in Currency while it
	// had no rate, turned into the account's currency at Rate when one came: Realized is what went into the
	// balance.
	Conversion float64 `json:"conversion,omitempty"`
	// Balance is the account's balance after the fill (the Balance history's "Balance after"); nil in an
	// entry written before it was kept.
	Balance *float64 `json:"balance,omitempty"`
	// Fresh is how current the price it filled at was; the history says "delayed" when it was.
	Fresh series.Freshness `json:"-"`
	// AfterGap: it filled on the bars that came after the stream had been down or the app stopped.
	AfterGap bool                       `json:"afterGap,omitempty"`
	Extra    map[string]json.RawMessage `json:"-"`
	nulls    []string
}

// Commission is TradingView's Commission Settings: Kind "percent" (Value % of the order's value), "fixed"
// (Value an order) or "perContract" (Value a unit). Off by default (P until TM2).
type Commission struct {
	Kind  string  `json:"kind"`
	Value float64 `json:"value"`
}

// Account is the paper account.
type Account struct {
	Initial float64 `json:"initial"`
	// Currency is the account's (AccountCurrency); an account written before currencies has none, and is in
	// dollars too.
	Currency string `json:"currency,omitempty"`
	// Balance is the starting balance and everything realized, fees taken off, in the account's currency.
	// An account written before it kept "cash", the balance less what its positions cost at 1:1, from which
	// it is read (UnmarshalJSON).
	Balance float64 `json:"balance"`
	FeePct  float64 `json:"feePct"`
	// Commission, when set, takes the place of FeePct; nil keeps FeePct, as today's browser does.
	Commission *Commission         `json:"commission,omitempty"`
	Positions  map[string]Position `json:"positions"`
	Orders     []Order             `json:"orders"`
	History    []Execution         `json:"history"`
	// CIDs are the client ids of the last orders placed, newest last, so that a retry is known after its
	// order was filled, cancelled or reset away and the history no longer has it.
	CIDs []string `json:"cids,omitempty"`
	// Activity is the account's log, newest first (ActivityLog): each call of it and what came of it, in
	// TradingView's sentences (measurements 51). It keeps the last maxActivity entries.
	Activity []Activity `json:"activity,omitempty"`
	// Rates is the last rate of each currency the account has met, to its own.
	Rates map[string]Rate `json:"rates,omitempty"`
	// Unconverted is, by currency, what was realized in a symbol's currency while there was no rate for it:
	// kept in that currency rather than counted at a rate guessed.
	Unconverted map[string]float64 `json:"unconverted,omitempty"`
	// Market is how each symbol trades (TermsOf in the app). Nil keeps every symbol in the account's currency
	// at 1x, as the replay account and the tests have it.
	Market func(symbol string) Terms `json:"-"`
	// Tradable is whether the account trades a symbol (Tradable in the app's live account). Nil trades every
	// symbol, as the replay account and the tests have it: Replay Trading works on any symbol.
	Tradable func(symbol string) bool `json:"-"`
	// Marks is what each position is valued at for the buying power (Available): the engine's last prices.
	// Nil, or a symbol it has no price for, values a position at its average price.
	Marks func(symbol string, qty float64) (float64, bool) `json:"-"`
	Extra map[string]json.RawMessage                       `json:"-"`
	nulls []string
	// changes counts the changes the account made of itself that are no fill (an order cancelled when it was
	// reached), so that the engine writes them: Changes.
	changes int
	// now is the time of the change under way (Unix ms), for the log's entries of what it brings with it.
	now int64
}

// Changes is how many changes the account made of itself that are no fill. A copy has its original's count.
func (a *Account) Changes() int { return a.changes }

// ErrRejected is an order the account refuses: more than its buying power.
var ErrRejected = errors.New("order rejected")

// ErrInvalid is an order that can't be placed as it is, or a change of one that isn't there.
var ErrInvalid = errors.New("invalid order")

// maxHistory is how many executions the history keeps, as today's browser does.
const maxHistory = 500

// DefaultInitial is TradingView's starting balance (P).
const DefaultInitial = 100000

// Fresh is a new account with initial in cash (DefaultInitial when it is 0 or less), and TradingView's paper
// commission (P: none).
func Fresh(initial float64) *Account {
	if !(initial > 0) {
		initial = DefaultInitial
	}
	return &Account{Initial: initial, Currency: AccountCurrency, Balance: initial, Positions: map[string]Position{}, Orders: []Order{}, History: []Execution{}}
}

// Reset empties the account with initial in cash, and keeps its fee and commission: an account that
// today's browser made keeps its feePct. Its rates and markets stay.
func (a *Account) Reset(initial float64) {
	f := Fresh(initial)
	f.FeePct, f.Commission, f.Extra, f.CIDs = a.FeePct, a.Commission, a.Extra, a.CIDs
	f.Rates, f.Market, f.Marks, f.Tradable = a.Rates, a.Market, a.Marks, a.Tradable
	*a = *f
}

// RevKey is the account's field with its revision: the live engine counts each change it writes, so that
// a copy can be told older or newer than another. It is kept with the fields this model doesn't know.
const RevKey = "rev"

// Rev is a's revision, 0 for an account that has none (one no engine wrote, or today's browser's).
func (a *Account) Rev() uint64 {
	var rev uint64
	if raw, ok := a.Extra[RevKey]; ok {
		if json.Unmarshal(raw, &rev) != nil {
			return 0
		}
	}
	return rev
}

// Clone is a copy of a that shares nothing with it.
func (a *Account) Clone() *Account {
	c := *a
	if a.Commission != nil {
		com := *a.Commission
		c.Commission = &com
	}
	c.Extra = cloneExtra(a.Extra)
	c.nulls = slices.Clone(a.nulls)
	c.CIDs = slices.Clone(a.CIDs)
	c.Activity = slices.Clone(a.Activity)
	c.Rates = maps.Clone(a.Rates)
	c.Unconverted = maps.Clone(a.Unconverted)
	c.Positions = make(map[string]Position, len(a.Positions))
	for k, p := range a.Positions {
		p.Extra, p.nulls = cloneExtra(p.Extra), slices.Clone(p.nulls)
		c.Positions[k] = p
	}
	c.Orders = make([]Order, len(a.Orders))
	for i, o := range a.Orders {
		c.Orders[i] = o.clone()
	}
	c.History = make([]Execution, len(a.History))
	for i, e := range a.History {
		e.Extra, e.nulls, e.Balance = cloneExtra(e.Extra), slices.Clone(e.nulls), clonePtr(e.Balance)
		c.History[i] = e
	}
	return &c
}

func (o Order) clone() Order {
	o.Price, o.StopPrice = clonePtr(o.Price), clonePtr(o.StopPrice)
	o.Bracket = Bracket{clonePtr(o.Bracket.TakeProfit), clonePtr(o.Bracket.StopLoss)}
	o.Extra, o.nulls, o.odd = cloneExtra(o.Extra), slices.Clone(o.nulls), slices.Clone(o.odd)
	return o
}

func clonePtr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneExtra(m map[string]json.RawMessage) map[string]json.RawMessage {
	if m == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(m))
	for k, v := range m {
		out[k] = slices.Clone(v)
	}
	return out
}

// Equity is the balance and what the positions gain or lose at price, or nothing for a symbol that price has
// none of, in the account's currency (Summary).
func (a *Account) Equity(price func(symbol string) (float64, bool)) float64 {
	return a.Summary(func(s string, _ float64) (float64, bool) { return price(s) }).Equity
}

func sign(x float64) float64 {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return 0
}

// fill is panels.js' fill: the position, the balance and the history entry, then the brackets kept to the
// position's size. The P&L and the fee are turned into the account's currency at the rate the account has
// for the symbol's; without one they are kept in the symbol's (Unconverted). kind is which price it filled
// at (Execution.PriceKind).
func (a *Account) fill(sym string, side Side, qty, px float64, kind, note, cid string, at int64, f series.Freshness, afterGap bool) Execution {
	signed := qty
	if side == Sell {
		signed = -qty
	}
	if a.Positions == nil {
		a.Positions = map[string]Position{}
	}
	pos := a.Positions[sym]
	t := a.TermsFor(sym) // the position's own, while it is open
	pv := t.pointValue()
	realized, closeQty := 0.0, 0.0
	e := Execution{Time: at, Symbol: sym, Side: side, Qty: qty, Price: px, PriceKind: kind, Note: note, CID: cid, Fresh: f, AfterGap: afterGap}
	if pos.Qty != 0 && sign(pos.Qty) != sign(signed) {
		closing := sign(signed) * math.Min(math.Abs(signed), math.Abs(pos.Qty))
		realized = -closing * (px - pos.Avg) * pv
		closeQty = math.Abs(closing)
		e.Avg, e.Closed = pos.Avg, closeQty
	}
	// The commission: on the part that closes at the position's terms, and on the part that opens a new one
	// at today's; a fixed one is an order's, once.
	nt := a.MarketTerms(sym)
	openQty := qty - closeQty
	if pos.Qty == 0 || closeQty == 0 {
		openQty = 0 // adds to the position, or opens one: all of it on the position's terms, below
	}
	feeQ, feeA := a.feeParts(qty-openQty, px*pv)
	closeQ, closeA := feeQ, feeA // the closing part's, of a fill that crosses the position
	if openQty > 0 {
		oq, oa := a.feeParts(openQty, px*nt.pointValue())
		feeQ += oq
		if c := a.Commission; c != nil && c.Kind == "perContract" {
			feeA += oa
		}
	}
	if pos.Qty == 0 {
		feeQ, feeA = a.feeParts(qty, px*nt.pointValue())
	}
	nq := pos.Qty + signed
	if math.Abs(nq) <= 1e-12*math.Max(math.Abs(pos.Qty), math.Abs(signed)) {
		nq = 0 // what float arithmetic leaves of a position that was closed by scaled brackets
	}
	held := Position{Qty: nq, Avg: pos.Avg, Currency: pos.Currency, Leverage: pos.Leverage, PointValue: pos.PointValue, Extra: pos.Extra}
	if pos.Qty == 0 || nq != 0 && sign(nq) != sign(pos.Qty) {
		// A new position, or the other side of one this fill closed: today's terms.
		held.Currency, held.Leverage, held.PointValue = nt.Currency, nt.Leverage, nt.PointValue
	}
	if held.Leverage == 1 {
		held.Leverage = 0
	}
	switch {
	case nq == 0:
		delete(a.Positions, sym)
	case pos.Qty == 0 || sign(nq) != sign(pos.Qty):
		held.Avg = px
		a.Positions[sym] = held
	case sign(signed) == sign(pos.Qty):
		held.Avg = (pos.Qty*pos.Avg + signed*px) / nq
		a.Positions[sym] = held
	default:
		a.Positions[sym] = held
	}
	e.Currency = t.Currency
	// The point value of what the fill leaves open: the new position's, or the one it changed.
	if ev := t; pos.Qty == 0 || openQty > 0 {
		if nt.PointValue > 0 && nt.PointValue != 1 {
			e.PointValue = nt.PointValue
		}
	} else if ev.PointValue > 0 && ev.PointValue != 1 {
		e.PointValue = ev.PointValue
	}
	if r, ok := a.RateOf(t.Currency); ok && t.Currency != Unknown {
		if t.Currency != "" {
			e.Rate = r
		}
		e.Fee = feeQ*r + feeA
		if openQty > 0 {
			e.CloseFee = closeQ*r + closeA
		}
		e.Realized = realized*r - e.Fee
		a.Balance += e.Realized
	} else {
		// No rate: what this fill realized stays in the symbol's currency, and only the part of the fee
		// that is in the account's own comes off the balance.
		e.Fee, e.Realized, e.AccountFee = feeQ, realized-feeQ, feeA
		if openQty > 0 {
			e.CloseFee = closeQ
		}
		if e.Realized != 0 {
			if a.Unconverted == nil {
				a.Unconverted = map[string]float64{}
			}
			a.Unconverted[t.Currency] += e.Realized
		}
		a.Balance -= feeA
	}
	after := a.Balance
	e.Balance = &after
	a.History = append([]Execution{e}, a.History...)
	if len(a.History) > maxHistory {
		a.History = a.History[:maxHistory]
	}
	a.now = at
	a.SyncBrackets(sym)
	return e
}

// ---------- JSON ----------

// split reads raw's members into v (an alias without methods), and keeps the members that known doesn't
// name in extra, and the names of the known ones that were null in nulls.
func split(raw []byte, v any, known ...string) (extra map[string]json.RawMessage, nulls []string, err error) {
	if err := json.Unmarshal(raw, v); err != nil {
		return nil, nil, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, nil, err
	}
	for k, m := range all {
		if !slices.Contains(known, k) {
			if extra == nil {
				extra = map[string]json.RawMessage{}
			}
			extra[k] = m
		} else if string(m) == "null" {
			nulls = append(nulls, k)
		}
	}
	slices.Sort(nulls)
	return extra, nulls, nil
}

// join writes v (an alias without methods) with extra's members and nulls' nulls where v has none.
func join(v any, extra map[string]json.RawMessage, nulls []string) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if len(extra) == 0 && len(nulls) == 0 {
		return b, nil
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	for _, k := range nulls {
		if _, ok := all[k]; !ok {
			all[k] = json.RawMessage("null")
		}
	}
	for k, m := range extra {
		if _, ok := all[k]; !ok {
			all[k] = m
		}
	}
	return json.Marshal(all)
}

type orderJSON Order

type orderWire struct {
	*orderJSON
	TakeProfit *float64 `json:"takeProfit,omitempty"`
	StopLoss   *float64 `json:"stopLoss,omitempty"`
}

var orderKeys = []string{"id", "symbol", "side", "type", "price", "stopPrice", "qty", "bracket", "parent", "oco", "note", "placed", "expiry", "cid", "closes", "takeProfit", "stopLoss"}

// The values of Order.Closes.
const (
	CloseOrder   = "close"
	ReverseOrder = "reverse"
)

func (o *Order) UnmarshalJSON(raw []byte) error {
	var probe any
	if err := json.Unmarshal(raw, &probe); err != nil {
		return err
	}
	if _, ok := probe.(map[string]any); !ok {
		*o = Order{odd: slices.Clone(raw)}
		return nil
	}
	*o = Order{}
	w := orderWire{orderJSON: (*orderJSON)(o)}
	extra, nulls, err := split(raw, &w, orderKeys...)
	if err != nil {
		return fmt.Errorf("an order: %w", err)
	}
	o.Bracket = Bracket{TakeProfit: w.TakeProfit, StopLoss: w.StopLoss}
	o.Extra, o.nulls = extra, nulls
	return nil
}

func (o Order) MarshalJSON() ([]byte, error) {
	if o.odd != nil {
		return o.odd, nil
	}
	return join(orderWire{orderJSON: (*orderJSON)(&o), TakeProfit: o.Bracket.TakeProfit, StopLoss: o.Bracket.StopLoss}, o.Extra, o.nulls)
}

type positionJSON Position

func (p *Position) UnmarshalJSON(raw []byte) error {
	*p = Position{}
	extra, nulls, err := split(raw, (*positionJSON)(p), "qty", "avg", "currency", "leverage", "pointValue")
	p.Extra, p.nulls = extra, nulls
	return err
}

func (p Position) MarshalJSON() ([]byte, error) { return join((*positionJSON)(&p), p.Extra, p.nulls) }

type executionJSON Execution

type executionWire struct {
	*executionJSON
	Fresh   *series.Freshness `json:"fresh,omitempty"`
	Delayed bool              `json:"delayed,omitempty"`
}

var executionKeys = []string{"time", "symbol", "side", "qty", "price", "fee", "realized", "note", "cid", "afterGap", "fresh", "delayed",
	"currency", "rate", "accountFee", "priceKind", "avg", "pointValue", "cancelled", "orderId", "closed", "balance", "closeFee", "conversion"}

func (e *Execution) UnmarshalJSON(raw []byte) error {
	*e = Execution{}
	w := executionWire{executionJSON: (*executionJSON)(e)}
	extra, nulls, err := split(raw, &w, executionKeys...)
	if err != nil {
		return fmt.Errorf("a history entry: %w", err)
	}
	if w.Fresh != nil {
		e.Fresh = *w.Fresh
	} else if w.Delayed {
		e.Fresh = series.Freshness{Kind: series.Delayed}
	}
	e.Extra, e.nulls = extra, nulls
	return nil
}

func (e Execution) MarshalJSON() ([]byte, error) {
	w := executionWire{executionJSON: (*executionJSON)(&e)}
	if e.Fresh.Kind != "" && e.Fresh.Kind != series.Live {
		f := e.Fresh
		w.Fresh = &f
	}
	w.Delayed = e.Fresh.Kind == series.Delayed
	return join(w, e.Extra, e.nulls)
}

// Delayed is whether the fill was on delayed data.
func (e Execution) Delayed() bool { return e.Fresh.Kind == series.Delayed }

type accountJSON Account

// accountWire is an account as it is read: one written before the balance has its cash instead.
type accountWire struct {
	*accountJSON
	Cash *float64 `json:"cash,omitempty"`
}

var accountKeys = []string{"initial", "currency", "balance", "cash", "feePct", "commission", "positions", "orders", "history", "cids", "rates", "unconverted", "activity"}

func (a *Account) UnmarshalJSON(raw []byte) error {
	*a = Account{}
	w := accountWire{accountJSON: (*accountJSON)(a)}
	extra, nulls, err := split(raw, &w, accountKeys...)
	if err != nil {
		return fmt.Errorf("the paper account: %w", err)
	}
	a.Extra, a.nulls = extra, slices.DeleteFunc(nulls, func(k string) bool { return k == "cash" })
	if a.Positions == nil {
		a.Positions = map[string]Position{}
	}
	if w.Cash != nil && !hasKey(raw, "balance") {
		// An account from before the balance: its cash was the balance less what each position cost at
		// 1:1, whatever its symbol's currency, so the balance is that cash with the costs given back.
		a.Balance = *w.Cash
		for _, p := range a.Positions {
			a.Balance += p.Qty * p.Avg
		}
	}
	return nil
}

// hasKey is whether raw, an object, has the member key.
func hasKey(raw []byte, key string) bool {
	var all map[string]json.RawMessage
	if json.Unmarshal(raw, &all) != nil {
		return false
	}
	_, ok := all[key]
	return ok
}

func (a Account) MarshalJSON() ([]byte, error) {
	if a.Positions == nil {
		a.Positions = map[string]Position{}
	}
	if a.Orders == nil {
		a.Orders = []Order{}
	}
	if a.History == nil {
		a.History = []Execution{}
	}
	return join((*accountJSON)(&a), a.Extra, a.nulls)
}
