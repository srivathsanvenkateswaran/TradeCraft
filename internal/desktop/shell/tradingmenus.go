package shell

import (
	"math"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/paper"
)

// Trading's rows in the menus, and its keys. The chart menu's and the plus button's three order rows are
// stage 2's, which has them disabled (chartmenu.go's tradeRows): a registered row with the same id takes
// its place, enabled, in a shell with a paper account. Buy below the last price is a limit and above it a
// stop, Sell the other way round, as TradingView words them (measurements 10). A pick opens the ticket
// filled in; with One-click trading it places the order (overview: nothing is placed by a single click
// otherwise). A Long or Short position's menu gets "Create limit order", which opens the ticket with the
// tool's entry as a limit and its target and stop as the brackets.
//
// Keys (measurements 32.15): ⇧T opens and closes the ticket, ⌥⇧B is a limit order to buy and ⌥⇧S one to
// sell, at the last price.

// createLimitOrder is the position tool's row, TradingView's name.
const createLimitOrder = "Create limit order"

// limitSide is the side whose limit order is at price: Buy under the last price, Sell over it.
func (s *Shell) limitSide(price float64) paper.Side {
	if price < s.lastClose() {
		return paper.Buy
	}
	return paper.Sell
}

func other(sd paper.Side) paper.Side {
	if sd == paper.Buy {
		return paper.Sell
	}
	return paper.Buy
}

func init() {
	addPageAltShift("B")
	addPageAltShift("S")
	row := func(make func(s *Shell, c menuCtx) kit.MenuItem) func(*Shell, menuCtx) (kit.MenuItem, bool) {
		return func(s *Shell, c menuCtx) (kit.MenuItem, bool) {
			if !s.hasTrading() || c.Slot == nil {
				return kit.MenuItem{}, false
			}
			var it kit.MenuItem
			if !s.onSlot(c.Slot, func() { it = make(s, c) }) {
				it = make(s, c)
			}
			return it, true
		}
	}
	act := func(do func(s *Shell, c menuCtx)) func(*Shell, menuCtx) {
		return func(s *Shell, c menuCtx) {
			if c.Slot == nil || !s.hasSlot(c.Slot) {
				return
			}
			if !s.onSlot(c.Slot, func() { do(s, c) }) {
				do(s, c)
			}
		}
	}
	at := func(c menuCtx) string { return " 1 " + ticker(c.Symbol) + " @ " + c.PriceLabel }
	addMenuRow(MenuChart, menuRow{ID: "limit", Order: 40,
		Row: row(func(s *Shell, c menuCtx) kit.MenuItem {
			side := s.limitSide(c.Price)
			k := "S"
			if side == paper.Buy {
				k = "B"
			}
			return kit.MenuItem{Label: orderSide(side) + at(c) + " limit", Keys: kit.Shortcut{Mods: key.ModAlt | key.ModShift, Key: k}}
		}),
		Act: act(func(s *Shell, c menuCtx) { s.tradeNow(c.Symbol, s.limitSide(c.Price), paper.Limit, c.Price) }),
	})
	addMenuRow(MenuChart, menuRow{ID: "stop", Order: 50,
		Row: row(func(s *Shell, c menuCtx) kit.MenuItem {
			return kit.MenuItem{Label: orderSide(other(s.limitSide(c.Price))) + at(c) + " stop"}
		}),
		Act: act(func(s *Shell, c menuCtx) { s.tradeNow(c.Symbol, other(s.limitSide(c.Price)), paper.Stop, c.Price) }),
	})
	addMenuRow(MenuChart, menuRow{ID: "order", Order: 60,
		Row: row(func(s *Shell, c menuCtx) kit.MenuItem {
			return kit.MenuItem{Label: "Add order on " + ticker(c.Symbol) + " at " + c.PriceLabel + "…", Keys: kit.Shortcut{Mods: key.ModShift, Key: "T"}}
		}),
		// Add order always opens the ticket: it is where the order is made.
		Act: act(func(s *Shell, c menuCtx) { s.openTicket(c.Symbol, s.limitSide(c.Price), paper.Limit, c.Price, "") }),
	})
	addMenuRow(MenuPositionTool, menuRow{ID: "limitorder", Order: 5, Group: 0,
		Row: func(s *Shell, c menuCtx) (kit.MenuItem, bool) {
			if !s.hasTrading() || c.Slot == nil {
				return kit.MenuItem{}, false
			}
			_, ok := s.positionLevels(c.Slot, c.Drawing)
			return kit.MenuItem{Label: createLimitOrder}, ok
		},
		Act: func(s *Shell, c menuCtx) { s.createLimitOrder(c.Slot, c.Drawing) },
	})
}

// positionLevels is the levels of the Long or Short position with the id on sl's chart.
func (s *Shell) positionLevels(sl *slot, id string) (drawings.Levels, bool) {
	raw, ok := s.drawingOf(sl, id)
	if !ok || raw.Type == nil || (*raw.Type != "long" && *raw.Type != "short") {
		return drawings.Levels{}, false
	}
	d, ok := drawings.Decode(raw)
	if !ok {
		return drawings.Levels{}, false
	}
	lv := drawings.LevelsOf(&d)
	return lv, lv.Entry > 0 && !math.IsNaN(lv.Target) && !math.IsNaN(lv.Stop)
}

// createLimitOrder opens the ticket with the position tool's entry as a limit order and its target and
// stop as the take profit and the stop loss. It places nothing.
func (s *Shell) createLimitOrder(sl *slot, id string) {
	if sl == nil || !s.hasSlot(sl) {
		return
	}
	lv, ok := s.positionLevels(sl, id)
	if !ok {
		return
	}
	side := paper.Buy
	if lv.Dir < 0 {
		side = paper.Sell
	}
	dec := sl.chart.Decimals()
	s.openTicketWith(sl.shown.Symbol, side, roundTo(lv.Entry, dec), roundTo(lv.Target, dec), roundTo(lv.Stop, dec))
}

// initTradingKeys adds trading's keys to the window.
func (s *Shell) initTradingKeys() {
	limit := func(side paper.Side) func() {
		return func() {
			if s.host.Modal() {
				return
			}
			s.tradeNow(s.cur().shown.Symbol, side, paper.Limit, s.lastCloseOf(s.cur()))
		}
	}
	s.addBinding(binding{Name: "T", Mods: key.ModShift, Web: true, Do: func() {
		if !s.host.Modal() {
			s.toggleTicket()
		}
	}})
	s.addBinding(binding{Name: "B", Mods: key.ModAlt | key.ModShift, Web: true, Do: limit(paper.Buy)})
	s.addBinding(binding{Name: "S", Mods: key.ModAlt | key.ModShift, Web: true, Do: limit(paper.Sell)})
}

// lastCloseOf is lastClose of sl's chart, rounded to its prices' decimals.
func (s *Shell) lastCloseOf(sl *slot) float64 {
	p := math.NaN()
	if !s.onSlot(sl, func() { p = s.lastClose() }) {
		p = s.lastClose()
	}
	if math.IsNaN(p) {
		return 0
	}
	return roundTo(p, sl.chart.Decimals())
}
