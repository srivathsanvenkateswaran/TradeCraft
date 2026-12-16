// Package keys keeps the user's API keys, and the desktop app's proxy password, in the operating system's
// credential store: the login keychain on macOS, the Credential Manager on Windows, the Secret Service on
// Linux. Where there is none (a server, a container, many tiling window managers) they are in
// data/secrets.json, readable by its owner only.
//
// An item is one field of one provider, under the service "TradeCraft <data folder id>", so that two data
// folders keep apart. secrets.json is there in both cases: it lists which fields the credential store has,
// since the stores can't be asked for that everywhere, and a folder that never had a key asks the store
// nothing. It also lists the items that may still be in the store after a Set that was given up, so that a
// Remove takes them out.
//
// A store may show the user a question and answer minutes later. It gets one call at a time, so it never shows
// two, and nobody who wants a key waits longer than a moment: the answer is used when it comes.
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
	FromFile  = "file"       // secrets.json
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
	Patient bool                // Get waits for a user who has to unlock the store, as a command in a terminal can
	// ReadOnly never changes the folder: secrets.json's rights are left as they are, and Set and Remove fail. It is
	// for another folder's keys, which an import reads (internal/importhome).
	ReadOnly bool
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

// StoreInTests is AllowOSInTests with a store of the test's own, which may fail or hang. wait is how long its answers
// are waited for, 0 for as long as the app does.
func StoreInTests(s osStore, wait time.Duration) (restore func()) {
	allowed, was, get, set := AllowOSInTests(), system, getWait, setWait
	system = s
	if wait > 0 {
		getWait, setWait = wait, wait
	}
	return func() { system, getWait, setWait = was, get, set; allowed() }
}

// How long a call of the credential store is waited for. A Set may wait for the user to unlock the keychain; a
// Get has a chart or a starting app behind it.
var (
	getWait = 1500 * time.Millisecond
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
	patient bool
	os      osStore
	turn    chan struct{} // holds one element while a call of the store is under way

	writing sync.Mutex // one Set or Remove at a time, taken before mu

	saving sync.Mutex // one write of the file, taken after mu
	closed bool       // Close has run (under saving)

	mu      sync.Mutex // never held during a call of the store
	now     func() time.Time
	doc     *secrets // secrets.json as it was last read or written
	stamp   stamp    // of the file doc is
	checked time.Time
	broken  error               // secrets.json couldn't be read: nothing is written over it
	cache   map[string]string   // values read from the store, by item
	reads   map[string]*reading // the reads that are under way or wait for their turn, by item
	hung    int                 // calls that nobody waits for any more and that haven't come back
	refused int                 // how many calls the store has refused
	tries   map[string]int      // the number of the last Set or Remove of an item
	missing bool                // the session has no credential store, as a call found out
	down    time.Time           // the store isn't asked until then
	err     error               // why, until a call works again
	late    []func(provider string)
}

// reading is one read of the store. v and err are there once done is closed.
type reading struct {
	done chan struct{}
	v    string
	err  error
	slow bool // somebody stopped waiting for it
}

// Open reads which keys dataDir has. It asks the credential store nothing. On an error (a secrets.json that
// can't be read) the Keys are still usable: they have the environment's, and refuse to write.
func Open(opt Options) (*Keys, error) {
	k := &Keys{dir: opt.DataDir, service: "TradeCraft " + opt.ID, env: opt.Env, noOS: opt.NoOS, patient: opt.Patient,
		os: system, turn: make(chan struct{}, 1), now: time.Now, doc: &secrets{},
		cache: map[string]string{}, reads: map[string]*reading{}, tries: map[string]int{}}
	if k.env == nil {
		k.env = os.Getenv
		if testing.Testing() {
			k.env = func(string) string { return "" } // a test never sees the keys of whoever runs it
		}
	}
	if k.env(StoreEnv) == BackendFile || testing.Testing() && !osInTests {
		k.noOS = true
	}
	if opt.ReadOnly {
		k.closed = true
	} else {
		closeFile(k.file())
	}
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

// OnLate has fn called when a value comes from the store that a Get had stopped waiting for: the user unlocked the
// keychain. Not on the caller's goroutine.
func (k *Keys) OnLate(fn func(provider string)) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.late = append(k.late, fn)
}

