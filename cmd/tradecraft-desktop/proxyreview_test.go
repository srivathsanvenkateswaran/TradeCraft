package main

import (
	"errors"
	"maps"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"tradecraft/internal/keys"
)

// moodyStore is a credential store in memory that a test can make fail or wait.
type moodyStore struct {
	mu     sync.Mutex
	values map[string]string
	before func(call, item string) error // called without mu, before each call
}

func (s *moodyStore) ask(call, item string) error {
	s.mu.Lock()
	fn := s.before
	s.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn(call, item)
}

func (s *moodyStore) on(fn func(call, item string) error) {
	s.mu.Lock()
	s.before = fn
	s.mu.Unlock()
}

func (s *moodyStore) Get(_, item string) (string, error) {
	if err := s.ask("get", item); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.values[item]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (s *moodyStore) Set(_, item, v string) error {
	if err := s.ask("set", item); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[item] = v
	return nil
}

func (s *moodyStore) Delete(_, item string) error {
	if err := s.ask("delete", item); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.values[item]; !ok {
		return keyring.ErrNotFound
	}
	delete(s.values, item)
	return nil
}

// moody gives the test a store of its own. wait is how long the app waits for it, 0 for as long as it really does.
func moody(t *testing.T, wait time.Duration) *moodyStore {
	t.Helper()
	s := &moodyStore{values: map[string]string{}}
	restore := keys.StoreInTests(s, wait)
	t.Cleanup(func() { restore(); applyProxy("") })
	return s
}

// locked makes s wait for a user who isn't there. The answer ends that.
func (s *moodyStore) locked() (unlock func()) {
	open := make(chan struct{})
	s.on(func(string, string) error { <-open; return nil })
	return sync.OnceFunc(func() { s.on(nil); close(open) })
}

func soon(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("never: %s", what)
		}
	}
}

const (
	proxyA = "socks5://me@a.example:1080"
	proxyB = "socks5://me@b.example:1080"
)

func passing(raw, pass string) string {
	u, _ := url.Parse(raw)
	u.User = url.UserPassword(u.User.Username(), pass)
	return u.String()
}

// The store stops working in the middle of a change. Whatever it has then, no proxy gets the other's password.
func TestAPasswordNeverGoesToTheOtherProxy(t *testing.T) {
	for works := range 4 {
		s := moody(t, 0)
		home := tempHome(t)
		d := start(t, home)
		if _, err := d.hooks().SetProxy(passing(proxyA, "pass-of-a")); err != nil {
			t.Fatal(err)
		}
		n := 0
		s.on(func(call, _ string) error {
			if call == "set" {
				n++
			}
			if n > works {
				return errors.New("no more")
			}
			return nil
		})
		d.hooks().SetProxy(passing(proxyB, "pass-of-b"))
		d.close()
		s.on(nil)
		for proxy, other := range map[string]string{proxyA: "pass-of-b", proxyB: "pass-of-a"} {
			applyProxy("")
			writePrefs(t, home.DataDir, `{"desktop":{"proxy":"`+proxy+`"}}`)
			d := start(t, home)
			if passInUse(t) == other {
				t.Errorf("after %d writes %s is sent %s at a start", works, proxy, other)
			}
			d.close()
		}
		d = start(t, home)
		if d.hooks().SetProxy(proxyB); passInUse(t) == "pass-of-a" {
			t.Errorf("after %d writes %s is sent the other's password", works, proxyB)
		}
		d.close()
	}
}

// https://me@host is asked over TLS and http://me@host isn't: a password typed for the one isn't sent to the other.
func TestAPasswordIsForItsScheme(t *testing.T) {
	moody(t, 0)
	home := tempHome(t)
	d := start(t, home)
	d.hooks().SetProxy("https://me:made-up@host.example:8443")
	if d.hooks().ProxySaved("http://me@host.example:8443") {
		t.Error("it counts as saved for http")
	}
	if _, err := d.hooks().SetProxy("http://me@host.example:8443"); err != nil || passInUse(t) != "" {
		t.Errorf("%v, in use %q", err, passInUse(t))
	}
	d.close()
	d = start(t, home)
	d.hooks().SetProxy("https://me:made-up@host.example:8443")
	d.close()
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"http://me@host.example:8443"}}`)
	d = start(t, home)
	defer d.close()
	if passInUse(t) != "" {
		t.Errorf("edited in the file: in use %q", passInUse(t))
	}
}

// A locked keychain asks the user, who may be away. The window is there all the same, the proxy works with the
// password desktop.json has, and the password moves once the keychain opens.
func TestALockedStoreDoesntHoldTheWindow(t *testing.T) {
	s := moody(t, 0)
	home := tempHome(t)
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"`+proxyWith(proxyPass)+`"}}`)
	unlock := s.locked()
	defer unlock()
	began := time.Now()
	d := start(t, home)
	defer d.close()
	if took := time.Since(began); took > 4*time.Second {
		t.Errorf("the window took %v", took)
	}
	if passInUse(t) != proxyPass {
		t.Errorf("in use %q", passInUse(t))
	}
	// The dialog, while the keychain asks: an Ok would have to wait for it.
	if _, err := d.hooks().SetProxy(passing(proxyA, "another")); err == nil || !strings.Contains(err.Error(), "try again") {
		t.Errorf("Ok meanwhile: %v", err)
	}
	if savedDesktopPrefs(home.DataDir).Proxy != proxyWith(proxyPass) || passInUse(t) != proxyPass {
		t.Error("the password is gone before it is stored")
	}
	unlock()
	soon(t, "desktop.json has no password", func() bool { return !strings.Contains(prefsText(t, home), "s3cr") })
	if passInUse(t) != proxyPass || !d.hooks().ProxySaved("socks5://me@host.example:1080") {
		t.Errorf("in use %q", passInUse(t))
	}
}

