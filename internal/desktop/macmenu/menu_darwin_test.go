package macmenu

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// AppKit's menus are used on the main thread, as in the app. The test binary's main goroutine stays on it
// and runs what onMain gives it, while the tests run on their own goroutines. Nothing here opens a window
// or sends an event to the system: the key events are made and handed to the menu directly.
func init() { runtime.LockOSThread() }

var mainCalls = make(chan func())

func TestMain(m *testing.M) {
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-mainCalls:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

func onMain(f func()) {
	done := make(chan struct{})
	mainCalls <- func() {
		defer close(done)
		f()
	}
	<-done
}

// handled is what the menus asked the app in a test.
type handled struct {
	chosen []Command
}

// use installs the test's answers as Install would, and builds the menu bar without making it the
// application's. It returns the bar and what handle got.
func use(t *testing.T, enabled, checked func(Command) bool) (*builtBar, *handled) {
	t.Helper()
	h := &handled{}
	setHandlers(func(c Command) { h.chosen = append(h.chosen, c) }, enabled, checked)
	t.Cleanup(func() { setHandlers(nil, nil, nil) })
	var b *builtBar
	onMain(func() {
		testApp()
		b = buildBar()
	})
	t.Cleanup(func() { onMain(b.release) })
	return b, h
}

// glyphs is a modifier mask as a Mac prints it.
func glyphs(m modifiers) string {
	var s string
	for _, g := range []struct {
		m modifiers
		g string
	}{{modControl, "⌃"}, {modOption, "⌥"}, {modShift, "⇧"}, {modCommand, "⌘"}} {
		if m&g.m != 0 {
			s += g.g
		}
	}
	return s
}

// want is what the menu bar would show, after AppKit has asked the app about each item as before a menu
// opens: "Title ▸" for a menu, then for each item "title|key|modifiers|action|target", and for the app's
// commands whether they are enabled and checked. A line is "-".
func want(enabled, checked func(Command) bool) []string {
	var out []string
	var items func([]item, string)
	items = func(its []item, indent string) {
		for _, it := range its {
			switch {
			case it.line():
				out = append(out, indent+"-")
			case it.Sub != nil:
				out = append(out, indent+it.Title+"||||")
				items(it.Sub, indent+"  ")
			case it.Cmd != none:
				k, m := it.keyEquivalent()
				out = append(out, fmt.Sprintf("%s%s|%s|%s|choose:|app %d enabled=%v checked=%v",
					indent, it.Title, k, glyphs(m), it.Cmd, enabled(it.Cmd), checked(it.Cmd)))
			default:
				k, m := it.keyEquivalent()
				out = append(out, fmt.Sprintf("%s%s|%s|%s|%s|first responder", indent, it.Title, k, glyphs(m), it.Action))
			}
		}
	}
	for _, m := range bar {
		out = append(out, m.Title+" ▸")
		items(m.Items, "  ")
	}
	return out
}

// The menu bar that AppKit gets is the table: its titles, keys, actions and the app's commands, with the
// app's answers. Quit is terminate: to the first responder, as Gio's Quit was, so the quit package's
// applicationShouldTerminate: still holds it until the app has stopped in order.
func TestTheMenuBarIsTheTable(t *testing.T) {
	enabled := func(c Command) bool { return c != Undo && c != Redo }
	checked := func(c Command) bool { return c == ThemeSystem }
	b, _ := use(t, enabled, checked)
	var got []string
	onMain(func() { got = b.describe() })
	if w := want(enabled, checked); !slices.Equal(got, w) {
		t.Errorf("the menu bar is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(w, "\n"))
	}
	var windows string
	onMain(func() { windows = b.windowsTitle() })
	if windows != "Window" {
		t.Errorf("the windows are listed in the %q menu", windows)
	}
}

// A key equivalent of an enabled command runs it through handle, and the menu takes the key.
func TestAKeyEquivalentRunsItsCommand(t *testing.T) {
	b, h := use(t, func(Command) bool { return true }, func(Command) bool { return false })
	for _, k := range []struct {
		chars string
		mods  string
		cmd   Command
	}{
		{",", "⌘", Settings}, {"c", "⌘", Copy}, {"v", "⌘", Paste}, {"x", "⌘", Cut}, {"a", "⌘", SelectAll},
		{"z", "⌘", Undo}, {"Z", "⇧⌘", Redo},
		{"t", "⌘", NewTab}, {"n", "⌘", NewWindow}, {"T", "⇧⌘", ReopenTab},
	} {
		h.chosen = nil
		var took bool
		onMain(func() { took = b.performKey(k.chars, k.mods) })
		if !took || !slices.Equal(h.chosen, []Command{k.cmd}) {
			t.Errorf("%s%s: the menu took it %v and ran %v, want %v", k.mods, k.chars, took, h.chosen, k.cmd)
		}
	}
}

// The key equivalent of a disabled item is taken by the menu, which doesn't run it: it doesn't go on to
// the window. So the Edit menu's items are never disabled, and do nothing without a focused field (the
// fallback of the plan's Task 50). If a later macOS lets the key go on, this test says so.
func TestADisabledItemTakesItsKey(t *testing.T) {
	enabled := func(c Command) bool { return c == Settings }
	b, h := use(t, enabled, func(Command) bool { return false })
	for _, k := range []struct{ chars, mods string }{{"z", "⌘"}, {"Z", "⇧⌘"}, {"c", "⌘"}, {"v", "⌘"}, {"a", "⌘"}} {
		var took bool
		onMain(func() { took = b.performKey(k.chars, k.mods) })
		if !took {
			t.Errorf("%s%s: a disabled item let the key go on", k.mods, k.chars)
		}
	}
	if len(h.chosen) != 0 {
		t.Errorf("disabled items ran %v", h.chosen)
	}
	// A key that no item has goes on.
	var took bool
	onMain(func() { took = b.performKey("k", "⌘") })
	if took {
		t.Error("the menu took ⌘K, which no item has")
	}
}
