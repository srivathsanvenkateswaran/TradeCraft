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
	// CID is the client's id for this order: a second Place with the same CID is the first order.
	CID string `json:"cid,omitempty"`
	// Extra is the fields that this model doesn't know, written back as they were.
	Extra map[string]json.RawMessage `json:"-"`

	nulls []string        // known fields that were null when read, and are written back so
	odd   json.RawMessage // an entry that isn't an object, kept as it was
}

// Position is what is held of a symbol: a negative Qty is short.
type Position struct {
	Qty   float64                    `json:"qty"`
	Avg   float64                    `json:"avg"`
	Extra map[string]json.RawMessage `json:"-"`
	nulls []string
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
	CID      string  `json:"cid,omitempty"`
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
	Cash    float64 `json:"cash"`
	FeePct  float64 `json:"feePct"`
	// Commission, when set, takes the place of FeePct; nil keeps FeePct, as today's browser does.
	Commission *Commission         `json:"commission,omitempty"`
	Positions  map[string]Position `json:"positions"`
	Orders     []Order             `json:"orders"`
	History    []Execution         `json:"history"`
	// CIDs are the client ids of the last orders placed, newest last, so that a retry is known after its
	// order was filled, cancelled or reset away and the history no longer has it.
	CIDs  []string                   `json:"cids,omitempty"`
	Extra map[string]json.RawMessage `json:"-"`
	nulls []string
}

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
	return &Account{Initial: initial, Cash: initial, Positions: map[string]Position{}, Orders: []Order{}, History: []Execution{}}
}

// Reset empties the account with initial in cash, and keeps its fee and commission: an account that
// today's browser made keeps its feePct.
func (a *Account) Reset(initial float64) {
	f := Fresh(initial)
	f.FeePct, f.Commission, f.Extra, f.CIDs = a.FeePct, a.Commission, a.Extra, a.CIDs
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
		e.Extra, e.nulls = cloneExtra(e.Extra), slices.Clone(e.nulls)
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

// Equity is the cash and what the positions are worth at price, or at their average price for a symbol
// that price has none of.
func (a *Account) Equity(price func(symbol string) (float64, bool)) float64 {
	eq := a.Cash
	for s, p := range a.Positions {
		px, ok := price(s)
		if !ok {
			px = p.Avg
		}
		eq += p.Qty * px
	}
	return eq
}

// fee is the commission of a fill.
func (a *Account) fee(qty, px float64) float64 {
	if c := a.Commission; c != nil {
		switch c.Kind {
		case "percent":
			return math.Abs(qty*px) * c.Value / 100
		case "fixed":
			return c.Value
		case "perContract":
			return math.Abs(qty) * c.Value
		}
		return 0
	}
	return math.Abs(qty*px) * (a.FeePct / 100)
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

// fill is panels.js' fill: the position, the cash and the history entry, then the brackets kept to the
// position's size.
func (a *Account) fill(sym string, side Side, qty, px float64, note, cid string, at int64, f series.Freshness, afterGap bool) Execution {
	signed := qty
	if side == Sell {
		signed = -qty
	}
	if a.Positions == nil {
		a.Positions = map[string]Position{}
	}
	pos := a.Positions[sym]
	fee := a.fee(qty, px)
	realized := 0.0
	if pos.Qty != 0 && sign(pos.Qty) != sign(signed) {
		closing := sign(signed) * math.Min(math.Abs(signed), math.Abs(pos.Qty))
		realized = -closing * (px - pos.Avg)
	}
	nq := pos.Qty + signed
	if math.Abs(nq) <= 1e-12*math.Max(math.Abs(pos.Qty), math.Abs(signed)) {
		nq = 0 // what float arithmetic leaves of a position that was closed by scaled brackets
	}
	switch {
	case nq == 0:
		delete(a.Positions, sym)
	case pos.Qty == 0 || sign(nq) != sign(pos.Qty):
		a.Positions[sym] = Position{Qty: nq, Avg: px, Extra: pos.Extra}
	case sign(signed) == sign(pos.Qty):
		a.Positions[sym] = Position{Qty: nq, Avg: (pos.Qty*pos.Avg + signed*px) / nq, Extra: pos.Extra}
	default:
		a.Positions[sym] = Position{Qty: nq, Avg: pos.Avg, Extra: pos.Extra}
	}
	a.Cash -= signed*px + fee
	e := Execution{Time: at, Symbol: sym, Side: side, Qty: qty, Price: px, Fee: fee, Realized: realized - fee, Note: note, CID: cid, Fresh: f, AfterGap: afterGap}
	a.History = append([]Execution{e}, a.History...)
	if len(a.History) > maxHistory {
		a.History = a.History[:maxHistory]
	}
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

var orderKeys = []string{"id", "symbol", "side", "type", "price", "stopPrice", "qty", "bracket", "parent", "oco", "note", "placed", "cid", "takeProfit", "stopLoss"}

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
	extra, nulls, err := split(raw, (*positionJSON)(p), "qty", "avg")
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

var executionKeys = []string{"time", "symbol", "side", "qty", "price", "fee", "realized", "note", "cid", "afterGap", "fresh", "delayed"}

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

func (a *Account) UnmarshalJSON(raw []byte) error {
	*a = Account{}
	extra, nulls, err := split(raw, (*accountJSON)(a), "initial", "cash", "feePct", "commission", "positions", "orders", "history", "cids")
	if err != nil {
		return fmt.Errorf("the paper account: %w", err)
	}
	a.Extra, a.nulls = extra, nulls
	if a.Positions == nil {
		a.Positions = map[string]Position{}
	}
	return nil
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
