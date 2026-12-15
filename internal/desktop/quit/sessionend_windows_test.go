package quit

import (
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

var sendMessage = user32.NewProc("SendMessageW")

func send(msg uint32, wParam, lParam uintptr) uintptr {
	r, _, _ := sendMessage.Call(uintptr(sessionWin.hwnd), uintptr(msg), wParam, lParam)
	return r
}

// The session's end asks the app to stop once Windows says that the session ends, not when it asks whether
// it may, and the answer waits until the app has stopped.
func TestTheSessionsEndWaitsForTheStop(t *testing.T) {
	var asked atomic.Int32
	stopped := make(chan struct{})
	if err := OnSessionEnd(func() { asked.Add(1) }, stopped); err != nil {
		t.Fatal(err)
	}
	if !windows.IsWindow(sessionWin.hwnd) || windows.IsWindowVisible(sessionWin.hwnd) {
		t.Fatal("the window isn't there, or shows")
	}
	const closeApp = 1 // ENDSESSION_CLOSEAPP, an installer's
	if r := send(wmQueryEndSession, 0, closeApp); r != 1 || asked.Load() != 0 {
		t.Fatalf("WM_QUERYENDSESSION answers %d and asked %d times, want 1 and 0", r, asked.Load())
	}
	send(wmEndSession, 0, closeApp)
	send(wmClose, 0, 0)
	if asked.Load() != 0 || !windows.IsWindow(sessionWin.hwnd) {
		t.Fatal("a session that goes on, or a close, stopped the app or the window")
	}

	answered := make(chan struct{})
	go func() {
		send(wmEndSession, 1, closeApp)
		close(answered)
	}()
	select {
	case <-answered:
		t.Fatal("WM_ENDSESSION was answered before the app had stopped")
	case <-time.After(300 * time.Millisecond):
	}
	if asked.Load() != 1 {
		t.Fatalf("the app was asked to stop %d times, want once", asked.Load())
	}
	close(stopped)
	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("WM_ENDSESSION isn't answered though the app has stopped")
	}
}

// A stop that hangs doesn't keep Windows waiting past the time it gives.
func TestTheSessionsEndDoesntWaitForever(t *testing.T) {
	if err := OnSessionEnd(func() {}, make(chan struct{})); err != nil {
		t.Fatal(err)
	}
	sessionMu.Lock()
	theSession.limit = 100 * time.Millisecond
	sessionMu.Unlock()
	start := time.Now()
	send(wmEndSession, 1, 0)
	if d := time.Since(start); d < 100*time.Millisecond || d > 3*time.Second {
		t.Errorf("the answer took %v", d)
	}
	if endLimit >= 5*time.Second {
		t.Errorf("endLimit is %v: Windows waits five seconds", endLimit)
	}
}
