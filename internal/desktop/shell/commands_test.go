package shell

import (
	"image"
	"slices"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// focusField gives the field of keyShell.withField the keyboard, in the next frame, and lays out the frame
// in which it has it.
func focusField(ks *keyShell, f *kit.TextField) {
	inner := ks.below
	ks.below = func(gtx layout.Context) {
		ks.below = inner
		f.Focus(gtx)
		inner(gtx)
	}
	ks.w.Frame()
	ks.w.Frame()
}

// A command from the menu bar, sent on another goroutine (AppKit's main thread), runs in the next frame,
// which it asks for once.
func TestCommandsRunInAFrame(t *testing.T) {
	var opened []string
	ts := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
		cfg.OpenURL = func(url string) { opened = append(opened, url) }
	})
	// The load is followed by the default chart's indicators and by the data sources' answer, each of
	// which wakes the window on a goroutine of its own: none of those wakes may be counted as Do's.
	waitForStudies(t, ts)
	waitForSources(t, ts)
	drainWakes(ts)

	done := make(chan struct{})
	go func() {
		ts.Do(CmdHelp)
		close(done)
	}()
	<-done
	if n := len(ts.data.woke); n != 1 {
		t.Errorf("Do woke the window %d times, want once", n)
	}
	drainWakes(ts)
	if len(opened) != 0 {
		t.Fatal("Help ran before a frame")
	}
	ts.w.Frame()
	if !slices.Equal(opened, []string{helpURL}) {
		t.Errorf("after the frame Help opened %q", opened)
	}
	ts.w.Frame()
	if len(opened) != 1 {
		t.Errorf("Help ran again in the next frame: %q", opened)
	}

	// The theme's items switch the theme, and the one on screen is checked.
	if !ts.Checked(CmdThemeDark) || ts.Checked(CmdThemeLight) {
		t.Error("the dark theme isn't the checked one at the start")
	}
	// Wait for Do itself, not for a wake: the indicators' runs wake the window too.
	done = make(chan struct{})
	go func() {
		ts.Do(CmdThemeLight)
		close(done)
	}()
	<-done
	ts.w.Frame()
	if ts.shown.Theme != theme.Light.Name || !ts.Checked(CmdThemeLight) || ts.Checked(CmdThemeDark) {
		t.Errorf("after Light the theme is %q, light checked %v, dark checked %v",
			ts.shown.Theme, ts.Checked(CmdThemeLight), ts.Checked(CmdThemeDark))
	}
	// A theme switched another way (the main menu, a browser tab) is checked once the window shows it.
	ts.setTheme(theme.Dark.Name)
	if !ts.Checked(CmdThemeDark) || ts.Checked(CmdThemeLight) {
		t.Error("the dark theme isn't checked after a switch elsewhere")
	}
	for _, c := range []Command{CmdSettings, CmdHelp, CmdUndo, CmdRedo, CmdCut, CmdCopy, CmdPaste, CmdSelectAll} {
		if ts.Checked(c) {
			t.Errorf("command %d is checked", c)
		}
	}
}

// The Edit menu's items work on the text field with the keyboard. They are always enabled, as AppKit would
// take the key of a disabled one, and do nothing without a field.
func TestEditCommandsReachTheFocusedField(t *testing.T) {
	ks := newKeyShell(t)
	for _, c := range []Command{CmdSettings, CmdUndo, CmdRedo, CmdCut, CmdCopy, CmdPaste, CmdSelectAll, CmdHelp, CmdThemeDark, CmdThemeLight} {
		if !ks.Enabled(c) {
			t.Errorf("command %d is disabled", c)
		}
	}

	// Without a field nothing happens.
	frames := ks.w.Frames()
	for _, c := range []Command{CmdUndo, CmdRedo, CmdCut, CmdCopy, CmdPaste, CmdSelectAll} {
		ks.Do(c)
	}
	ks.w.Frame()
	if ks.w.Frames() != frames+1 {
		t.Errorf("the edit commands without a field asked for %d frames", ks.w.Frames()-frames-1)
	}

	f, typing := ks.withField()
	focusField(ks, f)
	if !typing() {
		t.Fatal("the field didn't get the keyboard")
	}
	// Select All: what is typed next replaces the text.
	f.SetText("abc")
	ks.Do(CmdSelectAll)
	ks.w.Frame()
	ks.w.Type("x")
	if f.Text() != "x" {
		t.Errorf("Select All and x left %q", f.Text())
	}
	// Undo and Redo are the field's own until stage 2's undo stack.
	ks.Do(CmdUndo)
	ks.w.Frame()
	if f.Text() != "abc" {
		t.Errorf("Undo left %q", f.Text())
	}
	ks.Do(CmdRedo)
	ks.w.Frame()
	if f.Text() != "x" {
		t.Errorf("Redo left %q", f.Text())
	}
}

// The menu bar's edit commands reach the indicator settings' fields too, and Settings… waits while that
// dialog is open: it opens nothing over it and leaves it as it is.
func TestMenuCommandsInTheIndicatorSettings(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	var f *kit.TextField
	for _, in := range ts.settings.inputs {
		if in.in.Label == "Length" {
			f = &in.text
		}
	}
	if f == nil {
		t.Fatal("the EMA's settings have no Length field")
	}
	ts.w.Click(fieldOf(t, ts, "Length"))
	ts.w.Frame()
	ts.Do(CmdSelectAll)
	ts.w.Frame()
	ts.w.Type("34")
	ts.w.Frame()
	if f.Text() != "34" {
		t.Errorf("Select All and 34 left %q", f.Text())
	}
	ts.Do(CmdUndo)
	ts.w.Frame()
	if f.Text() != "21" {
		t.Errorf("Undo left %q", f.Text())
	}

	ts.Do(CmdSettings)
	ts.w.Frame()
	ts.w.Frame()
	if ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Error("Settings… opened the chart's settings over the indicator's")
	}
	if !ts.settings.dialog.IsOpen(&ts.host) || ts.settings.uid != "e1" {
		t.Error("Settings… closed the indicator's settings")
	}
	// Once that dialog is closed, Settings… opens the chart's.
	pressButton(t, ts, "Cancel")
	ts.Do(CmdSettings)
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Error("Settings… didn't open the chart's settings after the indicator's closed")
	}
}
