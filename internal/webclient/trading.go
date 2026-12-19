package webclient

import (
	"context"
	"encoding/json"
	"net/url"
	"sync"
	"time"

	"tradecraft/internal/paper"
)

// Trading is the shell's TradingData in a page: the server's /api/paper routes, whose engine fills the
// account, and the page's event stream for what changed. A fill is a "paper" event, which the page hands
// to Client.PaperEvent; a change without one (an order placed, moved or cancelled, a reset) is the state's
// change of "paper", for which the page calls Client.PaperChanged. Either asks for the account and tells
// everybody who listens.
type Trading struct {
	c *Client

	mu   sync.Mutex
	subs map[int]func(paper.Account, []paper.Execution)
	seq  int
}

// tradingAsk is how long the account is asked for after an event.
const tradingAsk = 15 * time.Second

// Trading is the client's paper account: one for the client's life.
func (c *Client) Trading() *Trading {
	c.trading.mu.Lock()
	defer c.trading.mu.Unlock()
	c.trading.c = c
	return &c.trading
}

// PaperEvent is the data of a "paper" event of the stream: an execution as the history has it. What isn't
// one is dropped.
func (c *Client) PaperEvent(data []byte) {
	var x paper.Execution
	if json.Unmarshal(data, &x) != nil {
		return
	}
	c.Trading().tell([]paper.Execution{x})
}

// PaperChanged is a change of the state's "paper" that somebody else made.
func (c *Client) PaperChanged() { c.Trading().tell(nil) }

// tell asks for the account and tells the listeners of it with ex, on the caller's goroutine.
func (t *Trading) tell(ex []paper.Execution) {
	t.mu.Lock()
	subs := make([]func(paper.Account, []paper.Execution), 0, len(t.subs))
	for _, fn := range t.subs {
		subs = append(subs, fn)
	}
	t.mu.Unlock()
	if len(subs) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), tradingAsk)
	defer cancel()
	a, err := t.Account(ctx)
	if err != nil {
		return // the next event asks again
	}
	for _, fn := range subs {
		fn(a, ex)
	}
}

func (t *Trading) ask(ctx context.Context, method, path string, body any) (paper.Account, error) {
	var a paper.Account
	r := Request{Method: method, Path: path}
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return a, err
		}
		r.Body = b
	}
	err := t.c.do(ctx, r, &a)
	// The server's engine trades each symbol on its terms (paper.TermsOf): its currency and leverage, which
	// the JSON keeps only for a position's symbol. The page counts an order's figures with the same.
	a.Market = paper.TermsOf
	a.Tradable = paper.Tradable
	return a, err
}

// Account is GET /api/paper.
func (t *Trading) Account(ctx context.Context) (paper.Account, error) {
	return t.ask(ctx, "GET", "/api/paper", nil)
}

// Place is POST /api/paper/orders. The order's cid makes a second request the first one's.
func (t *Trading) Place(ctx context.Context, o paper.Order) (paper.Account, error) {
	return t.ask(ctx, "POST", "/api/paper/orders", o)
}

// Modify is PATCH /api/paper/orders/{id} with what of o is set: the price, the stop price, the quantity
// and the note.
func (t *Trading) Modify(ctx context.Context, id string, o paper.Order) (paper.Account, error) {
	patch := map[string]any{}
	if o.Price != nil {
		patch["price"] = *o.Price
	}
	if o.StopPrice != nil {
		patch["stopPrice"] = *o.StopPrice
	}
	if o.Qty != 0 {
		patch["qty"] = o.Qty
	}
	if o.Note != "" {
		patch["note"] = o.Note
	}
	return t.ask(ctx, "PATCH", "/api/paper/orders/"+url.PathEscape(id), patch)
}

// Cancel is DELETE /api/paper/orders/{id}.
func (t *Trading) Cancel(ctx context.Context, id string) (paper.Account, error) {
	return t.ask(ctx, "DELETE", "/api/paper/orders/"+url.PathEscape(id), nil)
}

// Close is POST /api/paper/positions/{symbol}/close: qty of the position, all of it for 0.
func (t *Trading) Close(ctx context.Context, symbol string, qty float64) (paper.Account, error) {
	return t.ask(ctx, "POST", "/api/paper/positions/"+url.PathEscape(symbol)+"/close", map[string]float64{"qty": qty})
}

// Reverse is POST /api/paper/positions/{symbol}/reverse.
func (t *Trading) Reverse(ctx context.Context, symbol string) (paper.Account, error) {
	return t.ask(ctx, "POST", "/api/paper/positions/"+url.PathEscape(symbol)+"/reverse", nil)
}

// MoveGroup is POST /api/paper/orders/{id}/group: the order at price, its waiting brackets moved by as much.
func (t *Trading) MoveGroup(ctx context.Context, id string, price float64) (paper.Account, error) {
	return t.ask(ctx, "POST", "/api/paper/orders/"+url.PathEscape(id)+"/group", map[string]float64{"price": price})
}

// SetExits is POST /api/paper/positions/{symbol}/exits: the position's take profit and stop loss, nil for
// none.
func (t *Trading) SetExits(ctx context.Context, symbol string, x paper.Bracket) (paper.Account, error) {
	return t.ask(ctx, "POST", "/api/paper/positions/"+url.PathEscape(symbol)+"/exits", map[string]*float64{"takeProfit": x.TakeProfit, "stopLoss": x.StopLoss})
}

// Reset is POST /api/paper/reset, which the server takes from its own computer only.
func (t *Trading) Reset(ctx context.Context, initial float64) (paper.Account, error) {
	return t.ask(ctx, "POST", "/api/paper/reset", map[string]float64{"initial": initial})
}

// SetCommission is POST /api/paper/commission; nil is none.
func (t *Trading) SetCommission(ctx context.Context, c *paper.Commission) (paper.Account, error) {
	if c == nil {
		c = &paper.Commission{Kind: "none"}
	}
	return t.ask(ctx, "POST", "/api/paper/commission", c)
}

// Changed has fn called with the account after every change that the stream tells of, until stop.
func (t *Trading) Changed(fn func(paper.Account, []paper.Execution)) (stop func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.subs == nil {
		t.subs = map[int]func(paper.Account, []paper.Execution){}
	}
	t.seq++
	n := t.seq
	t.subs[n] = fn
	return func() {
		t.mu.Lock()
		delete(t.subs, n)
		t.mu.Unlock()
	}
}
