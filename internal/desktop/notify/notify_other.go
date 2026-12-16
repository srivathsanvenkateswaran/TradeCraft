//go:build !darwin && !linux && !windows && !js

package notify

// osNotifier on the other systems is none: a notification is its sound alone.
func osNotifier() notifier { return noNotifier{} }
