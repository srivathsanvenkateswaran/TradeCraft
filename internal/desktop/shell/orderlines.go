package shell

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/paper"
)

// Positions and orders on the chart, as tradingview.com draws them (measurements 50.3, "The lines on the
// chart"; tradinglines.go has the colours and the dashes). Each chart draws those of its own symbol through
// the chart's price lines (owner "orders"): the position as a solid line at its entry price in its side's
// colour, a working order as a dashed line at its price that can be dragged, and a take profit or stop loss
// as a dotted one. Each has TradingView's box, the quantity in a filled cell and then the P&L or the order's
// name. A position's line has round buttons that close and reverse it, and an order's box an × that cancels
// it; each asks first (tradinglines.go) unless One-click trading is on. Settings › Trading says whether
// the lines show, what their boxes say and where they are.
//
// The lines are a chart's (slot): two charts of one symbol both draw them. A chart that replays draws the
// replay account's and not the live account's. A dropped line stays where it was dropped with a ✓ and a ↶
// beside its box, and nothing is sent until the ✓: then one Modify of the order's price. Meanwhile the
// ticket is the order's form, and a position's line has the ghost tabs its exits are dragged out of
// (trexits.go). With One-click
// trading the drop sends it. A drag is no undo entry: an order isn't the chart's (P until TradingView's
// undo is checked against it).

// orderLinesOwner is the chart's owner name of these lines.
const orderLinesOwner = "orders"

// The ids of the lines that aren't an order's.
const (
	positionLineID = "position"
	projectLineID  = "project" // the market order the open ticket would place
	orderLinePre   = "order:"
)

// orderLineID is the id of the line of the working order with the id.
func orderLineID(id string) string { return orderLinePre + id }

// projectDash is a projected order's dashes, in dp (P).
var projectDash = []float32{2, 3}

// orderLineState is what the shell keeps of the lines it gave the charts.
type orderLineState struct {
	of   map[uint64]lineKey
	set  map[uint64][]chart.PriceLine
	sets int // how often a chart was given lines
}

// lineKey is what a chart's lines are made of: they are made again when it changes, and a frame that
// changes nothing of it costs a comparison.
type lineKey struct {
	rev, replayRev uint64
	replay         bool
	symbol, theme  string
	last           float64
	book           paper.Price // the symbol's bid and ask, which value the position
	set            tradingValues
	// The open ticket, whose market order is projected.
	ticket, ticketReplay bool
	ticketSymbol, modify string
	ticketSide           paper.Side
	ticketTab            int
	ticketQty            string
	drag                 olDrag // an order's line that was dragged and waits for its ✓
	tr                   trKey  // the position's form and a tab that is dragged (trexits.go)
}

// slotAccount is the account whose positions and orders sl's chart shows: the replay account while the
// chart replays, else the live one.
func (s *Shell) slotAccount(sl *slot) (a *paper.Account, replay bool) {
	if s.rp.has && s.replaying(sl) {
		return s.replayAccount(), true
	}
	return &s.tradingOf().acct, false
}

// pct is a ratio as a signed percent.
func pct(ratio float64) string {
	text := strconv.FormatFloat(ratio*100, 'f', 2, 64)
	if strings.Trim(text, "-0.") == "" {
		return "0.00%"
	}
	if ratio > 0 {
		return "+" + text + "%"
	}
	return "−" + strings.TrimPrefix(text, "-") + "%"
}

// pnlText is a gain of qty units from entry to px in unit: "money" as money writes it, "ticks" of tick, or
// "percent".
func pnlText(unit string, entry, px, signedQty, tick float64, money func(float64) string) string {
	dir := 1.0
	if signedQty < 0 {
		dir = -1
	}
	switch unit {
	case "ticks":
		n := math.Round(dir * (px - entry) / tick)
		switch {
		case n > 0:
			return fmt.Sprintf("+%.0f ticks", n)
		case n < 0:
			return fmt.Sprintf("−%.0f ticks", -n)
		}
		return "0 ticks"
	case "percent":
		if entry == 0 {
			return pct(0)
		}
		return pct(dir * (px/entry - 1))
	}
	return money(signedQty * (px - entry))
}

