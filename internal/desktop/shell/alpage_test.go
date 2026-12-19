package shell

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/paper"
)

// What an alert says is tradingview.com's (measurements 50.2): the price with its thousands apart and two
// decimals at least, and no fewer than it was written with.
func TestWhatAnAlertSays(t *testing.T) {
	for v, want := range map[float64]string{46020: "46,020.00", 45855.23: "45,855.23", 1.1: "1.10", 0.00012345: "0.00012345", 1234567.5: "1,234,567.50", -1500: "−1,500.00"} {
		if got := alNum(v); got != want {
			t.Errorf("%v is written %q, want %q", v, got, want)
		}
	}
	for text, want := range map[string]string{"46020": "46,020.00", " 45,855.23 ": "45,855.23", "": "", "abc": "abc"} {
		if got := alGroupedText(text); got != want {
			t.Errorf("%q typed is written %q, want %q", text, got, want)
		}
	}
	a := readAlert([]byte(`{"id":"a1","symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crosses","right":46020,"name":"Round number","active":true}`))
	if got := alertSaid(&a); got != "BTCUSDT Crossing 46,020.00" {
		t.Errorf("an alert without a message says %q", got)
	}
	a.Message = "Take half off"
	if got := alertSaid(&a); got != "Take half off" {
		t.Errorf("an alert with a message says %q", got)
	}
}

// A log entry says what the engine wrote when the alert fired, in the list's words: moving or deleting the
// alert afterwards doesn't change what fired.
func TestALogEntryKeepsWhatFired(t *testing.T) {
	ts := alertsPageShell(t, threeAlerts(), "")
	for _, c := range []struct{ event, want string }{
		{`{"symbol":"BINANCE:BTCUSDT","tf":"1m","text":"Alert: BINANCE:BTCUSDT 1m: close Crossing 46144.41 (price 46144.5)"}`, "BTCUSDT Crossing 46,144.41"},
		{`{"symbol":"BINANCE:BTCUSDT","tf":"1h","text":"Alert: BINANCE:BTCUSDT 1h: close Inside Channel 47000 and 49000 (price 48000)"}`, "BTCUSDT Inside Channel 47,000.00 and 49,000.00"},
		{`{"symbol":"BINANCE:BTCUSDT","tf":"1h","text":"Alert: BINANCE:BTCUSDT 1h: close Moving Up 500 within 5 bars (price 48000)"}`, "BTCUSDT Moving Up 500.00 within 5 bars"},
		{`{"symbol":"BINANCE:BTCUSDT","tf":"1m","text":"Alert: Take half off at 46000 (price 46001)"}`, "Take half off at 46000"},
		{`{"symbol":"BINANCE:ETHUSDT","tf":"1h","text":"Alert expired","stopReason":"expired"}`, "Alert expired"},
	} {
		e := readEvent([]byte(c.event))
		if got := ts.alEventText(&e); got != c.want {
			t.Errorf("%s is said as %q, want %q", c.event, got, c.want)
		}
	}
	// The log's entry of a3's fire at 150 still says 150 after the alert is moved to 140.
	fa := ts.Shell.cfg.Alerts.(*alertsFake)
	ts.patchAlert("a3", []byte(`{"right":140}`), nil)
	ts.settleAlerts(t)
	fa.said()
	ts.alertsOf().page.tab = 1
	ts.w.Frame()
	if _, ok := ts.w.Find("AAPL Crossing Down 150.00"); !ok {
		t.Errorf("after the alert moved the log shows %q", ts.sideTexts())
	}
}

