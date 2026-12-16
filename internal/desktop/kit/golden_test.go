//go:build golden

package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/kit/kittest"
)

// goldenPoses is what the pointer and the keys do on a page before its picture is taken. s is the device
// pixels per dp. The pages that aren't here are drawn as they open.
var goldenPoses = map[string]func(t *testing.T, w *kittest.Window, s float32){
	// The mouse button is held on the outlined button of the Compact row, which is drawn pressed, and then
	// Tab has gone to the first Plain button, which has the focus's ring.
	"buttons": func(t *testing.T, w *kittest.Window, s float32) {
		// The page has two buttons "Cancel": the hovered one of the Plain row, then the Compact row's.
		var cancels []image.Rectangle
		for _, text := range w.Texts() {
			if text.Text == "Cancel" {
				cancels = append(cancels, text.Bounds)
			}
		}
		if len(cancels) != 2 {
			t.Fatalf("the page has %d buttons \"Cancel\"", len(cancels))
		}
		at := f32.Pt(float32(cancels[1].Min.X+cancels[1].Max.X)/2, float32(cancels[1].Min.Y+cancels[1].Max.Y)/2)
		w.Send(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at},
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
		for range 11 { // the ten other pages' buttons come first
			w.Press(key.NameTab, 0)
		}
	},
	// The field with a name in it has the focus. A field's own text isn't among the window's texts, so it
	// is found from the one before it, which is 180 dp wide and shows what it is for.
	"fields": func(t *testing.T, w *kittest.Window, s float32) {
		r := findText(t, w, "Name")
		w.Click(float32(r.Min.X)+(180+galleryGap+90)*s, float32(r.Min.Y+r.Max.Y)/2)
	},
	// The menu is open below its button, with the pointer on a row.
	"menu": func(t *testing.T, w *kittest.Window, s float32) {
		press(t, w, "View")
		pointAt(t, w, "Copy price")
	},
	// The flyout is open beside its button, with the pointer on a row whose tooltip shows.
	"flyout": func(t *testing.T, w *kittest.Window, s float32) {
		press(t, w, "Trendline")
		pointAt(t, w, "Ray")
		w.Advance(time.Second)
	},
	// The pointer is on a row of the table.
	"list": func(t *testing.T, w *kittest.Window, s float32) {
		r := findText(t, w, "NVDA")
		w.Move(float32(r.Max.X)+20*s, float32(r.Min.Y+r.Max.Y)/2)
	},
	// The colour popup is open under the line's colour button, with its lower half, Line's thickness and
	// style and one own colour.
	"styles": func(t *testing.T, w *kittest.Window, s float32) {
		press(t, w, "Line color")
		w.Frame()
	},
	// The pointer rests on the bar button, whose tooltip shows below it with its keys and its ear.
	"tips": func(t *testing.T, w *kittest.Window, s float32) {
		pointAt(t, w, "Go to")
		w.Advance(time.Second)
	},
}

func findText(t *testing.T, w *kittest.Window, text string) image.Rectangle {
	t.Helper()
	r, ok := w.Find(text)
	if !ok {
		t.Fatalf("the page has no text %q", text)
	}
	return r
}

// renderGallery draws a case's page in the gallery's window.
func renderGallery(t *testing.T, gc goldenCase) *image.RGBA {
	t.Helper()
	w, page, _ := galleryWindow(t, gc.Tokens, gc.Scale)
	if !page.Show(gc.Page) {
		t.Fatalf("the gallery has no page %q", gc.Page)
	}
	w.Frame()
	if pose := goldenPoses[gc.Page]; pose != nil {
		pose(t, w, float32(gc.Scale))
	}
	return goldentest.Render(t, w.Ops(), gallerySize.Mul(gc.Scale))
}

// TestGolden compares every page of the gallery with its golden images. With -golden-local it writes them
// to look at instead.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/kit -run TestGolden -golden-local
func TestGolden(t *testing.T) {
	goldentest.Require(t)
	for _, gc := range committedCases() {
		t.Run(gc.Name, func(t *testing.T) {
			goldentest.Check(t, goldenDir, gc.Name, renderGallery(t, gc))
		})
	}
}

// enlarge repeats every pixel n times each way, for the sheets that show 1× beside 2×.
func enlarge(src *image.RGBA, n int) *image.RGBA {
	dst := image.NewRGBA(image.Rectangle{Max: src.Rect.Size().Mul(n)})
	for y := range dst.Rect.Dy() {
		for x := range dst.Rect.Dx() {
			dst.SetRGBA(x, y, src.RGBAAt(x/n, y/n))
		}
	}
	return dst
}
