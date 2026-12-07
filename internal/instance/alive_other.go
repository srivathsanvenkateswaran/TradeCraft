//go:build !unix && !windows

package instance

// Alive can't tell on this platform; the caller's health check decides.
func Alive(pid int) bool { return pid > 0 }

// refused can't tell on this platform. It says yes, so that a crashed app's record gets removed.
func refused(err error) bool { return true }
