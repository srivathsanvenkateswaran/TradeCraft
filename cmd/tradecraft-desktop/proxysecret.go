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
	"sync"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/keys"
	"tradecraft/internal/server"
)

// The proxy's password is in the key store, beside the data keys: desktop.json has the proxy's URL without it.
// It is the field "login" of "proxy", which isn't a provider, so /api/sources and `tradecraft keys` neither show
// nor change it. The field has the password together with the proxy it is for, in one item, so that no failure
// between two writes gives one proxy the other's: it is sent to that proxy only, also when somebody edits the URL
// in desktop.json.
const (
	proxyKey   = "proxy"
	proxyField = "login"
)

// proxyLogin is what the store has, as JSON.
type proxyLogin struct {
	For      string `json:"for"`
	Password string `json:"password"`
}

// desktopProxy is the proxy of the process and its password. The credential store may ask the user to unlock it, so
// the window never waits for it: a password that desktop.json has is used at once and moved later, and one that the
// store doesn't give in a moment is used when it comes. Until then the proxy is asked without it.
type desktopProxy struct {
	dir  string
	keys *keys.Keys
	say  func(string) // tells the user what went wrong after the window opened

	changing sync.Mutex // held while the stored password, or what desktop.json has of it, changes

	mu    sync.Mutex // never held during a call of the store
	raw   string     // the URL in use, with its password
	prefs *shell.SharedPrefs
	over  bool // the app is stopping
}

func openProxy(dir string, k *keys.Keys, say func(string)) *desktopProxy {
	return &desktopProxy{dir: dir, keys: k, say: say}
}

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

// proxyFor is whom a proxy's password is for: how it is asked, the user and the host. It is "" for a text that is
// no URL.
func proxyFor(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + u.User.Username() + "@" + strings.ToLower(u.Host)
}

// withPassword is keep with password, or as it is for "".
func withPassword(keep, password string) string {
	u, err := url.Parse(strings.TrimSpace(keep))
	if err != nil || password == "" {
		return keep
	}
	u.User = url.UserPassword(u.User.Username(), password)
	return u.String()
}

// dialogWait is how long Ok in the Proxy dialog waits for the store: it runs in a frame of the window. What moves in
// the background waits for the user as long as the store does.
const dialogWait = 2 * time.Second

// store keeps password for the proxy at keep. The two items of before go once the one is there.
func (p *desktopProxy) store(keep, password string) error {
	return p.storeWith(p.keys.Set, keep, password)
}

func (p *desktopProxy) storeWith(set func(string, map[string]string) error, keep, password string) error {
	b, err := json.Marshal(proxyLogin{For: proxyFor(keep), Password: password})
	if err != nil {
		return err
	}
	if err := set(proxyKey, map[string]string{proxyField: string(b)}); err != nil {
		return err
	}
	if err := set(proxyKey, oldItems); err != nil {
		log.Printf("the proxy's password of before couldn't be removed: %v", err) // the new one is used
	}
	return nil
}

// oldItems takes the items "password" and "for" away, which an earlier build had in place of the one.
var oldItems = map[string]string{"password": "", "for": ""}

// stored is the password kept for the proxy at keep, "" for none. The error is why the store doesn't say.
func (p *desktopProxy) stored(keep string) (password string, err error) {
	// Twice, for a store that opens between the question and Err: its answer is there then.
	for range 2 {
		if password, err = p.read(keep); password != "" || err != nil {
			break
		}
	}
	return password, err
}

func (p *desktopProxy) read(keep string) (password string, err error) {
	if v, _, ok := p.keys.Get(proxyKey, proxyField); ok {
		var l proxyLogin
		if json.Unmarshal([]byte(v), &l) != nil || l.For == "" || l.For != proxyFor(keep) {
			return "", nil
		}
		return l.Password, nil
	}
	if whose, _, ok := p.keys.Get(proxyKey, "for"); ok {
		if _, mine, _ := strings.Cut(proxyFor(keep), "://"); mine == "" || whose != mine {
			return "", nil
		}
		if v, _, ok := p.keys.Get(proxyKey, "password"); ok {
			password, _ = url.PathUnescape(v)
			return password, nil
		}
	}
	return "", p.keys.Err()
}