// orderLines is the lines sl's chart draws: its symbol's position and working orders in the account it
// shows, as Settings › Trading has them.
func (s *Shell) orderLines(sl *slot) []chart.PriceLine {
	if !s.hasTrading() {
		return nil
	}
	set := s.tradingSettings()
	if !set.positions {
		return nil
	}
	a, replay := s.slotAccount(sl)
	sym := sl.shown.Symbol
	th := s.th
	last, hasLast := s.tradingPrice(sym)
	if replay {
		last, hasLast = s.replayPrice(sym)
	}
	tick := math.Pow(10, -float64(s.symbolDecimals(sym, last)))
	// Money on the live account is in its dollars, at the rate of the symbol's currency, as TradingView
	// writes it on the line ("0.8 | +112.27 USD"); without a rate, in the symbol's currency, said so. The
	// replay account's is the symbol's own.
	money := func(v float64) string { return gain(round8(a.InAccountOr(sym, v))) } // the replay's: at its point value
	if !replay {
		money = func(v float64) string {
			if conv, ok := a.InAccount(sym, v); ok {
				return pmGainOf(a, round8(conv))
			}
			return pmInCurrency(round8(v), a.TermsFor(sym).Currency)
		}
	}
	hover := set.controls != "always"
	line := func(id string, price float64, col color.NRGBA, head, label string) chart.PriceLine {
		return chart.PriceLine{ID: id, Price: price, Color: col, Head: head, Label: label, Close: true, CloseOnHover: hover,
			Short: !set.extended, Align: set.lineAlign()}
	}
	// A gain is written in the up colour and a loss in the down colour, as in the panel.
	gainOf := func(entry, px, signedQty float64) color.NRGBA { return gainColour(th, round8(signedQty*(px-entry))) }
	drag := s.olDragOn(replay)
	var lines []chart.PriceLine
	pos := a.Positions[sym]
	if pos.Qty != 0 {
		side, col := "Long", olBuy
		if pos.Qty < 0 {
			side, col = "Short", olSell
		}
		mark := last
		if m, ok := s.pmMark(sym, pos.Qty); ok && !replay {
			mark = m // a long at the bid, a short at the ask
		}
		l := line(positionLineID, pos.Avg, col, olQty(pos.Qty), side)
		if set.pnl && set.pnlPositionsOn && hasLast {
			l.Label, l.LabelColor = pnlText(set.pnlPositions, pos.Avg, mark, pos.Qty, tick, money), gainOf(pos.Avg, mark, pos.Qty)
		}
		// TradingView's × and ⇅ at the box's left, in place of an × in it.
		l.Close = false
		l.Buttons = []chart.LineButton{{Kind: "close", Glyph: chart.GlyphCross, OnHover: hover}}
		// A live position in a symbol the paper account doesn't trade can only be closed: a reverse would open
		// the other side, which the engine refuses.
		if set.reverse && (replay || paper.Tradable(sym)) {
			l.Buttons = append(l.Buttons, chart.LineButton{Kind: "reverse", Glyph: chart.GlyphReverse, OnHover: hover})
		}
		s.trPositionLine(&l, a, sym, replay)
		lines = append(lines, l)
		// An exit that the position's form has, or that is being dragged out of the line, and that is no order
		// yet: its line, where the form puts it.
		for _, k := range []string{trKindTP, trKindSL} {
			if _, has := trExitOrder(a, sym, k); has {
				continue
			}
			want, _ := s.trWants(sym, replay, k)
			if want == nil {
				continue
			}
			x := line(trExitLineID(k), *want, olStopLoss, qtyText(math.Abs(pos.Qty)), "SL")
			if k == trKindTP {
				x.Color, x.Label = olTakeProfit, "TP"
			}
			x.Draggable, x.Dash, x.Grip = true, olBracketDash, true
			if set.pnl && set.pnlBracketsOn {
				x.Label, x.LabelColor = pnlText(set.pnlBrackets, pos.Avg, *want, pos.Qty, tick, money), gainOf(pos.Avg, *want, pos.Qty)
			}
			lines = append(lines, x)
		}
	}
	for i := range a.Orders {
		o := &a.Orders[i]
		if o.Symbol != sym || o.Qty <= 0 || o.Price == nil {
			continue
		}
		price := *o.Price
		if o.Type == paper.StopLimit && o.StopPrice != nil {
			price = *o.StopPrice // the line is at the trigger
		}
		col := olBuy
		if o.Side == paper.Sell {
			col = olSell
		}
		// A line that was dragged is where it was dropped until its ✓ or ↶.
		if drag.on && drag.id == o.ID {
			price = drag.price
		}
		// A bracket of an entry that is dragged with Shift goes with it.
		if drag.on && drag.group && o.Parent == drag.id {
			for j := range a.Orders {
				if p := &a.Orders[j]; p.ID == drag.id && p.Price != nil {
					from := *p.Price
					if p.Type == paper.StopLimit && p.StopPrice != nil {
						from = *p.StopPrice
					}
					price = math.Round((price+drag.price-from)*1e10) / 1e10
				}
			}
		}
		// The position's exit is where its form puts it, and gone when the form has it off.
		for _, k := range []string{trKindTP, trKindSL} {
			if x, has := trExitOrder(a, sym, k); has && x.ID == o.ID {
				if want, over := s.trWants(sym, replay, k); over && want != nil {
					price = *want
				} else if over {
					price = math.NaN()
				}
			}
		}
		if math.IsNaN(price) {
			continue
		}
		l := line(orderLineID(o.ID), price, col, qtyText(o.Qty), orderSide(o.Side)+" "+strings.ToLower(orderTypeName(o.Type)))
		l.Draggable, l.Dash, l.TagOutline, l.Grip = true, olOrderDash, true, true
		if exit := o.Note == "take profit" || o.Note == "stop loss"; exit || o.IsBracket {
			l.Color, l.Label = olTakeProfit, "TP"
			if o.Note == "stop loss" {
				l.Color, l.Label = olStopLoss, "SL"
			}
			l.Dash, l.TagOutline = olBracketDash, false
			// What it gains or loses: from its waiting entry order's price, or, once that has filled or
			// for a market order's bracket, from the position's entry. An entry that was dragged counts
			// from where it was dropped, as TradingView's boxes follow the new entry.
			entry, signed, ok := pos.Avg, math.Copysign(o.Qty, pos.Qty), pos.Qty != 0
			for j := range a.Orders {
				if p := &a.Orders[j]; o.Parent != "" && p.ID == o.Parent && p.Price != nil {
					entry, signed, ok = *p.Price, p.Qty, true
					if drag.on && drag.id == p.ID && p.Type != paper.StopLimit {
						entry = drag.price
					}
					if p.Side == paper.Sell {
						signed = -p.Qty
					}
				}
			}
			if set.pnl && set.pnlBracketsOn && ok {
				l.Label, l.LabelColor = pnlText(set.pnlBrackets, entry, price, signed, tick, money), gainOf(entry, price, signed)
			}
		}
		if drag.on && drag.id == o.ID && !drag.live && !drag.sent {
			l.Close = false
			l.Buttons = []chart.LineButton{{Kind: "confirm", Glyph: chart.GlyphCheck}, {Kind: "discard", Glyph: chart.GlyphUndo}}
		}
		lines = append(lines, l)
	}
	// The market order the open ticket would place, at the last price.
	if tk := &s.tradingOf().ticket; set.project && tk.open && tk.modify == "" && !s.tradingOf().tr.pos.on && tk.symbol == sym && tk.replay == replay &&
		tk.orderType() == paper.Market && hasLast {
		col := olBuy
		if tk.side == paper.Sell {
			col = olSell
		}
		l := line(projectLineID, last, col, strings.TrimSpace(tk.qty.Text()), orderSide(tk.side)+" market")
		l.Close, l.Dash = false, projectDash
		lines = append(lines, l)
	}
	return lines
}

