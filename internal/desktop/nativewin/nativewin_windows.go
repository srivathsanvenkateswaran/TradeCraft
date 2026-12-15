package nativewin

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"gioui.org/app"
	"golang.org/x/sys/windows"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procGetDpiForSystem     = user32.NewProc("GetDpiForSystem")
	procSetWindowTextW      = user32.NewProc("SetWindowTextW")
	procShowWindowAsync     = user32.NewProc("ShowWindowAsync")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procIsIconic            = user32.NewProc("IsIconic")
	procSetThreadDpiContext = user32.NewProc("SetThreadDpiAwarenessContext")
)

type rect struct{ Left, Top, Right, Bottom int32 }

type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

const (
	monitorPrimary = 1
	swpNoZOrder    = 0x0004
	swpNoActivate  = 0x0010
	// swpAsync posts the request when the window belongs to another thread, instead of waiting for it: the
	// window's thread waits for the goroutine that calls SetFrame while that handles a view event or a frame.
	swpAsync = 0x4000
)

// perMonitorV2 is DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2.
const perMonitorV2 = ^uintptr(3) // -4

// aware runs fn on a thread that is per-monitor DPI aware, as Gio's window threads are, and puts the thread
// back as it was. A goroutine's thread is unaware otherwise, and Windows then gives it frames, monitors and
// a DPI scaled to 96: not the space the pointer and the windows are in. Every call here that reads or sets
// a place goes through it, so that frames, monitor rectangles and the pointer share physical pixels.
func aware(fn func()) {
	if procSetThreadDpiContext.Find() != nil { // before Windows 10 1607
		fn()
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old, _, _ := procSetThreadDpiContext.Call(perMonitorV2)
	fn()
	if old != 0 {
		procSetThreadDpiContext.Call(old)
	}
}

func options() []app.Option { return []app.Option{app.Decorated(false)} }

func hwndOf(v app.ViewEvent) uintptr {
	if e, ok := v.(app.Win32ViewEvent); ok {
		return e.HWND
	}
	return 0
}

// Install gives the room of the strip's own minimise, maximise and close buttons. The window has no system
// frame (Options); Gio answers the system's hit test with the title bar wherever the strip asks for a
// window move, which gives Aero snap and the double click that maximises.
func Install(v app.ViewEvent) Insets {
	if hwndOf(v) == 0 {
		return Insets{}
	}
	return Insets{Right: 3 * CaptionWidth, Captions: true}
}

// Frame is the window's frame on the virtual screen, in physical pixels. A minimised window has none: its
// rectangle is then the icon's, far off screen, and Gio reports it as windowed all the same.
func Frame(v app.ViewEvent) (Rect, bool) {
	h := hwndOf(v)
	if h == 0 {
		return Rect{}, false
	}
	if iconic, _, _ := procIsIconic.Call(h); iconic != 0 {
		return Rect{}, false
	}
	var r rect
	var ok uintptr
	aware(func() { ok, _, _ = procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r))) })
	if ok == 0 {
		return Rect{}, false
	}
	out := Rect{int(r.Left), int(r.Top), int(r.Right - r.Left), int(r.Bottom - r.Top)}
	return out, !out.Empty()
}

// SetFrame asks for the window to be put at r. It doesn't wait for the window's thread.
func SetFrame(v app.ViewEvent, r Rect) bool {
	h := hwndOf(v)
	if h == 0 || r.Empty() {
		return false
	}
	var ok uintptr
	aware(func() {
		ok, _, _ = procSetWindowPos.Call(h, 0, uintptr(int32(r.X)), uintptr(int32(r.Y)), uintptr(int32(r.W)), uintptr(int32(r.H)), swpNoZOrder|swpNoActivate|swpAsync)
	})
	return ok != 0
}

var (
	enumMu   sync.Mutex
	enumOut  []Rect
	enumProc = syscall.NewCallback(func(monitor, _, _, _ uintptr) uintptr {
		mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
		if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			m := mi.Monitor
			d := Rect{int(m.Left), int(m.Top), int(m.Right - m.Left), int(m.Bottom - m.Top)}
			if mi.Flags&monitorPrimary != 0 {
				enumOut = append([]Rect{d}, enumOut...)
			} else {
				enumOut = append(enumOut, d)
			}
		}
		return 1
	})
)

// Displays is the monitors' frames on the virtual screen, the primary one first.
func Displays() []Rect {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumOut = nil
	aware(func() { procEnumDisplayMonitors.Call(0, 0, enumProc, 0) })
	return append([]Rect(nil), enumOut...)
}

// Forget does nothing: nothing is kept of a window here.
func Forget(app.ViewEvent) {}

// OnReopen does nothing: there is no Dock.
func OnReopen(func()) bool { return false }

// PxPerDp is how many pixels a dp is on the system's scale: a frame is in pixels, and a window is made
// with a size in dp. A window on a monitor with another scale gets its exact frame from SetFrame after.
func PxPerDp() float32 {
	if procGetDpiForSystem.Find() != nil { // before Windows 10 1607
		return 1
	}
	var dpi uintptr
	aware(func() { dpi, _, _ = procGetDpiForSystem.Call() })
	if dpi == 0 {
		return 1
	}
	return float32(dpi) / 96
}

// DisplayAsleep is false: only a Mac's sleeping display is known to keep Gio from making a window.
func DisplayAsleep() bool { return false }

// titles is, for each window, the title it is to get next and whether a goroutine is giving it its titles.
var titles = struct {
	mu      sync.Mutex
	next    map[uintptr]*uint16
	running map[uintptr]bool
}{next: map[uintptr]*uint16{}, running: map[uintptr]bool{}}

// SetTitle gives the window its title with SetWindowTextW, which sends the window's thread a message and
// waits for it. So it isn't called here: the window's thread waits for the window's goroutine while that
// handles a frame. One goroutine per window gives it the latest title asked for, so that titles arrive in
// order and a title that was overtaken is skipped. Gio's Window.Option(app.Title) isn't used: it configures
// the whole window, shows it again and takes the focus.
func SetTitle(v app.ViewEvent, title string) bool {
	h := hwndOf(v)
	if h == 0 {
		return false
	}
	p, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	titles.mu.Lock()
	titles.next[h] = p
	start := !titles.running[h]
	titles.running[h] = true
	titles.mu.Unlock()
	if start {
		go func() {
			for {
				titles.mu.Lock()
				p := titles.next[h]
				delete(titles.next, h)
				if p == nil {
					delete(titles.running, h)
					titles.mu.Unlock()
					return
				}
				titles.mu.Unlock()
				procSetWindowTextW.Call(h, uintptr(unsafe.Pointer(p)))
				runtime.KeepAlive(p) // the text is read during the call
			}
		}()
	}
	return true
}

// Front brings the window in front, restored when it is minimised. Neither call waits for the window's
// thread: ShowWindowAsync posts, and SetForegroundWindow runs on a goroutine of its own.
func Front(v app.ViewEvent) bool {
	h := hwndOf(v)
	if h == 0 {
		return false
	}
	const swRestore = 9
	go func() {
		if iconic, _, _ := procIsIconic.Call(h); iconic != 0 {
			procShowWindowAsync.Call(h, swRestore)
		}
		procSetForegroundWindow.Call(h)
	}()
	return true
}

// Minimized is whether the window is minimised.
func Minimized(v app.ViewEvent) bool {
	h := hwndOf(v)
	if h == 0 {
		return false
	}
	iconic, _, _ := procIsIconic.Call(h)
	return iconic != 0
}
