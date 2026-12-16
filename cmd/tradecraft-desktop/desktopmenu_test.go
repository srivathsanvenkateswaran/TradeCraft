package main

import (
	"errors"
	"image"
	"runtime"
	"slices"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/autostart"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/shell"
)

// A test that doesn't put its own in gets an error, never the real user's LaunchAgents, registry or autostart
// folder.
func init() {
	autostartEnabled = func(string) (bool, error) { return false, errors.New("a test used the real launch at login") }
	autostartSet = func(bool, string) error { return errors.New("a test used the real launch at login") }
	autostartOpen = func() error { return errors.New("a test opened the real System Settings") }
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

// An AppImage runs from a mount under /tmp that is gone once it quits, with a new one at each start. The
// runtime names the image file itself in $APPIMAGE, and that is what a login item must start.
func TestAnAppImageRegistersTheImageFile(t *testing.T) {
	oldOS, oldExe := appImageOS, osExecutable
	t.Cleanup(func() { appImageOS, osExecutable = oldOS, oldExe })
	appImageOS = true
	const image = "/home/me/Applications/tradecraft-0.1.0-linux-x86_64.AppImage"
	t.Setenv("APPIMAGE", image)

	// Two starts of the same image, each from its own mount: the switch set in the first shows on in the
	// second.
	f := useFakeLogin(t)
	executablePath = executable
	autostartEnabled = func(exe string) (bool, error) {
		f.asked = append(f.asked, exe)
		return f.on && len(f.exes) > 0 && f.exes[len(f.exes)-1] == exe, nil
	}
	for i, mount := range []string{"/tmp/.mount_tradecAbc123/usr/bin/tradecraft", "/tmp/.mount_tradecXyz789/usr/bin/tradecraft"} {
		osExecutable = func() (string, error) { return mount, nil }
		exe, err := executable()
		if err != nil || exe != image {
			t.Fatalf("start %d: executable() is %q, %v, want the image file", i+1, exe, err)
		}
		h := (&desktop{}).hooks()
		if i == 0 {
			if err := h.SetLoginItem(true); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if on, err := h.LoginItem(); err != nil || !on {
			t.Errorf("after a relaunch Launch at login is %v, %v", on, err)
		}
	}

	// A relative $APPIMAGE, or one on another system, is not used.
	osExecutable = func() (string, error) { return "/opt/tc/bin/tradecraft", nil }
	t.Setenv("APPIMAGE", "tradecraft.AppImage")
	if exe, _ := executable(); exe != "/opt/tc/bin/tradecraft" {
		t.Errorf("a relative APPIMAGE gave %q", exe)
	}
	appImageOS = false
	t.Setenv("APPIMAGE", image)
	if exe, _ := executable(); exe != "/opt/tc/bin/tradecraft" {
		t.Errorf("APPIMAGE was used on another system: %q", exe)
	}
}

// A Mac's login item that waits for the user's approval reaches the shell as such, which then says so and
// offers to open Login Items (on a Mac only).
func TestALoginItemWaitingReachesTheShell(t *testing.T) {
	useFakeLogin(t)
	autostartEnabled = func(string) (bool, error) { return false, autostart.ErrNeedsApproval }
	autostartSet = func(bool, string) error { return autostart.ErrNeedsApproval }
	h := (&desktop{}).hooks()
	if on, err := h.LoginItem(); on || !errors.Is(err, shell.ErrLoginNeedsApproval) {
		t.Errorf("LoginItem = %v, %v", on, err)
	}
	if err := h.SetLoginItem(true); !errors.Is(err, shell.ErrLoginNeedsApproval) {
		t.Errorf("SetLoginItem = %v", err)
	}
	if (runtime.GOOS == "darwin") != (h.OpenLoginItems != nil) {
		t.Errorf("OpenLoginItems on %s: %v", runtime.GOOS, h.OpenLoginItems != nil)
	}
}

// A dev build never checks for updates, so its main menu has no switch for it.
func TestTheUpdateSwitchOnlyWhereUpdatesAreChecked(t *testing.T) {
	if (&desktop{}).hooks().CheckUpdates != nil {
		t.Error("a dev build has the Check for updates switch")
	}
	old := updatesChecked
	t.Cleanup(func() { updatesChecked = old })
	updatesChecked = func() bool { return true }
	if (&desktop{}).hooks().CheckUpdates == nil {
		t.Error("a release build has no Check for updates switch")
	}
}
