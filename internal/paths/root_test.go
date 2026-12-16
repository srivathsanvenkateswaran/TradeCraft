package paths

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --root and TRADECRAFT_ROOT adopt only a folder that is TradeCraft's or can become it: an empty one (an empty
// custom/ allowed), a checkout, a portable copy, or one whose data/ TradeCraft wrote. Any other folder (a
// project, the home folder) would get a data/ and have its custom/*.js loaded.
func TestRootIsOnlyATradeCraftFolder(t *testing.T) {
	empty := t.TempDir()
	finderOnly := t.TempDir()
	write(t, "", finderOnly, ".DS_Store")
	image := t.TempDir() // the Docker image's /tradecraft, on a volume with lost+found
	write(t, "", image, ".keep")
	if err := os.Mkdir(filepath.Join(image, "lost+found"), 0o700); err != nil {
		t.Fatal(err)
	}
	layout := t.TempDir() // an installed home as the app leaves it before a state: custom/ only
	if err := os.Mkdir(filepath.Join(layout, "custom"), 0o755); err != nil {
		t.Fatal(err)
	}
	portable := t.TempDir()
	write(t, "", portable, "portable.txt")
	write(t, "", portable, "tradecraft-desktop")
	withState := t.TempDir()
	write(t, "{}", withState, "data", "state.json")
	write(t, "", withState, "notes.txt")
	cliMade := t.TempDir() // the CLI wrote an alert, and the user keeps other things beside it
	write(t, "[]", cliMade, "data", "alerts.json")
	write(t, "", cliMade, "README.txt")
	project := t.TempDir()
	write(t, "module example.com/other\n", project, "go.mod")
	write(t, "export default {}", project, "custom", "x.js")
	indicators := t.TempDir() // custom/ with somebody's scripts, and no data of TradeCraft's
	write(t, "export default {}", indicators, "custom", "mine.js")
	write(t, "module.exports = {}", indicators, "custom", "other.js")
	customFinder := t.TempDir()
	write(t, "", customFinder, "custom", ".DS_Store")
	foreignData := t.TempDir()
	write(t, "a,b\n", foreignData, "data", "prices.csv")
	write(t, "", foreignData, "main.py")

	for _, c := range []struct {
		name, dir string
		ok        bool
	}{
		{"an empty folder", empty, true},
		{"a folder with only Finder's file", finderOnly, true},
		{"the Docker image's empty home", image, true},
		{"a folder with custom/ only", layout, true},
		{"a checkout", checkout(t), true},
		{"a portable copy", portable, true},
		{"a home with a state", withState, true},
		{"a home the CLI wrote into", cliMade, true},
		{"a folder with only Finder's file in custom/", customFinder, true},
		{"another project", project, false},
		{"a folder with only somebody's .js in custom/", indicators, false},
		{"a folder whose data/ isn't TradeCraft's", foreignData, false},
	} {
		for _, flag := range []bool{true, false} {
			var vars map[string]string
			root := c.dir
			if !flag {
				vars, root = map[string]string{"TRADECRAFT_ROOT": c.dir}, ""
			}
			e := env(filepath.Join(t.TempDir(), "tradecraft"), empty, t.TempDir(), vars)
			h, err := Resolve(root, e)
			switch {
			case c.ok && (err != nil || h.Root != c.dir || h.Kind != Root):
				t.Errorf("%s (flag %v): %+v, %v", c.name, flag, h, err)
			case !c.ok && err == nil:
				t.Errorf("%s (flag %v) was adopted: %+v", c.name, flag, h)
			case !c.ok && !strings.Contains(err.Error(), c.dir):
				t.Errorf("%s: the error doesn't name the folder: %v", c.name, err)
			}
		}
	}
}
