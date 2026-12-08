//go:build unix

package filelock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestAFileSystemWithoutLocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	for _, c := range []struct {
		err     error
		noLocks bool
	}{{unix.ENOTSUP, true}, {unix.EOPNOTSUPP, true}, {unix.ENOSYS, true}, {unix.ENOLCK, true}, {unix.EIO, false}} {
		_, err := open(path, func(*os.File) error { return c.err })
		if !errors.Is(err, c.err) || errors.Is(err, ErrNoLocks) != c.noLocks {
			t.Errorf("%v: %v", c.err, err)
		}
	}
}
