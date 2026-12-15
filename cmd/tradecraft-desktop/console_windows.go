package main

import (
	"log"
	"os"

	"golang.org/x/sys/windows"
)

// The released exe is built with -H windowsgui, so Windows opens no console for it and gives it no standard
// output, also when it is started in a terminal. `tradecraft.exe -version` would print nothing.

// attachParent joins the console of the process that started this one, and reports whether there is one.
// Tests replace it.
var attachParent = func() bool {
	ok, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole").Call(uintptr(^uint32(0))) // ATTACH_PARENT_PROCESS
	return ok != 0
}

// attachConsole has what the program prints show in the terminal it was started from, when args (os.Args)
// holds more than the program's name. Started from the Start menu it has no arguments, and needs no
// terminal. An output that goes to a file or a pipe already stays there.
func attachConsole(args []string) {
	if len(args) < 2 {
		return
	}
	// Asked before the attach: after it a handle without a file behind it may name the new console.
	out, err := connected(os.Stdout), connected(os.Stderr)
	if out && err || !attachParent() {
		return
	}
	if !out {
		if f := openConsole(); f != nil {
			os.Stdout = f
			windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(f.Fd()))
		}
	}
	if !err {
		if f := openConsole(); f != nil {
			os.Stderr = f
			windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd())) // a panic's text
			log.SetOutput(f)
		}
	}
}

// connected is whether f goes anywhere: to a file, a pipe or a console.
func connected(f *os.File) bool {
	if f == nil {
		return false
	}
	t, err := windows.GetFileType(windows.Handle(f.Fd()))
	return err == nil && t != windows.FILE_TYPE_UNKNOWN
}

// openConsole is the attached console's screen, nil when it can't be opened.
func openConsole() *os.File {
	f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return nil
	}
	return f
}
