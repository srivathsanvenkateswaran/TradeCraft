package shell

import (
	"fmt"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/paper"
)

// Buy and Sell in the chart's status line: two buttons beside the symbol's values, through the chart's
// legend buttons (owner "trading"), while Settings › Trading's Buy/sell buttons is on. TradingView's show
// the bid and the ask; TradeCraft's sources give one price, so both show the last (P). A click opens the
// ticket on that side, and with One-click trading it places a market order for the ticket's quantity at
// once.

// buySellOwner is the chart's owner name of the buttons.
const buySellOwner = "trading"

// buySell is what the shell keeps of the buttons it gave the charts.
type buySell struct {
	of  map[uint64]string
	set map[uint64][]chart.LegendButton
}

// buySellButtons is the buttons sl's chart shows.
func (s *Shell) buySellButtons(sl *slot) []chart.LegendButton {
	if !s.hasTrading() || !s.tradingSettings().buySell {
		return nil
	}
	sym := sl.shown.Symbol
	last, ok := s.tradingPrice(sym)
	if _, replay := s.slotAccount(sl); replay {
		last, ok = s.replayPrice(sym)
	}
	if !ok {
		return nil
	}
	text := s.priceLabel(sym, last)
	return []chart.LegendButton{
		{ID: "sell", Text: "Sell", Sub: text, Fill: s.th.Down},
		{ID: "buy", Text: "Buy", Sub: text, Fill: s.th.Up},
	}
}

// buySellFrame gives each chart its buttons when they have changed.
func (s *Shell) buySellFrame() {
	bs := &s.tradingOf().bs
	if bs.of == nil {
		bs.of, bs.set = map[uint64]string{}, map[uint64][]chart.LegendButton{}
	}
	for id := range bs.of {
		if s.slotByID(id) == nil {
			delete(bs.of, id)
			delete(bs.set, id)
		}
	}
	for _, sl := range s.slots {
		buttons := s.buySellButtons(sl)
		of := fmt.Sprint(buttons)
		if bs.of[sl.id] == of {
			continue
		}
		sl.chart.SetLegendExtras(buySellOwner, nil, buttons)
		bs.of[sl.id], bs.set[sl.id] = of, buttons
	}
}

// buySellEvent is a click on a button of the chart the shell works on.
func (s *Shell) buySellEvent(id string) {
	side := paper.Buy
	switch id {
	case "sell":
		side = paper.Sell
	case "buy":
	default:
		return
	}
	s.tradeNow(s.shown.Symbol, side, paper.Market, 0)
}

// tradeNow is what a direct entry does (Buy, Sell, a menu's order row, a key): the ticket filled in, or,
// with One-click trading, the order placed at once for the ticket's quantity (1 at the start).
func (s *Shell) tradeNow(symbol string, side paper.Side, typ paper.OrderType, price float64) {
	if !s.tradingSettings().oneClick {
		s.openTicket(symbol, side, typ, price, "")
		return
	}
	tk := &s.tradingOf().ticket
	qty, ok := ticketNumber(&tk.qty)
	if !ok || !(qty > 0) {
		qty = 1
	}
	o := paper.Order{Symbol: symbol, Side: side, Type: typ, Qty: qty}
	if typ != paper.Market {
		o.Price = &price
	}
	if s.replaySlot(symbol) != nil {
		s.replayPlace(o, nil)
		return
	}
	s.placeOrder(o, nil)
}
