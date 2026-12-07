package instance

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"tradecraft/internal/filelock"
)

// LockFile is the name of the lock in the data folder. The process that holds it is the only one
// that may write there. The file is empty and stays when the lock is freed. The holder's pid and URL
// are in File, because Windows doesn't let other processes read the locked part of a file.
const LockFile = "tradecraft.lock"

const (
	startWait = 2 * time.Second       // how long Acquire gives a holder to announce itself or to finish
	pollEvery = 50 * time.Millisecond // how often the lock and the record are looked at meanwhile
)

// probeWait is how long an app without the lock gets to answer. Tests shorten it.
var probeWait = 2 * time.Second

// Held is the error of Acquire and TryAcquire when the data folder has a writer.
type Held struct {
	Info  Info // the writer's record
	Known bool // whether Info could be read

	dataDir string
}

func (h *Held) Error() string {
	if !h.Known {
		return "another TradeCraft process is using " + h.dataDir
	}
	return "TradeCraft is already running on this data folder: " + h.Info.URL
}

// Writer is the right to write a data folder.
type Writer struct {
	dataDir string

	mu     sync.Mutex
	unlock func() // nil once released
}

// writers has every Writer that isn't released. Without it, the garbage collector would close the
// lock's file, and so free the lock, once the caller no longer refers to its Writer.
var writers sync.Map // *Writer to struct{}

// Acquire makes this process the writer of dataDir until Release or until the process ends, however
// it ends. It makes the folder if needed. The error is a *Held when the folder has a writer already.
//
// A holder without a record is either an app that is still starting or a tradecraft-cli that will be
// done in a moment. Acquire waits up to two seconds for the record or the lock.
func Acquire(dataDir string) (*Writer, error) {
	deadline := time.Now().Add(startWait)
	for {
		w, err := TryAcquire(dataDir)
		var held *Held
		if !errors.As(err, &held) || held.Known || !time.Now().Before(deadline) {
			return w, err
		}
		time.Sleep(pollEvery)
	}
}

// TryAcquire is Acquire without the wait, for a caller that has its own.
//
// Builds from before the lock only write the record. So when the lock is free but the record's pid is
// alive, TryAcquire asks the record's URL, for up to two seconds. If that is a TradeCraft on this
// folder, or if it doesn't answer in time, the folder has a writer. Otherwise the record was left by a
// crash and its pid has gone to another program.
func TryAcquire(dataDir string) (*Writer, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	unlock, err := filelock.TryLock(filepath.Join(dataDir, LockFile))
	if errors.Is(err, filelock.ErrLocked) {
		info, ok := Holder(dataDir, 0)
		return nil, &Held{Info: info, Known: ok, dataDir: dataDir}
	}
	if err != nil {
		return nil, lockError(dataDir, err)
	}
	if info, ok := Read(dataDir); ok && Alive(info.PID) {
		if serves, err := Serves(context.Background(), info.URL, dataDir, probeWait); serves || err != nil {
			unlock()
			return nil, &Held{Info: info, Known: true, dataDir: dataDir}
		}
	}
	// Left here, a crashed app's record would be Holder's answer until Announce.
	if err := removeFile(Path(dataDir)); err != nil {
		log.Printf("couldn't remove the record of an earlier TradeCraft: %v", err)
	}
	w := &Writer{dataDir: dataDir, unlock: unlock}
	writers.Store(w, struct{}{})
	return w, nil
}

func lockError(dataDir string, err error) error {
	if errors.Is(err, filelock.ErrNoLocks) {
		return fmt.Errorf("the file system of %s has no file locks, which TradeCraft needs to keep two processes from writing there at once. Move the data folder to another disk (%w)", dataDir, err)
	}
	return fmt.Errorf("locking %s: %w", filepath.Join(dataDir, LockFile), err)
}

// Announce records how to reach this process, for the others that find the lock held. It fills in
// info.PID.
func (w *Writer) Announce(info Info) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.unlock == nil {
		return errors.New("this process has given up the data folder")
	}
	info.PID = os.Getpid()
	return Write(w.dataDir, info)
}

// Release removes the record and then frees the lock. A second Release does nothing.
func (w *Writer) Release() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.unlock == nil {
		return
	}
	if err := Remove(w.dataDir, os.Getpid()); err != nil {
		log.Printf("couldn't remove this process's record: %v", err)
	}
	w.unlock()
	w.unlock = nil
	writers.Delete(w)
}

// Holder is the record of the live process that holds dataDir's lock. It waits up to wait for one,
// since a process takes the lock before it knows its port. Holder looks at the record only, not at
// the lock: it is for a caller that has found the lock held.
func Holder(dataDir string, wait time.Duration) (Info, bool) {
	deadline := time.Now().Add(wait)
	for {
		if info, ok := Read(dataDir); ok && Alive(info.PID) {
			return info, true
		}
		left := time.Until(deadline)
		if left <= 0 {
			return Info{}, false
		}
		time.Sleep(min(pollEvery, left))
	}
}
