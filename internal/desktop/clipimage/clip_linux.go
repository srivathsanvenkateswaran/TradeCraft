package clipimage

import (
	"bytes"
	"os"
)

// noTool is what Available says on a Linux with neither tool.
const noTool = "Copying an image needs wl-copy (Wayland) or xclip (X11), and neither is installed."

// tool is the program that takes the image, and its arguments: wl-copy in a Wayland session, else xclip,
// else wl-copy if only that is installed. ok is false with neither.
func tool() (name string, args []string, ok bool) {
	wl := []string{"--type", "image/png"}
	x := []string{"-selection", "clipboard", "-t", "image/png", "-i"}
	_, wlErr := lookPath("wl-copy")
	_, xErr := lookPath("xclip")
	switch {
	case wlErr == nil && os.Getenv("WAYLAND_DISPLAY") != "":
		return "wl-copy", wl, true
	case xErr == nil:
		return "xclip", x, true
	case wlErr == nil:
		return "wl-copy", wl, true
	}
	return "", nil, false
}

// Available is whether wl-copy or xclip is installed, and when neither is, a sentence that names them.
func Available() (ok bool, hint string) {
	if _, _, ok := tool(); ok {
		return true, ""
	}
	return false, noTool
}

// Copy hands the PNG to wl-copy or xclip, which keeps it for the clipboard.
func Copy(png []byte) error {
	if !isPNG(png) {
		return errNoPNG
	}
	name, args, ok := tool()
	if !ok {
		return errNoTool
	}
	return run(bytes.NewReader(png), name, args...)
}
