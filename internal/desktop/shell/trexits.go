package shell

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
)

// What tradingview.com does with a position's exits and a dragged order (measurements 50.3 and 51), built on
// the lines (orderlines.go) and the ticket (orderticket.go):
//
// A position's line has two ghost tabs, TP over its box and SL under it, for the exit it doesn't have yet.
// One that is dragged out leaves a line where it is dropped, and the ticket turns into the position's form:
// the position ("Long 0.01 @ 47,183.01"), its take profit and stop loss with a switch each, Confirm and
// Discard. The line's ✓ and ↶ are the same two. Confirm sends one SetExits (TradingView's modify_position)
// with both levels. A level the price has reached is refused by the engine's own check, in TradingView's
// words, before anything is sent. With One-click trading the drop sends it.
//
// An order's line that is dragged turns the ticket into that order's form ("BTCUSDT, order o1", "Buy Limit 1
// @ 45,791.65"), with the dropped price in its field. The form's Confirm and the line's ✓ are one
// confirmation: one Modify. Its Discard and the line's ↶ put both back. A price typed in the form moves the
// line, and a drag of the line fills the form.
//
// Shift held while an entry with brackets is dragged moves the whole group.

// The ids of the lines of exits that aren't orders yet, and the tabs' kinds.
const (
	trKindTP   = "tp"
	trKindSL   = "sl"
	trExitLine = "exit:"
)

// The forms' names, TradingView's; trShiftHint is its hint.
const (
	trConfirmLabel = "Confirm"
	trDiscardLabel = "Discard"
	trEditPosition = "Edit position"
	trShiftHint    = "Hold the Shift key to drag the entire group"
	trUnitsStock   = "Shares"
	trAddLevel     = "Add level"
)

// trState is what a shell keeps of the forms.
type trState struct {
	pos    trPosForm
	ghost  trGhost
	snap   trSnap
	hinted bool // the Shift hint was said once
}

// trGhost is a tab that the pointer is dragging out of a position's line.
type trGhost struct {
	on           bool
	kind, symbol string
	replay       bool
	price        float64
}

// trPosForm is the ticket as a position's form.
type trPosForm struct {
	on               bool
	symbol           string
	replay           bool
	held             float64 // the position, signed, when the form opened
	tpOn, slOn       kit.Switch
	tp, sl           kit.TextField
	confirm, discard kit.Area
	sending          bool
	refused          string
}

// trSnap is the ticket as it was before a form took its place.
type trSnap struct {
	has, open, replay, stopLimit, tpOn, slOn, placed bool
	symbol                                           string
	side                                             paper.Side
	slotID                                           uint64
	tab, unit, force                                 int
	qty, price, stop, tp, sl                         string
}

// trKey is what of the forms the chart's lines are made of.
type trKey struct {
	on, replay, tpOn, slOn, sending bool
	symbol, tp, sl                  string
	ghost                           trGhost
}

// trLinesKey is the forms' part of a chart's lineKey.
func (s *Shell) trLinesKey() trKey {
	st := &s.tradingOf().tr
	f := &st.pos
	k := trKey{ghost: st.ghost}
	if f.on {
		k.on, k.replay, k.symbol, k.sending = true, f.replay, f.symbol, f.sending
		k.tpOn, k.slOn, k.tp, k.sl = f.tpOn.On, f.slOn.On, f.tp.Text(), f.sl.Text()
	}
	return k
}

// trExitSetter and trGroupMover are a TradingData that sets a position's exits and moves an order's group.
// The frame's interface has no methods for them, so the shell asks whether the binary's account has them.
type trExitSetter interface {
	SetExits(ctx context.Context, symbol string, x paper.Bracket) (paper.Account, error)
}

type trGroupMover interface {
	MoveGroup(ctx context.Context, id string, price float64) (paper.Account, error)
}

// trUnitsLabel is the name of the ticket's quantity: TradingView's "Shares" for a stock, "Units" otherwise.
func trUnitsLabel(symbol string) string {
	if paper.Stock(symbol) {
		return trUnitsStock
	}
	return labelQty
}

// trQuote is symbol's price for the account a form is on: the replay's last, or the live quote.
func (s *Shell) trQuote(symbol string, replay bool) paper.Price {
	if replay {
		last, _ := s.replayPrice(symbol)
		return paper.Price{Last: last}
	}
	px, _ := s.pmQuote(symbol)
	return px
}

