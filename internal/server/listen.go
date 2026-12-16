package server

import (
	"fmt"
	"net"
	"net/url"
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

// OpenBrowser opens url in the system's browser when it is a web address (http or https, with a host and no
// user), and does nothing otherwise. It doesn't wait for the browser, which isn't given the keys that
// TradeCraft has from its environment.
func OpenBrowser(url string) {
	if cmd := browser(url); cmd != nil && cmd.Start() == nil {
		go cmd.Wait() // so that it doesn't stay a zombie
	}
}

// browser is the command that opens url on this system, nil for an address that isn't a web page's.
func browser(url string) *exec.Cmd {
	argv := browserArgs(runtime.GOOS, url)
	if argv == nil {
		return nil
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(strings.ToUpper(v), "TC_KEY_") // Windows' names have no case
	})
	return cmd
}

// browserArgs is the program and its arguments that open target on goos, nil when target isn't an absolute
// http or https URL with a host and no user. Windows' URL handler takes the address as it is, without a shell.
func browserArgs(goos, target string) []string {
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil
	}
	target = u.String()
	switch goos {
	case "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler", target}
	case "darwin":
		return []string{"open", target}
	default:
		return []string{"xdg-open", target}
	}
}
