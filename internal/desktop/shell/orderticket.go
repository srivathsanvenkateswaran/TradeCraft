package shell

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/paper"
	"tradecraft/internal/sessions"
)

// The order ticket: a panel at the chart's right (measurements 37, decision 3), which gives it the room. It
// is the shell's own and for a symbol: it stays when the chart it was opened from changes symbol. One
// opened for a chart that replays is the replay account's and goes with that chart (replaytrading.go).
//
// Its look is TradingView's paper ticket (measurements 50.3): 316 wide with 282 of content; the symbol; Sell
// and Buy as one block with the bid, the ask and the spread between them; the tabs Market, Limit and Stop;
// the price with how far it is from the ask or the bid in ticks; the units with the margin they take; a
// slider over the available funds; the grey box with the trade value and the available margin; the exits
// with their switches and tick distances; the time in force; and the button in the side's colour, two lines
// high. What TradingView has and this doesn't: the symbol's logo, the layout and ⋯ buttons, the DOM, the ⇄
// that turns a field into ticks, and "+ Add level". Every figure of money in it is the engine's
// (paper.Account.CostOf, QtyFor).
//
// The ticket never fills anything: its button is one Place. Opened on a working order it is that order's
// form, with Confirm and Discard in the button's place, and Confirm is one Modify; trexits.go has the forms,
// the order's and a position's (measurements 51). Each new order gets a client id once; a Place that times out is sent again with the same id, so
// the engine makes one order of it, and the button is off until the answer.

// The ticket's lengths in dp (measurements 50.3; the heights of its rows are ours).
const (
	ticketWidth unit.Dp = 316
	ticketGap   unit.Dp = 4  // the page colour between the chart and the ticket, as between every two regions
	ticketPad   unit.Dp = 17 // the content is 282 wide
	ticketHead  unit.Dp = 48
	ticketSide  unit.Dp = 52
	ticketRow   unit.Dp = 12 // between two rows
	tkButtonH   unit.Dp = 56 // the button: 282 × 56
	tkFoot      unit.Dp = 16 // under the button
	tkLabelGap  unit.Dp = 4  // between a field's name and the field
	tkSwitchW   unit.Dp = 50 // an exit's switch and the room after it
	tkBoxPad    unit.Dp = 12
)

// The exits' first distances from the entry in ticks, as TradingView's (measurements 50.3).
const (
	tkTakeProfitTicks = 75
	tkStopLossTicks   = 25
)

// The units a bracket is entered in, as the ticket's select lists them.
const (
	unitPrice = iota
	unitTicks
	unitMoney
	unitPercent
)

var bracketUnits = []string{"Price", "Ticks", "Money", "%"}

// ticketTypes is the ticket's tabs, in order. TradingView's paper account has no Stop Limit tab; a stop
// limit order that the account holds still opens in the ticket, under Stop, with both of its prices.
var ticketTypes = []paper.OrderType{paper.Market, paper.Limit, paper.Stop}

// tkForces is the ticket's times in force. Week is TradingView's for a new limit or stop order.
var tkForces = []string{"Day", "Week", "Month", "Good till cancelled"}

const (
	tkForceDay = iota
	tkForceWeek
	tkForceMonth
	tkForceGTC
)

// tkExpiry is when an order for symbol placed at now with the time in force stops waiting; the zero time is
// never. Day is until the regular session that is open, or the next one, closes, where the exchange's
// hours are known (crypto's day ends at midnight UTC); for an exchange without hours, or past its tables,
// it is 24 hours. Week is seven days and Month the same day of the next month.
func tkExpiry(symbol string, force int, now time.Time) time.Time {
	switch force {
	case tkForceDay:
		ex := sessions.For(symbol)
		for at := now; at.Before(now.Add(10 * 24 * time.Hour)); at = at.Add(6 * time.Hour) {
			if d, ok := ex.DayAt(at); ok && d.Known && d.Close.After(now) {
				return d.Close
			}
		}
		return now.Add(24 * time.Hour)
	case tkForceWeek:
		return now.AddDate(0, 0, 7)
	case tkForceMonth:
		return now.AddDate(0, 1, 0)
	}
	return time.Time{}
}

// ticketTimeout is how long a Place or a Modify may take before the ticket sends it again, and ticketTries
// how often it is sent at most.
var ticketTimeout = 10 * time.Second

const ticketTries = 3

// The ticket's names. Those of the fields and the button are TradingView's.
const (
	ticketClose    = "Close order ticket"
	modifyLabel    = "Modify order"
	replayName     = "Replay Trading"
	labelPrice     = "Price"
	labelLimit     = "Limit price" // a stop limit's two
	labelStop      = "Stop price"
	labelQty       = "Units"
	labelTP        = "Take profit"
	labelSL        = "Stop loss"
	labelValue     = "Order value" // the replay account's
	pmLabelTrade   = "Trade value" // TradingView's, with the leverage: "Trade value (2x)"
	pmLabelFunds   = "Available margin"
	labelFee       = "Commission"
	tkLabelExits   = "Exits"
	tkLabelForce   = "Time in force"
	tkLabelRisk    = "Risk/Reward"
	tkLabelStart   = "Start creating order"
	tkLabelNoQuote = "last" // between Sell and Buy where no source quotes a bid and an ask
	// tkRateWaiting is the rate's line before the symbol's currency has a rate to the account's: orders
	// that open a position wait for it (README, Paper trading).
	tkRateWaiting = "waiting for it"
)

// orderTicket is what a shell keeps of its ticket.
type orderTicket struct {
	open   bool
	symbol string
	side   paper.Side
	modify string // the working order the ticket changes, "" for a new one
	was    paper.Order
	replay bool   // the replay account's
	slotID uint64 // the chart a replay ticket was opened for
	// stopLimit is a ticket on a stop limit order, which has no tab of its own: it shows under Stop.
	stopLimit bool

	tabs             tkTabs
	qty, price, stop kit.TextField
	tpOn, slOn       kit.Switch
	tp, sl           kit.TextField
	unit, force      kit.Select
	unitWas          int // the exits' unit as of the last frame: a change converts the exits from it
	slider           kit.Slider
	body             kit.ScrollArea
	bodyH            int // the fields' height as drawn last, in px
	sellBtn, buyBtn  kit.Area
	submit           kit.Area
	trConfirm        kit.Area // an order's form's Confirm and Discard (trexits.go)
	trDiscard        kit.Area
	closeBtn         kit.Button

	cid     string // the client id of the order being entered, made at its first send
	cidOf   string // the order the client id was made for, as JSON: a changed order gets another id
	seq     uint64 // counts the ticket's openings: an answer for an earlier one leaves this one alone
	sending bool
	// placed is an order that went through with nothing changed in the ticket since: the button is grey,
	// reads "Start creating order" and sends nothing until a field changes or it is pressed.
	placed  bool
	refused string
	rect    image.Rectangle // where the ticket was drawn last, in px of the window; empty while closed
}

func init() {
	onSlotDialogsClose(func(s *Shell, sl *slot) {
		if !s.hasTrading() {
			return
		}
		// A replay ticket is its chart's.
		if tk := &s.tradingOf().ticket; tk.open && tk.replay && tk.slotID == sl.id {
			s.closeTicket()
		}
	})
}

// init sets the ticket's widgets up, once.
func (tk *orderTicket) init() {
	if tk.tabs.Labels != nil {
		return
	}
	for _, t := range ticketTypes {
		tk.tabs.Labels = append(tk.tabs.Labels, orderTypeName(t))
	}
	for _, f := range []*kit.TextField{&tk.qty, &tk.price, &tk.stop, &tk.tp, &tk.sl} {
		f.Numeric = true
	}
	tk.tpOn, tk.slOn = kit.Switch{Label: labelTP}, kit.Switch{Label: labelSL}
	tk.unit = kit.Select{Options: slices.Clone(bracketUnits), Kind: kit.Plain, Size: kit.Compact, Tip: kit.Tip{Name: "Exits in"}}
	tk.force = kit.Select{Kind: kit.Plain, Size: kit.Compact, Value: tkForceWeek}
	tk.force.Options = tkForces
	tk.slider.Label = "Share of the available funds"
	tk.closeBtn = kit.Button{Kind: kit.Ghost, Icon: icons.Close, Tip: kit.Tip{Name: ticketClose}}
}