// trExitOrder is the working take profit (kind tp) or stop loss of symbol's position in a, as the engine
// reads them (paper.Account.Exits).
func trExitOrder(a *paper.Account, symbol, kind string) (paper.Order, bool) {
	typ := paper.Stop
	if kind == trKindTP {
		typ = paper.Limit
	}
	pos := a.Positions[symbol].Qty
	if pos == 0 {
		return paper.Order{}, false
	}
	for _, o := range a.Orders {
		// An order on the side that opens is never an exit, whatever its note says.
		if (o.Side == paper.Sell) != (pos > 0) {
			continue
		}
		if o.Symbol == symbol && o.Type == typ && o.Price != nil && (o.IsBracket || o.Note == "take profit" || o.Note == "stop loss") && !a.Waiting(o.ID) {
			return o, true
		}
	}
	return paper.Order{}, false
}

// trSetExits sends one change of symbol's position's exits: the live account's SetExits, or the replay's.
func (s *Shell) trSetExits(symbol string, replay bool, x paper.Bracket, done func(refused string)) {
	if replay {
		s.replayChange(symbol, done, func(a *paper.Account, last float64, at int64) ([]paper.Execution, error) {
			return nil, a.SetExitsAt(symbol, x, paper.Price{Last: last}, at)
		})
		return
	}
	s.tradingCall(func(ctx context.Context, d TradingData) (paper.Account, error) {
		set, ok := d.(trExitSetter)
		if !ok {
			return paper.Account{}, errors.New("this account can't set a position's take profit and stop loss")
		}
		return set.SetExits(ctx, symbol, x)
	}, done)
}

// trMoveGroup sends one move of an order with its waiting brackets.
func (s *Shell) trMoveGroup(id string, replay bool, price float64, done func(refused string)) {
	if replay {
		s.replayChange(s.replayOrderSymbol(id), done, func(a *paper.Account, last float64, at int64) ([]paper.Execution, error) {
			if err := a.MoveGroupAt(id, price, at); err != nil {
				return nil, err
			}
			return a.Marketable(id, last, at, series.Freshness{}), nil
		})
		return
	}
	s.tradingCall(func(ctx context.Context, d TradingData) (paper.Account, error) {
		mv, ok := d.(trGroupMover)
		if !ok {
			return paper.Account{}, errors.New("this account can't move an order's group")
		}
		return mv.MoveGroup(ctx, id, price)
	}, done)
}

// ---------- the ticket before a form ----------

// trInForm is whether the ticket shows a form: a position's, or a working order's.
func (s *Shell) trInForm() bool {
	st := s.tradingOf()
	return st.ticket.open && (st.tr.pos.on || st.ticket.modify != "")
}

// trSnapshot is what the ticket is to go back to after a form: what it was before the first form took its
// place.
func (s *Shell) trSnapshot() trSnap {
	st := s.tradingOf()
	if s.trInForm() && st.tr.snap.has {
		return st.tr.snap
	}
	tk := &st.ticket
	if !tk.open || s.trInForm() {
		return trSnap{has: true}
	}
	return trSnap{has: true, open: true, replay: tk.replay, stopLimit: tk.stopLimit, tpOn: tk.tpOn.On, slOn: tk.slOn.On, placed: tk.placed,
		symbol: tk.symbol, side: tk.side, slotID: tk.slotID, tab: tk.tabs.Selected, unit: tk.unit.Value, force: tk.force.Value,
		qty: tk.qty.Text(), price: tk.price.Text(), stop: tk.stop.Text(), tp: tk.tp.Text(), sl: tk.sl.Text()}
}

// trRestore ends a form: the ticket is what it was before it, or closed when it wasn't open.
func (s *Shell) trRestore() {
	st := s.tradingOf()
	snap := st.tr.snap
	st.tr.snap, st.tr.pos.on = trSnap{}, false
	tk := &st.ticket
	if !snap.has || !snap.open {
		s.closeTicket()
		return
	}
	tk.open, tk.symbol, tk.side, tk.modify, tk.was = true, snap.symbol, snap.side, "", paper.Order{}
	tk.replay, tk.slotID, tk.stopLimit, tk.placed = snap.replay, snap.slotID, snap.stopLimit, snap.placed
	tk.sending, tk.refused, tk.cid, tk.cidOf = false, "", "", ""
	tk.seq++
	tk.tabs.Selected, tk.unit.Value, tk.force.Value = snap.tab, snap.unit, snap.force
	tk.tpOn.On, tk.slOn.On = snap.tpOn, snap.slOn
	tk.qty.SetText(snap.qty)
	tk.price.SetText(snap.price)
	tk.stop.SetText(snap.stop)
	tk.tp.SetText(snap.tp)
	tk.sl.SetText(snap.sl)
	s.cfg.Wake()
}

