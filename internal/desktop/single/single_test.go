package single

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/instance"
)

// hold makes the test the writer of dir. With a handler it announces a server that answers with it.
func hold(t *testing.T, dir string, h http.HandlerFunc) (url string) {
	t.Helper()
	w, err := instance.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Release)
	if h == nil {
		return ""
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	if err := w.Announce(instance.Info{URL: ts.URL, DataDir: dir}); err != nil {
		t.Fatal(err)
	}
	return ts.URL
}

func TestStartTakesAFreeFolder(t *testing.T) {
	dir := t.TempDir()
	w, err := Start(dir)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := instance.TryAcquire(dir); err == nil {
		other.Release()
		t.Fatal("the folder is free while Start's writer holds it")
	}
	w.Release()
	other, err := instance.TryAcquire(dir)
	if err != nil {
		t.Fatalf("after Release: %v", err)
	}
	other.Release()
}

func TestStartRaisesTheOther(t *testing.T) {
	dir := t.TempDir()
	var raises, others atomic.Int32
	hold(t, dir, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/raise" && r.Header.Get("x-qt") == "1" {
			raises.Add(1)
			w.Write([]byte(`{"ok":true}`))
			return
		}
		others.Add(1)
		http.NotFound(w, r)
	})
	w, err := Start(dir)
	if !errors.Is(err, ErrRaised) {
		t.Fatalf("Start: %v, %v; want ErrRaised", w, err)
	}
	if w != nil {
		t.Error("Start returned a writer as well")
	}
	if n, m := raises.Load(), others.Load(); n != 1 || m != 0 {
		t.Errorf("the holder got %d raises and %d other requests, want 1 and 0", n, m)
	}
}

// A headless server answers 409: it has no window to bring forward.
func TestStartWithAWindowlessHolder(t *testing.T) {
	dir := t.TempDir()
	url := hold(t, dir, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"TradeCraft is running without a window"}`, http.StatusConflict)
	})
	_, err := Start(dir)
	var held *instance.Held
	if !errors.As(err, &held) {
		t.Fatalf("Start: %v, want *instance.Held", err)
	}
	if !held.Known || !held.Locked || held.Info.URL != url {
		t.Errorf("Held %+v, want the holder's record with %s", held, url)
	}
}

// A holder that has written no record (a tradecraft-cli, or an app that is starting or hangs) can't be
// asked. Start says so once Acquire has waited for a record.
func TestStartWithASilentHolder(t *testing.T) {
	dir := t.TempDir()
	hold(t, dir, nil)
	began := time.Now()
	_, err := Start(dir)
	var held *instance.Held
	if !errors.As(err, &held) || held.Known {
		t.Fatalf("Start: %v, want *instance.Held without a record", err)
	}
	if d := time.Since(began); d > 3*time.Second {
		t.Errorf("Start took %v", d)
	}
}

// A holder that takes the connection and doesn't answer is given raiseWait.
func TestStartWithAHolderThatHangs(t *testing.T) {
	old := raiseWait
	raiseWait = 200 * time.Millisecond
	t.Cleanup(func() { raiseWait = old })
	dir := t.TempDir()
	release := make(chan struct{})
	hold(t, dir, func(w http.ResponseWriter, r *http.Request) { <-release })
	defer close(release) // before the test server's Close, which waits for the handler
	_, err := Start(dir)
	var held *instance.Held
	if !errors.As(err, &held) || !held.Known {
		t.Fatalf("Start: %v, want *instance.Held with the record", err)
	}
}
