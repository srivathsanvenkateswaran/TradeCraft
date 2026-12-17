package shell

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"
)

// fireOf is the log entry of a1 firing, as the engine tells it.
func fireOf(id, alert, text string) string {
	return fmt.Sprintf(`{"id":%q,"alertId":%q,"symbol":"BINANCE:BTCUSDT","tf":"1m","text":"Alert: %s","price":110.5,"barTime":1767614400,"at":"2026-01-05T12:00:05.000Z"}`, id, alert, text)
}

// toastShell is a shell with one price alert, a1, and a notifier.
func toastShell(t *testing.T, stateJSON string, more ...func(*Config)) (*testShell, *alertsFake, *fakeNotifier) {
	t.Helper()
	fa, n := &alertsFake{}, &fakeNotifier{}
	fa.put(priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, ""))
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
		c.Alerts, c.Notifier = fa, n
		for _, f := range more {
			f(c)
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleAlerts(t)
	return ts, fa, n
}

// The toast (P: TradingView's wasn't seen, measurements 1.4): the alert's name over what fired, with the
// time under it and a button that closes it; a press on it shows the log.
func TestAFireShowsAToast(t *testing.T) {
	ts, fa, _ := toastShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"settings":{"utc":true}}`)
	fa.fire(fireOf("e1", "a1", "BTCUSDT crossed 110 (price 110.5)"))
	ts.settleAlerts(t)
	title, ok1 := ts.w.Find("a1 line")
	text, ok2 := ts.w.Find("BTCUSDT crossed 110 (price 110.5)")
	at, ok3 := ts.w.Find("12:00:05")
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("the toast shows the name %v, the text %v, the time %v", ok1, ok2, ok3)
	}
	if !(title.Min.Y < text.Min.Y && text.Min.Y < at.Min.Y) || text.Min.X < 1280-14-360 || text.Max.Y > 800-14 {
		t.Errorf("the toast's lines are at %v, %v and %v: want one under the other at the window's bottom right", title, text, at)
	}
	if _, ok := ts.w.FindButton("Close"); !ok {
		t.Error("the toast has no close button")
	}
	// The log has it, and the list was asked for again.
	if log := ts.alertsOf().log; len(log) != 1 || log[0].ID != "e1" {
		t.Errorf("the log is %+v", log)
	}
	ts.w.Click(float32(text.Min.X+2), float32(text.Min.Y+2))
	ts.w.Frame()
	ts.w.Frame()
	if ts.sidePage().ID != "alerts" || ts.alertsOf().page.tab != 1 || ts.regions.side.Empty() {
		t.Errorf("a press on the toast shows the page %q on tab %d", ts.sidePage().ID, ts.alertsOf().page.tab)
	}
	// An alert that asks for no toast gets none.
	fa.put(strings.Replace(priceAlertJSON("q1", "BINANCE:BTCUSDT", 111, ""), `"name":"q1 line"`, `"name":"quiet","notify":{"toast":false}`, 1))
	ts.loadAlerts()
	ts.settleAlerts(t)
	fa.fire(fireOf("e2", "q1", "quiet one"))
	ts.settleAlerts(t)
	// The log, which is open, has its line; a toast would have the alert's name over it.
	if _, ok := ts.w.Find("quiet"); ok {
		t.Error("an alert with its toast off showed one")
	}
	if _, ok := ts.w.Find("quiet one"); !ok {
		t.Error("the open log doesn't have the fire")
	}
}

// An alert the shell's list doesn't have yet, made elsewhere, is asked for before its toast shows.
func TestANewAlertsToastOffIsHonoured(t *testing.T) {
	ts, fa, _ := toastShell(t, "")
	fa.put(strings.Replace(priceAlertJSON("q2", "BINANCE:BTCUSDT", 111, ""), `"name":"q2 line"`, `"name":"quiet new","notify":{"toast":false}`, 1))
	fa.fire(fireOf("e3", "q2", "made elsewhere"))
	ts.settleAlerts(t)
	ts.w.Frame()
	if _, ok := ts.w.Find("made elsewhere"); ok {
		t.Error("an alert not yet listed, with its toast off, showed one")
	}
	// One that asks for a toast shows it, under its name.
	fa.put(strings.Replace(priceAlertJSON("q3", "BINANCE:BTCUSDT", 112, ""), `"name":"q3 line"`, `"name":"fresh title"`, 1))
	fa.fire(fireOf("e4", "q3", "also new"))
	ts.settleAlerts(t)
	ts.w.Frame()
	text, ok := ts.w.Find("also new")
	if !ok {
		t.Fatal("a new alert's fire showed no toast")
	}
	titled := false
	for _, x := range ts.w.Texts() {
		titled = titled || x.Text == "fresh title" && x.Bounds.Max.Y <= text.Min.Y && x.Bounds.Max.Y > text.Min.Y-40
	}
	if !titled {
		t.Error("a new alert's toast doesn't have its name over its text")
	}
}

func TestAHiddenTabShowsNoToast(t *testing.T) {
	ts, fa, _ := toastShell(t, "")
	ts.SetHidden(true)
	fa.fire(fireOf("e1", "a1", "while hidden"))
	time.Sleep(20 * time.Millisecond)
	ts.SetHidden(false)
	ts.settleAlerts(t)
	ts.w.Frame()
	if _, ok := ts.w.Find("while hidden"); ok {
		t.Error("a tab that was hidden at the fire shows its toast when it comes back")
	}
	if log := ts.alertsOf().log; len(log) != 1 || log[0].ID != "e1" {
		t.Errorf("its log is %+v", log)
	}
	// Shown, it shows the next one.
	fa.fire(fireOf("e2", "a1", "while shown"))
	ts.settleAlerts(t)
	if _, ok := ts.w.Find("while shown"); !ok {
		t.Error("a shown tab shows no toast")
	}
}

func TestToastsHideByThemselvesWhenSet(t *testing.T) {
	ts, fa, _ := toastShell(t, "")
	fa.fire(fireOf("e1", "a1", "goes by itself"))
	ts.settleAlerts(t)
	ts.w.Advance(alertToastTime - time.Millisecond)
	if _, ok := ts.w.Find("goes by itself"); !ok {
		t.Fatal("the toast went before its time")
	}
	ts.w.Advance(2 * time.Millisecond)
	if _, ok := ts.w.Find("goes by itself"); ok {
		t.Error("with Automatically hide toasts on, the toast is there after its time")
	}
	stay, fb, _ := toastShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"settings":{"alerts":{"hideToasts":false}}}`)
	fb.fire(fireOf("e1", "a1", "stays"))
	stay.settleAlerts(t)
	stay.w.Advance(time.Hour)
	if _, ok := stay.w.Find("stays"); !ok {
		t.Error("with it off, the toast went by itself")
	}
}

