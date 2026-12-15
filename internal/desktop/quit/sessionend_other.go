//go:build !windows

package quit

// OnSessionEnd does nothing here: on a Mac a logout comes through Hook, and elsewhere through SIGTERM.
func OnSessionEnd(ask func(), stopped <-chan struct{}) error { return nil }
