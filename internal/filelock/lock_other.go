//go:build !unix && !windows

package filelock

import "os"

// No cross-process lock on this platform; callers still hold their own mutexes.
func lock(f *os.File) error { return nil }

func tryLock(f *os.File) error { return nil }

func noLocks(err error) bool { return false }

func unlockFile(f *os.File) {}
