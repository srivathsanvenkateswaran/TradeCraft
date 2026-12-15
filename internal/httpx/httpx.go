// Package httpx is the outbound HTTP plumbing every data source shares: one tuned client,
// JSON fetching with a browser-like User-Agent, a per-host "down for a minute" skip list,
// and a bounded TTL cache that collapses concurrent identical requests into one.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// UA is the browser User-Agent most public endpoints expect.
const UA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

// Timeout for one upstream request (QT_TIMEOUT_MS overrides, as in the Node app).
var Timeout = func() time.Duration {
	if v, err := strconv.Atoi(os.Getenv("QT_TIMEOUT_MS")); err == nil && v > 0 {
		return time.Duration(v) * time.Millisecond
	}
	return 10 * time.Second
}()

// Offline is true when QT_OFFLINE=1: providers serve fixtures instead of the network.
var Offline = os.Getenv("QT_OFFLINE") == "1"

// Client is shared by every outbound call. It honours HTTPS_PROXY / HTTP_PROXY, unless SetProxy has set
// another.
var Client = &http.Client{
	Transport: &http.Transport{
		Proxy:               proxyFor,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        200,
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 8 * time.Second,
	},
	CheckRedirect: redirect,
}

// redirect follows at most ten redirects, as net/http does, and takes every header but the plain ones off a
// request that goes to another host, or on without TLS: net/http takes off Authorization and cookies, and a provider's key may
// be in a header of its own. The Referer goes too, which is the URL before.
func redirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if first := via[0].URL; req.URL.Host != first.Host || first.Scheme == "https" && req.URL.Scheme != "https" {
		for k := range req.Header {
			switch k {
			case "User-Agent", "Accept", "Accept-Language":
			default:
				req.Header.Del(k)
			}
		}
	}
	return nil
}

// proxy is what SetProxy set, nil for the environment's.
var proxy atomic.Pointer[func(*http.Request) (*url.URL, error)]

// proxyFor is the transport's Proxy: what SetProxy set last, or the environment's.
func proxyFor(req *http.Request) (*url.URL, error) {
	if fn := proxy.Load(); fn != nil {
		return (*fn)(req)
	}
	return http.ProxyFromEnvironment(req)
}

// SetProxy sets how every request and socket of the process finds its proxy; nil is the environment's
// (http.ProxyFromEnvironment), as before. Client.Transport.Proxy calls what was set last, so the webhooks'
// clients, which share the transport, and the sockets dialled with Client follow it too, without a new
// transport. A change also drops the hosts that were skipped for failing (they may have failed because of the
// old proxy) and the connections kept open for the old way.
func SetProxy(fn func(*http.Request) (*url.URL, error)) {
	if fn == nil {
		proxy.Store(nil)
	} else {
		proxy.Store(&fn)
	}
	downMu.Lock()
	clear(hostDownUntil)
	downMu.Unlock()
	if t, ok := Client.Transport.(*http.Transport); ok {
		t.CloseIdleConnections()
	}
}

// ProxyDown is the proxy that a request for target couldn't be sent through, as "http://host:port" without
// the password, when err is that failing and not the host's; "" otherwise. For a caller that dials with
// Client itself, as a WebSocket does, and words its own error.
func ProxyDown(target string, err error) string {
	u, perr := url.Parse(target)
	if perr != nil {
		return ""
	}
	return proxyFailure(&http.Request{URL: u, Header: http.Header{}}, err)
}

