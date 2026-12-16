package providers

import (
	"cmp"
	"errors"
	"slices"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// triedError is an error of a chart's load with the sources it tried (series.TriedOf). Its text and its
// status are the error's it wraps.
type triedError struct {
	err   error
	tried []series.Tried
}

func (e *triedError) Error() string         { return e.err.Error() }
func (e *triedError) Unwrap() error         { return e.err }
func (e *triedError) Tried() []series.Tried { return e.tried }

// notSet is how a source without its key went.
const notSet = "not set"

// needsKey is err for a symbol whose one source, the provider with the id, has no key.
func needsKey(id string, err error) error {
	return &triedError{err, []series.Tried{{Source: NameOf(id), ID: id, Why: notSet, NoKey: true}}}
}

// WithTried is err with the sources a request asked, for its message (series.TriedOf): its text and its status
// are err's.
func WithTried(err error, tried []series.Tried) error { return &triedError{err, tried} }

// PlainWhy is plainWhy for the requests outside this package that say which sources they asked.
func PlainWhy(err error) string { return plainWhy(err) }

// plainWhy is how a source that didn't serve went, in a few plain words for the chart's message. The
// technical reason stays in the error's text, the server's log and /api/health.
func plainWhy(err error) string {
	if err == nil {
		return "no data"
	}
	if errors.Is(err, ErrNoHistory) {
		return "no older bars"
	}
	var he *httpx.Error
	if errors.As(err, &he) {
		switch st := he.Status; {
		case st == 400 || st == 404:
			return "no such symbol"
		case st == 401 || st == 403:
			return "refused the request"
		case st == 418 || st == 429:
			return "too many requests"
		case st >= 500:
			return "its server failed"
		case st == 0 && he.Upstream:
			return "no answer"
		}
	}
	return RedactText(err.Error())
}

// triedOf is what a chain that failed tried, for s, of class, on tf: asked is the links' sources in the order
// they were asked, each with how it went, and the sources that have no key and would serve s (its class, and
// its exchange where a source names its exchanges) go where the chain would have asked them.
func triedOf(s Symbol, class AssetClass, tf string, asked []series.Tried) []series.Tried {
	type ranked struct {
		t    series.Tried
		rank int
	}
	rankOf := func(p Provider, d Declaration) (int, bool) {
		c, ok := capabilityOf(d, class, Bars, tf)
		if !ok || d.Within != "" || !d.Interactive || c.Exchanges != nil && !slices.Contains(c.Exchanges, s.Exchange) {
			return 0, false
		}
		if c.Rank != 0 {
			return c.Rank, true
		}
		return d.Rank, true
	}
	var out []ranked
	for _, t := range asked {
		r := 0
		if p := lookup(t.ID); p != nil {
			r, _ = rankOf(p, declared(p))
		}
		if !slices.ContainsFunc(out, func(o ranked) bool { return o.t == t }) { // two links of one source that went the same way
			out = append(out, ranked{t, r})
		}
	}
	for _, p := range All() {
		if keyed(p) {
			continue
		}
		d := declared(p)
		if r, ok := rankOf(p, d); ok {
			out = append(out, ranked{series.Tried{Source: d.Name, ID: p.ID(), Why: notSet, NoKey: true}, r})
		}
	}
	slices.SortStableFunc(out, func(a, b ranked) int { return cmp.Compare(a.rank, b.rank) })
	tried := make([]series.Tried, len(out))
	for i, o := range out {
		tried[i] = o.t
	}
	return tried
}
