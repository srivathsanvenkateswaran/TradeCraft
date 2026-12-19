package main

import (
	"context"
	"encoding/json"
	"errors"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/shell"
)

// managerAlerts is the shells' AlertsData on the desktop: the process's one alert manager, in-process, the
// one the server's /api/alerts routes serve. Every tab's shell gets the same; each listens for fires itself.
// The desktop is the host, so what it adds and edits is the host's (alerts.Host).
type managerAlerts struct{ m *alerts.Manager }

// rawList is a list of the manager's objects as the JSON its routes answer with.
func rawList(list []*backtest.Object) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, 0, len(list))
	for _, o := range list {
		b, err := backtest.Marshal(o)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// object reads a request's JSON object.
func object(raw json.RawMessage) (*backtest.Object, error) {
	v, err := backtest.Decode(raw)
	if o, ok := v.(*backtest.Object); err == nil && ok {
		return o, nil
	}
	return nil, errors.New("Send the alert as a JSON object")
}

// answered is the manager's answer as the shell reads it.
func answered(o *backtest.Object, err error) (json.RawMessage, error) {
	if err != nil {
		return nil, err
	}
	return backtest.Marshal(o)
}

func (a managerAlerts) List(context.Context) ([]json.RawMessage, error) { return rawList(a.m.List()) }
func (a managerAlerts) Log(context.Context) ([]json.RawMessage, error) {
	return rawList(a.m.History())
}

func (a managerAlerts) Add(_ context.Context, alert json.RawMessage) (json.RawMessage, error) {
	o, err := object(alert)
	if err != nil {
		return nil, err
	}
	return answered(a.m.Add(o))
}

func (a managerAlerts) Update(_ context.Context, id string, patch json.RawMessage) (json.RawMessage, error) {
	o, err := object(patch)
	if err != nil {
		return nil, err
	}
	return answered(a.m.Update(id, o))
}

func (a managerAlerts) ClearLog(context.Context) error { return a.m.ClearLog() }

func (a managerAlerts) LogCleared(fn func()) (stop func()) { return a.m.OnLogCleared(fn) }

func (a managerAlerts) Remove(_ context.Context, id string) error { return a.m.Remove(id) }

func (a managerAlerts) Fired(fn func(event json.RawMessage)) (stop func()) {
	return a.m.OnFire(func(e *backtest.Object) {
		if b, err := backtest.Marshal(e); err == nil {
			fn(b)
		}
	})
}

func init() {
	// The alerts: the manager the server's routes serve, which checks them with every window closed.
	addWiring(func(c *shell.Config, d *desktop, _ *deskTab) {
		if d.srv != nil {
			c.Alerts = managerAlerts{alerts.Default()}
		}
	})
}
