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
}

// Path is the running-app file in dataDir.
func Path(dataDir string) string { return filepath.Join(dataDir, File) }

// Write records info in dataDir, through a temp file.
func Write(dataDir string, info Info) error {
	b, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	file := Path(dataDir)
	tmp := fmt.Sprintf("%s.%d.tmp", file, os.Getpid())
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		os.Remove(tmp)
		return os.WriteFile(file, b, 0o644)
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
