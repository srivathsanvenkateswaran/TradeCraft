package shell

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/theme"
)

// The list of golden images is here and not with the rest of the golden test, so that every run of the
// tests checks that they are the ones in testdata (golden_test.go has the golden build tag).

const goldenDir = "testdata/golden"

// goldenCase is one golden image: the window in a state, in a theme, with Scale device pixels per dp.
type goldenCase struct {
	Name   string // the file name without its extension
	Scene  string // of goldenScenes; "" is the window as it starts
	Tokens theme.Tokens
	Scale  int
}

// goldenScenes is what the golden images show, each a 1280 × 800 dp window on the fixture's last 3,000
// bars unless it says otherwise. golden_test.go has how each is brought up.
var goldenScenes = []string{
	"",                      // as it starts, the chart loaded, the side panel open
	"header",                // the top of the window: the pointer rests on an interval's button, whose tooltip shows
	"header-narrow",         // the header of a window 300 dp wide, scrolled, with its arrows
	"menu",                  // the main menu open
	"intervals",             // the interval menu open, with its stars
	"types",                 // the chart-type menu open on Heikin Ashi
	"search",                // symbol search with five results, the second highlighted
	"interval",              // the change-interval box with 4H
	"interval-invalid",      // the box with 4X, which is no interval
	"empty",                 // a load that brought no bars
	"failed",                // a load that failed
	"loading",               // the first load still running
	"side-closed",           // the side panel closed, the pointer rested on the rail's button
	"side-hider",            // the side panel dragged to 420 dp, the pointer on the tab that hides it
	"watchlist-menu",        // two lists with prices, sorted by Chg%, the list menu open with the pointer on Rename
	"watchlist-dialog",      // All lists, and the dialog for a new list with a name typed
	"watchlist",             // one list with prices in all four columns, one just changed and coloured, the pointer on a row
	"watchlist-all",         // All lists with two lists, a row being dragged over another
	"bottom",                // the range 3M shown and its tab marked, the pointer rested on 6M, whose tooltip shows
	"bottom-marked",         // the range 3M shown, the pointer still on its marked tab
	"bottom-zones",          // the clock's menu open, the pointer on the local time's row
	"bottom-narrow",         // a window 360 dp wide: the ranges' menu open over its button
	"goto",                  // Go to open: the month's 2nd picked, today's mark, the pointer on the 4th
	"goto-range",            // its Custom range tab on the bars in view, the pointer on the head's step back
	"chart-settings",        // the Settings dialog on Symbol, the pointer on the section Canvas
	"chart-settings-status", // its section Status line with Volume ticked: the legend's price line ends with Vol
	"chart-settings-canvas", // its section Canvas: the horizontal lines off and 30% above, both on the chart already
	"indicators",            // the Indicators dialog as it opens, the pointer on a row
	"indicators-ma",         // the dialog with "ma" in its field, the second match marked
	"settings",              // an RSI's settings on Inputs, the pointer on the step buttons of its first field
	"settings-style",        // the same on Style
	"settings-palette",      // the colour popup of the RSI's line, the pointer on a swatch
	"studies",               // an EMA 21 and an RSI on the chart, the pointer on the EMA's row of the legend
	"scale",                 // the log scale on: A and L at the foot of the price axis, the pointer rested on L
	"scale-pane",            // the RSI pane's A just clicked off, the pointer still on it
}

// addGoldenScenes adds scenes to goldenScenes, from another file's init: a stage's own images in a file of its
// own, whose poses a file with the golden build tag adds to goldenPoses.
func addGoldenScenes(names ...string) { goldenScenes = append(goldenScenes, names...) }

// The plan's names for the dialogs' images are other scenes here: its shell-picker is indicators-ma, its
// shell-ind-settings is settings and its shell-ind-style is settings-palette, each of an RSI, whose Inputs
// have a source and whose Style has two lines.

// committedCases is the golden images in testdata/golden: every scene in both themes at 1× and 2×.
func committedCases() []goldenCase {
	var cases []goldenCase
	for _, scene := range goldenScenes {
		for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
			for _, scale := range []int{1, 2} {
				name := "shell"
				if scene != "" {
					name += "-" + scene
				}
				cases = append(cases, goldenCase{
					Name: fmt.Sprintf("%s-%s-%dx", name, tokens.Name, scale), Scene: scene, Tokens: tokens, Scale: scale,
				})
			}
		}
	}
	return cases
}

// Each case has its golden image, and there are no others: one that is left over would look as if it was
// still compared with something.
func TestGoldenFilesAreTheCommittedCases(t *testing.T) {
	var want []string
	for _, gc := range committedCases() {
		if want = append(want, gc.Name+".png"); slices.Index(want, gc.Name+".png") != len(want)-1 {
			t.Errorf("two cases are called %s", gc.Name)
		}
	}
	entries, err := os.ReadDir(goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") { // Finder leaves a .DS_Store
			continue
		}
		if got = append(got, e.Name()); !slices.Contains(want, e.Name()) {
			t.Errorf("%s/%s is of no case", goldenDir, e.Name())
		}
	}
	for _, name := range want {
		if !slices.Contains(got, name) {
			t.Errorf("there is no %s/%s", goldenDir, name)
		}
	}
}