// Get is a field's value and where it is from (FromEnv, FromStore or FromFile).
func (k *Keys) Get(provider, field string) (value, from string, ok bool) {
	if v := strings.TrimSpace(k.env(EnvName(provider, field))); v != "" {
		return v, FromEnv, true
	}
	return k.stored(provider, field)
}

// Stored is a field's stored value, from the credential store or secrets.json, never from the environment: what
// an import copies into another folder's store (internal/importhome).
func (k *Keys) Stored(provider, field string) (string, bool) {
	v, _, ok := k.stored(provider, field)
	return v, ok
}

// Fields is provider's stored fields, in order: those that the credential store has and those that secrets.json has.
func (k *Keys) Fields(provider string) []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	fields := slices.Clone(k.doc.Store[provider])
	for f := range k.doc.Keys[provider] {
		if !slices.Contains(fields, f) {
			fields = append(fields, f)
		}
	}
	slices.Sort(fields)
	return fields
}

func (k *Keys) stored(provider, field string) (value, from string, ok bool) {
	k.mu.Lock()
	if k.now().Sub(k.checked) >= recheck {
		k.read()
	}
	inStore := slices.Contains(k.doc.Store[provider], field)
	v, ok := k.doc.Keys[provider][field]
	k.mu.Unlock()
	if !inStore {
		if !ok {
			return "", "", false
		}
		return v, FromFile, true
	}
	if k.noOS {
		return "", "", false
	}
	wait := getWait
	if k.patient {
		wait = setWait
	}
	v, err := k.osGet(item(provider, field), wait, false)
	if err != nil {
		return "", "", false
	}
	return v, FromStore, true
}

// osGet reads an item from the credential store, at most once at a time, and waits for it at most wait. One that
// is under way or has failed within the last minute isn't asked again, unless anew is set.
func (k *Keys) osGet(it string, wait time.Duration, anew bool) (string, error) {
	k.mu.Lock()
	if v, ok := k.cache[it]; ok {
		k.mu.Unlock()
		return v, nil
	}
	if !anew && (k.hung > 0 || k.now().Before(k.down)) {
		k.mu.Unlock()
		return "", errSlow
	}
	r := k.reads[it]
	if r == nil {
		r = &reading{done: make(chan struct{})}
		k.reads[it] = r
		go k.readItem(it, r, k.refused)
	}
	k.mu.Unlock()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-r.done:
		return r.v, r.err
	case <-t.C:
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	select {
	case <-r.done:
		return r.v, r.err
	default:
	}
	if !r.slow {
		r.slow = true
		k.hung++
	}
	k.fail(errSlow)
	return "", errSlow
}

// readItem is the read itself. refused is how many calls the store had refused when it was wanted: one more since
// says that the user doesn't want to be asked again.
func (k *Keys) readItem(it string, r *reading, refused int) {
	k.turn <- struct{}{}
	k.mu.Lock()
	ask := k.refused == refused
	k.mu.Unlock()
	v, err := "", errRefused
	if ask {
		v, err = k.os.Get(k.service, it)
	}
	k.mu.Lock()
	delete(k.reads, it)
	if r.slow {
		k.hung--
	}
	switch {
	case err == nil:
		k.down, k.err, k.cache[it] = time.Time{}, nil, v
	case errors.Is(err, keyring.ErrNotFound): // removed by hand, in Keychain Access: not set
		k.down, k.err = time.Time{}, nil
	case ask:
		k.refused++
		k.fail(err)
	}
	r.v, r.err = v, err
	close(r.done)
	var tell []func(string)
	if r.slow && err == nil {
		tell = slices.Clone(k.late)
	}
	k.mu.Unlock()
	<-k.turn
	provider, _, _ := strings.Cut(it, "/")
	for _, fn := range tell {
		fn(provider)
	}
}

// fail notes that the store didn't answer, and why, which is logged once (caller holds mu).
func (k *Keys) fail(err error) {
	k.down = k.now().Add(downFor)
	if k.err == nil {
		k.err = fmt.Errorf("your keys can't be read: %s", describe(err))
		log.Printf("%v", k.err)
	}
}

