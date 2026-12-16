package providers

import (
	"context"

	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

// Extended trading hours (TradingView's setting): a request made with series.WithExtended asks for the pre-
// and post-market bars too. Yahoo has them with includePrePost=true, and Alpaca and Massive send them
// anyway, where the bars outside 09:30 to 16:00 New York are otherwise left out (inUsSession). Nasdaq's
// chart has the regular session only, and stays what it is at the end of the chain.
//
// The option counts only where there is something to ask for: bars within the day of an exchange that has
// those sessions (sessions.Exchange.ExtendedHours). Every other request is the one without it, with the same
// address, the same place in the request cache and the same bars in the bar store. A request it counts for
// has its own place in the cache (":eth") and goes past the bar store, whose key has no session.

// extKey is the context's key of whether a request's bars include the pre- and post-market sessions:
// series.Extended as loadCandles settled it for the symbol and the interval.
type extKey struct{}

// extendedFor is whether ctx's request for s on tf asks for other bars than the regular session's.
func extendedFor(ctx context.Context, s Symbol, tf string) bool {
	return series.Extended(ctx) && series.IsIntraday(tf) && sessions.For(s.ID).ExtendedHours()
}

// extended is whether the request ctx belongs to includes the pre- and post-market sessions (loadCandles).
func extended(ctx context.Context) bool {
	on, _ := ctx.Value(extKey{}).(bool)
	return on
}

// prePost is Yahoo's includePrePost for ctx's request.
func prePost(ctx context.Context) string {
	if extended(ctx) {
		return "true"
	}
	return "false"
}

// inUsHours is whether a bar that opened at sec belongs in ctx's request: the regular session's, and with
// extended hours those from 04:00 to 20:00 New York as well.
func inUsHours(ctx context.Context, sec int64) bool {
	if !extended(ctx) {
		return inUsSession(sec)
	}
	local := ((sec-nyOffsetHours(sec)*3600)%86400 + 86400) % 86400
	return local >= 4*3600 && local < 20*3600
}