// used is the password in use, when it is for the proxy at keep.
func (p *desktopProxy) used(keep string) (password string, same bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.raw == "" || proxyFor(p.raw) != proxyFor(keep) {
		return "", false
	}
	_, password, _ = splitProxy(p.raw)
	return password, true
}

// apply puts raw, with its password, in use.
func (p *desktopProxy) apply(raw string) error {
	if err := applyProxy(raw); err != nil {
		return err
	}
	p.mu.Lock()
	p.raw = raw
	p.mu.Unlock()
	return nil
}

// saved is whether a password is kept for the proxy at keep.
func (p *desktopProxy) saved(keep string) bool {
	if password, _ := p.used(keep); password != "" {
		return true
	}
	password, _ := p.stored(keep)
	return password != ""
}

// locked is what the dialog says when the store doesn't answer: it may have asked the user to unlock it. What the
// store does later is undone.
func (p *desktopProxy) locked() error {
	return fmt.Errorf("The proxy isn't changed yet, because %s may be locked. Unlock it, then press Ok again", server.BackendName(p.keys.Backend()))
}

// turn takes changing, for which a frame of the window waits: not long, since the one who has it may wait for the
// user. It is false when it wasn't free.
func (p *desktopProxy) turn() bool {
	for end := time.Now().Add(500 * time.Millisecond); !p.changing.TryLock(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			return false
		}
	}
	return true
}

// set applies a proxy's URL, "" for none, keeps its password in the store and gives back the URL to save, which has
// none. A URL without a password has the one that is kept for the same proxy; for another, the old one is removed.
// On an error the proxy in use and what is kept stay as they were.
func (p *desktopProxy) set(raw string) (keep string, err error) {
	raw = strings.TrimSpace(raw)
	if _, err := proxyFunc(raw); err != nil {
		return "", err
	}
	if !p.turn() {
		return "", errors.New("The proxy isn't changed yet, because its password is still on its way to the system's credential store. Unlock that if it asks, then try again")
	}
	defer p.changing.Unlock()
	keep, password, has := splitProxy(raw)
	_, emptied := userOf(raw) // me:@host: the password is taken away
	emptied = emptied && !has
	var kept string
	known := true
	if !has && !emptied && keep != "" {
		var err error
		kept, err = p.stored(keep)
		used, same := p.used(keep)
		if password = kept; used != "" {
			password = used
		}
		known = err == nil || !same // the store doesn't open: what it has is for this proxy as far as anybody knows
	}
	set := func(id string, fields map[string]string) error { return p.keys.SetWithin(id, fields, dialogWait) }
	switch {
	case password != "" && password != kept:
		// Also the one in use that the store has refused so far: desktop.json is about to lose it.
		if err := p.storeWith(set, keep, password); errors.Is(err, keys.ErrNoAnswer) {
			return "", p.locked()
		} else if err != nil {
			return "", fmt.Errorf("The proxy isn't changed, because its password couldn't be kept: %w", err)
		}
	case password == "" && known:
		// With Set and not Remove, which doesn't put back what the store takes out too late.
		if err := set(proxyKey, map[string]string{proxyField: "", "password": "", "for": ""}); errors.Is(err, keys.ErrNoAnswer) {
			return "", p.locked()
		} else if err != nil {
			if emptied {
				return "", fmt.Errorf("The proxy isn't changed, because its password couldn't be removed: %w", err)
			}
			log.Printf("the password of the proxy before couldn't be removed: %v", err) // it goes to no other proxy
		}
	}
	return keep, p.apply(withPassword(keep, password))
}

// userOf is the password part of raw's user, and whether there is one at all.
func userOf(raw string) (password string, given bool) {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return "", false
	}
	return u.User.Password()
}

