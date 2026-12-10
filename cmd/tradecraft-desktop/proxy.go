package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/httpx"
)

// The desktop's live sockets are dialled with the client of the data requests, so a proxy set with
// httpx.SetProxy carries them too (decision 18). live doesn't import httpx: the shell is built from it.
func init() { live.HTTPClient = httpx.Client }

// errProxyURL is what the Proxy field's error says.
var errProxyURL = errors.New("The proxy must be a URL such as http://host:8080, https://host or socks5://host:1080")

// proxyFunc is the proxy for a URL from the desktop's prefs: nil for "", an error for one that isn't http,
// https or socks5 with a host. The URL may have a user and password, as socks5://user:pass@host:1080.
func proxyFunc(raw string) (func(*http.Request) (*url.URL, error), error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errProxyURL
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5":
	default:
		return nil, errProxyURL
	}
	if u.Hostname() == "" {
		return nil, errProxyURL
	}
	if p := u.Port(); p != "" && !validPort(p) {
		return nil, fmt.Errorf("%q isn't a port: %w", p, errProxyURL)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	return http.ProxyURL(u), nil
}

// validPort is whether s is a port number, 1 to 65535.
func validPort(s string) bool {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
		n = n*10 + int(r-'0')
		if n > 65535 {
			return false
		}
	}
	return n > 0
}

// savedDesktopPrefs is the desktop's part of desktop.json, read before the shell is made: the proxy has to be
// in place before the server's alert checker and the shell's first load reach out. A file that can't be read
// counts as empty, as the shell treats it.
func savedDesktopPrefs(dir string) shell.DesktopPrefs {
	b, err := prefsFile{dir: dir}.Load()
	if err != nil || b == nil {
		return shell.DesktopPrefs{}
	}
	var p shell.Prefs
	if json.Unmarshal(b, &p) != nil {
		return shell.DesktopPrefs{}
	}
	return p.Desktop
}

// applySavedProxy sets the proxy that desktop.json has, or the environment's. A proxy that isn't a usable URL
// (the file was edited by hand) is left out and returned, for the window to say so.
func applySavedProxy(dir string) error {
	raw := savedDesktopPrefs(dir).Proxy
	if err := applyProxy(raw); err != nil {
		log.Printf("the proxy %q in %s isn't used: %v", raw, prefsName, err)
		applyProxy("")
		return err
	}
	return nil
}

// applyProxy sets the proxy of every request and socket of the process from raw, "" for the environment's;
// it is called at launch and when the pref changes. It leaves the proxy as it was for a URL that isn't one.
func applyProxy(raw string) error {
	fn, err := proxyFunc(raw)
	if err != nil {
		return err
	}
	httpx.SetProxy(fn)
	return nil
}
