package providers

import "context"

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

// PriorityOf is ctx's priority, PriorityChart when unset.
func PriorityOf(ctx context.Context) Priority {
	if p, ok := ctx.Value(priorityKey{}).(Priority); ok {
		return p
	}
	return PriorityChart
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
