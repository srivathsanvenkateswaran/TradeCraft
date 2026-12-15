package main

import (
	"bytes"
	"errors"
	"image"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/layout"
	"github.com/zalando/go-keyring"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/httpx"
	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/paths"
)

// The proxy's password, made up. It has what a URL escapes and a space at its end.
const proxyPass = "s3cr:t/Pa@ss%ü "

func proxyWith(pass string) string {
	return (&url.URL{Scheme: "socks5", User: url.UserPassword("me", pass), Host: "host.example:1080"}).String()
}

// mockStore gives the test an empty credential store in memory.
func mockStore(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	restore := keys.AllowOSInTests()
	t.Cleanup(func() { restore(); keyring.MockInit(); applyProxy("") })
}

func openKeys(t *testing.T, home paths.Home) *keys.Keys {
	t.Helper()
	k, err := keys.Open(keys.Options{DataDir: home.DataDir, ID: instance.DirID(home.DataDir)})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// inUse is the proxy a request is sent through now.
func inUse(t *testing.T) *url.URL {
	t.Helper()
	req, _ := http.NewRequest("GET", "https://data.example.test/", nil)
	u, err := httpx.Client.Transport.(*http.Transport).Proxy(req)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func passInUse(t *testing.T) string {
	t.Helper()
	u := inUse(t)
	if u == nil {
		return "(no proxy)"
	}
	p, _ := u.User.Password()
	return p
}

func start(t *testing.T, home paths.Home) *desktop {
	t.Helper()
	d, err := launch(home, 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func prefsText(t *testing.T, home paths.Home) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(home.DataDir, prefsName))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// without is nobody's copy: no file under the home has the password, in any form.
func without(t *testing.T, home paths.Home, pass string) {
	t.Helper()
	filepath.WalkDir(home.Root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(p)
		for _, form := range []string{pass, url.PathEscape(pass), url.QueryEscape(pass), url.UserPassword("", pass).String()[1:]} {
			if bytes.Contains(b, []byte(form)) {
				t.Errorf("%s has the password", filepath.Base(p))
				break
			}
		}
		return nil
	})
}

// saidBy is what d's window says.
func saidBy(t *testing.T, d *desktop) string {
	t.Helper()
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
	w.Frame()
	w.Frame()
	var b strings.Builder
	for _, x := range w.Texts() {
		b.WriteString(x.Text + "\n")
	}
	return b.String()
}

// moved waits for the password to be out of desktop.json, which happens after the window is there.
func moved(t *testing.T, home paths.Home) {
	t.Helper()
	soon(t, "desktop.json has no password", func() bool { return !strings.Contains(prefsText(t, home), "s3cr") })
}

func TestTheProxysPasswordMovesOnce(t *testing.T) {
	mockStore(t)
	home := tempHome(t)
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"`+proxyWith(proxyPass)+`"}}`)
	d := start(t, home)
	if got := passInUse(t); got != proxyPass {
		t.Errorf("the proxy in use has %q", got)
	}
	moved(t, home)
	d.close()
	if got := savedDesktopPrefs(home.DataDir).Proxy; got != "socks5://me@host.example:1080" {
		t.Errorf("desktop.json has %q", got)
	}
	// A second launch moves nothing, and has the password all the same.
	before, err := os.Stat(filepath.Join(home.DataDir, keys.File))
	if err != nil {
		t.Fatal(err)
	}
	applyProxy("")
	d = start(t, home)
	if got := passInUse(t); got != proxyPass {
		t.Errorf("the second launch's proxy has %q", got)
	}
	d.close()
	if after, _ := os.Stat(filepath.Join(home.DataDir, keys.File)); !after.ModTime().Equal(before.ModTime()) {
		t.Error("the second launch wrote the store again")
	}
}

func TestNoCopyOfThePasswordIsLeft(t *testing.T) {
	mockStore(t)
	home := tempHome(t)
	writePrefs(t, home.DataDir, `{"later":{"a":1.50},"desktop":{"proxy":"`+proxyWith(proxyPass)+`","theme":"system","new":[1,2]}}`)
	// What a save that a crash cut off left.
	os.WriteFile(filepath.Join(home.DataDir, prefsName+".tmp-123"), []byte(proxyWith(proxyPass)), 0o600)
	d := start(t, home)
	moved(t, home)
	d.close()
	without(t, home, proxyPass)
	for _, want := range []string{`"later"`, `1.50`, `"theme"`, `"new"`} {
		if !strings.Contains(prefsText(t, home), want) {
			t.Errorf("%s is gone from desktop.json: %s", want, prefsText(t, home))
		}
	}
	start(t, home).close()
	without(t, home, proxyPass)
}

// Without a credential store the password is in secrets.json, for its owner only, as keys are.
func TestThePasswordWithoutAStore(t *testing.T) {
	home := tempHome(t) // no mock: a test's keys go to the file
	t.Cleanup(func() { applyProxy("") })
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"`+proxyWith(proxyPass)+`"}}`)
	d := start(t, home)
	defer d.close()
	moved(t, home)
	if passInUse(t) != proxyPass || strings.Contains(prefsText(t, home), "s3cr") {
		t.Errorf("in use %q, desktop.json %s", passInUse(t), prefsText(t, home))
	}
}