// ---------- the position's form ----------

// trOpenPosition turns the ticket into the form of symbol's position, with the exits it has.
func (s *Shell) trOpenPosition(symbol string, replay bool) bool {
	st := s.tradingOf()
	a := s.olAccount(replay)
	pos := a.Positions[symbol]
	if pos.Qty == 0 {
		return false
	}
	f := &st.tr.pos
	if f.on && st.ticket.open && f.symbol == symbol && f.replay == replay {
		return true
	}
	slotID := uint64(0)
	if replay {
		sl := s.slot
		if sl == nil || !s.hasSlot(sl) || sl.shown.Symbol != symbol || !s.replaying(sl) {
			sl = s.replayFeeder(symbol)
		}
		if sl == nil {
			return false
		}
		slotID = sl.id
	}
	snap := s.trSnapshot()
	tk := &st.ticket
	tk.init()
	tk.open, tk.symbol, tk.modify, tk.was, tk.replay, tk.slotID = true, symbol, "", paper.Order{}, replay, slotID
	tk.sending, tk.refused, tk.placed = false, "", false
	tk.seq++
	st.tr.snap = snap
	if f.tp.Numeric == false {
		f.tp.Numeric, f.sl.Numeric = true, true
		f.tpOn, f.slOn = kit.Switch{Label: labelTP}, kit.Switch{Label: labelSL}
	}
	f.on, f.symbol, f.replay, f.held, f.sending, f.refused = true, symbol, replay, pos.Qty, false, ""
	tp, sl := a.Exits(symbol)
	for _, e := range []struct {
		have       *float64
		on         *kit.Switch
		field      *kit.TextField
		takeProfit bool
	}{{tp, &f.tpOn, &f.tp, true}, {sl, &f.slOn, &f.sl, false}} {
		e.on.On = e.have != nil
		if e.have != nil {
			e.field.SetText(s.priceText(symbol, *e.have))
		} else {
			e.field.SetText(s.priceText(symbol, s.trExitDefault(symbol, pos, e.takeProfit)))
		}
	}
	s.cfg.Wake()
	return true
}

// trExitDefault is where an exit that is switched on starts: TradingView's 75 ticks from the entry for a
// take profit and 25 for a stop loss.
func (s *Shell) trExitDefault(symbol string, pos paper.Position, takeProfit bool) float64 {
	side, ticks := paper.Buy, float64(tkStopLossTicks)
	if pos.Qty < 0 {
		side = paper.Sell
	}
	if takeProfit {
		ticks = tkTakeProfitTicks
	}
	tick := math.Pow(10, -float64(s.symbolDecimals(symbol, pos.Avg)))
	return bracketPrice(pos.Avg, side, takeProfit, ticks, unitTicks, tick, math.Abs(pos.Qty))
}

// trFormExits is the exits as the form has them, or what is missing in it.
func (s *Shell) trFormExits() (paper.Bracket, error) {
	f := &s.tradingOf().tr.pos
	var x paper.Bracket
	for _, e := range []struct {
		on    *kit.Switch
		field *kit.TextField
		to    **float64
		name  string
	}{{&f.tpOn, &f.tp, &x.TakeProfit, "take profit"}, {&f.slOn, &f.sl, &x.StopLoss, "stop loss"}} {
		if !e.on.On {
			continue
		}
		v, ok := ticketNumber(e.field)
		if !ok || !(v > 0) {
			return x, errors.New("Enter the " + e.name + ", or switch it off")
		}
		*e.to = &v
	}
	return x, nil
}

// trFormCheck is why the form's exits can't be sent, "" when they can: what is missing in it, or the engine's
// refusal of a level the price has reached (paper.Account.CheckExits).
func (s *Shell) trFormCheck() string {
	f := &s.tradingOf().tr.pos
	x, err := s.trFormExits()
	if err != nil {
		return err.Error()
	}
	if err := s.olAccount(f.replay).CheckExits(f.symbol, x, s.trQuote(f.symbol, f.replay)); err != nil {
		return refusal(err)
	}
	return ""
}

