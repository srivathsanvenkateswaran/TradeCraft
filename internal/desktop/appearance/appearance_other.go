//go:build !darwin && !windows && !linux

package appearance

// platform has nothing: this system has no appearance to read.
func platform() backend { return backend{} }
