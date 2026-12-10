package single

import (
	"errors"
	"net"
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
	if !errors.Is(err, ErrHeadless) {
		t.Error("a 409 isn't ErrHeadless")
	}
	if err.Error() != held.Error() {
		t.Errorf("the error says %q, want the Held's %q", err, held)
	}
}

// A holder that has written no record (a tradecraft-cli, or an app that is starting or hangs) can't be
// asked. Start says so once Acquire has waited for a record.
func TestStartWithASilentHolder(t *testing.T) {
	short(t, &startWait, 500*time.Millisecond)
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
	short(t, &raiseWait, 200*time.Millisecond)
	dir := t.TempDir()
	release := make(chan struct{})
	hold(t, dir, func(w http.ResponseWriter, r *http.Request) { <-release })
	defer close(release) // before the test server's Close, which waits for the handler
	_, err := Start(dir)
	var held *instance.Held
	if !errors.As(err, &held) || !held.Known {
		t.Fatalf("Start: %v, want *instance.Held with the record", err)
	}
	if errors.Is(err, ErrHeadless) {
		t.Error("a holder that didn't answer is called headless")
	}
}

// short sets *v to d for the test.
func short(t *testing.T, v *time.Duration, d time.Duration) {
	old := *v
	*v = d
	t.Cleanup(func() { *v = old })
}

// A launch while the first one is still starting (it holds the lock and loads custom indicators before it
// writes its record) waits for the record and raises the first window, instead of saying the folder is taken.
func TestStartWaitsForAStartingWriter(t *testing.T) {
	dir := t.TempDir()
	holder, err := instance.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(holder.Release)
	var raises atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raises.Add(1)
		w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(ts.Close)
	const slow = 3 * time.Second // longer than instance.Acquire waits for a record
	announced := time.AfterFunc(slow, func() { holder.Announce(instance.Info{URL: ts.URL, DataDir: dir}) })
	defer announced.Stop()

	began := time.Now()
	_, err = Start(dir)
	if !errors.Is(err, ErrRaised) || raises.Load() != 1 {
		t.Fatalf("Start: %v after %v and %d raises, want ErrRaised once the record is there", err, time.Since(began), raises.Load())
	}
	if d := time.Since(began); d < slow {
		t.Errorf("Start was done after %v, before the record", d)
	}
}

// A desktop app that is quitting answers 409 for a moment before it closes its port and frees the folder.
// A launch in that moment gets the folder once it is free and doesn't take the app for a headless server.
func TestStartAfterAWriterThatIsQuitting(t *testing.T) {
	dir := t.TempDir()
	holder, err := instance.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	var conflicts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conflicts.Add(1)
		http.Error(w, `{"error":"TradeCraft is running without a window"}`, http.StatusConflict)
	}))
	if err := holder.Announce(instance.Info{URL: ts.URL, DataDir: dir}); err != nil {
		t.Fatal(err)
	}
	quit := time.AfterFunc(300*time.Millisecond, func() { ts.Close(); holder.Release() })
	defer quit.Stop()

	w, err := Start(dir)
	if err != nil {
		t.Fatalf("Start: %v after %d 409s, want the folder once the quitting writer let it go", err, conflicts.Load())
	}
	w.Release()
}

// A quitting desktop app closes its port a moment before it frees the folder. A launch whose raise comes just
// as the port closes, after Acquire saw it open, finds nobody to ask: it waits for the folder, as Acquire does
// for a writer that has closed its port, instead of saying that TradeCraft is already running.
func TestStartWhenTheWriterClosesItsPortDuringTheRaise(t *testing.T) {
	dir := t.TempDir()
	holder, err := instance.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(holder.Release)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	if err := holder.Announce(instance.Info{URL: "http://" + ln.Addr().String(), DataDir: dir}); err != nil {
		t.Fatal(err)
	}
	// Acquire's look at the port connects and sends nothing. The raise is the first connection with a request:
	// the writer drops it, closes its port and frees the folder once it has saved.
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.SetReadDeadline(time.Now().Add(time.Second))
			n, _ := c.Read(make([]byte, 1))
			c.Close()
			if n > 0 {
				ln.Close()
				time.AfterFunc(100*time.Millisecond, holder.Release)
				return
			}
		}
	}()

	w, err := Start(dir)
	if err != nil {
		t.Fatalf("Start: %v, want the folder once the writer that closed its port let it go", err)
	}
	w.Release()
}
