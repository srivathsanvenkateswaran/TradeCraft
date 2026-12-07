package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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

// Save writes a temp file next to desktop.json and renames it over it, so the file is whole or as it was.
// The file is -rw-r--r--, as state.json is; os.CreateTemp makes it for the owner alone.
func (f prefsFile) Save(b []byte) error {
	tmp, err := os.CreateTemp(f.dir, prefsName+".tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Chmod(0o644)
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
