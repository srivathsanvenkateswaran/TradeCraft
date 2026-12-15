package visible

import "testing"

// forgetHidden marks view hidden, as its window's occlusion would, and forgets it.
func forgetHidden(t *testing.T, view uintptr) {
	mu.Lock()
	hidden[view], watched[view] = true, true
	mu.Unlock()
	if Visible(view) {
		t.Fatal("a hidden view reads as visible")
	}
	Forget(view)
}