// orderType is the type of the tab that shows; a ticket on a stop limit order is that, under Stop.
func (tk *orderTicket) orderType() paper.OrderType {
	t := ticketTypes[min(max(tk.tabs.Selected, 0), len(ticketTypes)-1)]
	if t == paper.Stop && tk.stopLimit {
		return paper.StopLimit
	}
	return t
}

func (tk *orderTicket) setType(t paper.OrderType) {
	tk.stopLimit = t == paper.StopLimit
	if tk.stopLimit {
		t = paper.Stop
	}
	for i, x := range ticketTypes {
		if x == t {
			tk.tabs.Selected = i
		}
	}
}

// touched is a change in the ticket: what it says of the last order goes.
func (tk *orderTicket) touched() { tk.placed, tk.refused = false, "" }

// replaySlot is the chart a new ticket or a direct entry for symbol trades the replay account on. The
// chart the action came from (the one the shell works on) decides when it shows the symbol: itself when it
// replays, and nil, the live account, when it doesn't. Otherwise it is any chart that replays the symbol.
func (s *Shell) replaySlot(symbol string) *slot {
	if !s.rp.has {
		return nil
	}
	if sl := s.slot; sl != nil && s.hasSlot(sl) && sl.shown.Symbol == symbol {
		if s.replaying(sl) {
			return sl
		}
		return nil
	}
	for _, sl := range s.slots {
		if s.replaying(sl) && sl.shown.Symbol == symbol {
			return sl
		}
	}
	return nil
}

// ticketLast is the last price the ticket's symbol trades at: the replay's for a replay ticket.
func (s *Shell) ticketLast() (float64, bool) {
	tk := &s.tradingOf().ticket
	if tk.replay {
		return s.replayPrice(tk.symbol)
	}
	return s.tradingPrice(tk.symbol)
}

// pmTicketQuote is the ticket's symbol's price: its last, with the bid and ask where a source quotes them (a
// replay ticket has none).
func (s *Shell) pmTicketQuote() (paper.Price, bool) {
	tk := &s.tradingOf().ticket
	if tk.replay {
		last, ok := s.replayPrice(tk.symbol)
		return paper.Price{Last: last}, ok
	}
	return s.pmQuote(tk.symbol)
}

// pmTicketSidePrice is the price a market order on side fills at in the ticket: the ask for a buy and the bid
// for a sell where there is a quote, else the last price; and its name ("ask", "bid" or "last").
func (s *Shell) pmTicketSidePrice(side paper.Side) (float64, string, bool) {
	px, ok := s.pmTicketQuote()
	if !ok {
		return 0, "", false
	}
	v, kind := px.For(side)
	return v, kind, v > 0
}

// openTicket opens the ticket for symbol on side with the type's tab, at price for a type that has one
// (0 is the price the side trades at). modify is the id of the working order it changes, "" for a new order.
func (s *Shell) openTicket(symbol string, side paper.Side, typ paper.OrderType, price float64, modify string) {
	if !s.hasTrading() || symbol == "" {
		return
	}
	tk := &s.tradingOf().ticket
	tk.init()
	s.tradingOf().tr.pos.on, s.tradingOf().tr.snap = false, trSnap{} // a ticket that is opened is no form's
	tk.open, tk.symbol, tk.side, tk.modify, tk.was = true, symbol, side, modify, paper.Order{}
	tk.cid, tk.cidOf, tk.sending, tk.refused, tk.placed = "", "", false, "", false
	tk.seq++
	tk.replay, tk.slotID = false, 0
	if sl := s.replaySlot(symbol); sl != nil {
		tk.replay, tk.slotID = true, sl.id
	}
	tk.setType(typ)
	if !(price > 0) {
		// TradingView's: the ask for a buy and the bid for a sell, where a quote is at hand; else the last.
		if px, _, ok := s.pmTicketSidePrice(side); ok {
			price = px
		} else {
			price, _ = s.ticketLast()
		}
	}
	text := ""
	if price > 0 {
		text = s.priceText(symbol, price)
	}
	tk.price.SetText(text)
	tk.stop.SetText(text)
	if strings.TrimSpace(tk.qty.Text()) == "" {
		tk.qty.SetText("1")
	}
	tk.tpOn.On, tk.slOn.On = false, false
	tk.force.Value = tkForceWeek
	tk.body.ScrollTo(0)
	tk.tp.SetText("")
	tk.sl.SetText("")
	s.cfg.Wake()
}

// openTicketOn opens the ticket on a working order, to change it: an order of the replay account, or of the
// live one. The account is the order's, whichever chart is active: the Trading panel's orders are live, the
// Replay Trading tab's the replay's, and an order line's those of the account its chart shows.
func (s *Shell) openTicketOn(o paper.Order, replay bool) {
	price := 0.0
	if o.Price != nil {
		price = *o.Price
	}
	// What the ticket was goes back when the order's form is done with (trexits.go).
	snap := s.trSnapshot()
	s.openTicket(o.Symbol, o.Side, o.Type, price, o.ID)
	tk := &s.tradingOf().ticket
	if !tk.open {
		return
	}
	s.tradingOf().tr.snap = snap
	tk.replay, tk.slotID = false, 0
	if replay {
		// The chart the action came from when it replays the symbol, else the one that feeds its price.
		sl := s.slot
		if sl == nil || !s.hasSlot(sl) || sl.shown.Symbol != o.Symbol || !s.replaying(sl) {
			sl = s.replayFeeder(o.Symbol)
		}
		if sl == nil {
			s.closeTicket() // no chart replays the symbol: the order can't be changed now
			return
		}
		tk.replay, tk.slotID = true, sl.id
	}
	tk.was = o
	tk.qty.SetText(qtyText(o.Qty))
	if o.StopPrice != nil {
		tk.stop.SetText(s.priceText(o.Symbol, *o.StopPrice))
	}
}

// openTicketWith opens the ticket for a limit order with a take profit and a stop loss as prices: a Long
// or Short position tool's levels.
func (s *Shell) openTicketWith(symbol string, side paper.Side, entry, target, stop float64) {
	s.openTicket(symbol, side, paper.Limit, entry, "")
	tk := &s.tradingOf().ticket
	if !tk.open {
		return
	}
	tk.unit.Value = unitPrice
	tk.tpOn.On, tk.slOn.On = true, true
	tk.tp.SetText(s.priceText(symbol, target))
	tk.sl.SetText(s.priceText(symbol, stop))
}

// closeTicket closes the ticket and gives the chart its room back.
func (s *Shell) closeTicket() {
	tk := &s.tradingOf().ticket
	tk.open, tk.sending, tk.rect = false, false, image.Rectangle{}
	s.tradingOf().tr.pos.on, s.tradingOf().tr.snap = false, trSnap{}
	s.cfg.Wake()
}

// toggleTicket is ⇧T: the ticket for the active chart's symbol, or closed.
func (s *Shell) toggleTicket() {
	if tk := &s.tradingOf().ticket; tk.open {
		s.closeTicket()
		return
	}
	s.openTicket(s.cur().shown.Symbol, paper.Buy, paper.Market, 0, "")
}

