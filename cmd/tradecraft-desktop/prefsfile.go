package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// prefsFile is the desktop's shell.PrefsStore: desktop.json in the data folder. The browser's copy of
// TradeCraft never reads it; state.json is what both share.
type prefsFile struct{ dir string }

const prefsName = "desktop.json"

func (f prefsFile) Load() ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(f.dir, prefsName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// KeepBad saves b, a desktop.json that can't be read, as desktop.json.bad-<time>, as the state's store keeps a
// state.json. It is for the owner alone, as desktop.json is: it can hold a proxy password.
func (f prefsFile) KeepBad(b []byte) error {
	for at := time.Now().Unix(); ; at++ {
		name := filepath.Join(f.dir, fmt.Sprintf("%s.bad-%d", prefsName, at))
		w, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		if err == nil {
			err = w.Sync()
		}
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(name)
		}
		return err
	}
}

// Save writes a temp file next to desktop.json and renames it over it, so the file is whole or as it was.
// The file is -rw-------: it can hold a proxy password.
func (f prefsFile) Save(b []byte) error {
	tmp, err := os.CreateTemp(f.dir, prefsName+".tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Chmod(0o600)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(f.dir, prefsName))
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}
