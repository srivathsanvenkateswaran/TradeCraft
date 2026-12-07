package instance

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/filelock"
)

func testInfo(dir string) Info {
	return Info{PID: os.Getpid(), Port: 3991, URL: "http://127.0.0.1:3991", DataDir: dir}
}

func acquire(t *testing.T, dir string) *Writer {
	t.Helper()
	w, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Release)
	return w
}

func TestAcquire(t *testing.T) {
	dir := t.TempDir()
	w := acquire(t, dir)
	info := testInfo(dir)
	if err := w.Announce(info); err != nil {
		t.Fatal(err)
	}
	var held *Held
	if _, err := Acquire(dir); !errors.As(err, &held) || !held.Known || held.Info != info {
		t.Fatalf("second Acquire: %v", err)
	}
	if !strings.Contains(held.Error(), info.URL) {
		t.Fatal(held.Error())
	}
	w.Release()
	if _, ok := Read(dir); ok {
		t.Fatal("Release left the record")
	}
	w2, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	w2.Release()
}

func TestAcquireMakesTheFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "TradeCraft", "data")
	acquire(t, dir)
	if _, err := os.Stat(filepath.Join(dir, LockFile)); err != nil {
		t.Fatal(err)
	}
}

// A folder that can't be used is an error, but not one that says another process has it.
func TestAcquireWithoutAFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var held *Held
	if _, err := Acquire(file); err == nil || errors.As(err, &held) {
		t.Fatalf("Acquire on a file: %v", err)
	}
}

// A writer that announces nothing (tradecraft-cli saving an alert) is waited for, so an app that
// starts in that moment doesn't give up.
func TestAcquireWaitsForAShortWriter(t *testing.T) {
	dir := t.TempDir()
	w := acquire(t, dir)
	time.AfterFunc(150*time.Millisecond, w.Release)
	acquire(t, dir)
}

func TestAcquireWaitsForTheRecord(t *testing.T) {
	dir := t.TempDir()
	w := acquire(t, dir)
	info := testInfo(dir)
	announced := make(chan error, 1)
	time.AfterFunc(150*time.Millisecond, func() { announced <- w.Announce(info) })
	var held *Held
	if _, err := Acquire(dir); !errors.As(err, &held) || !held.Known || held.Info != info {
		t.Fatalf("Acquire under a writer that is starting: %v", err)
	}
	if err := <-announced; err != nil {
		t.Fatal(err)
	}
}

func TestTryAcquireDoesNotWait(t *testing.T) {
	dir := t.TempDir()
	w := acquire(t, dir)
	start := time.Now()
	var held *Held
	if _, err := TryAcquire(dir); !errors.As(err, &held) || held.Known {
		t.Fatalf("TryAcquire under a writer without a record: %v", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("TryAcquire took %v", d)
	}
	if !strings.Contains(held.Error(), dir) {
		t.Error(held.Error())
	}
	w.Release()
	w2, err := TryAcquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	w2.Release()
}

// healthServer answers /api/health as app on dataDir.
func healthServer(t *testing.T, app, dataDir string) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"app": app, "dataDir": dataDir})
	}))
	t.Cleanup(ts.Close)
	return ts
}

// A crash leaves its record. The system may since have given that pid to another program, so the
// next writer takes the record away before it has one of its own.
func TestAcquireRemovesAnOldRecord(t *testing.T) {
	dir := t.TempDir()
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	garbage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Write([]byte("not HTTP\r\n\r\n"))
			conn.Close()
		}
	}))
	defer garbage.Close()
	for _, c := range []struct {
		name string
		pid  int
		url  string
	}{
		{"a dead pid", 1 << 30, healthServer(t, "tradecraft", dir).URL},
		{"nobody at the URL", os.Getpid(), closed.URL},
		{"another program", os.Getpid(), healthServer(t, "something-else", dir).URL},
		{"a program without HTTP", os.Getpid(), garbage.URL},
		{"a TradeCraft on another folder", os.Getpid(), healthServer(t, "tradecraft", t.TempDir()).URL},
		{"no URL", os.Getpid(), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := Write(dir, Info{PID: c.pid, URL: c.url, DataDir: dir}); err != nil {
				t.Fatal(err)
			}
			w, err := TryAcquire(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer w.Release()
			if info, ok := Read(dir); ok {
				t.Errorf("the record %+v is still there", info)
			}
		})
	}
}

// Builds from before the lock write the record without holding the lock. One that still runs is the
// folder's writer, and so is one that is too busy to answer.
func TestAcquireUnderAnAppWithoutTheLock(t *testing.T) {
	old := probeWait
	probeWait = 200 * time.Millisecond
	t.Cleanup(func() { probeWait = old })

	dir := t.TempDir()
	stop := make(chan struct{})
	silent := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	defer silent.Close()
	defer close(stop)
	for _, c := range []struct{ name, url string }{
		{"answers", healthServer(t, "tradecraft", dir).URL},
		{"doesn't answer in time", silent.URL},
	} {
		t.Run(c.name, func(t *testing.T) {
			info := Info{PID: os.Getpid(), URL: c.url, DataDir: dir}
			if err := Write(dir, info); err != nil {
				t.Fatal(err)
			}
			for name, take := range map[string]func(string) (*Writer, error){"Acquire": Acquire, "TryAcquire": TryAcquire} {
				var held *Held
				if _, err := take(dir); !errors.As(err, &held) || !held.Known || held.Info != info {
					t.Fatalf("%s: %v", name, err)
				}
				if !strings.Contains(held.Error(), c.url) {
					t.Errorf("%s: %v", name, held)
				}
				if got, ok := Read(dir); !ok || got != info {
					t.Errorf("%s left the record as %+v %v", name, got, ok)
				}
			}
			unlock, err := filelock.TryLock(filepath.Join(dir, LockFile))
			if err != nil {
				t.Fatalf("the lock wasn't freed: %v", err)
			}
			unlock()
		})
	}
}

