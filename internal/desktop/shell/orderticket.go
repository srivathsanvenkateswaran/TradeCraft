package shell

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/paper"
)

// The order ticket: a panel at the chart's right (measurements 37, decision 3), which gives it the room. It
// is the shell's own and for a symbol: it stays when the chart it was opened from changes symbol. One
// opened for a chart that replays is the replay account's and goes with that chart (replaytrading.go).
//
// TradingView's ticket needs an account and wasn't measured, so its look is a proposal (P) in the kit's
// sizes: 320 wide, which the four order types' tabs need; the symbol and the account's name; Sell and Buy with the last price; a tab for each
// order type; the prices and the quantity in units; take profit and stop loss in price, ticks, money or
// percent; what the order is worth and its commission; and the button that sends it.
//
// The ticket never fills anything: its button is one Place, or one Modify for a ticket opened on a working
// order. Each new order gets a client id once; a Place that times out is sent again with the same id, so
// the engine makes one order of it, and the button is off until the answer.

// The ticket's lengths in dp (P).
const (
	ticketWidth unit.Dp = 320
	ticketGap   unit.Dp = 4 // the page colour between the chart and the ticket, as between every two regions
	ticketPad   unit.Dp = 12
	ticketHead  unit.Dp = 48
	ticketSide  unit.Dp = 44
	ticketRow   unit.Dp = 10 // between two rows
)

// The units a bracket is entered in, as the ticket's select lists them.
const (
	unitPrice = iota
	unitTicks
	unitMoney
	unitPercent
)

var bracketUnits = []string{"Price", "Ticks", "Money", "%"}

// ticketTypes is the ticket's tabs, in order.
var ticketTypes = []paper.OrderType{paper.Market, paper.Limit, paper.Stop, paper.StopLimit}

// ticketTimeout is how long a Place or a Modify may take before the ticket sends it again, and ticketTries
// how often it is sent at most.
var ticketTimeout = 10 * time.Second

const ticketTries = 3

// The ticket's names (ours).
const (
	ticketClose   = "Close order ticket"
	modifyLabel   = "Modify order"
	replayName    = "Replay Trading"
	labelLimit    = "Limit price"
	labelStop     = "Stop price"
	labelQty      = "Units"
	labelTP       = "Take profit"
	labelSL       = "Stop loss"
	labelValue    = "Order value" // the replay account's
	pmLabelTrade  = "Trade value" // TradingView's, with the leverage: "Trade value (2x)"
	pmLabelMargin = "Margin"
	pmLabelFunds  = "Available funds"
	pmLabelSpread = "Spread"
	labelFee      = "Commission"
	labelLast     = "Market price"
	labelBracket  = "Brackets in"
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

	tabs             kit.Tabs
	qty, price, stop kit.TextField
	tpOn, slOn       kit.Checkbox
	tp, sl           kit.TextField
	unit             kit.Select
	sellBtn, buyBtn  kit.Area
	submit, closeBtn kit.Button

	cid     string // the client id of the order being entered, made at its first send
	cidOf   string // the order the client id was made for, as JSON: a changed order gets another id
	seq     uint64 // counts the ticket's openings: an answer for an earlier one leaves this one alone
	sending bool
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
	tk.tpOn, tk.slOn = kit.Checkbox{Label: labelTP}, kit.Checkbox{Label: labelSL}
	tk.unit = kit.Select{Options: bracketUnits, Kind: kit.Plain, Size: kit.Compact}
	tk.submit = kit.Button{Kind: kit.Primary}
	tk.closeBtn = kit.Button{Kind: kit.Ghost, Icon: icons.Close, Tip: kit.Tip{Name: ticketClose}}
}

// orderType is the type of the tab that shows.
func (tk *orderTicket) orderType() paper.OrderType {
	return ticketTypes[min(max(tk.tabs.Selected, 0), len(ticketTypes)-1)]
}

