package shell

import (
	"encoding/json"
	"image"
	"slices"
	"testing"
)

// The Alerts page as measured (32.2): a segmented control 268 × 34, 16 in from the panel and 12 under its
// top, with the tabs Alerts and Log; under it a row of 38 × 38 buttons, 48 under the panel's top, Create
// Alert 8 in from the left and Options 8 in from the right; an empty list says so and offers Create alert,
// 34 high. A row is (P): TradingView's list needs an account.
const (
	pageHeadW, pageHeadH = 268, 34
	pageHeadX, pageHeadY = 16, 12
	pageToolY, pageTool  = 48, 38
	pageToolIn           = 8
)

// Three alerts: an active price alert with a name, one the user stopped, and one that fired once and stopped.
var pageAlerts = []string{
	`{"id":"a1","symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"once","active":true,"fired":0,"name":"BTC at 100","createdAt":"2026-01-01T10:00:00.000Z","expires":null}`,
	`{"id":"a2","symbol":"BINANCE:ETHUSDT","tf":"1h","left":"close","op":">","right":2000,"trigger":"oncePerBar","active":false,"fired":0,"createdAt":"2026-01-02T10:00:00.000Z"}`,
	`{"id":"a3","symbol":"US:AAPL","tf":"1D","left":"close","op":"crossesBelow","right":150,"trigger":"once","active":false,"stopReason":"triggered","fired":1,"lastFiredAt":"2026-01-04T15:30:00.000Z","createdAt":"2026-01-03T10:00:00.000Z"}`,
}

var pageLog = []string{
	`{"id":"e1","alertId":"a3","symbol":"US:AAPL","tf":"1D","text":"Alert: US:AAPL 1D: close Crossing Down 150 (price 149.5)","price":149.5,"at":"2026-01-04T15:30:00.000Z"}`,
	`{"id":"e0","alertId":"a2","symbol":"BINANCE:ETHUSDT","tf":"1h","text":"Alert expired","at":"2026-01-03T08:05:00.000Z","stopReason":"expired"}`,
}

// pageShell is a shell with fa's alerts and the Alerts page open.
func alertsPageShell(t *testing.T, fa *alertsFake, stateJSON string) *testShell {
	t.Helper()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Alerts = fa })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleAlerts(t)
	ts.openRailPage("alerts")
	ts.w.Frame()
	ts.w.Frame()
	return ts
}

func threeAlerts() *alertsFake {
	fa := &alertsFake{}
	fa.put(pageAlerts...)
	for _, e := range pageLog {
		fa.log = append(fa.log, json.RawMessage(e))
	}
	return fa
}

// sideTexts is the texts the side panel shows, top to bottom.
func (ts *testShell) sideTexts() []string {
	var out []string
	for _, x := range ts.w.Texts() {
		if x.Bounds.Overlaps(ts.regions.side) {
			out = append(out, x.Text)
		}
	}
	return out
}

func TestTheRailHasAlertsSecond(t *testing.T) {
	ts := alertsPageShell(t, &alertsFake{}, "")
	wl, ok1 := ts.w.FindButtonIn("Watchlist", ts.regions.rail)
	al, ok2 := ts.w.FindButtonIn("Alerts", ts.regions.rail)
	if !ok1 || !ok2 || al.Min.Y-wl.Min.Y != 46 || al.Min.X != wl.Min.X {
		t.Fatalf("the rail has Watchlist at %v and Alerts at %v", wl, al)
	}
	if got := ts.sidePage().ID; got != "alerts" {
		t.Errorf("the side panel shows %q", got)
	}
	plain := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	plain.w.Frame()
	if _, ok := plain.w.FindButtonIn("Alerts", plain.regions.rail); ok {
		t.Error("a shell without alerts has the rail's button")
	}
}

