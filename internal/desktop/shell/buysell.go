package shell

import (
	"strings"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/paper"
)

// Buy and Sell in the chart's status line: two buttons on a line under the symbol's values, through the chart's
// legend buttons (owner "trading"), while Settings › Trading's Buy/sell buttons is on. TradingView's show
// the bid and the ask; TradeCraft's sources give one price, so both show the last (P). A click opens the
// ticket on that side, and with One-click trading it places a market order for the ticket's quantity at
// once.

// buySellOwner is the chart's owner name of the buttons.
const buySellOwner = "trading"

// buySellPre starts the buttons' ids, which are trading's among the legend's extras: the shell's one reader
// of their clicks (legendextras.go) hands these to trading.
const buySellPre = buySellOwner + ":"

func init() {
	for _, id := range []string{"buy", "sell"} {
		onLegendExtra(buySellPre+id, func(s *Shell) {
			if s.hasTrading() {
				s.buySellEvent(id)
			}
		})
	}
}

// The buttons' colours, as measured on TradingView Desktop in the dark theme (measurements 47.2) and on
// tradingview.com in both (48): Sell's red and Buy's blue, not the candles' green, the same in the light theme.
var (
	buySellSell = theme.Hex("#f23645")
	buySellBuy  = theme.Hex("#2962ff")
)

// buySell is what the shell keeps of the buttons it gave the charts.
type buySell struct {
	of  map[uint64]buySellKey
	set map[uint64][]chart.LegendButton
}

// buySellKey is what a chart's buttons are made of.
type buySellKey struct {
	on, has, replay bool
	symbol, theme   string
	last            float64
	book            paper.Price // the bid and ask, where the shell has them (pmBooks)
}

// buySellOf is what sl's chart's buttons are made of: whether they show, and the price they say.
func (s *Shell) buySellOf(sl *slot) buySellKey {
	k := buySellKey{on: s.hasTrading() && s.tradingSettings().buySell, symbol: sl.shown.Symbol, theme: s.th.Name}
	if !k.on {
		return buySellKey{}
	}
	k.last, k.has = s.tradingPrice(k.symbol)
	if _, k.replay = s.slotAccount(sl); k.replay {
		k.last, k.has = s.replayPrice(k.symbol)
	} else if q, _ := s.pmQuote(k.symbol); q.Quoted() {
		// Only a fresh book near the last price, as the account's money takes it: one kept from when the
		// ticket was last open is a bid that is gone (dogfood 2026-12-21, S1-5).
		k.book = paper.Price{Bid: q.Bid, Ask: q.Ask}
	}
	return k
}

// buySellButtons is the buttons sl's chart shows.
func (s *Shell) buySellButtons(sl *slot) []chart.LegendButton {
	k := s.buySellOf(sl)
	if !k.on || !k.has {
		return nil
	}
	sym, last := k.symbol, k.last
	text := s.priceLabel(sym, last)
	sell, buy, spread := text, text, ""
	if k.book.Quoted() { // a sell fills at the bid and a buy at the ask, as TradingView's buttons say
		sell, buy = s.pmBookLabel(sym, k.book.Bid, k.book), s.pmBookLabel(sym, k.book.Ask, k.book)
		spread = s.pmBookLabel(sym, k.book.Ask-k.book.Bid, k.book) // between them, as tradingview.com's
	}
	return []chart.LegendButton{
		{ID: buySellPre + "sell", Text: "Sell", Sub: sell, Color: buySellSell, Over: theme.Hex("#331f20"), OverLight: theme.Hex("#ffebec"), OverLine: theme.Hex("#cc2f3c")},
		{ID: buySellPre + "buy", Text: "Buy", Sub: buy, Before: spread, Color: buySellBuy, Over: theme.Hex("#132042"), OverLight: theme.Hex("#e3effd"), OverLine: theme.Hex("#1e53e5")},
	}
}

// buySellFrame gives each chart its buttons when they have changed.
func (s *Shell) buySellFrame() {
	bs := &s.tradingOf().bs
	if bs.of == nil {
		bs.of, bs.set = map[uint64]buySellKey{}, map[uint64][]chart.LegendButton{}
	}
	for id := range bs.of {
		if s.slotByID(id) == nil {
			delete(bs.of, id)
			delete(bs.set, id)
		}
	}
	for _, sl := range s.slots {
		of := s.buySellOf(sl)
		if was, ok := bs.of[sl.id]; ok && was == of {
			continue
		}
		buttons := s.buySellButtons(sl)
		sl.chart.SetLegendExtras(buySellOwner, nil, buttons)
		bs.of[sl.id], bs.set[sl.id] = of, buttons
	}
}

// buySellEvent is a click on a button of the chart the shell works on: its id, with or without buySellPre.
func (s *Shell) buySellEvent(id string) {
	side := paper.Buy
	switch strings.TrimPrefix(id, buySellPre) {
	case "sell":
		side = paper.Sell
	case "buy":
	default:
		return
	}
	s.tradeNow(s.shown.Symbol, side, paper.Market, 0)
}

// tradeNow is what a direct entry does (Buy, Sell, a menu's order row, a key): the ticket filled in, or,
// with One-click trading, the order placed at once for the ticket's quantity (1 at the start). A price is
// rounded to the decimals the chart writes it in, as the row or the key showed it.
func (s *Shell) tradeNow(symbol string, side paper.Side, typ paper.OrderType, price float64) {
	if typ != paper.Market {
		price = s.directPrice(symbol, price)
	}
	if !s.tradingSettings().oneClick {
		s.openTicket(symbol, side, typ, price, "")
		return
	}
	o := paper.Order{Symbol: symbol, Side: side, Type: typ, Qty: s.oneClickQty()}
	if typ != paper.Market {
		o.Price = &price
	}
	if s.replaySlot(symbol) != nil {
		s.replayPlace(o, nil)
		return
	}
	s.placeOrder(o, nil)
}

// oneClickQty is the quantity a direct entry sends, and that its row says: the ticket's last, 1 at the start.
// Without One-click trading it is the quantity the ticket opens with.
func (s *Shell) oneClickQty() float64 {
	if qty, ok := ticketNumber(&s.tradingOf().ticket.qty); ok && qty > 0 {
		return qty
	}
	return 1
}

// directPrice is the price a direct entry at price sends and its row says: price in symbol's decimals.
func (s *Shell) directPrice(symbol string, price float64) float64 {
	return roundTo(price, s.symbolDecimals(symbol, price))
}