func (tk *orderTicket) setType(t paper.OrderType) {
	for i, x := range ticketTypes {
		if x == t {
			tk.tabs.Selected = i
		}
	}
}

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
// (0 is the last price). modify is the id of the working order it changes, "" for a new order.
func (s *Shell) openTicket(symbol string, side paper.Side, typ paper.OrderType, price float64, modify string) {
	if !s.hasTrading() || symbol == "" {
		return
	}
	tk := &s.tradingOf().ticket
	tk.init()
	tk.open, tk.symbol, tk.side, tk.modify, tk.was = true, symbol, side, modify, paper.Order{}
	tk.cid, tk.cidOf, tk.sending, tk.refused = "", "", false, ""
	tk.seq++
	tk.replay, tk.slotID = false, 0
	if sl := s.replaySlot(symbol); sl != nil {
		tk.replay, tk.slotID = true, sl.id
	}
	tk.setType(typ)
	if !(price > 0) {
		price, _ = s.ticketLast()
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
	tk.tpOn.Value, tk.slOn.Value = false, false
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
	s.openTicket(o.Symbol, o.Side, o.Type, price, o.ID)
	tk := &s.tradingOf().ticket
	if !tk.open {
		return
	}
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
	tk.tpOn.Value, tk.slOn.Value = true, true
	tk.tp.SetText(s.priceText(symbol, target))
	tk.sl.SetText(s.priceText(symbol, stop))
}

// closeTicket closes the ticket and gives the chart its room back.
func (s *Shell) closeTicket() {
	tk := &s.tradingOf().ticket
	tk.open, tk.sending, tk.rect = false, false, image.Rectangle{}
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
// order on side at entry: a price as it is, ticks of tick, money over the order's qty, or percent of the
// entry, each on the side of the entry that gains (a take profit) or loses (a stop loss).
func bracketPrice(entry float64, side paper.Side, takeProfit bool, value float64, unit int, tick, qty float64) float64 {
	dir := 1.0
	if (side == paper.Sell) == takeProfit {
		dir = -1
	}
	var p float64
	switch unit {
	case unitTicks:
		p = entry + dir*value*tick
	case unitMoney:
		if !(qty > 0) {
			return math.NaN()
		}
		p = entry + dir*value/qty
	case unitPercent:
		p = entry * (1 + dir*value/100)
	default:
		return value
	}
	if tick > 0 {
		p = math.Round(p/tick) * tick // a price the chart has
	}
	return math.Round(p*1e10) / 1e10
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
	return ticketNumber(&tk.price)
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
		p, ok := ticketNumber(&tk.price)
		if !ok || !(p > 0) {
			return o, errors.New("Enter a price above 0")
		}
		o.Price = &p
	}
	if o.Type == paper.StopLimit {
		p, ok := ticketNumber(&tk.stop)
		if !ok || !(p > 0) {
			return o, errors.New("Enter a stop price above 0")
		}
		o.StopPrice = &p
	}
	if tk.modify != "" {
		return o, nil
	}
	entry, hasEntry := s.ticketEntry()
	tick := math.Pow(10, -float64(s.symbolDecimals(tk.symbol, entry)))
	bracket := func(on *kit.Checkbox, f *kit.TextField, takeProfit bool, name string) (*float64, error) {
		if !on.Value {
			return nil, nil
		}
		v, ok := ticketNumber(f)
		if !ok || !(v > 0) {
			return nil, errors.New("Enter the " + name + ", or untick it")
		}
		if tk.unit.Value != unitPrice && !hasEntry {
			return nil, errors.New("There is no price for " + ticker(tk.symbol) + " to count the " + name + " from")
		}
		p := bracketPrice(entry, tk.side, takeProfit, v, tk.unit.Value, tick, qty)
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

// ticketInfo is what the ticket's order is worth and what it costs in commission, at the price it would
// fill at, in the account's currency (the symbol's for the replay account, or where there is no rate); both
// 0 while the ticket has no quantity or no price.
func (s *Shell) ticketInfo() (value, commission float64) {
	tk := &s.tradingOf().ticket
	qty, ok := ticketNumber(&tk.qty)
	entry, has := s.ticketEntry()
	if !ok || !has || !(qty > 0) || !(entry > 0) {
		return 0, 0
	}
	value = qty * entry
	a := s.account()
	if tk.replay {
		a = *s.replayAccount()
	}
	switch c := a.Commission; {
	case c == nil:
		commission = value * a.FeePct / 100
	case c.Kind == "percent":
		commission = value * c.Value / 100
	case c.Kind == "fixed":
		return a.InAccountOr(tk.symbol, value), c.Value
	case c.Kind == "perContract":
		return a.InAccountOr(tk.symbol, value), qty * c.Value
	}
	return a.InAccountOr(tk.symbol, value), a.InAccountOr(tk.symbol, commission)
}

// pmTicketMoney is the live ticket's order as the account sees it (measurements 50.3): the leverage of its
// market, the margin it takes and the account's available funds, in the account's currency; false where the
// symbol's currency has no rate yet.
func (s *Shell) pmTicketMoney() (lev, margin, available float64, ok bool) {
	tk := &s.tradingOf().ticket
	a := s.account()
	lev = a.TermsFor(tk.symbol).Leverage
	available = sumsOf(&a, s.pmMark).Available
	value, _ := s.ticketInfo()
	_, ok = a.InAccount(tk.symbol, 1)
	return lev, round8(value / lev), available, ok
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
	if !tk.open || tk.sending {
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
			if !keep {
				s.closeTicket()
			}
		}
	}
	tk.sending, tk.refused = true, ""
	if tk.modify != "" {
		id, change := tk.modify, paper.Order{}
		if o.Qty != tk.was.Qty {
			change.Qty = o.Qty
		}
		if o.Price != nil && (tk.was.Price == nil || *o.Price != *tk.was.Price) {
			change.Price = o.Price
		}
		if o.StopPrice != nil && (tk.was.StopPrice == nil || *o.StopPrice != *tk.was.StopPrice) {
			change.StopPrice = o.StopPrice
		}
		if tk.replay {
			s.replayModify(id, change, done(false))
			return
		}
		s.tradingCall(func(ctx context.Context, d TradingData) (paper.Account, error) {
			return retried(ctx, func(ctx context.Context) (paper.Account, error) { return d.Modify(ctx, id, change) })
		}, done(false))
		return
	}
	// A retry of the same order keeps its id, so the engine makes one order of both; a changed one is another
	// order, with an id of its own.
	// The brackets count as entered: in ticks, money or percent their prices follow the last price, which
	// moves between a send and its retry.
	keyed := o
	keyed.Bracket = paper.Bracket{}
	if key, _ := json.Marshal(struct {
		O          paper.Order
		Unit       int
		TPOn, SLOn bool
		TP, SL     string
	}{keyed, tk.unit.Value, tk.tpOn.Value, tk.slOn.Value, strings.TrimSpace(tk.tp.Text()), strings.TrimSpace(tk.sl.Text())}); tk.cid == "" || tk.cidOf != string(key) {
		tk.cid, tk.cidOf = newCID(), string(key)
	}
	o.CID = tk.cid
	if tk.replay {
		s.replayPlace(o, done(true))
		return
	}
	s.placeOrder(o, done(true))
}

// submitLabel is the button's words: what it sends.
func (s *Shell) submitLabel() string {
	tk := &s.tradingOf().ticket
	if tk.modify != "" {
		return modifyLabel
	}
	label := orderSide(tk.side) + " " + strings.TrimSpace(tk.qty.Text()) + " " + ticker(tk.symbol)
	switch tk.orderType() {
	case paper.Market:
		return label + " MKT"
	case paper.Limit:
		return label + " @ " + strings.TrimSpace(tk.price.Text()) + " LMT"
	case paper.Stop:
		return label + " @ " + strings.TrimSpace(tk.price.Text()) + " STP"
	}
	return label + " @ " + strings.TrimSpace(tk.stop.Text()) + " STP LMT"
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

	// What the widgets were used for.
	tk.tabs.Changed(gtx)
	tk.tpOn.Changed(gtx)
	tk.slOn.Changed(gtx)
	tk.unit.Changed(gtx)
	for tk.closeBtn.Clicked(gtx) {
		s.closeTicket()
	}
	if tk.modify == "" {
		for tk.sellBtn.Clicked(gtx) {
			tk.side = paper.Sell
		}
		for tk.buyBtn.Clicked(gtx) {
			tk.side = paper.Buy
		}
	}
	for tk.submit.Clicked(gtx) {
		s.submitTicket()
	}
	for _, f := range []*kit.TextField{&tk.qty, &tk.price, &tk.stop, &tk.tp, &tk.sl} {
		if f.Changed(gtx) {
			tk.refused = ""
		}
		if _, ok := f.Submitted(gtx); ok {
			s.submitTicket()
		}
		if f.Escaped(gtx) {
			s.closeTicket()
		}
	}
	if !tk.open {
		return
	}

	area := op.Offset(r.Min).Push(gtx.Ops)
	defer area.Pop()
	pad := dp(ticketPad)
	inner := r.Dx() - 2*pad
	gtx.Constraints = layout.Constraints{Max: image.Pt(inner, r.Dy())}
	y := 0
	put := func(x, yy int, w layout.Widget) layout.Dimensions {
		at := op.Offset(image.Pt(pad+x, yy)).Push(gtx.Ops)
		d := w(gtx)
		at.Pop()
		return d
	}
	label := func(text string, st kit.TextStyle, muted bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			col := th.Text
			if muted {
				col = th.Muted
			}
			return th.Label(gtx, text, st, col)
		}
	}

	// The head: the symbol over the account's name, and the close button.
	name := paperName
	if tk.replay {
		name = replayName
	}
	sym := th.Measure(gtx, ticker(tk.symbol), kit.Roomy)
	sub := th.Measure(gtx, name, kit.Tiny)
	top := (dp(ticketHead) - sym.Y - sub.Y) / 2
	put(0, top, label(ticker(tk.symbol), kit.Roomy, false))
	put(0, top+sym.Y, label(name, kit.Tiny, true))
	m := op.Record(gtx.Ops)
	cd := tk.closeBtn.Layout(gtx, th)
	closeDrawn := m.Stop()
	at := op.Offset(image.Pt(pad+inner-cd.Size.X, (dp(ticketHead)-cd.Size.Y)/2)).Push(gtx.Ops)
	closeDrawn.Add(gtx.Ops)
	at.Pop()
	y += dp(ticketHead)

	// Sell and Buy, each with its price: the bid and the ask where a source quotes them, else the last.
	last, hasLast := s.ticketLast()
	lastText := "—"
	if hasLast {
		lastText = s.priceLabel(tk.symbol, last)
	}
	book, _ := s.pmTicketQuote()
	sideText := func(sd paper.Side) string {
		if px, _, ok := s.pmTicketSidePrice(sd); ok {
			return s.pmBookLabel(tk.symbol, px, book)
		}
		return lastText
	}
	half := (inner - dp(4)) / 2
	for i, sd := range []paper.Side{paper.Sell, paper.Buy} {
		a, col := &tk.sellBtn, th.Down
		if sd == paper.Buy {
			a, col = &tk.buyBtn, th.Up
		}
		a.Label, a.On, a.Disabled = orderSide(sd), tk.side == sd, tk.modify != ""
		box := image.Rect(0, 0, half, dp(ticketSide))
		put(i*(half+dp(4)), y, func(gtx layout.Context) layout.Dimensions {
			switch {
			case a.On:
				kit.Fill(gtx, box, dp(6), col)
			case a.Hovered():
				kit.Fill(gtx, box, dp(6), th.Hover)
			}
			kit.Border(gtx, box, dp(6), col)
			ink := col
			if a.On {
				ink = th.OnDanger
			}
			pt := sideText(sd)
			name, price := th.Measure(gtx, a.Label, kit.Roomy), th.Measure(gtx, pt, kit.Tiny)
			ty := (box.Dy() - name.Y - price.Y) / 2
			t := op.Offset(image.Pt((half-name.X)/2, ty)).Push(gtx.Ops)
			th.Label(gtx, a.Label, kit.Roomy, ink)
			t.Pop()
			t = op.Offset(image.Pt((half-price.X)/2, ty+name.Y)).Push(gtx.Ops)
			if a.On {
				th.Label(gtx, pt, kit.Tiny, ink)
			} else {
				th.Label(gtx, pt, kit.Tiny, th.Muted)
			}
			t.Pop()
			a.Layout(gtx, th, box.Size(), 6)
			return layout.Dimensions{Size: box.Size()}
		})
	}
	y += dp(ticketSide) + dp(ticketRow)

	// The order type's tabs: fixed on a working order.
	tabs := gtx
	if tk.modify != "" {
		tabs = gtx.Disabled()
	}
	y += put(0, y, func(layout.Context) layout.Dimensions { return tk.tabs.Layout(tabs, th) }).Size.Y + dp(ticketRow)

	field := func(name string, f *kit.TextField) {
		y += put(0, y, func(gtx layout.Context) layout.Dimensions {
			return kit.Field(gtx, th, name, func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th, &s.focus) })
		}).Size.Y + dp(ticketRow)
	}
	typ := tk.orderType()
	switch typ {
	case paper.Market:
		// The price it fills at, named: Ask for a buy and Bid for a sell where a source quotes them, and
		// the spread; else the last price, said so.
		name, text := labelLast+" (last)", lastText
		if px, kind, ok := s.pmTicketSidePrice(tk.side); ok && kind != "last" {
			name, text = strings.ToUpper(kind[:1])+kind[1:], s.pmBookLabel(tk.symbol, px, book)
		}
		ls := th.Measure(gtx, text, kit.Roomy)
		put(0, y, label(name, kit.Roomy, true))
		y += put(inner-ls.X, y, label(text, kit.Roomy, false)).Size.Y + dp(6)
		if q, ok := s.pmTicketQuote(); ok && q.Quoted() {
			sp := s.pmBookLabel(tk.symbol, q.Ask-q.Bid, q)
			ss := th.Measure(gtx, sp, kit.Roomy)
			put(0, y, label(pmLabelSpread, kit.Roomy, true))
			y += put(inner-ss.X, y, label(sp, kit.Roomy, false)).Size.Y + dp(6)
		}
		y += dp(ticketRow) - dp(6)
	case paper.StopLimit:
		field(labelStop, &tk.stop)
		field(labelLimit, &tk.price)
	case paper.Stop:
		field(labelStop, &tk.price)
	default:
		field(labelLimit, &tk.price)
	}
	field(labelQty, &tk.qty)

	// The brackets, for a new order.
	if tk.modify == "" {
		fw := inner / 2
		for _, b := range []struct {
			on *kit.Checkbox
			f  *kit.TextField
		}{{&tk.tpOn, &tk.tp}, {&tk.slOn, &tk.sl}} {
			h := dp(34)
			put(0, y+(h-dp(18))/2, func(gtx layout.Context) layout.Dimensions { return b.on.Layout(gtx, th) })
			fg := gtx
			if !b.on.Value {
				fg = gtx.Disabled()
			}
			fg.Constraints = layout.Constraints{Max: image.Pt(fw, r.Dy())}
			put(inner-fw, y, func(layout.Context) layout.Dimensions { return b.f.Layout(fg, th, &s.focus) })
			y += h + dp(ticketRow)
		}
		us := th.Measure(gtx, labelBracket, kit.Roomy)
		put(0, y+(dp(28)-us.Y)/2, label(labelBracket, kit.Roomy, true))
		ug := gtx
		ug.Constraints = layout.Constraints{Max: image.Pt(fw, r.Dy())}
		tk.unit.Width = unit.Dp(float32(fw) / gtx.Metric.PxPerDp)
		put(inner-fw, y, func(layout.Context) layout.Dimensions { return tk.unit.Layout(ug, th) })
		y += dp(28) + dp(ticketRow)
	}

	// What the order is worth, and its commission; for the live account, in its dollars, with the margin it
	// takes and the funds there are for it (measurements 50.3).
	value, fee := s.ticketInfo()
	rows := [][2]string{{labelValue, amount(value)}, {labelFee, amount(fee)}}
	if !tk.replay {
		a := s.account()
		lev, margin, funds, ok := s.pmTicketMoney()
		trade := pmLabelTrade
		if lev != 1 {
			trade += " (" + strconv.FormatFloat(lev, 'f', -1, 64) + "x)"
		}
		if ok {
			rows = [][2]string{{trade, pmMoneyOf(&a, value)}, {pmLabelMargin, pmMoneyOf(&a, margin)}, {pmLabelFunds, pmMoneyOf(&a, funds)}, {labelFee, amount(fee)}}
			// The rate its dollars are counted at, and how old it is.
			if c := a.TermsFor(tk.symbol).Currency; c != "" {
				r, _ := a.RateOf(c)
				text := strconv.FormatFloat(r, 'f', 6, 64)
				if age := a.RateAge(c, s.cfg.Now().UnixMilli()); age >= 0 {
					text += " · " + paper.Age(age) + " ago"
				}
				rows = append(rows, [2]string{c + " rate", text})
			}
		} else {
			c := a.TermsFor(tk.symbol).Currency
			text := amount(value) + " " + c
			if c == paper.Unknown {
				text = amount(value) + " (symbol's currency)"
			}
			rows = [][2]string{{trade, text}, {pmLabelFunds, pmMoneyOf(&a, funds)}, {labelFee, amount(fee)}}
		}
	}
	for _, row := range rows {
		vs := th.Measure(gtx, row[1], kit.Roomy)
		put(0, y, label(row[0], kit.Roomy, true))
		y += put(inner-vs.X, y, label(row[1], kit.Roomy, false)).Size.Y + dp(6)
	}
	y += dp(ticketRow)

	if tk.refused != "" {
		y += put(0, y, func(gtx layout.Context) layout.Dimensions { return th.Wrapped(gtx, tk.refused, kit.Small, th.Down) }).Size.Y + dp(ticketRow)
	}

	// The button.
	tk.submit.Label, tk.submit.Disabled = s.submitLabel(), tk.sending
	bg := gtx
	bg.Constraints = layout.Exact(image.Pt(inner, 0))
	bg.Constraints.Min.Y, bg.Constraints.Max.Y = 0, r.Dy()
	put(0, y, func(layout.Context) layout.Dimensions { return tk.submit.Layout(bg, th) })
}
