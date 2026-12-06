// Package filelock takes an exclusive lock on a file that other processes respect: flock on Unix,
// LockFileEx on Windows. tradecraft-cli holds one around each read-change-write of
// data/alerts.json, so CLI and MCP processes running at once don't drop each other's alerts.
package filelock

import "os"

// Lock creates path if needed and waits until this process holds an exclusive lock on it. The
// returned func releases it. Two Locks on the same path exclude each other within one process too.
func Lock(path string) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := lock(f); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		unlockFile(f)
		f.Close()
	}, nil
}
