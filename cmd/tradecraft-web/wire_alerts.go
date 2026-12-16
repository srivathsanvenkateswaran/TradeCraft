//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/webclient"
)

// pageBurst is how long the page waits after a fire for the others of its burst, as the desktop process
// does (its alertBurst), before it tells of them together.
const pageBurst = 300 * time.Millisecond

// fireBurst collects the fires of a burst.
type fireBurst struct {
	mu     sync.Mutex
	events []json.RawMessage
}

func init() {
	// The alerts: the server's routes, and the stream's "alert" events (events.go). The shell shows the
	// toast; the page plays the sound and shows the browser's notification itself only when its host has no
	// desktop process that does, which the notifier asks at the first fire (overview, decision 9). Alerts
	// that fire together are one sound and one notification that sums them.
	addWiring(func(c *shell.Config, p *pageParts) {
		a := p.client.Alerts()
		c.Alerts = a
		var b fireBurst
		a.Fired(func(ev json.RawMessage) {
			b.mu.Lock()
			b.events = append(b.events, ev)
			first := len(b.events) == 1
			b.mu.Unlock()
			if !first {
				return
			}
			time.AfterFunc(pageBurst, func() {
				b.mu.Lock()
				events := b.events
				b.events = nil
				b.mu.Unlock()
				go notifyOfFires(p, a, events)
			})
		})
	})
}

// notifyOfFires has the page's notifier tell of the alerts that fired together: the first sound among
// their alerts', at the alert volume. It runs on a goroutine of its own: it asks the server for the alerts
// and the settings.
func notifyOfFires(p *pageParts, a *webclient.Alerts, events []json.RawMessage) {
	if p.notifier == nil || len(events) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	list, _ := a.List(ctx)
	st, _ := p.client.State(ctx, []string{"settings"}, nil)
	n := shell.Notification{Title: "TradeCraft"}
	texts := make([]string, 0, len(events))
	for _, ev := range events {
		body, sound, secs, volume := webclient.AlertNotification(ev, list, st)
		texts = append(texts, body)
		if n.Sound == "" {
			n.Sound, n.SoundSecs = sound, secs
		}
		n.Volume = volume
	}
	n.Body = shell.BurstText(texts)
	p.notifier.Event(n)
}
