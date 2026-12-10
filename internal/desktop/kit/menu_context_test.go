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
