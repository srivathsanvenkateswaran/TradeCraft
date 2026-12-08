package kit

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// The tabs at the left of tradingview.com's Settings: rows of 40 dp as wide as the column, each an icon in
// a box of 28 dp, 12 dp from the row's edge, and a label 4 dp after it. A click selects a row, and so do
// Enter and Space on the one that Tab has given the focus.
func TestSideTabs(t *testing.T) {
	for _, scale := range []int{1, 2} {
		th := NewTheme(theme.Dark, shaper)
		tabs := &SideTabs{Labels: []string{"Symbol", "Status line", "Canvas"}, Icons: []*icons.Icon{icons.TypeCandles, icons.Watchlist, icons.Settings}}
		changes := 0
		after := &Button{Label: "After"}
		var size image.Point
		w := kittest.New(t, image.Pt(300, 200).Mul(scale), float32(scale), func(gtx layout.Context) {
			if tabs.Changed(gtx) {
				changes++
			}
			gtx.Constraints = layout.Constraints{Max: image.Pt(206*scale, 200*scale)}
			defer op.Offset(image.Pt(20, 8).Mul(scale)).Push(gtx.Ops).Pop()
			size = tabs.Layout(gtx, th).Size
			defer op.Offset(image.Pt(0, 150*scale)).Push(gtx.Ops).Pop()
			gtx.Constraints.Min = image.Point{}
			after.Layout(gtx, th)
		})
		if size != image.Pt(206, 120).Mul(scale) {
			t.Errorf("at %d× the tabs are %v, want 206 × 120 dp", scale, size)
		}
		for i, label := range tabs.Labels {
			row := image.Rect(20, 8+40*i, 226, 48+40*i)
			if r, ok := w.FindButton(label); !ok || r != (image.Rectangle{Min: row.Min.Mul(scale), Max: row.Max.Mul(scale)}) {
				t.Errorf("at %d× the tab %q is at %v (%v), want %v dp", scale, label, r, ok, row)
			}
			text, ok := w.Find(label)
			if !ok {
				t.Fatalf("at %d× the label %q isn't drawn", scale, label)
			}
			if text.Min.X != (20+12+28+4)*scale {
				t.Errorf("at %d× the label %q starts at %d, want %d", scale, label, text.Min.X, (20+12+28+4)*scale)
			}
			if mid := (text.Min.Y + text.Max.Y) / 2; mid < (27+40*i)*scale || mid > (29+40*i)*scale {
				t.Errorf("at %d× the label %q has its middle at %d, want the row's at %d", scale, label, mid, (28+40*i)*scale)
			}
		}
		w.Click(float32(100*scale), float32((8+40+20)*scale))
		if tabs.Selected != 1 || changes != 1 {
			t.Errorf("at %d×, after a click on the second row: selected %d, %d changes", scale, tabs.Selected, changes)
		}
		w.Click(float32(100*scale), float32((8+40+20)*scale))
		if tabs.Selected != 1 || changes != 1 {
			t.Errorf("at %d×, after a click on the selected row: selected %d, %d changes", scale, tabs.Selected, changes)
		}
		// The column is one stop for Tab, as tradingview.com's: the arrows move a ring through the rows
		// without selecting, and Enter or Space selects the row with the ring.
		w.Press(key.NameTab, 0)
		if tabs.Focused() != 1 {
			t.Errorf("at %d× Tab put the ring on row %d, want the selected one", scale, tabs.Focused())
		}
		w.Press(key.NameDownArrow, 0)
		if tabs.Focused() != 2 || tabs.Selected != 1 || changes != 1 {
			t.Errorf("at %d×, after the down arrow: ring on %d, selected %d, %d changes", scale, tabs.Focused(), tabs.Selected, changes)
		}
		w.Press(key.NameDownArrow, 0) // the last row stays
		w.Press(key.NameReturn, 0)
		if tabs.Selected != 2 || changes != 2 {
			t.Errorf("at %d×, after Enter on the third row: selected %d, %d changes", scale, tabs.Selected, changes)
		}
		w.Press(key.NameUpArrow, 0)
		w.Press(key.NameUpArrow, 0)
		w.Press(key.NameSpace, 0)
		if tabs.Selected != 0 || changes != 3 {
			t.Errorf("at %d×, after Space on the first row: selected %d, %d changes", scale, tabs.Selected, changes)
		}
		w.Press(key.NameTab, 0)
		if tabs.Focused() != -1 || !after.Focused() {
			t.Errorf("at %d× a second Tab stayed in the column, on row %d", scale, tabs.Focused())
		}
	}
}
