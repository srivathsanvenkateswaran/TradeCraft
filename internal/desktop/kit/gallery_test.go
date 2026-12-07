package kit

import (
	"image"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// galleryWindow is the gallery in a window of 900 × 700 dp, as tradecraft-desktop -gallery shows it.
func galleryWindow(t *testing.T) (*kittest.Window, *GalleryPage, *Host) {
	t.Helper()
	th := NewTheme(theme.Dark, shaper)
	th.Host = &Host{GOOS: "darwin"}
	page := Gallery(th)
	w := kittest.New(t, image.Pt(900, 700), 1, func(gtx layout.Context) {
		page.Layout(gtx)
		th.Host.Layout(gtx, th)
	})
	return w, page, th.Host
}

// press clicks the middle of the button with that name.
func press(t *testing.T, w *kittest.Window, name string) {
	t.Helper()
	r, ok := w.FindButton(name)
	if !ok {
		t.Fatalf("there is no button %q", name)
	}
	w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
}

// A click on a page's button shows that page, and every page fits a window of 900 × 700 dp, which is what
// the golden images are.
func TestGalleryPagesFitTheWindow(t *testing.T) {
	w, page, _ := galleryWindow(t)
	titles := []string{"Buttons", "Text fields", "Menus", "Flyout", "Dialogs", "Lists", "Tooltips and toasts", "Icons"}
	for i := len(titles) - 1; i >= 0; i-- {
		press(t, w, titles[i])
		if page.shown != i {
			t.Fatalf("after a click on %q the gallery shows page %d", titles[i], page.shown)
		}
		gtx := testContext(image.Pt(900, 1<<16), 1)
		if size := page.Layout(gtx).Size; size.Y > 700 {
			t.Errorf("the page %q is %d dp high", titles[i], size.Y)
		}
	}
}

// The buttons that say they open something do: a menu, a flyout and a dialog, which Cancel closes. Going
// to another page closes what is open.
func TestGalleryOpensWhatItShows(t *testing.T) {
	w, page, h := galleryWindow(t)

	press(t, w, "Menus")
	press(t, w, "View")
	if _, ok := w.FindButton("Copy price"); !ok || !h.Any() {
		t.Fatal("a click on View opens no menu")
	}
	press(t, w, "View")
	if h.Any() {
		t.Error("a second click on View leaves the menu open")
	}
	press(t, w, "View")
	press(t, w, "Show countdown")
	if h.Any() {
		t.Error("the menu is open after a row was picked")
	}

	press(t, w, "Flyout")
	press(t, w, "Trendline")
	if _, ok := w.FindButton("Parallel channel"); !ok {
		t.Fatal("a click on the toolbar's second button opens no flyout")
	}
	page.Show("dialog")
	w.Frame()
	if h.Any() {
		t.Error("the flyout is open on another page")
	}

	press(t, w, "Indicator settings…")
	if !h.Modal() {
		t.Fatal("a click on \"Indicator settings…\" opens no dialog")
	}
	// The page has the same dialog drawn on it. The open one is drawn last, and so is its Cancel.
	var cancel image.Rectangle
	for _, text := range w.Texts() {
		if text.Text == "Cancel" {
			cancel = text.Bounds
		}
	}
	w.Click(float32(cancel.Min.X+cancel.Max.X)/2, float32(cancel.Min.Y+cancel.Max.Y)/2)
	if h.Any() {
		t.Error("Cancel leaves the dialog open")
	}

	press(t, w, "Tooltips and toasts")
	press(t, w, "Alert toast")
	if n := len(h.toasts); n != 1 {
		t.Errorf("after a click on \"Alert toast\" there are %d toasts", n)
	}
}
