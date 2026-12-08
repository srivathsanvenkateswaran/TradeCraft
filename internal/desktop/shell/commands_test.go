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
	waitForLoad(t, ts.Shell, ts.w, ts.data)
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
	go ts.Do(CmdThemeLight)
	<-ts.data.woke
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
	for _, c := range []Command{CmdUndo, CmdRedo, CmdCut, CmdCopy, CmdPaste, CmdSelectAll, CmdHelp, CmdThemeDark, CmdThemeLight} {
		if !ks.Enabled(c) {
			t.Errorf("command %d is disabled", c)
		}
	}
	// Settings waits for Task 49's dialog.
	if ks.Enabled(CmdSettings) {
		t.Error("Settings is enabled before there is a Settings dialog")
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
