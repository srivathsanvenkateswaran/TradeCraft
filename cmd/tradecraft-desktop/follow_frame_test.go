package main

import (
	"image"
	"sync"
	"testing"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/shell"
)

// Picking Color theme ▸ System runs in a frame, on the goroutine that Gio's main thread waits for. Reading the
// system's appearance there can wait for that thread (macOS), or for a D-Bus answer of up to two seconds
// (Linux), so the frame must not wait for it. A read that blocks until the test lets it go stands in for both.
func TestPickingSystemNeverWaitsForTheSystemInAFrame(t *testing.T) {
	sys := useFakeAppearance(t, false)
	release := make(chan struct{})
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	t.Cleanup(free)
	systemDark = func() (bool, bool) {
		<-release
		sys.mu.Lock()
		defer sys.mu.Unlock()
		return sys.dark, true
	}
	d, err := launch(tempHome(t), 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	defer free() // before d.close, which stops the watch
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
	w.Frame()

	d.shell.Do(shell.CmdThemeSystem)
	framed := make(chan struct{})
	go func() {
		w.Frame() // the pick runs in this frame
		w.Frame()
		close(framed)
	}()
	select {
	case <-framed:
	case <-time.After(2 * time.Second):
		t.Fatal("the frame that picked System waited for the system's appearance")
	}
	if !d.shell.Checked(shell.CmdThemeSystem) {
		t.Error("System isn't checked after the pick")
	}
	if !d.shell.Dark() {
		t.Error("the window isn't in the state's theme while the appearance is being read")
	}

	// The read comes back: the appearance is shown at the next frame, and the watch's later changes still win.
	free()
	deadline := time.Now().Add(2 * time.Second)
	for d.shell.Dark() && time.Now().Before(deadline) {
		w.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if d.shell.Dark() {
		t.Error("the system is light and the window stayed dark after the read ended")
	}
}

// A read that comes back after the watch has told a newer appearance is dropped, and so is one that comes back
// after System was turned off.
func TestAnOvertakenFirstReadIsDropped(t *testing.T) {
	sys := useFakeAppearance(t, false)
	release := make(chan struct{})
	systemDark = func() (bool, bool) { <-release; return false, true } // an old answer: light
	d, err := launch(tempHome(t), 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
	d.follow.set(true)
	sys.change(true) // the watch says dark while the first read is still out
	close(release)
	time.Sleep(50 * time.Millisecond)
	if !themeNow(w, d.shell) {
		t.Error("the old read's light replaced the watch's dark")
	}
	d.follow.set(false)
	d.follow.set(true)
	sys.change(true)
	if !themeNow(w, d.shell) {
		t.Error("not dark after restarting")
	}
}
