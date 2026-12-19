package server

import (
	"errors"
	"net/http"
	"strings"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
)

// Alerts (internal/alerts): kept and checked on the server as each price arrives from the hub, so they fire
// with every window closed. A fired alert pops up in the browser through the event stream.
func init() {
	register(func(s *Server) {
		m := alerts.Default()
		m.LoadIfMoved()
		m.UseState(s.state)
		m.UseMarket(alerts.FromMarket(s.Market())) // financial figures and earnings
		m.OnFire(func(e *backtest.Object) { s.Events().Broadcast("alert", e) })
		// The log was emptied (Clear log): every page shows it empty.
		m.OnLogCleared(func() { s.Events().Broadcast("alert-log", map[string]bool{"cleared": true}) })
		s.OnHealth(func(h map[string]any) { h["alerts"] = m.ActiveCount() })
		m.UseHub(s.hub)

		// Like server.js, these match the path first and the method inside.
		s.api("/api/alerts", func(r *http.Request) (any, error) {
			switch r.Method {
			case http.MethodGet:
				list := m.List()
				if !fromHost(r) {
					for _, a := range list {
						maskWebhook(a)
					}
				}
				return list, nil
			case http.MethodPost:
				body, err := readObject(r, 2e6)
				if err != nil {
					return nil, err
				}
				if err := checkWebhook(r, body, nil); err != nil {
					return nil, err
				}
				return alertReply(r)(m.AddAs(body, sender(r)))
			}
			return nil, Errorf(404, "Unknown endpoint")
		})
		s.api("/api/alerts/", func(r *http.Request) (any, error) {
			p := r.URL.Path
			if p == "/api/alerts/log" {
				// DELETE empties the log (Clear log); anything else reads it.
				if r.Method == http.MethodDelete {
					if err := m.ClearLog(); err != nil {
						return nil, err
					}
					return map[string]bool{"ok": true}, nil
				}
				return m.History(), nil
			}
			if p == "/api/alerts/check" && r.Method == http.MethodPost {
				if err := m.Evaluate(r.Context()); err != nil {
					return nil, err
				}
				return map[string]bool{"ok": true}, nil
			}
			id := strings.Split(p, "/")[3]
			switch r.Method {
			case http.MethodDelete:
				if err := m.Remove(id); err != nil {
					return nil, err
				}
				return map[string]bool{"ok": true}, nil
			case http.MethodPatch:
				body, err := readObject(r, 2e6)
				if err != nil {
					return nil, err
				}
				var was *backtest.Object
				for _, a := range m.List() {
					if backtest.Prop(a, "id") == id {
						was = a
					}
				}
				if err := checkWebhook(r, body, was); err != nil {
					return nil, err
				}
				return alertReply(r)(m.UpdateAs(id, body, sender(r)))
			}
			return nil, Errorf(404, "Unknown endpoint")
		})
	})
}

// webhookSet is what a browser on another machine sees of an alert's webhook, whose address is often a
// secret. It isn't an address, so that nobody takes it for one.
const webhookSet = "set on the host"

// maskWebhook hides the address of a's webhooks, the one today's browser version sets and notify's, if it has
// them.
func maskWebhook(a *backtest.Object) {
	if backtest.Truthy(backtest.Prop(a, "webhook")) {
		a.Set("webhook", webhookSet)
	}
	if n, ok := backtest.Prop(a, "notify").(*backtest.Object); ok && backtest.Truthy(backtest.Prop(n, "webhook")) {
		n.Set("webhook", webhookSet)
	}
}

// checkWebhook refuses a webhook in an alert that doesn't come from the host: it makes this computer send
// requests. Everything else of an alert is a paired browser's to change, so what an editor sends for a
// webhook that it left alone (nothing, or the mask) is taken out, and the alert keeps the one it has. was is
// the alert an edit changes, nil for a new one: notify is sent whole, so its webhook is put back from was.
func checkWebhook(r *http.Request, body, was *backtest.Object) error {
	if fromHost(r) {
		return nil
	}
	if w := backtest.Prop(body, "webhook"); backtest.Truthy(w) && w != webhookSet {
		return hostOnly(r, "set an alert's webhook")
	}
	body.Delete("webhook")
	if !body.Has("notify") {
		return nil
	}
	n, ok := backtest.Prop(body, "notify").(*backtest.Object)
	if !ok {
		n = backtest.NewObject() // notify null: the host's webhook and how it is sent stay
		body.Set("notify", n)
	}
	if w := backtest.Prop(n, "webhook"); backtest.Truthy(w) && w != webhookSet {
		return hostOnly(r, "set an alert's webhook")
	}
	// The webhook and whether it gets plain text are the host's: they are put back from the alert as it is.
	n.Delete("webhook")
	n.Delete("plainText")
	old := backtest.Prop(was, "notify")
	if w := backtest.Prop(old, "webhook"); backtest.Truthy(w) {
		n.Set("webhook", w)
	}
	if pt := backtest.Prop(old, "plainText"); pt != backtest.Undefined {
		n.Set("plainText", pt)
	}
	return nil
}

// sender is who sent r: an alert that a paired browser made or edited has its own webhook pace.
func sender(r *http.Request) alerts.Sender {
	if fromHost(r) {
		return alerts.Host
	}
	return alerts.Paired
}

// alertReply is an alert as r's sender may see it, or an alerts.Error with the status it carries.
func alertReply(r *http.Request) func(*backtest.Object, error) (any, error) {
	return func(a *backtest.Object, err error) (any, error) {
		var ae *alerts.Error
		if errors.As(err, &ae) {
			return nil, Errorf(ae.Status, "%s", ae.Msg)
		}
		if err != nil {
			return nil, err
		}
		if !fromHost(r) {
			maskWebhook(a)
		}
		return a, nil
	}
}
