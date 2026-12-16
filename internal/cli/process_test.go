package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/instance"
)

// These tests run the real binaries as separate processes: the running app, many CLI runs at once,
// and the MCP server over its real stdin and stdout. -short skips them.

var (
	buildOnce sync.Once
	buildErr  error
	buildDir  string // removed by TestMain
	cliBin    string // tradecraft-cli, built inside a fake checkout (buildDir/checkout/bin)
	appBin    string // tradecraft
	checkout  string
)

// loggerJS is a custom indicator that writes to the console when it loads and on every calc.
const loggerJS = `console.log('logger loaded');
export default {
  name: 'Logger',
  calc(bars) { console.log('calc on', bars.length, 'bars'); console.info('info line'); return { value: bars.map(b => b.close) } },
}
`

// binaries builds tradecraft-cli into a checkout of its own (go.mod, web/embed.go, custom/logger.js
// and a link to the repo's test fixtures) and the app next to it.
func binaries(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("builds and runs the binaries")
	}
	buildOnce.Do(func() {
		buildDir, buildErr = os.MkdirTemp("", "tradecraft-cli-bin")
		if buildErr != nil {
			return
		}
		checkout = filepath.Join(buildDir, "checkout")
		files := map[string]string{
			"go.mod":           "module tradecraft\n\ngo 1.27\n",
			"web/embed.go":     "package web\n",
			"custom/logger.js": loggerJS,
		}
		for name, text := range files {
			p := filepath.Join(checkout, name)
			os.MkdirAll(filepath.Dir(p), 0o755)
			if buildErr = os.WriteFile(p, []byte(text), 0o644); buildErr != nil {
				return
			}
		}
		if buildErr = os.Symlink(filepath.Join(repoRoot, "quant-terminal"), filepath.Join(checkout, "quant-terminal")); buildErr != nil {
			return
		}
		exe := ""
		if runtime.GOOS == "windows" {
			exe = ".exe"
		}
		cliBin = filepath.Join(checkout, "bin", "tradecraft-cli"+exe)
		appBin = filepath.Join(buildDir, "app", "tradecraft"+exe)
		for out, pkg := range map[string]string{cliBin: "./cmd/tradecraft-cli", appBin: "./cmd/tradecraft"} {
			cmd := exec.Command("go", "build", "-ldflags", "-X tradecraft/internal/cli.defaultPort=", "-o", out, pkg)
			cmd.Dir = repoRoot
			if b, err := cmd.CombinedOutput(); err != nil {
				buildErr = fmt.Errorf("go build %s: %v\n%s", pkg, err, b)
				return
			}
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
}

// procEnv is this process's environment without TradeCraft's settings, offline, plus extra.
func procEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "QT_DATA_DIR", "QT_OFFLINE", "TRADECRAFT_URL", "TRADECRAFT_ROOT", "PORT", "TRADECRAFT_MCP_ALLOW_WEBHOOKS",
			"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "APPDATA", "LOCALAPPDATA":
			continue
		}
		env = append(env, kv)
	}
	// Never this machine's own credential store: these are real binaries, which would use it. Nor the user's
	// installed home, which a binary outside a checkout finds: the config and cache folders are the test's.
	home := filepath.Join(testData, "proc-home")
	env = append(env, "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "XDG_CACHE_HOME="+filepath.Join(home, ".cache"),
		"APPDATA="+filepath.Join(home, "AppData", "Roaming"), "LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"))
	return append(append(env, "QT_OFFLINE=1", "TC_KEY_STORE=file"), extra...)
}

// runCLI runs tradecraft-cli in dir and returns stdout, stderr and the exit code.
func runCLI(t *testing.T, dir string, env []string, argv ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(cliBin, argv...)
	cmd.Dir, cmd.Env = dir, env
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), code
}

func alertsInFile(t *testing.T, dataDir string) []map[string]any {
	t.Helper()
	var list []map[string]any
	b, err := os.ReadFile(filepath.Join(dataDir, "alerts.json"))
	if err != nil {
		return nil
	}
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatalf("alerts.json: %v\n%s", err, b)
	}
	return list
}

// Twenty CLI processes adding an alert at once keep all twenty (each one's read-change-write of
// alerts.json is under the cross-process lock).
func TestProcessConcurrentAlertAdds(t *testing.T) {
	binaries(t)
	data := t.TempDir()
	env := procEnv("QT_DATA_DIR=" + data)
	const n = 20
	var wg sync.WaitGroup
	errs := make([]string, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errOut, code := runCLI(t, data, env, "alerts", "add", "BTCUSDT", "--when", fmt.Sprintf("close > %d", i+1))
			if code != 0 {
				errs[i] = errOut
			}
		}()
	}
	wg.Wait()
	for i, e := range errs {
		if e != "" {
			t.Errorf("add %d: %s", i, e)
		}
	}
	if got := len(alertsInFile(t, data)); got != n {
		t.Errorf("%d alerts in alerts.json after %d parallel adds", got, n)
	}
}

