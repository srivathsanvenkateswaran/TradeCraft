package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
)

// Alerts (internal/alerts): kept and checked on the server every 15 s, so they fire with the tab
// closed. A fired alert pops up in the browser through the event stream.
func init() {
	register(func(s *Server) {
		m := alerts.Default()
		m.UseState(s.state)
		m.OnFire(func(e *backtest.Object) { s.Events().Broadcast("alert", e) })
		s.OnHealth(func(h map[string]any) { h["alerts"] = m.ActiveCount() })
		m.Start(15 * time.Second)

		// Like server.js, these match the path first and the method inside.
		s.api("/api/alerts", func(r *http.Request) (any, error) {
			switch r.Method {
			case http.MethodGet:
				return m.List(), nil
			case http.MethodPost:
				body, err := readObject(r, 2e6)
				if err != nil {
					return nil, err
				}
				return alertReply(m.Add(body))
			}
			return nil, Errorf(404, "Unknown endpoint")
		})
		s.api("/api/alerts/", func(r *http.Request) (any, error) {
			p := r.URL.Path
			if p == "/api/alerts/log" {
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
				return alertReply(m.Update(id, body))
			}
			return nil, Errorf(404, "Unknown endpoint")
		})
	})
}

// alertReply turns an alerts.Error into the status it carries.
func alertReply(a *backtest.Object, err error) (any, error) {
	var ae *alerts.Error
	if errors.As(err, &ae) {
		return nil, Errorf(ae.Status, "%s", ae.Msg)
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}
