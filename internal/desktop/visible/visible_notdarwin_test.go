//go:build !darwin

package visible

import "testing"

// forgetHidden forgets view: nothing is kept of it here.
func forgetHidden(t *testing.T, view uintptr) { Forget(view) }
