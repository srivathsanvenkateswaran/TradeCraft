package quit

import (
	"testing"

	_ "gioui.org/app" // for its GioAppDelegate
)

// Hook adds applicationShouldTerminate: to Gio's app delegate, which can only be done while the delegate has
// none. A Gio that brings its own must be looked at: it may end the process before the app has stopped.
func TestGiosDelegateHasNoQuitHandler(t *testing.T) {
	switch ownsMethod("GioAppDelegate", "applicationShouldTerminate:") {
	case -1:
		t.Fatal("Gio has no GioAppDelegate: see what its app delegate is now and whether Hook still applies")
	case 1:
		t.Fatal("Gio's GioAppDelegate has an applicationShouldTerminate: of its own, which Hook can't replace")
	}
	if ownsMethod("GioAppDelegate", "applicationDidFinishLaunching:") != 1 {
		t.Error("ownsMethod doesn't find the methods the delegate has")
	}
}

// The hooked delegate method asks Go and holds the quit until the process exits by itself.
func TestTheHookAsksAndHoldsTheQuit(t *testing.T) {
	calls := 0
	mu.Lock()
	asked = func() { calls++ }
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		asked = nil
		mu.Unlock()
	})
	for i := 1; i <= 2; i++ {
		if reply := tryHook(); reply != int(later) {
			t.Fatalf("applicationShouldTerminate: answers %d, want NSTerminateLater (%d)", reply, later)
		}
		if calls != i {
			t.Errorf("after %d quits the hook was called %d times", i, calls)
		}
	}
}
