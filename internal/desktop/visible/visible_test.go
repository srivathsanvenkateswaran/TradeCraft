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

// A view that is forgotten is seen again: a later window at its address doesn't inherit its state.
func TestAForgottenViewIsVisible(t *testing.T) {
	forgetHidden(t, 0x1234)
	if !Visible(0x1234) {
		t.Error("a forgotten view is still hidden")
	}
}
