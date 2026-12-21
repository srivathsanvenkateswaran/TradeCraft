package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/hub"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// providerData is the desktop's shell.Data: direct calls into internal/providers, in this process, and
// live bars from the process's hub, which the pages and the alerts share (internal/hub).
type providerData struct {
	// hub is the server's, set by open before the first shell is made. Without one there are no live bars.
	hub atomic.Pointer[hub.Hub]
}

// useHub gives the data the hub its feeds subscribe to.
func (p *providerData) useHub(h *hub.Hub) { p.hub.Store(h) }

// Candles is providers.LoadCandles. The desktop app is the host itself, so a US stock it charts is filled in
// the background (providers.Want), as the host's pages' charts are.
func (*providerData) Candles(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	ch, err := providers.LoadCandles(ctx, symbol, tf, limit)
	if err == nil {
		providers.Want(providers.ForHost(ctx), ch.Symbol, "chart")
	}
	return ch, err
}

// CandlesBefore is providers.CandlesBefore, with its ErrNoHistory as the shell's.
func (*providerData) CandlesBefore(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
	ch, err := providers.CandlesBefore(ctx, symbol, tf, end, limit)
	if errors.Is(err, providers.ErrNoHistory) {
		return series.Chart{}, shell.ErrNoHistory
	}
	return ch, err
}

func (*providerData) Search(ctx context.Context, q string) ([]shell.Symbol, error) {
	return symbolsOf(providers.Search(ctx, q)), nil
}

func (*providerData) Resolve(ctx context.Context, raw string) (string, error) {
	s, err := providers.Resolve(ctx, raw)
	return s.ID, err
}

func (*providerData) Quotes(ctx context.Context, symbols []string) (map[string]shell.Quote, error) {
	return quotesOf(providers.GetQuotes(ctx, symbols)), nil
}

func (*providerData) Sources(context.Context) (map[string]shell.Source, error) {
	return sourcesOf(providers.Health()), nil
}

// Indicators is ta's registry, built-in ones first. The server in this process has registered the custom
// indicators in it by the time the window opens, and registers or removes one when it is saved or deleted.
func (*providerData) Indicators(context.Context) ([]ta.Def, error) {
	return ta.All(), nil
}

// Compute is ta.ComputeOn, which runs a custom indicator's JavaScript through the calc the server registered.
// It takes no context: a run that a newer one cancelled still finishes its custom indicator, for up
// to customjs.Timeout, and holds a JavaScript runtime meanwhile. Its result is dropped.
func (*providerData) Compute(_ context.Context, id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error) {
	return ta.ComputeOn(id, bars, params, on)
}

// Live subscribes to the hub for symbol on tf, as the source that served the chart's load has it
// (hub.Sub.Provider): a Binance kline stream for a symbol Binance served, on an interval it streams, and
// polls of providers.LoadCandles for the rest, each held once for every tab, window and page. The updates
// are a chart's own feed's (live.Start): the states, the last five bars as a poll each time the stream
// opens, and the bars.
func (p *providerData) Live(symbol, provider, tf string, out func(live.Update)) shell.Feed {
	h := p.hub.Load()
	if h == nil {
		return nil
	}
	sub := h.Subscribe(hub.Sub{Symbol: symbol, TF: tf, Provider: provider}, providers.PriorityLive, func(u hub.Update) {
		out(liveUpdate(u))
	})
	return &hubFeed{sub: sub, done: make(chan struct{})}
}

// LiveExtended is Live for a chart loaded with extended hours (shell.ExtendedLive): the hub asks for its last
// bars with the pre- and post-market sessions, apart from the same symbol's charts without them.
func (p *providerData) LiveExtended(symbol, provider, tf string, out func(live.Update)) shell.Feed {
	h := p.hub.Load()
	if h == nil {
		return nil
	}
	sub := h.Subscribe(hub.Sub{Symbol: symbol, TF: tf, Provider: provider, Extended: true}, providers.PriorityLive, func(u hub.Update) {
		out(liveUpdate(u))
	})
	return &hubFeed{sub: sub, done: make(chan struct{})}
}

// LiveQuotes has the watchlist's rows take their quotes from the hub (shell.LiveQuoter): each symbol is a
// "quote" subscription at the watchlist's priority, a BINANCE id on Binance's 24-hour ticker, as GetQuotes'
// batch serves it, and every other symbol in the hub's one batch request every 5 seconds, which every tab,
// window and page share.
func (p *providerData) LiveQuotes(symbols []string, out func(map[string]shell.Quote)) shell.Feed {
	h := p.hub.Load()
	if h == nil {
		return nil
	}
	f := &quotesFeed{done: make(chan struct{})}
	for _, sym := range symbols {
		provider := ""
		if strings.HasPrefix(sym, "BINANCE:") {
			provider = "Binance"
		}
		sub := h.Subscribe(hub.Sub{Symbol: sym, Provider: provider, Kind: hub.QuoteKind}, providers.PriorityWatchlist, func(u hub.Update) {
			if u.Quote != nil {
				out(quotesOf(map[string]providers.Quote{sym: *u.Quote}))
			}
		})
		f.subs = append(f.subs, sub)
	}
	return f
}

// quotesFeed is the watchlist's quote subscriptions as the shell's Feed.
type quotesFeed struct {
	subs []*hub.Subscription
	once sync.Once
	done chan struct{}
}

func (f *quotesFeed) Stop() {
	f.once.Do(func() {
		for _, s := range f.subs {
			s.Cancel()
		}
		close(f.done)
	})
}

func (f *quotesFeed) Done() <-chan struct{} { return f.done }

// liveUpdate is the hub's update as a chart's feed says it. Gap goes with it: on an update without bars it
// has the chart loaded again.
func liveUpdate(u hub.Update) live.Update {
	return live.Update{Bars: u.Bars, State: u.State, Poll: u.Poll, Source: u.Source, Gap: u.Gap}
}

// hubFeed is a chart's subscription as the shell's Feed.
type hubFeed struct {
	sub  *hub.Subscription
	once sync.Once
	done chan struct{}
}

// Stop ends the subscription and returns at once. An update that is being handed out may still arrive: the
// shell drops what a stopped feed brings (liveChart.gen).
func (f *hubFeed) Stop() {
	f.once.Do(func() {
		f.sub.Cancel()
		close(f.done)
	})
}

// Done is closed once the feed was stopped: it has no goroutine of its own to wait for.
func (f *hubFeed) Done() <-chan struct{} { return f.done }

func symbolsOf(rs []providers.SearchResult) []shell.Symbol {
	out := make([]shell.Symbol, len(rs))
	for i, r := range rs {
		out[i] = shell.Symbol{ID: r.Symbol, Name: r.Name, Type: r.Type, Exchange: r.Exchange}
	}
	return out
}

func quotesOf(qs map[string]providers.Quote) map[string]shell.Quote {
	out := make(map[string]shell.Quote, len(qs))
	for id, q := range qs {
		if q.Error != "" {
			out[id] = shell.Quote{Err: q.Error}
		} else {
			out[id] = shell.Quote{Price: q.Price, ChangePct: q.ChangePct, PrevClose: q.PrevClose, Fresh: q.Fresh,
				ExtPrice: q.ExtPrice, ExtChangePct: q.ExtChangePct, Session: q.Session}
		}
	}
	return out
}

func sourcesOf(h map[string]providers.HealthEntry) map[string]shell.Source {
	out := make(map[string]shell.Source, len(h))
	for name, e := range h {
		out[name] = shell.Source{OK: e.OK, Error: e.Error}
	}
	return out
}