// bracketPrice is the price of a take profit or a stop loss that was entered as value in unit, for an
// order on side at entry: a price as it is, ticks of tick, money over perPoint (what a move of 1 in the
// price is worth for the whole order: its qty times the symbol's point value, so that 100 USD on one ES
// contract is 2 points), or percent of the entry, each on the side of the entry that gains (a take profit)
// or loses (a stop loss).
func bracketPrice(entry float64, side paper.Side, takeProfit bool, value float64, unit int, tick, perPoint float64) float64 {
	dir := 1.0
	if (side == paper.Sell) == takeProfit {
		dir = -1
	}
	var p float64
	switch unit {
	case unitTicks:
		p = entry + dir*value*tick
	case unitMoney:
		if !(perPoint > 0) {
			return math.NaN()
		}
		p = entry + dir*value/perPoint
	case unitPercent:
		p = entry * (1 + dir*value/100)
	default:
		return value
	}
	if tick > 0 {
		return onTick(p, tick) // a price the chart has
	}
	return math.Round(p*1e10) / 1e10
}

// tkPriceOf is the price in a price field of the ticket at the symbol's nearest tick, as TradingView prices
// the order while the field still holds more digits (45800.129 is 45800.13), and whether there is one.
func (s *Shell) tkPriceOf(f *kit.TextField) (float64, bool) {
	p, ok := ticketNumber(f)
	if !ok {
		return 0, false
	}
	return onTick(p, s.symbolTick(s.tradingOf().ticket.symbol, p)), true
}

// tkRoundField writes a price field's text at the symbol's tick, as TradingView does when the field is left
// or Enter is pressed in it. A text that is no price, or is one at the tick, stays as it was typed.
func (s *Shell) tkRoundField(f *kit.TextField) {
	p, ok := s.tkPriceOf(f)
	if !ok || !(p > 0) {
		return
	}
	if v, _ := ticketNumber(f); v != p {
		f.SetText(s.priceText(s.tradingOf().ticket.symbol, p))
	}
}

// ticketNumber is the number in f, and whether it is one.
func ticketNumber(f *kit.TextField) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(f.Text()), 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

// ticketEntry is the price the ticket's order would fill at, for its brackets and its value: a limit's or
// a stop's own, a stop limit's limit, the last price for a market order.
func (s *Shell) ticketEntry() (float64, bool) {
	tk := &s.tradingOf().ticket
	if tk.orderType() == paper.Market {
		px, _, ok := s.pmTicketSidePrice(tk.side)
		return px, ok
	}
	return s.tkPriceOf(&tk.price)
}

// ticketOrder is the order as the ticket has it, or what is missing in the ticket's words.
func (s *Shell) ticketOrder() (paper.Order, error) {
	tk := &s.tradingOf().ticket
	o := paper.Order{Symbol: tk.symbol, Side: tk.side, Type: tk.orderType()}
	qty, ok := ticketNumber(&tk.qty)
	if !ok || !(qty > 0) {
		return o, errors.New("Enter a quantity above 0")
	}
	o.Qty = qty
	if o.Type != paper.Market {
		p, ok := s.tkPriceOf(&tk.price)
		if !ok || !(p > 0) {
			return o, errors.New("Enter a price above 0")
		}
		o.Price = &p
	}
	if o.Type == paper.StopLimit {
		p, ok := s.tkPriceOf(&tk.stop)
		if !ok || !(p > 0) {
			return o, errors.New("Enter a stop price above 0")
		}
		o.StopPrice = &p
	}
	if tk.modify != "" {
		return o, nil
	}
	// The time in force: only an order that waits has one, and the replay's clock isn't the wall's.
	if o.Type != paper.Market && !tk.replay {
		if at := tkExpiry(tk.symbol, tk.force.Value, s.cfg.Now()); !at.IsZero() {
			o.Expiry = at.UnixMilli()
		}
	}
	entry, hasEntry := s.ticketEntry()
	tick := s.tkTick(entry)
	bracket := func(on *kit.Switch, f *kit.TextField, takeProfit bool, name string) (*float64, error) {
		if !on.On {
			return nil, nil
		}
		v, ok := ticketNumber(f)
		if !ok || !(v > 0) {
			return nil, errors.New("Enter the " + name + ", or switch it off")
		}
		if tk.unit.Value != unitPrice && !hasEntry {
			return nil, errors.New("There is no price for " + ticker(tk.symbol) + " to count the " + name + " from")
		}
		perPoint := 0.0
		if tk.unit.Value == unitMoney {
			pp, err := s.tkPerPoint()
			if err != nil {
				return nil, err
			}
			perPoint = qty * pp
		}
		p := bracketPrice(entry, tk.side, takeProfit, v, tk.unit.Value, tick, perPoint)
		// An amount under half a tick rounds to the entry, which no exit can be at: said here, with what a
		// tick is worth in money, rather than refused by the engine for being on the wrong side.
		if tk.unit.Value != unitPrice && p == entry && tick > 0 {
			worth := ""
			if tk.unit.Value == unitMoney {
				worth = " (" + strconv.FormatFloat(math.Round(tick*perPoint*100)/100, 'f', 2, 64) + s.tkMoneyCode() + ")"
			}
			return nil, errors.New("The " + name + " is less than one tick" + worth + " from the entry")
		}
		return &p, nil
	}
	var err error
	if o.Bracket.TakeProfit, err = bracket(&tk.tpOn, &tk.tp, true, "take profit"); err != nil {
		return o, err
	}
	if o.Bracket.StopLoss, err = bracket(&tk.slOn, &tk.sl, false, "stop loss"); err != nil {
		return o, err
	}
	return o, nil
}

// tkAccount is the account the ticket trades and what it values its positions at: the replay's at the
// replayed prices for a replay ticket.
func (s *Shell) tkAccount() (paper.Account, pmMarkFunc) {
	if s.tradingOf().ticket.replay {
		return *s.replayAccount(), pmLastMark(s.replayPrice)
	}
	return s.account(), s.pmMark
}

// tkCost is what the ticket's order would take as the engine counts it (paper.Account.CostOf): its trade
// value, its margin, its commission, the account's available funds and the order's share of them. Without a
// quantity or a price the order's own figures are 0.
func (s *Shell) tkCost() paper.Cost {
	tk := &s.tradingOf().ticket
	a, mark := s.tkAccount()
	qty, ok := ticketNumber(&tk.qty)
	entry, has := s.ticketEntry()
	if !ok || !has {
		qty, entry = 0, 0
	}
	c := a.CostOf(tk.symbol, qty, entry, mark)
	c.Value, c.Margin, c.Fee, c.Available = round8(c.Value), round8(c.Margin), round8(c.Fee), round8(c.Available)
	return c
}

// ticketInfo is what the ticket's order is worth and what it costs in commission, at the price it would
// fill at, in the account's currency (the symbol's where there is no rate); both 0 while the ticket has no
// quantity or no price.
func (s *Shell) ticketInfo() (value, commission float64) {
	c := s.tkCost()
	return c.Value, c.Fee
}

// tkQty is a quantity that the slider gave, cut to what a hand would enter: whole units of thousands,
// hundredths from ten up, else four decimals. It is cut down, never up, so that it stays within the funds.
func tkQty(q float64) float64 {
	step := 1e-4
	switch {
	case q >= 1000:
		step = 1
	case q >= 10:
		step = 0.01
	}
	return math.Round(math.Floor(q/step+1e-9)*step*1e8) / 1e8
}

// tkSlide sets the ticket's quantity to the share of the available funds that the slider is at.
func (s *Shell) tkSlide() {
	tk := &s.tradingOf().ticket
	entry, ok := s.ticketEntry()
	if !ok {
		return
	}
	a, mark := s.tkAccount()
	if q := tkQty(a.QtyFor(tk.symbol, entry, float64(tk.slider.Value), mark)); q > 0 {
		tk.qty.SetText(qtyText(q))
	}
}