// orderLinesFrame gives each chart its lines when what they are made of has changed.
func (s *Shell) orderLinesFrame() {
	st := s.tradingOf()
	ls := &st.lines
	if ls.of == nil {
		ls.of, ls.set = map[uint64]lineKey{}, map[uint64][]chart.PriceLine{}
	}
	for id := range ls.of {
		if s.slotByID(id) == nil {
			delete(ls.of, id)
			delete(ls.set, id)
		}
	}
	s.olDragFrame()
	tk := &st.ticket
	for _, sl := range s.slots {
		_, replay := s.slotAccount(sl)
		last, _ := s.tradingPrice(sl.shown.Symbol)
		if replay {
			last, _ = s.replayPrice(sl.shown.Symbol)
		}
		of := lineKey{rev: st.rev, replayRev: st.replay.rev, replay: replay, symbol: sl.shown.Symbol, theme: s.th.Name, last: last,
			book: st.books[sl.shown.Symbol], set: s.tradingSettings(), ticket: tk.open, drag: st.ol.drag, tr: s.trLinesKey()}
		if tk.open {
			of.ticketReplay, of.ticketSymbol, of.modify = tk.replay, tk.symbol, tk.modify
			of.ticketSide, of.ticketTab, of.ticketQty = tk.side, tk.tabs.Selected, tk.qty.Text()
		}
		if was, ok := ls.of[sl.id]; ok && was == of {
			continue
		}
		lines := s.orderLines(sl)
		sl.chart.SetPriceLines(orderLinesOwner, lines)
		ls.of[sl.id], ls.set[sl.id] = of, lines
		ls.sets++
	}
}

