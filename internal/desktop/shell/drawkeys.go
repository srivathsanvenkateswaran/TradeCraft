package shell

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/kit"
)

// The drawing tools' keys (measurements 25.1): each built tool's shortcut arms it (⌥T for Trendline), or
// places it at the pointer for the four that are placed at once (⌥H for Horizontal line), ⌫ and Delete
// remove the selected drawing, and Esc drops the drawing in progress, disarms the tool or deselects,
// the first of those that applies. They are read as the shell's other shortcuts are, so not while a text
// field has the keyboard or a popup is open.

// armKey is a tool's shortcut that arms it.
type armKey struct {
	Keys kit.Shortcut
	Tool string
}

// armKeys is the shortcut of each built tool of the catalogue that has one and isn't placed at once by it
// (⌥H and its kin, Task D31).
func armKeys() []armKey {
	var ks []armKey
	for _, info := range drawings.Catalogue() {
		if info.Key == "" || info.Instant || !drawings.Built(info.ID) {
			continue
		}
		ks = append(ks, armKey{toolShortcut(info), info.ID})
	}
	return ks
}

// instantKeys is the shortcut of each built tool of the catalogue that it places at the pointer at once:
// ⌥H, ⌥V, ⌥C and ⌥J (25.1).
func instantKeys() []armKey {
	var ks []armKey
	for _, info := range drawings.Catalogue() {
		if info.Key == "" || !info.Instant || !drawings.Built(info.ID) {
			continue
		}
		ks = append(ks, armKey{toolShortcut(info), info.ID})
	}
	return ks
}

// toolShortcut is a tool's shortcut as a tooltip prints it.
func toolShortcut(info drawings.Info) kit.Shortcut {
	var mods key.Modifiers
	if info.Alt {
		mods |= key.ModAlt
	}
	if info.Shift {
		mods |= key.ModShift
	}
	return kit.Shortcut{Mods: mods, Key: info.Key}
}

// drawKeyFilters is what readKeys reads for the drawings, but for Esc, which readEsc reads.
func drawKeyFilters() []event.Filter {
	fs := []event.Filter{
		key.Filter{Name: key.NameDeleteBackward},
		key.Filter{Name: key.NameDeleteForward},
	}
	for _, k := range append(armKeys(), instantKeys()...) {
		fs = append(fs, key.Filter{Name: key.Name(k.Keys.Key), Required: k.Keys.Mods})
	}
	return fs
}

// hideAllKeys is Hide all's shortcut, a row of bindings: key.ModShortcut is ⌘ on a Mac and Ctrl elsewhere
// (keysOf).
var hideAllKeys = kit.Shortcut{Mods: key.ModShortcut | key.ModAlt, Key: "H"}

// PageHasAltShift is whether ⌥⇧ with letter, one of A to Z, is a shortcut of the app's in a page: ⌥⇧R arms
// Rectangle once it is built.
func PageHasAltShift(letter string) bool {
	for _, k := range armKeys() {
		if k.Keys.Mods == key.ModAlt|key.ModShift && k.Keys.Key == letter {
			return true
		}
	}
	return false
}

// drawKey does what a press of e asks of the drawings, and reports whether it was one of their keys.
func (s *Shell) drawKey(e key.Event) bool {
	switch {
	case e.Modifiers != 0:
	case e.Name == key.NameDeleteBackward || e.Name == key.NameDeleteForward:
		s.removeSelectedDrawing()
		return true
	case e.Name == key.NameEscape:
		switch {
		case s.chart.PickingBar():
			s.chart.PickBar(false) // the chart's own Esc, which the shell's filter takes from it
		case s.bar.eraser:
			s.endEraser() // Esc ends the Eraser (spec 1.2)
			s.syncModes()
		default:
			s.chart.CancelDrawing()
		}
		return true
	}
	for _, k := range armKeys() {
		if key.Name(k.Keys.Key) == e.Name && k.Keys.Mods == e.Modifiers {
			if e.Name != s.keys.held {
				s.keys.held = e.Name
				s.armTool(k.Tool)
			}
			return true
		}
	}
	// ⌥H and its kin put their line where the pointer is on the price pane, selected, and arm nothing; with
	// the pointer anywhere else, or a mouse button down, they do nothing. The line is placed after the
	// chart's Layout in this frame (placeInstant).
	for _, k := range instantKeys() {
		if key.Name(k.Keys.Key) == e.Name && k.Keys.Mods == e.Modifiers {
			if e.Name != s.keys.held {
				s.keys.held = e.Name
				s.draw.instant = k.Tool
			}
			return true
		}
	}
	return false
}

// placeInstant places the line of the instant key pressed in this frame, now that the chart has had the
// frame's pointer events: where the pointer is, unless it isn't on the price pane or a button is down. The
// chart reports the new drawing, which drawEvents then writes as one edit.
func (s *Shell) placeInstant() {
	tool := s.draw.instant
	s.draw.instant = ""
	if tool == "" {
		return
	}
	if at, ok := s.chart.Pointer(); ok {
		s.chart.PlaceAt(tool, at)
	}
}

// readEsc reads Esc for the drawings, unless a row of the watchlist is being dragged, which takes it to end
// the drag (wldrag.go).
func (s *Shell) readEsc(gtx layout.Context) {
	if s.watchlist.drag.dragging {
		return
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			s.drawKey(e)
		}
	}
}
