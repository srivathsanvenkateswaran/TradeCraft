package autostart

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeService is SMAppService.mainApp as a test has it.
type fakeService struct {
	usable      bool
	status      int
	registerErr error
	approval    bool // a register leaves the item waiting for the user's approval
	registers   int
	unregisters int
	opened      int
}

func useService(t *testing.T, f *fakeService) {
	t.Helper()
	old := mainApp
	mainApp = appService{
		usable: func() bool { return f.usable },
		status: func() int { return f.status },
		register: func() error {
			f.registers++
			if f.registerErr != nil {
				return f.registerErr
			}
			f.status = smEnabled
			if f.approval {
				f.status = smRequiresApproval
			}
			return nil
		},
		unregister:   func() error { f.unregisters++; f.status = smNotRegistered; return nil },
		openSettings: func() error { f.opened++; return nil },
	}
	t.Cleanup(func() { mainApp = old })
}

const bundledExe = "/Applications/TradeCraft.app/Contents/MacOS/tradecraft"

func TestLoginUsesSMAppServiceInABundle(t *testing.T) {
	h := newHarness(t)
	f := &fakeService{usable: true}
	useService(t, f)
	if err := Set(true, bundledExe); err != nil {
		t.Fatal(err)
	}
	if f.registers != 1 {
		t.Errorf("registered %d times", f.registers)
	}
	if _, ok := h.entry(); ok {
		t.Error("a LaunchAgent was written beside the login item")
	}
	if on, err := Enabled(bundledExe); err != nil || !on {
		t.Errorf("Enabled = %v, %v", on, err)
	}
	if err := Set(false, bundledExe); err != nil || f.unregisters != 1 {
		t.Errorf("off: %v, unregistered %d times", err, f.unregisters)
	}
	if on, _ := Enabled(bundledExe); on {
		t.Error("still on after it was turned off")
	}
}

func TestLoginKeepsTheLaunchAgentOutsideABundle(t *testing.T) {
	h := newHarness(t)
	f := &fakeService{usable: false}
	useService(t, f)
	if err := Set(true, h.exe); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.entry(); !ok || f.registers != 0 {
		t.Errorf("outside a bundle: agent written %v, registered %d times", ok, f.registers)
	}
}

func TestSMAppServiceRemovesTheLaunchAgent(t *testing.T) {
	// A Mac that has stage 3's LaunchAgent: the login item replaces it, never both.
	h := newHarness(t)
	useService(t, &fakeService{usable: false})
	if err := Set(true, bundledExe); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.entry(); !ok {
		t.Fatal("no LaunchAgent to start with")
	}
	f := &fakeService{usable: true}
	useService(t, f)
	if err := Set(true, bundledExe); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.entry(); ok || f.registers != 1 {
		t.Errorf("the LaunchAgent is there %v after registering %d times", ok, f.registers)
	}
}

func TestRegisterFailureFallsBackToTheLaunchAgent(t *testing.T) {
	// An ad-hoc signed build may be refused: the LaunchAgent does the work then.
	h := newHarness(t)
	f := &fakeService{usable: true, registerErr: errors.New("Operation not permitted")}
	useService(t, f)
	if err := Set(true, bundledExe); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.entry(); !ok {
		t.Error("no LaunchAgent after the login item was refused")
	}
	if on, _ := Enabled(bundledExe); !on {
		t.Error("the switch reads off")
	}
}

// A login item that waits for the user's approval launches nothing: it reads as off and says why, and the pane
// where it is allowed opens.
func TestApprovalNeededIsNotOn(t *testing.T) {
	h := newHarness(t)
	f := &fakeService{usable: true, approval: true}
	useService(t, f)
	if err := Set(true, bundledExe); !errors.Is(err, ErrNeedsApproval) {
		t.Errorf("Set when approval is needed: %v", err)
	}
	if _, ok := h.entry(); ok {
		t.Error("a LaunchAgent was written beside the login item")
	}
	if on, err := Enabled(bundledExe); on || !errors.Is(err, ErrNeedsApproval) {
		t.Errorf("Enabled = %v, %v; want off, with ErrNeedsApproval", on, err)
	}
	if err := OpenLoginItems(); err != nil || f.opened != 1 {
		t.Errorf("OpenLoginItems: %v, opened %d times", err, f.opened)
	}
	// Turning it off takes the waiting item away.
	if err := Set(false, bundledExe); err != nil || f.unregisters != 1 {
		t.Errorf("off: %v, unregistered %d times", err, f.unregisters)
	}
	// Outside a bundle there is no pane to open.
	useService(t, &fakeService{usable: false})
	if err := OpenLoginItems(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("OpenLoginItems outside a bundle: %v", err)
	}
}

func TestTranslocatedAppRefuses(t *testing.T) {
	h := newHarness(t)
	useService(t, &fakeService{usable: true})
	exe := "/private/var/folders/xy/T/AppTranslocation/1A2B3C/d/TradeCraft.app/Contents/MacOS/tradecraft"
	err := Set(true, exe)
	if err == nil || !strings.Contains(err.Error(), "Move TradeCraft to Applications first") {
		t.Errorf("Set from a translocated path: %v", err)
	}
	if _, ok := h.entry(); ok {
		t.Error("an entry was written for a translocated path")
	}
	dir, _ := launchAgentsDir()
	if _, err := os.Stat(filepath.Join(dir, ID+".plist")); err == nil {
		t.Error("a LaunchAgent was written")
	}
}
