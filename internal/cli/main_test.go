package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tradecraft/internal/httpx"
	"tradecraft/internal/store"
	"tradecraft/internal/version"
)

// Tests run offline on the bundled fixtures (QT_OFFLINE=1): BTC daily bars for every symbol,
// screener and quote fixtures, an empty economic calendar.

var (
	repoRoot string
	testData string
	appPorts func() []int // probePorts of the program
)

func TestMain(m *testing.M) {
	httpx.Offline = true // read from QT_OFFLINE when the package loads, before TestMain runs
	os.Setenv("QT_OFFLINE", "1")
	os.Unsetenv("TRADECRAFT_URL")
	os.Unsetenv("TRADECRAFT_ROOT")
	// No test looks for an app on the ports where the user's own may listen.
	appPorts = probePorts
	probePorts = func() []int { return nil }
	wd, _ := os.Getwd()
	repoRoot = filepath.Clean(filepath.Join(wd, "..", ".."))
	dir, err := os.MkdirTemp("", "tradecraft-cli-test")
	if err != nil {
		panic(err)
	}
	testData = dir
	os.Setenv("QT_DATA_DIR", dir)
	store.DataDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	if buildDir != "" {
		os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func testPaths() Paths { return Paths{Root: repoRoot, DataDir: testData} }

func testLocal() *Local { return NewLocal(testPaths(), version.Short()) }

// run calls Main headless on the repo's checkout and returns stdout, stderr and the exit code.
func run(t *testing.T, stdin string, argv ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	argv = append([]string{"--root", repoRoot}, argv...)
	code := Main(argv, strings.NewReader(stdin), &out, &errOut)
	return out.String(), errOut.String(), code
}

// clearAlerts empties data/alerts.json between tests.
func clearAlerts(t *testing.T) {
	t.Helper()
	os.Remove(filepath.Join(testData, "alerts.json"))
	os.Remove(filepath.Join(testData, "alert-log.json"))
}
