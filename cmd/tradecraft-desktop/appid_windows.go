package main

import (
	"log"
	"unsafe"

	"gioui.org/app"
	"golang.org/x/sys/windows"
)

var procSetAppID = windows.NewLazySystemDLL("shell32.dll").NewProc("SetCurrentProcessExplicitAppUserModelID")

// setAppID gives the process the AppUserModelID that the MSI's Start-menu shortcut has (gioui.org/app.ID, set by
// the release build), before the first window: Windows then groups its windows with the shortcut and shows its
// toasts as TradeCraft's. A development build has none and sets nothing.
func setAppID() {
	if app.ID == "" {
		return
	}
	id, err := windows.UTF16PtrFromString(app.ID)
	if err != nil {
		return
	}
	if r, _, _ := procSetAppID.Call(uintptr(unsafe.Pointer(id))); int32(r) < 0 {
		log.Printf("couldn't set the AppUserModelID %s: %v", app.ID, windows.Errno(r))
	}
}
