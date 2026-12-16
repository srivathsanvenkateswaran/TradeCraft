// Package webclient is what the web version asks of the server it came from: the data the shell shows,
// over the server's HTTP API. It is plain Go and knows no browser: the page gives it a Fetcher and a
// WebSocket (cmd/tradecraft-web), tests an HTTP server.
package webclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/series"
	"tradecraft/internal/state/remote"
)

// Request is one request to the server.
type Request struct {
	Method, Path string // Path with its query, such as "/api/candles?symbol=…"
	Body         []byte // JSON; nil for none
	Keepalive    bool   // the browser finishes it after the page is gone
}

// Fetcher sends one request to the server the page came from. The browser's is fetch, with the headers
// x-qt: 1 and x-tc-client; the tests' is an httptest server. err is for a request that got no answer: an
// answer with any status is no error.
type Fetcher interface {
	Do(ctx context.Context, r Request) (status int, body []byte, err error)
}

// Client is the shell's Data in a page, and the remote.Transport of the page's state. Its fields aren't
// changed once it is used, and its methods may be called from any goroutine. It isn't copied once used.
type Client struct {
	Fetch Fetcher
	Dial  func(ctx context.Context, url string) (live.Conn, error) // the browser's WebSocket; nil: polling only

	// After and Now are the live feeds' clock (live.Deps); nil is time.After and time.Now. A feed with an
	// open socket takes a jump of Now by more than 20 s between two reads 5 s apart for a sleep of the
	// machine, and dials again. A browser holds the timers of a hidden page back by up to a minute, which
	// looks the same, so the page gives a Now that leaves out the time it was hidden.
	After func(d time.Duration) <-chan time.Time
	Now   func() time.Time

	// ClientID is the id of the page's event stream, /api/events?client=<id>, on which the hub's live
	// prices arrive (live.go). "": the page has no such stream, and every chart keeps itself up to date.
	ClientID string

	live pageLive
	// alerts is the page's alerts, and who listens for the stream's "alert" events (alerts.go).
	alerts Alerts
	// trading is the page's paper account, and who listens for its changes (trading.go).
	trading Trading
}

// get asks for path with the query q and decodes the answer into out.
func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	return c.do(ctx, Request{Method: "GET", Path: path}, out)
}

// post sends the JSON body to path and decodes the answer into out.
func (c *Client) post(ctx context.Context, path string, body []byte, out any) error {
	return c.do(ctx, Request{Method: "POST", Path: path, Body: body}, out)
}

// do sends r and decodes a 2xx answer into out. Any other answer is an error with the server's text. When
// ctx is done the error is ctx's, whatever the browser calls a request that was aborted.
func (c *Client) do(ctx context.Context, r Request, out any) error {
	status, body, err := c.Fetch.Do(ctx, r)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	if status < 200 || status > 299 {
		return answerError(status, body)
	}
	if err := json.Unmarshal(body, out); err != nil {
		path, _, _ := strings.Cut(r.Path, "?")
		return fmt.Errorf("Couldn't read the server's answer to %s: %w", path, err)
	}
	return nil
}

// Health is GET /api/health: whose state the server has.
func (c *Client) Health(ctx context.Context) (remote.Health, error) {
	var h remote.Health
	err := c.get(ctx, "/api/health", nil, &h)
	return h, err
}

// State is GET /api/state: the saved state, or with keys the object of those top-level keys that the
// server has. nil keys ask for all of it, and an empty list for none. With layouts, the answer's "layouts"
// has only those with these ids.
func (c *Client) State(ctx context.Context, keys, layouts []string) ([]byte, error) {
	path := "/api/state"
	if keys != nil {
		// The server splits the list at its commas. No key of the state has one.
		escaped := make([]string, len(keys))
		for i, k := range keys {
			escaped[i] = url.QueryEscape(k)
		}
		path += "?keys=" + strings.Join(escaped, ",")
		// One parameter for each id, which may have a comma.
		for _, id := range layouts {
			path += "&id=" + url.QueryEscape(id)
		}
	}
	var body json.RawMessage
	if err := c.do(ctx, Request{Method: "GET", Path: path}, &body); err != nil {
		return nil, err
	}
	return body, nil
}

// Drawings is GET /api/state/drawings: the drawings by symbol, and the revision that a Patch made from
// them gives.
func (c *Client) Drawings(ctx context.Context) (rev string, drawings []byte, err error) {
	var answer struct {
		Rev      string          `json:"rev"`
		Drawings json.RawMessage `json:"drawings"`
	}
	if err := c.get(ctx, "/api/state/drawings", nil, &answer); err != nil {
		return "", nil, err
	}
	return answer.Rev, answer.Drawings, nil
}

