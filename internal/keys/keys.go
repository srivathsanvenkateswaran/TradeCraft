// Package keys keeps the user's API keys, and the desktop app's proxy password, in the operating system's
// credential store: the login keychain on macOS, the Credential Manager on Windows, the Secret Service on
// Linux. Where there is none (a server, a container, many tiling window managers) they are in
// data/secrets.json, readable by its owner only.
//
// An item is one field of one provider, under the service "TradeCraft <data folder id>", so that two data
// folders keep apart. secrets.json is there in both cases: it lists which fields the credential store has,
// since the stores can't be asked for that everywhere, and a folder that never had a key asks the store
// nothing.
//
// An environment variable TC_KEY_<PROVIDER>_<FIELD> wins over what is stored.
//
// No value is in an error or a log line of this package. The credential stores' own error texts are never
// passed on: what a store answers isn't ours to vouch for.
package keys

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/zalando/go-keyring"
)

// Where a value came from: Get's second answer.
const (
	FromEnv   = "env"
	FromStore = "store"
	FromFeeds = "feeds.json" // the providers' answer for a key that only data/feeds.json has
)

// The backends' names.
const (
	BackendKeychain = "keychain"
	BackendWindows  = "credential-manager"
	BackendSecret   = "secret-service"
	BackendFile     = "file"
)

// Options is where the keys are.
type Options struct {
	DataDir string              // holds secrets.json; "" reads the environment only
	ID      string              // the data folder's id (instance.DirID(DataDir)), so two folders keep apart
	Env     func(string) string // os.Getenv when nil
	NoOS    bool                // never ask the credential store, as TC_KEY_STORE=file does
}

// osStore is the operating system's credential store.
type osStore interface {
	Get(service, user string) (string, error)
	Set(service, user, value string) error
	Delete(service, user string) error
}

// theKeyring is go-keyring's store of this system.
type theKeyring struct{}

func (theKeyring) Get(service, user string) (string, error) { return keyring.Get(service, user) }
func (theKeyring) Set(service, user, value string) error    { return keyring.Set(service, user, value) }
func (theKeyring) Delete(service, user string) error        { return keyring.Delete(service, user) }

// system and available are the store and whether this session has it. Tests replace them.
var (
	system    osStore = theKeyring{}
	available         = storeAvailable
)

// osInTests is whether a test binary may reach the store: only after AllowOSInTests.
var osInTests bool

// AllowOSInTests lets a test binary use go-keyring, which the test has mocked first (keyring.MockInit).
// Without it no test reaches the machine's own credential store, whichever package starts a server or opens
// a window: they use secrets.json in their temp folder.
func AllowOSInTests() (restore func()) {
	was, wasAvailable := osInTests, available
	osInTests, available = true, func() bool { return true }
	return func() { osInTests, available = was, wasAvailable }
}

// How long a call of the credential store may take. A Set may wait for the user to unlock the keychain.
var (
	getWait = 10 * time.Second
	setWait = 90 * time.Second
)

const (
	recheck  = time.Second // how often Get looks whether another process changed secrets.json
	downFor  = time.Minute // how long a store that failed to answer isn't asked again
	maxValue = 2000        // bytes: macOS's and Windows' stores take about 2,500 of a value
)

// Keys is the key store of one data folder. Its methods may be called on any goroutine. Set and Remove write
// the data folder, so their caller holds its lock.
type Keys struct {
	dir     string
	service string
	env     func(string) string
	noOS    bool
	os      osStore

	writing sync.Mutex // one Set or Remove at a time, taken before mu

	saving sync.Mutex // one write of the file, taken after mu
	closed bool       // Close has run (under saving)

	mu      sync.Mutex
	now     func() time.Time
	doc     *secrets // secrets.json as it was last read or written
	stamp   stamp    // of the file doc is
	checked time.Time
	broken  error             // secrets.json couldn't be read: nothing is written over it
	cache   map[string]string // values read from the store, by item
	missing bool              // the session has no credential store, as a call found out
	down    time.Time         // the store isn't asked until then
	err     error             // why, until a call works again
}

