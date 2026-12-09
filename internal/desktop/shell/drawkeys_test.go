package shell

import (
	"image"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
)

// ⌘⌥H toggles Hide all drawings, and again shows them (spec 3, measurements 12 and 24.3).
func TestHideAllKey(t *testing.T) {
	ts := barShell(t, nil)
	ts.w.Press("H", key.ModCommand|key.ModAlt)
	ts.w.Frame()
	if !ts.barItem(t, "hide").b.On || !ts.chart.Toggles().HideAll {
		t.Fatal("⌘⌥H didn't hide the drawings")
	}
	// AppKit sends no release of H while ⌘ is down; letting ⌥ go ends the press.
	ts.w.Send(key.Event{Name: key.NameAlt, Modifiers: key.ModCommand, State: key.Release})
	ts.w.Press("H", key.ModCommand|key.ModAlt)
	ts.w.Frame()
	if ts.barItem(t, "hide").b.On || ts.chart.Toggles().HideAll {
		t.Error("a second ⌘⌥H didn't show them again")
	}
	// Off the Mac it is Ctrl+Alt+H, and the tooltip says so.
	ts = openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.GOOS = "windows" })
	ts.w.Frame()
	ts.w.Press("H", key.ModCtrl|key.ModAlt)
	ts.w.Frame()
	if !ts.barItem(t, "hide").b.On {
		t.Error("Ctrl+Alt+H didn't hide the drawings on Windows")
	}
	if got := ts.barItem(t, "hide").b.Tip.Keys.Label("windows"); got != "Ctrl + Alt + H" {
		t.Errorf("the Hide tooltip's keys read %q", got)
	}
}

// ⌥T, ⌥F and ⌥⇧R arm Trendline, Fib retracement and Rectangle once they are built; ⌥R without ⇧ still
// resets the view and arms nothing.
func TestArmKeys(t *testing.T) {
	for _, id := range []string{"fib", "rect"} {
		if !drawings.Built(id) {
			t.Cleanup(drawings.Override(id, drawings.Behaviour{}))
		}
	}
	ts := barShell(t, nil)
	for _, c := range []struct {
		k    key.Name
		mods key.Modifiers
		want string
	}{{"T", key.ModAlt, "trend"}, {"F", key.ModAlt, "fib"}, {"R", key.ModAlt | key.ModShift, "rect"}} {
		ts.chart.ArmTool("")
		ts.w.Press(c.k, c.mods)
		ts.w.Frame()
		if ts.chart.Tool() != c.want {
			t.Errorf("%v %s armed %q, want %q", c.mods, c.k, ts.chart.Tool(), c.want)
		}
	}
	ts.chart.ArmTool("")
	ts.chart.Pan(300)
	off := ts.chart.RightOffset()
	ts.w.Press("R", key.ModAlt)
	ts.w.Frame()
	if ts.chart.Tool() != "" || ts.chart.RightOffset() == off {
		t.Errorf("⌥R armed %q and left the offset at %v", ts.chart.Tool(), ts.chart.RightOffset())
	}
	if !PageHasAltShift("R") || PageHasAltShift("T") || !PageHasAlt("F") {
		t.Error("the page doesn't take ⌥⇧R and ⌥F, or takes ⌥⇧T")
	}
}

// A tool's keys are printed per system: glyphs on a Mac, words joined by "+" elsewhere; a flyout row on a
// Mac has a space between the keys.
func TestToolKeysArePrintedPerSystem(t *testing.T) {
	ts := openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.GOOS = "windows" })
	ts.w.Frame()
	ts.openStrip(t, "group:trend")
	if got := ts.bar.menu.menu.Items[1].Keys.Label("windows"); got != "Alt + T" {
		t.Errorf("Trendline's keys read %q on Windows", got)
	}
	if got := ts.barItem(t, "group:trend").b.Tip.Keys.Label("windows"); got != "Shift" {
		t.Errorf("Trendline's button's key reads %q on Windows", got)
	}
	mac := barShell(t, nil)
	mac.openStrip(t, "group:trend")
	if got := mac.bar.menu.menu.Items[1].Keys.Label("darwin"); got != "⌥T" {
		t.Errorf("Trendline's keys read %q on a Mac", got)
	}
	if _, ok := mac.w.Find(rowKeys()); !ok {
		t.Errorf("the flyout's row doesn't read %q", rowKeys())
	}
}

// While a text field has the keyboard, the column's keys are the field's.
func TestNoToolKeyWhileTyping(t *testing.T) {
	ts := barShell(t, nil)
	ts.w.Press("A", 0) // opens symbol search, whose field has the keyboard
	ts.w.Frame()
	ts.w.Press("T", key.ModAlt)
	ts.w.Press("H", key.ModCommand|key.ModAlt)
	ts.w.Frame()
	if ts.chart.Tool() != "" || ts.chart.Toggles().HideAll {
		t.Errorf("while typing ⌥T armed %q and ⌘⌥H hid %v", ts.chart.Tool(), ts.chart.Toggles().HideAll)
	}
}

// A held key's repeated presses arm once: a tool disarmed while ⌥T is still down isn't armed again.
func TestHeldArmKeyArmsOnce(t *testing.T) {
	ts := barShell(t, nil)
	ts.w.Send(key.Event{Name: "T", Modifiers: key.ModAlt, State: key.Press})
	ts.w.Frame()
	if ts.chart.Tool() != "trend" {
		t.Fatalf("⌥T armed %q", ts.chart.Tool())
	}
	ts.clickBar(t, "cursor")
	ts.w.Send(key.Event{Name: "T", Modifiers: key.ModAlt, State: key.Press})
	ts.w.Frame()
	if ts.chart.Tool() != "" {
		t.Errorf("the repeated press armed %q again", ts.chart.Tool())
	}
	ts.w.Send(key.Event{Name: "T", Modifiers: key.ModAlt, State: key.Release})
	ts.w.Press("T", key.ModAlt)
	ts.w.Frame()
	if ts.chart.Tool() != "trend" {
		t.Error("a new press after the release didn't arm")
	}
}

// The arm keys are the catalogue's: each built tool's that has one and isn't placed at once.
func TestAnArmKeyComesFromTheCatalogue(t *testing.T) {
	ks := armKeys()
	if len(ks) != 1 || ks[0].Tool != "trend" || ks[0].Keys.Mods != key.ModAlt || ks[0].Keys.Key != "T" {
		t.Errorf("the arm keys are %+v", ks)
	}
	t.Cleanup(drawings.Override("fib", drawings.Behaviour{}))
	t.Cleanup(drawings.Override("hline", drawings.Behaviour{}))
	got := map[string]string{}
	for _, k := range armKeys() {
		got[k.Tool] = k.Keys.Key
	}
	if got["fib"] != "F" || got["hline"] != "" {
		t.Errorf("with Fib retracement and Horizontal line built: %v", got)
	}
	if !PageHasAlt("T") {
		t.Error("a page doesn't take ⌥T")
	}
}
