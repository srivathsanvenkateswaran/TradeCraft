package keys

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

func TestSetGetRemove(t *testing.T) {
	mock(t)
	dir := t.TempDir()
	k := open(t, dir)
	if _, _, ok := k.Get("finnhub", "key"); ok {
		t.Fatal("a key in an empty store")
	}
	if err := k.Set("finnhub", map[string]string{"key": "made-up-value-0001"}); err != nil {
		t.Fatal(err)
	}
	if v, from, ok := k.Get("finnhub", "key"); v != "made-up-value-0001" || from != FromStore || !ok {
		t.Fatalf("Get: %q %q %v", v, from, ok)
	}
	if got := k.Providers(); len(got) != 1 || got[0] != "finnhub" {
		t.Fatalf("Providers: %v", got)
	}
	// Another start finds it, and the file beside it names the field and never the value.
	if v, _, _ := open(t, dir).Get("finnhub", "key"); v != "made-up-value-0001" {
		t.Fatalf("after a restart: %q", v)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, File)); !bytes.Contains(b, []byte("finnhub")) || bytes.Contains(b, []byte("made-up")) {
		t.Fatalf("%s has %s", File, b)
	}
	if err := k.Remove("finnhub"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := k.Get("finnhub", "key"); ok {
		t.Fatal("still there after Remove")
	}
	if _, err := keyring.Get(k.service, "finnhub/key"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("the store still has it: %v", err)
	}
	if len(k.Providers()) != 0 {
		t.Fatalf("Providers: %v", k.Providers())
	}
}

// An empty value takes one field away and leaves the others.
func TestAnEmptyValueRemovesTheField(t *testing.T) {
	mock(t)
	k := open(t, t.TempDir())
	if err := k.Set("alpaca", map[string]string{"keyId": "a-made-up-id", "feed": "iex"}); err != nil {
		t.Fatal(err)
	}
	if err := k.Set("alpaca", map[string]string{"feed": ""}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := k.Get("alpaca", "feed"); ok {
		t.Error("feed is still set")
	}
	if v, _, _ := k.Get("alpaca", "keyId"); v != "a-made-up-id" {
		t.Errorf("keyId is %q", v)
	}
}

func TestTwoDataFoldersKeepApart(t *testing.T) {
	mock(t)
	env := func(string) string { return "" }
	a, _ := Open(Options{DataDir: t.TempDir(), ID: "aaaa", Env: env})
	b, _ := Open(Options{DataDir: t.TempDir(), ID: "bbbb", Env: env})
	a.Set("fred", map[string]string{"key": "for-a"})
	b.Set("fred", map[string]string{"key": "for-b"})
	if v, _, _ := a.Get("fred", "key"); v != "for-a" {
		t.Errorf("a has %q", v)
	}
	b.Remove("fred")
	if v, _, _ := a.Get("fred", "key"); v != "for-a" {
		t.Errorf("after b's Remove a has %q", v)
	}
}

func TestNoSecretServiceFallsBackToTheFile(t *testing.T) {
	broken(t, keyring.ErrUnsupportedPlatform)
	dir := t.TempDir()
	k := open(t, dir)
	if err := k.Set("finnhub", map[string]string{"key": "made-up-value-0002"}); err != nil {
		t.Fatal(err)
	}
	if k.Backend() != BackendFile {
		t.Errorf("Backend is %q", k.Backend())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, File)); !bytes.Contains(b, []byte("made-up-value-0002")) {
		t.Errorf("%s has %s", File, b)
	}
	if v, _, _ := open(t, dir).Get("finnhub", "key"); v != "made-up-value-0002" {
		t.Errorf("after a restart: %q", v)
	}
}

// A store that is there and refuses (locked, denied) isn't a missing one: the key isn't written to a file
// instead, where the user didn't ask for it.
func TestARefusingStoreIsNotReplacedByTheFile(t *testing.T) {
	broken(t, errLocked)
	dir := t.TempDir()
	k := open(t, dir)
	err := k.Set("finnhub", map[string]string{"key": "made-up-value-0003"})
	if err == nil {
		t.Fatal("no error")
	}
	if _, _, ok := k.Get("finnhub", "key"); ok {
		t.Error("the key counts as set")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, File)); bytes.Contains(b, []byte("made-up-value-0003")) {
		t.Errorf("%s has the value: %s", File, b)
	}
}

func TestNeverTheOS(t *testing.T) {
	f := withFake(t)
	dir := t.TempDir()
	for name, opt := range map[string]Options{
		"NoOS":     {DataDir: dir, ID: "x", NoOS: true, Env: func(string) string { return "" }},
		"variable": {DataDir: t.TempDir(), ID: "x", Env: func(n string) string { return map[string]string{StoreEnv: "file"}[n] }},
	} {
		k, err := Open(opt)
		if err != nil {
			t.Fatal(err)
		}
		if err := k.Set("tiingo", map[string]string{"token": "made-up"}); err != nil {
			t.Fatal(err)
		}
		if v, _, _ := k.Get("tiingo", "token"); v != "made-up" || k.Backend() != BackendFile {
			t.Errorf("%s: %q in %q", name, v, k.Backend())
		}
	}
	if len(f.values) != 0 || f.gets != 0 {
		t.Errorf("the OS's store was asked: %v", f)
	}
}