func TestARefusedStoreKeepsTheFile(t *testing.T) {
	mockStore(t)
	keyring.MockInitWithError(errors.New("locked, and the password is " + proxyPass))
	home := tempHome(t)
	text := `{"desktop":{"proxy":"` + proxyWith(proxyPass) + `"}}`
	writePrefs(t, home.DataDir, text)
	d := start(t, home)
	if passInUse(t) != proxyPass {
		t.Errorf("the proxy in use has %q", passInUse(t))
	}
	soon(t, "the window says that it stays", func() bool {
		s := saidBy(t, d)
		if strings.Contains(s, "s3cr") {
			t.Fatalf("the window says:\n%s", s)
		}
		return strings.Contains(s, "proxy's password stays in desktop.json")
	})
	// Ok in the dialog, which shows the proxy without its password, doesn't drop the one that the file has.
	if _, err := d.hooks().SetProxy("socks5://me@host.example:1080"); err == nil || passInUse(t) != proxyPass {
		t.Errorf("Ok: %v, in use %q", err, passInUse(t))
	}
	d.close()
	if got := savedDesktopPrefs(home.DataDir).Proxy; got != proxyWith(proxyPass) {
		t.Errorf("desktop.json has %q", got)
	}
	// The store open again, the next launch moves it.
	keyring.MockInit()
	d = start(t, home)
	moved(t, home)
	d.close()
	if passInUse(t) != proxyPass || strings.Contains(prefsText(t, home), "s3cr") {
		t.Errorf("in use %q, desktop.json %s", passInUse(t), prefsText(t, home))
	}
}

