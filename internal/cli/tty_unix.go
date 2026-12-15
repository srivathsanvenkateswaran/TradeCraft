//go:build darwin || linux

package cli

import "golang.org/x/sys/unix"

func isTerminal(fd uintptr) bool {
	_, err := unix.IoctlGetTermios(int(fd), getTermios)
	return err == nil
}

// echoOff stops the terminal from showing what is typed, until restore is called.
func echoOff(fd uintptr) (restore func(), err error) {
	was, err := unix.IoctlGetTermios(int(fd), getTermios)
	if err != nil {
		return nil, err
	}
	now := *was
	now.Lflag &^= unix.ECHO
	now.Lflag |= unix.ICANON | unix.ISIG
	now.Iflag |= unix.ICRNL
	if err := unix.IoctlSetTermios(int(fd), setTermios, &now); err != nil {
		return nil, err
	}
	return func() { unix.IoctlSetTermios(int(fd), setTermios, was) }, nil
}