// Nothing is asked of the OS's store for a folder that never put a key there: a start reads no keychain.
func TestAFreshFolderAsksNothing(t *testing.T) {
	f := withFake(t)
	k := open(t, t.TempDir())
	k.Get("finnhub", "key")
	k.Providers()
	k.Masked("finnhub")
	k.Remove("finnhub")
	if f.gets != 0 {
		t.Errorf("%d reads", f.gets)
	}
}

func TestALockedKeychainIsReportedOnce(t *testing.T) {
	f := withFake(t)
	dir := t.TempDir()
	if err := open(t, dir).Set("finnhub", map[string]string{"key": "made-up", "other": "made-up-too"}); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	f.gets, f.get = 0, func(string) error { return errLocked }
	k := open(t, dir)
	now := time.Now()
	k.now = func() time.Time { return now }
	for range 5 {
		if _, _, ok := k.Get("finnhub", "key"); ok {
			t.Fatal("a locked store gave a key")
		}
		k.Get("finnhub", "other")
	}
	if f.gets != 1 || strings.Count(logged.String(), "\n") != 1 {
		t.Errorf("%d reads, logged %q", f.gets, logged.String())
	}
	if k.Err() == nil {
		t.Error("Err says nothing for Health")
	}
	// Unlocked a minute later, it is read, and the error is over.
	now, f.get = now.Add(2*time.Minute), nil
	if v, _, _ := k.Get("finnhub", "key"); v != "made-up" || k.Err() != nil {
		t.Errorf("after unlocking: %q, %v", v, k.Err())
	}
}

// A store that hangs (a prompt nobody answers) costs one wait, not one per chart.
func TestAHangingStoreIsWaitedForOnce(t *testing.T) {
	f := withFake(t)
	dir := t.TempDir()
	open(t, dir).Set("finnhub", map[string]string{"key": "made-up"})
	release := make(chan struct{})
	defer close(release)
	f.get = func(string) error { <-release; return errLocked }
	old := getWait
	getWait = 30 * time.Millisecond
	defer func() { getWait = old }()
	k := open(t, dir)
	start := time.Now()
	for range 20 {
		k.Get("finnhub", "key")
	}
	if d := time.Since(start); d > 400*time.Millisecond {
		t.Errorf("20 reads took %v", d)
	}
}

// The second field's refusal takes the first one back: half a key pair is worse than the old pair.
func TestAFailedSetKeepsTheOldKey(t *testing.T) {
	f := withFake(t)
	k := open(t, t.TempDir())
	if err := k.Set("alpaca", map[string]string{"keyId": "old-id", "secretKey": "old-secret"}); err != nil {
		t.Fatal(err)
	}
	f.set = func(user string) error {
		if user == "alpaca/secretKey" {
			return errLocked
		}
		return nil
	}
	if err := k.Set("alpaca", map[string]string{"keyId": "new-id", "secretKey": "new-secret"}); err == nil {
		t.Fatal("no error")
	}
	for field, want := range map[string]string{"keyId": "old-id", "secretKey": "old-secret"} {
		if v, _, _ := k.Get("alpaca", field); v != want {
			t.Errorf("%s is %q, want %q", field, v, want)
		}
	}
}

// What `security -i` may do: say it stored an item and not have it. Set reads each one back.
func TestSetReadsBack(t *testing.T) {
	f := withFake(t)
	f.get = func(string) error { return keyring.ErrNotFound }
	if err := open(t, t.TempDir()).Set("finnhub", map[string]string{"key": "made-up"}); err == nil {
		t.Error("a key that isn't in the store counts as stored")
	}
}

// A key the store won't give up stays listed, so that Remove can be tried again, and says so.
func TestARefusedRemoveSaysSo(t *testing.T) {
	f := withFake(t)
	k := open(t, t.TempDir())
	k.Set("finnhub", map[string]string{"key": "made-up"})
	f.del = func(string) error { return errLocked }
	if err := k.Remove("finnhub"); err == nil {
		t.Fatal("no error")
	}
	if len(k.Providers()) != 1 {
		t.Error("the key isn't listed any more, and is still in the store")
	}
	f.del = nil
	if err := k.Remove("finnhub"); err != nil || len(f.values) != 0 {
		t.Errorf("the second try: %v, %v", err, f.values)
	}
}