// Patch is PATCH /api/state, which sets the top-level keys of the body and, under drawings, its symbols.
// With keepalive the browser finishes the request after the page is gone, if the bodies under way are
// small enough: remote.Store counts them. With drawingsRev the server takes the patch only while its
// drawings have that revision, and the error of its 409 wraps remote.ErrDrawingsChanged. The 409 of a
// server that keeps its charts in layouts, for a patch of the top-level charts, wraps remote.ErrStaleLayout.
// Any other answer from 400 to 499 wraps remote.ErrRefused: the server changed nothing.
//
// n is the number that the page gives the patch, and the answer says which of the page's patches the
// server took. The 409 for a number that the server has seen already, or a higher one, wraps remote.ErrLate
// and says so too.
func (c *Client) Patch(ctx context.Context, patch []byte, keepalive bool, drawingsRev string, n uint64) (remote.Taken, error) {
	path := "/api/state?n=" + strconv.FormatUint(n, 10)
	if drawingsRev != "" {
		path += "&drawingsRev=" + url.QueryEscape(drawingsRev)
	}
	r := Request{Method: "PATCH", Path: path, Body: patch, Keepalive: keepalive}
	var answer struct {
		Taken *remote.Taken `json:"taken"`
	}
	err := c.do(ctx, r, &answer)
	var refused statusError
	switch {
	case errors.As(err, &refused) && refused.status == 409 && refused.staleLayout:
		return remote.Taken{}, refusedError{err.Error(), remote.ErrStaleLayout}
	case errors.As(err, &refused) && refused.status == 409 && refused.late:
		return refused.taken, refusedError{err.Error(), remote.ErrLate}
	case drawingsRev != "" && errors.As(err, &refused) && refused.status == 409:
		return remote.Taken{}, refusedError{err.Error(), remote.ErrDrawingsChanged}
	case errors.As(err, &refused) && refused.status >= 400 && refused.status < 500:
		return remote.Taken{}, refusedError{err.Error(), remote.ErrRefused}
	case err == nil && answer.Taken == nil:
		return remote.Taken{}, errors.New("the server's answer doesn't say which changes it took")
	case err != nil:
		return remote.Taken{}, err
	}
	return *answer.Taken, nil
}

// refusedError is the server's text for a PATCH it refused, and which of remote's errors that is.
type refusedError struct {
	text string
	is   error
}

func (e refusedError) Error() string { return e.text }
func (e refusedError) Unwrap() error { return e.is }

// statusError is an answer that isn't 2xx, with the server's text.
type statusError struct {
	status      int
	text        string
	staleLayout bool         // the answer's staleLayout, of PATCH /api/state
	late        bool         // and its late
	taken       remote.Taken // with what the server knows of the page's patches, when late
}

func (e statusError) Error() string { return e.text }

// answerError is the error of an answer that isn't 2xx: its text, and for the 422 of /api/candles with end=
// whose noHistory is true, shell.ErrNoHistory as well.
func answerError(status int, body []byte) error {
	text := errorText(status, body)
	var e struct {
		NoHistory   bool         `json:"noHistory"`
		StaleLayout bool         `json:"staleLayout"`
		Late        bool         `json:"late"`
		Taken       remote.Taken `json:"taken"`
		// Tried is the sources a chart's load asked, when no source could load it.
		Tried []series.Tried `json:"tried"`
	}
	known := json.Unmarshal(body, &e) == nil
	if status == 422 && known && e.NoHistory {
		return noHistoryError{text}
	}
	if !known {
		return statusError{status: status, text: text}
	}
	if len(e.Tried) > 0 {
		return triedError{statusError{status, text, e.StaleLayout, e.Late, e.Taken}, e.Tried}
	}
	return statusError{status, text, e.StaleLayout, e.Late, e.Taken}
}

// triedError is a failed chart's answer with the sources the server tried (series.TriedOf).
type triedError struct {
	statusError
	tried []series.Tried
}

func (e triedError) Unwrap() error         { return e.statusError }
func (e triedError) Tried() []series.Tried { return e.tried }

// noHistoryError is the server's text for shell.ErrNoHistory.
type noHistoryError struct{ text string }

func (e noHistoryError) Error() string { return e.text }
func (noHistoryError) Unwrap() error   { return shell.ErrNoHistory }

// longestText is the longest answer, in bytes, that is shown as an error's text. The server's own are a
// sentence; anything longer is a page from something else.
const longestText = 300

// errorText is what an answer that isn't 2xx says: the error field of JSON, or a short text, or else the
// status.
func errorText(status int, body []byte) string {
	var e struct {
		Error any `json:"error"`
	}
	text := strings.TrimSpace(string(body))
	if json.Unmarshal(body, &e) == nil {
		text, _ = e.Error.(string)
	} else if len(text) > longestText {
		text = ""
	}
	if text == "" {
		return fmt.Sprintf("HTTP %d", status)
	}
	return text
}
