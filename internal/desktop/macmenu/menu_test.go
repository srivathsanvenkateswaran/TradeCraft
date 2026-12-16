package macmenu

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// row is an item as a test writes it: "Title key", "Title" without a key, "-" for a line, "Title ▸" for a
// submenu, whose items follow indented by two spaces.
func rows(items []item, indent string) []string {
	var out []string
	for _, it := range items {
		switch {
		case it.line():
			out = append(out, indent+"-")
		case it.Sub != nil:
			out = append(out, indent+it.Title+" ▸")
			out = append(out, rows(it.Sub, indent+"  ")...)
		case it.Key != "":
			out = append(out, indent+it.Title+" "+it.Mods+strings.ToUpper(it.Key))
		default:
			out = append(out, indent+it.Title)
		}
	}
	return out
}

// The menus are TradingView Desktop's on macOS (its MainMenuService.buildTopBarMenu, read from the app
// bundle 2026-12-08), with TradeCraft's name and without what TradeCraft hasn't built: Zoom, New tab, New
// window, the undo of a closed tab and Open link from clipboard. About TradeCraft opens the app's own dialog
// (stage 5), the first item as on any Mac. Hide others has no
// ⌥⌘H (decision 19). The key equivalents of the items with a role are Electron's for that role.
func TestCommandTable(t *testing.T) {
	want := map[string][]string{
		"TradeCraft": {"About TradeCraft", "-", "Settings… ⌘,", "-", "New tab ⌘T", "New window ⌘N", "Reopen closed tab ⇧⌘T", "-", "Color theme ▸", "  System", "  Dark", "  Light", "-", "Quit ⌘Q"},
		"Edit":       {"Undo ⌘Z", "Redo ⇧⌘Z", "-", "Cut ⌘X", "Copy ⌘C", "Paste ⌘V", "Select all ⌘A"},
		"Window":     {"Hide TradeCraft ⌘H", "Hide others", "Minimize ⌘M"},
		"View":       {"Toggle full screen ⌃⌘F"},
	}
	var titles []string
	for _, m := range bar {
		titles = append(titles, m.Title)
		if got := rows(m.Items, ""); !slices.Equal(got, want[m.Title]) {
			t.Errorf("the %s menu is\n%s\nwant\n%s", m.Title, strings.Join(got, "\n"), strings.Join(want[m.Title], "\n"))
		}
	}
	if order := []string{"TradeCraft", "Edit", "Window", "View"}; !slices.Equal(titles, order) {
		t.Errorf("the menus are %q, want %q", titles, order)
	}

	// Every command is one item, and every item is a command, an AppKit action, a submenu or a line.
	seen := map[Command]int{}
	var walk func([]item)
	walk = func(items []item) {
		for _, it := range items {
			switch {
			case it.line():
			case it.Sub != nil:
				walk(it.Sub)
			case it.Cmd != none && it.Action == "":
				seen[it.Cmd]++
			case it.Cmd == none && it.Action != "":
			default:
				t.Errorf("%q is neither a command nor an action", it.Title)
			}
		}
	}
	for _, m := range bar {
		walk(m.Items)
	}
	for _, c := range All() {
		if seen[c] != 1 {
			t.Errorf("%v is in the menus %d times", c, seen[c])
		}
	}
	if len(seen) != len(All()) {
		t.Errorf("the menus have %d commands, All has %d", len(seen), len(All()))
	}
	// The Window menu is the one the system adds the windows to.
	for _, m := range bar {
		if m.Windows != (m.Title == "Window") {
			t.Errorf("the %s menu's Windows is %v", m.Title, m.Windows)
		}
	}
}

// The actions are AppKit's own, sent to the first responder: Quit is terminate:, which the quit package's
// applicationShouldTerminate: holds until the app has saved and stopped.
func TestActionsAreAppKits(t *testing.T) {
	want := map[string]string{
		"Quit": "terminate:", "Hide TradeCraft": "hide:", "Hide others": "hideOtherApplications:",
		"Minimize": "performMiniaturize:", "Toggle full screen": "toggleFullScreen:",
	}
	got := map[string]string{}
	for _, m := range bar {
		for _, it := range m.Items {
			if it.Action != "" {
				got[it.Title] = it.Action
			}
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the actions are %v, want %v", got, want)
	}
}

func TestModifiers(t *testing.T) {
	for _, tc := range []struct {
		mods string
		want modifiers
	}{
		{"⌘", modCommand},
		{"⇧⌘", modShift | modCommand},
		{"⌃⌘", modControl | modCommand},
		{"⌥⌘", modOption | modCommand},
		{"", 0},
	} {
		if got := maskOf(tc.mods); got != tc.want {
			t.Errorf("maskOf(%q) = %b, want %b", tc.mods, got, tc.want)
		}
	}
}

// No item of the menu bar has ⌥⌘H, which macOS gives "Hide Others" by default: the window gets it for the
// drawing column's Hide all (stage 1b's decision 19, stage 2's Task D26).
func TestHideOthersHasNoKey(t *testing.T) {
	var walk func(items []item)
	walk = func(items []item) {
		for _, it := range items {
			if k, m := it.keyEquivalent(); strings.EqualFold(k, "h") && m&modOption != 0 && m&modCommand != 0 {
				t.Errorf("%q has ⌥⌘H", it.Title)
			}
			walk(it.Sub)
		}
	}
	for _, m := range bar {
		walk(m.Items)
	}
}