// startApp runs the app on a free port with dataDir and returns its URL from the running-app file.
func startApp(t *testing.T, dataDir string) (*exec.Cmd, string) {
	t.Helper()
	cmd := exec.Command(appBin, "-port", "0")
	cmd.Dir = t.TempDir()
	cmd.Env = procEnv("QT_DATA_DIR=" + dataDir)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if info, ok := instance.Read(dataDir); ok && info.PID == cmd.Process.Pid {
			if res, err := http.Get(info.URL + "/api/health"); err == nil {
				res.Body.Close()
				return cmd, info.URL
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the app didn't write %s:\n%s", instance.File, log.String())
	return nil, ""
}

func appAlerts(t *testing.T, base string) []map[string]any {
	t.Helper()
	res, err := http.Get(base + "/api/alerts")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var list []map[string]any
	json.NewDecoder(res.Body).Decode(&list)
	return list
}

func messages(list []map[string]any) []string {
	var out []string
	for _, a := range list {
		out = append(out, fmt.Sprint(a["message"]))
	}
	return out
}

// A headless alerts add while the app runs on the same data folder goes to the app, so the app's
// next save keeps it. Once the app has stopped (or left a stale file), the add goes to the file.
func TestProcessRunningAppGetsHeadlessAlerts(t *testing.T) {
	binaries(t)
	data := t.TempDir()
	app, base := startApp(t, data)
	env := procEnv("QT_DATA_DIR=" + data)

	_, errOut, code := runCLI(t, t.TempDir(), env, "alerts", "add", "BTCUSDT", "--when", "close > 2", "--message", "from-cli")
	if code != 0 || !strings.Contains(errOut, "running at "+base) {
		t.Fatalf("add with the app running: %d %s", code, errOut)
	}
	// The app saves its list on every change; the CLI's alert must survive that.
	req, _ := http.NewRequest("POST", base+"/api/alerts", strings.NewReader(`{"symbol":"ETHUSDT","conditions":[{"left":"close","op":">","right":1}],"message":"from-app"}`))
	req.Header.Set("x-qt", "1")
	req.Header.Set("Content-Type", "application/json")
	if res, err := http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	} else {
		res.Body.Close()
	}
	if got := messages(alertsInFile(t, data)); !strings.Contains(strings.Join(got, ","), "from-cli") || !strings.Contains(strings.Join(got, ","), "from-app") {
		t.Errorf("alerts.json after the app saved: %v", got)
	}
	if got := messages(appAlerts(t, base)); !strings.Contains(strings.Join(got, ","), "from-cli") {
		t.Errorf("the app doesn't have the CLI's alert: %v", got)
	}

	// Removing goes through the app too.
	var id string
	for _, a := range appAlerts(t, base) {
		if a["message"] == "from-cli" {
			id = fmt.Sprint(a["id"])
		}
	}
	if _, errOut, code := runCLI(t, t.TempDir(), env, "alerts", "rm", id); code != 0 || !strings.Contains(errOut, "running at "+base) {
		t.Errorf("rm with the app running: %d %s", code, errOut)
	}
	if got := messages(appAlerts(t, base)); strings.Contains(strings.Join(got, ","), "from-cli") {
		t.Errorf("still in the app after rm: %v", got)
	}

	// Stop the app: it removes its running-app file on the way out.
	if runtime.GOOS != "windows" {
		app.Process.Signal(os.Interrupt)
		app.Wait()
		if _, ok := instance.Read(data); ok {
			t.Errorf("%s left behind after a clean stop", instance.File)
		}
	} else {
		app.Process.Kill()
		app.Wait()
	}
	// A stale file (dead pid) is ignored.
	instance.Write(data, instance.Info{PID: 1 << 30, URL: base, DataDir: data})
	_, errOut, code = runCLI(t, t.TempDir(), env, "alerts", "add", "BTCUSDT", "--when", "close > 3", "--message", "after-stop")
	if code != 0 || !strings.Contains(errOut, "No TradeCraft app was running") {
		t.Errorf("add after the app stopped: %d %s", code, errOut)
	}
	if got := messages(alertsInFile(t, data)); !strings.Contains(strings.Join(got, ","), "after-stop") {
		t.Errorf("alerts.json after a headless add: %v", got)
	}
}

// mcpSession runs `tradecraft-cli mcp` in dir and talks JSON-RPC over its real stdio. Every line on
// its stdout must be a JSON-RPC frame.
type mcpSession struct {
	t      *testing.T
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Scanner
	stderr *bytes.Buffer
	nextID int
}

func startMCP(t *testing.T, dir string, env []string) *mcpSession {
	t.Helper()
	cmd := exec.Command(cliBin, "mcp")
	cmd.Dir, cmd.Env = dir, env
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	s := &mcpSession{t: t, cmd: cmd, in: in, out: bufio.NewScanner(out), stderr: &bytes.Buffer{}, nextID: 1}
	s.out.Buffer(make([]byte, 1<<20), 16<<20)
	cmd.Stderr = s.stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); cmd.Wait() })
	s.request("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test", "version": "1"}})
	s.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	return s
}

func (s *mcpSession) send(msg map[string]any) {
	b, _ := json.Marshal(msg)
	if _, err := s.in.Write(append(b, '\n')); err != nil {
		s.t.Fatal(err)
	}
}

