//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/webclient"
)

func init() {
	// The alerts: the server's routes, and the stream's "alert" events (events.go). The shell shows the
	// toast; the page plays the sound and shows the browser's notification itself only when its host has no
	// desktop process that does, which the notifier asks at the first fire (overview, decision 9).
	addWiring(func(c *shell.Config, p *pageParts) {
		a := p.client.Alerts()
		c.Alerts = a
		a.Fired(func(ev json.RawMessage) { go notifyOfFire(p, a, ev) })
	})
}

// notifyOfFire has the page's notifier tell of a fired alert, with its alert's sound at the alert volume.
// It runs on a goroutine of its own: it asks the server for the alert and the settings.
func notifyOfFire(p *pageParts, a *webclient.Alerts, ev json.RawMessage) {
	if p.notifier == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	list, _ := a.List(ctx)
	st, _ := p.client.State(ctx, []string{"settings"}, nil)
	body, sound, secs, volume := webclient.AlertNotification(ev, list, st)
	p.notifier.Event(shell.Notification{Title: "TradeCraft", Body: body, Sound: sound, SoundSecs: secs, Volume: volume})
}
