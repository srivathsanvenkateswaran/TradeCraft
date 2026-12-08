package visible

import "testing"

// A window that isn't known, or isn't watched, is taken to be seen, so that the quotes don't stop.
func TestAnUnknownWindowIsVisible(t *testing.T) {
	if !Visible(0) {
		t.Error("no window is invisible")
	}
	Watch(0)
	if !Visible(0) {
		t.Error("watching no window made it invisible")
	}
}
