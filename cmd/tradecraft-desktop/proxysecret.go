package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"tradecraft/internal/keys"
)

// The proxy's password is in the key store, beside the data keys: desktop.json has the proxy's URL without it.
// It is the field "password" of "proxy", which isn't a provider, so /api/sources and `tradecraft keys` neither
// show nor change it. "for" is the user and host it is for: it is sent to no other, also when somebody edits
// the URL in desktop.json.
const proxyKey = "proxy"

// savePrefs replaces desktop.json; a test makes it fail.
var savePrefs = func(dir string, b []byte) error { return prefsFile{dir: dir}.Save(b) }

// splitProxy takes the password out of a proxy's URL: what desktop.json keeps, and what the store does. A text
// that is no URL is given back as it is.
func splitProxy(raw string) (keep, password string, has bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User == nil {
		return raw, "", false
	}
	password, _ = u.User.Password()
	if name := u.User.Username(); name != "" {
		u.User = url.User(name)
	} else {
		u.User = nil
	}
	return u.String(), password, password != ""
}

// proxyFor is whom a proxy's password is for, "" for a text that is no URL.
func proxyFor(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return u.User.Username() + "@" + strings.ToLower(u.Host)
}

// storeProxyPassword keeps password for the proxy at keep. It is escaped, as it is in a URL, so that the store
// keeps every character of it.
func storeProxyPassword(k *keys.Keys, keep, password string) error {
	return k.Set(proxyKey, map[string]string{"password": url.PathEscape(password), "for": proxyFor(keep)})
}

// proxyPassword is the password kept for the proxy at keep, "" for none.
func proxyPassword(k *keys.Keys, keep string) string {
	if whose, _, _ := k.Get(proxyKey, "for"); whose == "" || whose != proxyFor(keep) {
		return ""
	}
	v, _, _ := k.Get(proxyKey, "password")
	password, err := url.PathUnescape(v)
	if err != nil {
		return ""
	}
	return password
}

// proxySaved is whether a password is kept for the proxy at keep.
func proxySaved(k *keys.Keys, keep string) bool { return proxyPassword(k, keep) != "" }

// withPassword is keep with the password that is kept for it.
func withPassword(k *keys.Keys, keep string) string {
	password := proxyPassword(k, keep)
	if password == "" {
		return keep
	}
	u, err := url.Parse(strings.TrimSpace(keep))
	if err != nil {
		return keep
	}
	u.User = url.UserPassword(u.User.Username(), password)
	return u.String()
}

// setProxy applies a proxy's URL, "" for none, keeps its password in the store and gives back the URL to save,
// which has none. A URL without a password has the one that is kept for the same user and host; for another,
// the old one is removed. On an error the proxy in use and what is kept stay as they were.
func setProxy(k *keys.Keys, raw string) (keep string, err error) {
	raw = strings.TrimSpace(raw)
	if _, err := proxyFunc(raw); err != nil {
		return "", err
	}
	keep, password, has := splitProxy(raw)
	if has {
		if err := storeProxyPassword(k, keep, password); err != nil {
			return "", fmt.Errorf("The proxy isn't changed, because its password couldn't be kept: %w", err)
		}
		return keep, applyProxy(raw)
	}
	_, emptied := userOf(raw) // me:@host: the password is taken away
	if !proxySaved(k, keep) || emptied {
		if err := k.Remove(proxyKey); err != nil {
			log.Printf("the password of the proxy before couldn't be removed: %v", err) // it goes to no other host
		}
	}
	return keep, applyProxy(withPassword(k, keep))
}

// userOf is the password part of raw's user, and whether there is one at all.
func userOf(raw string) (password string, given bool) {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return "", false
	}
	return u.User.Password()
}

// migrateProxy moves the password that desktop.json has in its proxy's URL into the store, and then writes
// desktop.json without it. The store has read it back before the file changes, so a crash between the two
// leaves it in both, and the next launch finishes. When the store refuses, the file stays as it is and the
// proxy keeps working. The caller holds the data folder's lock, and nobody has read desktop.json yet.
func migrateProxy(dir string, k *keys.Keys) error {
	b, err := prefsFile{dir: dir}.Load()
	if err != nil || b == nil {
		return nil // the shell says what is wrong with a file that can't be read
	}
	var top, desktop map[string]json.RawMessage
	var raw string
	if json.Unmarshal(b, &top) != nil || json.Unmarshal(top["desktop"], &desktop) != nil || json.Unmarshal(desktop["proxy"], &raw) != nil {
		return nil
	}
	keep, password, has := splitProxy(raw)
	if !has {
		return nil
	}
	if err := storeProxyPassword(k, keep, password); err != nil {
		return err
	}
	desktop["proxy"], _ = json.Marshal(keep)
	if top["desktop"], err = json.Marshal(desktop); err == nil {
		b, err = json.MarshalIndent(top, "", "  ")
	}
	if err == nil {
		err = savePrefs(dir, b)
	}
	if err != nil {
		return errors.New(prefsName + " couldn't be written without it")
	}
	// A save that a crash cut off has it too.
	left, _ := filepath.Glob(filepath.Join(dir, prefsName+".tmp-*"))
	for _, f := range left {
		os.Remove(f)
	}
	return nil
}
