package main

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
	"tradecraft/internal/state"
)

// The desktop process tells about each alert fire and each paper execution once, whatever windows are
// open (overview, decision 9): the system's notification and the sound at the alert volume. A shell plays
// and sends nothing itself, so three tabs on one alert are one notification; a fired alert's toast and a
// fill's are each shell's own, in its shown tab (shell, alerttoast.go and executions.go). Alerts that fire together, a watchlist's at the open, are one sound and one
// notification that sums them. /api/health says "notifies": true while this runs, and a page on this
// machine then leaves it to the process.

// notifiedMost is how many event ids are remembered, to tell an event that comes twice.
const notifiedMost = 1024

// alertBurst is how long the process waits after a fire for the others of its burst, before it tells of
// them together (P).
const alertBurst = 300 * time.Millisecond

// eventNotifier notifies once per event id.
type eventNotifier struct {
	sink     notifierSink
	settings func() state.AlertSettings
	// soundOf is the sound an alert asks for, how long, and whether the alert is known: its notify block.
	soundOf func(alertID string) (name string, secs float64, ok bool)
	toast   func(text string, kind kit.ToastKind) // kept for what the process itself has to say; a fill's toast is each shell's
	// trading is Settings › Trading as the state has it: the execution sound, and whether fills are told
	// of at all. nil is the start values.
	trading func() *state.TradingSettings
	// after runs f once d has passed: time.AfterFunc, and the tests' own.
	after func(d time.Duration, f func())

	mu      sync.Mutex
	seen    map[string]bool
	order   []string
	stopped bool
	burst   []firedAlert // the fires waiting to be told of together

	// work is what goes to the sink, done one after the other on the notifier's own goroutine: the paper
	// engine announces a fill with its lock held and the alert checker fires on its own goroutine, and a
	// notification service that hangs must hold up neither. When it is full, what comes is dropped.
	work chan func()
	quit chan struct{}
}

// firedAlert is a fire that waits for its burst's end.
type firedAlert struct{ alertID, text string }

// notifyQueue is how many notifications and sounds wait for a slow system at most.
const notifyQueue = 64

func newEventNotifier(sink notifierSink, settings func() state.AlertSettings, soundOf func(string) (string, float64, bool), toast func(string, kit.ToastKind)) *eventNotifier {
	n := &eventNotifier{sink: sink, settings: settings, soundOf: soundOf, toast: toast, seen: map[string]bool{},
		work: make(chan func(), notifyQueue), quit: make(chan struct{}),
		after: func(d time.Duration, f func()) { time.AfterFunc(d, f) }}
	go func() {
		for {
			select {
			case fn := <-n.work:
				fn()
			case <-n.quit:
				return
			}
		}
	}()
	return n
}

// send has fn, a call of the sink's, run on the notifier's goroutine.
func (n *eventNotifier) send(fn func()) {
	select {
	case n.work <- fn:
	default: // the system is far behind: this one isn't shown
	}
}

// flush waits until what was sent so far is done, for a test.
func (n *eventNotifier) flush() {
	done := make(chan struct{})
	select {
	case n.work <- func() { close(done) }:
		select {
		case <-done:
		case <-n.quit:
		}
	case <-n.quit:
	}
}

// first is whether the event with the id wasn't notified yet, which it is from now on.
func (n *eventNotifier) first(id string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.stopped || n.seen[id] {
		return false
	}
	n.seen[id] = true
	n.order = append(n.order, id)
	if len(n.order) > notifiedMost {
		delete(n.seen, n.order[0])
		n.order = n.order[1:]
	}
	return true
}

// volume is the alert volume of Settings › Alerts as a factor: 0 to 100 there, and the dialog's start
// value while the settings have none.
func (n *eventNotifier) volume() float64 {
	if v := n.settings().Volume; v != nil {
		return min(max(*v/100, 0), 1)
	}
	return shell.DefaultAlertVolume / 100.0
}

// sound is name as the sink has it, whatever its letters' case; "" for one it doesn't have.
func (n *eventNotifier) sound(name string) string {
	for _, s := range n.sink.Sounds() {
		if strings.EqualFold(s, name) {
			return s
		}
	}
	return ""
}

