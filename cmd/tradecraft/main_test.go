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
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/instance"
	"tradecraft/internal/webapp"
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
		case "PORT", "HOST", "QT_OPEN", "QT_DATA_DIR", "TRADECRAFT_ROOT", "TC_HOST_PAIRING", "TC_HOST_NAME":
		default:
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "TRADECRAFT_TEST_MAIN=1", "QT_OFFLINE=1", "QT_DATA_DIR="+dir, "TRADECRAFT_ROOT="+t.TempDir())
	return cmd
}

var openLine = regexp.MustCompile(`Open:\s+http://localhost:(\d+)(/app)?(?:\s|$)`)

// pagePath is what the server adds to its address for a person: /app when this test binary has the page's
// program (go generate ran), else nothing, as / is then the classic page.
func pagePath() string {
	if webapp.Built(webapp.Files()) {
		return "/app"
	}
	return ""
}

// start runs the server on dir and returns once it has printed its address.
func start(t *testing.T, dir string) (cmd *exec.Cmd, port string) {
	t.Helper()
	cmd = command(t, dir)
	port, _ = launch(t, cmd)
	return cmd, port
}

// launch starts a server. It returns the port from the address that the server prints, and the lines
// that come after that one.
func launch(t *testing.T, cmd *exec.Cmd) (port string, rest <-chan string) {
	t.Helper()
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
			// -dev reads the page from its checkout's dist, which the test's checkout hasn't built.
			if !slices.Contains(cmd.Args, "-dev") && m[2] != pagePath() {
				t.Errorf("the server printed %q, and the page's program is built: %v", sc.Text(), pagePath() != "")
			}
			lines := make(chan string, 100) // more than it prints
			go func() {
				defer close(lines)
				for sc.Scan() {
					lines <- sc.Text()
				}
			}()
			return m[1], lines
		}
	}
	cmd.Wait()
	t.Fatalf("the server printed no address: %s", stderr.String())
	return "", nil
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

