package quit

import "testing"

// The hooked delegate method asks Go and holds the quit until the process exits by itself.
func TestTheHookAsksAndHoldsTheQuit(t *testing.T) {
	calls := 0
	mu.Lock()
	asked = func() { calls++ }
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		asked = nil
		mu.Unlock()
	})
	for i := 1; i <= 2; i++ {
		if reply := tryHook(); reply != int(later) {
			t.Fatalf("applicationShouldTerminate: answers %d, want NSTerminateLater (%d)", reply, later)
		}
		if calls != i {
			t.Errorf("after %d quits the hook was called %d times", i, calls)
		}
	}
}
