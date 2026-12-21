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
		b.tokens = math.Min(b.lim.room(), b.tokens+float64(b.lim.N)*el.Seconds()/b.lim.Per.Seconds())
	}
	b.at = now
}

// room is how many tokens l's bucket holds.
func (l Limit) room() float64 {
	if l.Burst > 0 {
		return float64(l.Burst)
	}
	return float64(l.N)
}

// until is how long until the bucket holds w tokens.
func (b *bucket) until(w float64) time.Duration {
	if b.tokens >= w {
		return 0
	}
	return time.Duration(math.Ceil((w - b.tokens) / float64(b.lim.N) * float64(b.lim.Per)))
}

// waiter is one request waiting for its source. p is ctx's priority when the queue was last sorted; a chart
// joining the request's shared fetch raises ctx's (priorityBox), and the next sort reads it.
type waiter struct {
	ctx context.Context
	p   Priority
	seq uint64
}

// sourceState is one source's buckets, budgets and queue.
type sourceState struct {
	id, name string
	byHost   bool      // a refusal rests the host that answered, not the whole source (Declaration.RestByHost)
	checked  time.Time // when the declaration was last read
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

// resort orders the queue by each waiter's priority as it is now, so whichever waiter looks next sees a raise
// at once, not only after the raised waiter has run. A new first waiter is woken to set its own timer.
func (s *sourceState) resort() {
	if len(s.queue) == 0 {
		return
	}
	first := s.queue[0]
	for _, w := range s.queue {
		w.p = PriorityOf(w.ctx)
	}
	slices.SortStableFunc(s.queue, byPriority)
	if s.queue[0] != first {
		s.wake()
	}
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

// refresh reads source's declaration, at most once a second (a key's plan is in the key store): its state is made
// from it on first use and again when the declared limits change (a new plan). The caller doesn't hold mu, since the
// key store may keep it waiting.
func (l *Limiter) refresh(source string) {
	p := lookup(source)
	if p == nil {
		return
	}
	l.mu.Lock()
	now := l.clock.Now()
	st := l.sources[source]
	known := st != nil && now.Sub(st.checked) < time.Second && !now.Before(st.checked)
	l.mu.Unlock()
	if known {
		return
	}
	d := declared(p)
	l.mu.Lock()
	defer l.mu.Unlock()
	st = l.sources[source]
	if st != nil && slices.Equal(st.limits, d.Limits) {
		st.checked = now
		return
	}
	next := &sourceState{id: source, name: d.Name, byHost: d.RestByHost, checked: now, limits: slices.Clone(d.Limits), kick: make(chan struct{})}
	for _, lim := range d.Limits {
		if lim.Per <= 0 || lim.N <= 0 {
			continue
		}
		if lim.Budget {
			next.budgets = append(next.budgets, lim)
		} else {
			next.buckets = append(next.buckets, &bucket{lim: lim, tokens: lim.room(), at: now})
		}
	}
	if st != nil {
		next.queue = st.queue
		st.wake()
	}
	l.sources[source] = next
}

// recheck has the next request read source's declaration again.
func (l *Limiter) recheck(source string) {
	l.mu.Lock()
	if st := l.sources[source]; st != nil {
		st.checked = time.Time{}
	}
	l.mu.Unlock()
}

// state is source's state as refresh left it, nil for a source nobody declared (caller holds mu).
func (l *Limiter) state(source string) *sourceState {
	if lookup(source) == nil {
		return nil
	}
	return l.sources[source]
}

// Wait blocks until a request of weight to source may go, or ctx ends. A source that is resting, or whose
// budget is used up, is an error at once, so the chain's next source is asked instead.
func (l *Limiter) Wait(ctx context.Context, source string, weight int) error {
	return l.wait(ctx, source, "", weight)
}

// wait is Wait for a request to host, which may rest on its own while the source's other hosts serve.
func (l *Limiter) wait(ctx context.Context, source, host string, weight int) error {
	if weight < 1 {
		weight = 1
	}
	if r, ok := restOf(source, host); ok {
		return restError(source, host, r)
	}
	p := PriorityOf(ctx)
	l.refresh(source)
	l.mu.Lock()
	now := l.clock.Now()
	st := l.state(source)
	if st == nil {
		l.mu.Unlock()
		return nil
	}
	symbol := symbolOf(ctx)
	if err := l.overBudget(st, p, symbol, now); err != nil {
		l.mu.Unlock()
		return err
	}
	l.seq++
	w := &waiter{ctx: ctx, p: p, seq: l.seq}
	at, _ := slices.BinarySearchFunc(st.queue, w, byPriority)
	st.queue = slices.Insert(st.queue, at, w)
	st.wake() // a new first waiter sets its own timer
	for {
		now = l.clock.Now()
		st = l.sources[source]
		st.resort()
		p = w.p
		var timer <-chan time.Time
		if st.queue[0] == w {
			var d time.Duration
			reserve := 0.0
			if p == PriorityBackfill {
				reserve = 1 // backfill never takes a source's last request
			}
			for _, b := range st.buckets {
				b.refill(now)
				d = max(d, b.until(math.Min(float64(weight)+reserve, b.lim.room())))
			}
			if d == 0 {
				for _, b := range st.buckets {
					b.tokens -= math.Min(float64(weight), b.lim.room())
				}
				st.remove(w)
				u := l.usage
				l.mu.Unlock()
				u.addAt(source, 1, 0, now)
				if symbol != "" {
					u.addSymbol(source, symbol, now)
				}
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
		l.refresh(source)
		l.mu.Lock()
	}
}

func byPriority(a, b *waiter) int {
	if a.p != b.p {
		return int(a.p) - int(b.p)
	}
	return int(a.seq) - int(b.seq)
}

// wakeAll has every waiter look at its priority again.
func (l *Limiter) wakeAll() {
	l.mu.Lock()
	for _, st := range l.sources {
		st.wake()
	}
	l.mu.Unlock()
}

// overBudget is the error for a request st's daily or monthly budget has no room for; backfill stops at 90%
// of a budget, leaving the rest for charts (caller holds mu).
func (l *Limiter) overBudget(st *sourceState, p Priority, symbol string, now time.Time) error {
	for _, b := range st.budgets {
		if b.Symbols {
			if symbol != "" && l.usage.symbols(st.id, symbol, now) >= b.N {
				return budgetError(st.name, b, now)
			}
			continue
		}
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
	switch {
	case b.Per >= 28*24*time.Hour:
		per, next = "a month", time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	case b.Per != 24*time.Hour:
		// Usage counts by the UTC day and month: a budget of another length under a month is counted by the day.
		per = "a day (counted by the day for a budget of " + b.Per.String() + ")"
	}
	if b.Bytes {
		what = "bytes"
	}
	if b.Symbols {
		what = "symbols"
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

type symbolKey struct{}

// withSymbol is ctx for a request about symbol, which a limit in distinct symbols counts.
func withSymbol(ctx context.Context, symbol string) context.Context {
	return context.WithValue(ctx, symbolKey{}, symbol)
}

func symbolOf(ctx context.Context) string {
	s, _ := ctx.Value(symbolKey{}).(string)
	return s
}

// Observe reads what a source's answer says of its limits: Retry-After on a 429, Binance's 418 (a ban, two
// minutes when it doesn't say), Binance's used weight, and a provider's own count of a quota.
func (l *Limiter) Observe(source string, h http.Header, status int) { l.observe(source, "", h, status) }

// observe is Observe for an answer from host: a source that rests by host rests that host only.
func (l *Limiter) observe(source, host string, h http.Header, status int) {
	l.refresh(source)
	l.mu.Lock()
	now := l.clock.Now()
	st := l.state(source)
	if st == nil {
		l.mu.Unlock()
		return
	}
	name := st.name
	if !st.byHost {
		host = ""
	}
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
			if !b.Bytes && !b.Symbols {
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
	if host != "" {
		why = host + ": " + why
	}
	restFor(source, host, now.Add(d), why, status)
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
func (l *Limiter) Rest(source string, until time.Time, why string) {
	restFor(source, "", until, why, 429)
}

// available is the fewest tokens any of source's buckets holds now.
func (l *Limiter) available(source string) float64 {
	l.refresh(source)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock.Now()
	st := l.state(source)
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
		return ActiveLimiter().wait(ctx, src, req.URL.Hostname(), weightOf(src, req))
	}
	httpx.After = func(ctx context.Context, req *http.Request, res *http.Response, n int) {
		if src := sourceFor(ctx, req.URL.Hostname()); src != "" {
			l := ActiveLimiter()
			l.observe(src, req.URL.Hostname(), res.Header, res.StatusCode)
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
			for _, h := range p.Declare(nil).Hosts {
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
	case "binance", "binance-us":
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
			// By the bars asked for (Binance's futures documentation): under 100, 1; under 500, 2; up to 1,000, 5.
			switch n, err := strconv.Atoi(req.URL.Query().Get("limit")); {
			case err != nil:
				return 5
			case n < 100:
				return 1
			case n < 500:
				return 2
			case n <= 1000:
				return 5
			}
			return 10
		}
	}
	return 1
}

// ---------- rests ----------

// Rest is a source, or one host of it, refusing requests until a time.
type Rest struct {
	Source, Why string
	Host        string // the one host that rests; "" when the whole source does
	Until       time.Time
}

// restKey is where resting keeps source's rest, or its host's.
func restKey(source, host string) string {
	if host == "" {
		return source
	}
	return source + "@" + host
}

// restFor rests source, or only its host when host isn't "", until until (resting, in feeds.go, holds every
// rest but Yahoo's whole-source one, which is yahooDownUntil as before). A time already past ends the rest.
func restFor(source, host string, until time.Time, why string, status int) {
	if source == "yahoo" && host == "" {
		yahooDownUntil.Store(until.UnixMilli())
		return
	}
	restMu.Lock()
	defer restMu.Unlock()
	if !until.After(time.Now()) {
		delete(resting, restKey(source, host))
		return
	}
	resting[restKey(source, host)] = rest{until, why, status}
}

// restOf is the rest a request to source's host meets now: the whole source's, else that host's alone
// (host "" asks for the whole source's only).
func restOf(source, host string) (rest, bool) {
	if source == "yahoo" {
		if until := yahooDownUntil.Load(); time.Now().UnixMilli() < until {
			return rest{time.UnixMilli(until), "Yahoo is rate limiting this address", 429}, true
		}
	}
	restMu.Lock()
	defer restMu.Unlock()
	now := time.Now()
	for _, k := range []string{source, restKey(source, host)} {
		if r, ok := resting[k]; ok && now.Before(r.until) && (k == source || host != "") {
			return r, true
		}
	}
	return rest{}, false
}

func restError(source, host string, r rest) error {
	name := source
	if p := lookup(source); p != nil {
		name = p.Declare(nil).Name
	}
	if host != "" {
		name += " (" + host + ")"
	}
	return httpx.Upstream(r.status, "%s is resting until %s (%s)", name, r.until.UTC().Format("15:04:05 UTC"), r.why)
}

// Resting is every source and host resting now, with the time it comes back.
func Resting() []Rest {
	var out []Rest
	if until := yahooDownUntil.Load(); time.Now().UnixMilli() < until {
		out = append(out, Rest{Source: "yahoo", Why: "Yahoo is rate limiting this address", Until: time.UnixMilli(until)})
	}
	restMu.Lock()
	now := time.Now()
	for k, r := range resting {
		if now.Before(r.until) {
			id, host, _ := strings.Cut(k, "@")
			out = append(out, Rest{Source: id, Host: host, Why: r.why, Until: r.until})
		}
	}
	restMu.Unlock()
	slices.SortFunc(out, func(a, b Rest) int { return strings.Compare(a.Source+"@"+a.Host, b.Source+"@"+b.Host) })
	return out
}
