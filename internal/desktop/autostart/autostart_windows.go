package autostart

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// runKeyPath is the key of the programs that start when the current user logs in.
const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// runKey is the Run key as this package uses it. Tests give a fake registry; the real one is the current
// user's.
type runKey interface {
	Get(name string) (value string, ok bool, err error)
	Set(name, value string) error
	Delete(name string) error
}

// openRunKey opens the key. Tests replace it.
var openRunKey = func() (runKey, func(), error) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil, nil, err
	}
	return realKey{k}, func() { k.Close() }, nil
}

type realKey struct{ k registry.Key }

func (r realKey) Get(name string) (string, bool, error) {
	v, _, err := r.k.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}
	return v, err == nil, err
}

func (r realKey) Set(name, value string) error { return r.k.SetStringValue(name, value) }

func (r realKey) Delete(name string) error {
	if err := r.k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func enabled(exe string) (bool, error) {
	k, done, err := openRunKey()
	if err != nil {
		return false, err
	}
	defer done()
	v, ok, err := k.Get(Name)
	if err != nil || !ok {
		return false, err
	}
	// Windows paths don't tell Program Files from program files.
	return strings.EqualFold(runExe(v), exe), nil
}

func add(exe string) error {
	k, done, err := openRunKey()
	if err != nil {
		return err
	}
	defer done()
	return k.Set(Name, runValue(exe))
}

func remove() error {
	k, done, err := openRunKey()
	if err != nil {
		return err
	}
	defer done()
	return k.Delete(Name)
}
