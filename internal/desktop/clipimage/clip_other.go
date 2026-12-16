//go:build !darwin && !linux && !windows

package clipimage

import "errors"

// Available is never so here: a page copies with the browser's ClipboardItem, and no other system is built for.
func Available() (ok bool, hint string) { return false, "This system has no way to copy an image." }

// Copy fails.
func Copy([]byte) error { return errors.New("this system has no way to copy an image") }
