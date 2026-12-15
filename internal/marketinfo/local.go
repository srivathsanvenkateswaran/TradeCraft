package marketinfo

// Local is market.Source in process: every panel's data from the data design's source chains. A feature asks
// the providers of its chain in rank order (providers.ChainFor: keyless sources and those whose keys are set)
// and stops at the first that answers; a source that rests is passed over, one that fails is too, and the
// answer names the source that served. When none is left, Missing says what is missing and why: which source
// rests and until when, or which free key would fill it.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/providers"
)

// Local serves market.Source from the providers. The zero value isn't ready: use NewLocal.
type Local struct {
	// Now is the clock the calendars' weeks and the market's status are read by.
	Now func() time.Time
	// Zone is the user's time zone, whose Monday starts a calendar's default week; nil is the machine's.
	Zone *time.Location
	// Screener and Heatmap serve Screen and Heatmap (providers.Screen and providers.Heatmap).
	Screener func(ctx context.Context, q market.ScreenQuery) (market.ScreenPage, error)
	Heatmaps func(ctx context.Context, q market.HeatmapQuery) (market.HeatmapPage, error)
}

var _ market.Source = (*Local)(nil)

// NewLocal is a Local on the wall clock. One serves a whole process: the server's routes and every shell.
func NewLocal() *Local {
	return &Local{Now: time.Now, Screener: providers.Screen, Heatmaps: providers.Heatmap}
}

// Screen is a page of a market's screener.
func (l *Local) Screen(ctx context.Context, q market.ScreenQuery) (market.ScreenPage, error) {
	ctx = providers.OrPriority(ctx, providers.PriorityScreener)
	if l.Screener == nil {
		return market.ScreenPage{Columns: []market.Column{}, Rows: []market.ScreenRow{},
			Missing: &market.Missing{What: "The screener", Why: "This program has no screener."}}, nil
	}
	return l.Screener(ctx, q)
}

// Heatmap is a market's heatmap.
func (l *Local) Heatmap(ctx context.Context, q market.HeatmapQuery) (market.HeatmapPage, error) {
	ctx = providers.OrPriority(ctx, providers.PriorityScreener)
	if l.Heatmaps == nil {
		return market.HeatmapPage{Tiles: []market.HeatTile{}, Missing: &market.Missing{What: "The heatmap", Why: "This program has no heatmap."}}, nil
	}
	return l.Heatmaps(ctx, q)
}

// panel is ctx for a panel's requests: behind the charts on screen, at p unless the caller set a priority. It
// ends with the caller, so that one gone asks nothing more; a fetch other callers share is detached where it is
// shared (refCached, shared).
func panel(ctx context.Context, p providers.Priority) context.Context {
	return providers.OrPriority(ctx, p)
}

// shared is ctx for a call into a cache other callers share: not cancelled with this caller.
func shared(ctx context.Context) context.Context { return context.WithoutCancel(ctx) }

func (l *Local) now() time.Time {
	if l.Now == nil {
		return time.Now()
	}
	return l.Now()
}

// chainOf is the ids of the providers serving class and kind, in rank order. interactive leaves out the
// background-only sources (Tiingo).
func chainOf(class providers.AssetClass, kind providers.Kind, interactive bool) []string {
	var ids []string
	for _, p := range providers.ChainFor(class, kind, interactive) {
		ids = append(ids, p.ID())
	}
	return ids
}

// served is what a chain answered: the first answer, which source gave it, and what the sources before it
// said.
type served[T any] struct {
	value  T
	by     string // the provider id, "" when none answered
	rests  []providers.Rest
	failed []string // "Finnhub: what went wrong"
}

// ask asks the providers of chain in order, each by its function in tries (a provider without one is passed
// over), and stops at the first answer that empty doesn't call empty. A provider that rests isn't asked.
func ask[T any](ctx context.Context, chain []string, tries map[string]func(ctx context.Context) (T, error), empty func(T) bool) served[T] {
	var out served[T]
	for _, id := range chain {
		fn := tries[id]
		if fn == nil {
			continue
		}
		if err := ctx.Err(); err != nil { // the caller is gone: nothing more is asked for it
			out.failed = append(out.failed, err.Error())
			return out
		}
		if r, ok := providers.RestOf(id); ok {
			out.rests = append(out.rests, r)
			continue
		}
		v, err := fn(ctx)
		if err != nil {
			if r, ok := providers.RestOf(id); ok {
				out.rests = append(out.rests, r)
			} else {
				out.failed = append(out.failed, providers.NameOf(id)+": "+providers.RedactText(err.Error()))
			}
			continue
		}
		if empty != nil && empty(v) {
			continue
		}
		out.value, out.by = v, id
		return out
	}
	return out
}

// missing is what an answer that came to nothing says: which source rests and until when, else what failed,
// else why (our words). provider is the one whose key would fill it, named only while its key isn't set.
func (s served[T]) missing(what, why, provider string) *market.Missing {
	m := &market.Missing{What: what, Why: why}
	switch {
	case len(s.rests) > 0:
		r := s.rests[0]
		m.Why = fmt.Sprintf("%s is resting until %s: %s.", providers.NameOf(r.Source), r.Until.UTC().Format("15:04 UTC"), strings.TrimSuffix(r.Why, "."))
		m.Until = r.Until
	case len(s.failed) > 0:
		m.Why = "No source answered. " + strings.Join(s.failed, "; ")
	}
	if provider != "" && !providers.KeySet(provider) {
		m.Provider = provider
	}
	return m
}

// lacking is a Missing for what no source of this program has: its words, and the key that would fill it while
// that key isn't set.
func lacking(what, why, provider string) *market.Missing {
	return served[struct{}]{}.missing(what, why, provider)
}

// resolve is symbol as TradeCraft names it, with the asset class whose chains serve it.
func resolve(ctx context.Context, symbol string) (providers.Symbol, providers.AssetClass, error) {
	s, err := providers.Resolve(ctx, symbol)
	if err != nil {
		return providers.Symbol{}, "", err
	}
	return s, providers.ClassOf(s), nil
}

// day is t's date at UTC midnight.
func day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
