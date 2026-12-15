package providers

import (
	"context"
	"sync"
	"sync/atomic"
)

// Priority is how urgent a request is when its source is short of requests (the data design's order).
type Priority int

const (
	PriorityChart Priority = iota // a chart the user is looking at
	PriorityLive
	PriorityWatchlist
	PriorityAlerts
	PriorityScreener // screener and heatmap
	PriorityBackfill
)

type priorityKey struct{}
type sourceKey struct{}

// WithPriority is ctx with the priority of the requests made with it.
func WithPriority(ctx context.Context, p Priority) context.Context {
	return context.WithValue(ctx, priorityKey{}, p)
}

// PriorityOf is ctx's priority, PriorityChart when unset. A fetch shared through the cache has the highest
// priority of the callers waiting for it (sharePriority).
func PriorityOf(ctx context.Context) Priority {
	if b, ok := ctx.Value(boxKey{}).(*priorityBox); ok {
		return Priority(b.p.Load())
	}
	if p, ok := ctx.Value(priorityKey{}).(Priority); ok {
		return p
	}
	return PriorityChart
}

// priorityBox is the priority of one shared fetch, raised by each caller that joins it.
type priorityBox struct {
	p       atomic.Int32
	callers int // under boxMu
}

type boxKey struct{}

var (
	boxMu sync.Mutex
	boxes = map[string]*priorityBox{}
)

// sharePriority is ctx for the fetch of key, which callers asking for key at the same time share through
// the cache: they share a box with the highest of their priorities, so a chart joining a watchlist's fetch
// doesn't wait at the watchlist's priority. Each caller's ctx carries the box, as any of them may be the one
// that reaches the cache first and fetches. release ends the caller's part; the box goes with the last one.
func sharePriority(ctx context.Context, key string) (_ context.Context, release func()) {
	p := PriorityOf(ctx)
	boxMu.Lock()
	b, joined := boxes[key]
	if !joined {
		b = &priorityBox{}
		b.p.Store(int32(p))
		boxes[key] = b
	}
	b.callers++
	boxMu.Unlock()
	if joined {
		for {
			old := b.p.Load()
			if int32(p) >= old {
				break
			}
			if b.p.CompareAndSwap(old, int32(p)) {
				ActiveLimiter().wakeAll()
				break
			}
		}
	}
	return context.WithValue(ctx, boxKey{}, b), func() {
		boxMu.Lock()
		if b.callers--; b.callers == 0 {
			delete(boxes, key)
		}
		boxMu.Unlock()
	}
}

// orPriority is ctx with priority p unless it has one already.
func orPriority(ctx context.Context, p Priority) context.Context {
	if _, ok := ctx.Value(priorityKey{}).(Priority); ok {
		return ctx
	}
	return WithPriority(ctx, p)
}

// WithSource is ctx with the provider whose limiter the requests made with it wait on.
func WithSource(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, sourceKey{}, id)
}

// sourceOf is ctx's provider, "" when unset.
func sourceOf(ctx context.Context) string {
	id, _ := ctx.Value(sourceKey{}).(string)
	return id
}

type freshKey struct{}

// Fresh is ctx for a request of bars that must not be answered from the cache: the hub's request for a
// stream's last bars after the stream was down, which an answer from before the drop wouldn't repair. The
// answer it brings is the cache's for the requests after it.
func Fresh(ctx context.Context) context.Context { return context.WithValue(ctx, freshKey{}, true) }

// IsFresh is whether ctx was made by Fresh.
func IsFresh(ctx context.Context) bool {
	fresh, _ := ctx.Value(freshKey{}).(bool)
	return fresh
}
