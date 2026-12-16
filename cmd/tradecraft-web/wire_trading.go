//go:build js && wasm

package main

import (
	"context"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/paper"
)

func init() {
	// Paper trading: the server's /api/paper routes, whose engine fills the orders, and the stream's
	// "paper" events and changes of the state's "paper" (events.go, main.go). The shell shows the toasts;
	// the page plays the execution sound and shows the browser's notification itself only when its host
	// has no desktop process that does, which the notifier asks at the first fill (overview, decision 9).
	addWiring(func(c *shell.Config, p *pageParts) {
		t := p.client.Trading()
		c.Trading = t
		t.Changed(func(_ paper.Account, ex []paper.Execution) {
			if len(ex) > 0 {
				go notifyOfFills(p, ex)
			}
		})
	})
}

// notifyOfFills has the page's notifier tell of fills: Settings › Trading's execution sound at the alert
// volume, unless only rejections are told of. It runs on a goroutine of its own: it asks the server for the
// settings.
func notifyOfFills(p *pageParts, ex []paper.Execution) {
	if p.notifier == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, _ := p.client.State(ctx, []string{"settings"}, nil)
	volume := shell.AlertVolumeFrom(st)
	for _, x := range ex {
		text, sound, show := shell.ExecutionNoticeFrom(x, st)
		if !show {
			continue
		}
		p.notifier.Event(shell.Notification{Title: "TradeCraft", Body: text, Sound: sound, Volume: volume})
	}
}
