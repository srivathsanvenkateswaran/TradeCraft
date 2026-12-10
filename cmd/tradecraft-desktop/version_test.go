package main

import (
	"bytes"
	"testing"

	"tradecraft/internal/version"
)

// -version prints the app's release name and version, and the app exits before any window, lock or server:
// the install checks run it on machines with no display.
func TestVersionFlagOpensNoWindow(t *testing.T) {
	for _, args := range [][]string{{"-version"}, {"--version"}, {"-version", "-gallery"}, {"-home", "/tmp/x", "-version"}, {"-tf", "1h", "-version"}} {
		o := mustParse(t, args...)
		if !o.version || o.bare || o.shell || o.gallery {
			t.Errorf("%q: version %v, bare %v, shell %v, gallery %v; want only version", args, o.version, o.bare, o.shell, o.gallery)
		}
		var out bytes.Buffer
		if !printVersion(o, &out) {
			t.Errorf("%q: main would go on to open a window", args)
		}
		if got, want := out.String(), "tradecraft "+version.Short()+"\n"; got != want {
			t.Errorf("%q printed %q, want %q", args, got, want)
		}
	}
	var out bytes.Buffer
	if o := mustParse(t); o.version || printVersion(o, &out) || out.Len() > 0 {
		t.Errorf("without -version the app printed %q and would stop", out.String())
	}
}
