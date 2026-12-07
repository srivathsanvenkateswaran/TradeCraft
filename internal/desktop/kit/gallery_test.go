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

// galleryWindow is the gallery in a window of 900 × 700 dp, as tradecraft-desktop -gallery shows it, with
// scale device pixels for a dp. The golden images are drawn from it.
func galleryWindow(t *testing.T, tokens theme.Tokens, scale int) (*kittest.Window, *GalleryPage, *Host) {
	t.Helper()
	th := NewTheme(tokens, shaper)
	th.Host = &Host{GOOS: "darwin"} // the keys' glyphs, wherever the tests run
	page := Gallery(th)
	w := kittest.New(t, gallerySize.Mul(scale), float32(scale), func(gtx layout.Context) {
		page.Layout(gtx)
		th.Host.Layout(gtx, th)
	})
	return w, page, th.Host
}

// gallerySize is the gallery's window in the tests and in the golden images, in dp.
var gallerySize = image.Pt(900, 700)

// middleOf is the middle of the button with that name.
func middleOf(t *testing.T, w *kittest.Window, name string) (x, y float32) {
	t.Helper()
	r, ok := w.FindButton(name)
	if !ok {
		t.Fatalf("there is no button %q", name)
	}
	return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
}

// press clicks the middle of the button with that name.
func press(t *testing.T, w *kittest.Window, name string) {
	t.Helper()
	x, y := middleOf(t, w, name)
	w.Click(x, y)
}

// pointAt moves the pointer to the middle of the button with that name.
func pointAt(t *testing.T, w *kittest.Window, name string) {
	t.Helper()
	x, y := middleOf(t, w, name)
	w.Move(x, y)
}

// A click on a page's button shows that page, and every page fits a window of 900 × 700 dp, which is what
// the golden images are.
func TestGalleryPagesFitTheWindow(t *testing.T) {
	w, page, _ := galleryWindow(t, theme.Dark, 1)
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
		// The page's own width, with all the room it could want, and the 16 dp at each side.
		gtx = testContext(image.Pt(1<<16, 1<<16), 1)
		if width := page.pages[i].layout(gtx).Size.X + 2*galleryPad; width > 900 {
			t.Errorf("the page %q is %d dp wide", titles[i], width)
		}
	}
}

// The buttons that say they open something do: a menu, a flyout and a dialog, which Cancel closes. Going
// to another page closes what is open.
func TestGalleryOpensWhatItShows(t *testing.T) {
	w, page, h := galleryWindow(t, theme.Dark, 1)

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

// The row of the pages' buttons fits the window too.
func TestGalleryNavFitsTheWindow(t *testing.T) {
	w, page, _ := galleryWindow(t, theme.Dark, 1)
	last, _ := w.FindButton("Icons")
	if len(page.nav) != len(page.pages) || last.Max.X > 900-galleryPad {
		t.Errorf("the last of %d page buttons ends at %d", len(page.nav), last.Max.X)
	}
}

// Under a dialog the gallery gets no events: Tab stays in the dialog, and the pointer over a page's button
// doesn't light it.
func TestGalleryIsDeadUnderADialog(t *testing.T) {
	w, page, h := galleryWindow(t, theme.Dark, 1)
	press(t, w, "Dialogs")
	x, y := middleOf(t, w, "Buttons")
	press(t, w, "Delete list…")
	if !h.Modal() {
		t.Fatal("no dialog is open")
	}
	for i := 0; i < 12; i++ {
		w.Press(key.NameTab, 0)
		for _, b := range page.nav {
			if b.focused {
				t.Fatalf("after %d Tabs the page button %q under the dialog has the focus", i+1, b.Label)
			}
		}
	}
	w.Move(x, y)
	if page.nav[0].Hovered() || !h.Modal() {
		t.Errorf("under a dialog the page button under the pointer is hovered: %v", page.nav[0].Hovered())
	}
}

// A bar button's label is where TradingView's is: 3 dp, the icon's box of 28 and 4 dp from the left, and
// 8 dp from the right. A large select's is 9 dp from the left in 14 sp, and leaves the chevron its room:
// 2 dp, the icon of 18 and 4 dp.
func TestBarAndLargeSelectLabels(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, scale := range []int{1, 2} {
		bar := &Button{Kind: Bar, Icon: icons.Indicators, Label: "Indicators"}
		text := &Button{Kind: Bar, Label: "BTCUSDT"}
		sel := &Select{Options: []string{"Defaults"}, Kind: Plain, Large: true}
		var sizes [3]image.Point
		w := kittest.New(t, image.Pt(600, 100).Mul(scale), float32(scale), func(gtx layout.Context) {
			gtx.Constraints.Min = image.Point{}
			for i, widget := range []layout.Widget{
				func(gtx layout.Context) layout.Dimensions { return bar.Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions { return text.Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions { return sel.Layout(gtx, th) },
			} {
				at := op.Offset(image.Pt(i*200*scale, 0)).Push(gtx.Ops)
				sizes[i] = widget(gtx).Size
				at.Pop()
			}
		})
		find := func(s string) image.Rectangle {
			r, ok := w.Find(s)
			if !ok {
				t.Fatalf("at %d×: no text %q", scale, s)
			}
			return r
		}
		gtx := free(float32(scale))
		if l := find("Indicators"); l.Min.X != (3+28+4)*scale || l.Max.X != sizes[0].X-8*scale || l.Size() != th.Measure(gtx, "Indicators", Roomy) {
			t.Errorf("at %d× the label of a bar button with an icon is at %v in %v", scale, l, sizes[0])
		}
		if l := find("BTCUSDT"); l.Min.X != (200+8)*scale || l.Max.X != 200*scale+sizes[1].X-8*scale {
			t.Errorf("at %d× the label of a bar button is at %v in %v", scale, l, sizes[1])
		}
		l := find("Defaults")
		if l.Min.X != (400+9)*scale || l.Max.X != 400*scale+sizes[2].X-(2+18+4)*scale || l.Size() != th.Measure(gtx, "Defaults", Roomy) || sizes[2].Y != 34*scale {
			t.Errorf("at %d× the label of a large select is at %v in %v", scale, l, sizes[2])
		}
	}
}