// request sends a call and returns its result, failing on any stdout line that isn't JSON-RPC.
func (s *mcpSession) request(method string, params any) map[string]any {
	s.t.Helper()
	id := s.nextID
	s.nextID++
	s.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	for s.out.Scan() {
		line := s.out.Text()
		var f struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      *int            `json:"id"`
			Result  map[string]any  `json:"result"`
			Error   json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &f); err != nil || f.JSONRPC != "2.0" {
			s.t.Fatalf("stdout line that isn't a JSON-RPC frame: %q", line)
		}
		if f.ID != nil && *f.ID == id {
			if len(f.Error) > 0 {
				s.t.Fatalf("%s: %s", method, f.Error)
			}
			return f.Result
		}
	}
	s.t.Fatalf("%s: no reply (stderr: %s)", method, s.stderr.String())
	return nil
}

// tool calls a tool and returns its text and whether it was a tool error.
func (s *mcpSession) tool(name string, args map[string]any) (string, bool) {
	s.t.Helper()
	res := s.request("tools/call", map[string]any{"name": name, "arguments": args})
	content, _ := res["content"].([]any)
	if len(content) != 1 {
		s.t.Fatalf("%s: %v", name, res)
	}
	text, _ := content[0].(map[string]any)["text"].(string)
	isErr, _ := res["isError"].(bool)
	return text, isErr
}

// The MCP server started from another project's folder: it uses the checkout it was built in, not
// that folder (its custom JS doesn't run and no data/ appears there), a custom indicator that
// logs leaves stdout to the protocol, and its log lines go to stderr.
func TestProcessMCPFromForeignFolder(t *testing.T) {
	binaries(t)
	foreign := foreignProject(t)
	s := startMCP(t, filepath.Join(foreign, "sub"), procEnv())

	text, isErr := s.tool("health", map[string]any{})
	var h map[string]any
	if isErr || json.Unmarshal([]byte(text), &h) != nil || !instance.SameDir(fmt.Sprint(h["root"]), checkout) {
		t.Fatalf("health: %s; want root %s", text, checkout)
	}
	text, isErr = s.tool("compute_indicator", map[string]any{"indicator": "custom:logger", "symbol": "BTCUSDT", "last": 2})
	if isErr || !strings.Contains(text, `"custom:logger"`) {
		t.Fatalf("compute custom:logger: %s", text)
	}
	text, isErr = s.tool("compute_indicator", map[string]any{"indicator": "custom:evil", "symbol": "BTCUSDT", "last": 1})
	if !isErr {
		t.Errorf("the foreign folder's custom:evil ran: %s", text)
	}
	text, isErr = s.tool("alerts_add", map[string]any{"symbol": "BTCUSDT", "conditions": []any{map[string]any{"left": "close", "op": ">", "right": 1}}})
	if isErr {
		t.Fatalf("alerts_add: %s", text)
	}
	s.in.Close()
	s.cmd.Wait()

	if !strings.Contains(s.stderr.String(), "[logger.js] calc on") || !strings.Contains(s.stderr.String(), "[logger.js] info line") {
		t.Errorf("the indicator's console output should be on stderr: %q", s.stderr.String())
	}
	if strings.Contains(s.stderr.String(), "FOREIGN CUSTOM JS RAN") {
		t.Errorf("the foreign folder's custom JS ran")
	}
	if _, err := os.Stat(filepath.Join(foreign, "data")); err == nil {
		t.Errorf("data/ was created in the foreign folder")
	}
	if len(alertsInFile(t, filepath.Join(checkout, "data"))) == 0 {
		t.Errorf("the alert should be in the checkout's data folder")
	}
}

// Without any checkout (the binary copied out of one, run from another project), the binary uses the
// installed home, as the app does: the write lands there, under its lock, and never in the working directory.
func TestProcessNoCheckoutUsesTheInstalledHome(t *testing.T) {
	binaries(t)
	lone := filepath.Join(t.TempDir(), filepath.Base(cliBin))
	b, err := os.ReadFile(cliBin)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lone, b, 0o755); err != nil {
		t.Fatal(err)
	}
	foreign := foreignProject(t)
	env := procEnv()
	cmd := exec.Command(lone, "alerts", "add", "BTCUSDT", "--when", "close > 1")
	cmd.Dir, cmd.Env = foreign, env
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Saved to") {
		t.Errorf("alerts add without a checkout: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(foreign, "data")); err == nil {
		t.Errorf("data/ was created in the working directory")
	}
	cmd = exec.Command(lone, "health", "--json")
	cmd.Dir, cmd.Env = foreign, env
	out, err = cmd.Output()
	var h map[string]any
	if err != nil || json.Unmarshal(out, &h) != nil || !strings.HasPrefix(fmt.Sprint(h["root"]), filepath.Join(testData, "proc-home")) {
		t.Errorf("health without a checkout should name the installed home: %v %s", err, out)
	}
	if strings.Contains(string(out), "FOREIGN") || strings.Contains(string(out), "evil") {
		t.Errorf("the foreign folder's custom JS loaded: %s", out)
	}
}