func TestThePagesHeadAndTabs(t *testing.T) {
	ts := alertsPageShell(t, &alertsFake{}, "")
	side := ts.regions.side
	p := &ts.alertsOf().page
	want := image.Rect(side.Min.X+pageHeadX, side.Min.Y+pageHeadY, side.Min.X+pageHeadX+pageHeadW, side.Min.Y+pageHeadY+pageHeadH)
	if p.headRect != want {
		t.Errorf("the segmented control is at %v, want %v", p.headRect, want)
	}
	a, okA := ts.w.Find("Alerts")
	l, okL := ts.w.Find("Log")
	if !okA || !okL || !a.In(want) || !l.In(want) || a.Min.X > l.Min.X {
		t.Errorf("the tabs are at %v and %v", a, l)
	}
	create, ok := ts.w.FindButton("Create Alert")
	if !ok || create.Size() != image.Pt(pageTool, pageTool) || create.Min != side.Min.Add(image.Pt(pageToolIn, pageToolY)) {
		t.Errorf("Create Alert is at %v", create)
	}
	if opts, ok := ts.w.FindButton("Options"); !ok || opts.Max.X != side.Max.X-pageToolIn || opts.Min.Y != create.Min.Y {
		t.Errorf("Options is at %v", opts)
	}
	// Nothing yet: a sentence, and the button, which opens the dialog on the chart's last price.
	btn, ok := ts.w.FindButton("Create alert")
	if !ok || btn.Dy() != 34 {
		t.Fatalf("the empty page's button is at %v", btn)
	}
	ts.w.Click(float32(btn.Min.X+btn.Dx()/2), float32(btn.Min.Y+btn.Dy()/2))
	ts.w.Frame()
	if d := ts.alertDialog(); !d.open || d.symbol != "BINANCE:BTCUSDT" {
		t.Error("the button opened no dialog on the chart's symbol")
	}
	ts.closeAlertDialog()
	ts.w.Frame()
	ts.w.Click(float32(l.Min.X+2), float32(l.Min.Y+2))
	ts.w.Frame()
	if p.tab != 1 {
		t.Error("a click on Log didn't show the log")
	}
}

func TestARowShowsSymbolConditionAndStatus(t *testing.T) {
	ts := alertsPageShell(t, threeAlerts(), "")
	got := ts.sideTexts()
	// Newest first, as TradingView's list starts (32.2).
	// A row says what the alert says first, then its ticker and its state, with the time of its last fire
	// (50.2): "Stopped — Triggered" for a Once only alert that fired, "Stopped manually" for a paused one.
	want := []string{"AAPL Crossing Down 150.00", "AAPL", "Stopped — Triggered", "Sun 4 Jan '26   15:30:00", "ETHUSDT Greater Than 2,000.00", "ETHUSDT", "Stopped manually", "BTC at 100", "BTCUSDT", "Active"}
	if !inOrder(got, want) {
		t.Fatalf("the page shows %q, want in order %q", got, want)
	}
}

func TestTheRowMenu(t *testing.T) {
	ts := alertsPageShell(t, threeAlerts(), "")
	p := &ts.alertsOf().page
	ts.openAlertRowMenu("a1", image.Pt(1000, 300))
	if got := labelsOf(p.rowMenu.Items); !slices.Equal(got, []string{"Pause", "Edit…", "Clone", "Delete", "", "Restart all inactive", "Pause all", "Delete all inactive"}) {
		t.Errorf("an active alert's menu is %q", got)
	}
	p.rowMenu.Close(&ts.host)
	ts.openAlertRowMenu("a2", image.Pt(1000, 300))
	if got := labelsOf(p.rowMenu.Items); !slices.Equal(got, []string{"Restart", "Edit…", "Clone", "Delete", "", "Restart all inactive", "Pause all", "Delete all inactive"}) {
		t.Errorf("a stopped alert's menu is %q", got)
	}
	// A right click on a row opens it for that row.
	p.rowMenu.Close(&ts.host)
	ts.w.Frame()
	r, ok := ts.w.Find("BTC at 100")
	if !ok {
		t.Fatal("the row isn't on screen")
	}
	ts.w.RightClick(float32(r.Min.X+3), float32(r.Min.Y+3))
	ts.w.Frame()
	if !p.rowMenu.IsOpen(&ts.host) || p.menuOf != "a1" {
		t.Errorf("a right click opened the menu of %q", p.menuOf)
	}
	// The list changes between the press and the frame that reads it: the menu is still the pressed row's.
	p.rowMenu.Close(&ts.host)
	ts.w.Frame()
	st := ts.alertsOf()
	st.post(ts.Shell, func(*Shell) {
		st.putAlert(json.RawMessage(`{"id":"a0","symbol":"BINANCE:SOLUSDT","tf":"1m","left":"close","op":"crosses","right":5,"trigger":"once","active":true,"fired":0,"createdAt":"2026-01-09T10:00:00.000Z"}`))
	})
	ts.w.RightClick(float32(r.Min.X+3), float32(r.Min.Y+3))
	ts.w.Frame()
	if !p.rowMenu.IsOpen(&ts.host) || p.menuOf != "a1" {
		t.Errorf("a right click on a row that moved opened the menu of %q", p.menuOf)
	}
}

