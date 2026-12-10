package chart

import (
	"slices"
	"strings"
	"testing"
)

// The golden images of the drawing layer: candles with Trendlines, and with one of them selected, its second
// handle under the pointer (golden_test.go has how they are drawn).
func init() {
	for _, gc := range goldenCases(Candles) {
		gc.Name, gc.Drawings = strings.Replace(gc.Name, Candles.ID(), "drawings-trend", 1), true
		addGoldenCases(gc)
	}
	for _, gc := range goldenCases(Candles) {
		gc.Name, gc.Drawings, gc.Selected = strings.Replace(gc.Name, Candles.ID(), "drawings-selected", 1), true, true
		addGoldenCases(gc)
	}
}

// A case added from another file's init is in the list the golden test walks.
func TestGoldenListsAreRegistries(t *testing.T) {
	names := make([]string, 0)
	for _, gc := range committedCases() {
		names = append(names, gc.Name)
	}
	for _, name := range []string{"drawings-trend-dark-1x", "drawings-selected-light-2x", "candles-dark-1x"} {
		if !slices.Contains(names, name) {
			t.Errorf("the golden list has no %s", name)
		}
	}
}