// start sets the proxy that desktop.json has, or the environment's. Its password is the one in the file, or else the
// store's, which is waited for a moment. What is wrong is returned for the window to say: a password that can't be
// read, or a proxy that isn't a usable URL (the file was edited by hand), which is left out. The caller holds the data
// folder's lock, and nobody writes desktop.json yet.
func (p *desktopProxy) start() (says string) {
	// Before the store is asked, so that an answer that comes just as this stops waiting isn't lost: late waits its
	// turn and then finds the proxy without its password.
	p.changing.Lock()
	defer p.changing.Unlock()
	p.keys.OnLate(func(provider string) {
		if provider == proxyKey {
			p.late()
		}
	})
	if b, err := (prefsFile{dir: p.dir}).Load(); err == nil && b != nil {
		// A save that a crash cut off may have the password.
		left, _ := filepath.Glob(filepath.Join(p.dir, prefsName+".tmp-*"))
		for _, f := range left {
			os.Remove(f)
		}
	}
	raw := savedDesktopPrefs(p.dir).Proxy
	full, unread := raw, error(nil)
	if _, _, has := splitProxy(raw); !has && raw != "" {
		var password string
		password, unread = p.stored(raw)
		full = withPassword(raw, password)
	}
	if err := p.apply(full); err != nil {
		log.Printf("the proxy %s in %s isn't used: %v", redactProxy(raw), prefsName, err)
		p.apply("")
		says = "The proxy in " + prefsName + " isn't used: " + err.Error()
	} else if unread != nil {
		says = "The proxy's password can't be read: " + unread.Error()
	}
	return says
}

// late is called when the user has unlocked the store: a proxy that is asked without its password gets it.
func (p *desktopProxy) late() {
	p.changing.Lock()
	defer p.changing.Unlock()
	p.mu.Lock()
	raw, over := p.raw, p.over
	p.mu.Unlock()
	if _, _, has := splitProxy(raw); !has && raw != "" && !over {
		if password, _ := p.stored(raw); password != "" {
			p.apply(withPassword(raw, password))
		}
	}
	p.move()
}

// ready starts moving the password that desktop.json has, now that the window is there and prefs writes the file.
func (p *desktopProxy) ready(prefs *shell.SharedPrefs) {
	p.mu.Lock()
	p.prefs = prefs
	p.mu.Unlock()
	// The turn is taken here, so that an Ok in the dialog from now on is told to try again and doesn't come first,
	// where the window would wait for the store.
	mine := p.turn()
	go func() {
		if !mine {
			p.changing.Lock()
		}
		defer p.changing.Unlock()
		p.move()
	}()
}

// close ends what would reach the window. A password on its way to the store then stays in desktop.json too, and the
// next launch finishes.
func (p *desktopProxy) close() {
	p.mu.Lock()
	p.over = true
	p.mu.Unlock()
}

// move takes the password that desktop.json has into the store, and then out of the file. The store has read it back
// before the file changes, so a crash between the two leaves it in both, and the next launch finishes. When the store
// refuses, the file stays as it is and the proxy keeps working. The two items of an earlier build become the one.
// The caller holds changing.
func (p *desktopProxy) move() {
	p.mu.Lock()
	prefs, over := p.prefs, p.over
	p.mu.Unlock()
	if prefs == nil || over {
		return
	}
	var raw string
	prefs.View(func(q *shell.Prefs) { raw = q.Desktop.Proxy })
	keep, password, has := splitProxy(raw)
	if !has {
		if _, _, old := p.keys.Get(proxyKey, "for"); !old {
			return
		}
		var err error
		if password, unread := p.stored(keep); password != "" {
			err = p.store(keep, password)
		} else if unread == nil {
			err = p.keys.Set(proxyKey, oldItems)
		}
		if err != nil {
			log.Printf("the proxy's password stays in two items of the store: %v", err)
		}
		return
	}
	err := p.store(keep, password)
	if err == nil {
		prefs.Change(func(q *shell.Prefs) bool {
			same := q.Desktop.Proxy == raw
			if same {
				q.Desktop.Proxy = keep
			}
			return same
		})
		if prefs.Save() != nil {
			err = errors.New(prefsName + " couldn't be written without it")
		}
	}
	if err != nil {
		text := "The proxy's password stays in " + prefsName + ", as plain text: " + err.Error()
		log.Print(text)
		p.mu.Lock()
		over = p.over
		p.mu.Unlock()
		if !over {
			p.say(text)
		}
	}
}