// Both starts open the same address: the browser keeps the panels' sizes for localhost and 127.0.0.1
// apart.
func TestOpenShowsTheRunningServer(t *testing.T) {
	dir := t.TempDir()
	port, rest := launch(t, command(t, dir, "-open"))
	browser := "browser: http://localhost:" + port + pagePath()
	opened := ""
	for opened == "" {
		select {
		case line, ok := <-rest:
			if !ok {
				t.Fatal("the first server opened nothing")
			}
			if strings.HasPrefix(line, "browser:") {
				opened = line
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the first server opened nothing")
		}
	}
	if opened != browser {
		t.Errorf("the first server: %s", opened)
	}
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

// A -port or PORT that isn't a port stops the server before it takes the folder, with a message that names it.
func TestPortThatIsntAPort(t *testing.T) {
	out, code := runToEnd(t, t.TempDir(), "-port", "70000")
	if code != 1 || !strings.Contains(out, "-port 70000 isn't a port") {
		t.Errorf("-port 70000: exit %d: %s", code, out)
	}
	for _, tc := range []struct {
		port    int
		flagSet bool
		env     string
		want    string // "" for no error
	}{
		{3777, false, "", ""},
		{0, true, "", ""},
		{65535, true, "", ""},
		{70000, true, "", "-port 70000 isn't a port"},
		{-1, true, "", "-port -1 isn't a port"},
		{70000, false, "70000", "PORT is set to 70000, which isn't a port"},
		{70000, true, "3790", "-port 70000 isn't a port"},
	} {
		err := checkPort(tc.port, tc.flagSet, tc.env)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%+v: %v", tc, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%+v: %v, want %q", tc, err, tc.want)
		}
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

// Go puts a binary that is built with "go build ./cmd/tradecraft" into the checkout's root. From its
// second run on there is a data folder next to it, as there is for a portable copy.
func TestDevNextToTheDataFolder(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"go.mod": "module tradecraft\n", "web/embed.go": "package web\n", "web/index.html": "the checkout's page",
		"data/state.json": "{}",
	} {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := command(t, filepath.Join(root, "data"), "-dev")
	exe, err := os.ReadFile(cmd.Path)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Path = filepath.Join(root, filepath.Base(cmd.Path))
	if err := os.WriteFile(cmd.Path, exe, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(cmd.Env, "TRADECRAFT_ROOT=")
	port, _ := launch(t, cmd)
	// The classic page, which / no longer is.
	res, err := http.Get("http://127.0.0.1:" + port + "/classic")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if b, _ := io.ReadAll(res.Body); string(b) != "the checkout's page" {
		t.Errorf("%s", b)
	}
}

// On the network the server prints the pairing code, which browsers on other machines need; on loopback
// nothing changes. A loopback connection to another name counts as another machine.
func TestNetworkServerPrintsThePairingCode(t *testing.T) {
	cmd := command(t, t.TempDir(), "-host", "0.0.0.0", "-host-name", "pi.test")
	port, rest := launch(t, cmd)
	pair := regexp.MustCompile(`Pair:\s+([2-9A-Z]{4}-[2-9A-Z]{4})`)
	var code string
	for line := range rest {
		if m := pair.FindStringSubmatch(line); m != nil {
			code = m[1]
			break
		}
	}
	if code == "" {
		t.Fatal("no pairing code printed")
	}
	get := func(host, path string) (int, string) {
		req, _ := http.NewRequest("GET", "http://127.0.0.1:"+port+path, nil)
		req.Host = host
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if st, _ := get("127.0.0.1:"+port, "/api/health"); st != 200 {
		t.Errorf("the host: %d", st)
	}
	if st, _ := get("pi.test:"+port, "/api/health"); st != 401 {
		t.Errorf("by another name: %d", st)
	}
	if st, body := get("127.0.0.1:"+port, "/api/pairing"); st != 200 || !strings.Contains(body, code) {
		t.Errorf("the pairing API: %d %s", st, body)
	}
	stop(t, cmd, port)
}

// On loopback there is nothing to pair, and nothing is printed about it.
func TestLoopbackServerPrintsNoCode(t *testing.T) {
	cmd := command(t, t.TempDir())
	port, rest := launch(t, cmd)
	stop(t, cmd, port)
	for line := range rest {
		if strings.Contains(line, "Pair") {
			t.Errorf("printed %q", line)
		}
	}
}

var hostLine = regexp.MustCompile(`Host:\s+open (http://localhost:\d+/pair) on this computer and type ([2-9A-Z]{4}(?:-[2-9A-Z]{4}){3})`)

// sub runs the binary's subcommand on dir, as docker exec runs it beside the server.
func sub(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	cmd := command(t, dir)
	cmd.Args = append(cmd.Args[:1], args...)
	hung := time.AfterFunc(20*time.Second, func() { cmd.Process.Kill() })
	defer hung.Stop()
	b, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return string(b), cmd.ProcessState.ExitCode()
}

// With TC_HOST_PAIRING=1 (the Docker image's -host-pairing) the server prints a host code after the
// ordinary one; a browser that types it is the host by any name, here TC_HOST_NAME's. pairing host-code
// gives it again, health says the server answers, and after a restart with a host browser paired no host
// code is printed.
func TestHostPairingFromTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	cmd := command(t, dir)
	cmd.Env = append(cmd.Env, "HOST=0.0.0.0", "TC_HOST_PAIRING=1", "TC_HOST_NAME=pi.test")
	port, rest := launch(t, cmd)
	var code, page string
	for wait := time.After(10 * time.Second); code == ""; {
		select {
		case line, ok := <-rest:
			if !ok {
				t.Fatal("the server ended")
			}
			if m := hostLine.FindStringSubmatch(line); m != nil {
				page, code = m[1], m[2]
			}
		case <-wait:
			t.Fatal("no host code printed in 10 seconds")
		}
	}
	if code == "" || page != "http://localhost:"+port+"/pair" {
		t.Fatalf("no host code printed (%q %q)", page, code)
	}
	// By TC_HOST_NAME's name, over loopback, as from another machine: the pairing page, not a 403.
	req := func(method, path, body string, cookies ...*http.Cookie) *http.Response {
		r, _ := http.NewRequest(method, "http://127.0.0.1:"+port+path, strings.NewReader(body))
		r.Host = "pi.test:" + port
		r.Header.Set("x-qt", "1")
		if method == "POST" {
			r.Header.Set("Origin", "http://pi.test:"+port)
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for _, k := range cookies {
			r.AddCookie(k)
		}
		res, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res
	}
	if res := req("GET", "/api/pairing", ""); res.StatusCode != 401 {
		t.Errorf("by TC_HOST_NAME, not paired: %d", res.StatusCode)
	}
	res := req("POST", "/pair", "code="+code)
	if res.StatusCode != 303 || len(res.Cookies()) != 1 {
		t.Fatalf("the host code: %d", res.StatusCode)
	}
	if res := req("GET", "/api/pairing", "", res.Cookies()...); res.StatusCode != 200 {
		t.Errorf("the host's browser: %d", res.StatusCode)
	}
	out, exit := sub(t, dir, "pairing", "host-code")
	if exit != 0 || !strings.Contains(out, "Host code: ") {
		t.Errorf("pairing host-code: %d %s", exit, out)
	}
	if out, exit := sub(t, dir, "health"); exit != 0 {
		t.Errorf("health while it runs: %d %s", exit, out)
	}
	stop(t, cmd, port)
	if out, exit := sub(t, dir, "health"); exit == 0 {
		t.Errorf("health once it stopped: %d %s", exit, out)
	}

	again := command(t, dir, "-host", "0.0.0.0", "-host-pairing")
	port, rest = launch(t, again)
	stop(t, again, port)
	for line := range rest {
		if strings.Contains(line, "Host:") {
			t.Errorf("a host browser is paired, and the server printed %q", line)
		}
	}
}

// Without -host-pairing there is no host code, and no line about one.
func TestNoHostCodeWithoutHostPairing(t *testing.T) {
	cmd := command(t, t.TempDir(), "-host", "0.0.0.0")
	port, rest := launch(t, cmd)
	stop(t, cmd, port)
	for line := range rest {
		if strings.Contains(line, "Host:") || strings.Contains(line, "host code") {
			t.Errorf("printed %q", line)
		}
	}
}
