package server_test

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/instance"
	"tradecraft/internal/server"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// Stop ends everything that writes the data folder before the next process can have it.
func TestStop(t *testing.T) {
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = oldDir })
	w, err := instance.Acquire(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Release()
	s := server.New(server.Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hs := &http.Server{Handler: s}
	served := make(chan error, 1)
	go func() { served <- hs.Serve(ln) }()
	url := "http://" + ln.Addr().String()
	stream, err := http.Get(url + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()

	// A save of the browser is under way, and the desktop has changed something that isn't written yet.
	body, rest := io.Pipe()
	req, _ := http.NewRequest("PATCH", url+"/api/state", body)
	req.Header.Set("x-qt", "1")
	saved := make(chan int, 1)
	go func() {
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			saved <- 0
			return
		}
		res.Body.Close()
		saved <- res.StatusCode
	}()
	io.WriteString(rest, `{"layout":`)
	time.Sleep(50 * time.Millisecond) // until the handler reads
	s.State().Update("desktop", func(st *state.State) { active := 2; st.Active = &active })

	stopped := make(chan error, 1)
	began := time.Now()
	go func() { stopped <- s.Stop(hs, w) }()
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		t.Error(err)
	}
	if w2, err := instance.TryAcquire(store.DataDir); err == nil {
		w2.Release()
		t.Error("the folder is free while a save is under way")
	}
	io.WriteString(rest, `"4"}`)
	rest.Close()
	if code := <-saved; code != 200 {
		t.Errorf("the save under way: %d", code)
	}
	if err := <-stopped; err != nil {
		t.Error(err)
	}
	if d := time.Since(began); d > 1500*time.Millisecond {
		t.Errorf("the event stream held up the stop for %v", d)
	}
	b, _ := os.ReadFile(filepath.Join(store.DataDir, state.File))
	if same, _ := state.SameJSON([]byte(`{"layout":"4","active":2}`), b); !same {
		t.Errorf("saved %s", b)
	}
	w2, err := instance.TryAcquire(store.DataDir)
	if err != nil {
		t.Fatalf("the folder isn't free: %v", err)
	}
	w2.Release()
}

// A page that stopped reading its event stream holds up neither a change of the state nor Stop.
func TestAStuckStreamHoldsNothingUp(t *testing.T) {
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = oldDir })
	w, err := instance.Acquire(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Release()
	s := server.New(server.Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hs := &http.Server{Handler: s}
	go hs.Serve(ln)
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, "GET /api/events HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n")
	if line, err := bufio.NewReaderSize(c, 16).ReadString('\n'); err != nil || !strings.Contains(line, "200") {
		t.Fatal(line, err)
	}

	// More than the connection's buffers hold, so that the stream's handler is stuck in a write.
	for range 1000 {
		s.Events().Broadcast("alert", strings.Repeat(" ", 50_000))
	}
	changed := make(chan struct{})
	go func() {
		defer close(changed)
		for i := range 1000 {
			s.State().Update("desktop", func(st *state.State) { st.Active = &i })
		}
	}()
	select {
	case <-changed:
	case <-time.After(10 * time.Second):
		t.Fatal("the stream holds up a change")
	}
	began := time.Now()
	if err := s.Stop(hs, w); err != nil {
		t.Error(err)
	}
	if d := time.Since(began); d > 1500*time.Millisecond {
		t.Errorf("the stream held up the stop for %v", d)
	}
	b, _ := os.ReadFile(filepath.Join(store.DataDir, state.File))
	if same, _ := state.SameJSON([]byte(`{"active":999}`), b); !same {
		t.Errorf("saved %s", b)
	}
}
