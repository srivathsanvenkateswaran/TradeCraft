package main

import (
	"sync"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/sounds"
	"tradecraft/internal/paper"
	"tradecraft/internal/state"
)

// fakeSink records what the process would have the system show and play.
type fakeSink struct {
	mu       sync.Mutex
	notes    []string
	sounds   []string
	volumes  []float64
	stops    int
	previews int
}

func (f *fakeSink) Notify(title, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notes = append(f.notes, title+": "+body)
	return nil
}
func (f *fakeSink) PlaySound(name string, volume, secs float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sounds, f.volumes = append(f.sounds, name), append(f.volumes, volume)
	return nil
}
func (f *fakeSink) StopSound()       { f.mu.Lock(); f.stops++; f.mu.Unlock() }
func (f *fakeSink) Sounds() []string { return []string{"Bell", "Chime"} }
func (f *fakeSink) counts() (notes, sounds int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.notes), len(f.sounds)
}

// fire is an alert's log entry as alerts.OnFire gives it.
func fire(id string) *backtest.Object {
	return backtest.NewObject("id", id, "alertId", "a1", "symbol", "US:AAPL", "text", "Alert: AAPL crossing 200 (price 200.1)")
}

func soundOf(name string, secs float64) func(string) (string, float64, bool) {
	return func(string) (string, float64, bool) { return name, secs, true }
}

// One fire with three shells open is one system notification and one sound, at the alert volume, and one
// toast: in the shown tab of the window that has the keyboard.
func TestOneOSNotificationPerFireWithThreeWindows(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	d.wins[0].show(0)
	screens[0].Frame() // three shells: tabs A and B of the first window, B of the second
	d.wins[1].config(modeMaximized, true)
	sink := &fakeSink{}
	vol := 50.0
	n := newEventNotifier(sink, func() state.AlertSettings { return state.AlertSettings{Volume: &vol} }, soundOf("chime", 2), d.toastFocused)
	n.alert(fire("e1"))
	n.flush()
	if notes, sounds := sink.counts(); notes != 1 || sounds != 1 {
		t.Fatalf("one fire made %d notifications and %d sounds", notes, sounds)
	}
	if sink.sounds[0] != "Chime" || sink.volumes[0] != 0.5 || sink.notes[0] != "TradeCraft: Alert: AAPL crossing 200 (price 200.1)" {
		t.Errorf("the sound is %q at %v, the notification %q", sink.sounds[0], sink.volumes[0], sink.notes[0])
	}
}

// With no window, and so no shell, a fire still notifies.
func TestNotifiesWithNoWindow(t *testing.T) {
	sink := &fakeSink{}
	toasts := 0
	n := newEventNotifier(sink, func() state.AlertSettings { return state.AlertSettings{} }, soundOf("", 0), func(string, kit.ToastKind) { toasts++ })
	n.alert(fire("e1"))
	n.execution(paper.Execution{Time: 5, Symbol: "US:AAPL", Side: "buy", Qty: 1, Price: 200})
	n.flush()
	if notes, sounds := sink.counts(); notes != 2 || sounds != 0 {
		t.Errorf("a fire and a fill without a window made %d notifications and %d sounds", notes, sounds)
	}
	// The desktop with every window closed has no shell to toast in, and says nothing wrong.
	d, _, _ := deskOn(t, deskLayouts, "", offlineData{}, mainScreen)
	d.mu.Lock()
	d.focus = nil
	d.mu.Unlock()
	d.toastFocused("x", kit.Info)
}

// The same event delivered twice is notified once; another event is another notification.
func TestAnEventIdIsNotifiedOnce(t *testing.T) {
	sink := &fakeSink{}
	n := newEventNotifier(sink, func() state.AlertSettings { return state.AlertSettings{} }, soundOf("Bell", 0), nil)
	n.alert(fire("e1"))
	n.alert(fire("e1"))
	n.alert(fire("e2"))
	x := paper.Execution{Time: 5, Symbol: "US:AAPL", Side: "buy", Qty: 1, Price: 200, CID: "c1"}
	n.execution(x)
	n.execution(x)
	n.flush()
	if notes, sounds := sink.counts(); notes != 3 || sounds != 2 {
		t.Errorf("two fires and a fill, each twice or once, made %d notifications and %d sounds", notes, sounds)
	}
}

