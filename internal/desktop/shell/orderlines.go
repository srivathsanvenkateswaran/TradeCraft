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

// Positions and orders on the chart. Each chart draws those of its own symbol through the chart's price
// lines (owner "orders"): the position as a solid line at its entry price, a working order as a line at
// its price that can be dragged, and a take profit or stop loss as a dashed one (P: TradingView's lines
// need an account and weren't measured). Each has an × that closes the position or cancels the order.
// Settings › Trading says whether they show, what their labels say and where their boxes are.
//
// The lines are a chart's (slot): two charts of one symbol both draw them. A chart that replays draws the
// replay account's and not the live account's. A drop sends one Modify of the order's price, and the chart
// holds the line where it was dropped until its lines are set again, with the answer. A drag is no undo
// entry: an order isn't the chart's (P until TradingView's undo is checked against it).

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

// bracketDash and projectDash are a bracket's and a projected order's dashes, in dp (P).
var (
	bracketDash = []float32{4, 4}
	projectDash = []float32{2, 3}
)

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
	set            tradingValues
	// The open ticket, whose market order is projected.
	ticket, ticketReplay bool
	ticketSymbol, modify string
	ticketSide           paper.Side
	ticketTab            int
	ticketQty            string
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

// pnlText is a gain of qty units from entry to px in unit: "money", "ticks" of tick, or "percent".
func pnlText(unit string, entry, px, signedQty, tick float64) string {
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
	return gain(round8(signedQty * (px - entry)))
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
	line := func(id string, price float64, col color.NRGBA, label string) chart.PriceLine {
		return chart.PriceLine{ID: id, Price: price, Color: col, Label: label, Close: true, CloseOnHover: set.controls != "always",
			Short: !set.extended, Align: set.lineAlign()}
	}
	var lines []chart.PriceLine
	pos := a.Positions[sym]
	if pos.Qty != 0 {
		side, col := "Long", th.Up
		if pos.Qty < 0 {
			side, col = "Short", th.Down
		}
		label := side + " " + qtyText(math.Abs(pos.Qty))
		if set.pnl && set.pnlPositionsOn && hasLast {
			label += "  " + pnlText(set.pnlPositions, pos.Avg, last, pos.Qty, tick)
		}
		lines = append(lines, line(positionLineID, pos.Avg, col, label))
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
		col := th.Up
		if o.Side == paper.Sell {
			col = th.Down
		}
		label := orderSide(o.Side) + " " + qtyText(o.Qty) + " " + orderTypeName(o.Type)
		l := line(orderLineID(o.ID), price, col, label)
		l.Draggable = true
		if exit := o.Note == "take profit" || o.Note == "stop loss"; exit || o.IsBracket {
			name := "TP"
			l.Color = th.Up
			if o.Note == "stop loss" {
				name, l.Color = "SL", th.Down
			}
			l.Dash = bracketDash
			l.Label = name + " " + qtyText(o.Qty)
			// What it gains or loses: from the position's entry, or from its waiting entry order's price.
			entry, signed, ok := pos.Avg, pos.Qty, pos.Qty != 0
			if o.Parent != "" {
				ok = false
				for j := range a.Orders {
					if p := &a.Orders[j]; p.ID == o.Parent && p.Price != nil {
						entry, signed, ok = *p.Price, p.Qty, true
						if p.Side == paper.Sell {
							signed = -p.Qty
						}
					}
				}
			} else if ok {
				signed = math.Copysign(o.Qty, pos.Qty)
			}
			if set.pnl && set.pnlBracketsOn && ok {
				l.Label += "  " + pnlText(set.pnlBrackets, entry, price, signed, tick)
			}
		}
		lines = append(lines, l)
	}
	// The market order the open ticket would place, at the last price.
	if tk := &s.tradingOf().ticket; set.project && tk.open && tk.modify == "" && tk.symbol == sym && tk.replay == replay &&
		tk.orderType() == paper.Market && hasLast {
		col := th.Up
		if tk.side == paper.Sell {
			col = th.Down
		}
		l := line(projectLineID, last, col, orderSide(tk.side)+" "+strings.TrimSpace(tk.qty.Text())+" Market")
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
	tk := &st.ticket
	for _, sl := range s.slots {
		_, replay := s.slotAccount(sl)
		last, _ := s.tradingPrice(sl.shown.Symbol)
		if replay {
			last, _ = s.replayPrice(sl.shown.Symbol)
		}
		of := lineKey{rev: st.rev, replayRev: st.replay.rev, replay: replay, symbol: sl.shown.Symbol, theme: s.th.Name, last: last,
			set: s.tradingSettings(), ticket: tk.open}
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
// is an order's or the position's: a drop moves the order to the price, the × closes the position or
// cancels the order, and a click on an order's line opens the ticket on it.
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
	if e.ID == positionLineID {
		if e.Kind != "close" {
			return
		}
		if replay {
			s.replayClose(sym, 0)
			return
		}
		s.closePosition(sym, 0)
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
	switch e.Kind {
	case "drop":
		price := e.Price
		change := paper.Order{Price: &price}
		if o.Type == paper.StopLimit {
			change = paper.Order{StopPrice: &price}
		}
		if replay {
			s.replayModify(id, change, again)
			return
		}
		s.modifyOrder(id, change, again)
	case "close":
		if replay {
			s.replayCancel(id)
			return
		}
		s.cancelOrder(id)
	case "click":
		s.openTicketOn(*o)
	}
}
