package instance

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/url"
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
	startWait = 2 * time.Second        // how long Acquire gives a holder to announce itself or to finish
	pollEvery = 50 * time.Millisecond  // how often the lock and the record are looked at meanwhile
	dialWait  = 500 * time.Millisecond // how long a holder gets to accept a connection
)

// Tests shorten these.
var (
	probeWait = 2 * time.Second // how long an app without the lock gets to answer
	stopWait  = 4 * time.Second // how long Acquire waits for an app that has closed its port. cmd/tradecraft stops in two
)

// Held is the error of Acquire and TryAcquire when the data folder has a writer.
type Held struct {
	Info   Info // the writer's record
	Known  bool // whether Info could be read
	Locked bool // false for an app from before the lock, which only has the record

	silent  bool // nobody answers at Info.URL
	dataDir string
}

func (h *Held) Error() string {
	switch {
	case !h.Known:
		return "another TradeCraft process is using " + h.dataDir
	case !h.Locked && h.silent:
		return fmt.Sprintf("an earlier version of TradeCraft seems to be using %s. It is not answering at %s (pid %d)", h.dataDir, h.Info.URL, h.Info.PID)
	case !h.Locked:
		return fmt.Sprintf("an earlier version of TradeCraft is already running on this data folder: %s (pid %d). Stop it and start this one again", h.Info.PageURL(), h.Info.PID)
	case h.silent:
		return fmt.Sprintf("another TradeCraft process is using %s. It is stopping or not answering at %s (pid %d)", h.dataDir, h.Info.URL, h.Info.PID)
	}
	return "TradeCraft is already running on this data folder: " + h.Info.PageURL()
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
// A holder that accepts connections is running, and Acquire returns at once. One that doesn't is
// stopping: an app closes its port before it finishes its requests and saves. A holder without a record is
// either an app that is still starting or a tradecraft-cli that will be done in a moment. Acquire waits
// for both, up to stopWait and startWait.
func Acquire(dataDir string) (*Writer, error) {
	start, wait := time.Now(), startWait
	for {
		w, err := TryAcquire(dataDir)
		var held *Held
		if err == nil {
			noteShared(dataDir) // not in TryAcquire, which tradecraft-cli calls for each change
		}
		if !errors.As(err, &held) || held.Known && !held.Locked {
			return w, err
		}
		if held.Known {
			if listens(held.Info.URL) {
				return nil, held
			}
			held.silent, wait = true, stopWait
		}
		if time.Since(start) >= wait {
			return nil, held
		}
		time.Sleep(pollEvery)
	}
}

// listens reports whether something accepts connections at the URL's host and port.
func listens(base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	conn, err := net.DialTimeout("tcp", u.Host, dialWait)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// TryAcquire is Acquire without the wait, for a caller that has its own.
//
// Builds from before the lock only write the record. So when the lock is free but the record's pid is
// alive, TryAcquire asks the record's URL, for up to two seconds. If that is a TradeCraft on this
// folder, or if it doesn't answer in time, the folder has a writer. Otherwise the record was left by a
// crash and its pid has gone to another program.
func TryAcquire(dataDir string) (*Writer, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, folderError(dataDir, err)
	}
	unlock, err := filelock.TryLock(filepath.Join(dataDir, LockFile))
	if errors.Is(err, filelock.ErrLocked) {
		info, ok := Holder(dataDir)
		return nil, &Held{Info: info, Known: ok, Locked: true, dataDir: dataDir}
	}
	if err != nil {
		return nil, folderError(dataDir, err)
	}
	if info, ok := Read(dataDir); ok && Alive(info.PID) {
		if serves, err := Serves(context.Background(), info.URL, dataDir, probeWait); serves || err != nil {
			unlock()
			return nil, &Held{Info: info, Known: true, silent: !serves, dataDir: dataDir}
		}
	}
	// Left here, a crashed app's record would be Holder's answer until Announce.
	if err := removeFile(Path(dataDir)); err != nil {
		log.Printf("couldn't remove the record of an earlier TradeCraft: %v", err)
	}
	makePrivate(dataDir)
	w := &Writer{dataDir: dataDir, unlock: unlock}
	writers.Store(w, struct{}{})
	return w, nil
}

// folderError says why the folder or the lock in it couldn't be made. It names the folder, so the path
// in the system's error is left out when it says nothing more.
func folderError(dataDir string, err error) error {
	const text = "TradeCraft can't use its data folder"
	if errors.Is(err, filelock.ErrNoLocks) {
		return fmt.Errorf("%s %s: its file system has no file locks, which TradeCraft needs to keep two processes from writing there at once. Move the data folder to another disk (%w)", text, dataDir, err)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) && (pe.Path == dataDir || pe.Path == filepath.Join(dataDir, LockFile)) {
		err = pe.Err
	}
	return fmt.Errorf("%s %s: %w", text, dataDir, err)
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

// Holds is whether this process holds dataDir's lock now, through any Writer.
func Holds(dataDir string) bool {
	held := false
	writers.Range(func(k, _ any) bool {
		w := k.(*Writer)
		held = w.dataDir == dataDir && w.Held()
		return !held
	})
	return held
}

// Held is whether w still holds the folder's lock: false once released, and for no writer.
func (w *Writer) Held() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.unlock != nil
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

// Holder is the record of the live process that holds dataDir's lock. There is none while that process
// starts, since it takes the lock before it knows its port. Holder looks at the record only, not at the
// lock: it is for a caller that has found the lock held.
func Holder(dataDir string) (Info, bool) {
	if info, ok := Read(dataDir); ok && Alive(info.PID) {
		return info, true
	}
	return Info{}, false
}