// Two windows, three tabs: an event's toast shows in the shown tab of the window that had the keyboard
// last, and in no other; a hidden tab's shell is given none to show later.
func TestOneToastWithThreeTabs(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	d.wins[0].show(0)
	screens[0].Frame()
	d.wins[0].show(1)
	screens[0].Frame()
	d.wins[0].config(modeWindowed, true)
	n := newEventNotifier(&fakeSink{}, func() state.AlertSettings { return state.AlertSettings{} }, soundOf("", 0), d.toastFocused)
	n.alert(fire("e1"))
	n.flush()
	for _, s := range screens {
		s.Frame()
		s.Frame()
	}
	const text = "Alert: AAPL crossing 200 (price 200.1)"
	if _, ok := screens[0].Find(text); !ok {
		t.Error("the focused window's shown tab has no toast")
	}
	if _, ok := screens[1].Find(text); ok {
		t.Error("the other window toasts too")
	}
	d.wins[0].show(0) // the tab that was hidden when the event came
	screens[0].Frame()
	screens[0].Frame()
	if _, ok := screens[0].Find(text); ok {
		t.Error("a tab that was hidden shows the toast when it comes into sight")
	}
	var _ *shell.Shell
}

// The shell's notifier previews through the process's sink: the sound at its volume, replacing the one
// that plays, and the system's notification only when asked.
func TestThePreviewGoesToTheSink(t *testing.T) {
	sink := &fakeSink{}
	n := deskNotifier{sink}
	n.Preview(shell.Notification{Sound: "Bell", Volume: 0.4, SoundSecs: 2})
	n.Preview(shell.Notification{Title: "T", Body: "B", OS: true})
	n.StopSound()
	if len(sink.sounds) != 1 || sink.volumes[0] != 0.4 || len(sink.notes) != 1 || sink.stops != 1 || len(n.Sounds()) != 2 {
		t.Errorf("the sink got %v at %v, %v and %d stops", sink.sounds, sink.volumes, sink.notes, sink.stops)
	}
}

// The longest sound an alert may ask for is the longest the sounds render.
func TestTheAlertsLongestSoundIsTheSounds(t *testing.T) {
	if alerts.MaxSoundSecs != sounds.MaxSecs {
		t.Errorf("alerts take up to %v s and the sounds render up to %v s", float64(alerts.MaxSoundSecs), float64(sounds.MaxSecs))
	}
}

// blockingSink is a sink whose notification doesn't return until released: a notification daemon that hangs.
type blockingSink struct {
	fakeSink
	release chan struct{}
}

func (b *blockingSink) Notify(title, body string) error {
	<-b.release
	return b.fakeSink.Notify(title, body)
}

// The system's notification and the sound are sent on a goroutine of the notifier's own: the paper engine
// announces a fill with its lock held, and a notification service that hangs must not hold up trading or
// the quit. What comes while it hangs waits its turn, and stop doesn't wait for it.
func TestASlowNotificationHoldsNothingUp(t *testing.T) {
	sink := &blockingSink{release: make(chan struct{})}
	toasts := 0
	n := newEventNotifier(sink, func() state.AlertSettings { return state.AlertSettings{} }, soundOf("", 0), func(string, kit.ToastKind) { toasts++ })
	done := make(chan struct{})
	go func() {
		n.execution(paper.Execution{Time: 5, Symbol: "US:AAPL", Side: "buy", Qty: 1, Price: 200, CID: "a"})
		n.execution(paper.Execution{Time: 6, Symbol: "US:AAPL", Side: "sell", Qty: 1, Price: 201, CID: "b"})
		n.stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("a fill's announcement waited for the notification")
	}
	if toasts != 2 {
		t.Errorf("%d toasts, want both at once", toasts)
	}
	close(sink.release)
}