// alert takes a fired alert's log entry. It is told of alertBurst later, with the fires that came
// meanwhile: one sound, the first's that has one, and one notification, which says how many they are.
func (n *eventNotifier) alert(event *backtest.Object) {
	id := backtest.String(backtest.Prop(event, "id"))
	if id == "" || !n.first("alert:"+id) {
		return
	}
	f := firedAlert{backtest.String(backtest.Prop(event, "alertId")), backtest.String(backtest.Prop(event, "text"))}
	n.mu.Lock()
	n.burst = append(n.burst, f)
	first := len(n.burst) == 1
	n.mu.Unlock()
	if first {
		n.after(alertBurst, n.tellBurst)
	}
}

// tellBurst tells of the fires that waited.
func (n *eventNotifier) tellBurst() {
	n.mu.Lock()
	fires := n.burst
	n.burst = nil
	stopped := n.stopped
	n.mu.Unlock()
	if stopped || len(fires) == 0 {
		return
	}
	texts := make([]string, len(fires))
	played := false
	for i, f := range fires {
		texts[i] = f.text
		if played {
			continue
		}
		if name, secs, ok := n.soundOf(f.alertID); ok {
			if s := n.sound(name); s != "" {
				volume := n.volume()
				n.send(func() { n.sink.PlaySound(s, volume, secs) })
				played = true
			}
		}
	}
	text := shell.BurstText(texts)
	n.send(func() { n.sink.Notify("TradeCraft", text) })
}

// execution tells about a fill of the paper account: the system's notification and Settings › Trading's
// execution sound, at the alert volume. Its toast is each shell's own, in its shown tab (shell,
// executions.go), as a fired alert's.
func (n *eventNotifier) execution(x paper.Execution) {
	id := x.CID
	if id == "" {
		id = fmt.Sprintf("%d|%s|%s|%v|%v", x.Time, x.Symbol, x.Side, x.Qty, x.Price)
	}
	if !n.first("exec:" + id) {
		return
	}
	var set *state.TradingSettings
	if n.trading != nil {
		set = n.trading()
	}
	text, sound, show := shell.ExecutionNotice(x, set)
	if !show {
		return // Show only rejection notifications
	}
	if s := n.sound(sound); s != "" {
		volume := n.volume()
		n.send(func() { n.sink.PlaySound(s, volume, 0) })
	}
	n.send(func() { n.sink.Notify("TradeCraft", text) })
}

// stop ends it: what comes after is dropped.
func (n *eventNotifier) stop() {
	n.mu.Lock()
	was := n.stopped
	n.stopped = true
	n.mu.Unlock()
	if !was {
		close(n.quit) // a call under way ends by itself; nothing waits for it
	}
}

// notifyEvents sends the system's notification and plays the sound for each alert fire and each paper
// execution once, by event id, from alerts.OnFire and the paper engine, with or without a window. e may be
// nil (no state). The returned function stops it.
func notifyEvents(m *alerts.Manager, e *engine.Engine, sink notifierSink, settings func() state.AlertSettings, trading func() *state.TradingSettings, toast func(string, kit.ToastKind)) (stop func()) {
	soundOf := func(alertID string) (string, float64, bool) {
		for _, a := range m.List() {
			if backtest.String(backtest.Prop(a, "id")) != alertID {
				continue
			}
			nb := backtest.Prop(a, "notify")
			name, _ := backtest.Prop(nb, "sound").(string)
			return name, backtest.Num(backtest.Prop(nb, "soundSecs")), true
		}
		return "", 0, false
	}
	n := newEventNotifier(sink, settings, soundOf, toast)
	n.trading = trading
	stopFire := m.OnFire(n.alert)
	if e != nil {
		e.OnExecution(n.execution)
	}
	return func() {
		n.stop()
		stopFire()
	}
}

// alertSettings is Settings › Alerts as the state has it.
func (d *desktop) alertSettings() (out state.AlertSettings) {
	d.state.View(func(st *state.State) {
		if st.Settings != nil && st.Settings.Alerts != nil {
			out = *st.Settings.Alerts
		}
	})
	return out
}

// tradingSettings is Settings › Trading as the state has it, nil for none.
func (d *desktop) tradingSettings() (out *state.TradingSettings) {
	d.state.View(func(st *state.State) {
		if st.Settings != nil && st.Settings.Trading != nil {
			t := *st.Settings.Trading
			out = &t
		}
	})
	return out
}
