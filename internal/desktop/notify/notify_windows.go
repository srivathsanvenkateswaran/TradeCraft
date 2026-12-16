package notify

import "gioui.org/app"

// osNotifier is Windows' toasts under the app's AppUserModelID (gioui.org/app.ID, which the release build sets),
// when the MSI's Start-menu shortcut is there, else the sound and the in-app toast alone (native.go).
func osNotifier() notifier {
	id := app.ID
	return &nativeWin{id: id, shortcut: hasShortcut, toast: func(title, body string) error { return winToast(id, title, body) }, fallback: noNotifier{}}
}