func TestMask(t *testing.T) {
	for in, want := range map[string]string{
		"PKAB12CD34EF3F2Q": "PK••••••••3F2Q",
		"12345678":         "••••••••",
		"12345678901":      "••••••••",
		"123456789012":     "••••••••9012",
		"123456789012345":  "••••••••2345",
		"":                 "",
	} {
		if got := Mask(in); got != want {
			t.Errorf("Mask(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMasked(t *testing.T) {
	mock(t)
	k := open(t, t.TempDir())
	k.Set("alpaca", map[string]string{"keyId": "PKAB12CD34EF3F2Q", "secretKey": "short"})
	got := k.Masked("alpaca")
	if len(got) != 2 || got["keyId"] != "PK••••••••3F2Q" || got["secretKey"] != "••••••••" {
		t.Errorf("Masked: %v", got)
	}
}

func TestNoKeyInErrors(t *testing.T) {
	const secret = "Zq81mPLx02TtYbV7nHs64KcWdR93eJfGuA5oQi1X" // 40 characters, made up
	says := errors.New("the store couldn't keep " + secret)
	f := withFake(t)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	var errs []error
	k := open(t, t.TempDir())
	f.set = func(string) error { return says }
	errs = append(errs, k.Set("finnhub", map[string]string{"key": secret}))
	f.set = nil
	k.Set("finnhub", map[string]string{"key": secret})
	f.del = func(string) error { return says }
	errs = append(errs, k.Remove("finnhub"))
	f.get = func(string) error { return says }
	fresh := open(t, k.dir)
	fresh.Get("finnhub", "key")
	// A file that can't be written.
	blocked := open(t, filepath.Join(t.TempDir(), "gone"))
	blocked.noOS = true
	errs = append(errs, blocked.Set("finnhub", map[string]string{"key": secret}))
	errs = append(errs, k.Set("finnhub", map[string]string{"key": secret + "\n" + secret}))
	errs = append(errs, k.Set("finnhub", map[string]string{"key": strings.Repeat(secret, 100)}))
	for i, err := range errs {
		if err == nil {
			t.Errorf("error %d is nil", i)
		} else if strings.Contains(err.Error(), secret) {
			t.Errorf("error %d has the key: %v", i, err)
		}
	}
	if strings.Contains(logged.String(), secret) {
		t.Errorf("the log has the key: %s", logged.String())
	}
}

func TestSpacesAroundAKeyAreCut(t *testing.T) {
	mock(t)
	k := open(t, t.TempDir())
	if err := k.Set("finnhub", map[string]string{"key": "  made-up \r\n"}); err != nil {
		t.Fatal(err)
	}
	if v, _, _ := k.Get("finnhub", "key"); v != "made-up" {
		t.Errorf("stored %q", v)
	}
}

// TestTheRealStore writes one item to this machine's own credential store, reads it and removes it. It runs
// only when its variable is set, which the owner does by hand:
//
//	TRADECRAFT_REAL_KEYSTORE=1 go test ./internal/keys/ -run TestTheRealStore -v
func TestTheRealStore(t *testing.T) {
	if os.Getenv("TRADECRAFT_REAL_KEYSTORE") != "1" {
		t.Skip("writes to this machine's real credential store: set TRADECRAFT_REAL_KEYSTORE=1 to run it")
	}
	keyring.MockRestore()
	defer keyring.MockInit()
	k, err := Open(Options{DataDir: t.TempDir(), ID: "test-of-the-real-store", Env: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	defer k.Remove("test")
	const value = "made-up $value `with` 'quotes' \"and\" \\ é"
	if err := k.Set("test", map[string]string{"key": value}); err != nil {
		t.Fatal(err)
	}
	k.Reload()
	if v, _, _ := k.Get("test", "key"); v != value {
		t.Errorf("read back %q", v)
	}
	if k.Backend() == BackendFile && runtime.GOOS != "linux" {
		t.Errorf("Backend is %q", k.Backend())
	}
	if err := k.Remove("test"); err != nil {
		t.Error(err)
	}
	t.Logf("stored, read and removed through %s", k.Backend())
}

// A Set that waits for the user to unlock the keychain doesn't hold up the charts, which read the keys there are.
func TestASetThatWaitsHoldsNobodyUp(t *testing.T) {
	f := withFake(t)
	k := open(t, t.TempDir())
	if err := k.Set("finnhub", map[string]string{"key": "made-up"}); err != nil {
		t.Fatal(err)
	}
	asked, unlock := make(chan struct{}), make(chan struct{})
	f.set = func(string) error { close(asked); <-unlock; return nil }
	done := make(chan error, 1)
	go func() { done <- k.Set("tiingo", map[string]string{"token": "made-up-too"}) }()
	<-asked
	got := make(chan string, 1)
	go func() { v, _, _ := k.Get("finnhub", "key"); got <- v }()
	select {
	case v := <-got:
		if v != "made-up" {
			t.Errorf("Get gives %q", v)
		}
	case <-time.After(2 * time.Second):
		t.Error("Get waits for the Set")
	}
	close(unlock)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if v, _, _ := k.Get("tiingo", "token"); v != "made-up-too" {
		t.Errorf("then %q", v)
	}
}
