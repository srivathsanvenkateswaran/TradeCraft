//go:build !windows

package main

// attachConsole does nothing: outside Windows a program started in a terminal prints there.
func attachConsole([]string) {}
