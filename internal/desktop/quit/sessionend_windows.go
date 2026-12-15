package quit

import (
	"log"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows ends a program from outside with two messages to its windows: WM_QUERYENDSESSION asks whether it
// may, and WM_ENDSESSION tells it that the session ends (a logout, a shutdown). An installer that replaces
// the program's files sends the same two through the Restart Manager, with ENDSESSION_CLOSEAPP. Gio
// v0.10.3 answers neither: the system's default agrees to both and nothing is stopped, so that a logout
// ends the process in the middle of whatever it does, and an installer waits for a program that stays.
//
// Windows may end the process as soon as all its windows have answered WM_ENDSESSION. So one of them has to
// hold its answer until the app has stopped, and it can't be one of Gio's: the stop needs their threads.
// OnSessionEnd makes a window of its own for it, never shown, on a thread of its own.

const (
	wmClose           = 0x0010
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
)

// endLimit is how long the answer to WM_ENDSESSION waits for the stop. Windows gives a window five seconds
// for it before it calls the program hung and ends it.
const endLimit = 4500 * time.Millisecond

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
)

type wndClassEx struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background windows.Handle
	MenuName, ClassName                *uint16
	IconSm                             windows.Handle
}

type message struct {
	Hwnd           windows.HWND
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}

// session is what the window does at the session's end.
type session struct {
	ask     func()
	stopped <-chan struct{}
	limit   time.Duration
}

var (
	sessionMu  sync.Mutex
	theSession session
	sessionWin struct {
		once sync.Once
		hwnd windows.HWND
		err  error
	}
)

// OnSessionEnd has ask called when Windows ends the session or an installer asks the app to close, and
// holds the answer until stopped is closed or endLimit has passed. ask is called on a thread of this
// package's own and must not block: it starts the stop, asks the user nothing and leaves the process to
// exit by itself. A later call replaces both.
func OnSessionEnd(ask func(), stopped <-chan struct{}) error {
	sessionMu.Lock()
	theSession = session{ask, stopped, endLimit}
	sessionMu.Unlock()
	sessionWin.once.Do(func() {
		made := make(chan struct{})
		go func() {
			runtime.LockOSThread() // a window's messages come to the thread that made it
			sessionWin.hwnd, sessionWin.err = newSessionWindow()
			close(made)
			if sessionWin.err != nil {
				return
			}
			var m message
			for {
				// 0 is WM_QUIT and -1 an error; neither comes to this thread.
				if r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
					return
				}
				procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
			}
		}()
		<-made
	})
	return sessionWin.err
}

// newSessionWindow makes the window: top-level, since Windows tells only those, and not visible.
func newSessionWindow() (windows.HWND, error) {
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &instance); err != nil {
		return 0, err
	}
	class, err := windows.UTF16PtrFromString("TradeCraftSessionEnd")
	if err != nil {
		return 0, err
	}
	title, err := windows.UTF16PtrFromString("TradeCraft")
	if err != nil {
		return 0, err
	}
	wc := wndClassEx{WndProc: syscall.NewCallback(sessionProc), Instance: instance, ClassName: class}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return 0, err
	}
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)), 0, 0, 0, 0, 0, 0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		return 0, err
	}
	return windows.HWND(hwnd), nil
}

func sessionProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch uint32(msg) {
	case wmQueryEndSession:
		return 1 // yes: nothing is lost by it, and another program may still say no
	case wmEndSession:
		if wParam != 0 { // 0: a program said no, and the session goes on
			endSession()
		}
		return 0
	case wmClose:
		return 0 // it is for the windows a person sees, which may ask first
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func endSession() {
	sessionMu.Lock()
	s := theSession
	sessionMu.Unlock()
	if s.ask == nil {
		return
	}
	s.ask()
	select {
	case <-s.stopped:
	case <-time.After(s.limit):
		log.Printf("the session ends and TradeCraft hasn't stopped within %v; its last changes may not be saved", s.limit)
	}
}
