//go:build !darwin && !linux && !windows

package cli

import "errors"

func isTerminal(uintptr) bool { return false }

func echoOff(uintptr) (func(), error) { return nil, errors.ErrUnsupported }
