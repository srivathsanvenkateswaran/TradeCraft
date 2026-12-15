//go:build golden

package shell

import (
	"image"
	"testing"

	"tradecraft/internal/desktop/goldentest"
)

// The trash on the open row is seen: the pointer over it gives no fill that hides the icon (35.3).
func TestTheTrashOnTheOpenRowIsSeen(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"utc":true},`+threeLayouts[1:])
	ts.openLoad(t)
	d := &ts.book.load
	card := d.dialog.Rect()
	a, _ := findIn(ts.w, card, "Alpha")
	ts.w.Move(float32(card.Max.X-80), float32(a.Min.Y+10))
	ts.w.Frame()
	ts.w.Frame()
	trash, ok := ts.w.FindButton("Delete Alpha")
	if !ok {
		t.Fatal("no trash under the pointer")
	}
	ts.w.Move(centre(trash))
	ts.w.Frame()
	ts.w.Frame()
	img := goldentest.Render(t, ts.w.Ops(), image.Pt(1280, 800))
	corner := img.At(trash.Min.X+1, trash.Min.Y+1)
	rowFill := img.At(trash.Min.X-30, trash.Min.Y+1)
	if corner != rowFill {
		t.Errorf("the trash's box is %v on a row of %v", corner, rowFill)
	}
}
