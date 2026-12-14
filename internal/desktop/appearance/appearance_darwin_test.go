package appearance

import (
	"os"
	"runtime"
	"testing"
)

// AppKit is used on the main thread, as in the app: the test binary's main goroutine stays on it and runs what
// onMain gives it, while the tests run on their own goroutines. Nothing here changes the system's appearance:
// it sets the test process's own (NSApp.appearance).
func init() { runtime.LockOSThread() }

var mainCalls = make(chan func())

func TestMain(m *testing.M) {
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-mainCalls:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

func onMain(f func()) {
	done := make(chan struct{})
	mainCalls <- func() {
		defer close(done)
		f()
	}
	<-done
}

func TestDarwinReadsTheAppearance(t *testing.T) {
	t.Cleanup(func() { onMain(func() { setTestAppearance(-1) }) })
	for _, dark := range []bool{true, false, true} {
		n := 0
		if dark {
			n = 1
		}
		var got, ok bool
		onMain(func() {
			setTestAppearance(n)
			got, ok = Dark()
		})
		if !ok || got != dark {
			t.Errorf("with NSApp.appearance set to dark=%v, Dark() is %v, %v", dark, got, ok)
		}
	}
}

// The notification's callback reaches the watchers, as the main thread would call it, without anything being
// posted to the system.
func TestDarwinNotificationReachesTheWatcher(t *testing.T) {
	ch := make(chan bool, 4)
	stop := Watch(func(dark bool) { ch <- dark })
	defer stop()
	changed(true)
	changed(false)
	if a, b := <-ch, <-ch; !a || b {
		t.Errorf("got %v then %v", a, b)
	}
}
