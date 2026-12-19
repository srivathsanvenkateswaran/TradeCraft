package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// alertsFake is an AlertsData in memory that keeps what it was asked.
type alertsFake struct {
	mu    sync.Mutex
	list  []json.RawMessage
	log   []json.RawMessage
	calls []string // "add {…}", "update <id> {…}", "remove <id>"
	fail  error    // what the next Add or Update answers, once
	subs  map[int]func(json.RawMessage)
	seq   int
	// cleared is who listens for the log being emptied.
	cleared map[int]func()
}

func (f *alertsFake) List(context.Context) ([]json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.list), nil
}

func (f *alertsFake) Log(context.Context) ([]json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.log), nil
}

// ClearLog empties the log, as DELETE /api/alerts/log does, and tells every listener.
func (f *alertsFake) ClearLog(context.Context) error {
	f.mu.Lock()
	f.log = nil
	f.calls = append(f.calls, "clear log")
	told := make([]func(), 0, len(f.cleared))
	for _, fn := range f.cleared {
		told = append(told, fn)
	}
	f.mu.Unlock()
	for _, fn := range told {
		fn()
	}
	return nil
}

// LogCleared has fn called each time the log is emptied.
func (f *alertsFake) LogCleared(fn func()) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cleared == nil {
		f.cleared = map[int]func(){}
	}
	f.seq++
	n := f.seq
	f.cleared[n] = fn
	return func() {
		f.mu.Lock()
		delete(f.cleared, n)
		f.mu.Unlock()
	}
}

func (f *alertsFake) refused() error {
	err := f.fail
	f.fail = nil
	return err
}

func (f *alertsFake) Add(_ context.Context, a json.RawMessage) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "add "+string(a))
	if err := f.refused(); err != nil {
		return nil, err
	}
	f.seq++
	o := parseObj(a)
	made := parseObj(json.RawMessage(fmt.Sprintf(`{"id":"n%d"}`, f.seq)))
	for _, k := range o.keys {
		made.setRaw(k, o.vals[k])
	}
	made.set("active", true)
	made.set("fired", 0)
	f.list = append(f.list, made.bytes())
	return made.bytes(), nil
}

func (f *alertsFake) Update(_ context.Context, id string, patch json.RawMessage) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "update "+id+" "+string(patch))
	if err := f.refused(); err != nil {
		return nil, err
	}
	for i, raw := range f.list {
		if readAlert(raw).ID != id {
			continue
		}
		o, p := parseObj(raw), parseObj(patch)
		for _, k := range p.keys {
			o.setRaw(k, p.vals[k])
		}
		f.list[i] = o.bytes()
		return f.list[i], nil
	}
	return nil, errors.New("No such alert")
}

func (f *alertsFake) Remove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "remove "+id)
	f.list = slices.DeleteFunc(f.list, func(raw json.RawMessage) bool { return readAlert(raw).ID == id })
	return nil
}

func (f *alertsFake) Fired(fn func(json.RawMessage)) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.subs == nil {
		f.subs = map[int]func(json.RawMessage){}
	}
	f.seq++
	n := f.seq
	f.subs[n] = fn
	return func() {
		f.mu.Lock()
		delete(f.subs, n)
		f.mu.Unlock()
	}
}

// fire tells every listener of an event, as the engine does after it wrote the alert and its log entry.
func (f *alertsFake) fire(ev string) {
	f.mu.Lock()
	f.log = append([]json.RawMessage{json.RawMessage(ev)}, f.log...)
	subs := make([]func(json.RawMessage), 0, len(f.subs))
	for _, fn := range f.subs {
		subs = append(subs, fn)
	}
	f.mu.Unlock()
	for _, fn := range subs {
		fn(json.RawMessage(ev))
	}
}

// said is the calls that changed something, and forgets them.
func (f *alertsFake) said() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.calls
	f.calls = nil
	return out
}

func (f *alertsFake) put(alerts ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range alerts {
		f.list = append(f.list, json.RawMessage(a))
	}
}

// alertShell is a shell with fa as its alerts, on stateJSON.
func alertShell(t *testing.T, stateJSON string, fa *alertsFake) *testShell {
	t.Helper()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Alerts = fa })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleAlerts(t)
	waitForStudies(t, ts) // the indicators' definitions and values, which the seeds and the dialog's lists read
	return ts
}

// settleAlerts waits for what the shell asked of its alerts and lays out the frame that takes the answers,
// until a frame leaves nothing asked: an answer may ask again.
func (ts *testShell) settleAlerts(t *testing.T) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for {
		for ts.alertsOf().pending.Load() > 0 {
			if time.Now().After(end) {
				t.Fatal("the alerts' answers didn't come")
			}
			time.Sleep(time.Millisecond)
		}
		ts.w.Frame()
		if st := ts.alertsOf(); st.pending.Load() == 0 && !st.loading {
			return
		}
	}
}

