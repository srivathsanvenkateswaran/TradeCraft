package barstore

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"runtime"
	"syscall"
	"time"
)

// file is what the store does with an open file.
type file interface {
	io.Reader
	io.Writer
	io.Seeker
	io.Closer
	Truncate(size int64) error
	Sync() error
}

// disk is every call that opens or changes a file, so that the tests can stop the store between any two.
type disk interface {
	open(name string) (file, error)   // to read
	create(name string) (file, error) // a new one, the owner's only
	edit(name string) (file, error)   // to append to
	rename(from, to string) error
	remove(name string) error
	removeAll(name string) error
	mkdirAll(name string) error
	syncDir(name string) error
	touch(name string, at time.Time) error
}

type osDisk struct{}

func (osDisk) open(name string) (file, error) { return asFile(os.Open(name)) }
func (osDisk) create(name string) (file, error) {
	return asFile(os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600))
}
func (osDisk) edit(name string) (file, error) { return asFile(os.OpenFile(name, os.O_RDWR, 0)) }

func asFile(f *os.File, err error) (file, error) {
	if err != nil {
		return nil, err // not a file that holds a nil *os.File
	}
	return osFile{f}, nil
}

type osFile struct{ *os.File }

// Sync waits until the disk has the file. Some network and FUSE folders can't and say so, with EINVAL on Linux.
func (f osFile) Sync() error { return ifSyncs(f.File.Sync()) }

func ifSyncs(err error) error {
	if errors.Is(err, errors.ErrUnsupported) || errors.Is(err, syscall.EINVAL) {
		return nil
	}
	return err
}

func (osDisk) rename(from, to string) error {
	return soon(func() error { return os.Rename(from, to) })
}
func (osDisk) remove(name string) error {
	return soon(func() error { return os.Remove(name) })
}
func (osDisk) removeAll(name string) error {
	return soon(func() error { return os.RemoveAll(name) })
}
func (osDisk) mkdirAll(name string) error            { return os.MkdirAll(name, 0o700) }
func (osDisk) touch(name string, at time.Time) error { return os.Chtimes(name, at, at) }

// syncDir waits until the disk has the folder's names. Windows has no such call: NTFS keeps the order of
// renames and deletes in its journal.
func (osDisk) syncDir(name string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(name)
	if err != nil {
		return err
	}
	defer d.Close()
	return ifSyncs(d.Sync())
}

// soon calls fn, on Windows again for a short while when it fails: Windows refuses to rename over or delete a
// file that another process has open (the command line reading a chart, a virus scanner), and most have it
// open for a moment only. This process's own readers are waited for before (see Store.hold).
func soon(fn func() error) error {
	err := fn()
	if runtime.GOOS != "windows" {
		return err
	}
	for end := time.Now().Add(500 * time.Millisecond); err != nil && !errors.Is(err, fs.ErrNotExist) && time.Now().Before(end); err = fn() {
		time.Sleep(25 * time.Millisecond)
	}
	return err
}
