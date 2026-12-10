package appearance

import (
	"math"
	"runtime"
	"sync"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// personalize is the key whose AppsUseLightTheme value is 0 while apps are in the dark appearance, and 1
// while they are in the light one. The value is missing on a Windows before 10 1607.
const (
	personalize = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	lightValue  = "AppsUseLightTheme"
)

func platform() backend { return backend{read: readDark, watch: watchDark} }

func readDark() (dark, ok bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, personalize, registry.QUERY_VALUE)
	if err != nil {
		return false, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(lightValue)
	if err != nil {
		return false, false
	}
	return v == 0, true
}

// watchDark waits on the key with RegNotifyChangeKeyValue, which signals an event once for each change, and
// reads the value again after each. It sends the value that was read, which may be the one it had: Watch drops
// a repeat.
func watchDark(push func(dark bool)) (stop func()) {
	k, err := registry.OpenKey(registry.CURRENT_USER, personalize, registry.QUERY_VALUE|registry.NOTIFY)
	if err != nil {
		return func() {}
	}
	changed, err := windows.CreateEvent(nil, 0, 0, nil) // releases itself when it is waited on
	if err != nil {
		k.Close()
		return func() {}
	}
	quit, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(changed)
		k.Close()
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		// A notification is tied to the thread that asked for it, which has to stay alive until the key is closed.
		runtime.LockOSThread()
		defer close(done)
		defer windows.CloseHandle(changed)
		defer windows.CloseHandle(quit)
		defer k.Close()
		for {
			if err := windows.RegNotifyChangeKeyValue(windows.Handle(k), false, windows.REG_NOTIFY_CHANGE_LAST_SET, changed, true); err != nil {
				return
			}
			which, err := windows.WaitForMultipleObjects([]windows.Handle{changed, quit}, false, math.MaxUint32)
			if err != nil || which != windows.WAIT_OBJECT_0 {
				return // the quit event, or a wait that failed
			}
			if dark, ok := readDark(); ok {
				push(dark)
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			windows.SetEvent(quit)
			<-done
		})
	}
}
