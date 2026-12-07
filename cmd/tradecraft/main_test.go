package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/instance"
)

// With TRADECRAFT_TEST_MAIN=1 the test binary is the server, which prints what it would open.
func TestMain(m *testing.M) {
	if os.Getenv("TRADECRAFT_TEST_MAIN") == "1" {
		openBrowser = func(url string) { fmt.Println("browser:", url) }
		main()
		return
	}
	os.Exit(m.Run())
}

// command is the server on dir with a free port. Its home is a temp folder that is no checkout.
func command(t *testing.T, dir string, args ...string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, append([]string{"-port", "0"}, args...)...)
	cmd.Dir = t.TempDir()
	for _, kv := range os.Environ() {
		switch k, _, _ := strings.Cut(kv, "="); k {
		case "PORT", "HOST", "QT_OPEN", "QT_DATA_DIR", "TRADECRAFT_ROOT":
		default:
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "TRADECRAFT_TEST_MAIN=1", "QT_OFFLINE=1", "QT_DATA_DIR="+dir, "TRADECRAFT_ROOT="+t.TempDir())
	return cmd
}

var openLine = regexp.MustCompile(`Open:\s+http://localhost:(\d+)`)

// start runs the server on dir and returns once it has printed its address.
func start(t *testing.T, dir string) (cmd *exec.Cmd, port string) {
	t.Helper()
	cmd = command(t, dir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	hung := time.AfterFunc(20*time.Second, func() { cmd.Process.Kill() })
	defer hung.Stop()
	for sc := bufio.NewScanner(out); sc.Scan(); {
		if m := openLine.FindStringSubmatch(sc.Text()); m != nil {
			go io.Copy(io.Discard, out)
			return cmd, m[1]
		}
	}
	cmd.Wait()
	t.Fatalf("the server printed no address: %s", stderr.String())
	return nil, ""
}

// runToEnd runs the server on dir, which is expected to stop by itself.
func runToEnd(t *testing.T, dir string, args ...string) (out string, code int) {
	t.Helper()
	cmd := command(t, dir, args...)
	hung := time.AfterFunc(20*time.Second, func() { cmd.Process.Kill() })
	defer hung.Stop()
	b, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return string(b), cmd.ProcessState.ExitCode()
}

// stop asks the server to stop and returns once it has closed its port.
func stop(t *testing.T, cmd *exec.Cmd, port string) {
	t.Helper()
	if runtime.GOOS == "windows" { // which has no signal to send here
		req, _ := http.NewRequest("POST", "http://127.0.0.1:"+port+"/api/shutdown", nil)
		req.Header.Set("x-qt", "1")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	} else {
		cmd.Process.Signal(os.Interrupt)
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		conn, err := net.Dial("tcp", "127.0.0.1:"+port)
		if err != nil {
			return
		}
		conn.Close()
	}
	t.Fatal("the server still listens")
}

// idle opens a connection that sends nothing, for which a stopping server waits its two seconds.
func idle(t *testing.T, port string) {
	t.Helper()
	conn, err := net.Dial("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	// The server knows of the connection once it has answered a later one.
	res, err := http.Get("http://127.0.0.1:" + port + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
}

// Stopping and starting again at once works, whatever the browser has open.
func TestRestart(t *testing.T) {
	t.Run("with an event stream", func(t *testing.T) {
		dir := t.TempDir()
		first, port := start(t, dir)
		res, err := http.Get("http://127.0.0.1:" + port + "/api/events")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		began := time.Now()
		stop(t, first, port)
		start(t, dir)
		if err := first.Wait(); err != nil {
			t.Errorf("the first server: %v", err)
		}
		if d := time.Since(began); d > 1500*time.Millisecond {
			t.Errorf("the stream held up the restart for %v", d)
		}
	})
	t.Run("with an idle connection", func(t *testing.T) {
		dir := t.TempDir()
		first, port := start(t, dir)
		idle(t, port)
		stop(t, first, port)
		if _, ok := instance.Read(dir); !ok {
			t.Error("the first server has stopped already, so this tests nothing")
		}
		start(t, dir)
		if err := first.Wait(); err != nil {
			t.Errorf("the first server: %v", err)
		}
	})
}

func TestSecondInterruptEndsAStop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows can't send a process an interrupt")
	}
	first, port := start(t, t.TempDir())
	idle(t, port)
	stop(t, first, port)
	began := time.Now()
	first.Process.Signal(os.Interrupt)
	if err := first.Wait(); err == nil || time.Since(began) > time.Second {
		t.Errorf("%v after %v", err, time.Since(began))
	}
}

func TestOpenShowsTheRunningServer(t *testing.T) {
	dir := t.TempDir()
	_, port := start(t, dir)
	browser := "browser: http://127.0.0.1:" + port
	if out, code := runToEnd(t, dir, "-open"); code != 1 || !strings.Contains(out, browser) || !strings.Contains(out, "already running") {
		t.Errorf("-open: exit %d: %s", code, out)
	}
	if out, _ := runToEnd(t, dir); strings.Contains(out, "browser:") {
		t.Errorf("without -open: %s", out)
	}
}

func TestDataFolderThatCannotBeUsed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := runToEnd(t, file)
	if code != 1 || !strings.HasPrefix(out, "TradeCraft can't use its data folder "+file+": ") ||
		!strings.Contains(out, "QT_DATA_DIR") || strings.Count(out, file) != 1 {
		t.Errorf("exit %d: %s", code, out)
	}
}

func TestSecondServerRefuses(t *testing.T) {
	dir := t.TempDir()
	first, port := start(t, dir)
	out, code := runToEnd(t, dir)
	if code != 1 || !strings.Contains(out, "already running") || !strings.Contains(out, ":"+port) {
		t.Fatalf("exit %d: %s", code, out)
	}
	first.Process.Kill() // a crash: no Release
	first.Wait()
	third, port := start(t, dir)
	stop(t, third, port)
	if err := third.Wait(); err != nil {
		t.Fatalf("a clean stop: %v", err)
	}
	if _, ok := instance.Read(dir); ok {
		t.Fatal("a clean stop left the record")
	}
}

func TestDevNeedsACheckout(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	out, code := runToEnd(t, dir, "-dev")
	if code != 1 || !strings.Contains(out, "-dev") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("a refused start made the data folder")
	}
}
