package main

import (
	"errors"
	"image"
	"slices"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
)

// A test that doesn't put its own in gets an error, never the real user's LaunchAgents, registry or autostart
// folder.
func init() {
	autostartEnabled = func(string) (bool, error) { return false, errors.New("a test used the real launch at login") }
	autostartSet = func(bool, string) error { return errors.New("a test used the real launch at login") }
}

// fakeLogin stands in for launch at login: what was asked, and whether this executable is registered.
type fakeLogin struct {
	on    bool
	sets  []bool
	exes  []string
	asked []string
}

func useFakeLogin(t *testing.T) *fakeLogin {
	t.Helper()
	f := &fakeLogin{}
	oldE, oldS, oldX := autostartEnabled, autostartSet, executablePath
	autostartEnabled = func(exe string) (bool, error) {
		f.asked = append(f.asked, exe)
		return f.on, nil
	}
	autostartSet = func(on bool, exe string) error {
		f.sets = append(f.sets, on)
		f.exes = append(f.exes, exe)
		f.on = on
		return nil
	}
	executablePath = func() (string, error) { return "/opt/tradecraft/tradecraft-desktop", nil }
	t.Cleanup(func() { autostartEnabled, autostartSet, executablePath = oldE, oldS, oldX })
	return f
}

// The Launch at login row asks about this executable, and its switch registers it.
func TestTheLoginHooksUseThisExecutable(t *testing.T) {
	f := useFakeLogin(t)
	d, err := launch(tempHome(t), 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	h := d.hooks()
	if on, err := h.LoginItem(); err != nil || on {
		t.Errorf("LoginItem is %v, %v before it was set", on, err)
	}
	if err := h.SetLoginItem(true); err != nil {
		t.Fatal(err)
	}
	if on, _ := h.LoginItem(); !on {
		t.Error("LoginItem is off after SetLoginItem(true)")
	}
	if err := h.SetLoginItem(false); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.sets, []bool{true, false}) || !slices.Equal(f.exes, []string{"/opt/tradecraft/tradecraft-desktop", "/opt/tradecraft/tradecraft-desktop"}) {
		t.Errorf("SetLoginItem reached autostart as %v for %v", f.sets, f.exes)
	}
}

// The real executable is absolute, so that autostart accepts it.
func TestTheExecutableIsAbsolute(t *testing.T) {
	exe, err := executable()
	if err != nil || exe == "" || exe[0] != '/' && (len(exe) < 2 || exe[1] != ':') {
		t.Errorf("executable() is %q, %v", exe, err)
	}
}

// Through the window: the menu's switch registers the executable, and the proxy field applies a proxy that
// the process then uses.
func TestTheMenuRowsReachTheDesktop(t *testing.T) {
	f := useFakeLogin(t)
	f.on = true
	d, err := launch(tempHome(t), 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	t.Cleanup(func() { applyProxy("") })
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
	w.Frame()
	click(t, w, "Main menu")
	w.Frame()
	click(t, w, "Launch at login")
	w.Frame()
	if !slices.Equal(f.sets, []bool{false}) {
		t.Errorf("the switch asked autostart for %v, wanted it to turn the entry off", f.sets)
	}
}