// orderLineEvent does what one event of a price line of the chart the shell works on asks, when the line
// is an order's or the position's: a drop holds the order's line at the price until its ✓ sends it or its
// ↶ takes it back, the × closes the position or cancels the order and ⇅ reverses the position, each after
// its dialog, and a click on an order's line opens the ticket on it. With One-click trading nothing asks.
func (s *Shell) orderLineEvent(e chart.PriceLineEvent) {
	if e.Owner != orderLinesOwner || !s.hasTrading() || e.ID == projectLineID {
		return
	}
	sl := s.slot
	a, replay := s.slotAccount(sl)
	sym := sl.shown.Symbol
	// Either way the charts get their lines again: from the answer, or back where the order is.
	again := func(refused string) {
		clear(s.tradingOf().lines.of)
		if refused != "" {
			s.tradingOf().exec.rejected(s, refused, nil)
		}
	}
	if s.trLineEvent(e, a, sym, replay) {
		return
	}
	if e.ID == positionLineID {
		switch e.Kind {
		case "close":
			s.olAsk(olClose, sym, "", replay)
		case "reverse":
			s.olAsk(olReverse, sym, "", replay)
		}
		return
	}
	id, ok := strings.CutPrefix(e.ID, orderLinePre)
	if !ok {
		return
	}
	var o *paper.Order
	for i := range a.Orders {
		if a.Orders[i].ID == id {
			o = &a.Orders[i]
		}
	}
	if o == nil {
		return
	}
	st := s.tradingOf()
	send := func(price float64) {
		change := paper.Order{Price: &price}
		if o.Type == paper.StopLimit {
			change = paper.Order{StopPrice: &price}
		}
		// The line stays where it is until the answer: then the charts get the order's lines again.
		done := func(refused string) {
			if d := &st.ol.drag; d.id == id && d.replay == replay {
				*d = olDrag{}
			}
			again(refused)
		}
		if st.ol.drag.group {
			s.trMoveGroup(id, replay, price, done)
			return
		}
		if replay {
			s.replayModify(id, change, done)
			return
		}
		s.modifyOrder(id, change, done)
	}
	switch e.Kind {
	case "drag":
		// The brackets' boxes follow the entry while it moves, and with Shift the brackets themselves.
		group := e.Shift && trGroupOf(a, id)
		st.ol.drag = olDrag{on: true, live: true, id: id, replay: replay, price: e.Price, group: group}
		if !s.tradingSettings().oneClick {
			s.trFollow(*o, replay, e.Price, true) // an open ticket turns into the order's form
		}
	case "cancel":
		// The pointer was taken away mid-drag: the line is back at the order's price, and so are the boxes.
		if d := &st.ol.drag; d.live && d.id == id && d.replay == replay {
			*d = olDrag{}
			s.trDiscardOrder(id, replay)
		}
	case "drop":
		group := e.Shift && trGroupOf(a, id)
		if s.tradingSettings().oneClick {
			st.ol.drag = olDrag{on: true, sent: true, id: id, replay: replay, price: e.Price, group: group}
			send(e.Price)
			return
		}
		st.ol.drag = olDrag{on: true, id: id, replay: replay, price: e.Price, group: group}
		s.trFollow(*o, replay, e.Price, false)
		if !group && trGroupOf(a, id) {
			s.trHint()
		}
	case "confirm":
		if d := &st.ol.drag; d.on && d.id == id && d.replay == replay && !d.sent && !d.live {
			// One confirmation: the order's form in the ticket sends it when it shows, with what else it has.
			if s.trConfirmOrder(id, replay) {
				return
			}
			d.sent = true
			send(d.price)
		}
	case "discard":
		s.trDiscardOrder(id, replay)
	case "close":
		s.olAsk(olCancel, o.Symbol, id, replay)
	case "click":
		s.openTicketOn(*o, replay)
	}
}
