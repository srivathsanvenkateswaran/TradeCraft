package webclient

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Client's methods of shell.Data.

// Candles is GET /api/candles, with eth=1 for a request that asks for the pre- and post-market bars too
// (series.WithExtended).
func (c *Client) Candles(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	var ch series.Chart
	err := c.get(ctx, "/api/candles", withEth(ctx, url.Values{"symbol": {symbol}, "tf": {tf}, "limit": {strconv.Itoa(limit)}}), &ch)
	if err != nil {
		return series.Chart{}, err
	}
	return ch, nil
}

// CandlesBefore is GET /api/candles with end=. The server's 422 for a symbol whose sources can't give older
// bars is shell.ErrNoHistory.
func (c *Client) CandlesBefore(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
	var ch series.Chart
	q := url.Values{"symbol": {symbol}, "tf": {tf}, "limit": {strconv.Itoa(limit)}, "end": {strconv.FormatInt(end, 10)}}
	if err := c.get(ctx, "/api/candles", withEth(ctx, q), &ch); err != nil {
		return series.Chart{}, err
	}
	return ch, nil
}

// withEth is q with eth=1 when ctx's request asks for the pre- and post-market bars too.
func withEth(ctx context.Context, q url.Values) url.Values {
	if series.Extended(ctx) {
		q.Set("eth", "1")
	}
	return q
}