// tkPerPoint is what a move of 1 in the ticket's symbol's price is worth for one unit, in the money the
// ticket's Money unit is in: the live account's dollars, at the symbol's point value (a futures contract's
// multiplier, which its P&L is counted at) and the rate of its currency, or the replay account's own money
// at the point value (paper.Account.MoneyPerPoint). Without a rate, or a currency, there is none, and why.
func (s *Shell) tkPerPoint() (float64, error) {
	tk := &s.tradingOf().ticket
	a, _ := s.tkAccount()
	if v, ok := a.MoneyPerPoint(tk.symbol); ok {
		return v, nil
	}
	if cur := a.MarketTerms(tk.symbol).Currency; cur != "" && cur != paper.Unknown {
		return 0, errors.New("Waiting for the " + cur + " rate to count the exits in " + pmCurrencyOf(&a))
	}
	return 0, errors.New("The currency of " + ticker(tk.symbol) + "'s prices isn't known: enter the exits as a price, in ticks or in percent")
}

// tkPerPointOr0 is tkPerPoint, 0 where there is none: a money exit is then no price.
func (s *Shell) tkPerPointOr0() float64 {
	v, _ := s.tkPerPoint()
	return v
}

// tkMoneyCode is the code after an amount of the ticket's Money unit: " USD" for the live account, none for
// the replay's, which counts each symbol in its own money.
func (s *Shell) tkMoneyCode() string {
	if s.tradingOf().ticket.replay {
		return ""
	}
	a := s.account()
	return " " + pmCurrencyOf(&a)
}

// tkMoneyUnit is the Money unit's name in the ticket's select: the live account's currency, "USD", as
// TradingView names it; "Money" for the replay account, whose money is each symbol's own.
func (s *Shell) tkMoneyUnit() string {
	if c := strings.TrimSpace(s.tkMoneyCode()); c != "" {
		return c
	}
	return bracketUnits[unitMoney]
}

// tkTick is the least step of the ticket's symbol's prices (symbolTick).
func (s *Shell) tkTick(entry float64) float64 {
	return s.symbolTick(s.tradingOf().ticket.symbol, entry)
}

// tkExitDefault fills in an exit that was just switched on and has no value: TradingView's 75 ticks from
// the entry for a take profit and 25 for a stop loss, in the unit the exits are entered in.
func (s *Shell) tkExitDefault(takeProfit bool) {
	tk := &s.tradingOf().ticket
	f, ticks := &tk.sl, float64(tkStopLossTicks)
	if takeProfit {
		f, ticks = &tk.tp, tkTakeProfitTicks
	}
	entry, ok := s.ticketEntry()
	if strings.TrimSpace(f.Text()) != "" || !ok || !(entry > 0) {
		return
	}
	f.SetText(s.tkExitText(entry, takeProfit, bracketPrice(entry, tk.side, takeProfit, ticks, unitTicks, s.tkTick(entry), 0), tk.unit.Value))
}

// tkExitText is the text of an exit at price, for an order from entry, in unit: the price itself, or how far
// it is from the entry on the exit's side in ticks, in money for the ticket's quantity (tkPerPoint; "" while
// it can't be counted), or in percent. A distance of 0 reads 0, not -0.
func (s *Shell) tkExitText(entry float64, takeProfit bool, price float64, unit int) string {
	tk := &s.tradingOf().ticket
	tick := s.tkTick(entry)
	qty, _ := ticketNumber(&tk.qty)
	d := price - entry
	if (tk.side == paper.Sell) == takeProfit {
		d = -d
	}
	switch unit {
	case unitTicks:
		return qtyText(math.Round(d/tick) + 0)
	case unitMoney:
		pp, err := s.tkPerPoint()
		if err != nil {
			return ""
		}
		return strconv.FormatFloat(math.Round(d*qty*pp*100)/100+0, 'f', 2, 64)
	case unitPercent:
		return strconv.FormatFloat(math.Round(d/entry*100*1e4)/1e4, 'f', -1, 64)
	}
	return s.priceText(tk.symbol, price)
}

// tkConvertExits writes the exits that were entered in unit from in the ticket's unit now, as TradingView
// shows the same take profit and stop loss when the unit is changed. An exit that can't be priced, as one
// in ticks without an entry, stays as it is.
func (s *Shell) tkConvertExits(from int) {
	tk := &s.tradingOf().ticket
	entry, ok := s.ticketEntry()
	if !ok || !(entry > 0) || from == tk.unit.Value {
		return
	}
	qty, _ := ticketNumber(&tk.qty)
	for _, e := range []struct {
		f          *kit.TextField
		takeProfit bool
	}{{&tk.tp, true}, {&tk.sl, false}} {
		v, ok := ticketNumber(e.f)
		if !ok || !(v > 0) {
			continue
		}
		p := bracketPrice(entry, tk.side, e.takeProfit, v, from, s.tkTick(entry), qty*s.tkPerPointOr0())
		if math.IsNaN(p) || !(p > 0) {
			continue
		}
		e.f.SetText(s.tkExitText(entry, e.takeProfit, p, tk.unit.Value))
	}
}

// tkExit is the price of the ticket's take profit or stop loss as it is entered, and whether there is one.
func (s *Shell) tkExit(takeProfit bool) (float64, bool) {
	tk := &s.tradingOf().ticket
	on, f := &tk.slOn, &tk.sl
	if takeProfit {
		on, f = &tk.tpOn, &tk.tp
	}
	v, ok := ticketNumber(f)
	entry, has := s.ticketEntry()
	if !on.On || !ok || !(v > 0) || !has {
		return 0, false
	}
	qty, _ := ticketNumber(&tk.qty)
	p := bracketPrice(entry, tk.side, takeProfit, v, tk.unit.Value, s.tkTick(entry), qty*s.tkPerPointOr0())
	return p, !math.IsNaN(p) && p > 0
}

// tkOffset is how far a limit's or a stop's price is from the price its side trades at, in ticks, as
// TradingView writes it beside the field: "Ask", "Ask − 1153", "Bid + 1"; "Last" where no source quotes.
func (s *Shell) tkOffset(f *kit.TextField) string {
	tk := &s.tradingOf().ticket
	p, ok := s.tkPriceOf(f)
	ref, kind, has := s.pmTicketSidePrice(tk.side)
	if !ok || !has || kind == "" {
		return ""
	}
	name := strings.ToUpper(kind[:1]) + kind[1:]
	n := int(math.Round((p - ref) / s.tkTick(ref)))
	switch {
	case n > 0:
		return name + " + " + strconv.Itoa(n)
	case n < 0:
		return name + " − " + strconv.Itoa(-n)
	}
	return name
}

// tkStopReached is a new stop order whose stop the price is at or past already, a sell stop at or above the
// bid or a buy stop at or under the ask: TradingView greys the button for it.
func (s *Shell) tkStopReached() bool {
	tk := &s.tradingOf().ticket
	typ := tk.orderType()
	if tk.modify != "" || (typ != paper.Stop && typ != paper.StopLimit) {
		return false
	}
	f := &tk.price
	if typ == paper.StopLimit {
		f = &tk.stop
	}
	p, ok := ticketNumber(f)
	ref, _, has := s.pmTicketSidePrice(tk.side)
	if !ok || !has {
		return false
	}
	if tk.side == paper.Sell {
		return p >= ref
	}
	return p <= ref
}

// ticketWaits is what the live ticket says while its US stock's market is closed: its order doesn't fill now
// but waits for the next session, as on TradingView's paper account. "" for any other.
func (s *Shell) ticketWaits() string {
	tk := &s.tradingOf().ticket
	if tk.replay {
		return ""
	}
	if s.marketShut(tk.symbol) {
		if tk.orderType() == paper.Market {
			return ticketWaitsMarket
		}
		return ticketWaitsOrder
	}
	if tk.orderType() != paper.Market {
		return ""
	}
	// Outside the regular session, or at its open before its first bar, a market order fills at the session's
	// trade, and waits for one while there is none yet (engine.priceOf). Only a quote that answered says so,
	// and only Nasdaq's says what the engine finds: another source's trade may not be one Nasdaq has.
	q, quoted := s.tickQuote(tk.symbol)
	switch {
	case !quoted:
	case s.extSession(tk.symbol):
		if !(q.ext > 0) {
			return ticketWaitsTrade
		}
		if !q.nasdaq() {
			return ticketMayWait
		}
	case s.beforeFirstBar(tk.symbol):
		if !(q.session == "pre" && q.ext > 0) && !(q.session == "" && q.reg > 0) {
			return ticketWaitsTrade
		}
		if !q.nasdaq() {
			return ticketMayWait
		}
	}
	return ""
}