// Open reads which keys dataDir has. It asks the credential store nothing. On an error (a secrets.json that
// can't be read) the Keys are still usable: they have the environment's, and refuse to write.
func Open(opt Options) (*Keys, error) {
	k := &Keys{dir: opt.DataDir, service: "TradeCraft " + opt.ID, env: opt.Env, noOS: opt.NoOS, os: system,
		now: time.Now, cache: map[string]string{}, doc: &secrets{}}
	if k.env == nil {
		k.env = os.Getenv
		if testing.Testing() {
			k.env = func(string) string { return "" } // a test never sees the keys of whoever runs it
		}
	}
	if k.env(StoreEnv) == BackendFile || testing.Testing() && !osInTests {
		k.noOS = true
	}
	closeFile(k.file())
	k.read()
	return k, k.broken
}

// Backend is where a key set now would be kept: "keychain", "credential-manager", "secret-service" or "file".
func (k *Keys) Backend() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.hasOS() {
		return BackendFile
	}
	switch runtime.GOOS {
	case "darwin":
		return BackendKeychain
	case "windows":
		return BackendWindows
	}
	return BackendSecret
}

// hasOS is whether the credential store is to be used (caller holds mu).
func (k *Keys) hasOS() bool { return !k.noOS && !k.missing && available() }

// Err is why the credential store didn't answer, nil when it did. It is kept until the store answers again,
// so that Health says it once and every request doesn't.
func (k *Keys) Err() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.broken != nil {
		return k.broken
	}
	return k.err
}

// Get is a field's value and where it is from (FromEnv or FromStore).
func (k *Keys) Get(provider, field string) (value, from string, ok bool) {
	if v := strings.TrimSpace(k.env(EnvName(provider, field))); v != "" {
		return v, FromEnv, true
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.now().Sub(k.checked) >= recheck {
		k.read()
	}
	v, ok := k.stored(provider, field)
	if !ok {
		return "", "", false
	}
	return v, FromStore, true
}

// stored is the value kept for a field, from the store or from the file (caller holds mu).
func (k *Keys) stored(provider, field string) (string, bool) {
	if !slices.Contains(k.doc.Store[provider], field) {
		v, ok := k.doc.Keys[provider][field]
		return v, ok
	}
	it := item(provider, field)
	if v, ok := k.cache[it]; ok {
		return v, true
	}
	if k.noOS || k.now().Before(k.down) {
		return "", false
	}
	v, err := k.osGet(it)
	if err != nil {
		return "", false
	}
	return v, true
}

// osGet reads an item from the credential store and notes how that went (caller holds mu).
func (k *Keys) osGet(it string) (string, error) {
	v, err := within(getWait, func() (string, error) { return k.os.Get(k.service, it) })
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", err // removed by hand, in Keychain Access: not set
		}
		k.down = k.now().Add(downFor)
		if k.err == nil {
			k.err = fmt.Errorf("your keys can't be read: %s", describe(err))
			log.Printf("%v", k.err)
		}
		return "", err
	}
	k.down, k.err, k.cache[it] = time.Time{}, nil, v
	return v, nil
}

// Set stores fields of provider; an empty value takes the field away. Each value is read back before Set
// returns. When one can't be stored, the ones before it are put back as they were, and the error says why:
// half of a new key pair would stop the old one.
func (k *Keys) Set(provider string, fields map[string]string) error {
	if !nameRe.MatchString(provider) {
		return errors.New("that isn't a provider's name")
	}
	clean := map[string]string{}
	for f, v := range fields {
		v = strings.TrimSpace(v)
		switch {
		case !nameRe.MatchString(f):
			return fmt.Errorf("%s has no such field", provider)
		case len(v) > maxValue:
			return fmt.Errorf("%s's %s is too long for a key (over %d bytes)", provider, f, maxValue)
		case !utf8.ValidString(v) || strings.ContainsFunc(v, unicode.IsControl):
			return fmt.Errorf("%s's %s has characters a key can't have", provider, f)
		}
		clean[f] = v
	}
	k.writing.Lock()
	defer k.writing.Unlock()
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.writable(); err != nil {
		return err
	}
	if k.hasOS() {
		err := k.setOS(provider, clean)
		if !errors.Is(err, errNoStore) {
			return err
		}
		k.missing = true
	}
	doc := k.doc.clone()
	for f, v := range clean {
		doc.unlist(provider, f)
		doc.setValue(provider, f, v)
	}
	return k.write(doc)
}

