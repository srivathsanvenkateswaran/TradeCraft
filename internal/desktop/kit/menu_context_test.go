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

// A context menu's rows are 32 dp high and as wide as the card, its labels 40 dp in, and its line between
// groups 13 dp, 1 dp with 6 above and below (measurements 10, 15.1).
func TestContextMenuRows(t *testing.T) {
	for _, scale := range []int{1, 2} {
		m := contextMenu()
		w := newMenuWindow(t, scale, m)
		m.OpenAt(w.h, image.Rectangle{Min: image.Pt(300, 100).Mul(scale), Max: image.Pt(300, 100).Mul(scale)})
		w.Frame()
		card := m.Rect()
		lock, remove, settings := w.rowAt(t, "Lock"), w.rowAt(t, "Remove"), w.rowAt(t, "Settings…")
		if lock.Dy() != 32*scale || lock.Min.X != card.Min.X || lock.Max.X != card.Max.X {
			t.Errorf("at %d×: Lock's row is %v in a card at %v", scale, lock, card)
		}
		if got := settings.Min.Y - remove.Max.Y; got != 13*scale {
			t.Errorf("at %d×: the line takes %d px", scale, got)
		}
		label, ok := w.Find("Remove")
		if !ok || label.Min.X-card.Min.X != 40*scale {
			t.Errorf("at %d×: Remove's label is at %v, the card at %v", scale, label, card)
		}
		keys, ok := w.Find("⌫")
		if !ok || keys.Max.X > card.Max.X || keys.Min.X < label.Max.X {
			t.Errorf("at %d×: the keys are at %v", scale, keys)
		}
	}
}
