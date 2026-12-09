package shell

import (
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
)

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