// errNoStore is setOS's answer when the session turns out to have no credential store.
var errNoStore = errors.New("no credential store")

// setOS is Set in the credential store (caller holds mu).
func (k *Keys) setOS(provider string, fields map[string]string) error {
	before := k.doc
	// The names first: an item that a crash leaves in the store is listed, so it can be removed.
	listed := before.clone()
	for f, v := range fields {
		if v != "" {
			listed.list(provider, f)
		}
	}
	old := map[string]string{} // the values of the fields the store had, to put back
	for f := range fields {
		if slices.Contains(before.Store[provider], f) {
			it := item(provider, f)
			v, ok := k.cache[it]
			if !ok {
				var err error
				if v, err = k.osGet(it); err != nil && !errors.Is(err, keyring.ErrNotFound) {
					return fmt.Errorf("nothing was stored: %s", describe(err))
				} else if err != nil {
					continue
				}
			}
			old[f] = v
		}
	}
	if err := k.write(listed); err != nil {
		return err
	}
	var done []string
	for _, f := range slices.Sorted(maps.Keys(fields)) {
		it, v := item(provider, f), fields[f]
		done = append(done, f)
		var err error
		if v == "" {
			if slices.Contains(before.Store[provider], f) {
				err = k.osDelete(it)
			}
		} else {
			err = k.osSet(it, v)
		}
		if err == nil {
			continue
		}
		for _, f := range done {
			if v, had := old[f]; had {
				k.osSet(item(provider, f), v)
			} else if fields[f] != "" {
				k.osDelete(item(provider, f))
			}
		}
		werr := k.write(before)
		if noStore(err) && len(before.Store) == 0 && werr == nil {
			return errNoStore
		}
		return fmt.Errorf("nothing was stored: %s", describe(err))
	}
	after := listed.clone()
	for f, v := range fields {
		if v == "" {
			after.unlist(provider, f)
		}
		after.setValue(provider, f, "") // the copy the file had from before there was a store
	}
	if after.equal(listed) {
		return nil
	}
	return k.write(after)
}

// osSet stores an item and reads it back: macOS's tool can say it stored one and not have it. The store may ask
// the user to unlock it first, so mu is let go meanwhile and the others go on with the keys there are (caller
// holds writing and mu).
func (k *Keys) osSet(it, v string) error {
	k.mu.Unlock()
	_, err := within(setWait, func() (string, error) { return "", k.os.Set(k.service, it, v) })
	got := ""
	if err == nil {
		got, err = within(getWait, func() (string, error) { return k.os.Get(k.service, it) })
	}
	k.mu.Lock()
	delete(k.cache, it)
	if err != nil {
		return err
	}
	if got != v {
		return errNotKept
	}
	k.cache[it], k.down, k.err = v, time.Time{}, nil
	return nil
}

var errNotKept = errors.New("not kept")

// osDelete removes an item; one that isn't there is removed (caller holds writing and mu, as for osSet).
func (k *Keys) osDelete(it string) error {
	k.mu.Unlock()
	_, err := within(setWait, func() (string, error) { return "", k.os.Delete(k.service, it) })
	k.mu.Lock()
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	delete(k.cache, it)
	return nil
}

