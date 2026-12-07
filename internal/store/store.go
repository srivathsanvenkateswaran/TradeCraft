// Package store says where the data folder is and reads the JSON files in it. internal/state and
// internal/alerts write them.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// DataDir is the data folder: QT_DATA_DIR, else ./data next to the working directory.
var DataDir = func() string {
	if d := os.Getenv("QT_DATA_DIR"); d != "" {
		return d
	}
	return "data"
}()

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
