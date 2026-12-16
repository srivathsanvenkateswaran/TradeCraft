package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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

// The keyboard reaches each disc: Down onto the row puts the focus on the chosen disc (the first when none
// is) with a focus ring round its box, Right and Left go from disc to disc round the ends, and Enter picks
// the disc in focus. The pointer on the row takes the ring away.
func TestAMenuRowOfDiscsByKeyboard(t *testing.T) {
	discs := []color.NRGBA{{0xff, 0x52, 0x52, 0xff}, {0x29, 0x79, 0xff, 0xff}, {0x81, 0xc7, 0x84, 0xff}}
	for _, chosen := range []int{2, 0} {
		m := &Menu{Context: true, MinWidth: 252, Items: []MenuItem{{Label: "Flag"}, {Discs: discs, DiscNames: []string{"Red", "Blue", "Green"}, Disc: chosen}, {}, {Label: "Add"}}}
		w := newMenuWindow(t, 1, m)
		var picked [][2]int
		w.each = func(gtx layout.Context) {
			if i, d, ok := m.DiscPicked(gtx); ok {
				picked = append(picked, [2]int{i, d})
			}
		}
		w.Move(5, 5)
		m.OpenAt(w.h, image.Rectangle{Min: image.Pt(300, 100), Max: image.Pt(300, 100)})
		w.Frame()
		if r := m.rows[1].discRing; !r.Empty() {
			t.Errorf("chosen %d: a ring at %v before the keyboard came to the row", chosen, r)
		}
		w.Press(key.NameDownArrow, 0)
		w.Press(key.NameDownArrow, 0)
		w.Frame()
		first := max(0, chosen-1)
		names := []string{"Red", "Blue", "Green"}
		// The ring is kept in the row's coordinates: the first box is at discX, 7 from the row's top.
		red := w.rowAt(t, "Red")
		ringAt := func() image.Rectangle {
			if r := m.rows[1].discRing; !r.Empty() {
				return r.Add(red.Min.Sub(image.Pt(m.rows[1].discX, 7)))
			}
			return image.Rectangle{}
		}
		if r, box := ringAt(), w.rowAt(t, names[first]); r != box {
			t.Errorf("chosen %d: the ring is at %v, want round %s's box %v", chosen, r, names[first], box)
		}
		w.Press(key.NameRightArrow, 0)
		w.Frame()
		if r, box := ringAt(), w.rowAt(t, names[(first+1)%3]); r != box || !m.IsOpen(w.h) {
			t.Errorf("chosen %d: after Right the ring is at %v, want %s's box %v, the menu open (%v)", chosen, r, names[(first+1)%3], box, m.IsOpen(w.h))
		}
		w.Press(key.NameLeftArrow, 0)
		w.Press(key.NameLeftArrow, 0)
		w.Frame()
		last := (first + 2) % 3 // Left twice from first goes round the start
		if r, box := ringAt(), w.rowAt(t, names[last]); r != box {
			t.Errorf("chosen %d: after Left twice the ring is at %v, want %s's box %v", chosen, r, names[last], box)
		}
		w.Press(key.NameReturn, 0)
		w.Frame()
		if len(picked) != 1 || picked[0] != [2]int{1, last} || len(w.picks) != 0 || m.IsOpen(w.h) {
			t.Errorf("chosen %d: Enter gave discs %v and rows %v (open %v), want disc %d", chosen, picked, w.picks, m.IsOpen(w.h), last)
		}
		// The pointer on the row: no ring.
		picked = nil
		m.OpenAt(w.h, image.Rectangle{Min: image.Pt(300, 100), Max: image.Pt(300, 100)})
		w.Frame()
		w.Press(key.NameDownArrow, 0)
		w.Press(key.NameDownArrow, 0)
		w.Frame()
		green := w.rowAt(t, "Green")
		w.Move(float32(green.Max.X+20), float32(green.Min.Y+green.Dy()/2))
		w.Frame()
		if r := m.rows[1].discRing; !r.Empty() {
			t.Errorf("chosen %d: with the pointer on the row the ring is at %v", chosen, r)
		}
		m.Close(w.h)
		w.Frame()
	}
}

// Each disc is a button of its own: a press on its semantic button, as a screen reader's press is (Gio
// presses at the middle of the focused button, with no mouse button), picks its colour.
func TestEachDiscsButtonPicksItsColour(t *testing.T) {
	discs := []color.NRGBA{{0xff, 0x52, 0x52, 0xff}, {0x29, 0x79, 0xff, 0xff}, {0x81, 0xc7, 0x84, 0xff}}
	names := []string{"Red", "Blue", "Green"}
	for k, name := range names {
		m := &Menu{Context: true, MinWidth: 252, Items: []MenuItem{{Label: "Flag"}, {Discs: discs, DiscNames: names}, {Label: "Add"}}}
		w := newMenuWindow(t, 1, m)
		var picked [][2]int
		w.each = func(gtx layout.Context) {
			if i, d, ok := m.DiscPicked(gtx); ok {
				picked = append(picked, [2]int{i, d})
			}
		}
		m.OpenAt(w.h, image.Rectangle{Min: image.Pt(300, 100), Max: image.Pt(300, 100)})
		w.Frame()
		b := w.rowAt(t, name)
		x, y := float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)
		w.Send(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, Position: f32.Pt(x, y)},
			pointer.Event{Kind: pointer.Release, Source: pointer.Touch, Position: f32.Pt(x, y)})
		w.Frame()
		if len(picked) != 1 || picked[0] != [2]int{1, k} {
			t.Errorf("a press on %s's button gave %v, want disc %d", name, picked, k)
		}
	}
}
