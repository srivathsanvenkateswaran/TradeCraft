package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
)

// A row of discs is tradingview.com's row of flag colours in a watchlist row's menu (measurements 48.3): 42 dp
// high, discs of 16 in boxes of 28 side by side, the first box 6 dp left of where the labels start. A click
// on a disc closes the menu and is reported by DiscPicked, not by Picked; a click beside the discs does
// nothing; Enter on the row picks the chosen disc.
func TestAMenuRowOfDiscs(t *testing.T) {
	discs := []color.NRGBA{{0xff, 0x52, 0x52, 0xff}, {0x29, 0x79, 0xff, 0xff}, {0x81, 0xc7, 0x84, 0xff}}
	for _, scale := range []int{1, 2} {
		m := &Menu{Context: true, MinWidth: 252, Items: []MenuItem{{Label: "Flag"}, {Discs: discs, DiscNames: []string{"Red", "Blue", "Green"}, Disc: 2}, {}, {Label: "Add"}}}
		w := newMenuWindow(t, scale, m)
		var picked [][2]int
		w.each = func(gtx layout.Context) {
			if i, d, ok := m.DiscPicked(gtx); ok {
				picked = append(picked, [2]int{i, d})
			}
		}
		open := func() {
			m.OpenAt(w.h, image.Rectangle{Min: image.Pt(300, 100).Mul(scale), Max: image.Pt(300, 100).Mul(scale)})
			w.Frame()
		}
		open()
		flag := w.rowAt(t, "Flag")
		label, _ := w.Find("Flag")
		red, blue, green := w.rowAt(t, "Red"), w.rowAt(t, "Blue"), w.rowAt(t, "Green")
		if red.Dx() != 28*scale || red.Dy() != 28*scale || red.Min.X != label.Min.X-6*scale || blue.Min.X != red.Max.X || green.Min.X != blue.Max.X {
			t.Errorf("at %d×: the discs' boxes are %v, %v and %v, the labels start at %d: want boxes of 28 side by side from 6 before the labels", scale, red, blue, green, label.Min.X)
		}
		if top, bottom := flag.Max.Y, w.rowAt(t, "Add").Min.Y-13*scale; bottom-top != 42*scale || red.Min.Y != top+7*scale {
			t.Errorf("at %d×: the discs' row is from %d to %d with its boxes at %v: want 42 high and the boxes in its middle", scale, top, bottom, red)
		}
		// A click on a disc.
		w.Click(float32(blue.Min.X+blue.Dx()/2), float32(blue.Min.Y+blue.Dy()/2))
		w.Frame()
		if len(picked) != 1 || picked[0] != [2]int{1, 1} || m.IsOpen(w.h) || len(w.picks) != 0 {
			t.Errorf("at %d×: a click on Blue gave discs %v and rows %v with the menu open %v: want row 1's disc 1 once, no row, and the menu closed", scale, picked, w.picks, m.IsOpen(w.h))
		}
		// Beside the discs: nothing, and the menu stays.
		picked = nil
		open()
		w.Click(float32(green.Max.X+20*scale), float32(green.Min.Y+green.Dy()/2))
		w.Frame()
		if len(picked) != 0 || len(w.picks) != 0 || !m.IsOpen(w.h) {
			t.Errorf("at %d×: a click beside the discs picked %v, %v or closed the menu (open %v)", scale, picked, w.picks, m.IsOpen(w.h))
		}
		// Down, Down and Enter, with the pointer away: the row's chosen disc.
		m.Close(w.h)
		w.Move(5, 5)
		open()
		w.Press(key.NameDownArrow, 0)
		w.Press(key.NameDownArrow, 0)
		w.Press(key.NameReturn, 0)
		w.Frame()
		if len(picked) != 1 || picked[0] != [2]int{1, 1} || len(w.picks) != 0 {
			t.Errorf("at %d×: Enter on the row gave discs %v and rows %v: want the chosen disc, 1", scale, picked, w.picks)
		}
	}
}