// The ticket's words while the order can't fill now: the market is closed, or its session has no trade yet.
const (
	ticketWaitsMarket = "The market is closed: the order waits and fills at the next session's first price"
	ticketWaitsOrder  = "The market is closed: the order works from the session's first bar after it"
	ticketWaitsTrade  = "The session has no trade yet: the order waits and fills at its first price"
	ticketMayWait     = "The quote isn't Nasdaq's: the order may wait for the session's first trade"
)

// fuTicketNonTradable is whether the live ticket can't place an order: its symbol isn't one the paper account
// trades (paper.Tradable) and nothing is held to close on its side. TradingView says so on the ticket and
// disables the button; the replay account trades any symbol.
func (s *Shell) fuTicketNonTradable() bool {
	tk := &s.tradingOf().ticket
	if tk.replay || paper.Tradable(tk.symbol) {
		return false
	}
	pos := s.account().Positions[tk.symbol].Qty
	return pos == 0 || (pos > 0) == (tk.side == paper.Buy)
}

// newCID is a client id for an order.
func newCID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "tc-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return "tc-" + hex.EncodeToString(b[:])
}

// placeOrder is one order: Place with a client id, sent again with the same id when it timed out, so that
// a request whose answer was lost is the same order. done is told the refusal, "" for none.
func (s *Shell) placeOrder(o paper.Order, done func(refused string)) {
	if o.CID == "" {
		o.CID = newCID()
	}
	s.tradingCall(func(ctx context.Context, d TradingData) (paper.Account, error) {
		return retried(ctx, func(ctx context.Context) (paper.Account, error) { return d.Place(ctx, o) })
	}, done)
}

// retried runs call with the ticket's timeout, again while it times out, ticketTries times at most.
func retried(ctx context.Context, call func(ctx context.Context) (paper.Account, error)) (a paper.Account, err error) {
	for range ticketTries {
		tctx, cancel := context.WithTimeout(ctx, ticketTimeout)
		a, err = call(tctx)
		timedOut := tctx.Err() == context.DeadlineExceeded
		cancel()
		if err == nil || !timedOut || ctx.Err() != nil {
			return a, err
		}
	}
	return a, errors.New("TradeCraft didn't answer in time. The order may have been placed: look under Orders before sending it again")
}

// submitTicket is the ticket's button: one Place of a new order, or one Modify of what changed of a working
// one. While an order is out it does nothing.
func (s *Shell) submitTicket() {
	tk := &s.tradingOf().ticket
	if !tk.open || tk.sending || tk.placed || s.tkStopReached() || s.fuTicketNonTradable() {
		return
	}
	o, err := s.ticketOrder()
	if err != nil {
		tk.refused = err.Error()
		return
	}
	seq := tk.seq
	done := func(keep bool) func(string) {
		return func(refused string) {
			if tk.seq != seq {
				// The ticket was opened again since: the answer isn't the new order's. A refusal is a toast.
				if refused != "" {
					s.host.Toast(refused, kit.Failure)
				}
				return
			}
			tk.sending, tk.refused = false, refused
			if refused != "" {
				return
			}
			tk.cid, tk.cidOf = "", "" // the next order is another one
			tk.placed = keep
			if !keep {
				s.trRestore() // the order's form is done with: the ticket is what it was before it
			}
		}
	}
	tk.sending, tk.refused = true, ""
	if tk.modify != "" {
		id, replay, change := tk.modify, tk.replay, paper.Order{}
		// The form's Confirm is the dragged line's ✓: the line shows none until the answer, and then is the
		// order's again.
		answered := func(refused string) {
			s.trModifyAnswered(id, replay, refused)
			done(false)(refused)
		}
		if d := s.tradingOf().ol.drag; d.on && d.group && d.id == id && d.replay == replay {
			s.trModifySent(id, replay)
			s.trMoveGroup(id, replay, d.price, answered)
			return
		}
		if o.Qty != tk.was.Qty {
			change.Qty = o.Qty
		}
		// A price that the field only writes with fewer decimals than the order has isn't a change of it.
		if o.Price != nil && !s.trSamePrice(tk.symbol, &tk.price, tk.was.Price) {
			change.Price = o.Price
		}
		if o.StopPrice != nil && !s.trSamePrice(tk.symbol, &tk.stop, tk.was.StopPrice) {
			change.StopPrice = o.StopPrice
		}
		if change.Qty == 0 && change.Price == nil && change.StopPrice == nil {
			answered("") // nothing was changed: nothing to send
			return
		}
		s.trModifySent(id, replay)
		if tk.replay {
			s.replayModify(id, change, answered)
			return
		}
		s.tradingCall(func(ctx context.Context, d TradingData) (paper.Account, error) {
			return retried(ctx, func(ctx context.Context) (paper.Account, error) { return d.Modify(ctx, id, change) })
		}, answered)
		return
	}
	// A retry of the same order keeps its id, so the engine makes one order of both; a changed one is another
	// order, with an id of its own.
	// The brackets count as entered: in ticks, money or percent their prices follow the last price, which
	// moves between a send and its retry.
	// The expiry counts as its time in force, for the same reason.
	keyed := o
	keyed.Bracket, keyed.Expiry = paper.Bracket{}, 0
	if key, _ := json.Marshal(struct {
		O           paper.Order
		Unit, Force int
		TPOn, SLOn  bool
		TP, SL      string
	}{keyed, tk.unit.Value, tk.force.Value, tk.tpOn.On, tk.slOn.On, strings.TrimSpace(tk.tp.Text()), strings.TrimSpace(tk.sl.Text())}); tk.cid == "" || tk.cidOf != string(key) {
		tk.cid, tk.cidOf = newCID(), string(key)
	}
	o.CID = tk.cid
	if tk.replay {
		s.replayPlace(o, done(true))
		return
	}
	s.placeOrder(o, done(true))
}

// submitWords is the button's two lines as TradingView writes them: the side over what it sends, "1 BTCUSDT
// @ 45,802.15 LIMIT" or "1 BTCUSDT MARKET". A ticket on a working order says "Modify order" over the order.
func (s *Shell) submitWords() (first, second string) {
	tk := &s.tradingOf().ticket
	what := strings.TrimSpace(tk.qty.Text()) + " " + ticker(tk.symbol)
	price := s.tkPriceWords(&tk.price)
	switch tk.orderType() {
	case paper.Market:
		what += " MARKET"
	case paper.Limit:
		what += " @ " + price + " LIMIT"
	case paper.Stop:
		what += " @ " + price + " STOP"
	default:
		what += " @ " + s.tkPriceWords(&tk.stop) + " STOP LIMIT"
	}
	if tk.modify != "" {
		return modifyLabel, orderSide(tk.side) + " " + what
	}
	return orderSide(tk.side), what
}

// tkPriceWords is a price field's price as the button says it: at the nearest tick in the symbol's
// decimals, its thousands apart, as TradingView's button reads "@ 45,990.00" while the field holds
// 45990.0045800. A text that is no price is said as it is.
func (s *Shell) tkPriceWords(f *kit.TextField) string {
	if p, ok := s.tkPriceOf(f); ok {
		return s.priceLabel(s.tradingOf().ticket.symbol, p)
	}
	return grouped(strings.TrimSpace(f.Text()))
}

// submitLabel is the button's name: what it sends, on one line.
func (s *Shell) submitLabel() string {
	tk := &s.tradingOf().ticket
	switch first, second := s.submitWords(); {
	case tk.placed:
		return tkLabelStart
	case tk.modify != "":
		return first
	default:
		return first + " " + second
	}
}