// Remove takes every stored field of provider away, from the store and from the file. One that the store
// doesn't give up stays listed, and the error says so.
func (k *Keys) Remove(provider string) error {
	k.writing.Lock()
	defer k.writing.Unlock()
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.doc.Store[provider]) == 0 && len(k.doc.Keys[provider]) == 0 && k.broken == nil {
		k.read()
		if len(k.doc.Store[provider]) == 0 && len(k.doc.Keys[provider]) == 0 && k.broken == nil {
			return nil
		}
	}
	if err := k.writable(); err != nil {
		return err
	}
	doc := k.doc.clone()
	var failed error
	for _, f := range slices.Clone(doc.Store[provider]) {
		if k.noOS {
			failed = errors.New("the key is in the credential store, which this run doesn't use")
			continue
		}
		if err := k.osDelete(item(provider, f)); err != nil {
			failed = fmt.Errorf("the key is still in the store: %s", describe(err))
			continue
		}
		doc.unlist(provider, f)
	}
	delete(doc.Keys, provider)
	if err := k.write(doc); err != nil {
		return err
	}
	return failed
}

// Masked is provider's stored fields, each as Mask shows it.
func (k *Keys) Masked(provider string) map[string]string {
	k.mu.Lock()
	fields := slices.Clone(k.doc.Store[provider])
	for f := range k.doc.Keys[provider] {
		fields = append(fields, f)
	}
	k.mu.Unlock()
	out := map[string]string{}
	for _, f := range fields {
		if v, _, ok := k.Get(provider, f); ok {
			out[f] = Mask(v)
		}
	}
	return out
}

// Providers is the providers with a stored field, in order. Those that only the environment has aren't
// among them: their fields' names are the providers' to know.
func (k *Keys) Providers() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	set := map[string]bool{}
	for p := range k.doc.Store {
		set[p] = true
	}
	for p := range k.doc.Keys {
		set[p] = true
	}
	return slices.Sorted(maps.Keys(set))
}

// Close ends writing: the process is about to free the data folder for the next one. Keys are still read, and a
// Set or Remove fails from here on. It doesn't wait for one that waits for the user; a write of the file that is
// under way ends first.
func (k *Keys) Close() {
	k.saving.Lock()
	k.closed = true
	k.saving.Unlock()
}

// Reload forgets what was read, so that the next Get asks the store again.
func (k *Keys) Reload() {
	k.mu.Lock()
	defer k.mu.Unlock()
	clear(k.cache)
	k.down = time.Time{}
	k.read()
}

// maskDots stands for what Mask leaves out, however long it is.
const maskDots = "••••••••"

// Mask is a value as it may be shown: its first two and last four characters, and nothing of one shorter
// than 12.
func Mask(v string) string {
	r := []rune(v)
	switch {
	case len(r) == 0:
		return ""
	case len(r) < 12:
		return maskDots
	}
	return string(r[:2]) + maskDots + string(r[len(r)-4:])
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// item is the store's name for a field.
func item(provider, field string) string { return provider + "/" + field }

// errSlow is a call of the store that didn't come back.
var errSlow = errors.New("no answer")

// within runs fn and waits for it at most d. A store that shows a question to the user answers when the user
// does, which may be never.
func within(d time.Duration, fn func() (string, error)) (string, error) {
	type answer struct {
		v   string
		err error
	}
	ch := make(chan answer, 1)
	go func() {
		v, err := fn()
		ch <- answer{v, err}
	}()
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case a := <-ch:
		return a.v, a.err
	case <-t.C:
		return "", errSlow
	}
}

// storeName is the credential store in a sentence.
func storeName() string {
	switch runtime.GOOS {
	case "darwin":
		return "the login keychain"
	case "windows":
		return "the Credential Manager"
	}
	return "the Secret Service"
}

// describe is a store's error in our words. The store's own text isn't repeated: it could quote the value.
func describe(err error) string {
	const file = ". " + StoreEnv + "=file keeps keys in secrets.json instead"
	switch {
	case errors.Is(err, errSlow):
		return storeName() + " didn't answer" + file
	case errors.Is(err, keyring.ErrSetDataTooBig):
		return "it is too long for " + storeName()
	case errors.Is(err, errNotKept), errors.Is(err, keyring.ErrNotFound):
		return storeName() + " didn't keep it" + file
	}
	return storeName() + " refused; it may be locked" + file
}
