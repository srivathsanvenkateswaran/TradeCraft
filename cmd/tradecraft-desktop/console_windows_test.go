package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The exe attaches to the terminal it was started from only when it has arguments, and not when what it
// prints goes to a file or a pipe already.
func TestArgumentsAttachTheParentConsole(t *testing.T) {
	calls := 0
	oldAttach, oldOut, oldErr := attachParent, os.Stdout, os.Stderr
	t.Cleanup(func() { attachParent, os.Stdout, os.Stderr = oldAttach, oldOut, oldErr })
	attachParent = func() bool { calls++; return false }

	none := os.NewFile(0, "none") // what a GUI program has when it was started in a terminal
	os.Stdout, os.Stderr = none, none
	attachConsole([]string{"tradecraft.exe"})
	if calls != 0 {
		t.Error("without arguments it attached")
	}
	attachConsole([]string{"tradecraft.exe", "-version"})
	if calls != 1 {
		t.Errorf("with an argument it attached %d times, want once", calls)
	}

	file, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	os.Stdout, os.Stderr = file, file
	attachConsole([]string{"tradecraft.exe", "-version"})
	if calls != 1 || os.Stdout != file {
		t.Error("with its output in a file it attached to a console")
	}
}

const consoleChild = "TRADECRAFT_CONSOLE_CHILD"

// A process without a console or standard handles, as the released exe is in a terminal, prints on the
// console of the one that started it. The child is this test binary, detached from its console.
func TestWhatItPrintsShowsInTheParentsConsole(t *testing.T) {
	if os.Getenv(consoleChild) != "" {
		attachConsole([]string{"tradecraft.exe", "-version"})
		fmt.Fprintln(os.Stdout, "stdout of the child")
		fmt.Fprintln(os.Stderr, "stderr of the child")
		os.Exit(0)
	}
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	if con := openConsole(); con != nil {
		con.Close()
	} else {
		if ok, _, err := kernel32.NewProc("AllocConsole").Call(); ok == 0 {
			t.Skipf("no console to attach to: %v", err)
		}
		defer kernel32.NewProc("FreeConsole").Call()
	}
	con := openConsole()
	if con == nil {
		t.Skip("the console can't be opened")
	}
	defer con.Close()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(consoleChild, "1")
	line, err := windows.UTF16PtrFromString(syscall.EscapeArg(exe) + " -test.run=^TestWhatItPrintsShowsInTheParentsConsole$")
	if err != nil {
		t.Fatal(err)
	}
	// Not os/exec, which gives a child NUL for the outputs it isn't told about.
	si := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(nil, line, nil, nil, false, windows.DETACHED_PROCESS, nil, nil, &si, &pi); err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(pi.Process)
	windows.CloseHandle(pi.Thread)
	if s, err := windows.WaitForSingleObject(pi.Process, 30_000); err != nil || s != windows.WAIT_OBJECT_0 {
		windows.TerminateProcess(pi.Process, 1)
		t.Fatalf("the child didn't end: %v", err)
	}

	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(con.Fd()), &info); err != nil {
		t.Fatal(err)
	}
	// Everything above the cursor: the child's lines are the last ones.
	n := int(info.Size.X) * (int(info.CursorPosition.Y) + 1)
	text := make([]uint16, n)
	var read uint32
	if ok, _, err := kernel32.NewProc("ReadConsoleOutputCharacterW").Call(con.Fd(), uintptr(unsafe.Pointer(&text[0])), uintptr(n), 0, uintptr(unsafe.Pointer(&read))); ok == 0 {
		t.Fatal(err)
	}
	screen := windows.UTF16ToString(text[:read])
	for _, want := range []string{"stdout of the child", "stderr of the child"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the console doesn't show %q", want)
		}
	}
}