func TestPauseIsOnePatch(t *testing.T) {
	fa := threeAlerts()
	ts := alertsPageShell(t, fa, "")
	ts.alertRowAction("a1", "Pause")
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != `update a1 {"active":false}` {
		t.Fatalf("Pause asked %q", calls)
	}
	if v, _ := ts.alertsOf().alertByID("a1"); v.Status != "stopped" {
		t.Errorf("after Pause the alert is %q", v.Status)
	}
	ts.alertRowAction("a3", "Restart")
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != `update a3 {"active":true,"lastBar":null,"lastBars":{}}` {
		t.Fatalf("Restart asked %q", calls)
	}
	ts.alertRowAction("a2", "Remove")
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != "remove a2" || len(ts.alertsOf().list) != 2 {
		t.Fatalf("Remove asked %q", calls)
	}
}

func TestCloneIsOneAddOfTheSame(t *testing.T) {
	fa := threeAlerts()
	ts := alertsPageShell(t, fa, "")
	ts.alertRowAction("a3", "Clone")
	ts.settleAlerts(t)
	calls := fa.said()
	want := `add {"symbol":"US:AAPL","tf":"1D","left":"close","op":"crossesBelow","right":150,"trigger":"once"}`
	if len(calls) != 1 || calls[0] != want {
		t.Fatalf("Clone asked %q, want %q", calls, want)
	}
	if len(ts.alertsOf().list) != 4 {
		t.Errorf("after Clone there are %d alerts", len(ts.alertsOf().list))
	}
}

func TestTheLogTab(t *testing.T) {
	ts := alertsPageShell(t, threeAlerts(), `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"settings":{"utc":true}}`)
	ts.alertsOf().page.tab = 1
	ts.w.Frame()
	got := ts.sideTexts()
	// Under a heading for each day, an entry says what fired in the list's words, then the ticker and the
	// time (50.2).
	want := []string{"JANUARY 4", "AAPL Crossing Down 150.00", "AAPL", "15:30:00", "JANUARY 3", "Alert expired", "ETHUSDT", "08:05:00"}
	if !inOrder(got, want) {
		t.Fatalf("the log shows %q, want in order %q", got, want)
	}
	// A fire comes first.
	ts.Shell.cfg.Alerts.(*alertsFake).fire(`{"id":"e2","alertId":"a1","symbol":"BINANCE:BTCUSDT","tf":"1m","text":"Alert: BTC at 100","price":100,"at":"2026-01-05T11:59:00.000Z"}`)
	ts.settleAlerts(t)
	ts.settleAlerts(t)
	if got := ts.sideTexts(); !inOrder(got, []string{"JANUARY 5", "BTC at 100", "BTCUSDT", "11:59:00", "JANUARY 4", "AAPL"}) {
		t.Errorf("after a fire the log shows %q", got)
	}
}

// An alert on a symbol that no chart shows is listed all the same.
func TestAnAlertOffTheChartsIsListed(t *testing.T) {
	fa := &alertsFake{}
	fa.put(`{"id":"z1","symbol":"FX:EURUSD","tf":"1m","left":"close","op":"crosses","right":1.1,"trigger":"once","active":true,"fired":0}`)
	ts := alertsPageShell(t, fa, "")
	if got := ts.sideTexts(); !inOrder(got, []string{"EURUSD Crossing 1.10", "EURUSD", "Active"}) {
		t.Fatalf("the page shows %q", got)
	}
	if n := len(ts.alertLinesOf(ts.cur())); n != 0 {
		t.Errorf("the chart of another symbol draws %d of its lines", n)
	}
}

func TestAClickOnARowShowsItsSymbol(t *testing.T) {
	ts := alertsPageShell(t, threeAlerts(), "")
	r, ok := ts.w.Find("ETHUSDT Greater Than 2,000.00")
	if !ok {
		t.Fatal("the row isn't on screen")
	}
	ts.w.Click(float32(r.Min.X+3), float32(r.Min.Y+3))
	ts.w.Frame()
	if got := ts.cur().shown.Symbol; got != "BINANCE:ETHUSDT" {
		t.Errorf("after a click on ETHUSDT's row the chart shows %s", got)
	}
	// A double click opens the alert to edit (32.15).
	r, _ = ts.w.Find("BTC at 100")
	x, y := float32(r.Min.X+3), float32(r.Min.Y+3)
	ts.w.Click(x, y)
	ts.w.Click(x, y)
	ts.w.Frame()
	if d := ts.alertDialog(); !d.open || d.editID != "a1" {
		t.Errorf("a double click opened the dialog on %q", d.editID)
	}
}
