package keys

import (
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

// Every test of this package runs on go-keyring's memory store: the system's own is never read or written
// (TestTheRealStore, which the owner runs by hand, puts it back for itself).
func TestMain(m *testing.M) {
	keyring.MockInit()
	defer AllowOSInTests()()
	os.Exit(m.Run())
}

// mock gives a test an empty memory store.
func mock(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
}

// broken gives a test a store that answers everything with err.
func broken(t *testing.T, err error) {
	t.Helper()
	keyring.MockInitWithError(err)
	t.Cleanup(keyring.MockInit)
}

// fakeOS is a store whose answers a test decides. Its hooks are called without its lock, so they may wait.
type fakeOS struct {
	mu     sync.Mutex
	values map[string]string
	gets   int
	get    func(user string) error
	set    func(user string) error
	del    func(user string) error
}

func (f *fakeOS) hook(h *func(string) error, user string) error {
	f.mu.Lock()
	fn := *h
	f.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn(user)
}

func (f *fakeOS) Get(service, user string) (string, error) {
	f.mu.Lock()
	f.gets++
	f.mu.Unlock()
	if err := f.hook(&f.get, user); err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if v, ok := f.values[service+"|"+user]; ok {
		return v, nil
	}
	return "", keyring.ErrNotFound
}

func (f *fakeOS) Set(service, user, v string) error {
	if err := f.hook(&f.set, user); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.values[service+"|"+user] = v
	return nil
}

func (f *fakeOS) Delete(service, user string) error {
	if err := f.hook(&f.del, user); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.values[service+"|"+user]; !ok {
		return keyring.ErrNotFound
	}
	delete(f.values, service+"|"+user)
	return nil
}

// kept is what the store has, by item.
func (f *fakeOS) kept() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]string{}
	for k, v := range f.values {
		_, it, _ := strings.Cut(k, "|")
		out[it] = v
	}
	return out
}

func (f *fakeOS) reads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.gets
}

// on sets a hook while calls may be under way.
func (f *fakeOS) on(h *func(string) error, fn func(string) error) {
	f.mu.Lock()
	*h = fn
	f.mu.Unlock()
}

// soon waits for something another goroutine does.
func soon(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Errorf("never: %s", what)
}

// waits sets how long calls of the store are waited for, for a test.
func waits(t *testing.T, get, set time.Duration) {
	t.Helper()
	g, s := getWait, setWait
	getWait, setWait = get, set
	t.Cleanup(func() { getWait, setWait = g, s })
}

func withFake(t *testing.T) *fakeOS {
	t.Helper()
	f := &fakeOS{values: map[string]string{}}
	old := system
	system = f
	t.Cleanup(func() { system = old })
	return f
}

var errLocked = errors.New("exit status 36")

func open(t *testing.T, dir string) *Keys {
	t.Helper()
	k, err := Open(Options{DataDir: dir, ID: "0123456789ab", Env: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	return k
}
