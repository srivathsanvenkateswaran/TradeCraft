package notify

// osNotifier is the notification centre from a bundle, else osascript (native.go).
func osNotifier() notifier {
	return &nativeMac{inBundle: bundled, authorize: authorize, post: post, fallback: macNotifier{run: runProgram}}
}
