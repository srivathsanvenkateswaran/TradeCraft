// Package filelock takes an exclusive lock on a file that other processes respect: flock on Unix,
// LockFileEx on Windows. tradecraft-cli holds one around each read-change-write of
// data/alerts.json, so CLI and MCP processes running at once don't drop each other's alerts.
// internal/instance holds one for as long as a process may write the data folder.
package filelock

import (
	"errors"
	"fmt"
	"os"
)

// ErrLocked is TryLock's error when the lock is held.
var ErrLocked = errors.New("filelock: another process holds the lock")

// ErrNoLocks is the error of Lock and TryLock on a file system without locks, as some network drives
// are.
var ErrNoLocks = errors.New("filelock: the file system has no file locks")

// Lock creates path if needed and waits until this process holds an exclusive lock on it. The
// returned func releases it. Two Locks on the same path exclude each other within one process too.
func Lock(path string) (unlock func(), err error) { return open(path, lock) }

// TryLock is Lock without the wait: when the lock is held, by this process or another, it returns
// ErrLocked at once.
func TryLock(path string) (unlock func(), err error) { return open(path, tryLock) }

func open(path string, lock func(*os.File) error) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := lock(f); err != nil {
		f.Close()
		if noLocks(err) {
			err = fmt.Errorf("%w: %w", ErrNoLocks, err)
		}
		return nil, err
	}
	return func() {
		unlockFile(f)
		f.Close()
	}, nil
}