// trFormDirty is whether the form's exits are other than the position's.
func (s *Shell) trFormDirty() bool {
	f := &s.tradingOf().tr.pos
	x, err := s.trFormExits()
	if err != nil {
		return true
	}
	a := s.olAccount(f.replay)
	tp, sl := a.Exits(f.symbol)
	same := func(a, b *float64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	if !same(x.TakeProfit, tp) || !same(x.StopLoss, sl) {
		return true
	}
	// A position with several exits of a kind, or one that isn't its size, gets one for all of it on Confirm.
	held, kinds := math.Abs(a.Positions[f.symbol].Qty), map[paper.OrderType]int{}
	for _, o := range a.Orders {
		if o.Symbol == f.symbol && (o.Side == paper.Sell) == (a.Positions[f.symbol].Qty > 0) && o.Price != nil && (o.IsBracket || o.Note == "take profit" || o.Note == "stop loss") && !a.Waiting(o.ID) {
			if kinds[o.Type]++; kinds[o.Type] > 1 || o.Qty != held {
				return true
			}
		}
	}
	return false
}

// trConfirmPosition is the form's Confirm and the position's line's ✓: one SetExits with both levels.
func (s *Shell) trConfirmPosition() {
	f := &s.tradingOf().tr.pos
	if !f.on || f.sending {
		return
	}
	if text := s.trFormCheck(); text != "" {
		f.refused = text
		return
	}
	if !s.trFormDirty() {
		s.trRestore()
		return
	}
	x, _ := s.trFormExits()
	symbol, replay := f.symbol, f.replay
	f.sending, f.refused = true, ""
	s.trSetExits(symbol, replay, x, func(refused string) {
		clear(s.tradingOf().lines.of)
		if !f.on || f.symbol != symbol || f.replay != replay {
			if refused != "" {
				s.host.Toast(refused, kit.Failure)
			}
			return
		}
		f.sending, f.refused = false, refused
		if refused == "" {
			s.trRestore()
		}
	})
}

// trSetFormExit puts price into the form's take profit or stop loss and switches it on.
func (s *Shell) trSetFormExit(kind string, price float64) {
	f := &s.tradingOf().tr.pos
	on, field := &f.slOn, &f.sl
	if kind == trKindTP {
		on, field = &f.tpOn, &f.tp
	}
	on.On, f.refused = true, ""
	field.SetText(s.priceText(f.symbol, price))
}

// trFrame keeps the forms in step with the account and the lines, before the lines are made: a position's
// form goes when its position changed, an order's when its order went, and the price in an order's form is
// where its line is.
func (s *Shell) trFrame() {
	st := s.tradingOf()
	tk := &st.ticket
	if f := &st.tr.pos; f.on {
		switch pos := s.olAccount(f.replay).Positions[f.symbol]; {
		case !tk.open:
			f.on = false
		case pos.Qty != f.held && !f.sending:
			s.trRestore()
			s.host.Toast("The position in "+ticker(f.symbol)+" changed: nothing was sent", kit.Failure)
		}
		return
	}
	if !tk.open || tk.modify == "" || tk.sending {
		return
	}
	o, ok := s.olOrder(tk.modify, tk.replay)
	if !ok {
		s.trRestore() // it filled or was cancelled
		return
	}
	field, cur := &tk.price, o.Price
	if o.Type == paper.StopLimit {
		field, cur = &tk.stop, o.StopPrice
	}
	v, isNum := ticketNumber(field)
	d := &st.ol.drag
	mine := d.on && d.id == o.ID && d.replay == tk.replay
	switch {
	case mine && (d.live || d.sent):
		// The pointer has the line, or the change is out.
	case isNum && v > 0 && !s.trSamePrice(o.Symbol, field, cur):
		*d = olDrag{on: true, id: o.ID, replay: tk.replay, price: v, group: mine && d.group}
	case mine:
		*d = olDrag{} // the field is back at the order's price
	}
}

// trSamePrice is whether field has the price cur: the number, or cur as the field writes it, which has no
// more decimals than the chart shows. An order at a finer price isn't moved by being opened.
func (s *Shell) trSamePrice(symbol string, field *kit.TextField, cur *float64) bool {
	if cur == nil {
		return false
	}
	v, ok := ticketNumber(field)
	return ok && v == *cur || strings.TrimSpace(field.Text()) == s.priceText(symbol, *cur)
}

// trFollow turns the ticket into the form of the order whose line is dragged, with price in its field. A
// closed ticket opens when the line is dropped (live is false), not under the pointer while it drags.
func (s *Shell) trFollow(o paper.Order, replay bool, price float64, live bool) {
	tk := &s.tradingOf().ticket
	on := tk.open && tk.modify == o.ID && tk.replay == replay && !s.tradingOf().tr.pos.on
	if !on {
		if live && !tk.open {
			return
		}
		s.openTicketOn(o, replay)
		if !tk.open || tk.modify != o.ID {
			return
		}
	}
	field := &tk.price
	if o.Type == paper.StopLimit {
		field = &tk.stop
	}
	field.SetText(s.priceText(o.Symbol, price))
	tk.refused = ""
}

// trDiscardOrder is the order form's Discard and its line's ↶: the line is back at the order's price and the
// ticket what it was. Nothing is sent.
func (s *Shell) trDiscardOrder(id string, replay bool) {
	st := s.tradingOf()
	if d := &st.ol.drag; d.id == id && d.replay == replay && !d.sent {
		*d = olDrag{}
	}
	if tk := &st.ticket; tk.open && tk.modify == id && tk.replay == replay && !tk.sending {
		s.trRestore()
	}
	clear(st.lines.of)
}

// trConfirmOrder is the line's ✓ for an order whose form the ticket shows: the form's Confirm. It says
// whether the ticket took it.
func (s *Shell) trConfirmOrder(id string, replay bool) bool {
	st := s.tradingOf()
	tk := &st.ticket
	if !tk.open || tk.modify != id || tk.replay != replay || st.tr.pos.on {
		return false
	}
	s.submitTicket()
	return true
}

// trModifySent marks the order's dragged line as out, so that it shows no ✓ until the answer.
func (s *Shell) trModifySent(id string, replay bool) {
	if d := &s.tradingOf().ol.drag; d.on && d.id == id && d.replay == replay {
		d.sent, d.live = true, false
	}
}

// trModifyAnswered takes the answer to an order form's Confirm: the line is the order's again. After a
// refusal the form stays, with the engine's words and the order's own price back in its field.
func (s *Shell) trModifyAnswered(id string, replay bool, refused string) {
	st := s.tradingOf()
	if d := &st.ol.drag; d.id == id && d.replay == replay {
		*d = olDrag{}
	}
	if tk := &st.ticket; refused != "" && tk.open && tk.modify == id && tk.replay == replay {
		if o, ok := s.olOrder(id, replay); ok {
			if o.Type == paper.StopLimit && o.StopPrice != nil {
				tk.stop.SetText(s.priceText(o.Symbol, *o.StopPrice))
			} else if o.Price != nil {
				tk.price.SetText(s.priceText(o.Symbol, *o.Price))
			}
		}
	}
	clear(st.lines.of)
}

// trGroupOf is whether the order with the id has brackets that wait for it in a: a group.
func trGroupOf(a *paper.Account, id string) bool {
	tp, sl := a.BracketsOf(id)
	return tp != nil || sl != nil
}

// trHint says TradingView's hint once, after an entry with brackets was dropped without the Shift key.
func (s *Shell) trHint() {
	if st := &s.tradingOf().tr; !st.hinted {
		st.hinted = true
		s.host.Toast(trShiftHint, kit.Info)
	}
}

// ---------- the lines ----------

// trExitLineID is the id of the line of an exit that the form has and the position doesn't.
func trExitLineID(kind string) string { return trExitLine + kind }

// trWants is, for a chart of symbol on the account, where the forms put the position's take profit and stop
// loss: over is whether they say at all (the form is on, or the tab is being dragged), and want the price,
// nil for none.
func (s *Shell) trWants(symbol string, replay bool, kind string) (want *float64, over bool) {
	st := &s.tradingOf().tr
	if g := st.ghost; g.on && g.symbol == symbol && g.replay == replay && g.kind == kind {
		p := g.price
		return &p, true
	}
	f := &st.pos
	if !f.on || f.symbol != symbol || f.replay != replay {
		return nil, false
	}
	on, field := &f.slOn, &f.sl
	if kind == trKindTP {
		on, field = &f.tpOn, &f.tp
	}
	if v, ok := ticketNumber(field); on.On && ok && v > 0 {
		return &v, true
	}
	return nil, true
}

// trPositionLine gives a position's line its ghost tabs, for the exits it has neither as an order nor in the
// form, and, while the form has something to send, the ✓ and the ↶ in place of its buttons.
func (s *Shell) trPositionLine(l *chart.PriceLine, a *paper.Account, symbol string, replay bool) {
	for _, t := range []chart.LineTab{{Kind: trKindTP, Label: "TP", Above: true}, {Kind: trKindSL, Label: "SL"}} {
		if _, has := trExitOrder(a, symbol, t.Kind); has {
			continue
		}
		if want, _ := s.trWants(symbol, replay, t.Kind); want != nil {
			continue
		}
		l.Tabs = append(l.Tabs, t)
	}
	if f := &s.tradingOf().tr.pos; f.on && f.symbol == symbol && f.replay == replay && !f.sending && s.trFormDirty() {
		l.Buttons = []chart.LineButton{{Kind: "confirm", Glyph: chart.GlyphCheck}, {Kind: "discard", Glyph: chart.GlyphUndo}}
	}
}

// trLineEvent does what an event of a chart's line asks of the forms, and says whether it was theirs.
func (s *Shell) trLineEvent(e chart.PriceLineEvent, a *paper.Account, symbol string, replay bool) bool {
	st := s.tradingOf()
	f := &st.tr.pos
	formOn := f.on && f.symbol == symbol && f.replay == replay
	again := func() { clear(st.lines.of) }
	switch {
	case e.ID == positionLineID && e.Part != "":
		switch e.Kind {
		case "drag":
			st.tr.ghost = trGhost{on: true, kind: e.Part, symbol: symbol, replay: replay, price: e.Price}
		case "cancel":
			st.tr.ghost = trGhost{}
		case "drop":
			st.tr.ghost = trGhost{}
			if s.tradingSettings().oneClick {
				var x paper.Bracket
				x.TakeProfit, x.StopLoss = a.Exits(symbol)
				p := e.Price
				if e.Part == trKindTP {
					x.TakeProfit = &p
				} else {
					x.StopLoss = &p
				}
				s.trSetExits(symbol, replay, x, func(refused string) {
					again()
					if refused != "" {
						st.exec.rejected(s, refused, nil)
					}
				})
				return true
			}
			if s.trOpenPosition(symbol, replay) {
				s.trSetFormExit(e.Part, e.Price)
			}
		}
		again()
		return true
	case e.ID == positionLineID && formOn && e.Kind == "confirm":
		s.trConfirmPosition()
		again()
		return true
	case e.ID == positionLineID && formOn && e.Kind == "discard":
		s.trRestore()
		again()
		return true
	}
	if !formOn {
		return false
	}
	// A line of an exit, the form's own or the position's order: a drag fills the form, and the × of one that
	// is no order yet switches it off.
	kind, own := strings.CutPrefix(e.ID, trExitLine)
	if !own {
		id, _ := strings.CutPrefix(e.ID, orderLinePre)
		for _, k := range []string{trKindTP, trKindSL} {
			if o, has := trExitOrder(a, symbol, k); has && o.ID == id {
				kind = k
			}
		}
		if kind == "" {
			return false
		}
	}
	switch e.Kind {
	case "drag", "drop":
		s.trSetFormExit(kind, e.Price)
	case "close":
		if !own {
			return false // an order's ×: Cancel order, which asks
		}
		if kind == trKindTP {
			f.tpOn.On = false
		} else {
			f.slOn.On = false
		}
	case "cancel", "click":
	default:
		return false
	}
	again()
	return true
}

// ---------- drawing the forms ----------

// trFormButtons draws Confirm over Discard from y in the ticket, TradingView's 282 × 40 with 8 between, and
// returns the y under them. Confirm is grey while off.
func (s *Shell) trFormButtons(gtx layout.Context, pad, inner, y int, confirm, discard *kit.Area, off bool) int {
	th, dp := s.th, gtx.Dp
	h := dp(40)
	for i, b := range []struct {
		a     *kit.Area
		label string
	}{{confirm, trConfirmLabel}, {discard, trDiscardLabel}} {
		r := image.Rect(pad, y, pad+inner, y+h)
		b.a.Label, b.a.Disabled = b.label, i == 0 && off
		at := op.Offset(r.Min).Push(gtx.Ops)
		box := image.Rectangle{Max: r.Size()}
		ink := th.Text
		switch {
		case i == 0 && off:
			kit.Fill(gtx, box, dp(8), th.DisabledBg)
			ink = th.DisabledText
		case i == 0:
			fill := buySellBuy
			if b.a.Pressed() {
				fill = tkTint(fill, color.NRGBA{A: 255}, 0.8)
			} else if b.a.Hovered() {
				fill = tkTint(fill, color.NRGBA{A: 255}, 0.9)
			}
			kit.Fill(gtx, box, dp(8), fill)
			ink = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		default:
			if b.a.Hovered() {
				kit.Fill(gtx, box, dp(8), th.Hover)
			}
			kit.Border(gtx, box, dp(8), th.Border)
		}
		ts := th.Measure(gtx, b.label, kit.Large)
		g := gtx
		g.Constraints = layout.Constraints{Max: r.Size()}
		tkText(g, th, (r.Dx()-ts.X)/2, (r.Dy()-ts.Y)/2, b.label, kit.Large, ink)
		b.a.Layout(gtx, th, r.Size(), 8)
		at.Pop()
		y += h + dp(8)
	}
	return y - dp(8)
}

// trFormHead draws a form's head in the ticket: the title, the line under it that says what the form is of,
// the close button and a line across; and returns its height.
func (s *Shell) trFormHead(gtx layout.Context, pad, inner int, title, sub string) int {
	tk, th, dp := &s.tradingOf().ticket, s.th, gtx.Dp
	m := op.Record(gtx.Ops)
	cd := tk.closeBtn.Layout(gtx, th)
	closeDrawn := m.Stop()
	row := dp(ticketHead)
	at := op.Offset(image.Pt(pad+inner-cd.Size.X, (row-cd.Size.Y)/2)).Push(gtx.Ops)
	closeDrawn.Add(gtx.Ops)
	at.Pop()
	ts := th.Measure(gtx, title, kit.Heavy)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(max(0, inner-cd.Size.X-dp(8)), row)}
	at = op.Offset(image.Pt(pad, (row-ts.Y)/2)).Push(gtx.Ops)
	th.Label(g, title, kit.Heavy, th.Text)
	at.Pop()
	y := row - dp(6)
	g.Constraints = layout.Constraints{Max: image.Pt(inner, row)}
	at = op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
	y += th.Label(g, sub, kit.Body, th.Muted).Size.Y + dp(10)
	at.Pop()
	kit.Fill(gtx, image.Rect(0, y, 2*pad+inner, y+max(1, dp(1))), 0, th.Border)
	return y + max(1, dp(1))
}

