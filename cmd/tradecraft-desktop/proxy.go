package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/httpx"
	"tradecraft/internal/keys"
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
	via := http.ProxyURL(u)
	// A request to this machine isn't sent to the proxy, as http.ProxyFromEnvironment and browsers have it: a
	// webhook to http://127.0.0.1:9000 is for a program here, which a proxy elsewhere can't reach.
	return func(req *http.Request) (*url.URL, error) {
		if isLoopback(req.URL.Hostname()) {
			return nil, nil
		}
		return via(req)
	}, nil
}

// isLoopback is whether host is localhost, or an address of 127.0.0.0/8 or ::1.
func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && ip.Unmap().IsLoopback()
}

// redactProxy is raw as a log line or a message may show it: without the user and password. A text that isn't a
// URL is left out altogether, since it may be a password typed in the wrong place.
func redactProxy(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "(not a URL)"
	}
	u.User = nil
	return u.String()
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

// applySavedProxy sets the proxy that desktop.json has, with the password that k keeps for it, or the
// environment's. What is wrong is returned for the window to say: a password that had to stay in desktop.json
// or that can't be read, or a proxy that isn't a usable URL (the file was edited by hand), which is left out.
func applySavedProxy(dir string, k *keys.Keys) (says string) {
	if err := migrateProxy(dir, k); err != nil {
		says = "The proxy's password stays in " + prefsName + ", as plain text: " + err.Error()
		log.Print(says)
	}
	raw := savedDesktopPrefs(dir).Proxy
	full := withPassword(k, raw)
	if err := applyProxy(full); err != nil {
		log.Printf("the proxy %s in %s isn't used: %v", redactProxy(raw), prefsName, err)
		applyProxy("")
		return "The proxy in " + prefsName + " isn't used: " + err.Error()
	}
	if says == "" && raw != "" && full == raw && k.Err() != nil {
		says = "The proxy's password can't be read: " + k.Err().Error()
	}
	return says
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
