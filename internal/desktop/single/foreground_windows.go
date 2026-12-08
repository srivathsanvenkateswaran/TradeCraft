package single

import "syscall"

var allowSetForegroundWindow = syscall.NewLazyDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// allowForeground lets process pid bring a window to the foreground, which Windows otherwise allows only to
// the process that has it (or a process it allows). Without it the raised window only flashes in the
// taskbar. A failure is ignored: the window then flashes.
func allowForeground(pid int) {
	if pid > 0 && allowSetForegroundWindow.Find() == nil {
		allowSetForegroundWindow.Call(uintptr(pid))
	}
}
