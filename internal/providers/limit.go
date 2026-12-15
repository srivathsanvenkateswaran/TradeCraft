package providers

// One limiter per source (the data design's "Rate limits: one hub per data folder"): every request httpx
// sends for a declared provider waits on its token buckets, set below the published limits, in priority
// order; daily and monthly budgets are counted in usage.json; a source that refuses (Retry-After, Binance's
// 418, Yahoo's 429) rests, and the chain's next source serves meanwhile.

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tradecraft/internal/httpx"
)

// ErrBusy is a background request turned away so that it doesn't take what a more urgent one needs.
var ErrBusy = errors.New("the source is busy with more urgent requests")

// clock is the limiter's time, which tests move by hand.
type clock interface {
	Now() time.Time
	At(t time.Time) <-chan time.Time // fires at t, at once when t has passed
}

type realClock struct{}

func (realClock) Now() time.Time                  { return time.Now() }
func (realClock) At(t time.Time) <-chan time.Time { return time.After(time.Until(t)) }

// bucket is one limit's tokens: N, refilled evenly over Per.
type bucket struct {
	lim    Limit
	tokens float64
	at     time.Time
}

func (b *bucket) refill(now time.Time) {
	if el := now.Sub(b.at); el > 0 {
		b.tokens = math.Min(float64(b.lim.N), b.tokens+float64(b.lim.N)*el.Seconds()/b.lim.Per.Seconds())
	}
	b.at = now
}

// until is how long until the bucket holds w tokens.
func (b *bucket) until(w float64) time.Duration {
	if b.tokens >= w {
		return 0
	}
	return time.Duration(math.Ceil((w - b.tokens) / float64(b.lim.N) * float64(b.lim.Per)))
}

// waiter is one request waiting for its source.
type waiter struct {
	p   Priority
	seq uint64
}

// sourceState is one source's buckets, budgets and queue.
type sourceState struct {
	id, name string
	limits   []Limit
	buckets  []*bucket
	budgets  []Limit
	queue    []*waiter // by priority, then arrival
	kick     chan struct{}
}

func (s *sourceState) wake() {
	close(s.kick)
	s.kick = make(chan struct{})
}

func (s *sourceState) remove(w *waiter) {
	s.queue = slices.DeleteFunc(s.queue, func(x *waiter) bool { return x == w })
	s.wake()
}

// Limiter is one token bucket per (source, limit) and the budgets. Wait blocks until the request may go,
// lower priorities waiting while a higher one waits for the same source; PriorityBackfill gives up with
// ErrBusy instead of waiting behind anything.
type Limiter struct {
	mu      sync.Mutex
	usage   *Usage
	clock   clock
	sources map[string]*sourceState
	seq     uint64
}

// NewLimiter is a limiter counting its budgets in u (in memory when nil).
func NewLimiter(u *Usage) *Limiter { return newLimiter(u, realClock{}) }

func newLimiter(u *Usage, c clock) *Limiter {
	if u == nil {
		u = memUsage()
	}
	return &Limiter{usage: u, clock: c, sources: map[string]*sourceState{}}
}

// Usage is the counts the limiter keeps.
func (l *Limiter) Usage() *Usage { return l.usage }

// state is source's state, made from its declaration on first use and again when the declared limits
// change (a new plan); nil for a source nobody declared (caller holds mu).
func (l *Limiter) state(source string, now time.Time) *sourceState {
	p := lookup(source)
	if p == nil {
		return nil
	}
	d := declared(p)
	st := l.sources[source]
	if st != nil && slices.Equal(st.limits, d.Limits) {
		return st
	}
	next := &sourceState{id: source, name: d.Name, limits: slices.Clone(d.Limits), kick: make(chan struct{})}
	for _, lim := range d.Limits {
		if lim.Per <= 0 || lim.N <= 0 {
			continue
		}
		if lim.Budget {
			next.budgets = append(next.budgets, lim)
		} else {
			next.buckets = append(next.buckets, &bucket{lim: lim, tokens: float64(lim.N), at: now})
		}
	}
	if st != nil {
		next.queue = st.queue
		st.wake()
	}
	l.sources[source] = next
	return next
}

