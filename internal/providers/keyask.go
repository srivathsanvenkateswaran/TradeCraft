package providers

// Requests that carry the user's key. A key goes to its own provider's host and nowhere else: these requests
// follow no redirect, and their errors are our words, never the provider's, which may repeat the key.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/version"
)

// keyAsk is one request with a key.
type keyAsk struct {
	id, name string // the provider's id, and its name in what is shown
	what     string // what was refused, in what is shown: "key" when empty
	method   string // GET when empty
	url      string
	headers  map[string]string
	body     []byte
	// refused is whether an answer that isn't 2xx says that the key is wrong; nil takes a 401 for it.
	refused func(status int, body []byte) bool
	// says reads a 2xx answer that is a refusal all the same, as the status it stands for; 0 for a good one.
	says func(body []byte) int
	// once is a login's request: what it answers says nothing of the key's later ones, and it doesn't rest the
	// provider.
	once bool
}

// keyClient is httpx.Client without following redirects, which would carry a key's header, or its URL in a
// Referer, to another host.
func keyClient() *http.Client {
	c := *httpx.Client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

// ask sends a and decodes the JSON it is answered with into out.
func ask(ctx context.Context, a keyAsk, out any) error {
	if httpx.Offline {
		return feedError(0, a.name+" isn't asked while QT_OFFLINE is set")
	}
	if !a.once {
		if r, ok := restOf(a.id, ""); ok {
			return feedError(r.status, r.why)
		}
	}
	l := ActiveLimiter()
	if err := l.Wait(ctx, a.id, 1); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s: %w", a.name, ctx.Err())
		}
		return err
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, httpx.Timeout)
	defer cancel()
	method := a.method
	if method == "" {
		method = http.MethodGet
	}
	unreached := func() error {
		if parent.Err() != nil {
			return fmt.Errorf("%s: %w", a.name, parent.Err()) // the caller cancelled
		}
		return feedError(0, a.name+" couldn't be reached")
	}
	req, err := http.NewRequestWithContext(ctx, method, a.url, bytes.NewReader(a.body))
	if err != nil {
		return feedError(0, a.name+" couldn't be reached")
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range a.headers {
		req.Header.Set(k, v)
	}
	res, err := keyClient().Do(req)
	if err != nil {
		return unreached()
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 256<<20))
	l.Observe(a.id, res.Header, res.StatusCode)
	l.Received(a.id, len(body))
	status := res.StatusCode
	if err == nil && status >= 200 && status <= 299 && a.says != nil {
		if s := a.says(body); s != 0 {
			status = s
		}
	}
	if status < 200 || status > 299 {
		// Plain words for the chart; the provider's own message stays out of it.
		refused := status == 401 || a.refused != nil && a.refused(status, body)
		why := a.name + " returned an error"
		switch {
		case refused:
			why, status = a.name+" refused your "+cmp.Or(a.what, "key"), 401
		case status == 402 || status == 403:
			why, status = "your "+a.name+" plan doesn't include this", 403
		case status == 429:
			why = a.name + " is rate limiting your key"
		}
		if refused && !a.once {
			noteKey(a.id, StateRefused, why)
		}
		if (refused || status == 429) && !a.once {
			// A minute, or longer when the provider says so.
			d, ok := retryAfter(res.Header.Get("Retry-After"), time.Now())
			if !ok || d < time.Minute {
				d = time.Minute
			}
			restFor(a.id, "", time.Now().Add(d), why, status)
		}
		return feedError(status, why)
	}
	if err != nil {
		return unreached()
	}
	if out != nil && json.Unmarshal(body, out) != nil {
		return fmt.Errorf("%s sent a reply that isn't JSON", a.name)
	}
	if !a.once {
		noteKey(a.id, StateWorks, "")
	}
	return nil
}

// askNew is ask for a provider added with the key store: it is told who asks (the data design's "Terms"), and
// asked nothing without its key.
func askNew(ctx context.Context, a keyAsk, out any) error {
	p := lookup(a.id)
	if p == nil || !usable(p) {
		return feedError(401, "No "+a.name+" key is set")
	}
	h := map[string]string{"User-Agent": version.UserAgent()}
	maps.Copy(h, a.headers)
	a.headers = h
	return ask(ctx, a, out)
}

// keyOf is a field of the user's key, "" when it isn't set.
func keyOf(provider, field string) string {
	v, _, _ := KeyValue(provider, field)
	return v
}

// hasKey is a keySet for a provider whose fields are all in the key store.
func hasKey(id string) func() bool {
	return func() bool {
		p := lookup(id)
		return p != nil && keyPresent(p)
	}
}

// queryOf is a URL's query, its parameters in order.
func queryOf(kv ...string) string {
	q := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			q.Set(kv[i], kv[i+1])
		}
	}
	return q.Encode()
}

// ymdOf is t as 2006-01-02 in UTC, "" for no time.
func ymdOf(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}

var httpLink = regexp.MustCompile(`(?i)^https?://`)

// safeLink is a link from a provider when it is one a browser may open, else "".
func safeLink(u string) string {
	if u = strings.TrimSpace(u); httpLink.MatchString(u) {
		return u
	}
	return ""
}
