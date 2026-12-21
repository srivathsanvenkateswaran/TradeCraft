// Package instance is the running-app file: cmd/tradecraft writes tradecraft-app.json into its data
// folder when it starts (its pid, port and URL) and removes it when it stops. tradecraft-cli reads it
// to find an app that is using the same data folder, and sends alert changes to that app instead of
// writing data/alerts.json under it. A file left behind by a crash is stale: its pid is gone, or the
// URL doesn't answer as a TradeCraft app on that data folder.
//
// It is also the lock that lets one process at a time write a data folder: see Acquire.
package instance

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// File is the running-app file's name in the data folder.
const File = "tradecraft-app.json"

// Info is what the running app records about itself.
type Info struct {
	PID     int    `json:"pid"`
	Port    int    `json:"port"`
	URL     string `json:"url"`
	DataDir string `json:"dataDir"`
	Version string `json:"version,omitempty"`
	Started string `json:"started,omitempty"`
	// App is whether the server sends / to the page at /app, which it does when it was built with the page's
	// program. A record without it (a server from before, or one built without the program) is opened at /.
	App bool `json:"app,omitempty"`
}

// PageURL is URL for a browser: with localhost for 127.0.0.1. A browser keeps the sizes of the page's
// panels for each of the two apart, so everything that opens the page or names it uses this one. URL is
// for programs, since localhost can also be ::1, where the app doesn't listen.
func (i Info) PageURL() string {
	if rest, ok := strings.CutPrefix(i.URL, "http://127.0.0.1:"); ok {
		return "http://localhost:" + rest
	}
	return i.URL
}

// AppURL is the address a person opens: the page at /app on PageURL when the server has it (App), else
// PageURL, where the classic page is. URL and PageURL stay the server's base, which programs add /api/... to.
func (i Info) AppURL() string {
	if i.App {
		return i.PageURL() + "/app"
	}
	return i.PageURL()
}

// Path is the running-app file in dataDir.
func Path(dataDir string) string { return filepath.Join(dataDir, File) }

// Write records info in dataDir, through a temp file. The record is its owner's only: tradecraft keys sends keys to
// the address in it.
func Write(dataDir string, info Info) error {
	b, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	file := Path(dataDir)
	tmp := fmt.Sprintf("%s.%d.tmp", file, os.Getpid())
	os.Remove(tmp) // a crash may have left one, with its own mode
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		os.Remove(tmp)
		if err := os.WriteFile(file, b, 0o600); err != nil {
			return err
		}
		return os.Chmod(file, 0o600)
	}
	return nil
}

// Read returns the info in dataDir, if there is a readable file.
func Read(dataDir string) (Info, bool) {
	var info Info
	b, err := os.ReadFile(Path(dataDir))
	if err != nil || json.Unmarshal(b, &info) != nil {
		return Info{}, false
	}
	return info, true
}

// Remove deletes the file when it is still pid's (a second app on the same folder may have
// replaced it).
func Remove(dataDir string, pid int) error {
	if info, ok := Read(dataDir); ok && info.PID == pid {
		return removeFile(Path(dataDir))
	}
	return nil
}

// removeFile deletes file if it is there. Windows refuses while another process reads the file, which
// takes a moment, so removeFile tries for a fifth of a second.
func removeFile(file string) error {
	for try := 1; ; try++ {
		err := os.Remove(file)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if try == 10 {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}
