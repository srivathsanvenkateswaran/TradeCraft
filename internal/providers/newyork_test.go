package providers

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestNewYorkIsUTCMinus4InJuly: Nasdaq stamps its bars with New York wall-clock time. Where the machine has no
// zone database (Windows, a browser) the zone falls back to fixed EST, and a 09:30 bar in July is an hour late.
// The fallback is the name "EST", so this fails there unless the binary carries its own database (time/tzdata).
func TestNewYorkIsUTCMinus4InJuly(t *testing.T) {
	if got := newYork.String(); got != "America/New_York" {
		t.Fatalf("newYork is %q: no zone database in the binary", got)
	}
	_, off := time.Date(2026, 7, 15, 12, 0, 0, 0, newYork).Zone()
	if off != -4*3600 {
		t.Errorf("July offset %d, want -14400", off)
	}
	_, off = time.Date(2026, 1, 15, 12, 0, 0, 0, newYork).Zone()
	if off != -5*3600 {
		t.Errorf("January offset %d, want -18000", off)
	}
	wall := time.Date(2026, 7, 15, 9, 30, 0, 0, time.UTC).UnixMilli() // 09:30 written as if it were UTC
	if got, want := nyWallToUtc(wall), time.Date(2026, 7, 15, 13, 30, 0, 0, time.UTC).UnixMilli(); got != want {
		t.Errorf("a 09:30 July bar is %v, want %v", time.UnixMilli(got).UTC(), time.UnixMilli(want).UTC())
	}
}

// TestTheBinaryCarriesItsOwnZoneDatabase is the check that does not depend on the machine it runs on: a Mac
// finds New York in /usr/share/zoneinfo whether or not the program carries its own copy.
func TestTheBinaryCarriesItsOwnZoneDatabase(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go tool to list the dependencies with")
	}
	out, err := exec.Command(goTool, "list", "-deps", "-f", "{{.ImportPath}}", ".").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	if !strings.Contains("\n"+string(out), "\ntime/tzdata\n") {
		t.Error("internal/providers loads America/New_York and must link time/tzdata: Windows has no zone database")
	}
}
