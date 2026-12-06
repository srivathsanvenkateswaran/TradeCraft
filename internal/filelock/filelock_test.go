package filelock

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Lock excludes a second holder until the first releases (flock locks belong to the open file, so
// this works within one process as well as across processes).
func TestLockExcludes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	unlock, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	released := false
	done := make(chan struct{})
	go func() {
		u2, err := Lock(path)
		if err != nil {
			t.Error(err)
		}
		mu.Lock()
		if !released {
			t.Error("second Lock returned while the first was held")
		}
		mu.Unlock()
		u2()
		close(done)
	}()
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	released = true
	mu.Unlock()
	unlock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("second Lock never got the lock")
	}
}