// proxyFailure is ProxyDown for a request.
func proxyFailure(req *http.Request, err error) string {
	var oe *net.OpError
	if !errors.As(err, &oe) || oe.Op != "proxyconnect" {
		return ""
	}
	u, perr := proxyFor(req)
	if perr != nil || u == nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// Error is an upstream failure. The server answers it with 502 whatever Status says.
type Error struct {
	Msg      string
	Status   int  // the provider's HTTP status, 0 if it never answered
	Upstream bool // true: a provider failed, not the request
	// Body is the start of a provider's answer with a status that isn't 2xx, at most bodyKept bytes, for a
	// caller that tells its reasons apart.
	Body []byte
}

// bodyKept is how much of an answer that isn't 2xx an *Error keeps.
const bodyKept = 1024

func (e *Error) Error() string { return e.Msg }

// Upstream builds an upstream *Error.
func Upstream(status int, format string, a ...any) *Error {
	return &Error{Msg: Redactor(fmt.Sprintf(format, a...)), Status: status, Upstream: true}
}

// Redactor takes the keys out of a text that may hold a URL: every Upstream error's message and every cache
// key pass through it. The providers set it when they start (providers.RedactText); until then it changes
// nothing.
var Redactor = func(s string) string { return s }

// cacheKey is key as the cache keeps it, without a key a URL in it carries.
func cacheKey(key string) string {
	if !strings.Contains(key, "?") && !strings.Contains(key, "@") {
		return key // no query and no user info: nothing to take out, and no call on a chart's every load
	}
	return Redactor(key)
}

// StatusOf returns the HTTP status carried by err (0 when none).
func StatusOf(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

var (
	downMu        sync.Mutex
	hostDownUntil = map[string]time.Time{}
)

// HostDown is whether host (a URL's, with its port) couldn't be reached within the last minute.
func HostDown(host string) bool {
	downMu.Lock()
	defer downMu.Unlock()
	return time.Now().Before(hostDownUntil[host])
}

// SetHostDown notes that host couldn't be reached, or that it answered, for a caller that sends with Client itself.
func SetHostDown(host string, down bool) {
	downMu.Lock()
	defer downMu.Unlock()
	if down {
		hostDownUntil[host] = time.Now().Add(time.Minute)
	} else {
		delete(hostDownUntil, host)
	}
}

type timeoutKey struct{}

// WithTimeout is ctx for requests that may each take d instead of Timeout: files of many megabytes.
func WithTimeout(ctx context.Context, d time.Duration) context.Context {
	return context.WithValue(ctx, timeoutKey{}, d)
}

// TimeoutOf is how long one request with ctx may take.
func TimeoutOf(ctx context.Context) time.Duration {
	if d, ok := ctx.Value(timeoutKey{}).(time.Duration); ok {
		return d
	}
	return Timeout
}

// Headers is a set of request headers.
type Headers map[string]string

// Get fetches url and returns the body. A host that timed out or couldn't be reached is
// skipped for a minute, so a firewall that drops one provider costs one timeout, not one per chart.
func Get(ctx context.Context, rawURL string, headers Headers) ([]byte, error) {
	return Do(ctx, http.MethodGet, rawURL, headers, nil)
}

// Before, when set, is asked before Do sends a request, with the caller's context: an error stops the
// request. After is told of every answer Do read, with the number of bytes it had. The providers set both
// when they start (their limiter); until then Do sends every request at once, as before.
var (
	Before func(ctx context.Context, req *http.Request) error
	After  func(ctx context.Context, req *http.Request, res *http.Response, n int)
)

// Do sends one request with the shared skip-list and timeout rules.
func Do(ctx context.Context, method, rawURL string, headers Headers, body io.Reader) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	host := u.Host
	if HostDown(host) {
		return nil, Upstream(0, "%s isn't reachable from here (trying again in a minute)", host)
	}
	parent := ctx
	if Before != nil {
		// The source's limiter, before the request's own timeout starts.
		if err := Before(parent, &http.Request{Method: method, URL: u, Host: host, Header: http.Header{}}); err != nil {
			if parent.Err() != nil {
				return nil, fmt.Errorf("%s: %w", host, parent.Err())
			}
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, TimeoutOf(ctx))
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := Client.Do(req)
	if err != nil && parent.Err() != nil {
		// The caller cancelled or its own deadline passed: the host did nothing wrong.
		return nil, fmt.Errorf("%s: %w", host, parent.Err())
	}
	if err != nil {
		SetHostDown(host, true)
		why := err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			why = "timed out"
		} else {
			var ue *url.Error
			if errors.As(err, &ue) && ue.Err != nil {
				why = ue.Err.Error()
			}
		}
		if p := proxyFailure(req, err); p != "" {
			return nil, Upstream(0, "%s couldn't be reached: the proxy %s didn't answer (%s)", host, p, why)
		}
		return nil, Upstream(0, "%s couldn't be reached (%s)", host, why)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 256<<20))
	SetHostDown(host, false)
	if After != nil {
		After(parent, req, res, len(data))
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		e := Upstream(res.StatusCode, "%s returned HTTP %d", host, res.StatusCode)
		e.Body = data[:min(len(data), bodyKept)]
		return nil, e
	}
	if err != nil && parent.Err() != nil {
		return nil, fmt.Errorf("%s: %w", host, parent.Err())
	}
	if err != nil {
		return nil, Upstream(0, "%s couldn't be reached (%s)", host, err.Error())
	}
	return data, nil
}

