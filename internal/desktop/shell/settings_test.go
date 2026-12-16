package shell

import (
	"encoding/json"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// settingsShell is a shell on stateJSON with its first chart on screen and the Settings dialog open.
func settingsShell(t *testing.T, stateJSON string) *testShell {
	t.Helper()
	ts := headerShell(t, stateJSON)
	press(t, ts.w, settingsName)
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("a click on the header's Settings button didn't open the dialog")
	}
	ts.w.Frame()
	return ts
}

// section shows the dialog's section called name.
func (ts *testShell) section(t *testing.T, name string) {
	t.Helper()
	press(t, ts.w, name)
	ts.w.Frame()
}

// retype puts text into the number field of the row called label, in place of what it has, and presses
// Enter, which is when the dialog takes the number. widest is the
// widest label of the section's rows with a control, after which the controls start.
func (ts *testShell) retype(t *testing.T, label, widest, text string) {
	t.Helper()
	card := ts.chartSettings.dialog.Rect()
	row, ok := findIn(ts.w, card, label)
	if !ok {
		t.Fatalf("the dialog has no row %q", label)
	}
	col, ok := findIn(ts.w, card, widest)
	if !ok {
		t.Fatalf("the dialog has no row %q", widest)
	}
	ts.w.Click(float32(col.Max.X+20+30), float32(row.Min.Y+row.Max.Y)/2)
	ts.Do(CmdSelectAll)
	ts.w.Frame()
	if text == "" {
		ts.w.Press(key.NameDeleteBackward, 0)
	} else {
		ts.w.Type(text)
	}
	ts.w.Press(key.NameReturn, 0) // the field takes the number; the dialog stays open
	ts.w.Frame()
}

// settingsJSON is the state's settings as JSON, "null" without any.
func (ts *testShell) settingsJSON(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	var b []byte
	ts.store.View(func(st *state.State) {
		var err error
		if b, err = st.Marshal(); err != nil {
			t.Fatal(err)
		}
	})
	var all struct {
		Settings map[string]json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	return all.Settings
}

// lookJSON is the first chart's own look as the state has it (H4), "null" without one: what the dialog writes
// besides the number of bars.
func (ts *testShell) lookJSON(t *testing.T) string {
	t.Helper()
	var all struct {
		Panes []struct {
			Look json.RawMessage `json:"look"`
		} `json:"panes"`
	}
	if err := json.Unmarshal(ts.store.Raw(), &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Panes) == 0 || all.Panes[0].Look == nil {
		return "null"
	}
	return string(all.Panes[0].Look)
}

// sameLook is whether the first chart's look is the JSON.
func (ts *testShell) sameLook(t *testing.T, js string) bool {
	t.Helper()
	same, _ := state.SameJSON([]byte(ts.lookJSON(t)), []byte(js))
	return same
}

// The header has TradingView's Settings button, at its right before the data sources' dot, with the
// tooltip "Settings". It opens the dialog, and so does the menu bar's Settings…, which is enabled.
func TestSettingsButton(t *testing.T) {
	ts := headerShell(t, "")
	r := button(t, ts.w, settingsName)
	dot := ts.header.dotRect
	if r.Dx() != 38 || r.Dy() != 38 || r.Min.Y != 0 || r.Max.X != dot.Min.X {
		t.Errorf("the Settings button is at %v, want 38 × 38 at the top, ending where the dot's box starts at %d", r, dot.Min.X)
	}
	if ts.header.settings.Tip.Name != "Settings" || !ts.header.settings.Tip.Keys.IsZero() {
		t.Errorf("its tooltip is %+v, want Settings without a key", ts.header.settings.Tip)
	}
	if !ts.Enabled(CmdSettings) {
		t.Error("the menu bar's Settings… is disabled")
	}
	press(t, ts.w, settingsName)
	d := &ts.chartSettings.dialog
	if !d.IsOpen(&ts.host) {
		t.Fatal("a click didn't open the dialog")
	}
	ts.w.Frame()
	if _, ok := ts.w.Find("Settings"); !ok {
		t.Error("the dialog has no title Settings")
	}
	press(t, ts.w, "Cancel")
	if d.IsOpen(&ts.host) {
		t.Fatal("Cancel left the dialog open")
	}

	// From the menu bar.
	ts.Do(CmdSettings)
	ts.w.Frame()
	if !d.IsOpen(&ts.host) {
		t.Fatal("the menu bar's Settings… didn't open the dialog")
	}
	// Asked again while it is open, or while another dialog is, it does nothing.
	ts.Do(CmdSettings)
	ts.w.Frame()
	if !d.IsOpen(&ts.host) {
		t.Error("a second Settings… closed the dialog")
	}
	press(t, ts.w, "Cancel")
	ts.w.Press("B", 0) // symbol search
	if !ts.host.Modal() {
		t.Fatal("a letter didn't open symbol search")
	}
	ts.Do(CmdSettings)
	ts.w.Frame()
	if d.IsOpen(&ts.host) {
		t.Error("Settings… opened over another dialog")
	}
}

// The dialog shows what the state has: the sections Symbol and Canvas, with the time zone, the number of
// bars, the grid's lines and the margins.
func TestSettingsShowsTheState(t *testing.T) {
	ts := settingsShell(t, `{"settings":{"bars":4500,"utc":true,"volume":false,"look":{"grid":"vert","marginTop":25,"marginBottom":0}}}`)
	d := &ts.chartSettings
	if got := d.tabs.Labels; strings.Join(got, ", ") != "Symbol, Status line, Canvas" {
		t.Errorf("the sections are %q", got)
	}
	if d.tabs.Selected != 0 {
		t.Errorf("the dialog opens on section %d, want Symbol", d.tabs.Selected)
	}
	card := d.dialog.Rect()
	for _, text := range []string{"DATA MODIFICATION", "Timezone", "Bars to load per chart"} {
		if _, ok := findIn(ts.w, card, text); !ok {
			t.Errorf("Symbol has no %q", text)
		}
	}
	if got := d.zone.Options[d.zone.Value]; got != "UTC" {
		t.Errorf("the time zone says %q, want UTC", got)
	}
	if got := d.bars.Text(); got != "4500" {
		t.Errorf("the bars field has %q, want 4500", got)
	}
	ts.section(t, "Canvas")
	for _, text := range []string{"CHART BASIC STYLES", "MARGINS", "Top", "Bottom", "%"} {
		if _, ok := findIn(ts.w, d.dialog.Rect(), text); !ok {
			t.Errorf("Canvas has no %q", text)
		}
	}
	if !d.vert.Value || d.horz.Value {
		t.Errorf("the grid's lines are ticked vertical %v, horizontal %v; the state has only the vertical ones", d.vert.Value, d.horz.Value)
	}
	if d.top.Text() != "25" || d.bottom.Text() != "0" {
		t.Errorf("the margins say %q and %q, want 25 and 0", d.top.Text(), d.bottom.Text())
	}
	// And the chart has them.
	if ts.chart.Margins != (chart.Margins{Top: 0.25, Bottom: 0}) || ts.chart.NoVertGrid || !ts.chart.NoHorzGrid || ts.chart.ShowVolume {
		t.Errorf("the chart has margins %+v, no vertical lines %v, no horizontal lines %v, volume %v",
			ts.chart.Margins, ts.chart.NoVertGrid, ts.chart.NoHorzGrid, ts.chart.ShowVolume)
	}

	// A state without settings shows the defaults: UTC, as TradingView (30.12), 3000 bars, both kinds of line,
	// and TradingView's margins of 10% and 8%.
	ts = settingsShell(t, "")
	d = &ts.chartSettings
	if d.zone.Value != zoneUTC || d.bars.Text() != "3000" || !d.vert.Value || !d.horz.Value || d.top.Text() != "10" || d.bottom.Text() != "8" {
		t.Errorf("the defaults are zone %d, %q bars, lines %v and %v, margins %q and %q",
			d.zone.Value, d.bars.Text(), d.vert.Value, d.horz.Value, d.top.Text(), d.bottom.Text())
	}
	if ts.chart.Margins != chart.DefaultMargins {
		t.Errorf("the chart's margins are %+v, want the default %+v", ts.chart.Margins, chart.DefaultMargins)
	}
}

// Ok writes what was changed and nothing else, in one write, and the chart follows: another number of
// bars loads again, and the horizontal lines go.
func TestSaveSettings(t *testing.T) {
	ts := settingsShell(t, "")
	writes := 0
	stop := ts.store.Subscribe(func(state.Change) { writes++ })
	defer stop()
	ts.retype(t, "Bars to load per chart", "Bars to load per chart", "5000")
	ts.section(t, "Canvas")
	press(t, ts.w, "Horizontal grid lines")
	asked := len(ts.data.calls())
	press(t, ts.w, "Ok")
	if ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("Ok left the dialog open")
	}
	if writes != 1 {
		t.Errorf("Ok wrote the state %d times, want once", writes)
	}
	got := ts.settingsJSON(t)
	// The look is the chart's own (H4): settings.look stays as it was. The new state's first save also writes the
	// zone on screen, UTC (view.go's update), and a layout's edit the switches of its sync.
	if len(got) != 4 || string(got["bars"]) != "5000" || string(got["utc"]) != "true" || got["look"] != nil || !ts.sameLook(t, `{"grid":"vert"}`) {
		t.Errorf("the settings are %s and the chart's look %s, want bars 5000 and the zone, and the vertical lines alone in the chart's look", got, ts.lookJSON(t))
	}
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	calls := ts.data.calls()
	if len(calls) != asked+1 || calls[len(calls)-1].Limit != 5000 {
		t.Errorf("after Ok the loads are %+v, want one more, for 5000 bars", calls[asked:])
	}
	if !ts.chart.NoHorzGrid {
		t.Error("the horizontal lines are still on the chart")
	}

	// Ok with nothing changed writes nothing.
	press(t, ts.w, settingsName)
	ts.w.Frame()
	press(t, ts.w, "Ok")
	if writes != 1 {
		t.Errorf("Ok without a change wrote the state: %d writes", writes)
	}
}