// change runs fn, which changes the store, when its turn comes, and waits for both at most wait. After that the
// answer is errSlow, and late is called once fn came back, in the same turn, with what it answered. When the wait
// was over before the turn came, fn doesn't run and late gets errSlow. late's own answer, when it has one, runs
// after the turn.
func (k *Keys) change(fn func() error, late func(error) (after func()), wait time.Duration) error {
	ch, gaveUp := make(chan error), make(chan struct{})
	go func() {
		k.turn <- struct{}{}
		err := errSlow
		select {
		case <-gaveUp:
		default:
			err = fn()
		}
		select {
		case ch <- err:
			<-k.turn
			return
		case <-gaveUp:
		}
		after := late(err)
		k.mu.Lock()
		k.hung--
		k.down = time.Time{}
		k.mu.Unlock()
		<-k.turn
		if after != nil {
			after()
		}
	}()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case err := <-ch:
		return err
	case <-t.C:
	}
	k.mu.Lock()
	k.hung++
	k.mu.Unlock()
	close(gaveUp)
	return errSlow
}

// Set stores fields of provider; an empty value takes the field away. Each value is read back before Set
// returns. When one can't be stored, the ones before it are put back as they were, and the error says why:
// half of a new key pair would stop the old one. A store that answers after Set gave up has its change undone.
func (k *Keys) Set(provider string, fields map[string]string) error {
	_, err := k.set(provider, fields, nil, 0)
	return err
}

// SetWithin is Set for a caller that can't wait for the user, such as a window's frame: it gives up after about
// within, and the error is ErrNoAnswer then. What the store does later is undone, as for Set.
func (k *Keys) SetWithin(provider string, fields map[string]string, within time.Duration) error {
	_, err := k.set(provider, fields, nil, within)
	return err
}

// SetNew is Set for a provider that has no key yet, and leaves one that has it alone: a key is there when all the
// need fields are stored. Its other fields, settings like a feed, stay as they are when they are stored.
func (k *Keys) SetNew(provider string, need []string, fields map[string]string) (stored bool, err error) {
	return k.set(provider, fields, need, 0)
}

