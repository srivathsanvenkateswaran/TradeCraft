package instance

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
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

// A crash leaves its record. The system may since have given that pid to another program, so the
// next writer takes the record away before it has one of its own.
func TestAcquireRemovesAnOldRecord(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, testInfo(dir)); err != nil { // a live pid
		t.Fatal(err)
	}
	acquire(t, dir)
	if info, ok := Holder(dir, 0); ok {
		t.Fatalf("Holder = %+v, the record of an earlier writer", info)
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
	if d := time.Since(start); d < 100*time.Millisecond || d > 300*time.Millisecond {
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
