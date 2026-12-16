package webclient

// Client's shell.SourcesData: Settings › Data over the server's routes (internal/server/routes_sources.go and
// routesPairing). A page on the host itself may set, test and remove keys and read the pairing; a page on
// another machine gets the rows with their keys masked and host false, and every write it tried anyway
// would come back as the server's refusal, in its words.

import (
	"context"
	"encoding/json"
	"net/url"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/market"
)

// SourceKeys is the data keys of the server the page came from.
func (c *Client) SourceKeys() shell.SourcesData { return clientSources{c} }

type clientSources struct{ c *Client }

var (
	_ shell.SourcesData    = clientSources{}
	_ shell.SourcesBackend = clientSources{}
)

// sourcesAnswer is GET /api/sources.
type sourcesAnswer struct {
	Backend string             `json:"backend"`
	Host    bool               `json:"host"`
	Rows    []market.SourceRow `json:"rows"`
}

func (s clientSources) Rows(ctx context.Context) ([]market.SourceRow, bool, error) {
	var a sourcesAnswer
	err := s.c.get(ctx, "/api/sources", nil, &a)
	return a.Rows, a.Host, err
}

// Backend is where the server keeps the keys.
func (s clientSources) Backend(ctx context.Context) (string, error) {
	var a sourcesAnswer
	err := s.c.get(ctx, "/api/sources", nil, &a)
	return a.Backend, err
}

func (s clientSources) send(ctx context.Context, method, path string, body, out any) error {
	r := Request{Method: method, Path: path}
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r.Body = b
	}
	if out == nil {
		out = &json.RawMessage{}
	}
	return s.c.do(ctx, r, out)
}

func (s clientSources) Set(ctx context.Context, id string, fields map[string]string) (market.SourceRow, error) {
	var row market.SourceRow
	err := s.send(ctx, "PUT", "/api/sources/"+url.PathEscape(id), map[string]any{"fields": fields}, &row)
	return row, err
}

func (s clientSources) Test(ctx context.Context, id string) (market.SourceRow, error) {
	var row market.SourceRow
	err := s.send(ctx, "POST", "/api/sources/"+url.PathEscape(id)+"/test", nil, &row)
	return row, err
}

func (s clientSources) Remove(ctx context.Context, id string) error {
	return s.send(ctx, "DELETE", "/api/sources/"+url.PathEscape(id), nil, nil)
}

// Login starts a provider's daily login, or finishes it with what the provider gave the user: the address
// the browser ended on, or the day's code. The server takes whichever of the two the provider's login is.
func (s clientSources) Login(ctx context.Context, id, paste string) (string, market.SourceRow, error) {
	var reply struct {
		URL string            `json:"url"`
		Row *market.SourceRow `json:"row"`
	}
	err := s.send(ctx, "POST", "/api/sources/"+url.PathEscape(id)+"/login", map[string]string{"Paste": paste, "TOTP": paste}, &reply)
	if err != nil || reply.Row == nil {
		return reply.URL, market.SourceRow{}, err
	}
	return reply.URL, *reply.Row, nil
}

func (s clientSources) SetContact(ctx context.Context, contact string) error {
	return s.send(ctx, "PUT", "/api/sources/sec/contact", map[string]string{"Contact": contact}, nil)
}

func (s clientSources) Pairing(ctx context.Context) (string, time.Time, []market.PairedBrowser, error) {
	var a struct {
		Code     string                 `json:"code"`
		Until    time.Time              `json:"until"`
		Browsers []market.PairedBrowser `json:"browsers"`
	}
	err := s.c.get(ctx, "/api/pairing", nil, &a)
	return a.Code, a.Until, a.Browsers, err
}

func (s clientSources) Revoke(ctx context.Context, id string) error {
	return s.send(ctx, "DELETE", "/api/pairing/browsers/"+url.PathEscape(id), nil, nil)
}
