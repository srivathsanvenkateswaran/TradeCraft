package autostart

import "testing"

// An AppImage registers the image file ($APPIMAGE, which cmd/tradecraft-desktop's executable gives), not the
// binary inside its mount: the autostart file's Exec is that path.
func TestAppImageStartsItself(t *testing.T) {
	h := newHarness(t)
	const image = "/home/u/Apps/tradecraft.AppImage"
	if err := Set(true, image); err != nil {
		t.Fatal(err)
	}
	b, ok := h.entry()
	if !ok {
		t.Fatal("no autostart file")
	}
	if got, ok := desktopExec(b); !ok || got != image {
		t.Errorf("Exec is %q (%v), want %s", got, ok, image)
	}
	if on, _ := Enabled(image); !on {
		t.Error("the image reads as off")
	}
}
