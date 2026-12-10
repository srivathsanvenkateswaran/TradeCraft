package webapp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The start scripts run this test program instead of go and of the server: fakeGo names the file that each
// run writes its arguments to, and fakeFails the go command that fails.
const fakeGo, fakeFails = "TRADECRAFT_FAKE_GO", "TRADECRAFT_FAKE_GO_FAILS"

func TestMain(m *testing.M) {
	log := os.Getenv(fakeGo)
	if log == "" {
		os.Exit(m.Run())
	}
	if err := pretend(log, os.Args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// pretend is a run of go, or of the server that go build -o has made, which is this program again.
func pretend(log string, args []string) error {
	f, err := os.OpenFile(log, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	name := strings.TrimSuffix(filepath.Base(args[0]), ".exe")
	fmt.Fprintln(f, filepath.ToSlash(name+" "+strings.Join(args[1:], " ")))
	if name != "go" {
		return nil
	}
	if args[1] == os.Getenv(fakeFails) {
		return fmt.Errorf("go %s: no network", args[1])
	}
	if args[1] == "build" {
		return install(args[3])
	}
	return nil
}

// install copies this program to path.
func install(path string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o755)
}

// The start scripts build the page, then the server, and start it. When the page can't be built they say how
// to start TradeCraft without it, and stop.
func TestTheStartScripts(t *testing.T) {
	const build = "go build -o bin/tradecraft ./cmd/tradecraft"
	for _, script := range []string{"start.sh", "start.command", "start.bat"} {
		if (runtime.GOOS == "windows") != strings.HasSuffix(script, ".bat") {
			continue
		}
		run := func(fails string) (ran []string, out string, err error) {
			t.Helper()
			dir := filepath.Join(t.TempDir(), "a folder")
			src, err := os.ReadFile(filepath.Join("..", "..", script))
			if err != nil {
				t.Fatal(err)
			}
			exe := "go"
			if runtime.GOOS == "windows" {
				exe += ".exe"
			}
			if err := install(filepath.Join(dir, "path", exe)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, script)
			if err := os.WriteFile(path, src, 0o755); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(dir, "log")
			cmd := exec.Command(path)
			if script == "start.sh" {
				cmd.Args = append(cmd.Args, "-port", "4000")
			}
			cmd.Env = append(os.Environ(), fakeGo+"="+log, fakeFails+"="+fails,
				"PATH="+filepath.Join(dir, "path")+string(os.PathListSeparator)+os.Getenv("PATH"))
			b, err := cmd.CombinedOutput()
			lines, readErr := os.ReadFile(log)
			if readErr != nil {
				t.Fatalf("%s ran nothing: %v\n%s", script, err, b)
			}
			return strings.Split(strings.ReplaceAll(strings.TrimSpace(string(lines)), ".exe", ""), "\n"), string(b), err
		}

		start := "tradecraft -open"
		if script == "start.sh" {
			start += " -port 4000"
		}
		if ran, out, err := run(""); err != nil || !slices.Equal(ran, []string{"go generate ./internal/webapp", build, start}) {
			t.Errorf("%s ran %q: %v\n%s", script, ran, err, out)
		}

		ran, out, err := run("generate")
		if !slices.Equal(ran, []string{"go generate ./internal/webapp"}) {
			t.Errorf("%s with no page ran %q", script, ran)
		}
		if err == nil && script != "start.bat" { // that one ends with its pause
			t.Errorf("%s with no page reports no failure", script)
		}
		out = strings.ReplaceAll(strings.ReplaceAll(out, `\`, "/"), ".exe", "")
		if want := build + " && bin/" + start; !strings.Contains(out, want) {
			t.Errorf("%s with no page doesn't say %q:\n%s", script, want, out)
		}

		// A server that can't be built isn't the page's fault.
		if ran, out, _ := run("build"); len(ran) != 2 || strings.Contains(out, "without it") {
			t.Errorf("%s with no server ran %q:\n%s", script, ran, out)
		}
	}
}