// The Log tab and the rail's button count the fires that came since the log was last read; Mark all as read
// writes the time into the settings, so that every window has it.
func TestTheLogCountsUnreadFires(t *testing.T) {
	fa := threeAlerts()
	ts := alertsPageShell(t, fa, "")
	if n := ts.alUnread(); n != 0 {
		t.Fatalf("%d of the log's old entries are unread at the start", n)
	}
	fa.fire(fireOf("e5", "a1", "BINANCE:BTCUSDT 1m: close Crossing 100 (price 100.5)"))
	fa.fire(`{"id":"e6","alertId":"a2","symbol":"BINANCE:ETHUSDT","tf":"1h","text":"Alert expired","at":"2026-01-05T12:00:06.000Z","stopReason":"expired"}`)
	ts.settleAlerts(t)
	ts.settleAlerts(t)
	if n := ts.alUnread(); n != 1 {
		t.Fatalf("after one fire and one expiry %d are unread, want the fire", n)
	}
	// The count is on the Log tab, right of its word, and on the rail's Alerts button.
	head, rail := ts.alertsOf().page.headRect, ts.regions.rail
	onTab, onRail := false, false
	for _, x := range ts.w.Texts() {
		if x.Text == "1" {
			onTab = onTab || x.Bounds.In(head)
			onRail = onRail || x.Bounds.Overlaps(rail)
		}
	}
	if !onTab || !onRail {
		t.Errorf("the count shows on the Log tab: %v, on the rail: %v", onTab, onRail)
	}
	ts.alertsOf().page.tab = 1
	ts.w.Frame()
	ts.clickButton(t, "Mark all as read")
	ts.w.Frame()
	if n := ts.alUnread(); n != 0 {
		t.Errorf("after Mark all as read %d are unread", n)
	}
	if js := alertStateJSON(ts); !strings.Contains(js, `"logReadAt":"2026-01-05T12:00:0`) {
		t.Errorf("the state after Mark all as read is %s", js)
	}
	// Another window on the same state has nothing unread either.
	again := openShellOn(t, ts.store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Alerts = fa })
	waitForLoad(t, again.Shell, again.w, again.data)
	again.settleAlerts(t)
	if n := again.alUnread(); n != 0 {
		t.Errorf("a second window counts %d unread", n)
	}
}

// Clear log asks first, and then empties the log with one call.
func TestClearLogAsksFirst(t *testing.T) {
	fa := threeAlerts()
	ts := alertsPageShell(t, fa, "")
	ts.alertsOf().page.tab = 1
	ts.w.Frame()
	ts.clickButton(t, "Clear log")
	if _, ok := ts.w.Find("Clear the alert log?"); !ok {
		t.Fatal("Clear log asked nothing")
	}
	ts.clickButton(t, "Cancel")
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 0 || len(ts.alertsOf().log) != 2 {
		t.Fatalf("Cancel asked %q and left %d entries", calls, len(ts.alertsOf().log))
	}
	ts.clickButton(t, "Clear log")
	ts.clickButton(t, "Clear")
	ts.settleAlerts(t)
	ts.w.Frame()
	if calls := fa.said(); len(calls) != 1 || calls[0] != "clear log" || len(ts.alertsOf().log) != 0 {
		t.Fatalf("Clear asked %q and left %d entries", calls, len(ts.alertsOf().log))
	}
	if _, ok := ts.w.Find(logEmpty); !ok {
		t.Errorf("the emptied log shows %q", ts.sideTexts())
	}
}