// trPositionWords is a position as TradingView's form writes it: "Long 0.01 @ 47,183.01".
func (s *Shell) trPositionWords(symbol string, pos paper.Position) string {
	side := "Long"
	if pos.Qty < 0 {
		side = "Short"
	}
	return side + " " + qtyText(math.Abs(pos.Qty)) + " @ " + s.priceLabel(symbol, pos.Avg)
}

// trOrderWords is a working order as TradingView's form writes it: "Buy Limit 1 @ 45,791.65".
func (s *Shell) trOrderWords(o paper.Order) string {
	text := orderSide(o.Side) + " " + tkOrderType(o) + " " + qtyText(o.Qty)
	p := o.Price
	if o.Type == paper.StopLimit && o.StopPrice != nil {
		p = o.StopPrice
	}
	if p != nil {
		text += " @ " + s.priceLabel(o.Symbol, *p)
	}
	return text
}

// trExitTicks is how far an exit at p is from a position's entry, in ticks on the side it is meant for, as
// TradingView writes beside the field: "6299 ticks", and "−8301 ticks" on the wrong side.
func trExitTicks(pos paper.Position, takeProfit bool, p, tick float64) string {
	dir := 1.0
	if (pos.Qty < 0) == takeProfit {
		dir = -1
	}
	n := int(math.Round(dir * (p - pos.Avg) / tick))
	if n < 0 {
		return "−" + strconv.Itoa(-n) + " ticks"
	}
	return strconv.Itoa(n) + " ticks"
}

