package keys

import (
	"errors"
	"os"
	"testing"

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

// fakeOS is a store whose answers a test decides.
type fakeOS struct {
	values map[string]string
	gets   int
	get    func(user string) error
	set    func(user string) error
	del    func(user string) error
}

func (f *fakeOS) Get(service, user string) (string, error) {
	f.gets++
	if f.get != nil {
		if err := f.get(user); err != nil {
			return "", err
		}
	}
	if v, ok := f.values[service+"|"+user]; ok {
		return v, nil
	}
	return "", keyring.ErrNotFound
}

func (f *fakeOS) Set(service, user, v string) error {
	if f.set != nil {
		if err := f.set(user); err != nil {
			return err
		}
	}
	f.values[service+"|"+user] = v
	return nil
}

func (f *fakeOS) Delete(service, user string) error {
	if f.del != nil {
		if err := f.del(user); err != nil {
			return err
		}
	}
	if _, ok := f.values[service+"|"+user]; !ok {
		return keyring.ErrNotFound
	}
	delete(f.values, service+"|"+user)
	return nil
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
