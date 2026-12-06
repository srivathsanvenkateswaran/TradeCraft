//go:build !unix && !windows

package instance

// Alive can't tell on this platform; the caller's health check decides.
func Alive(pid int) bool { return pid > 0 }
