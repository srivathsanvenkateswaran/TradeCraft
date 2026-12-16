package series

import "context"

// extendedKey is the context's key of a request for bars that wants the pre- and post-market sessions too.
type extendedKey struct{}

// WithExtended is ctx for a request for bars that asks for the pre- and post-market sessions as well as the
// regular one (TradingView's "Extended trading hours"). The option travels in the context because every path
// that loads bars ends in the same two calls, which have no place for it. Only bars within the day of an
// exchange that has those sessions are asked for differently: any other request is the one without it.
func WithExtended(ctx context.Context) context.Context {
	return context.WithValue(ctx, extendedKey{}, true)
}

// Extended reports whether ctx asks for the pre- and post-market sessions too (WithExtended).
func Extended(ctx context.Context) bool {
	on, _ := ctx.Value(extendedKey{}).(bool)
	return on
}
