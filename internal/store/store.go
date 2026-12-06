// Package store keeps everything you save (layouts, watchlists, drawings, alerts, paper
// account) as plain JSON files in the data folder. Writes go to a temp file first so a
// crash can't corrupt them.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// DataDir is the data folder: QT_DATA_DIR, else ./data next to the working directory.
var DataDir = func() string {
	if d := os.Getenv("QT_DATA_DIR"); d != "" {
		return d
	}
	return "data"
}()

var mu sync.Mutex

// Init creates the data folder and makes DataDir absolute.
func Init() error {
	abs, err := filepath.Abs(DataDir)
	if err != nil {
		return err
	}
	DataDir = abs
	return os.MkdirAll(DataDir, 0o755)
}

// Path is the file for name inside the data folder.
func Path(name string) string { return filepath.Join(DataDir, name+".json") }

// ReadRaw returns the raw JSON saved under name, or nil when there is none or it is unreadable.
func ReadRaw(name string) json.RawMessage {
	b, err := os.ReadFile(Path(name))
	if err != nil || !json.Valid(b) {
		return nil
	}
	return b
}

// Read decodes the file saved under name into out. It reports false when there's nothing usable.
func Read(name string, out any) bool {
	b := ReadRaw(name)
	if b == nil {
		return false
	}
	return json.Unmarshal(b, out) == nil
}

// Write saves value under name atomically, indented like the Node app's files.
func Write(name string, value any) error {
	text, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	file := Path(name)
	tmp := fmt.Sprintf("%s.%d.tmp", file, os.Getpid())
	if err := os.WriteFile(tmp, text, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		// Windows refuses to rename over a file another process has open; write in place.
		os.Remove(tmp)
		return os.WriteFile(file, text, 0o644)
	}
	return nil
}