// The number of bars is kept within 200 and the most a chart loads. A field without a number goes back to
// the number it had, as tradingview.com's number fields do.
func TestBarsAreClamped(t *testing.T) {
	for _, tc := range []struct{ typed, want string }{
		{"100", "200"},
		{"99999", "50000"},
		{"", "777"},         // no number: the last one stays
		{"-", "777"},        //
		{"1234.9", "12349"}, // the point isn't taken
		{"0", "200"},
	} {
		ts := settingsShell(t, `{"settings":{"bars":777}}`)
		ts.retype(t, "Bars to load per chart", "Bars to load per chart", tc.typed)
		press(t, ts.w, "Ok")
		if got := string(ts.settingsJSON(t)["bars"]); got != tc.want {
			t.Errorf("%q typed: settings.bars is %s, want %s", tc.typed, got, tc.want)
		}
	}
}

// What the dialog doesn't show is as it was after Ok: the browser's chart look, its CSV format and its
// other settings, and keys that neither knows.
func TestOtherSettingsSurvive(t *testing.T) {
	const before = `{"settings":{"theme":"light","utc":true,"stayInDrawMode":true,"syncCrosshair":true,` +
		`"look":{"up":"#00ff00","down":"","bg":"#101418","grid":"horz","borders":true,"wicks":false,"priceLine":false,"later":{"a":1}},` +
		`"csv":{"time":"iso","off":["volume"]},"favoriteTfs":["1h"],"newer":[1,2,3]}}`
	ts := settingsShell(t, before)
	ts.retype(t, "Bars to load per chart", "Bars to load per chart", "2000")
	ts.section(t, "Canvas")
	ts.retype(t, "Top", "Bottom", "30")
	press(t, ts.w, "Ok")
	got := ts.settingsJSON(t)
	var want struct {
		Settings map[string]json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal([]byte(before), &want); err != nil {
		t.Fatal(err)
	}
	for key, was := range want.Settings {
		if same, _ := state.SameJSON(was, got[key]); !same {
			t.Errorf("settings.%s is %s, was %s", key, got[key], was)
		}
	}
	if string(got["bars"]) != "2000" {
		t.Errorf("settings.bars is %s, want 2000", got["bars"])
	}
	// The bars, and syncSymbol, which an edit of the layout writes beside the syncCrosshair it had.
	if len(got) != len(want.Settings)+2 {
		t.Errorf("the settings have %d keys, want the %d there were, bars and syncSymbol", len(got), len(want.Settings))
	}
	// settings.look is what it was, and the chart's own look has the margin (H4).
	if !ts.sameLook(t, `{"marginTop":30}`) {
		t.Errorf("the chart's look is %s, want marginTop 30", ts.lookJSON(t))
	}
}

// What is changed shows on the chart at once, before Ok, and nothing is written until then.
func TestSettingsPreview(t *testing.T) {
	ist := time.FixedZone("", 5*3600+1800)
	ts := clockShell(t, hourly, ist, closedBars, image.Pt(1280, 800), 1)
	press(t, ts.w, settingsName)
	ts.w.Frame()
	writes := 0
	stop := ts.store.Subscribe(func(state.Change) { writes++ })
	defer stop()
	d := &ts.chartSettings

	// The time zone: the select has TradingView's first row and the clock's local time.
	if len(d.zone.Options) != 2 || d.zone.Options[zoneUTC] != "UTC" || d.zone.Options[zoneLocal] != "(UTC+5:30) Local time" {
		t.Fatalf("the time zones are %q", d.zone.Options)
	}
	press(t, ts.w, "(UTC+5:30) Local time")
	ts.w.Frame()
	r, ok := findLast(ts.w, "UTC")
	if !ok {
		t.Fatal("the select's list has no UTC")
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	if ts.loads.Pending() != "" { // a zone that needs the bars again
		waitForLoad(t, ts.Shell, ts.w, ts.data)
	}
	if shift := ts.chart.Data().Shift; shift != 0 {
		t.Errorf("with UTC picked the chart's times are shifted by %d s", shift)
	}
	if got := ts.clockText(t); got != "12:00 UTC" {
		t.Errorf("with UTC picked the clock says %q", got)
	}

	ts.section(t, "Canvas")
	press(t, ts.w, "Vertical grid lines")
	if !ts.chart.NoVertGrid || ts.chart.NoHorzGrid {
		t.Errorf("after the vertical lines' box was cleared: no vertical %v, no horizontal %v", ts.chart.NoVertGrid, ts.chart.NoHorzGrid)
	}
	ts.retype(t, "Top", "Bottom", "35")
	ts.retype(t, "Bottom", "Bottom", "0")
	if ts.chart.Margins != (chart.Margins{Top: 0.35, Bottom: 0}) {
		t.Errorf("the chart's margins are %+v, want 35%% and 0", ts.chart.Margins)
	}
	// A margin over 50 becomes 50, as on tradingview.com.
	ts.retype(t, "Top", "Bottom", "70")
	if ts.chart.Margins.Top != 0.5 || d.top.Text() != "50" || d.top.Invalid {
		t.Errorf("with 70 entered the top margin is %v and the field says %q", ts.chart.Margins.Top, d.top.Text())
	}
	if writes != 0 || ts.stateUTC() != "false" {
		t.Errorf("the state was written %d times before Ok", writes)
	}

	press(t, ts.w, "Ok")
	if writes != 1 {
		t.Errorf("Ok wrote the state %d times, want once", writes)
	}
	got := ts.settingsJSON(t)
	// The zone is the chart's own too: UTC differs from the saved local time.
	if string(got["utc"]) != "false" || got["look"] != nil {
		t.Errorf("the settings are %s", got)
	}
	if !ts.sameLook(t, `{"utc":true,"grid":"horz","marginTop":50,"marginBottom":0}`) {
		t.Errorf("the chart's look is %s", ts.lookJSON(t))
	}
	if ts.chart.Margins != (chart.Margins{Top: 0.5, Bottom: 0}) || !ts.chart.NoVertGrid {
		t.Error("the chart lost what Ok kept")
	}
	if ts.loads.Pending() != "" {
		t.Error("Ok loaded the chart again though the number of bars and the zone on screen are the same")
	}
}

// Cancel puts the chart back and writes nothing.
func TestCancel(t *testing.T) {
	ts := settingsShell(t, `{"settings":{"bars":2500}}`)
	writes := 0
	stop := ts.store.Subscribe(func(state.Change) { writes++ })
	defer stop()
	asked := len(ts.data.calls())
	ts.retype(t, "Bars to load per chart", "Bars to load per chart", "9000")
	ts.section(t, "Canvas")
	press(t, ts.w, "Horizontal grid lines")
	ts.retype(t, "Top", "Bottom", "40")
	if !ts.chart.NoHorzGrid || ts.chart.Margins.Top != 0.4 {
		t.Fatal("the changes didn't show before Cancel")
	}
	press(t, ts.w, "Cancel")
	if ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("Cancel left the dialog open")
	}
	if ts.chart.NoHorzGrid || ts.chart.Margins != chart.DefaultMargins {
		t.Errorf("after Cancel the chart has no horizontal lines %v, margins %+v", ts.chart.NoHorzGrid, ts.chart.Margins)
	}
	if writes != 0 {
		t.Errorf("Cancel wrote the state %d times", writes)
	}
	if got := ts.settingsJSON(t); len(got) != 1 || string(got["bars"]) != "2500" {
		t.Errorf("the settings are %s after Cancel", got)
	}
	if n := len(ts.data.calls()); n != asked || ts.loads.Pending() != "" {
		t.Errorf("Cancel loaded the chart again: %d loads, were %d", n, asked)
	}
	// The dialog opens again with what the state has, on the section it was left on.
	press(t, ts.w, settingsName)
	ts.w.Frame()
	d := &ts.chartSettings
	if d.tabs.Selected != sectionCanvas || d.bars.Text() != "2500" || !d.horz.Value || d.top.Text() != "10" {
		t.Errorf("opened again: section %d, %q bars, horizontal lines %v, top %q", d.tabs.Selected, d.bars.Text(), d.horz.Value, d.top.Text())
	}
}

// Esc, the close button and Enter keep what was changed, as on tradingview.com, where only Cancel puts it
// back.
func TestClosingKeeps(t *testing.T) {
	for _, how := range []string{"Esc", "Close"} {
		ts := settingsShell(t, "")
		ts.section(t, "Canvas")
		press(t, ts.w, "Vertical grid lines")
		switch how {
		case "Esc":
			ts.w.Press(key.NameEscape, 0)
		case "Close":
			press(t, ts.w, "Close")
		}
		ts.w.Frame()
		if ts.chartSettings.dialog.IsOpen(&ts.host) {
			t.Fatalf("%s left the dialog open", how)
		}
		if !ts.sameLook(t, `{"grid":"horz"}`) {
			t.Errorf("after %s the chart's look is %s, want the horizontal lines alone", how, ts.lookJSON(t))
		}
		if !ts.chart.NoVertGrid {
			t.Errorf("after %s the vertical lines are back on the chart", how)
		}
	}
}

// A window that closes with the dialog open (⌘Q, its close button, a signal) keeps the changes the chart is
// showing, in one write, as the dialog's own close does. The number in a field that is being typed in is
// taken as when the field is left.
func TestClosingTheWindowKeepsTheSettings(t *testing.T) {
	for _, tc := range []struct{ name, typed, look string }{
		{"a checkbox", "", `{"grid":"horz"}`},
		{"and a number being typed", "35", `{"grid":"horz","marginTop":35}`},
		{"and one over the most", "70", `{"grid":"horz","marginTop":50}`},
		{"and no number", "-", `{"grid":"horz"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts := settingsShell(t, "")
			writes := 0
			defer ts.store.Subscribe(func(state.Change) { writes++ })()
			ts.section(t, "Canvas")
			press(t, ts.w, "Vertical grid lines")
			if tc.typed != "" {
				card := ts.chartSettings.dialog.Rect()
				row, ok := findIn(ts.w, card, "Top")
				col, ok2 := findIn(ts.w, card, "Bottom")
				if !ok || !ok2 {
					t.Fatal("the dialog has no margins")
				}
				ts.w.Click(float32(col.Max.X+20+30), float32(row.Min.Y+row.Max.Y)/2)
				ts.Do(CmdSelectAll)
				ts.w.Frame()
				ts.w.Type(tc.typed)
				ts.w.Frame()
				if got := ts.chartSettings.top.Text(); got != tc.typed {
					t.Fatalf("the field has %q, want %q", got, tc.typed)
				}
			}
			if !ts.chart.NoVertGrid || writes != 0 {
				t.Fatalf("before the close the vertical lines are gone: %v, writes: %d", ts.chart.NoVertGrid, writes)
			}
			ts.Close()
			got := ts.settingsJSON(t)
			// With the zone on screen, which the new state's first save writes.
			if !ts.sameLook(t, tc.look) || got["look"] != nil || string(got["utc"]) != "true" {
				t.Errorf("after the window closed the settings are %s and the chart's look %s, want the look %s and the zone", got, ts.lookJSON(t), tc.look)
			}
			if writes != 1 {
				t.Errorf("closing the window wrote the state %d times, want once", writes)
			}
			ts.Close()
			if writes != 1 {
				t.Errorf("a second Close wrote the state: %d writes", writes)
			}
		})
	}
}

// A window that closes writes nothing when nothing was changed in the open dialog, or when Cancel had put
// the changes back. A number of bars that is kept then loads nothing more.
func TestClosingTheWindowWritesOnlyChanges(t *testing.T) {
	ts := settingsShell(t, "")
	writes := 0
	defer ts.store.Subscribe(func(state.Change) { writes++ })()
	ts.Close()
	if writes != 0 {
		t.Errorf("closing the window with an untouched dialog wrote the state %d times", writes)
	}

	ts = settingsShell(t, "")
	defer ts.store.Subscribe(func(state.Change) { writes++ })()
	ts.section(t, "Canvas")
	press(t, ts.w, "Vertical grid lines")
	press(t, ts.w, "Cancel")
	ts.Close()
	if writes != 0 {
		t.Errorf("closing the window after Cancel wrote the state %d times", writes)
	}

	ts = settingsShell(t, "")
	ts.retype(t, "Bars to load per chart", "Bars to load per chart", "5000")
	ts.Close()
	if got := string(ts.settingsJSON(t)["bars"]); got != "5000" {
		t.Errorf("after the window closed settings.bars is %q, want 5000", got)
	}
	if ts.loads.Busy() {
		t.Error("a load is under way after Close")
	}
}

// The menu bar's Settings… closes a menu that is open: under the card, which has the presses, nothing would.
func TestSettingsClosesAnOpenMenu(t *testing.T) {
	ts := headerShell(t, "")
	ts.toggleMainMenu()
	ts.w.Frame()
	if !ts.mainMenu.menu.IsOpen(&ts.host) {
		t.Fatal("the main menu isn't open")
	}
	ts.Do(CmdSettings)
	ts.w.Frame()
	d := &ts.chartSettings.dialog
	if !d.IsOpen(&ts.host) || ts.mainMenu.menu.IsOpen(&ts.host) {
		t.Fatalf("after Settings… the dialog is open: %v, the menu: %v", d.IsOpen(&ts.host), ts.mainMenu.menu.IsOpen(&ts.host))
	}
	ts.w.Frame()
	if _, ok := ts.w.Find("Help"); ok {
		t.Error("the menu's rows are still drawn")
	}
	press(t, ts.w, "Cancel")
	if ts.host.Any() {
		t.Error("something is open after Cancel")
	}
}

// The foot has TradingView's Template menu, whose Apply defaults puts every section back to how a new
// chart has it, on the chart at once and in the state with Ok.
func TestApplyDefaults(t *testing.T) {
	ts := settingsShell(t, `{"settings":{"bars":4500,"utc":true,"volume":false,"look":{"up":"#00ff00","grid":"none","marginTop":25,"marginBottom":3}}}`)
	d := &ts.chartSettings
	r := button(t, ts.w, "Template")
	card := d.dialog.Rect()
	if r.Dx() != 100 || r.Dy() != 34 || r.Min.X != card.Min.X+20 || r.Max.Y != card.Max.Y-16 {
		t.Errorf("the Template button is at %v in the card %v, want 100 × 34, 20 from its left and 16 from its bottom", r, card)
	}
	press(t, ts.w, "Template")
	ts.w.Frame()
	row, ok := findLast(ts.w, "Apply defaults")
	if !ok {
		t.Fatal("the Template menu has no Apply defaults")
	}
	ts.w.Click(centre(row))
	ts.w.Frame()
	if ts.loads.Pending() != "" { // the local time, when it needs the bars again
		waitForLoad(t, ts.Shell, ts.w, ts.data)
	}
	if !d.dialog.IsOpen(&ts.host) {
		t.Fatal("Apply defaults closed the dialog")
	}
	if d.zone.Value != zoneUTC || d.bars.Text() != "3000" || !d.vert.Value || !d.horz.Value || d.top.Text() != "10" || d.bottom.Text() != "8" {
		t.Errorf("after Apply defaults: zone %d, %q bars, lines %v and %v, margins %q and %q",
			d.zone.Value, d.bars.Text(), d.vert.Value, d.horz.Value, d.top.Text(), d.bottom.Text())
	}
	if ts.chart.ShowVolume || ts.chart.NoVertGrid || ts.chart.NoHorzGrid || ts.chart.Margins != chart.DefaultMargins {
		t.Error("the chart doesn't show the defaults")
	}
	if got := button(t, ts.w, "Template"); got != r {
		t.Errorf("the Template button is at %v after a pick, was at %v", got, r)
	}
	press(t, ts.w, "Ok")
	got := ts.settingsJSON(t)
	if string(got["bars"]) != "3000" || string(got["utc"]) != "true" || string(got["volume"]) != "false" {
		t.Errorf("the settings are %s", got)
	}
	// settings.look is the default of charts without a look of their own and stays; the chart's own look has
	// what differs from it.
	if same, _ := state.SameJSON(got["look"], []byte(`{"up":"#00ff00","grid":"none","marginTop":25,"marginBottom":3}`)); !same {
		t.Errorf("settings.look is %s", got["look"])
	}
	if !ts.sameLook(t, `{"grid":"both","marginTop":10,"marginBottom":8}`) {
		t.Errorf("the chart's look is %s", ts.lookJSON(t))
	}
}

// Under the sections the dialog says where everything is saved, when it is told.
func TestDataDirLine(t *testing.T) {
	const line = "Everything you save is in /tmp/x/data."
	var ts *testShell
	ts = openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) { cfg.DataDir = "/tmp/x/data" })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	press(t, ts.w, settingsName)
	ts.w.Frame()
	card := ts.chartSettings.dialog.Rect()
	r, ok := findIn(ts.w, card, line)
	if !ok {
		t.Fatalf("the dialog doesn't say %q", line)
	}
	// The hints' text: 13 sp in lines of 18 dp.
	if r.Dy() == 0 || r.Dy()%18 != 0 {
		t.Errorf("the line is %d high, want lines of 18", r.Dy())
	}
	last := button(t, ts.w, "Canvas")
	if r.Min.Y < last.Max.Y || r.Min.X < last.Min.X || r.Max.X > last.Max.X {
		t.Errorf("the line is at %v, want under the last section at %v and within its width", r, last)
	}

	ts = settingsShell(t, "")
	for _, x := range ts.w.Texts() {
		if strings.HasPrefix(x.Text, "Everything you save") {
			t.Errorf("without a folder the dialog says %q", x.Text)
		}
	}
}

// The dialog's sizes are tradingview.com's (measurements file, 23): a card of 750 dp, the sections in a
// column of 206 dp that starts 20 dp from the card's left and 76 from its top, rows of 40 dp; the settings
// from 246 dp, under 16 dp, a heading's row of 32 dp and rows of 50 dp with controls of 34 dp; checkboxes
// of 18 dp; the foot's buttons 34 dp high, 16 dp from the card's bottom and 20 from its sides.
func TestSettingsDialogSizes(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800).Mul(scale), float32(scale))
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		press(t, ts.w, settingsName)
		ts.w.Frame()
		px := func(dp int) int { return dp * scale }
		d := &ts.chartSettings
		card := d.dialog.Rect()
		if card.Dx() != px(750) || card.Min.X != px(265) {
			t.Errorf("at %d× the card is %v, want 750 dp wide in the window's middle", scale, card)
		}
		if mid := (card.Min.Y + card.Max.Y) / 2; mid < px(399) || mid > px(401) {
			t.Errorf("at %d× the card's middle is at %d, want the window's", scale, mid)
		}
		in := func(r image.Rectangle) image.Rectangle { return r.Sub(card.Min) }
		dp := func(x0, y0, x1, y1 int) image.Rectangle { return image.Rect(px(x0), px(y0), px(x1), px(y1)) }
		for i, name := range []string{"Symbol", "Status line", "Canvas"} {
			tab, ok := ts.w.FindButtonIn(name, card) // the watchlist has a title Symbol too
			if !ok {
				t.Fatalf("at %d× the dialog has no section %s", scale, name)
			}
			if got, want := in(tab), dp(20, 76+40*i, 226, 116+40*i); got != want {
				t.Errorf("at %d× the section %s is at %v in the card, want %v", scale, name, got, want)
			}
		}
		text := func(s string) image.Rectangle {
			t.Helper()
			r, ok := findIn(ts.w, card, s)
			if !ok {
				t.Fatalf("at %d× the dialog has no %q", scale, s)
			}
			return in(r)
		}
		middle := func(r image.Rectangle) int { return (r.Min.Y + r.Max.Y) / 2 }
		near := func(got, want int) bool { return got >= want-scale && got <= want+scale }
		if r := text("DATA MODIFICATION"); r.Min.X != px(246) || !near(middle(r), px(84+16)) {
			t.Errorf("at %d× the heading is at %v, want from 246 dp with its middle at 100", scale, r)
		}
		zone, bars := text("Timezone"), text("Bars to load per chart")
		if zone.Min.X != px(246) || !near(middle(zone), px(116+25)) || bars.Min.X != px(246) || !near(middle(bars), px(166+25)) {
			t.Errorf("at %d× the rows' labels are at %v and %v, want from 246 dp with their middles at 141 and 191", scale, zone, bars)
		}
		// The controls start 20 dp after the widest label.
		sel := in(button(t, ts.w, d.zone.Options[d.zone.Value]))
		if want := image.Rect(bars.Max.X+px(20), px(124), bars.Max.X+px(20+150), px(158)); sel != want {
			t.Errorf("at %d× the time zone's select is at %v, want %v", scale, sel, want)
		}
		cancel, ok := in(button(t, ts.w, "Cancel")), in(button(t, ts.w, "Ok"))
		bottom, right := card.Dy()-px(16), card.Dx()-px(20)
		if ok.Max != image.Pt(right, bottom) || ok.Dy() != px(34) || cancel.Max != image.Pt(ok.Min.X-px(12), bottom) || cancel.Dy() != px(34) {
			t.Errorf("at %d× Cancel is at %v and Ok at %v in a card of %v", scale, cancel, ok, card.Size())
		}
		// The body is as high as the settings: 16 dp, the heading, two rows, the row of Extended trading hours
		// and 16 dp; the head is 68 dp and the foot 66.
		if got, want := card.Dy(), px(68+164+50+66); got != want {
			t.Errorf("at %d× the card is %d high, want %d", scale, got, want)
		}
		symbolTop := card.Min.Y

		ts.section(t, "Canvas")
		card = d.dialog.Rect()
		box := in(button(t, ts.w, "Vertical grid lines"))
		if box.Min != image.Pt(px(246), px(116+16)) || box.Dy() != px(18) {
			t.Errorf("at %d× the first checkbox is at %v, want 18 dp high from (246, 132)", scale, box)
		}
		if second := in(button(t, ts.w, "Horizontal grid lines")); second.Min != image.Pt(px(246), px(166+16)) {
			t.Errorf("at %d× the second checkbox is at %v, want from (246, 182)", scale, second)
		}
		// A blank row of 16 dp is between the sections' parts.
		if r := text("MARGINS"); !near(middle(r), px(84+32+100+16+16)) {
			t.Errorf("at %d× the second heading's middle is at %d, want %d", scale, middle(r), px(248))
		}
		top, unit := text("Top"), text("%")
		if !near(middle(top), px(264+25)) || !near(middle(unit), px(264+25)) {
			t.Errorf("at %d× the first margin's label and unit are at %v and %v, want their middles at 289", scale, top, unit)
		}
		// The field is 100 dp wide, and the unit 9 dp after it.
		if want := text("Bottom").Max.X + px(20+100+9); unit.Min.X != want {
			t.Errorf("at %d× the unit starts at %d, want %d", scale, unit.Min.X, want)
		}
		if got, want := card.Dy(), px(68+312+66); got != want {
			t.Errorf("at %d× the card is %d high with Canvas, want %d", scale, got, want)
		}
		// A higher section grows the card downwards: its top stays where it was, as TradingView's does.
		if card.Min.Y != symbolTop {
			t.Errorf("at %d× with Canvas the card's top is at %d, was at %d with Symbol", scale, card.Min.Y, symbolTop)
		}
	}
}

// A letter typed with the dialog open opens no symbol search: the shell's shortcuts are off until it closes.
func TestSettingsTakesTheKeyboard(t *testing.T) {
	ts := settingsShell(t, "")
	before := ts.shown.Symbol
	ts.w.Press("X", 0)
	ts.w.Frame()
	if ts.search.dialog.IsOpen(&ts.host) || ts.shown.Symbol != before {
		t.Error("a letter reached the shell's shortcuts under the dialog")
	}
	var _ kit.Anchor = &ts.header.settings.Button
}

// The number fields have TradingView's step buttons, and the arrows up and down step them too: the margins
// by a percent within 0 and 50, the bars by one within what a chart loads. A step shows on the chart at
// once, as a typed number does.
func TestSettingsNumberSteps(t *testing.T) {
	ts := settingsShell(t, `{"settings":{"bars":5000,"look":{"marginTop":49,"marginBottom":1}}}`)
	d := &ts.chartSettings
	for _, f := range []*kit.TextField{&d.bars, &d.top, &d.bottom} {
		if !f.Stepper {
			t.Errorf("a number field (%q) has no step buttons", f.Text())
		}
	}
	// Bars: the field's Increase, then the arrow down twice.
	card := d.dialog.Rect()
	row, _ := findIn(ts.w, card, "Bars to load per chart")
	x, y := float32(row.Max.X+20+30), float32(row.Min.Y+row.Max.Y)/2
	ts.w.Move(x, y)
	ts.w.Frame()
	up, ok := ts.w.FindButtonIn("Increase", card)
	if !ok {
		t.Fatal("the pointer on the bars' field shows no Increase button")
	}
	ts.w.Click(float32(up.Min.X+up.Max.X)/2, float32(up.Min.Y+up.Max.Y)/2)
	ts.w.Frame()
	if d.bars.Text() != "5001" {
		t.Errorf("after Increase the bars' field has %q, want 5001", d.bars.Text())
	}
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Frame()
	if d.bars.Text() != "4999" {
		t.Errorf("after two arrows down the bars' field has %q, want 4999", d.bars.Text())
	}

	// The margins: up from 49 twice stops at 50, down from 1 twice stops at 0, and the chart follows.
	ts.section(t, "Canvas")
	card = d.dialog.Rect()
	step := func(label string, k key.Name, n int) {
		t.Helper()
		r, ok := findIn(ts.w, card, label)
		if !ok {
			t.Fatalf("no row %q", label)
		}
		col, _ := findIn(ts.w, card, "Bottom")
		ts.w.Click(float32(col.Max.X+20+30), float32(r.Min.Y+r.Max.Y)/2)
		ts.w.Frame()
		for range n {
			ts.w.Press(k, 0)
		}
		ts.w.Frame()
	}
	step("Top", key.NameUpArrow, 2)
	step("Bottom", key.NameDownArrow, 2)
	if d.top.Text() != "50" || d.bottom.Text() != "0" {
		t.Errorf("the margins' fields have %q and %q, want 50 and 0", d.top.Text(), d.bottom.Text())
	}
	if m := ts.chart.Margins; m.Top != 0.5 || m.Bottom != 0 {
		t.Errorf("the chart's margins are %+v, want 50%% and 0", m)
	}
	pressButton(t, ts, "Ok")
	got := ts.settingsJSON(t)
	var look struct{ MarginTop, MarginBottom *int }
	if err := json.Unmarshal([]byte(ts.lookJSON(t)), &look); err != nil {
		t.Fatal(err)
	}
	if string(got["bars"]) != "4999" || look.MarginTop == nil || *look.MarginTop != 50 || look.MarginBottom == nil || *look.MarginBottom != 0 {
		t.Errorf("after Ok the settings are bars %s and the chart's look %s", got["bars"], ts.lookJSON(t))
	}
}

// Status line › Volume is tradingview.com's: off at the start; ticked, the legend's line of prices ends
// with the bar's volume. It is settings.look.legendVolume. The volume's bars and its own legend row are the
// Volume indicator's, which the legend hides or removes: the dialog leaves settings.volume alone.
func TestStatusLineVolume(t *testing.T) {
	ts := settingsShell(t, `{"settings":{"look":{"up":"#00ff00"}}}`)
	d := &ts.chartSettings
	ts.section(t, "Status line")
	if _, ok := findIn(ts.w, d.dialog.Rect(), "INSTRUMENT"); !ok {
		t.Error("Status line has no heading INSTRUMENT")
	}
	if d.legendVolume.Value || ts.chart.LegendVolume {
		t.Fatal("Volume is ticked at the start")
	}
	press(t, ts.w, "Volume")
	if !ts.chart.LegendVolume || !ts.chart.ShowVolume {
		t.Errorf("after a tick the legend's volume is %v and the volume bars %v", ts.chart.LegendVolume, ts.chart.ShowVolume)
	}
	press(t, ts.w, "Cancel")
	if ts.chart.LegendVolume {
		t.Error("Cancel left the volume in the legend's line")
	}
	press(t, ts.w, settingsName)
	ts.w.Frame()
	press(t, ts.w, "Volume")
	press(t, ts.w, "Ok")
	got := ts.settingsJSON(t)
	if same, _ := state.SameJSON(got["look"], []byte(`{"up":"#00ff00"}`)); !same || got["volume"] != nil || !ts.sameLook(t, `{"legendVolume":true}`) {
		t.Errorf("after Ok the settings are %s and the chart's look %s", got, ts.lookJSON(t))
	}
	if !ts.chart.LegendVolume {
		t.Error("the chart lost the legend's volume after Ok")
	}

	// A hidden volume row stays hidden through Apply defaults and Ok, which take the tick away again.
	ts.toggleVolume()
	ts.w.Frame()
	press(t, ts.w, settingsName)
	ts.w.Frame()
	press(t, ts.w, "Template")
	ts.w.Frame()
	pressText(t, ts, "Apply defaults")
	if ts.chart.ShowVolume || !ts.chart.VolumeHidden || ts.chart.LegendVolume || d.legendVolume.Value {
		t.Errorf("after Apply defaults: volume bars %v, row kept %v, legend's volume %v", ts.chart.ShowVolume, ts.chart.VolumeHidden, ts.chart.LegendVolume)
	}
	press(t, ts.w, "Ok")
	ts.w.Frame()
	got = ts.settingsJSON(t)
	// The default is off: the chart's key goes.
	if same, _ := state.SameJSON(got["look"], []byte(`{"up":"#00ff00"}`)); !same || string(got["volume"]) != "false" || ts.lookJSON(t) != "null" {
		t.Errorf("after Ok the settings are %s and the chart's look %s", got, ts.lookJSON(t))
	}
}

// A number field changes nothing while it is typed in. Enter takes the number and leaves the dialog open,
// and so does leaving the field. A number out of range becomes the nearest that is in it, a field without
// a number goes back to the last one, and a point isn't taken.
func TestNumbersAreTakenAtEnterOrBlur(t *testing.T) {
	ts := settingsShell(t, "")
	d := &ts.chartSettings
	ts.section(t, "Canvas")
	card := d.dialog.Rect()
	field := func(label string) (float32, float32) {
		t.Helper()
		row, ok := findIn(ts.w, card, label)
		col, ok2 := findIn(ts.w, card, "Bottom")
		if !ok || !ok2 {
			t.Fatalf("no row %q", label)
		}
		return float32(col.Max.X + 20 + 30), float32(row.Min.Y+row.Max.Y) / 2
	}
	typeIn := func(label, text string) {
		t.Helper()
		ts.w.Click(field(label))
		ts.Do(CmdSelectAll)
		ts.w.Frame()
		if text == "" {
			ts.w.Press(key.NameDeleteBackward, 0)
		} else {
			ts.w.Type(text)
		}
		ts.w.Frame()
	}
	typeIn("Top", "30")
	if ts.chart.Margins.Top != 0.10 || d.draft.MarginTop != 10 {
		t.Fatalf("while 30 is typed the top margin is %v", ts.chart.Margins.Top)
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if ts.chart.Margins.Top != 0.30 || !d.dialog.IsOpen(&ts.host) {
		t.Fatalf("after Enter the top margin is %v and the dialog open %v", ts.chart.Margins.Top, d.dialog.IsOpen(&ts.host))
	}
	// Leaving the field for another takes the number too.
	typeIn("Top", "70")
	if ts.chart.Margins.Top != 0.30 {
		t.Errorf("while 70 is typed the top margin is %v", ts.chart.Margins.Top)
	}
	ts.w.Click(field("Bottom"))
	ts.w.Frame()
	ts.w.Frame()
	if ts.chart.Margins.Top != 0.5 || d.top.Text() != "50" {
		t.Errorf("after the field was left with 70 the top margin is %v and the field says %q, want 50", ts.chart.Margins.Top, d.top.Text())
	}
	typeIn("Bottom", "")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if ts.chart.Margins.Bottom != 0.08 || d.bottom.Text() != "8" {
		t.Errorf("an empty field entered: the bottom margin is %v and the field says %q, want the 8 it had", ts.chart.Margins.Bottom, d.bottom.Text())
	}
	typeIn("Bottom", "12.5")
	if d.bottom.Text() != "125" {
		t.Errorf("12.5 typed is %q in the field, want 125: no point", d.bottom.Text())
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	// Both at 50 are taken, as tradingview.com takes them.
	if ts.chart.Margins != (chart.Margins{Top: 0.5, Bottom: 0.5}) || d.bottom.Text() != "50" {
		t.Errorf("the margins are %+v, want 50%% and 50%%", ts.chart.Margins)
	}
	// A number typed and not entered is taken when the dialog is closed with Ok or the close button.
	typeIn("Bottom", "20")
	press(t, ts.w, "Ok")
	if !ts.sameLook(t, `{"marginTop":50,"marginBottom":20}`) {
		t.Errorf("after Ok the look is %s", ts.lookJSON(t))
	}
}

// Enter closes nothing: on a checkbox it does nothing, where Space flips it; on a section it selects it.
// Esc in a field drops what was typed and leaves the field, and the next Esc closes the dialog with what
// was changed before. Esc anywhere else closes and keeps.
func TestEnterAndEsc(t *testing.T) {
	ts := settingsShell(t, "")
	d := &ts.chartSettings
	if d.dialog.Default != nil {
		t.Error("the dialog has a button that Enter presses")
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if !d.dialog.IsOpen(&ts.host) {
		t.Fatal("Enter closed the dialog")
	}
	ts.section(t, "Canvas")
	press(t, ts.w, "Vertical grid lines") // off, and kept through what follows
	// Tab to the horizontal lines' checkbox.
	for range 80 {
		ts.w.Press(key.NameTab, 0)
		ts.w.Frame()
		if d.horz.Focused() {
			break
		}
	}
	if !d.horz.Focused() {
		t.Fatal("Tab didn't reach the checkbox")
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if !d.horz.Value || !d.dialog.IsOpen(&ts.host) {
		t.Errorf("Enter on a checkbox: ticked %v, the dialog open %v", d.horz.Value, d.dialog.IsOpen(&ts.host))
	}
	ts.w.Press(key.NameSpace, 0)
	ts.w.Frame()
	if d.horz.Value || !ts.chart.NoHorzGrid {
		t.Error("Space didn't clear the checkbox")
	}
	ts.w.Press(key.NameSpace, 0)
	ts.w.Frame()

	// Esc in a field.
	card := d.dialog.Rect()
	row, _ := findIn(ts.w, card, "Top")
	col, _ := findIn(ts.w, card, "Bottom")
	ts.w.Click(float32(col.Max.X+20+30), float32(row.Min.Y+row.Max.Y)/2)
	ts.Do(CmdSelectAll)
	ts.w.Frame()
	ts.w.Type("3")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.w.Frame()
	if !d.dialog.IsOpen(&ts.host) || d.top.Text() != "10" || ts.chart.Margins.Top != 0.10 {
		t.Fatalf("after Esc in the field: the dialog open %v, the field %q, the top margin %v", d.dialog.IsOpen(&ts.host), d.top.Text(), ts.chart.Margins.Top)
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if d.dialog.IsOpen(&ts.host) {
		t.Fatal("the second Esc left the dialog open")
	}
	if !ts.sameLook(t, `{"grid":"horz"}`) {
		t.Errorf("after the second Esc the look is %s, want the vertical lines off and nothing else", ts.lookJSON(t))
	}

	// Esc with a checkbox focused closes and keeps.
	press(t, ts.w, settingsName)
	ts.w.Frame()
	for range 80 {
		ts.w.Press(key.NameTab, 0)
		ts.w.Frame()
		if d.horz.Focused() {
			break
		}
	}
	ts.w.Press(key.NameSpace, 0)
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if d.dialog.IsOpen(&ts.host) {
		t.Fatal("Esc on a checkbox left the dialog open")
	}
	if !ts.sameLook(t, `{"grid":"none"}`) {
		t.Errorf("after Esc on a checkbox the look is %s", ts.lookJSON(t))
	}
}

// The dialog floats over a window in use, as tradingview.com's: nothing is dimmed, a press beside the card
// leaves it open, and the chart under it can be dragged.
func TestSettingsFloat(t *testing.T) {
	ts := settingsShell(t, "")
	d := &ts.chartSettings
	if ts.host.Modal() {
		t.Error("the window is modal under the Settings dialog")
	}
	card := d.dialog.Rect()
	c := ts.regions.chart
	x, y := float32(c.Min.X+60), float32(card.Max.Y+40)
	ts.w.Click(x, y)
	ts.w.Frame()
	if !d.dialog.IsOpen(&ts.host) {
		t.Fatal("a press beside the card closed the dialog")
	}
	before := ts.chart.RightOffset()
	ts.w.Drag(x, y, x+120, y, 6)
	ts.w.Frame()
	if ts.chart.RightOffset() == before {
		t.Error("the chart under the dialog wasn't dragged")
	}
	if !d.dialog.IsOpen(&ts.host) {
		t.Error("the drag closed the dialog")
	}
	// A zone set elsewhere is the dialog's too. setUTC is what a pick in the clock's menu calls; the menu
	// itself isn't opened here.
	ts.setUTC(true)
	ts.w.Frame()
	if d.zone.Value != zoneUTC || !ts.shown.UTC {
		t.Errorf("after UTC from the clock the dialog's zone is %d and the window's UTC %v", d.zone.Value, ts.shown.UTC)
	}
	press(t, ts.w, "Cancel")
	if ts.stateUTC() != "true" || !ts.shown.UTC {
		t.Errorf("Cancel undid the clock's pick: settings.utc %q", ts.stateUTC())
	}
	// Still no shortcut reaches the shell while it is open.
	press(t, ts.w, settingsName)
	ts.w.Frame()
	ts.w.Press("B", 0)
	ts.w.Frame()
	if ts.search.dialog.IsOpen(&ts.host) {
		t.Error("a letter opened symbol search under the dialog")
	}
}

// With the dialog open and nothing happening the window asks for the clock's frames and no others, and a
// frame with the dialog costs few allocations more than one without.
func TestSettingsAtRest(t *testing.T) {
	quiet(t)
	ts := clockShell(t, hourly, time.UTC, closedBars, image.Pt(1280, 800), 1)
	waitForStudies(t, ts)
	ts.cfg.DataDir = "/tmp/x/data"
	for range 3 {
		ts.w.Frame()
	}
	closed := testing.AllocsPerRun(20, ts.w.Frame)
	press(t, ts.w, settingsName)
	ts.w.Frame()
	for _, name := range []string{"Symbol", "Status line", "Canvas"} {
		tab, ok := ts.w.FindButtonIn(name, ts.chartSettings.dialog.Rect())
		if !ok {
			t.Fatalf("no section %s", name)
		}
		ts.w.Click(centre(tab))
		ts.w.Move(ts.underTheColumn(t)) // off the dialog
		for range 3 {
			ts.w.Frame()
		}
		if at, due := ts.w.Wakeup(); due && !isClockTick(ts.w, at) {
			t.Errorf("%s: a frame is due at %v, not at the clock's next minute", name, at)
		}
		frames, clock := ts.w.Frames(), clockFrames(ts.w, 10*time.Minute)
		ts.w.Advance(10 * time.Minute)
		if got := ts.w.Frames() - frames; got != clock {
			t.Errorf("%s: %d frames in ten idle minutes, want the clock's %d", name, got, clock)
		}
		open := testing.AllocsPerRun(20, ts.w.Frame)
		if open > closed+settingsFrameAllocs {
			t.Errorf("%s: a frame with the dialog makes %v allocations, one without %v; want at most %d more", name, open, closed, settingsFrameAllocs)
		}
	}
}

// settingsFrameAllocs is how many allocations more a frame with the Settings dialog may make than one
// without it. It makes 13 more today (36 against 23), the same on every section: the kit's popup, card
// and controls. The dialog's own rows make none: no text is built in a frame.
const settingsFrameAllocs = 16
