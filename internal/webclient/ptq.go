package webclient

// What the Strategy Tester asks of the server in a page: PTQ over today's /api/ptq routes, a signal or a
// bars file over /api/import, and the live spread. The desktop's shell has the same in process
// (cmd/tradecraft-desktop/wire_ptq.go).

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"tradecraft/internal/desktop/shell"
)

// PTQ is the PTQ connector of the server the page came from. The check and the two controls are the host's
// only: from a paired browser they are the server's refusal.
func (c *Client) PTQ() shell.PTQData { return clientPTQ{c} }

type clientPTQ struct{ c *Client }

func (p clientPTQ) Status(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	err := p.c.get(ctx, "/api/ptq/status", nil, &raw)
	return raw, err
}

func (p clientPTQ) Overview(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	err := p.c.get(ctx, "/api/ptq/overview", nil, &raw)
	return raw, err
}

// Check is POST /api/ptq/check with the request as today's page sends it: { strategy, symbol, tf, name }.
// An answer that isn't a 2xx is an error with the server's sentence and, under it, each problem PTQ found.
func (p clientPTQ) Check(ctx context.Context, strategy json.RawMessage) (json.RawMessage, error) {
	status, body, err := p.c.Fetch.Do(ctx, Request{Method: "POST", Path: "/api/ptq/check", Body: strategy})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if status >= 200 && status <= 299 {
		return body, nil
	}
	text := errorText(status, body)
	var e struct {
		Problems []string `json:"problems"`
	}
	if json.Unmarshal(body, &e) == nil && len(e.Problems) > 0 {
		text += "\n" + strings.Join(e.Problems, "\n")
	}
	return nil, errors.New(text)
}

func (p clientPTQ) KillSwitch(ctx context.Context) error {
	var raw json.RawMessage
	return p.c.post(ctx, "/api/ptq/kill-switch", []byte(`{}`), &raw)
}

func (p clientPTQ) Disarm(ctx context.Context, id string) error {
	var raw json.RawMessage
	return p.c.post(ctx, "/api/ptq/arms/"+url.PathEscape(id)+"/disarm", []byte(`{}`), &raw)
}

// Imports sends the user's CSV files to the server the page came from. A signal becomes a custom indicator
// there, so the server takes it from the host only.
func (c *Client) Imports() shell.Imports { return clientImports{c} }

type clientImports struct{ c *Client }

func (i clientImports) Bars(ctx context.Context, name string, csv []byte) (string, error) {
	var r struct {
		Symbol string `json:"symbol"`
	}
	err := i.c.post(ctx, "/api/import/bars?"+url.Values{"name": {name}}.Encode(), csv, &r)
	return r.Symbol, err
}

func (i clientImports) Signal(ctx context.Context, name string, csv []byte) (json.RawMessage, error) {
	var r struct {
		Strategy json.RawMessage `json:"strategy"`
	}
	err := i.c.post(ctx, "/api/import/signal?"+url.Values{"name": {name}}.Encode(), csv, &r)
	return r.Strategy, err
}

// Spread is GET /api/spread: a symbol's live bid and ask, for the tester's spread setting.
func (c *Client) Spread(ctx context.Context, symbol string) (shell.Spread, error) {
	var sp shell.Spread
	err := c.get(ctx, "/api/spread", url.Values{"symbol": {symbol}}, &sp)
	return sp, err
}

// SpreadsOf is GET /api/spread with several symbols: each one's bid and ask, or why there is none.
func (c *Client) SpreadsOf(ctx context.Context, symbols []string) (map[string]shell.SpreadAnswer, error) {
	out := map[string]shell.SpreadAnswer{}
	err := c.get(ctx, "/api/spread", url.Values{"symbols": {strings.Join(symbols, ",")}}, &out)
	return out, err
}

var (
	_ shell.Spreads     = (*Client)(nil)
	_ shell.ManySpreads = (*Client)(nil)
)