// layoutTicket takes the ticket's room from the chart's right and draws the ticket in it. It runs before
// the charts are laid out, which then have the rest.
func (s *Shell) layoutTicket(gtx layout.Context) {
	tk := &s.tradingOf().ticket
	if !tk.open {
		tk.rect = image.Rectangle{}
		return
	}
	// A replay ticket goes with its replay and with its chart.
	if tk.replay && (!s.rp.has || s.slotByID(tk.slotID) == nil) {
		s.closeTicket()
		return
	}
	tk.init()
	th, dp := s.th, gtx.Dp
	c := &s.regions.chart
	w := min(dp(ticketWidth), c.Dx())
	r := image.Rect(c.Max.X-w, c.Min.Y, c.Max.X, c.Max.Y)
	c.Max.X = max(c.Min.X, r.Min.X-dp(ticketGap))
	tk.rect = r
	if r.Empty() {
		return
	}
	kit.Fill(gtx, image.Rect(c.Max.X, r.Min.Y, r.Min.X, r.Max.Y), 0, th.Page)
	kit.Fill(gtx, r, 0, th.Bg)
	left, right := roundedCorners(r, gtx.Constraints.Max.X)
	roundTopCorners(gtx.Ops, r, dp(chartRadius), th.Page, left, right)
	if s.tradingOf().tr.pos.on {
		s.trLayoutPosition(gtx, r) // the position's form has the ticket's room (trexits.go)
		return
	}

	// What the widgets were used for. A change of any of them ends "Start creating order".
	touched := false
	if tk.tabs.Changed(gtx) {
		tk.stopLimit, touched = false, true
	}
	if tk.tpOn.Changed(gtx) {
		touched = true
		if tk.tpOn.On {
			s.tkExitDefault(true)
		}
	}
	if tk.slOn.Changed(gtx) {
		touched = true
		if tk.slOn.On {
			s.tkExitDefault(false)
		}
	}
	if tk.unit.Changed(gtx) {
		touched = true
		s.tkConvertExits(tk.unitWas)
	}
	tk.unitWas = tk.unit.Value
	if tk.force.Changed(gtx) {
		touched = true
	}
	for tk.closeBtn.Clicked(gtx) {
		s.closeTicket()
	}
	if tk.modify == "" {
		for tk.sellBtn.Clicked(gtx) {
			tk.side, touched = paper.Sell, true
		}
		for tk.buyBtn.Clicked(gtx) {
			tk.side, touched = paper.Buy, true
		}
	}
	if tk.slider.Changed(gtx) {
		s.tkSlide()
		touched = true
	}
	submit := false
	for tk.submit.Clicked(gtx) {
		submit = true
	}
	// An order's form has TradingView's Confirm and Discard in the button's place.
	discard := false
	for tk.trConfirm.Clicked(gtx) {
		submit = true
	}
	for tk.trDiscard.Clicked(gtx) {
		discard = true
	}
	for _, f := range []*kit.TextField{&tk.qty, &tk.price, &tk.stop, &tk.tp, &tk.sl} {
		if f.Changed(gtx) {
			touched = true
		}
		_, entered := f.Submitted(gtx)
		if entered {
			submit = true
		}
		price := f == &tk.price || f == &tk.stop || ((f == &tk.tp || f == &tk.sl) && tk.unit.Value == unitPrice)
		if left := f.Blurred(gtx); price && (left || entered) {
			s.tkRoundField(f)
		}
		if f.Escaped(gtx) {
			if tk.modify != "" {
				discard = true
			} else {
				s.closeTicket()
			}
		}
	}
	if discard && tk.modify != "" && !tk.sending {
		s.trDiscardOrder(tk.modify, tk.replay)
		if tk.open && tk.modify != "" {
			s.trRestore()
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	if touched {
		tk.touched()
	}
	switch {
	case submit && tk.placed:
		tk.touched() // "Start creating order": the ticket is for the next one
	case submit:
		s.submitTicket()
	}
	if !tk.open {
		return
	}

	area := op.Offset(r.Min).Push(gtx.Ops)
	defer area.Pop()
	pad := dp(ticketPad)
	inner := r.Dx() - 2*pad
	gtx.Constraints = layout.Constraints{Max: r.Size()}

	// The head: the symbol, what the ticket is for when it isn't a new order of the live account, and the
	// close button.
	head := dp(ticketHead)
	if tk.modify != "" {
		// An order's form: "BTCUSDT, order o1" over the order as it works now, "Buy Limit 1 @ 45,791.65".
		words := ""
		if o, ok := s.olOrder(tk.modify, tk.replay); ok {
			words = s.trOrderWords(o)
		}
		head = s.trFormHead(gtx, pad, inner, ticker(tk.symbol)+", order "+tk.modify, words) + dp(ticketRow)
	} else {
		sym := th.Measure(gtx, ticker(tk.symbol), kit.Heavy)
		tkText(gtx, th, pad, (head-sym.Y)/2, ticker(tk.symbol), kit.Heavy, th.Text)
		sub := ""
		if tk.replay {
			sub = replayName
		}
		m := op.Record(gtx.Ops)
		cd := tk.closeBtn.Layout(gtx, th)
		closeDrawn := m.Stop()
		at := op.Offset(image.Pt(pad+inner-cd.Size.X, (head-cd.Size.Y)/2)).Push(gtx.Ops)
		closeDrawn.Add(gtx.Ops)
		at.Pop()
		if sub != "" {
			sg := gtx
			sg.Constraints = layout.Constraints{Max: image.Pt(max(0, inner-sym.X-dp(8)-cd.Size.X-dp(8)), head)}
			ss := th.Measure(gtx, sub, kit.Body)
			at := op.Offset(image.Pt(pad+sym.X+dp(8), (head-ss.Y)/2)).Push(gtx.Ops)
			th.Label(sg, sub, kit.Body, th.Muted)
			at.Pop()
		}
	}

	// The foot stays at the ticket's bottom: the engine's refusal, and the button, or an order's form's
	// Confirm and Discard.
	bottom := r.Dy() - dp(tkFoot)
	btn := image.Rect(pad, bottom-dp(tkButtonH), pad+inner, bottom)
	if tk.modify != "" {
		btn.Min.Y = bottom - 2*dp(40) - dp(8)
	}
	bottom = btn.Min.Y - dp(ticketRow)
	line, col := tk.refused, th.Down
	if line == "" && s.fuTicketNonTradable() {
		line = paper.NonTradable
	}
	if line == "" && tk.modify == "" {
		line, col = s.ticketWaits(), th.Muted
	}
	if line != "" {
		m := op.Record(gtx.Ops)
		rg := gtx
		rg.Constraints = layout.Constraints{Max: image.Pt(inner, r.Dy())}
		rd := th.Wrapped(rg, line, kit.Small, col)
		refused := m.Stop()
		bottom -= rd.Size.Y
		at := op.Offset(image.Pt(pad, bottom)).Push(gtx.Ops)
		refused.Add(gtx.Ops)
		at.Pop()
		bottom -= dp(8)
	}
	if tk.modify != "" {
		s.trFormButtons(gtx, pad, inner, btn.Min.Y, &tk.trConfirm, &tk.trDiscard, tk.sending)
	} else {
		s.layoutTicketButton(gtx, btn)
	}

	// The fields scroll between the two when the window is too low for them.
	if bottom > head {
		bg := gtx
		bg.Constraints = layout.Exact(image.Pt(r.Dx(), bottom-head))
		at := op.Offset(image.Pt(0, head)).Push(gtx.Ops)
		tk.body.Layout(bg, th, tk.bodyH, func(gtx layout.Context, _ int) {
			if h := s.layoutTicketFields(gtx, pad, inner); h != tk.bodyH {
				tk.bodyH = h
				gtx.Execute(op.InvalidateCmd{})
			}
		})
		at.Pop()
	}
}

// layoutTicketButton draws the ticket's button in btn: the side's colour, #2962ff for Buy and #f23645 for
// Sell, with "Buy" over what it sends; grey with "Start creating order" after an order went through, and
// grey while an order is out or a stop is reached already.
func (s *Shell) layoutTicketButton(gtx layout.Context, btn image.Rectangle) {
	tk, th, dp := &s.tradingOf().ticket, s.th, gtx.Dp
	first, second := s.submitWords()
	a := &tk.submit
	a.Label, a.Disabled = s.submitLabel(), tk.sending || s.tkStopReached() || s.fuTicketNonTradable()
	fill, ink := buySellBuy, color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	if tk.side == paper.Sell {
		fill = buySellSell
	}
	switch {
	case a.Disabled, tk.placed:
		fill, ink = th.DisabledBg, th.DisabledText
	case a.Pressed():
		fill = tkTint(fill, color.NRGBA{A: 255}, 0.8)
	case a.Hovered():
		fill = tkTint(fill, color.NRGBA{A: 255}, 0.9)
	}
	defer op.Offset(btn.Min).Push(gtx.Ops).Pop()
	size := btn.Size()
	kit.Fill(gtx, image.Rectangle{Max: size}, dp(8), fill)
	g := gtx
	g.Constraints = layout.Constraints{Max: size}
	if tk.placed {
		fs := th.Measure(gtx, tkLabelStart, kit.Large)
		tkText(g, th, (size.X-fs.X)/2, (size.Y-fs.Y)/2, tkLabelStart, kit.Large, ink)
	} else {
		fs, ss := th.Measure(gtx, first, kit.Large), th.Measure(gtx, second, kit.Body)
		top := (size.Y - fs.Y - ss.Y) / 2
		tkText(g, th, (size.X-fs.X)/2, top, first, kit.Large, ink)
		sg := g
		sg.Constraints = layout.Constraints{Max: image.Pt(size.X-dp(16), ss.Y)}
		at := op.Offset(image.Pt(max(dp(8), (size.X-ss.X)/2), top+fs.Y)).Push(gtx.Ops)
		th.Label(sg, second, kit.Body, ink)
		at.Pop()
	}
	a.Layout(gtx, th, size, 8)
}

// layoutTicketFields draws what is between the ticket's head and its foot, from the origin down, and
// returns its height in px.
func (s *Shell) layoutTicketFields(gtx layout.Context, pad, inner int) int {
	tk, th, dp := &s.tradingOf().ticket, s.th, gtx.Dp
	const tall = 1 << 20
	line := th.Measure(gtx, "0", kit.Body).Y
	y := 0
	put := func(x, yy, width int, w layout.Widget) layout.Dimensions {
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(width, tall)}
		at := op.Offset(image.Pt(pad+x, yy)).Push(gtx.Ops)
		d := w(g)
		at.Pop()
		return d
	}
	a, _ := s.tkAccount()
	cost := s.tkCost()
	// money is an amount in the account's currency as the ticket writes it: with the code for the live
	// account, which is in dollars whatever the symbol's currency, and bare for the replay's, which counts
	// in the symbol's.
	money := func(v float64) string {
		if tk.replay {
			return amount(v)
		}
		return pmMoneyOf(&a, v)
	}

	// Sell and Buy as one block, each with the price it fills at: the bid and the ask where a source quotes
	// them, with the spread between; else the last price, said so.
	book, _ := s.pmTicketQuote()
	box := image.Rect(0, 0, inner, dp(ticketSide))
	radius := dp(6)
	half := inner / 2
	put(0, y, inner, func(gtx layout.Context) layout.Dimensions {
		for i, sd := range []paper.Side{paper.Sell, paper.Buy} {
			ar, col := &tk.sellBtn, buySellSell
			hr := image.Rect(0, 0, half, box.Max.Y)
			if sd == paper.Buy {
				ar, col = &tk.buyBtn, buySellBuy
				hr = image.Rect(half, 0, inner, box.Max.Y)
			}
			ar.Label, ar.On, ar.Disabled = orderSide(sd), tk.side == sd, tk.modify != ""
			ink := th.Text
			switch {
			case ar.On:
				tkFillIn(gtx, box, radius, hr, tkTint(col, th.Bg, 0.16))
				ink = col
			case ar.Hovered():
				tkFillIn(gtx, box, radius, hr, th.Hover)
			}
			price := "—"
			if px, _, ok := s.pmTicketSidePrice(sd); ok {
				price = s.pmBookLabel(tk.symbol, px, book)
			}
			ns, ps := th.Measure(gtx, ar.Label, kit.Body), th.Measure(gtx, price, kit.Heavy)
			top := (box.Dy() - ns.Y - ps.Y) / 2
			if i == 0 {
				tkText(gtx, th, dp(12), top, ar.Label, kit.Body, ink)
				tkText(gtx, th, dp(12), top+ns.Y, price, kit.Heavy, ink)
			} else {
				tkTextRight(gtx, th, inner-dp(12), top, ar.Label, kit.Body, ink)
				tkTextRight(gtx, th, inner-dp(12), top+ns.Y, price, kit.Heavy, ink)
			}
			at := op.Offset(hr.Min).Push(gtx.Ops)
			ar.Layout(gtx, th, hr.Size(), 6)
			at.Pop()
		}
		kit.Border(gtx, box, radius, th.Border)
		// The spread, on the line between the two.
		between := tkLabelNoQuote
		if book.Quoted() {
			between = s.pmBookLabel(tk.symbol, book.Ask-book.Bid, book)
		}
		if _, ok := s.ticketLast(); ok || book.Quoted() {
			bs := th.Measure(gtx, between, kit.Tiny)
			pill := image.Rect(0, 0, bs.X+dp(8), bs.Y+dp(2)).Add(image.Pt(half-(bs.X+dp(8))/2, (box.Dy()-bs.Y-dp(2))/2))
			kit.Fill(gtx, pill, dp(4), th.Bg)
			kit.Border(gtx, pill, dp(4), th.Border)
			tkText(gtx, th, pill.Min.X+dp(4), pill.Min.Y+dp(1), between, kit.Tiny, th.Text)
		}
		return layout.Dimensions{Size: box.Size()}
	})
	y += box.Dy() + dp(ticketRow)

	// The order type's tabs: fixed on a working order.
	y += put(0, y, inner, func(gtx layout.Context) layout.Dimensions {
		if tk.modify != "" {
			gtx = gtx.Disabled()
		}
		return tk.tabs.Layout(gtx, th)
	}).Size.Y + dp(ticketRow)

	// A field under its name, with what there is to say of it at the name's right.
	field := func(name, beside string, f *kit.TextField) {
		tkText(gtx, th, pad, y, name, kit.Body, th.Text)
		if beside != "" {
			tkTextRight(gtx, th, pad+inner, y, beside, kit.Body, th.Muted)
		}
		y += line + dp(tkLabelGap)
		y += put(0, y, inner, func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th, &s.focus) }).Size.Y + dp(ticketRow)
	}
	switch tk.orderType() {
	case paper.StopLimit:
		field(labelStop, s.tkOffset(&tk.stop), &tk.stop)
		field(labelLimit, s.tkOffset(&tk.price), &tk.price)
	case paper.Limit, paper.Stop:
		field(labelPrice, s.tkOffset(&tk.price), &tk.price)
	}

	// Units, with the margin they take.
	beside := ""
	switch cur := cost.Currency; {
	case cost.PointValue == paper.UnknownPointValue:
		beside = "point value unknown: not traded"
	case !cost.OK && cur == paper.Unknown:
		beside = "no rate for its currency"
	case !cost.OK: // the rate's line under the box says the ticket waits for it
	case cost.Value > 0:
		beside = money(cost.Margin)
	}
	field(trUnitsLabel(tk.symbol), beside, &tk.qty)
	y -= dp(ticketRow) - dp(8)

	// The slider: the order's margin as a part of the available funds, with a stop at each quarter.
	if cost.OK {
		if !tk.slider.Dragging() {
			tk.slider.Value = float32(min(max(cost.Share, 0), 1))
		}
		pct := strconv.Itoa(int(math.Round(min(max(cost.Share, 0), 9.99)*100))) + "%"
		room := inner - dp(48)
		d := put(0, y, room, func(gtx layout.Context) layout.Dimensions {
			return tk.slider.Layout(gtx, th, unit.Dp(float32(room)/gtx.Metric.PxPerDp))
		})
		for i := range 5 {
			x := pad + dp(6) + (room-dp(12))*i/4
			kit.Fill(gtx, image.Rect(x-dp(1), y+d.Size.Y+dp(2), x+dp(1), y+d.Size.Y+dp(5)), 0, th.Muted)
		}
		tkTextRight(gtx, th, pad+inner, y+(d.Size.Y-line)/2, pct, kit.Body, th.Text)
		y += d.Size.Y + dp(5) + dp(ticketRow)
	}

	// The grey box: the trade value with its market's leverage and the margin there is for it. TradingView has
	// none for a market at 1x, where the value is the margin beside Units. The replay account, which counts
	// in the symbol's money at 1x, has its order's value and commission in it.
	type boxRow struct{ name, amount, code string }
	var rows []boxRow
	code := pmCurrencyOf(&a)
	switch {
	case tk.replay && cost.PointValue == paper.UnknownPointValue:
		rows = []boxRow{{labelValue, "—", ""}, {labelFee, "—", ""}}
	case tk.replay:
		rows = []boxRow{{labelValue, amount(cost.Value), ""}, {labelFee, amount(cost.Fee), ""}}
	case !cost.OK:
		// Without the rate the value has no figure in the account's money: a dash, not the symbol's figure
		// beside dollars.
		rows = []boxRow{{tkTradeLabel(cost.Leverage), "—", code}, {pmLabelFunds, amount(cost.Available), code}}
	case cost.Leverage != 1:
		rows = []boxRow{{tkTradeLabel(cost.Leverage), amount(cost.Value), code}, {pmLabelFunds, amount(cost.Available), code}}
	}
	if len(rows) > 0 {
		bp := dp(tkBoxPad)
		h := 2*bp + len(rows)*line + (len(rows)-1)*dp(6)
		kit.Fill(gtx, image.Rect(pad, y, pad+inner, y+h), dp(6), th.Panel2)
		ry := y + bp
		for _, row := range rows {
			tkText(gtx, th, pad+bp, ry, row.name, kit.Body, th.Muted)
			x := pad + inner - bp
			if row.code != "" {
				cs := th.Measure(gtx, row.code, kit.Tiny)
				tkText(gtx, th, x-cs.X, ry+line-cs.Y-dp(1), row.code, kit.Tiny, th.Muted)
				x -= cs.X + dp(4)
			}
			tkTextRight(gtx, th, x, ry, row.amount, kit.Body, th.Text)
			ry += line + dp(6)
		}
		y += h + dp(ticketRow)
	}
	// What TradingView's ticket doesn't say and a trader of this account has to know: a commission that was
	// set, and the rate the symbol's currency is turned into the account's at, with its age.
	var notes [][2]string
	if !tk.replay {
		if cost.Fee != 0 {
			notes = append(notes, [2]string{labelFee, money(cost.Fee)})
		}
		if cur := cost.Currency; cost.OK && cur != "" && cur != code {
			text := strconv.FormatFloat(cost.Rate, 'f', 6, 64)
			if age := a.RateAge(cur, s.cfg.Now().UnixMilli()); age >= 0 {
				text += " · " + paper.Age(age) + " ago"
			}
			notes = append(notes, [2]string{cur + " rate", text})
		} else if !cost.OK && cur != "" && cur != paper.Unknown && cur != code {
			notes = append(notes, [2]string{cur + " rate", tkRateWaiting})
		}
	}
	for _, n := range notes {
		tkText(gtx, th, pad, y, n[0], kit.Body, th.Muted)
		tkTextRight(gtx, th, pad+inner, y, n[1], kit.Body, th.Text)
		y += line + dp(6)
	}
	if len(notes) > 0 {
		y += dp(ticketRow) - dp(6)
	}

	if tk.modify != "" {
		return y
	}

	// The exits of a new order: a switch, the value and how far it is from the entry in ticks.
	entry, hasEntry := s.ticketEntry()
	tick := 0.0
	if hasEntry {
		tick = s.tkTick(entry)
	}
	us := th.Measure(gtx, tkLabelExits, kit.Heavy)
	rowH := dp(28)
	tkText(gtx, th, pad, y+(rowH-us.Y)/2, tkLabelExits, kit.Heavy, th.Text)
	uw := dp(96)
	tk.unit.Width = unit.Dp(float32(uw) / gtx.Metric.PxPerDp)
	tk.unit.Options[unitMoney] = s.tkMoneyUnit()
	put(inner-uw, y, uw, func(gtx layout.Context) layout.Dimensions { return tk.unit.Layout(gtx, th) })
	y += rowH + dp(8)
	for _, b := range []struct {
		name       string
		on         *kit.Switch
		f          *kit.TextField
		takeProfit bool
	}{{labelTP, &tk.tpOn, &tk.tp, true}, {labelSL, &tk.slOn, &tk.sl, false}} {
		tkText(gtx, th, pad, y, b.name, kit.Body, th.Text)
		if p, ok := s.tkExit(b.takeProfit); ok && tick > 0 {
			n := int(math.Round(math.Abs(p-entry) / tick))
			tkTextRight(gtx, th, pad+inner, y, strconv.Itoa(n)+" ticks", kit.Body, th.Muted)
		}
		y += line + dp(tkLabelGap)
		sw := dp(tkSwitchW)
		d := put(sw, y, inner-sw, func(gtx layout.Context) layout.Dimensions {
			if !b.on.On {
				gtx = gtx.Disabled()
			}
			return b.f.Layout(gtx, th, &s.focus)
		})
		put(0, y+(d.Size.Y-dp(20))/2, sw, func(gtx layout.Context) layout.Dimensions { return b.on.Layout(gtx, th) })
		y += d.Size.Y + dp(ticketRow)
	}

	// The time in force of an order that waits. The replay account's orders wait until they are cancelled.
	if tk.orderType() != paper.Market && !tk.replay {
		fs := th.Measure(gtx, tkLabelForce, kit.Body)
		tkText(gtx, th, pad, y+(rowH-fs.Y)/2, tkLabelForce, kit.Body, th.Text)
		fw := dp(150)
		tk.force.Width = unit.Dp(float32(fw) / gtx.Metric.PxPerDp)
		put(inner-fw, y, fw, func(gtx layout.Context) layout.Dimensions { return tk.force.Layout(gtx, th) })
		y += rowH + dp(ticketRow)
	}

	// With both exits, what the order risks for what it would gain.
	if tp, ok := s.tkExit(true); ok && hasEntry {
		if sl, ok := s.tkExit(false); ok && sl != entry {
			ratio := math.Abs(tp-entry) / math.Abs(entry-sl)
			tkText(gtx, th, pad, y, tkLabelRisk, kit.Body, th.Muted)
			tkTextRight(gtx, th, pad+inner, y, "1 : "+strconv.FormatFloat(math.Round(ratio*100)/100, 'f', -1, 64), kit.Body, th.Text)
			y += line + dp(ticketRow)
		}
	}
	return y
}

// tkTradeLabel is the grey box's first name: "Trade value (2x)", or without the leverage at 1x.
func tkTradeLabel(leverage float64) string {
	if leverage == 1 || !(leverage > 0) {
		return pmLabelTrade
	}
	return pmLabelTrade + " (" + strconv.FormatFloat(leverage, 'f', -1, 64) + "x)"
}
