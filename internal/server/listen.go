package server

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// Listen takes the first free port from start, trying up to tries more but none past 65535. It returns the port
// it got (the system's pick for start 0).
func Listen(host string, start, tries int) (net.Listener, int, error) {
	if start < 0 || start > 65535 {
		return nil, 0, fmt.Errorf("%d isn't a port: ports go from 0 to 65535", start)
	}
	var last error
	for p := start; p <= min(start+tries, 65535); p++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p)))
		if err == nil {
			if a, ok := ln.Addr().(*net.TCPAddr); ok {
				p = a.Port
			}
			return ln, p, nil
		}
		last = err
	}
	return nil, 0, last
}

// LocalURL is the address this machine reaches the server at: loopback when it listens on every interface.
func LocalURL(host string, port int) string {
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))
}

// OpenBrowser opens url in the system's browser. It doesn't wait for the browser, which isn't given the keys that
// TradeCraft has from its environment.
func OpenBrowser(url string) {
	if cmd := browser(url); cmd.Start() == nil {
		go cmd.Wait() // so that it doesn't stay a zombie
	}
}

func browser(url string) *exec.Cmd {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", `""`, url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(strings.ToUpper(v), "TC_KEY_") // Windows' names have no case
	})
	return cmd
}
