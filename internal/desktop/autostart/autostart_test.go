package autostart

import (
	"strings"
	"testing"
)

// harness is one system's entry as a test sees it. Each system's file (harness_*_test.go) points that system's
// hook at a temp folder or a fake registry, so that no test reads or writes the real user's login items.
type harness struct {
	// exe is a path with a space in it, the one the fixture is made for.
	exe string
	// fixture is the stored entry for exe, byte for byte.
	fixture []byte
	// entry is what is stored for the app now, and whether anything is.
	entry func() ([]byte, bool)
	// plantOther stores an entry of another program beside the app's, which Set must never remove, and
	// otherStays says whether it is still there.
	plantOther func()
	otherStays func() bool
	// otherExe is the path of another copy of the app.
	otherExe string
}

func TestSetWritesTheEntry(t *testing.T) {
	h := newHarness(t)
	if on, err := Enabled(h.exe); err != nil || on {
		t.Fatalf("before Set: Enabled is %v, %v", on, err)
	}
	if err := Set(true, h.exe); err != nil {
		t.Fatal(err)
	}
	got, ok := h.entry()
	if !ok || string(got) != string(h.fixture) {
		t.Errorf("the entry is\n%s\nwanted\n%s", got, h.fixture)
	}
	// Setting it again rewrites the same entry.
	if err := Set(true, h.exe); err != nil {
		t.Fatal(err)
	}
	if again, _ := h.entry(); string(again) != string(h.fixture) {
		t.Errorf("after a second Set the entry is\n%s", again)
	}
}

func TestSetOffRemovesOnlyOurs(t *testing.T) {
	h := newHarness(t)
	h.plantOther()
	if err := Set(true, h.exe); err != nil {
		t.Fatal(err)
	}
	if err := Set(false, h.exe); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.entry(); ok {
		t.Error("the entry is still there")
	}
	if !h.otherStays() {
		t.Error("another program's entry was removed")
	}
	if on, err := Enabled(h.exe); err != nil || on {
		t.Errorf("after Set(false): Enabled is %v, %v", on, err)
	}
	// Off when it was never on is no error.
	if err := Set(false, h.exe); err != nil {
		t.Errorf("Set(false) with nothing there: %v", err)
	}
	if !h.otherStays() {
		t.Error("another program's entry was removed by a Set(false) that had nothing to remove")
	}
}

func TestEnabledReadsIt(t *testing.T) {
	h := newHarness(t)
	if err := Set(true, h.exe); err != nil {
		t.Fatal(err)
	}
	if on, err := Enabled(h.exe); err != nil || !on {
		t.Errorf("Enabled is %v, %v after Set(true)", on, err)
	}
	// An unclean spelling of the same path is the same executable.
	if on, err := Enabled(h.exe + "/../" + lastElement(h.exe)); err != nil || !on {
		t.Errorf("Enabled with a path that has a .. is %v, %v", on, err)
	}
}

func TestAnEntryForAnotherCopyIsOff(t *testing.T) {
	h := newHarness(t)
	if err := Set(true, h.otherExe); err != nil {
		t.Fatal(err)
	}
	if on, err := Enabled(h.exe); err != nil || on {
		t.Errorf("an entry for %s reads as on for %s: %v, %v", h.otherExe, h.exe, on, err)
	}
	if on, err := Enabled(h.otherExe); err != nil || !on {
		t.Errorf("the other copy's own entry reads as %v, %v", on, err)
	}
	// Switching on again rewrites it.
	if err := Set(true, h.exe); err != nil {
		t.Fatal(err)
	}
	if on, err := Enabled(h.exe); err != nil || !on {
		t.Errorf("after Set(true) from this copy: %v, %v", on, err)
	}
	if on, _ := Enabled(h.otherExe); on {
		t.Error("the other copy's entry is still on after this copy's Set")
	}
}

func TestAPathWithSpacesIsQuoted(t *testing.T) {
	h := newHarness(t)
	if !strings.Contains(h.exe, " ") {
		t.Fatalf("the harness's path has no space: %q", h.exe)
	}
	if err := Set(true, h.exe); err != nil {
		t.Fatal(err)
	}
	got, _ := h.entry()
	if !strings.Contains(string(got), `"`+h.exe+`"`) && !strings.Contains(string(got), "<string>"+h.exe+"</string>") {
		t.Errorf("the path with a space isn't quoted or an argument of its own in\n%s", got)
	}
	if on, err := Enabled(h.exe); err != nil || !on {
		t.Errorf("the path with a space doesn't read back: %v, %v", on, err)
	}
}

func TestARelativePathIsRefused(t *testing.T) {
	newHarness(t)
	if err := Set(true, "tradecraft-desktop"); err == nil {
		t.Error("Set accepted a relative path")
	}
	if _, err := Enabled(""); err == nil {
		t.Error("Enabled accepted an empty path")
	}
}

func lastElement(p string) string {
	i := strings.LastIndexAny(p, `/\`)
	return p[i+1:]
}
