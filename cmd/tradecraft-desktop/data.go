package main

import (
	"context"
	"errors"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// providerData is the desktop's shell.Data: direct calls into internal/providers, in this process, and
// live bars from Binance's sockets or by polling them.
type providerData struct {
	dial func(ctx context.Context, url string) (live.Conn, error) // live.Dial when nil; tests record the URL
	// candles is what a live poll asks: providers.LoadCandles when nil; tests answer it.
	candles func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)
}

func (providerData) Candles(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	return providers.LoadCandles(ctx, symbol, tf, limit)
}

// CandlesBefore is providers.CandlesBefore, with its ErrNoHistory as the shell's.
func (providerData) CandlesBefore(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
	ch, err := providers.CandlesBefore(ctx, symbol, tf, end, limit)
	if errors.Is(err, providers.ErrNoHistory) {
		return series.Chart{}, shell.ErrNoHistory
	}
	return ch, err
}

func (providerData) Search(ctx context.Context, q string) ([]shell.Symbol, error) {
	return symbolsOf(providers.Search(ctx, q)), nil
}

func (providerData) Resolve(ctx context.Context, raw string) (string, error) {
	s, err := providers.Resolve(ctx, raw)
	return s.ID, err
}

func (providerData) Quotes(ctx context.Context, symbols []string) (map[string]shell.Quote, error) {
	return quotesOf(providers.GetQuotes(ctx, symbols)), nil
}

func (providerData) Sources(context.Context) (map[string]shell.Source, error) {
	return sourcesOf(providers.Health()), nil
}

// Indicators is ta's registry, built-in ones first. The server in this process has registered the custom
// indicators in it by the time the window opens, and registers or removes one when it is saved or deleted.
func (providerData) Indicators(context.Context) ([]ta.Def, error) {
	return ta.All(), nil
}

// Compute is ta.ComputeOn, which runs a custom indicator's JavaScript through the calc the server registered.
// It takes no context: a run that a newer one cancelled still finishes its custom indicator, for up
// to customjs.Timeout, and holds a JavaScript runtime meanwhile. Its result is dropped.
func (providerData) Compute(_ context.Context, id string, bars []series.Candle, params map[string]any, tf string) (*ta.Result, error) {
	return ta.ComputeOn(id, bars, params, tf)
}

// Live starts a feed that follows live.PlanFor: a Binance kline socket for a symbol Binance served, on an
// interval it streams, and polls of providers.LoadCandles for the rest.
func (p providerData) Live(symbol, provider, tf string, out func(live.Update)) shell.Feed {
	dial := p.dial
	if dial == nil {
		dial = live.Dial
	}
	load := p.candles
	if load == nil {
		load = providers.LoadCandles
	}
	// A poll waits behind a chart that is loading when its source is short (providers.PriorityLive).
	poll := func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
		return load(providers.WithPriority(ctx, providers.PriorityLive), symbol, tf, limit)
	}
	deps := live.Deps{Dial: dial, Candles: poll, After: time.After}
	return live.Start(context.Background(), symbol, tf, live.PlanFor(symbol, provider, tf), deps, out)
}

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
			out[id] = shell.Quote{Price: q.Price, ChangePct: q.ChangePct}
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
