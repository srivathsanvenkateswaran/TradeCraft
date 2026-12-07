//go:build unix

package instance

import (
	"errors"

	"golang.org/x/sys/unix"
)

// Alive reports whether a process with this pid exists.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := unix.Kill(pid, 0)
	return err == nil || err == unix.EPERM
}

// refused reports whether err says that nothing listens at the address.
func refused(err error) bool { return errors.Is(err, unix.ECONNREFUSED) }