// set is Set and its like. within is how long all of it may take, 0 for setWait at every call of the store.
func (k *Keys) set(provider string, fields map[string]string, need []string, within time.Duration) (bool, error) {
	if !nameRe.MatchString(provider) {
		return false, errors.New("that isn't a provider's name")
	}
	clean := map[string]string{}
	for f, v := range fields {
		v = strings.TrimSpace(v)
		switch {
		case !nameRe.MatchString(f):
			return false, fmt.Errorf("%s has no such field", provider)
		case len(v) > maxValue:
			return false, fmt.Errorf("%s's %s is too long for a key (over %d bytes)", provider, f, maxValue)
		case !utf8.ValidString(v) || strings.ContainsFunc(v, unicode.IsControl):
			return false, fmt.Errorf("%s's %s has characters a key can't have", provider, f)
		}
		clean[f] = v
	}
	left := func() time.Duration { return setWait }
	if within > 0 {
		end := time.Now().Add(within)
		left = func() time.Duration { return max(time.Until(end), 0) }
		for !k.writing.TryLock() { // another change may be waiting for the user
			if left() == 0 {
				return false, notStored(errSlow)
			}
			time.Sleep(5 * time.Millisecond)
		}
	} else {
		k.writing.Lock()
	}
	defer k.writing.Unlock()
	k.mu.Lock()
	err := k.writable()
	before, useOS := k.doc, k.hasOS()
	k.mu.Unlock()
	if err != nil {
		return false, err
	}
	if len(need) > 0 {
		if !slices.ContainsFunc(need, func(f string) bool { return !before.has(provider, f) }) {
			return false, nil
		}
		for f := range clean {
			if !slices.Contains(need, f) && before.has(provider, f) {
				delete(clean, f)
			}
		}
	}
	if useOS {
		err := k.setOS(provider, clean, before, left)
		if !errors.Is(err, errNoStore) {
			return err == nil, err
		}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.missing = k.missing || useOS
	doc := k.doc.clone()
	for f, v := range clean {
		if slices.Contains(doc.Store[provider], f) {
			doc.leave(provider, f) // the store's copy is out of use, and still there
		}
		doc.setValue(provider, f, v)
	}
	err = k.write(doc)
	return err == nil, err
}

// errNoStore is setOS's answer when the session turns out to have no credential store.
var errNoStore = errors.New("no credential store")

// setOS is Set in the credential store; before is what the file says now, and left how long the
// next call is waited for (caller holds writing).
func (k *Keys) setOS(provider string, fields map[string]string, before *secrets, left func() time.Duration) error {
	old := map[string]string{} // the values of the fields the store had, to put back
	for f := range fields {
		if !slices.Contains(before.Store[provider], f) {
			continue
		}
		v, err := k.osGet(item(provider, f), left(), true)
		if err == nil {
			old[f] = v
		} else if !errors.Is(err, keyring.ErrNotFound) {
			return notStored(err)
		}
	}
	// The names first: an item that a crash leaves in the store is listed, so it can be removed. Until the
	// values are there the old ones are used.
	listed := before.clone()
	for f, v := range fields {
		if v != "" {
			listed.list(provider, f)
		}
	}
	k.mu.Lock()
	err := k.write(listed)
	if err == nil {
		k.doc = before
	}
	k.mu.Unlock()
	if err != nil {
		return err
	}

	names := slices.Sorted(maps.Keys(fields))
	try := k.tryOf(provider, names)
	var done []string
	// undo puts the fields that were tried back, and is called in the store's turn. It tells which new items are
	// still there.
	undo := func() (stay []string) {
		for _, f := range done {
			it := item(provider, f)
			if v, had := old[f]; had {
				k.os.Set(k.service, it, v)
			} else if fields[f] != "" {
				if err := k.os.Delete(k.service, it); err != nil && !errors.Is(err, keyring.ErrNotFound) {
					stay = append(stay, f)
				}
			}
		}
		return stay
	}
	for _, f := range names {
		it, v := item(provider, f), fields[f]
		if v == "" && !slices.Contains(before.Store[provider], f) && !slices.Contains(before.Left[provider], f) {
			continue
		}
		done = append(done, f)
		err := k.change(func() error {
			if v == "" {
				return gone(k.os.Delete(k.service, it))
			}
			// macOS's tool can say it stored an item and not have it, so it is read back.
			if err := k.os.Set(k.service, it, v); err != nil {
				return err
			}
			if got, err := k.os.Get(k.service, it); err != nil || got != v {
				return errNotKept
			}
			return nil
		}, func(error) func() {
			stay := undo()
			return func() { k.settle(provider, try, stay, done) }
		}, left())
		if err == nil {
			continue
		}
		// What isn't known to be out of the store is listed as left there.
		stay := done
		if !errors.Is(err, errSlow) {
			var still []string
			if k.change(func() error { still = undo(); return nil }, func(error) func() { return nil }, max(left(), time.Second)) == nil {
				stay = still
			}
		}
		k.mu.Lock()
		doc := before.clone()
		for _, f := range stay {
			if fields[f] != "" && !slices.Contains(before.Store[provider], f) {
				doc.leave(provider, f)
			}
		}
		for f, v := range old {
			k.cache[item(provider, f)] = v
		}
		werr := k.write(doc)
		k.mu.Unlock()
		if noStore(err) && len(before.Store) == 0 && werr == nil {
			return errNoStore
		}
		return notStored(err)
	}
	after := listed.clone()
	for f, v := range fields {
		if v == "" {
			after.unlist(provider, f)
		}
		after.unleave(provider, f)
		after.setValue(provider, f, "") // the copy the file had from before there was a store
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	for f, v := range fields {
		if v == "" {
			delete(k.cache, item(provider, f))
		} else {
			k.cache[item(provider, f)] = v
		}
	}
	k.down, k.err = time.Time{}, nil
	if after.equal(listed) {
		k.doc = after
		return nil
	}
	return k.write(after)
}

var (
	errNotKept = errors.New("not kept")
	errRefused = errors.New("refused")
)

// gone is the answer of a Delete, for which an item that isn't there is removed.
func gone(err error) error {
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// tryOf numbers a change of provider's fields.
func (k *Keys) tryOf(provider string, fields []string) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	n := 0
	for _, f := range fields {
		n = max(n, k.tries[item(provider, f)]+1)
	}
	for _, f := range fields {
		k.tries[item(provider, f)] = n
	}
	return n
}

// settle notes what a change that came back late has left of the fields it tried: the others aren't in the store.
// A field that was changed again since is that change's to note.
func (k *Keys) settle(provider string, try int, left, tried []string) {
	k.writing.Lock()
	defer k.writing.Unlock()
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.writable() != nil {
		return
	}
	doc := k.doc.clone()
	for _, f := range tried {
		if k.tries[item(provider, f)] == try && !slices.Contains(left, f) {
			doc.unleave(provider, f)
		}
	}
	if !doc.equal(k.doc) {
		k.write(doc) // the file is as it was on an error, and lists too much rather than too little
	}
}

// Remove takes every stored field of provider away, from the store and from the file, and with them the items that
// a Set which was given up may have left. declared is the fields the provider can have: they are taken out of the
// store whether or not the file lists them. What the store doesn't give up stays listed, and the error says so.
func (k *Keys) Remove(provider string, declared ...string) error {
	k.writing.Lock()
	defer k.writing.Unlock()
	k.mu.Lock()
	err := k.writable()
	before, useOS := k.doc, k.hasOS()
	k.mu.Unlock()
	if err != nil {
		return err
	}
	known := slices.Concat(before.Store[provider], before.Left[provider])
	names := known
	for _, f := range declared {
		if useOS && !slices.Contains(names, f) {
			names = append(names, f)
		}
	}
	if len(names) == 0 && len(before.Keys[provider]) == 0 {
		return nil
	}
	doc := before.clone()
	delete(doc.Keys, provider)
	try := k.tryOf(provider, names)
	var failed error
	for _, f := range names {
		if !useOS {
			failed = errors.New("the key is in the credential store too, which this run doesn't use: remove it again without " + StoreEnv + "=file")
			doc.leave(provider, f)
			continue
		}
		it := item(provider, f)
		if errors.Is(failed, errSlow) {
			break
		}
		err := k.change(func() error { return gone(k.os.Delete(k.service, it)) }, func(err error) func() {
			if err != nil {
				return nil
			}
			k.mu.Lock()
			delete(k.cache, it)
			k.mu.Unlock()
			return func() { k.settleRemoved(provider, try, f) }
		}, setWait)
		if err != nil {
			if noStore(err) && !slices.Contains(known, f) {
				continue
			}
			failed = err
			continue
		}
		k.mu.Lock()
		delete(k.cache, it)
		k.mu.Unlock()
		doc.unlist(provider, f)
		doc.unleave(provider, f)
	}
	if useOS && failed != nil {
		failed = fmt.Errorf("the key is still in the store: %s", describe(failed))
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if !doc.equal(before) {
		if err := k.write(doc); err != nil {
			return err
		}
	}
	return failed
}

// settleRemoved takes a field off the lists that the store gave up after Remove had stopped waiting.
func (k *Keys) settleRemoved(provider string, try int, field string) {
	k.writing.Lock()
	defer k.writing.Unlock()
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.tries[item(provider, field)] != try || k.writable() != nil {
		return
	}
	doc := k.doc.clone()
	doc.unlist(provider, field)
	doc.unleave(provider, field)
	k.write(doc)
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

// Mask is a value as it may be shown: its first two and last four characters, only the last four of one shorter
// than 16, and nothing of one shorter than 12.
func Mask(v string) string {
	r := []rune(v)
	switch {
	case len(r) == 0:
		return ""
	case len(r) < 12:
		return maskDots
	case len(r) < 16:
		return maskDots + string(r[len(r)-4:])
	}
	return string(r[:2]) + maskDots + string(r[len(r)-4:])
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// item is the store's name for a field.
func item(provider, field string) string { return provider + "/" + field }

// errSlow is a call of the store that wasn't waited for any longer.
var errSlow = errors.New("no answer")

// ErrNoAnswer is what an error Is when the store didn't answer in time: it may be asking the user to unlock it.
var ErrNoAnswer = errSlow

// storeError is a failed change in our words, which tells ErrNoAnswer apart.
type storeError struct {
	text string
	slow bool
}

func (e *storeError) Error() string        { return e.text }
func (e *storeError) Is(target error) bool { return e.slow && target == ErrNoAnswer }

func notStored(err error) error {
	return &storeError{"nothing was stored: " + describe(err), errors.Is(err, errSlow)}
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
