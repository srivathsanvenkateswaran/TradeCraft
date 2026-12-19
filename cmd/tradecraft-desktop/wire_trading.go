package main

import (
	"context"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
)

// engineTrading is the shells' TradingData on the desktop: the process's one paper engine, in-process, the
// one the server's /api/paper routes serve. Every tab's shell gets the same; each listens for its changes
// itself. The engine fills the orders with every window closed.
//
// The engine's calls take no context: one that waits for a price (a market order on a symbol the hub has
// none of yet) ends by the engine's own timeout.
type engineTrading struct{ e *engine.Engine }

func (t engineTrading) Account(context.Context) (paper.Account, error) { return t.e.Account(), nil }

func (t engineTrading) Place(_ context.Context, o paper.Order) (paper.Account, error) {
	// What the account sets itself is not the ticket's to set, as for a request of the page's.
	o.ID, o.IsBracket, o.Parent, o.OCO, o.Placed = "", false, "", "", 0
	return t.e.Place(o)
}

func (t engineTrading) Modify(_ context.Context, id string, o paper.Order) (paper.Account, error) {
	return t.e.Modify(id, o)
}

func (t engineTrading) Cancel(_ context.Context, id string) (paper.Account, error) {
	return t.e.Cancel(id)
}

func (t engineTrading) Close(_ context.Context, symbol string, qty float64) (paper.Account, error) {
	return t.e.Close(symbol, qty)
}

func (t engineTrading) Reverse(_ context.Context, symbol string) (paper.Account, error) {
	return t.e.Reverse(symbol)
}

// MoveGroup moves a working order with the brackets that wait for it.
func (t engineTrading) MoveGroup(_ context.Context, id string, price float64) (paper.Account, error) {
	return t.e.MoveGroup(id, price)
}

// SetExits is a position's take profit and stop loss, nil for none.
func (t engineTrading) SetExits(_ context.Context, symbol string, x paper.Bracket) (paper.Account, error) {
	return t.e.SetExits(symbol, x)
}

// Reset is the host's own: the desktop is the computer that runs TradeCraft.
func (t engineTrading) Reset(_ context.Context, initial float64) (paper.Account, error) {
	return t.e.Reset(initial)
}

// SetCommission is TradingView's Commission Settings; nil is none.
func (t engineTrading) SetCommission(_ context.Context, c *paper.Commission) (paper.Account, error) {
	return t.e.SetCommission(c)
}

func (t engineTrading) Changed(fn func(paper.Account, []paper.Execution)) (stop func()) {
	return t.e.OnChange(fn)
}

func init() {
	// Paper trading: the engine the server's routes serve, which fills with every window closed.
	addWiring(func(c *shell.Config, d *desktop, _ *deskTab) {
		if d.srv != nil && d.srv.Paper() != nil {
			c.Trading = engineTrading{d.srv.Paper()}
		}
	})
}
