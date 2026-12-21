package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/imports"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/providers"
	"tradecraft/internal/ptq"
)

// What the Strategy Tester has from this process beside the bars: the PTQ connector, the import of the
// user's CSV files, and the live spread. They are the calls the server's routes make (/api/ptq/*,
// /api/import/*, /api/spread), made here without a request: the desktop app is the host itself.

func init() {
	addWiring(func(c *shell.Config, _ *desktop, _ *deskTab) { c.PTQ = deskPTQ{} })
	// A signal file becomes a custom indicator in the server's folder, so there is no import without it.
	addWiring(func(c *shell.Config, d *desktop, _ *deskTab) {
		if d.srv != nil {
			c.Imports = deskImports{d}
		}
	})
}

// deskPTQ is the shell's PTQData on internal/ptq.
type deskPTQ struct{}

// raw is v as the route's JSON answer.
func raw(v any) (json.RawMessage, error) {
	b, err := jsonx.Marshal(v)
	return b, err
}

func (deskPTQ) Status(ctx context.Context) (json.RawMessage, error)   { return raw(ptq.Status(ctx)) }
func (deskPTQ) Overview(ctx context.Context) (json.RawMessage, error) { return raw(ptq.Overview(ctx)) }

// Check sends the request as the page's route takes it, { strategy, symbol, tf, name }.
func (deskPTQ) Check(ctx context.Context, strategy json.RawMessage) (json.RawMessage, error) {
	var body map[string]any
	if err := json.Unmarshal(strategy, &body); err != nil {
		return nil, err
	}
	reply, err := ptq.Check(ctx, body)
	if err != nil {
		return nil, ptqError(err)
	}
	return raw(reply)
}

func (deskPTQ) KillSwitch(ctx context.Context) error {
	_, err := ptq.EngageKillSwitch(ctx)
	return ptqError(err)
}

func (deskPTQ) Disarm(ctx context.Context, id string) error {
	_, err := ptq.Disarm(ctx, id)
	return ptqError(err)
}

// ptqError is PTQ's error with the problems it found under its sentence, as the route's answer lists them.
func ptqError(err error) error {
	var pe *ptq.Error
	if errors.As(err, &pe) && len(pe.Problems) > 0 {
		return errors.New(pe.Msg + "\n" + strings.Join(pe.Problems, "\n"))
	}
	return err
}

// deskImports is the shell's Imports on the process's server and its data folder.
type deskImports struct{ d *desktop }

// Bars is internal/imports' import: the bars chart as CSV:<NAME>.
func (deskImports) Bars(_ context.Context, name string, csv []byte) (string, error) {
	sum, err := imports.ImportBars(name, string(csv))
	return sum.Symbol, err
}

// Signal is the server's signal import: the file becomes a custom indicator, and the answer is the rules
// that trade it.
func (i deskImports) Signal(ctx context.Context, name string, csv []byte) (json.RawMessage, error) {
	r, err := i.d.srv.ImportSignal(ctx, name, csv)
	if err != nil {
		return nil, err
	}
	return raw(r.Strategy)
}

// Spread is providers.GetSpreadShared, the live bid and ask of GET /api/spread.
func (*providerData) Spread(ctx context.Context, symbol string) (shell.Spread, error) {
	sp, err := providers.GetSpreadShared(ctx, symbol)
	return shell.Spread{Symbol: sp.Symbol, Bid: sp.Bid, Ask: sp.Ask, SpreadPct: sp.SpreadPct, Source: sp.Source}, err
}

// SpreadsOf is providers.GetSpreads, GET /api/spread with several symbols.
func (*providerData) SpreadsOf(ctx context.Context, symbols []string) (map[string]shell.SpreadAnswer, error) {
	out := map[string]shell.SpreadAnswer{}
	for sym, a := range providers.GetSpreads(ctx, symbols) {
		out[sym] = shell.SpreadAnswer{Spread: shell.Spread{Symbol: a.Symbol, Bid: a.Bid, Ask: a.Ask, SpreadPct: a.SpreadPct, Source: a.Source}, Err: a.Err}
	}
	return out, nil
}