// The password is in a locked keychain: until the user opens it the proxy is asked without, and never left out.
func TestAStoredPasswordComesLater(t *testing.T) {
	s := moody(t, 0)
	home := tempHome(t)
	d := start(t, home)
	keep, err := d.hooks().SetProxy(proxyWith(proxyPass))
	if err != nil {
		t.Fatal(err)
	}
	d.close()
	applyProxy("")
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"`+keep+`"}}`)
	unlock := s.locked()
	defer unlock()
	began := time.Now()
	d = start(t, home)
	defer d.close()
	if took := time.Since(began); took > 4*time.Second {
		t.Errorf("the window took %v", took)
	}
	if u := inUse(t); u == nil || u.Host != "host.example:1080" || passInUse(t) != "" {
		t.Errorf("meanwhile %v is in use", u)
	}
	// Ok with the dialog as it opened loses nothing.
	if _, err := d.hooks().SetProxy(keep); err != nil {
		t.Error(err)
	}
	unlock()
	soon(t, "the password is in use", func() bool { return passInUse(t) == proxyPass })
}

// What an earlier build of this stage stored: the password and whom it is for as two items.
func TestTheTwoItemsBecomeOne(t *testing.T) {
	s := moody(t, 0)
	home := tempHome(t)
	k := openKeys(t, home)
	if err := k.Set(proxyKey, map[string]string{"password": url.PathEscape(proxyPass), "for": "me@host.example:1080"}); err != nil {
		t.Fatal(err)
	}
	k.Close()
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"socks5://me@host.example:1080"}}`)
	for range 2 {
		applyProxy("")
		d := start(t, home)
		if passInUse(t) != proxyPass {
			t.Errorf("in use %q", passInUse(t))
		}
		soon(t, "one item", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.values) == 1 })
		d.close()
	}
}

// Ok in the dialog runs in a frame of the window. While the keychain is locked it says so in a moment, and what
// the store does late is undone: the proxy of before keeps its password, and the next Ok works.
func TestOkWithALockedStoreDoesntHoldTheWindow(t *testing.T) {
	for name, b := range map[string]string{"another password": passing(proxyB, "pass-of-b"), "no password": proxyB, "no proxy": ""} {
		t.Run(name, func(t *testing.T) {
			s := moody(t, 0)
			d := start(t, tempHome(t))
			defer d.close()
			if _, err := d.hooks().SetProxy(passing(proxyA, "pass-of-a")); err != nil {
				t.Fatal(err)
			}
			s.mu.Lock()
			before := maps.Clone(s.values)
			s.mu.Unlock()
			kept := func() bool { s.mu.Lock(); defer s.mu.Unlock(); return maps.Equal(s.values, before) }
			unlock := s.locked()
			defer unlock()
			began := time.Now()
			_, err := d.hooks().SetProxy(b)
			if took := time.Since(began); took > 5*time.Second {
				t.Errorf("%q: Ok held the window for %v", b, took)
			}
			if err == nil || !strings.Contains(err.Error(), "press Ok again") || strings.Contains(err.Error(), "pass-of") {
				t.Errorf("%q: Ok says %v", b, err)
			}
			if passInUse(t) != "pass-of-a" {
				t.Errorf("%q: in use %q", b, passInUse(t))
			}
			unlock()
			// The call that hung goes through, and then back.
			soon(t, "the old password is back", func() bool { time.Sleep(50 * time.Millisecond); return kept() })
			if _, err := d.hooks().SetProxy(b); err != nil {
				t.Errorf("%q: Ok again: %v", b, err)
			}
			_, want, _ := splitProxy(b)
			if u := inUse(t); b == "" && u != nil || b != "" && (u == nil || u.Host != "b.example:1080" || passInUse(t) != want) {
				t.Errorf("%q: in use %v", b, u)
			}
			if kept() {
				t.Errorf("%q: the old password is still stored", b)
			}
		})
	}
}

// The keychain opens just as the start stops waiting for it.
func TestAStoreThatOpensAsTheStartGivesUp(t *testing.T) {
	s := moody(t, 20*time.Millisecond)
	for i := range 60 {
		home := tempHome(t)
		k := openKeys(t, home)
		if err := openProxy(home.DataDir, k, nil).store(proxyA, "pass-of-a"); err != nil {
			t.Fatal(err)
		}
		writePrefs(t, home.DataDir, `{"desktop":{"proxy":"`+proxyA+`"}}`)
		applyProxy("")
		s.on(func(string, string) error {
			time.Sleep(19*time.Millisecond + time.Duration(i)*50*time.Microsecond)
			return nil
		})
		openProxy(home.DataDir, openKeys(t, home), nil).start()
		soon(t, "the password is in use", func() bool { return passInUse(t) == "pass-of-a" })
		s.on(nil)
	}
}
