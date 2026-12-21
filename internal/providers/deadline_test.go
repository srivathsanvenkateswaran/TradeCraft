package providers

import (
	"bytes"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"
)

// testDeadline is how long one test may run. A test past it fails the package at once with every goroutine's
// stack, so a hang costs a minute and a half, not go test's ten minutes for the whole binary.
const testDeadline = 90 * time.Second

var (
	allowMu sync.Mutex
	allowed = map[string]time.Duration{} // by top-level test name
)

// allowLonger gives t's test d instead of testDeadline, for one that is slow by design.
func allowLonger(t *testing.T, d time.Duration) {
	name, _, _ := strings.Cut(t.Name(), "/")
	allowMu.Lock()
	allowed[name] = d
	allowMu.Unlock()
	t.Cleanup(func() {
		allowMu.Lock()
		delete(allowed, name)
		allowMu.Unlock()
	})
}

func deadlineOf(fn string) time.Duration {
	name, _, _ := strings.Cut(fn, ".") // TestX.func1, a subtest's function, counts as TestX
	allowMu.Lock()
	defer allowMu.Unlock()
	if d, ok := allowed[name]; ok {
		return d
	}
	return testDeadline
}

// watchTests runs for the life of the test binary, looking each second at which tests are running: a goroutine
// in testing.tRunner that isn't waiting for its subtests in t.Run. Tests here don't call t.Parallel, but the
// watch doesn't depend on that.
func watchTests() {
	started := map[string]time.Time{} // goroutine header + test function, since -count reruns a test
	for now := range time.Tick(time.Second) {
		running := map[string]time.Time{}
		for _, g := range bytes.Split(allStacks(), []byte("\n\n")) {
			fn := runningTest(g)
			if fn == "" {
				continue
			}
			header, _, _ := bytes.Cut(g, []byte("\n"))
			id, _, _ := bytes.Cut(header, []byte(" ["))
			key := string(id) + " " + fn
			since, ok := started[key]
			if !ok {
				since = now
			}
			running[key] = since
			if d := deadlineOf(fn); now.Sub(since) > d {
				debug.SetTraceback("all")
				panic(fmt.Sprintf("%s is still running after %s (testDeadline): a hang; every goroutine's stack follows", fn, d))
			}
		}
		started = running
	}
}

// runningTest is the test function goroutine stack g is running, "" when g isn't a test's own goroutine or
// it is a parent waiting for its subtests.
func runningTest(g []byte) string {
	lines := bytes.Split(g, []byte("\n"))
	for i, line := range lines {
		if bytes.HasPrefix(line, []byte("testing.(*T).Run(")) {
			return ""
		}
		if bytes.HasPrefix(line, []byte("testing.tRunner(")) && i >= 2 {
			fn, _, _ := bytes.Cut(lines[i-2], []byte("("))
			_, fn, ok := bytes.Cut(fn, []byte("/providers."))
			if !ok {
				return ""
			}
			return string(fn)
		}
	}
	return ""
}

func allStacks() []byte {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return buf[:n]
		}
		buf = make([]byte, 2*len(buf))
	}
}
