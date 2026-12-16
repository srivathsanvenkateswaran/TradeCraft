package shell

import (
	"context"
	"encoding/json"
	"sync"
)

// fakeAlerts is an AlertsData in memory, for tests of what shows with alerts wired.
type fakeAlerts struct {
	mu     sync.Mutex
	alerts []json.RawMessage
	fired  []func(json.RawMessage)
}

func (f *fakeAlerts) List(context.Context) ([]json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]json.RawMessage(nil), f.alerts...), nil
}
func (f *fakeAlerts) Log(context.Context) ([]json.RawMessage, error) { return nil, nil }
func (f *fakeAlerts) Add(_ context.Context, a json.RawMessage) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alerts = append(f.alerts, a)
	return a, nil
}
func (f *fakeAlerts) Update(_ context.Context, _ string, patch json.RawMessage) (json.RawMessage, error) {
	return patch, nil
}
func (f *fakeAlerts) Remove(context.Context, string) error { return nil }
func (f *fakeAlerts) Fired(fn func(json.RawMessage)) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fired = append(f.fired, fn)
	return func() {}
}

// fakeNotifier records what a dialog previews.
type fakeNotifier struct {
	previews []Notification
	stops    int
}

func (f *fakeNotifier) Preview(n Notification) { f.previews = append(f.previews, n) }
func (f *fakeNotifier) StopSound()             { f.stops++ }
func (f *fakeNotifier) Sounds() []string       { return []string{"Bell", "Chime"} }
