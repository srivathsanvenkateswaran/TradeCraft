package main

import (
	"fmt"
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

// atOnce has n tell of each fire as it comes, without waiting for others to sum it with.
func atOnce(n *eventNotifier) *eventNotifier {
	n.after = func(_ time.Duration, f func()) { f() }
	return n
}

// Fifty alerts that fire together are one sound and one system notification that sums them; a fire after
// them is told on its own. An alert volume the settings don't have is the Settings dialog's start value.
func TestABurstIsOneNotification(t *testing.T) {
	sink := &fakeSink{}
	n := newEventNotifier(sink, func() state.AlertSettings { return state.AlertSettings{} }, soundOf("Bell", 2), nil)
	var burstEnd func()
	waits := 0
	n.after = func(d time.Duration, f func()) {
		if d != alertBurst {
			t.Errorf("the burst waits %v, want %v", d, alertBurst)
		}
		waits++
		burstEnd = f
	}
	for i := 0; i < 50; i++ {
		n.alert(fire(fmt.Sprintf("e%d", i)))
	}
	n.flush()
	if notes, sounds := sink.counts(); notes != 0 || sounds != 0 || waits != 1 {
		t.Fatalf("before the burst's end: %d notifications, %d sounds, %d waits", notes, sounds, waits)
	}
	burstEnd()
	n.flush()
	if notes, sounds := sink.counts(); notes != 1 || sounds != 1 {
		t.Fatalf("fifty fires made %d notifications and %d sounds", notes, sounds)
	}
	if want := "TradeCraft: 50 alerts fired: Alert: AAPL crossing 200 (price 200.1), and 49 more"; sink.notes[0] != want {
		t.Errorf("the notification is %q, want %q", sink.notes[0], want)
	}
	if sink.volumes[0] != shell.DefaultAlertVolume/100.0 {
		t.Errorf("without a volume in the settings the sound plays at %v", sink.volumes[0])
	}
	n.alert(fire("later"))
	burstEnd()
	n.flush()
	if notes, sounds := sink.counts(); notes != 2 || sounds != 2 || sink.notes[1] != "TradeCraft: Alert: AAPL crossing 200 (price 200.1)" {
		t.Errorf("a fire after the burst: %d notifications, %d sounds, %q", notes, sounds, sink.notes)
	}
	// Stopped before the burst's end, nothing is told.
	n.alert(fire("last"))
	n.stop()
	burstEnd()
	if notes, _ := sink.counts(); notes != 2 {
		t.Errorf("a stopped notifier told of %d", notes)
	}
}

// One fire with three shells open is one system notification and one sound, at the alert volume. The
// process shows no toast for it: each shell shows its own (shell, alerttoast.go).
func TestOneOSNotificationPerFireWithThreeWindows(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	d.wins[0].show(0)
	screens[0].Frame() // three shells: tabs A and B of the first window, B of the second
	d.wins[1].config(modeMaximized, true)
	sink := &fakeSink{}
	vol := 50.0
	toasts := 0
	n := atOnce(newEventNotifier(sink, func() state.AlertSettings { return state.AlertSettings{Volume: &vol} }, soundOf("chime", 2), func(string, kit.ToastKind) { toasts++ }))
	n.alert(fire("e1"))
	n.flush()
	if toasts != 0 {
		t.Errorf("the process showed %d toasts for the fire", toasts)
	}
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
	n := atOnce(newEventNotifier(sink, func() state.AlertSettings { return state.AlertSettings{} }, soundOf("", 0), func(string, kit.ToastKind) { toasts++ }))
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
	n := atOnce(newEventNotifier(sink, func() state.AlertSettings { return state.AlertSettings{} }, soundOf("Bell", 0), nil))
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

// Two windows, three tabs: what the process itself has to say shows in the shown tab of the window that had
// the keyboard last, and in no other; a hidden tab's shell is given none to show later. (A fill's toast is
// each shell's own: shell, executions.go.)
func TestOneToastWithThreeTabs(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	d.wins[0].show(0)
	screens[0].Frame()
	d.wins[0].show(1)
	screens[0].Frame()
	d.wins[0].config(modeWindowed, true)
	const text = "Bought 1 AAPL at 200"
	d.toastFocused(text, kit.Info)
	for _, s := range screens {
		s.Frame()
		s.Frame()
	}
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
	// The fills' toasts are the shells' (shell, executions.go): the process shows none.
	if toasts != 0 {
		t.Errorf("the process toasted %d fills", toasts)
	}
	close(sink.release)
}

// A fill plays Settings › Trading's execution sound at the alert volume, once, with its notification; with
// "Show only rejection notifications" a fill is told of in no way. The toast is each shell's own.
func TestAFillPlaysTheExecutionSound(t *testing.T) {
	sink := &fakeSink{}
	toasts := 0
	n := atOnce(newEventNotifier(sink, func() state.AlertSettings { return state.AlertSettings{} }, soundOf("", 0), func(string, kit.ToastKind) { toasts++ }))
	chime, only := "chime", true
	set := &state.TradingSettings{ExecSound: &chime}
	n.trading = func() *state.TradingSettings { return set }
	n.execution(paper.Execution{Time: 5, Symbol: "US:AAPL", Side: "sell", Qty: 2, Price: 200.5, CID: "a"})
	n.flush()
	if len(sink.sounds) != 1 || sink.sounds[0] != "Chime" || sink.volumes[0] != 0.8 || len(sink.notes) != 1 || sink.notes[0] != "TradeCraft: Sold 2 AAPL at 200.5" {
		t.Fatalf("the fill played %q at %v and notified %q", sink.sounds, sink.volumes, sink.notes)
	}
	if toasts != 0 {
		t.Errorf("the process toasted the fill %d times: the shells do", toasts)
	}
	set = &state.TradingSettings{ExecSound: &chime, OnlyRejections: &only}
	n.execution(paper.Execution{Time: 6, Symbol: "US:AAPL", Side: "buy", Qty: 2, Price: 201, CID: "b"})
	n.flush()
	if notes, sounds := sink.counts(); notes != 1 || sounds != 1 {
		t.Errorf("with only rejections a fill made %d notifications and %d sounds more", notes-1, sounds-1)
	}
}