// GetJSON fetches url and decodes its JSON body into out.
func GetJSON(ctx context.Context, rawURL string, headers Headers, out any) error {
	data, err := Get(ctx, rawURL, headers)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		u, _ := url.Parse(rawURL)
		return Upstream(0, "%s sent a reply that isn't JSON", u.Host)
	}
	return nil
}

// ---------- cache ----------

type entry struct {
	at      time.Time
	pending bool
	done    chan struct{}
	val     any
	err     error
}

// Cache is a bounded TTL cache with in-flight de-duplication, so ten charts asking for the
// same thing make one request. The oldest entries go first when it fills.
type Cache struct {
	mu    sync.Mutex
	max   int
	items map[string]*entry
	order []string
}

// NewCache makes a cache holding at most max entries.
func NewCache(max int) *Cache { return &Cache{max: max, items: map[string]*entry{}} }

// Shared is the process-wide cache the providers use (400 entries, as in the Node app).
var Shared = NewCache(400)

// Cached returns the cached value for key if younger than ttl, or runs fn once for all
// concurrent callers. Errors are never cached.
func Cached[T any](c *Cache, key string, ttl time.Duration, fn func() (T, error)) (T, error) {
	key = cacheKey(key)
	c.mu.Lock()
	if e, ok := c.items[key]; ok {
		if e.pending {
			c.mu.Unlock()
			<-e.done
			return as[T](e.val, e.err)
		}
		if time.Since(e.at) < ttl {
			c.mu.Unlock()
			return as[T](e.val, nil)
		}
	}
	if len(c.items) >= c.max {
		c.evict()
	}
	e := &entry{at: time.Now(), pending: true, done: make(chan struct{})}
	c.items[key] = e
	c.order = append(c.order, key)
	c.mu.Unlock()

	v, err := fn()

	c.mu.Lock()
	e.val, e.err, e.pending, e.at = v, err, false, time.Now()
	if err != nil {
		if c.items[key] == e {
			delete(c.items, key)
		}
	}
	c.mu.Unlock()
	close(e.done)
	return v, err
}

// Joined runs fn once for all concurrent callers of key, as Cached does, and keeps nothing once it has
// settled: for answers seldom asked for twice, such as a page of bars before a time, which would push out the
// entries that are read again.
func Joined[T any](c *Cache, key string, fn func() (T, error)) (T, error) {
	key = cacheKey(key)
	c.mu.Lock()
	if e, ok := c.items[key]; ok && e.pending {
		c.mu.Unlock()
		<-e.done
		return as[T](e.val, e.err)
	}
	e := &entry{at: time.Now(), pending: true, done: make(chan struct{})}
	c.items[key] = e // not in order: it leaves when it settles, not by eviction
	c.mu.Unlock()

	v, err := fn()

	c.mu.Lock()
	e.val, e.err, e.pending = v, err, false
	if c.items[key] == e {
		delete(c.items, key)
	}
	c.mu.Unlock()
	close(e.done)
	return v, err
}

// Forget drops key from the cache.
func (c *Cache) Forget(key string) {
	key = cacheKey(key)
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
}

// ForgetSettled drops key's answer from the cache, and leaves a fetch of it that is under way for those who
// wait for it and for whoever asks next.
func (c *Cache) ForgetSettled(key string) {
	key = cacheKey(key)
	c.mu.Lock()
	if e, ok := c.items[key]; ok && !e.pending {
		delete(c.items, key)
	}
	c.mu.Unlock()
}

// ForgetPrefix drops every entry whose key starts with prefix. One that is being fetched answers those who wait
// for it, and isn't kept.
func (c *Cache) ForgetPrefix(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.items {
		if strings.HasPrefix(k, prefix) {
			delete(c.items, k)
		}
	}
}

// Keys is every key the cache holds now, redacted as they are kept.
func (c *Cache) Keys() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.items))
	for k := range c.items {
		out = append(out, k)
	}
	return out
}

// evict drops settled entries, oldest first, until the cache is at 90% (caller holds mu).
func (c *Cache) evict() {
	keep := c.order[:0]
	for _, k := range c.order {
		e, ok := c.items[k]
		if !ok {
			continue
		}
		if len(c.items) >= c.max*9/10 && !e.pending {
			delete(c.items, k)
			continue
		}
		keep = append(keep, k)
	}
	c.order = keep
}

func as[T any](v any, err error) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	if v == nil {
		return zero, nil
	}
	return v.(T), nil
}
