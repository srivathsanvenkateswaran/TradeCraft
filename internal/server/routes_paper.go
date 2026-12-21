package server

import (
	"errors"
	"net/http"

	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
)

// Paper trading (internal/paper/engine): the server holds the live account and fills its orders as prices
// arrive, with every window closed. Each route answers the account as it is afterwards, in the JSON the state
// keeps under "paper"; each fill is a "paper" event on /api/events, the execution as the history has it.
//
//	GET    /api/paper                           the account
//	POST   /api/paper/orders                    places { symbol, side, type, qty, price, stopPrice,
//	                                            takeProfit, stopLoss, expiry, note, cid }. A second one with
//	                                            the same cid is the first: the account as it is, nothing
//	                                            placed. expiry (Unix ms) is when an order that waits is
//	                                            cancelled unfilled
//	PATCH  /api/paper/orders/{id}               { price, stopPrice, qty, note } of a working order
//	DELETE /api/paper/orders/{id}               cancels it, and the brackets that wait for it
//	POST   /api/paper/orders/{id}/group         { price }: moves it there and the brackets that wait for it by
//	                                            as much
//	POST   /api/paper/positions/{symbol}/close  { qty }: that much of the position, all of it for 0
//	POST   /api/paper/positions/{symbol}/reverse
//	POST   /api/paper/positions/{symbol}/exits  { takeProfit, stopLoss }: the position's take profit and stop
//	                                            loss, TradingView's modify_position. One that is left out or
//	                                            null is cancelled; a level the price has reached is refused
//	POST   /api/paper/commission                { kind, value }, kind "none" for none: the fills' commission from
//	                                            now on. From the computer TradeCraft runs on only
//	POST   /api/paper/reset                     { initial }: an empty account, keeping the commission. From
//	                                            the computer TradeCraft runs on only
//
// An order that can't be placed as it is, or one past the buying power, is 400.
func init() {
	register(func(s *Server) {
		account := func(a paper.Account, err error) (any, error) {
			if errors.Is(err, paper.ErrInvalid) || errors.Is(err, paper.ErrRejected) {
				return nil, Errorf(http.StatusBadRequest, "%s", err.Error())
			}
			if err != nil {
				return nil, err
			}
			return a, nil
		}
		e := func() (*engine.Engine, error) {
			if s.paper == nil {
				if s.stateErr != nil {
					return nil, s.stateErr
				}
				return nil, Errorf(http.StatusServiceUnavailable, "paper trading has no state to keep its account in")
			}
			return s.paper, nil
		}
		s.api("GET /api/paper", func(r *http.Request) (any, error) {
			p, err := e()
			if err != nil {
				return nil, err
			}
			return p.Account(), nil
		})
		s.api("POST /api/paper/orders", func(r *http.Request) (any, error) {
			p, err := e()
			if err != nil {
				return nil, err
			}
			var o paper.Order
			if err := ReadBody(r, 64<<10, &o); err != nil {
				return nil, err
			}
			// What the account sets itself is not a request's to set.
			o.ID, o.IsBracket, o.Parent, o.OCO, o.Placed, o.Closes = "", false, "", "", 0, ""
			return account(p.Place(o))
		})
		s.api("PATCH /api/paper/orders/{id}", func(r *http.Request) (any, error) {
			p, err := e()
			if err != nil {
				return nil, err
			}
			var o paper.Order
			if err := ReadBody(r, 64<<10, &o); err != nil {
				return nil, err
			}
			return account(p.Modify(r.PathValue("id"), o))
		})
		s.api("POST /api/paper/orders/{id}/group", func(r *http.Request) (any, error) {
			p, err := e()
			if err != nil {
				return nil, err
			}
			var body struct {
				Price float64 `json:"price"`
			}
			if err := ReadBody(r, 4<<10, &body); err != nil {
				return nil, err
			}
			return account(p.MoveGroup(r.PathValue("id"), body.Price))
		})
		s.api("DELETE /api/paper/orders/{id}", func(r *http.Request) (any, error) {
			p, err := e()
			if err != nil {
				return nil, err
			}
			return account(p.Cancel(r.PathValue("id")))
		})
		s.api("POST /api/paper/positions/{symbol}/close", func(r *http.Request) (any, error) {
			p, err := e()
			if err != nil {
				return nil, err
			}
			var body struct {
				Qty float64 `json:"qty"`
			}
			if err := ReadBody(r, 4<<10, &body); err != nil {
				return nil, err
			}
			return account(p.Close(r.PathValue("symbol"), body.Qty))
		})
		s.api("POST /api/paper/positions/{symbol}/reverse", func(r *http.Request) (any, error) {
			p, err := e()
			if err != nil {
				return nil, err
			}
			return account(p.Reverse(r.PathValue("symbol")))
		})
		s.api("POST /api/paper/positions/{symbol}/exits", func(r *http.Request) (any, error) {
			p, err := e()
			if err != nil {
				return nil, err
			}
			var body struct {
				TakeProfit *float64 `json:"takeProfit"`
				StopLoss   *float64 `json:"stopLoss"`
			}
			if err := ReadBody(r, 4<<10, &body); err != nil {
				return nil, err
			}
			return account(p.SetExits(r.PathValue("symbol"), paper.Bracket{TakeProfit: body.TakeProfit, StopLoss: body.StopLoss}))
		})
		s.api("POST /api/paper/commission", func(r *http.Request) (any, error) {
			// What every fill costs from now on: the owner's to set, as a reset is.
			if err := hostOnly(r, "change the paper account's commission"); err != nil {
				return nil, err
			}
			p, err := e()
			if err != nil {
				return nil, err
			}
			var c paper.Commission
			if err := ReadBody(r, 4<<10, &c); err != nil {
				return nil, err
			}
			if c.Kind == "none" {
				return account(p.SetCommission(nil))
			}
			return account(p.SetCommission(&c))
		})
		s.api("POST /api/paper/reset", func(r *http.Request) (any, error) {
			// Emptying the account loses its history: the owner's to do, as TradingView's reset is.
			if err := hostOnly(r, "reset the paper account"); err != nil {
				return nil, err
			}
			p, err := e()
			if err != nil {
				return nil, err
			}
			var body struct {
				Initial float64 `json:"initial"`
			}
			if err := ReadBody(r, 4<<10, &body); err != nil {
				return nil, err
			}
			return account(p.Reset(body.Initial))
		})
	})
}