// trLayoutPosition draws the position's form in the ticket's room r.
func (s *Shell) trLayoutPosition(gtx layout.Context, r image.Rectangle) {
	st := s.tradingOf()
	tk, f, th, dp := &st.ticket, &st.tr.pos, s.th, gtx.Dp
	a := s.olAccount(f.replay)
	pos := a.Positions[f.symbol]

	touched := false
	for _, sw := range []struct {
		on         *kit.Switch
		field      *kit.TextField
		takeProfit bool
	}{{&f.tpOn, &f.tp, true}, {&f.slOn, &f.sl, false}} {
		if sw.on.Changed(gtx) {
			touched = true
			if sw.on.On && strings.TrimSpace(sw.field.Text()) == "" {
				sw.field.SetText(s.priceText(f.symbol, s.trExitDefault(f.symbol, pos, sw.takeProfit)))
			}
		}
		if sw.field.Changed(gtx) {
			touched = true
		}
	}
	confirm := false
	for f.confirm.Clicked(gtx) {
		confirm = true
	}
	for _, field := range []*kit.TextField{&f.tp, &f.sl} {
		if _, ok := field.Submitted(gtx); ok {
			confirm = true
		}
		if field.Escaped(gtx) {
			s.trRestore()
		}
	}
	for f.discard.Clicked(gtx) {
		s.trRestore()
	}
	for tk.closeBtn.Clicked(gtx) {
		s.closeTicket()
	}
	if touched {
		f.refused = ""
		clear(st.lines.of)
	}
	if confirm {
		s.trConfirmPosition()
		clear(st.lines.of)
	}
	if !f.on || !tk.open {
		gtx.Execute(op.InvalidateCmd{})
		return
	}

	area := op.Offset(r.Min).Push(gtx.Ops)
	defer area.Pop()
	gtx.Constraints = layout.Constraints{Max: r.Size()}
	pad := dp(ticketPad)
	inner := r.Dx() - 2*pad
	line := th.Measure(gtx, "0", kit.Body).Y
	y := s.trFormHead(gtx, pad, inner, ticker(f.symbol), s.trPositionWords(f.symbol, pos)) + dp(ticketRow)

	us := th.Measure(gtx, tkLabelExits, kit.Heavy)
	tkText(gtx, th, pad, y, tkLabelExits, kit.Heavy, th.Text)
	y += us.Y + dp(ticketRow)
	tick := math.Pow(10, -float64(s.symbolDecimals(f.symbol, pos.Avg)))
	put := func(x, yy, width int, w layout.Widget) layout.Dimensions {
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(width, r.Dy())}
		at := op.Offset(image.Pt(pad+x, yy)).Push(gtx.Ops)
		d := w(g)
		at.Pop()
		return d
	}
	for _, b := range []struct {
		name       string
		on         *kit.Switch
		field      *kit.TextField
		takeProfit bool
	}{{labelTP, &f.tpOn, &f.tp, true}, {labelSL, &f.slOn, &f.sl, false}} {
		tkText(gtx, th, pad, y, b.name, kit.Body, th.Text)
		if p, ok := ticketNumber(b.field); ok && p > 0 && b.on.On {
			tkTextRight(gtx, th, pad+inner, y, trExitTicks(pos, b.takeProfit, p, tick), kit.Body, th.Muted)
		}
		y += line + dp(tkLabelGap)
		sw := dp(tkSwitchW)
		d := put(sw, y, inner-sw, func(gtx layout.Context) layout.Dimensions {
			if !b.on.On {
				gtx = gtx.Disabled()
			}
			return b.field.Layout(gtx, th, &s.focus)
		})
		put(0, y+(d.Size.Y-dp(20))/2, sw, func(gtx layout.Context) layout.Dimensions { return b.on.Layout(gtx, th) })
		y += d.Size.Y + dp(ticketRow)
	}

	// The grey box: what the position cost, with its leverage.
	v := a.ValueOf(f.symbol, pos.Avg)
	bp := dp(tkBoxPad)
	kit.Fill(gtx, image.Rect(pad, y, pad+inner, y+2*bp+line), dp(6), th.Panel2)
	tkText(gtx, th, pad+bp, y+bp, tkTradeLabel(v.Leverage), kit.Body, th.Muted)
	x := pad + inner - bp
	if v.OK && !f.replay {
		code := pmCurrencyOf(a)
		cs := th.Measure(gtx, code, kit.Tiny)
		tkText(gtx, th, x-cs.X, y+bp+line-cs.Y-dp(1), code, kit.Tiny, th.Muted)
		x -= cs.X + dp(4)
	}
	tkTextRight(gtx, th, x, y+bp, amount(round8(v.Trade)), kit.Body, th.Text)
	y += 2*bp + line + dp(ticketRow)

	// Why it can't be sent: the engine's own check, before anything is.
	why := f.refused
	if check := s.trFormCheck(); check != "" {
		why = check
	}
	if why != "" {
		y += put(0, y, inner, func(gtx layout.Context) layout.Dimensions { return th.Wrapped(gtx, why, kit.Small, th.Down) }).Size.Y + dp(ticketRow)
	}
	s.trFormButtons(gtx, pad, inner, y+dp(4), &f.confirm, &f.discard, f.sending || s.trFormCheck() != "")
}
