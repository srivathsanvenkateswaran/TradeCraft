package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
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

// With TRADECRAFT_TEST_MAIN=1 the test binary is the server.
func TestMain(m *testing.M) {
	if os.Getenv("TRADECRAFT_TEST_MAIN") == "1" {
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
	if runtime.GOOS == "windows" { // which has no signal to send here
		req, _ := http.NewRequest("POST", "http://127.0.0.1:"+port+"/api/shutdown", nil)
		req.Header.Set("x-qt", "1")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	} else {
		third.Process.Signal(os.Interrupt)
	}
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