// Wait blocks until a request of weight to source may go, or ctx ends. A source that is resting, or whose
// budget is used up, is an error at once, so the chain's next source is asked instead.
func (l *Limiter) Wait(ctx context.Context, source string, weight int) error {
	if weight < 1 {
		weight = 1
	}
	if r, ok := restOf(source); ok {
		return restError(source, r)
	}
	p := PriorityOf(ctx)
	l.mu.Lock()
	now := l.clock.Now()
	st := l.state(source, now)
	if st == nil {
		l.mu.Unlock()
		return nil
	}
	if err := l.overBudget(st, p, now); err != nil {
		l.mu.Unlock()
		return err
	}
	l.seq++
	w := &waiter{p: p, seq: l.seq}
	at, _ := slices.BinarySearchFunc(st.queue, w, func(a, b *waiter) int {
		if a.p != b.p {
			return int(a.p) - int(b.p)
		}
		return int(a.seq) - int(b.seq)
	})
	st.queue = slices.Insert(st.queue, at, w)
	st.wake() // a new first waiter sets its own timer
	for {
		now = l.clock.Now()
		st = l.state(source, now)
		var timer <-chan time.Time
		if st.queue[0] == w {
			var d time.Duration
			reserve := 0.0
			if p == PriorityBackfill {
				reserve = 1 // backfill never takes a source's last request
			}
			for _, b := range st.buckets {
				b.refill(now)
				d = max(d, b.until(math.Min(float64(weight), float64(b.lim.N))+reserve))
			}
			if d == 0 {
				for _, b := range st.buckets {
					b.tokens -= math.Min(float64(weight), float64(b.lim.N))
				}
				st.remove(w)
				u := l.usage
				l.mu.Unlock()
				u.addAt(source, 1, 0, now)
				return nil
			}
			if p == PriorityBackfill {
				st.remove(w)
				l.mu.Unlock()
				return ErrBusy
			}
			timer = l.clock.At(now.Add(d))
		} else if p == PriorityBackfill {
			st.remove(w)
			l.mu.Unlock()
			return ErrBusy
		}
		kick := st.kick
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			l.mu.Lock()
			l.sources[source].remove(w)
			l.mu.Unlock()
			return ctx.Err()
		case <-timer:
		case <-kick:
		}
		l.mu.Lock()
	}
}

// overBudget is the error for a request st's daily or monthly budget has no room for; backfill stops at 90%
// of a budget, leaving the rest for charts (caller holds mu).
func (l *Limiter) overBudget(st *sourceState, p Priority, now time.Time) error {
	for _, b := range st.budgets {
		n, bytes := l.usage.counts(st.id, b.Per, now)
		used, room := n+1, int64(b.N)
		if b.Bytes {
			used = bytes
		}
		if p == PriorityBackfill && used > room*9/10 {
			return ErrBusy
		}
		if used > room || b.Bytes && used >= room {
			return budgetError(st.name, b, now)
		}
	}
	return nil
}

func budgetError(name string, b Limit, now time.Time) error {
	now = now.UTC()
	what, per, next := "requests", "a day", time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)
	if b.Per >= 28*24*time.Hour {
		per, next = "a month", time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	}
	if b.Bytes {
		what = "bytes"
	}
	return httpx.Upstream(429, "%s's %s %s %s are used up; it counts again from %s", name, thousands(b.N), what, per,
		next.Format("15:04 UTC on 2 January"))
}

// thousands is n with commas: 1,000.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Observe reads what a source's answer says of its limits: Retry-After on a 429, Binance's 418 (a ban, two
// minutes when it doesn't say), Binance's used weight, and a provider's own count of a quota.
func (l *Limiter) Observe(source string, h http.Header, status int) {
	l.mu.Lock()
	now := l.clock.Now()
	st := l.state(source, now)
	if st == nil {
		l.mu.Unlock()
		return
	}
	name := st.name
	if v := h.Get("X-Mbx-Used-Weight-1m"); v != "" {
		if used, err := strconv.Atoi(v); err == nil {
			for _, b := range st.buckets {
				if b.lim.Weight && b.lim.Per == time.Minute {
					b.refill(now)
					b.tokens = math.Min(b.tokens, float64(b.lim.N-used))
				}
			}
		}
	}
	limit, e1 := strconv.Atoi(h.Get("X-Ratelimit-Limit"))
	left, e2 := strconv.Atoi(h.Get("X-Ratelimit-Remaining"))
	budgets := st.budgets
	l.mu.Unlock()
	if e1 == nil && e2 == nil && limit >= left {
		for _, b := range budgets {
			if !b.Bytes {
				l.usage.setAtLeast(source, b.Per, int64(limit-left), now)
			}
		}
	}
	if status != 429 && status != 418 {
		return
	}
	d, ok := retryAfter(h.Get("Retry-After"), now)
	switch {
	case status == 418 && !ok:
		d, ok = 2*time.Minute, true
	case !ok:
		return // a 429 that doesn't say for how long: the source's own rule decides (Yahoo's, a key's minute)
	}
	why := name + " asked to wait (HTTP 429)"
	if status == 418 {
		why = name + " has banned this address for a while (HTTP 418)"
	}
	restFor(source, now.Add(d), why, status)
}

// retryAfter reads a Retry-After value: seconds, or an HTTP date.
func retryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if s, err := strconv.Atoi(v); err == nil && s >= 0 {
		return time.Duration(s) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(0, t.Sub(now)), true
	}
	return 0, false
}

// Received counts n bytes of an answer from source, for budgets kept in bytes.
func (l *Limiter) Received(source string, n int) {
	if n > 0 && lookup(source) != nil {
		l.usage.addAt(source, 0, int64(n), l.clock.Now())
	}
}

// Rest has source refuse requests until until, saying why; a time already past ends a rest.
func (l *Limiter) Rest(source string, until time.Time, why string) { restFor(source, until, why, 429) }

