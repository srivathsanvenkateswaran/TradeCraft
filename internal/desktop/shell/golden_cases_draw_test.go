package shell

import (
	"slices"
	"testing"
)

// The golden images of the drawings in the window (golden_draw_test.go has their poses).
func init() {
	addGoldenScenes(
		"undo",    // after a Trendline was drawn: the header with Undo enabled, the pointer rested on it and its tooltip
		"textbox", // a Text just placed: its box on the chart, empty, with "Add text" and the caret
	)
}

// A scene added from another file's init is in the list the golden test walks.
func TestGoldenListsAreRegistries(t *testing.T) {
	var names []string
	for _, gc := range committedCases() {
		names = append(names, gc.Name)
	}
	for _, name := range []string{"shell-undo-dark-1x", "shell-undo-light-2x", "shell-dark-1x", "shell-textbox-light-1x"} {
		if !slices.Contains(names, name) {
			t.Errorf("the golden list has no %s", name)
		}
	}
}
