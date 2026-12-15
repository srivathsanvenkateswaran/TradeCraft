package keys

import (
	"testing"
	"time"
)

// A Set given up after its wait, whose prompt the user answers later: nothing of it stays in the store.
func TestALateSetLeavesNothingBehind(t *testing.T) {
	f := withFake(t)
	waits(t, 30*time.Millisecond, 30*time.Millisecond)
	k := open(t, t.TempDir())
	answered := make(chan struct{})
	f.on(&f.set, func(string) error { <-answered; return nil })
	if k.Set("finnhub", map[string]string{"key": "late"}) == nil {
		t.Fatal("no error")
	}
	f.on(&f.set, nil)
	close(answered)
	time.Sleep(50 * time.Millisecond)
	soon(t, "the late item is taken out again", func() bool { return len(f.kept()) == 0 })
	if _, _, ok := k.Get("finnhub", "key"); ok {
		t.Error("the key counts as set")
	}
}

// With a key from before, the late one is replaced by it again: what Set said wasn't stored isn't used.
func TestALateSetPutsTheOldKeyBack(t *testing.T) {
	f := withFake(t)
	dir := t.TempDir()
	k := open(t, dir)
	if err := k.Set("finnhub", map[string]string{"key": "old"}); err != nil {
		t.Fatal(err)
	}
	waits(t, 30*time.Millisecond, 30*time.Millisecond)
	answered := make(chan struct{})
	f.on(&f.set, func(string) error { <-answered; return nil })
	if k.Set("finnhub", map[string]string{"key": "late"}) == nil {
		t.Fatal("no error")
	}
	f.on(&f.set, nil)
	close(answered)
	time.Sleep(50 * time.Millisecond)
	soon(t, "the old key is back", func() bool { return f.kept()["finnhub/key"] == "old" })
	if v, _, _ := open(t, dir).Get("finnhub", "key"); v != "old" {
		t.Errorf("the next start has %q", v)
	}
}

// The process ends before the user answers: the file still says that an item may be there, and the next
// remove takes it out.
func TestRemoveTakesOutWhatMayBeThere(t *testing.T) {
	f := withFake(t)
	waits(t, 30*time.Millisecond, 30*time.Millisecond)
	dir := t.TempDir()
	answered := make(chan struct{})
	f.on(&f.set, func(string) error { <-answered; return nil })
	if open(t, dir).Set("finnhub", map[string]string{"key": "late"}) == nil {
		t.Fatal("no error")
	}
	f.mu.Lock() // what the prompt's answer leaves when nobody is there to undo it
	f.values["TradeCraft 0123456789ab|finnhub/key"] = "late"
	f.mu.Unlock()
	f.on(&f.set, nil)
	if err := open(t, dir).Remove("finnhub"); err != nil {
		t.Fatal(err)
	}
	if len(f.kept()) != 0 {
		t.Errorf("Remove says it is done, and the store has %v", f.kept())
	}
	f.on(&f.del, func(string) error { return errLocked })
	close(answered)
}

// TC_KEY_STORE=file after a key was kept in the store: the store's copy isn't forgotten.
func TestTheFileDoesntHideTheStoresCopy(t *testing.T) {
	f := withFake(t)
	dir := t.TempDir()
	if err := open(t, dir).Set("finnhub", map[string]string{"key": "in-the-store"}); err != nil {
		t.Fatal(err)
	}
	file := fileOnly(t, dir)
	if err := file.Set("finnhub", map[string]string{"key": "in-the-file"}); err != nil {
		t.Fatal(err)
	}
	if v, _, _ := file.Get("finnhub", "key"); v != "in-the-file" {
		t.Errorf("Get gives %q", v)
	}
	if v, _, _ := open(t, dir).Get("finnhub", "key"); v != "in-the-file" {
		t.Errorf("with the store again Get gives %q, not the newer key", v)
	}
	if err := file.Remove("finnhub"); err == nil {
		t.Error("Remove says it is done, with a copy in the store")
	}
	if _, _, ok := file.Get("finnhub", "key"); ok {
		t.Error("the file's copy is still there")
	}
	if err := open(t, dir).Remove("finnhub"); err != nil || len(f.kept()) != 0 {
		t.Errorf("with the store again: %v, it has %v", err, f.kept())
	}
}

// One question to the user at a time: a read that hangs isn't asked again a minute later, and its answer counts
// when it comes.
func TestNoSecondReadWhileOneHangs(t *testing.T) {
	f := withFake(t)
	dir := t.TempDir()
	open(t, dir).Set("finnhub", map[string]string{"key": "made-up"})
	waits(t, 20*time.Millisecond, time.Second)
	before := f.reads()
	answered := make(chan struct{})
	f.on(&f.get, func(string) error { <-answered; return nil })
	k := open(t, dir)
	for range 4 {
		k.Get("finnhub", "key")
		k.mu.Lock()
		was := k.now()
		k.now = func() time.Time { return was.Add(2 * time.Minute) }
		k.mu.Unlock()
	}
	if n := f.reads() - before; n != 1 {
		t.Errorf("%d reads are waiting for the user", n)
	}
	close(answered)
	soon(t, "the key is there once the user answered", func() bool { v, _, _ := k.Get("finnhub", "key"); return v == "made-up" })
}

// A read that waits holds up nobody who asks for a key that is known.
func TestAReadThatWaitsHoldsNobodyUp(t *testing.T) {
	f := withFake(t)
	dir := t.TempDir()
	first := open(t, dir)
	first.Set("finnhub", map[string]string{"key": "made-up"})
	first.Set("tiingo", map[string]string{"token": "made-up-too"})
	k := open(t, dir)
	k.Get("tiingo", "token")
	waits(t, time.Second, time.Second)
	asked, answered := make(chan struct{}), make(chan struct{})
	defer close(answered)
	f.on(&f.get, func(string) error { close(asked); <-answered; return nil })
	go k.Get("finnhub", "key")
	<-asked
	start := time.Now()
	if v, _, _ := k.Get("tiingo", "token"); v != "made-up-too" || time.Since(start) > 300*time.Millisecond {
		t.Errorf("%q after %v", v, time.Since(start))
	}
}

// A store that doesn't answer is waited for once: undoing what it didn't do isn't waited for as well.
func TestASetThatTimesOutWaitsOnce(t *testing.T) {
	f := withFake(t)
	// A wait long enough that waiting twice can't be taken for a slow runner's once.
	waits(t, time.Second, time.Second)
	answered := make(chan struct{})
	defer close(answered)
	hang := func(string) error { <-answered; return errLocked }
	f.set, f.get, f.del = hang, hang, hang
	k := open(t, t.TempDir())
	start := time.Now()
	k.Set("alpaca", map[string]string{"keyId": "a", "secretKey": "b", "feed": "iex"})
	if d := time.Since(start); d > 1600*time.Millisecond {
		t.Errorf("it took %v, with a wait of 1s", d)
	}
}

// A setting stored on its own isn't the key: the pair in feeds.json is moved beside it.
func TestImportTakesAPairBesideASetting(t *testing.T) {
	mock(t)
	dir := t.TempDir()
	k := open(t, dir)
	k.Set("alpaca", map[string]string{"feed": "iex"})
	feeds(t, dir, allThree)
	if _, err := ImportFeeds(k, dir); err != nil {
		t.Fatal(err)
	}
	// The setting that was stored here is the newer one.
	wantKeys(t, k, map[string]string{"alpaca/keyId": "PKMADEUPKEYID", "alpaca/secretKey": "made-up-secret", "alpaca/feed": "iex"})
}