// The store has it and the file too: what a crash between the two writes leaves.
func TestACrashBeforeTheFileIsWritten(t *testing.T) {
	mockStore(t)
	home := tempHome(t)
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"`+proxyWith(proxyPass)+`"}}`)
	k := openKeys(t, home)
	if err := openProxy(home.DataDir, k, nil).store("socks5://me@host.example:1080", proxyPass); err != nil {
		t.Fatal(err)
	}
	k.Close()
	d := start(t, home)
	moved(t, home)
	d.close()
	without(t, home, proxyPass)
	if passInUse(t) != proxyPass {
		t.Errorf("in use %q", passInUse(t))
	}
}

// What the Proxy dialog calls.
func dialogHook(t *testing.T) (home paths.Home, k *keys.Keys, set func(string) (string, error)) {
	t.Helper()
	mockStore(t)
	home = tempHome(t)
	k = openKeys(t, home)
	return home, k, openProxy(home.DataDir, k, nil).set
}

func TestOkWithoutAPasswordKeepsIt(t *testing.T) {
	_, k, set := dialogHook(t)
	keep, err := set(proxyWith(proxyPass))
	if err != nil || keep != "socks5://me@host.example:1080" || passInUse(t) != proxyPass {
		t.Fatalf("%q, %v, in use %q", keep, err, passInUse(t))
	}
	if !openProxy("", k, nil).saved(keep) {
		t.Error("no password counts as saved")
	}
	if keep, err = set(keep); err != nil || passInUse(t) != proxyPass {
		t.Errorf("Ok again: %q, %v, in use %q", keep, err, passInUse(t))
	}
	// Another password takes its place.
	if _, err := set(proxyWith("another")); err != nil || passInUse(t) != "another" {
		t.Errorf("%v, in use %q", err, passInUse(t))
	}
}

func TestAnotherHostDropsThePassword(t *testing.T) {
	for _, other := range []string{"socks5://me@other.example:1080", "socks5://you@host.example:1080", "socks5://host.example:1080",
		"socks5://me@host.example:1081", "socks5://me:@host.example:1080"} {
		_, k, set := dialogHook(t)
		set(proxyWith(proxyPass))
		if _, err := set(other); err != nil || passInUse(t) != "" {
			t.Errorf("%s: %v, in use %q", other, err, passInUse(t))
		}
		if len(k.Providers()) != 0 {
			t.Errorf("%s: the old password is still stored", other)
		}
	}
	// Nor does it go to a host that somebody writes into desktop.json.
	home, _, set := dialogHook(t)
	set(proxyWith(proxyPass))
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"socks5://me@evil.example:1080"}}`)
	d := start(t, home)
	defer d.close()
	if passInUse(t) != "" || inUse(t).Host != "evil.example:1080" {
		t.Errorf("in use %q at %v", passInUse(t), inUse(t).Host)
	}
}

func TestAnEmptyProxyRemovesThePassword(t *testing.T) {
	_, k, set := dialogHook(t)
	set(proxyWith(proxyPass))
	if keep, err := set(""); keep != "" || err != nil {
		t.Errorf("%q, %v", keep, err)
	}
	if len(k.Providers()) != 0 {
		t.Errorf("still stored: %v", k.Providers())
	}
}

// A URL that isn't one, or a store that refuses, changes nothing: the proxy in use stays.
func TestARefusedProxyChangesNothing(t *testing.T) {
	_, _, set := dialogHook(t)
	set(proxyWith(proxyPass))
	if _, err := set("ftp://me:secret@nope"); err == nil || strings.Contains(err.Error(), "secret") || passInUse(t) != proxyPass {
		t.Errorf("%v, in use %q", err, passInUse(t))
	}
	keyring.MockInitWithError(errors.New("locked"))
	if _, err := set(proxyWith("another")); err == nil || strings.Contains(err.Error(), "another") || passInUse(t) != proxyPass {
		t.Errorf("%v, in use %q", err, passInUse(t))
	}
}

// The store can't be read at a launch: the window says why the proxy may refuse, and the file stays.
func TestAPasswordThatCantBeRead(t *testing.T) {
	home, _, set := dialogHook(t)
	keep, _ := set(proxyWith(proxyPass))
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"`+keep+`"}}`)
	keyring.MockInitWithError(errors.New("locked"))
	d := start(t, home)
	defer d.close()
	if s := saidBy(t, d); !strings.Contains(s, "proxy's password can't be read") {
		t.Errorf("the window says:\n%s", s)
	}
}

func TestSplitProxy(t *testing.T) {
	for raw, want := range map[string]struct {
		keep, pass string
		has        bool
	}{
		"socks5://me:secret@host:1080": {"socks5://me@host:1080", "secret", true},
		"http://host:8080":             {"http://host:8080", "", false},
		"http://me@host:8080":          {"http://me@host:8080", "", false},
		"http://:secret@host:8080":     {"http://host:8080", "secret", true},
		"":                             {"", "", false},
		"me:secret@host:1080":          {"me:secret@host:1080", "", false}, // no URL: it isn't used, and stays the user's
	} {
		keep, pass, has := splitProxy(raw)
		if keep != want.keep || pass != want.pass || has != want.has {
			t.Errorf("%q: %q %q %v", raw, keep, pass, has)
		}
	}
}
