package alerts

import (
	"time"

	"tradecraft/internal/backtest"
)

// An alert's notify is how it tells of a fire, as TradingView's Notifications tab:
//
//	{ app: true, toast: true, sound: "<id>", soundSecs: 2, webhook: "", plainText: false }
//
// Only webhook and plainText are the server's; the rest are kept for the apps that show the alert. The alert's
// top-level webhook, which today's browser version writes, is read when notify's is empty.

// webhookOf is the address a's fires are sent to, "" for none.
func webhookOf(a *backtest.Object) string {
	if w := backtest.Prop(backtest.Prop(a, "notify"), "webhook"); backtest.Truthy(w) {
		return backtest.String(w)
	}
	if w := backtest.Prop(a, "webhook"); backtest.Truthy(w) {
		return backtest.String(w)
	}
	return ""
}

// plainText is whether a's webhook gets the message alone, as text.
func plainText(a *backtest.Object) bool {
	return backtest.Prop(backtest.Prop(a, "notify"), "plainText") == true
}

// validNotify refuses a notify that isn't an object, has a webhook that isn't an address, or a soundSecs
// that isn't a finite number from 0 to MaxSoundSecs.
func validNotify(a *backtest.Object) error {
	n := backtest.Prop(a, "notify")
	if n == backtest.Undefined || n == nil {
		return nil
	}
	if !backtest.IsObject(n) {
		return bad("notify must be an object")
	}
	if w := backtest.Prop(n, "webhook"); backtest.Truthy(w) && !webhookRe.MatchString(backtest.String(w)) {
		return bad("Webhook must be an http(s) URL")
	}
	// The apps render the sound for soundSecs seconds, and a paired browser may set it: only a length a
	// sound can have is taken.
	if secs := backtest.Prop(n, "soundSecs"); secs != backtest.Undefined && secs != nil {
		if v, ok := secs.(float64); !ok || !(v >= 0 && v <= MaxSoundSecs) {
			return bad("soundSecs must be a number of seconds from 0 to 60")
		}
	}
	return nil
}

// MaxSoundSecs is the longest an alert's sound plays, in seconds: what the apps render at most
// (sounds.MaxSecs). TradingView's longest choice wasn't measured (P).
const MaxSoundSecs = 60

// validExpiry refuses an expiry that isn't a time, and an open-ended one on a watchlist alert (from
// TradingView's help pages, section 34.1). An alert without the key, as today's browser version makes, has
// none and is let be.
func validExpiry(a *backtest.Object) error {
	if !a.Has("expires") {
		return nil
	}
	e := backtest.Prop(a, "expires")
	if e == nil {
		if backtest.Truthy(backtest.Prop(a, "watchlist")) {
			return bad("A watchlist alert needs an expiry: TradingView doesn't let one be open-ended")
		}
		return nil
	}
	if e == "nextReport" {
		if !isEarnings(a) {
			return bad(`Only an earnings alert expires at the Next report`)
		}
		return nil
	}
	if s, ok := e.(string); ok {
		if _, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return nil
		}
	}
	return bad("expires is a time (ISO 8601), or null for open-ended")
}

// staleAfter is how long an alert may go without firing or being edited before it is turned off (from
// TradingView's help pages, section 34.2).
const staleAfter = 365 * 24 * time.Hour

// retireLocked turns a off when its expiry has passed, or when it is over a year old and hasn't fired or been
// edited for a year, and reports whether it did. Call with m.mu held; the caller saves.
func (m *Manager) retireLocked(a *backtest.Object, now time.Time) bool {
	if !backtest.Truthy(backtest.Prop(a, "active")) {
		return false
	}
	if s, ok := backtest.Prop(a, "expires").(string); ok && s != "nextReport" {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil && !now.Before(t) {
			m.stopLocked(a, "expired", "Alert expired at "+s+" and was turned off: "+shortened(Describe(a, nameOf(a))))
			return true
		}
	}
	created, err := time.Parse(time.RFC3339Nano, backtest.String(backtest.Prop(a, "createdAt")))
	if err != nil || now.Sub(created) < staleAfter {
		return false
	}
	for _, k := range []string{"lastFiredAt", "editedAt"} {
		if t, err := time.Parse(time.RFC3339Nano, backtest.String(backtest.Prop(a, k))); err == nil && now.Sub(t) < staleAfter {
			return false
		}
	}
	m.stopLocked(a, "stale", "Alert turned off: it hadn't fired or been edited for a year. Restart it to have it checked again: "+shortened(Describe(a, nameOf(a))))
	return true
}

// nameOf is what an alert is on: its symbol, or its watchlist.
func nameOf(a *backtest.Object) any {
	if w := backtest.Prop(a, "watchlist"); backtest.Truthy(w) {
		return w
	}
	return backtest.Prop(a, "symbol")
}

// stopLocked turns a off for why, with a line in the alert log that says so. Call with m.mu held; the caller
// saves the alerts.
func (m *Manager) stopLocked(a *backtest.Object, why, text string) {
	a.Set("active", false)
	a.Set("stopReason", why)
	entry := backtest.NewObject(
		"id", uuid(),
		"alertId", backtest.Prop(a, "id"),
		"symbol", nameOf(a),
		"tf", backtest.Prop(a, "tf"),
		"text", text,
		"at", isoTime(m.now()),
		"stopReason", why,
	)
	m.log = append([]*backtest.Object{entry}, m.log...)
	if len(m.log) > maxLog {
		m.log = m.log[:maxLog]
	}
	writeList("alert-log", m.log)
}
