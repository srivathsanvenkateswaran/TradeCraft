//go:build golden

package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/kit/kittest"
)

// goldenSize is the gallery's window in the golden images, in dp.
var goldenSize = image.Pt(900, 700)

// goldenPoses is what the pointer does on a page before its picture is taken. s is the device pixels per
// dp. The pages that aren't here are drawn as they open.
var goldenPoses = map[string]func(t *testing.T, w *kittest.Window, s float32){
	// The field with a name in it has the focus. A field's own text isn't among the window's texts, so it
	// is found from the one before it, which is 180 dp wide and shows what it is for.
	"fields": func(t *testing.T, w *kittest.Window, s float32) {
		r := findText(t, w, "Name")
		w.Click(float32(r.Min.X)+(180+galleryGap+90)*s, float32(r.Min.Y+r.Max.Y)/2)
	},
	// The menu is open below its button, with the pointer on a row.
	"menu": func(t *testing.T, w *kittest.Window, s float32) {
		clickButton(t, w, "View")
		moveToButton(t, w, "Copy price")
	},
	// The flyout is open beside its button, with the pointer on a row whose tooltip shows.
	"flyout": func(t *testing.T, w *kittest.Window, s float32) {
		clickButton(t, w, "Trendline")
		moveToButton(t, w, "Ray")
		w.Advance(time.Second)
	},
	// The pointer is on a row of the table.
	"list": func(t *testing.T, w *kittest.Window, s float32) {
		r := findText(t, w, "NVDA")
		w.Move(float32(r.Max.X)+20*s, float32(r.Min.Y+r.Max.Y)/2)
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

func findButton(t *testing.T, w *kittest.Window, name string) (x, y float32) {
	t.Helper()
	r, ok := w.FindButton(name)
	if !ok {
		t.Fatalf("the page has no button %q", name)
	}
	return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
}

func clickButton(t *testing.T, w *kittest.Window, name string) {
	t.Helper()
	x, y := findButton(t, w, name)
	w.Click(x, y)
}

func moveToButton(t *testing.T, w *kittest.Window, name string) {
	t.Helper()
	x, y := findButton(t, w, name)
	w.Move(x, y)
}

// renderGallery draws a case's page in a window of goldenSize.
func renderGallery(t *testing.T, gc goldenCase) *image.RGBA {
	t.Helper()
	th := NewTheme(gc.Tokens, shaper)
	th.Host = &Host{GOOS: "darwin"} // the keys' glyphs, wherever the images are drawn
	page := Gallery(th)
	if !page.Show(gc.Page) {
		t.Fatalf("the gallery has no page %q", gc.Page)
	}
	size := goldenSize.Mul(gc.Scale)
	w := kittest.New(t, size, float32(gc.Scale), func(gtx layout.Context) {
		page.Layout(gtx)
		th.Host.Layout(gtx, th)
	})
	if pose := goldenPoses[gc.Page]; pose != nil {
		pose(t, w, float32(gc.Scale))
	}
	return goldentest.Render(t, w.Ops(), size)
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
