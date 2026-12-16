//go:build !darwin && !linux && !js

package notify

// osNotifier on Windows and the rest is none: Windows' toasts come with stage 5's installer.
func osNotifier() notifier { return noNotifier{} }
