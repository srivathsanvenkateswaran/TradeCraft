//go:build !darwin

package autostart

func openLoginItems() error { return ErrUnsupported }
