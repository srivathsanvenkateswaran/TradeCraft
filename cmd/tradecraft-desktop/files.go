package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tradecraft/internal/desktop/shell"
)

// deskFiles is the desktop's shell.Files: a file is chosen in the system's dialog (gioui.org/x/explorer,
// the desktop design's choice), and a save goes to the Downloads folder of the user's home, as TradingView
// Desktop's downloads do (P), under a name that takes no other file's place.
type deskFiles struct{ d *desktop }

// files is the process's one Files, for every shell.
func (d *desktop) files() shell.Files {
	d.filesOnce.Do(func() { d.filesOf = &deskFiles{d} })
	return d.filesOf
}

// chooser is a window that can show the system's file dialog.
type chooser interface {
	ChooseFile(exts ...string) (io.ReadCloser, error)
}

// Open is the file the user chooses in the dialog of the window that has the keyboard. It waits for the
// dialog, so the shell calls it on a goroutine of its own.
func (f *deskFiles) Open(ctx context.Context, exts []string) (string, []byte, error) {
	var c chooser
	if f.d != nil {
		if w := f.d.focused(); w != nil {
			c, _ = w.h.(chooser)
		}
	}
	if c == nil {
		return "", nil, errors.New("no window is open to choose a file in")
	}
	r, err := c.ChooseFile(exts...)
	if err != nil {
		return "", nil, err
	}
	defer r.Close()
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return "", nil, err
	}
	name := ""
	if named, ok := r.(interface{ Name() string }); ok {
		name = filepath.Base(named.Name())
	}
	return name, data, nil
}

// Save writes data to the Downloads folder under name, or under "name (1).ext" and so on when that is
// taken, and returns the file's path.
func (f *deskFiles) Save(_ context.Context, name string, data []byte) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// The name alone: a path in it doesn't leave the folder.
	name = filepath.Base(filepath.FromSlash(strings.ReplaceAll(name, "\\", "/")))
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = "download"
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 0; i < 10000; i++ {
		try := name
		if i > 0 {
			try = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		path := filepath.Join(dir, try)
		// O_EXCL: the name is taken by whoever makes the file first.
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = file.Write(data)
		if cerr := file.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(path)
			return "", err
		}
		return path, nil
	}
	return "", errors.New("the Downloads folder has too many files of that name")
}