func TestReleaseTwice(t *testing.T) {
	dir := t.TempDir()
	first := acquire(t, dir)
	first.Release()
	second := acquire(t, dir)
	if err := second.Announce(testInfo(dir)); err != nil {
		t.Fatal(err)
	}
	first.Release()
	if _, ok := Holder(dir, 0); !ok {
		t.Error("the second Release took away the next writer's record")
	}
	if err := first.Announce(testInfo(dir)); err == nil {
		t.Error("Announce worked after Release")
	}
}

// Release only removes a record with this process's pid, so Announce doesn't leave it to the caller.
func TestAnnounceSetsThePid(t *testing.T) {
	dir := t.TempDir()
	w := acquire(t, dir)
	if err := w.Announce(Info{URL: "http://127.0.0.1:3991", DataDir: dir}); err != nil {
		t.Fatal(err)
	}
	if info, ok := Read(dir); !ok || info.PID != os.Getpid() {
		t.Errorf("the record is %+v %v", info, ok)
	}
}

func TestAFileSystemWithoutLocks(t *testing.T) {
	dir := t.TempDir()
	err := lockError(dir, fmt.Errorf("%w: operation not supported", filelock.ErrNoLocks))
	for _, want := range []string{dir, "no file locks", "Move the data folder"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q doesn't say %q", err, want)
		}
	}
	if err := lockError(dir, os.ErrPermission); !errors.Is(err, os.ErrPermission) || strings.Contains(err.Error(), "Move") {
		t.Errorf("another error: %v", err)
	}
}

// A folder with something in it can't be deleted, like a file that another process reads on Windows.
func TestDeletingTriesAgain(t *testing.T) {
	file := filepath.Join(t.TempDir(), File)
	inside := filepath.Join(file, "x")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := removeFile(file); err == nil {
		t.Fatal("no error for a file that can't be deleted")
	}
	time.AfterFunc(30*time.Millisecond, func() { os.Remove(inside) })
	if err := removeFile(file); err != nil {
		t.Fatal(err)
	}
	if err := removeFile(file); err != nil {
		t.Errorf("no file: %v", err)
	}
}

// The lock lasts as long as the process even when nothing refers to the Writer any more: the
// garbage collector closes a file that nobody refers to, and that would free the lock.
func TestTheLockOutlivesItsVariable(t *testing.T) {
	dir := t.TempDir()
	if _, err := Acquire(dir); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
	var held *Held
	w, err := TryAcquire(dir)
	if !errors.As(err, &held) {
		t.Errorf("TryAcquire after a garbage collection: %v", err)
	}
	if err == nil {
		w.Release()
	}
	writers.Range(func(w, _ any) bool {
		w.(*Writer).Release()
		return true
	})
}

func TestHolderWaitsForTheRecord(t *testing.T) {
	dir := t.TempDir()
	w := acquire(t, dir)
	start := time.Now()
	if info, ok := Holder(dir, 100*time.Millisecond); ok {
		t.Fatalf("Holder = %+v before Announce", info)
	}
	if d := time.Since(start); d < 100*time.Millisecond || d > time.Second {
		t.Errorf("Holder waited %v, not 100 ms", d)
	}
	info := testInfo(dir)
	announced := make(chan error, 1)
	go func() {
		time.Sleep(150 * time.Millisecond)
		announced <- w.Announce(info)
	}()
	if got, ok := Holder(dir, 2*time.Second); !ok || got != info {
		t.Errorf("Holder = %+v %v", got, ok)
	}
	if err := <-announced; err != nil {
		t.Fatal(err)
	}
}

func TestHolderIgnoresADeadPid(t *testing.T) {
	dir := t.TempDir()
	info := testInfo(dir)
	info.PID = 1 << 30
	if err := Write(dir, info); err != nil {
		t.Fatal(err)
	}
	if got, ok := Holder(dir, 60*time.Millisecond); ok {
		t.Fatalf("Holder = %+v", got)
	}
}

// The lock holds between processes, and a process that is killed leaves its record but no lock.
func TestAKilledWriterLeavesNoLock(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperHold$")
	cmd.Env = append(os.Environ(), "TRADECRAFT_HELPER_DIR="+dir)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe() // closed when this process ends, which ends the helper
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	kill := func() {
		cmd.Process.Kill()
		cmd.Wait()
	}
	defer kill()
	if line, err := bufio.NewReader(out).ReadString('\n'); strings.TrimSpace(line) != "held" {
		t.Fatalf("the helper said %q: %v", line, err)
	}

	var held *Held
	if _, err := Acquire(dir); !errors.As(err, &held) || held.Info.PID != cmd.Process.Pid {
		t.Fatalf("Acquire while the helper runs: %v", err)
	}
	kill()
	if info, ok := Read(dir); !ok || info.PID != cmd.Process.Pid {
		t.Fatalf("the killed helper's record: %+v %v", info, ok)
	}
	acquire(t, dir)
}

// TestHelperHold is the other process of TestAKilledWriterLeavesNoLock.
func TestHelperHold(t *testing.T) {
	dir := os.Getenv("TRADECRAFT_HELPER_DIR")
	if dir == "" {
		t.Skip("only run by TestAKilledWriterLeavesNoLock")
	}
	w := acquire(t, dir)
	if err := w.Announce(testInfo(dir)); err != nil {
		t.Fatal(err)
	}
	os.Stdout.WriteString("held\n")
	os.Stdin.Read(make([]byte, 1)) // until killed, or until the test process is gone
}