// available is the fewest tokens any of source's buckets holds now.
func (l *Limiter) available(source string) float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock.Now()
	st := l.state(source, now)
	if st == nil {
		return math.Inf(1)
	}
	least := math.Inf(1)
	for _, b := range st.buckets {
		b.refill(now)
		least = math.Min(least, b.tokens)
	}
	return least
}

// queued is how many requests wait for source.
func (l *Limiter) queued(source string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if st := l.sources[source]; st != nil {
		return len(st.queue)
	}
	return 0
}

// ---------- the process's limiter ----------

var active atomic.Pointer[Limiter]

func init() {
	active.Store(NewLimiter(nil))
	httpx.Before = func(ctx context.Context, req *http.Request) error {
		src := sourceFor(ctx, req.URL.Hostname())
		if src == "" {
			return nil
		}
		return ActiveLimiter().Wait(ctx, src, weightOf(src, req))
	}
	httpx.After = func(ctx context.Context, req *http.Request, res *http.Response, n int) {
		if src := sourceFor(ctx, req.URL.Hostname()); src != "" {
			l := ActiveLimiter()
			l.Observe(src, res.Header, res.StatusCode)
			l.Received(src, n)
		}
	}
}

// ActiveLimiter is the limiter every request of the process waits on.
func ActiveLimiter() *Limiter { return active.Load() }

// SetLimiter makes l the limiter every request waits on: the app's, with usage.json in its data folder, or
// the CLI's own.
func SetLimiter(l *Limiter) { active.Store(l) }

// hostSources is each declared host's provider, made again when the registry changes.
var hostSources atomic.Pointer[map[string]string]

// sourceFor is the provider a request to host is for: the one that declares the host, else the one on ctx.
func sourceFor(ctx context.Context, host string) string {
	m := hostSources.Load()
	if m == nil {
		built := map[string]string{}
		for _, p := range All() {
			for _, h := range declared(p).Hosts {
				built[h] = p.ID()
			}
		}
		hostSources.Store(&built)
		m = &built
	}
	if id, ok := (*m)[host]; ok {
		return id
	}
	return sourceOf(ctx)
}

// weightOf is a request's weight for a source counted in weight (Binance's, from its documentation), 1 for
// every other.
func weightOf(source string, req *http.Request) int {
	switch source {
	case "binance":
		q := req.URL.Query()
		switch req.URL.Path {
		case "/api/v3/klines", "/api/v3/ticker/bookTicker":
			return 2
		case "/api/v3/exchangeInfo":
			return 20
		case "/api/v3/ticker/24hr":
			if q.Get("symbol") != "" {
				return 2
			}
			if s := q.Get("symbols"); s != "" {
				switch n := strings.Count(s, ",") + 1; {
				case n <= 20:
					return 2
				case n <= 100:
					return 40
				}
			}
			return 80
		}
	case "binance-futures":
		if req.URL.Path == "/fapi/v1/klines" {
			return 5
		}
	}
	return 1
}

// ---------- rests ----------

// Rest is a source refusing requests until a time.
type Rest struct {
	Source, Why string
	Until       time.Time
}

// restFor rests source until until (resting, in feeds.go, holds every source's rest but Yahoo's, which is
// yahooDownUntil as before).
func restFor(source string, until time.Time, why string, status int) {
	if source == "yahoo" {
		yahooDownUntil.Store(until.UnixMilli())
		return
	}
	restMu.Lock()
	defer restMu.Unlock()
	if !until.After(time.Now()) {
		delete(resting, source)
		return
	}
	resting[source] = rest{until, why, status}
}

// restOf is source's rest, if it rests now.
func restOf(source string) (rest, bool) {
	if source == "yahoo" {
		if until := yahooDownUntil.Load(); time.Now().UnixMilli() < until {
			return rest{time.UnixMilli(until), "Yahoo is rate limiting this address", 429}, true
		}
		return rest{}, false
	}
	restMu.Lock()
	defer restMu.Unlock()
	r, ok := resting[source]
	if ok && time.Now().Before(r.until) {
		return r, true
	}
	return rest{}, false
}

func restError(source string, r rest) error {
	name := source
	if p := lookup(source); p != nil {
		name = declared(p).Name
	}
	return httpx.Upstream(r.status, "%s is resting until %s (%s)", name, r.until.UTC().Format("15:04:05 UTC"), r.why)
}

// Resting is every source resting now, with the time it comes back.
func Resting() []Rest {
	var out []Rest
	if r, ok := restOf("yahoo"); ok {
		out = append(out, Rest{"yahoo", r.why, r.until})
	}
	restMu.Lock()
	now := time.Now()
	for id, r := range resting {
		if now.Before(r.until) {
			out = append(out, Rest{id, r.why, r.until})
		}
	}
	restMu.Unlock()
	slices.SortFunc(out, func(a, b Rest) int { return strings.Compare(a.Source, b.Source) })
	return out
}