const earningsAlert = `{"id":"e1","symbol":"US:AAPL","tf":"1D","conditions":[{"figure":"eps","when":"beats","value":1}],
	"match":"all","indicators":{},"trigger":"once","webhook":"","message":"","active":true,
	"createdAt":"2026-12-01T10:00:00.000Z","lastBar":null,"fired":0,"expires":"nextReport","name":"AAPL earnings","later":{"x":1}}`

// The server's alerts of today's browser version, and an earnings alert: every field the shell shows is read,
// and the alert itself is kept as it came.
func TestAlertViewReadsTodaysAlerts(t *testing.T) {
	raw, err := os.ReadFile("../../alerts/testdata/alerts-today.json")
	if err != nil {
		t.Fatal(err)
	}
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	a := readAlert(list[0])
	if a.ID != "6f1f6b8e-1b7a-4bde-9d0e-3a8f0c2b1d11" || a.Symbol != "" || a.Watchlist != "Main" || a.TF != "1h" ||
		a.Trigger != "once" || a.Status != "active" || a.Fired != 2 || a.Webhook == "" {
		t.Errorf("the watchlist alert is %+v", a)
	}
	if want := time.Date(2026, 11, 30, 9, 16, 0, 512e6, time.UTC); !a.LastFired.Equal(want) {
		t.Errorf("it fired last at %v, want %v", a.LastFired, want)
	}
	if len(a.Conds) != 1 || string(a.Conds[0].Left) != `"close"` || a.Conds[0].Op != ">" || !strings.Contains(string(a.Conds[0].Right), `"extend": "right"`) {
		t.Errorf("its condition is %+v", a.Conds)
	}
	if string(a.Raw) != string(list[0]) {
		t.Errorf("the alert isn't kept as it came")
	}
	b := readAlert(list[1])
	if b.Status != "stopped" || b.Match != "any" || b.Message != "Ünïcode \"quoted\" \\ tab\t" || b.Error != `Unknown operand "x"` || len(b.Conds) != 1 {
		t.Errorf("the stopped alert is %+v", b)
	}
	e := readAlert(json.RawMessage(earningsAlert))
	if !e.NextReport || !e.Expires.IsZero() || e.Name != "AAPL earnings" || len(e.Conds) != 1 || e.Conds[0].Figure != "eps" || e.Conds[0].When != "beats" || e.Conds[0].Value != 1 {
		t.Errorf("the earnings alert is %+v", e)
	}
	for stop, want := range map[string]string{"triggered": "triggered", "expired": "expired", "stale": "stale", "": "stopped"} {
		raw := fmt.Sprintf(`{"id":"x","symbol":"A","active":false,"stopReason":%q,"expires":"2027-01-02T03:04:05Z","left":"close","op":"crosses","right":5,"right2":7,"bars":3}`, stop)
		v := readAlert(json.RawMessage(raw))
		if v.Status != want || !v.Expires.Equal(time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)) {
			t.Errorf("stopReason %q reads as %q, expiring %v", stop, v.Status, v.Expires)
		}
		if c := v.Conds[0]; string(c.Right2) != "7" || c.Bars != 3 {
			t.Errorf("the channel's other bound and the bars are %+v", c)
		}
	}
}

// An edit sends the keys that changed and no other: the server's counters, and what the shell doesn't show,
// aren't in it.
func TestAnEditSendsOnlyTheChange(t *testing.T) {
	was := json.RawMessage(earningsAlert)
	now := parseObj(was)
	now.set("name", "Apple")
	now.set("message", "") // as it was
	now.set("expires", nil)
	patch := alertPatch(was, now.bytes())
	if string(patch) != `{"expires":null,"name":"Apple"}` && string(patch) != `{"name":"Apple","expires":null}` {
		t.Errorf("the patch is %s", patch)
	}
	if p := alertPatch(was, was); p != nil {
		t.Errorf("an edit that changed nothing sends %s", p)
	}
	// The same value written another way isn't a change.
	spaced := parseObj(was)
	spaced.setRaw("later", json.RawMessage(`{ "x" : 1 }`))
	if p := alertPatch(was, spaced.bytes()); p != nil {
		t.Errorf("the same value with other spaces sends %s", p)
	}

	fa := &alertsFake{}
	fa.put(earningsAlert)
	ts := alertShell(t, "", fa)
	if got := ts.alertsOf().list; len(got) != 1 || got[0].ID != "e1" {
		t.Fatalf("the shell's alerts are %+v", got)
	}
	ts.saveAlert("e1", now.bytes(), nil)
	ts.settleAlerts(t)
	calls := fa.said()
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "update e1 {") || strings.Contains(calls[0], "fired") || strings.Contains(calls[0], "later") {
		t.Fatalf("the edit asked %q", calls)
	}
	if v := ts.alertsOf().list[0]; v.Name != "Apple" || !strings.Contains(string(v.Raw), `"later"`) {
		t.Errorf("after the edit the alert is %s", v.Raw)
	}
}
