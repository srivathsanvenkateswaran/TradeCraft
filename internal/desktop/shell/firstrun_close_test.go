package shell

import (
	"testing"
	"time"

	"tradecraft/internal/desktop/theme"
)

// waits is a fake's hooks whose Pick and Import wait for the test.
func waits(f *fakeFirstRun, pick, copy chan struct{}, copying chan<- struct{}) FirstRunHooks {
	h := f.hooks()
	p, i := h.Pick, h.Import
	h.Pick = func() (string, error) { <-pick; return p() }
	h.Import = func(dir string) (FirstRunImport, error) {
		copying <- struct{}{}
		<-copy
		return i(dir)
	}
	return h
}

// The first-run window closed, or the app quit, while an import copies: the process waits for the copy rather
// than ending half way, and a copy that ended opens the app.
func TestClosingDuringAnImportWaitsForIt(t *testing.T) {
	f := &fakeFirstRun{picked: "/Users/me/TradeCraft", result: FirstRunImport{From: "/Users/me/TradeCraft"}}
	fw := openFirstRun(t, f, theme.Dark, 1)
	pick, copy, copying := make(chan struct{}), make(chan struct{}), make(chan struct{}, 1)
	fw.f.hooks = waits(f, pick, copy, copying)
	press(t, fw.w, "Import from an earlier TradeCraft folder…")
	close(pick)
	<-copying
	waited := make(chan bool, 1)
	go func() { waited <- fw.f.Wait() }()
	select {
	case <-waited:
		t.Fatal("Wait returned while the import copied")
	case <-time.After(100 * time.Millisecond):
	}
	close(copy)
	select {
	case imported := <-waited:
		if !imported {
			t.Error("an import that ended doesn't open the app")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Wait never returned")
	}
}

// Closed while the folder's dialog shows: nothing is waited for, and nothing is imported afterwards.
func TestNoImportStartsOnceClosed(t *testing.T) {
	f := &fakeFirstRun{picked: "/Users/me/TradeCraft"}
	fw := openFirstRun(t, f, theme.Dark, 1)
	pick, copy, copying := make(chan struct{}), make(chan struct{}), make(chan struct{}, 1)
	close(copy)
	fw.f.hooks = waits(f, pick, copy, copying)
	press(t, fw.w, "Import from an earlier TradeCraft folder…")
	done := make(chan struct{})
	go func() { fw.f.WaitCopy(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("WaitCopy waited for a dialog")
	}
	close(pick)
	select {
	case <-copying:
		t.Error("an import started after the window closed")
	case <-time.After(200 * time.Millisecond):
	}
}

// None of the earlier folder's keys could be read: the screen says so, rather than ending as if all came along.
func TestUnreadKeysAreSaid(t *testing.T) {
	f := &fakeFirstRun{picked: "/Users/me/TradeCraft", result: FirstRunImport{From: "/Users/me/TradeCraft", KeysUnread: true}}
	fw := openFirstRun(t, f, theme.Dark, 1)
	press(t, fw.w, "Import from an earlier TradeCraft folder…")
	fw.settle(t, f)
	if fw.done {
		t.Fatal("the screen went without saying the keys couldn't be read")
	}
	if _, ok := fw.w.Find(firstRunNoKeys); !ok {
		t.Errorf("the screen doesn't say %q", firstRunNoKeys)
	}
	press(t, fw.w, "Continue")
	fw.w.Frame()
	if !fw.done || !fw.f.Imported() {
		t.Errorf("after Continue: done %v, imported %v", fw.done, fw.f.Imported())
	}
}
