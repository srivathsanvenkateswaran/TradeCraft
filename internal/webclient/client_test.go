package webclient

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tradecraft/internal/jsonx"
)

// httpFetcher is the browser's fetch for a test: it asks the server at base and sends the header that
// writes need.
type httpFetcher struct {
	base string
	page string // the page's id for the server, or "" for a request without one
}

func (f httpFetcher) Do(ctx context.Context, r Request) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, r.Method, f.base+r.Path, bytes.NewReader(r.Body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("x-qt", "1")
	if f.page != "" {
		req.Header.Set("x-tc-client", f.page)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res.StatusCode, b, err
}

// serveFunc is a client of a server that answers with h.
func serveFunc(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Client{Fetch: httpFetcher{srv.URL, "testpage"}}
}

// serve answers a GET of each path with the JSON of a Go value, marshalled as the server marshals it, so
// that a test fails when a route's type changes shape. Any other request fails the test.
func serve(t *testing.T, routes map[string]any) *Client {
	t.Helper()
	return serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		v, ok := routes[r.RequestURI]
		if !ok || r.Method != "GET" {
			t.Errorf("asked for %s %s", r.Method, r.RequestURI)
			w.WriteHeader(404)
			return
		}
		b, err := jsonx.Marshal(v)
		if err != nil {
			t.Error(err)
		}
		w.Write(b)
	})
}

func TestErrorsCarryTheServersText(t *testing.T) {
	long := strings.Repeat("<p>a page</p>", 100)
	for _, tc := range []struct {
		name, body, want string
		status           int
	}{
		{"the error field", `{"error":"Binance is unreachable"}`, "Binance is unreachable", 502},
		{"text", "boom\n", "boom", 500},
		{"nothing", "", "HTTP 404", 404},
		{"JSON without an error", `{"ok":false}`, "HTTP 500", 500},
		{"an empty error", `{"error":""}`, "HTTP 500", 500},
		{"an error that isn't text", `{"error":{"code":3}}`, "HTTP 500", 500},
		{"a long page", long, "HTTP 503", 503},
	} {
		c := serveFunc(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body)
		})
		if _, err := c.Resolve(context.Background(), "btc"); err == nil || err.Error() != tc.want {
			t.Errorf("%s: %v, want %s", tc.name, err, tc.want)
		}
	}
}

func TestAnAnswerThatIsntJSON(t *testing.T) {
	c := serveFunc(t, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "<html>") })
	if _, err := c.Resolve(context.Background(), "btc"); err == nil || !strings.HasPrefix(err.Error(), "Couldn't read the server's answer to /api/resolve: ") {
		t.Errorf("%v", err)
	}
}

// failing is a Fetcher that fails with err, as fetch fails when nothing answers.
type failing struct{ err error }

func (f failing) Do(context.Context, Request) (int, []byte, error) { return 0, nil, f.err }

func TestARequestThatFails(t *testing.T) {
	refused := errors.New("Failed to fetch")
	c := &Client{Fetch: failing{refused}}
	if _, err := c.Search(context.Background(), "a"); err != refused {
		t.Errorf("%v", err)
	}
	// The browser's own error for an aborted request (an AbortError) doesn't reach the caller.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c = &Client{Fetch: failing{errors.New("AbortError: The user aborted a request.")}}
	if _, err := c.Search(ctx, "a"); err != context.Canceled {
		t.Errorf("cancelled: %v", err)
	}
}
