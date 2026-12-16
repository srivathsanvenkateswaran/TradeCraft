package clipimage

import (
	"os"
)

// Available is always so on macOS: osascript is part of the system.
func Available() (ok bool, hint string) { return true, "" }

// Copy puts the PNG on the clipboard: it is written to a temporary file, which AppleScript reads as PNG
// data, and the file is removed after.
func Copy(png []byte) error {
	if !isPNG(png) {
		return errNoPNG
	}
	f, err := os.CreateTemp("", "tradecraft-snapshot-*.png")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(png); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// The path is os.CreateTemp's: it has no quote and no backslash to escape.
	return run(nil, "osascript", "-e", `set the clipboard to (read (POSIX file "`+f.Name()+`") as «class PNGf»)`)
}