// Search is GET /api/search.
func (c *Client) Search(ctx context.Context, q string) ([]shell.Symbol, error) {
	var out []shell.Symbol
	if err := c.get(ctx, "/api/search", url.Values{"q": {q}}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Resolve is the id that GET /api/resolve answers.
func (c *Client) Resolve(ctx context.Context, raw string) (string, error) {
	var s struct {
		ID string `json:"id"`
	}
	if err := c.get(ctx, "/api/resolve", url.Values{"symbol": {raw}}, &s); err != nil {
		return "", err
	}
	return s.ID, nil
}

// quotesAtOnce is how many symbols /api/quotes answers for; it ignores the rest.
const quotesAtOnce = 200

// Quotes is GET /api/quotes. A list longer than one request takes is asked for in several at the same time,
// so that a slow one doesn't use up the others' time. When one of them fails the others are given up, and
// there are no quotes: the shell takes a symbol that isn't among them for one without a price.
func (c *Client) Quotes(ctx context.Context, symbols []string) (map[string]shell.Quote, error) {
	type quote struct {
		Price     *float64 `json:"price"`
		ChangePct *float64 `json:"changePct"`
		PrevClose float64  `json:"prevClose"` // 0: the source didn't say
		Error     string   `json:"error"`
		// The trade outside the regular session, when there is one.
		ExtPrice     float64 `json:"extPrice"`
		ExtChangePct float64 `json:"extChangePct"`
		Session      string  `json:"session"`

		Fresh series.Freshness `json:"fresh"` // how current the price is, for the watchlist's letter
	}
	rctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	var mu sync.Mutex // guards out
	out := make(map[string]shell.Quote, len(symbols))
	for some := range slices.Chunk(symbols, quotesAtOnce) {
		wg.Go(func() {
			var reply map[string]quote
			if err := c.get(rctx, "/api/quotes", url.Values{"symbols": {strings.Join(some, ",")}}, &reply); err != nil {
				cancel(err) // the first error is the cause: the others' is that they were given up
				return
			}
			mu.Lock()
			defer mu.Unlock()
			for id, q := range reply {
				if q.Error != "" {
					out[id] = shell.Quote{Err: q.Error}
				} else {
					out[id] = shell.Quote{Price: orNaN(q.Price), ChangePct: orNaN(q.ChangePct), PrevClose: q.PrevClose, Fresh: q.Fresh,
						ExtPrice: q.ExtPrice, ExtChangePct: q.ExtChangePct, Session: q.Session}
				}
			}
		})
	}
	wg.Wait()
	if err := context.Cause(rctx); err != nil {
		return nil, err
	}
	return out, nil
}

// orNaN is v, or NaN for the null that JSON has in its place.
func orNaN(v *float64) float64 {
	if v == nil {
		return math.NaN()
	}
	return *v
}

// Sources is the providers of GET /api/health.
func (c *Client) Sources(ctx context.Context) (map[string]shell.Source, error) {
	var h struct {
		Providers map[string]shell.Source `json:"providers"`
	}
	if err := c.get(ctx, "/api/health", nil, &h); err != nil {
		return nil, err
	}
	return h.Providers, nil
}

// Indicators is the built-in indicators, which the page has itself, and then the server's custom ones.
// When the server can't say, it is the built-in ones and the error.
func (c *Client) Indicators(ctx context.Context) ([]ta.Def, error) {
	all := ta.All()
	var custom []ta.Def
	if err := c.get(ctx, "/api/indicators/custom", nil, &custom); err != nil {
		return all, err
	}
	return append(all, custom...), nil
}

// Compute runs a built-in indicator in the page. Any other is the user's JavaScript, which only the server
// runs.
func (c *Client) Compute(ctx context.Context, id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error) {
	if _, ok := ta.Get(id); ok {
		return ta.ComputeOn(id, bars, params, on)
	}
	return c.computeOnServer(ctx, id, bars, params, on)
}

// computeOnServer is POST /api/indicators/compute.
func (c *Client) computeOnServer(ctx context.Context, id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error) {
	head, err := json.Marshal(struct {
		ID     string         `json:"id"`
		Params map[string]any `json:"params"`
		Symbol string         `json:"symbol,omitempty"`
		Tf     string         `json:"tf,omitempty"`
	}{id, params, on.Symbol, on.Tf})
	if err != nil {
		return nil, err
	}
	body := make([]byte, 0, len(head)+64*len(bars)+16)
	body = append(body, head[:len(head)-1]...) // without its closing brace
	body = append(body, `,"bars":`...)
	body = append(appendBars(body, bars), '}')
	var raw any
	if err := c.post(ctx, "/api/indicators/compute", body, &raw); err != nil {
		return nil, err
	}
	return ta.ResultFromRaw(raw)
}

// appendBars appends bars to b as the JSON [[time, open, high, low, close, volume], …], which is half the
// size of objects.
func appendBars(b []byte, bars []series.Candle) []byte {
	b = append(b, '[')
	for i, c := range bars {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendInt(append(b, '['), c.Time, 10)
		for _, v := range [...]float64{c.Open, c.High, c.Low, c.Close, c.Volume} {
			b = append(b, ',')
			// The bars of an indicator computed on another one's line are NaN where that has no value.
			if math.IsNaN(v) || math.IsInf(v, 0) {
				b = append(b, "null"...)
			} else {
				b = strconv.AppendFloat(b, v, 'g', -1, 64)
			}
		}
		b = append(b, ']')
	}
	return append(b, ']')
}

// Live keeps a chart up to date. A page with an event stream (ClientID) subscribes to the app's hub, which
// holds each stream once for every tab and page (live.go). Without one the chart has a feed of its own that
// follows live.PlanFor: Binance's socket from the page where there is one and a Dial, polls through the
// server everywhere else.
func (c *Client) Live(symbol, provider, tf string, out func(live.Update)) shell.Feed {
	return c.liveOf(liveKey{symbol: symbol, provider: provider, tf: tf}, out)
}

// LiveExtended is Live for a chart loaded with extended hours (shell.ExtendedLive): a stream of its own,
// which the server is asked for with eth, and whose last bars are asked for with eth=1.
func (c *Client) LiveExtended(symbol, provider, tf string, out func(live.Update)) shell.Feed {
	return c.liveOf(liveKey{symbol: symbol, provider: provider, tf: tf, eth: true}, out)
}

func (c *Client) liveOf(key liveKey, out func(live.Update)) shell.Feed {
	if c.ClientID != "" {
		return c.live.join(c, key, out)
	}
	deps := live.Deps{Dial: c.Dial, Candles: key.candles(c), Repair: c.Candles, After: c.after, Now: c.Now}
	return live.Start(context.Background(), key.symbol, key.tf, live.PlanFor(key.symbol, key.provider, key.tf), deps, out)
}
