// Package clipimage puts a PNG image on the system's clipboard, by each system's own way: AppleScript on
// macOS, the Win32 clipboard on Windows, and wl-copy or xclip on Linux, when one of them is installed. Gio's
// clipboard takes text only.
package clipimage

import (
	"errors"
	"io"
	"os/exec"
)

// errNoPNG is Copy's answer to data that isn't a PNG.
var (
	errNoPNG  = errors.New("the image isn't a PNG")
	errNoTool = errors.New("neither wl-copy nor xclip is installed")
)

// pngMagic starts every PNG file.
const pngMagic = "\x89PNG\r\n\x1a\n"

func isPNG(data []byte) bool {
	return len(data) > len(pngMagic) && string(data[:len(pngMagic)]) == pngMagic
}

// run runs a program with stdin as its input and waits for it. Its output goes nowhere: xclip stays in the
// background to serve the clipboard, and a pipe it held would keep the wait from ending. Tests replace it.
var run = func(stdin io.Reader, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = stdin
	return cmd.Run()
}

// lookPath finds a program. Tests replace it.
var lookPath = exec.LookPath
