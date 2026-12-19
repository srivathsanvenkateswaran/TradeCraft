package webclient

import (
	"context"
	"encoding/json"
	"net/url"
	"sync"

	"tradecraft/internal/desktop/shell"
)

// Alerts is the shell's AlertsData in a page: the server's /api/alerts routes, and the "alert" events of
// the page's event stream, which the page hands to Client.AlertEvent.
type Alerts struct {
	c *Client

	mu   sync.Mutex
	subs map[int]func(json.RawMessage)
	seq  int
	// cleared is who listens for the stream's "alert-log" events (LogCleared).
	cleared map[int]func()
}

// Alerts is the client's alerts: one for the client's life.
func (c *Client) Alerts() *Alerts {
	c.alerts.mu.Lock()
	defer c.alerts.mu.Unlock()
	c.alerts.c = c
	return &c.alerts
}

// AlertEvent is the data of an "alert" event of the stream: a fired alert's log entry. Everybody who
// listens (Fired) is told, on the caller's goroutine. What isn't JSON is dropped.
func (c *Client) AlertEvent(data []byte) {
	if !json.Valid(data) {
		return
	}
	a := &c.alerts
	a.mu.Lock()
	subs := make([]func(json.RawMessage), 0, len(a.subs))
	for _, fn := range a.subs {
		subs = append(subs, fn)
	}
	a.mu.Unlock()
	for _, fn := range subs {
		fn(json.RawMessage(data))
	}
}

// List is GET /api/alerts.
func (a *Alerts) List(ctx context.Context) ([]json.RawMessage, error) {
	var out []json.RawMessage
	err := a.c.get(ctx, "/api/alerts", nil, &out)
	return out, err
}

// Log is GET /api/alerts/log: the fired alerts, newest first.
func (a *Alerts) Log(ctx context.Context) ([]json.RawMessage, error) {
	var out []json.RawMessage
	err := a.c.get(ctx, "/api/alerts/log", nil, &out)
	return out, err
}

// ClearLog is DELETE /api/alerts/log: the log is emptied.
func (a *Alerts) ClearLog(ctx context.Context) error {
	var out json.RawMessage
	return a.c.do(ctx, Request{Method: "DELETE", Path: "/api/alerts/log"}, &out)
}

// Add is POST /api/alerts, answered with the alert as the server made it.
func (a *Alerts) Add(ctx context.Context, alert json.RawMessage) (json.RawMessage, error) {
	var out json.RawMessage
	err := a.c.post(ctx, "/api/alerts", alert, &out)
	return out, err
}

// Update is PATCH /api/alerts/{id} with the keys that changed, answered with the alert as it is now.
func (a *Alerts) Update(ctx context.Context, id string, patch json.RawMessage) (json.RawMessage, error) {
	var out json.RawMessage
	err := a.c.do(ctx, Request{Method: "PATCH", Path: "/api/alerts/" + url.PathEscape(id), Body: patch}, &out)
	return out, err
}

// Remove is DELETE /api/alerts/{id}.
func (a *Alerts) Remove(ctx context.Context, id string) error {
	var out json.RawMessage
	return a.c.do(ctx, Request{Method: "DELETE", Path: "/api/alerts/" + url.PathEscape(id)}, &out)
}

// AlertLogEvent is an "alert-log" event of the stream: the log was emptied, here or elsewhere. Everybody who
// listens (LogCleared) is told, on the caller's goroutine.
func (c *Client) AlertLogEvent([]byte) {
	a := &c.alerts
	a.mu.Lock()
	subs := make([]func(), 0, len(a.cleared))
	for _, fn := range a.cleared {
		subs = append(subs, fn)
	}
	a.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

// LogCleared has fn called each time the log is emptied from now on, until stop.
func (a *Alerts) LogCleared(fn func()) (stop func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cleared == nil {
		a.cleared = map[int]func(){}
	}
	a.seq++
	n := a.seq
	a.cleared[n] = fn
	return func() {
		a.mu.Lock()
		delete(a.cleared, n)
		a.mu.Unlock()
	}
}

// Fired has fn called with every "alert" event from now on, until stop.
func (a *Alerts) Fired(fn func(event json.RawMessage)) (stop func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.subs == nil {
		a.subs = map[int]func(json.RawMessage){}
	}
	a.seq++
	n := a.seq
	a.subs[n] = fn
	return func() {
		a.mu.Lock()
		delete(a.subs, n)
		a.mu.Unlock()
	}
}

// AlertNotification is what a page that notifies about events itself (PageNotifies) says of a fired alert:
// the event's text, the sound its alert asks for and for how long, and the alert volume of Settings › Alerts
// as a factor, the Settings dialog's start value when the settings have none. alerts is the list and state the state's "settings"
// key as /api/state?keys=settings answers.
func AlertNotification(event json.RawMessage, alerts []json.RawMessage, state []byte) (body, sound string, secs, volume float64) {
	var ev struct {
		AlertID string `json:"alertId"`
		Text    string `json:"text"`
	}
	json.Unmarshal(event, &ev)
	for _, raw := range alerts {
		var a struct {
			ID     string `json:"id"`
			Notify struct {
				Sound     string  `json:"sound"`
				SoundSecs float64 `json:"soundSecs"`
			} `json:"notify"`
		}
		if json.Unmarshal(raw, &a) == nil && a.ID == ev.AlertID {
			sound, secs = a.Notify.Sound, a.Notify.SoundSecs
		}
	}
	var st struct {
		Settings struct {
			Alerts struct {
				Volume *float64 `json:"volume"`
			} `json:"alerts"`
		} `json:"settings"`
	}
	volume = shell.DefaultAlertVolume / 100.0
	if json.Unmarshal(state, &st) == nil && st.Settings.Alerts.Volume != nil {
		volume = min(max(*st.Settings.Alerts.Volume/100, 0), 1)
	}
	return ev.Text, sound, secs, volume
}