// Picking a sound plays it once, at the alert volume, and closing the dialog ends it.
func TestTheDialogPreviewsTheSound(t *testing.T) {
	ts, _, n := toastShell(t, "")
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	d.enterView(alertViewNotify)
	ts.w.Frame()
	ts.pick(t, "Bell", "Chime")
	if len(n.previews) != 1 || n.previews[0].Sound != "Chime" || n.previews[0].SoundSecs != 0 || n.previews[0].Volume != DefaultAlertVolume/100.0 {
		t.Fatalf("picking Chime previewed %+v", n.previews)
	}
	stops := n.stops
	ts.closeAlertDialog()
	ts.w.Frame()
	if n.stops == stops {
		t.Error("closing the dialog left the sound playing")
	}
}

// Three windows of one tab each on one fire: three toasts, and nothing asked of the Notifier. The system's
// notification and the sound are the process's, once (cmd/tradecraft-desktop, notify_events.go).
func TestTheShellNeverNotifiesTheOS(t *testing.T) {
	fa, n := &alertsFake{}, &fakeNotifier{}
	fa.put(priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, `,"notify":{"sound":"Bell","soundSecs":2,"toast":true}`))
	var shells []*testShell
	for i := 0; i < 3; i++ {
		ts := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Alerts, c.Notifier = fa, n })
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.settleAlerts(t)
		shells = append(shells, ts)
	}
	fa.fire(fireOf("e1", "a1", "one fire"))
	for i, ts := range shells {
		ts.settleAlerts(t)
		if _, ok := ts.w.Find("one fire"); !ok {
			t.Errorf("window %d shows no toast", i)
		}
	}
	if len(n.previews) != 0 {
		t.Errorf("a shell asked its Notifier for %+v", n.previews)
	}
}

// Fifty alerts at once: five toasts and a count of the rest, in our words.
func TestABurstIsSummed(t *testing.T) {
	ts, fa, n := toastShell(t, "")
	for i := 0; i < 50; i++ {
		fa.fire(fireOf(fmt.Sprintf("e%d", i), "a1", fmt.Sprintf("fire %d", i)))
	}
	ts.settleAlerts(t)
	shown := 0
	for i := 0; i < 50; i++ {
		if _, ok := ts.w.Find(fmt.Sprintf("fire %d", i)); ok {
			shown++
		}
	}
	if _, ok := ts.w.Find("+45 more"); shown != alertToastsMost || !ok {
		t.Errorf("%d toasts show, want %d; the count shows: %v", shown, alertToastsMost, ok)
	}
	if len(ts.alertsOf().log) != 50 || len(n.previews) != 0 {
		t.Errorf("the log has %d of the fifty, and the Notifier was asked %d times", len(ts.alertsOf().log), len(n.previews))
	}
	if got := BurstText([]string{"Alert: a", "Alert: b", "Alert: c"}); got != "3 alerts fired: Alert: a, and 2 more" {
		t.Errorf("three fires are summed as %q", got)
	}
	if got := BurstText([]string{"Alert: a"}); got != "Alert: a" {
		t.Errorf("one fire is said as %q", got)
	}
}

// A page in a background tab draws no frames: the toast waits for the tab, and shows for its whole time
// from then. The browser's notification doesn't wait: the page's notifier is told at once
// (cmd/tradecraft-web, wire_alerts.go; webclient.AlertNotification).
func TestABackgroundPageNotifies(t *testing.T) {
	ts, fa, _ := toastShell(t, "", func(c *Config) { c.Web = true })
	fa.fire(fireOf("e1", "a1", "in the background"))
	for ts.alertsOf().pending.Load() > 0 {
		time.Sleep(time.Millisecond)
	}
	// Ten minutes in the background, without a frame.
	start := testStart
	ts.Shell.cfg.Now = func() time.Time { return start.Add(10 * time.Minute) }
	ts.w.Advance(0)
	ts.settleAlerts(t)
	if _, ok := ts.w.Find("in the background"); !ok {
		t.Fatal("the toast didn't wait for the tab")
	}
	ts.w.Advance(alertToastTime - time.Second)
	if _, ok := ts.w.Find("in the background"); !ok {
		t.Error("back in sight, the toast went before its time")
	}
}