// Deleting an alert asks first (50.2), from the row's bin, the row's menu and the bin of the line's label.
// Enter in the dialog is Cancel.
func TestDeletingAnAlertAsksFirst(t *testing.T) {
	fa := threeAlerts()
	ts := alertsPageShell(t, fa, "")
	row, ok := ts.w.Find("BTC at 100")
	if !ok {
		t.Fatal("the row isn't on screen")
	}
	// The row's buttons show under the pointer: Pause, Edit and Delete.
	if _, ok := ts.w.FindButtonIn("Delete", ts.regions.side); ok {
		t.Error("a row has its buttons without the pointer on it")
	}
	ts.w.Move(float32(row.Min.X+3), float32(row.Min.Y+3))
	ts.w.Frame()
	for _, name := range []string{"Pause", "Edit", "Delete"} {
		if b, ok := ts.w.FindButtonIn(name, ts.regions.side); !ok || b.Min.Y < row.Min.Y-12 || b.Max.Y > row.Max.Y+12 {
			t.Fatalf("under the pointer the row's %s is at %v, the row's text at %v", name, b, row)
		}
	}
	del, _ := ts.w.FindButtonIn("Delete", ts.regions.side)
	ts.w.Click(float32(del.Min.X+del.Dx()/2), float32(del.Min.Y+del.Dy()/2))
	ts.w.Frame()
	if _, ok := ts.w.Find("Delete this alert?"); !ok {
		t.Fatal("the row's bin asked nothing")
	}
	if _, ok := ts.w.Find(`Doing this will permanently delete your "BTC at 100" alert.`); !ok {
		t.Errorf("the dialog doesn't say what goes: %q", toastTexts(ts))
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 0 || len(ts.alertsOf().list) != 3 {
		t.Fatalf("Enter asked %q", calls)
	}
	// The line's bin asks too, and its Delete deletes.
	ts.w.Move(300, 300) // off the row: its buttons go
	ts.w.Frame()
	ts.alertLineEvent(chart.PriceLineEvent{Owner: alertLinesOwner, ID: "a1", Kind: "close"})
	ts.w.Frame()
	if _, ok := ts.w.Find("Delete this alert?"); !ok {
		t.Fatal("the line's bin asked nothing")
	}
	d := &ts.alertsOf().del
	ts.clickButton(t, "Delete")
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != "remove a1" || len(ts.alertsOf().list) != 2 {
		t.Fatalf("Delete asked %q", calls)
	}
	// The row's menu's Delete asks as well.
	ts.openAlertRowMenu("a2", ts.regions.side.Min)
	p := &ts.alertsOf().page
	p.rowActs[3]()
	ts.w.Frame()
	if !d.dialog.IsOpen(&ts.host) {
		t.Error("the menu's Delete asked nothing")
	}
}

// The row's Pause and Edit do what the menu's do.
func TestARowsButtons(t *testing.T) {
	fa := threeAlerts()
	ts := alertsPageShell(t, fa, "")
	row, _ := ts.w.Find("BTC at 100")
	ts.w.Move(float32(row.Min.X+3), float32(row.Min.Y+3))
	ts.w.Frame()
	b, ok := ts.w.FindButtonIn("Pause", ts.regions.side)
	if !ok {
		t.Fatal("an active alert's row has no Pause")
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.w.Frame()
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != `update a1 {"active":false}` {
		t.Fatalf("the row's Pause asked %q", calls)
	}
	ts.w.Move(float32(row.Min.X+3), float32(row.Min.Y+4))
	ts.w.Frame()
	if _, ok := ts.w.FindButtonIn("Restart", ts.regions.side); !ok {
		t.Error("a paused alert's row has no Restart")
	}
	b, _ = ts.w.FindButtonIn("Edit", ts.regions.side)
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.w.Frame()
	if d := ts.alertDialog(); !d.open || d.editID != "a1" {
		t.Errorf("the row's Edit opened the dialog: %v, on %q", d.open, d.editID)
	}
}

// Search shows a field under the buttons, and the list has the alerts whose text, name or symbol has what
// is typed; with none, "0 alerts". Escape closes it and the list is whole again.
func TestSearchFiltersTheList(t *testing.T) {
	ts := alertsPageShell(t, threeAlerts(), "")
	ts.clickButton(t, "Search")
	ts.w.Frame()
	ts.w.Type("eth")
	ts.w.Frame()
	if got := ts.listedAlerts(); len(got) != 1 || got[0] != "a2" {
		t.Fatalf("a search for eth lists %q", got)
	}
	if _, ok := ts.w.Find("BTC at 100"); ok {
		t.Error("the list still shows an alert the search doesn't have")
	}
	ts.w.Type("zz")
	ts.w.Frame()
	if _, ok := ts.w.Find("0 alerts"); !ok || len(ts.listedAlerts()) != 0 {
		t.Errorf("a search that finds nothing shows %q", ts.sideTexts())
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.w.Frame()
	if p := &ts.alertsOf().page; p.searching || len(ts.listedAlerts()) != 3 {
		t.Errorf("after Escape the search is open: %v, and %d alerts are listed", p.searching, len(ts.listedAlerts()))
	}
}

// A fill's toast names the order as tradingview.com does (50.3).
func TestAnOrdersToastTitle(t *testing.T) {
	for want, x := range map[string]paper.Execution{
		"Market order executed on":      {PriceKind: "ask"},
		"Limit order executed on":       {Note: "limit order"},
		"Stop order executed on":        {Note: "stop order"},
		"Take Profit order executed on": {Note: "take profit"},
		"Stop Loss order executed on":   {Note: "stop loss"},
	} {
		if got := alOrderTitle(x); got != want {
			t.Errorf("%+v is titled %q, want %q", x, got, want)
		}
	}
	if got := alOrderTitle(paper.Execution{Note: "closed", PriceKind: "bid"}); got != "Market order executed on" {
		t.Errorf("a closed position's fill is titled %q", got)
	}
}
