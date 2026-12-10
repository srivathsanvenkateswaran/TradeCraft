package kit

import (
	"image"
	"testing"

	"gioui.org/io/key"
)

// contextMenu is TradingView's drawing menu as Menu.Context draws it: Lock, Remove with ⌫, a line, Settings….
func contextMenu() *Menu {
	return &Menu{Context: true, Items: []MenuItem{
		{Label: "Lock"}, {Label: "Remove", Keys: Shortcut{Key: string(key.NameDeleteBackward)}}, {}, {Label: "Settings…"},
	}}
}

// A context menu's rows are 32 dp high and inset 6 dp from each side of the card, its labels 42 dp in, its keys
// ending 10 dp before the card's right edge, and its line between groups 13 dp, 1 dp with 6 above and below
// (measurements 10, 15.1 and 30.12).
func TestContextMenuRows(t *testing.T) {
	for _, scale := range []int{1, 2} {
		m := contextMenu()
		w := newMenuWindow(t, scale, m)
		m.OpenAt(w.h, image.Rectangle{Min: image.Pt(300, 100).Mul(scale), Max: image.Pt(300, 100).Mul(scale)})
		w.Frame()
		card := m.Rect()
		lock, remove, settings := w.rowAt(t, "Lock"), w.rowAt(t, "Remove"), w.rowAt(t, "Settings…")
		if lock.Dy() != 32*scale || lock.Min.X != card.Min.X+6*scale || lock.Max.X != card.Max.X-6*scale {
			t.Errorf("at %d×: Lock's row is %v in a card at %v", scale, lock, card)
		}
		if got := settings.Min.Y - remove.Max.Y; got != 13*scale {
			t.Errorf("at %d×: the line takes %d px", scale, got)
		}
		label, ok := w.Find("Remove")
		if !ok || label.Min.X-card.Min.X != 42*scale {
			t.Errorf("at %d×: Remove's label is at %v, the card at %v", scale, label, card)
		}
		keys, ok := w.Find("⌫")
		if !ok || keys.Max.X != card.Max.X-10*scale || keys.Min.X < label.Max.X {
			t.Errorf("at %d×: the keys are at %v", scale, keys)
		}
	}
}

// A right-click menu opens with its top left corner at the pointer, and one that would run past the window's
// bottom or right edge moves up or left to end on it (30.12).
func TestAContextMenuOpensAtThePointer(t *testing.T) {
	m := contextMenu()
	w := newMenuWindow(t, 1, m)
	at := func(x, y int) image.Rectangle {
		m.OpenAt(w.h, image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y)})
		w.Frame()
		return m.Rect()
	}
	if r := at(300, 100); r.Min != image.Pt(300, 100) {
		t.Errorf("opened at 300, 100 it is at %v", r)
	}
	if r := at(300, 390); r.Max.Y != 400 || r.Min.X != 300 {
		t.Errorf("opened at 300, 390 in a window 400 high it is at %v", r)
	}
	if r := at(590, 100); r.Max.X != 600 || r.Min.Y != 100 {
		t.Errorf("opened at 590, 100 in a window 600 wide it is at %v", r)
	}
}

// A context menu that hangs from a button, as the selected drawing's toolbar's Width, Style and Font size popups
// do, keeps the look 25.2 measured for them: rows from edge to edge of a card of radius 6, the icon at 8, the label
// at 40, the keys 12 from the edge, a square hover. The right-click look (30.12) is a menu's opened at a point.
func TestAButtonsContextMenuKeepsItsLook(t *testing.T) {
	for _, scale := range []int{1, 2} {
		m := contextMenu()
		w := newMenuWindow(t, scale, m)
		w.open()
		card := m.Rect()
		lock, remove := w.rowAt(t, "Lock"), w.rowAt(t, "Remove")
		if lock.Min.X != card.Min.X || lock.Max.X != card.Max.X {
			t.Errorf("at %d×: Lock's row is %v in a card at %v", scale, lock, card)
		}
		if label, ok := w.Find("Remove"); !ok || label.Min.X-card.Min.X != 40*scale {
			t.Errorf("at %d×: Remove's label is at %v, the card at %v", scale, label, card)
		}
		if keys, ok := w.Find("⌫"); !ok || keys.Max.X != card.Max.X-12*scale {
			t.Errorf("at %d×: the keys are at %v", scale, keys)
		}
		if m.rightClick() {
			t.Errorf("at %d×: a menu hanging from a button has the right-click look", scale)
		}
		_ = remove
	}
}
