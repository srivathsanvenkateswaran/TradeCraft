//go:build !darwin && !windows && !linux

package autostart

func enabled(string) (bool, error) { return false, ErrUnsupported }
func add(string) error             { return ErrUnsupported }
func remove() error                { return ErrUnsupported }
