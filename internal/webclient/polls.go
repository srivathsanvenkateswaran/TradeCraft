package webclient

import (
	"context"

	"tradecraft/internal/series"
)

// maxPolls is how many polls of its live feeds a page has under way at once. A browser has six connections
// to a host, and the page's event stream holds one of them for good. With 16 charts whose polls came due
// together, the polls took the other five, and what the page asks for after an event waited behind them: a
// change made elsewhere showed more than a second late. Three leave two connections for the rest, and 16
// polls of 400 ms each still take less than the 3 s of a crypto symbol's period.
const maxPolls = 3

// pollTurns lets maxPolls polls through at a time; the others wait for their turn. It is the process's, as
// the browser's connections are the page's, and a page has one Client.
var pollTurns = make(chan struct{}, maxPolls)

// pollCandles is Candles for a live feed's poll, in its turn. The repair of a socket that has just opened
// isn't one of them (live.Deps.Repair): it has 10 s to answer, which a wait for a turn would eat.
func (c *Client) pollCandles(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	select {
	case pollTurns <- struct{}{}:
	case <-ctx.Done():
		return series.Chart{}, ctx.Err()
	}
	defer func() { <-pollTurns }()
	return c.Candles(ctx, symbol, tf, limit)
}
