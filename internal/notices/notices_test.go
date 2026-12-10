package notices

import (
	"strings"
	"testing"
)

// The index at the top of the file parses into modules, each with a version and an SPDX expression, and
// lists the modules and extras every release carries.
func TestNoticesIndexParses(t *testing.T) {
	mods := Modules()
	byPath := map[string]Module{}
	for _, m := range mods {
		if m.Path == "" || m.Version == "" || m.License == "" || strings.ContainsAny(m.Path+m.Version, " \t") {
			t.Errorf("a bad index line: %+v", m)
		}
		if _, dup := byPath[m.Path]; dup {
			t.Errorf("%s is in the index twice", m.Path)
		}
		byPath[m.Path] = m
	}
	for path, license := range map[string]string{
		"gioui.org":                              "(Unlicense OR MIT) AND HPND-sell-variant AND MIT",
		"github.com/modelcontextprotocol/go-sdk": "MIT AND Apache-2.0",
		"github.com/dop251/goja":                 "MIT AND SMLNJ AND BSD-3-Clause",
		"github.com/dlclark/regexp2/v2":          "MIT AND BSD-3-Clause AND Unicode-3.0",
		"go":                                     "BSD-3-Clause",
		"inter":                                  "OFL-1.1",
		"lightweight-charts":                     "Apache-2.0",
		"quant-terminal":                         "MIT",
	} {
		if got := byPath[path].License; got != license {
			t.Errorf("%s is %q, want %q", path, got, license)
		}
	}
	if !strings.HasPrefix(Text(), "Third-party licences in TradeCraft") {
		t.Errorf("the file starts %.60q", Text())
	}
	// Modules returns a copy: a caller can't change what the next one reads.
	mods[0].License = "changed"
	if Modules()[0].License == "changed" {
		t.Error("Modules shares its slice")
	}
}
