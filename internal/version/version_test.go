package version

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
)

// buildInfo is a build's information as debug.ReadBuildInfo reports it, with settings as key, value, ...
func buildInfo(settings ...string) func() (*debug.BuildInfo, bool) {
	return func() (*debug.BuildInfo, bool) {
		bi := &debug.BuildInfo{}
		for i := 0; i+1 < len(settings); i += 2 {
			bi.Settings = append(bi.Settings, debug.BuildSetting{Key: settings[i], Value: settings[i+1]})
		}
		return bi, true
	}
}

func noBuildInfo() (*debug.BuildInfo, bool) { return nil, false }

// A build without -ldflags (go run, go test, the start scripts) says it is a dev build, with the commit
// that `go build` stamped when there is one. The version is never empty.
func TestDevBuildsSayDev(t *testing.T) {
	if Version != "0.1.0-dev" || Commit != "" {
		t.Fatalf("without -ldflags Version is %q and Commit %q, want 0.1.0-dev and none", Version, Commit)
	}
	for _, tc := range []struct {
		version, commit string
		info            func() (*debug.BuildInfo, bool)
		want            string
	}{
		{"0.1.0-dev", "", noBuildInfo, "0.1.0-dev"},
		{"0.1.0-dev", "", buildInfo(), "0.1.0-dev"},
		{"0.1.0-dev", "", buildInfo("vcs", "git", "vcs.revision", "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678"), "0.1.0-dev (a1b2c3d4e5f6)"},
		{"0.1.0-dev", "", buildInfo("vcs.revision", "abc"), "0.1.0-dev (abc)"},
		{"", "", noBuildInfo, "0.1.0-dev"},
		{"  ", "", noBuildInfo, "0.1.0-dev"},
		// -X wins over what go build stamped, and a full SHA is shortened to 12.
		{"0.1.0", "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", buildInfo("vcs.revision", "ffffffffffff"), "0.1.0 (a1b2c3d4e5f6)"},
		{"9.9.9", "abc", noBuildInfo, "9.9.9 (abc)"},
		// A dev build from an edited checkout says so: its commit isn't what it was built from.
		{"0.1.0-dev", "", buildInfo("vcs.revision", "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", "vcs.modified", "true"), "0.1.0-dev (a1b2c3d4e5f6+dirty)"},
		{"0.1.0-dev", "", buildInfo("vcs.revision", "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", "vcs.modified", "false"), "0.1.0-dev (a1b2c3d4e5f6)"},
		// The release names its commit with -X, and what go build saw beside it doesn't change that.
		{"0.1.0", "a1b2c3d4e5f6", buildInfo("vcs.revision", "ffffffffffff", "vcs.modified", "true"), "0.1.0 (a1b2c3d4e5f6)"},
	} {
		if got := short(tc.version, tc.commit, tc.info); got != tc.want {
			t.Errorf("short(%q, %q) = %q, want %q", tc.version, tc.commit, got, tc.want)
		}
	}
	// In this test binary nothing was set by -X and go test stamps no revision.
	if got := Short(); !strings.HasPrefix(got, "0.1.0-dev") {
		t.Errorf("Short() = %q", got)
	}
	if got := Line("tradecraft"); got != "tradecraft "+Short() {
		t.Errorf("Line = %q", got)
	}
}

func TestUserAgent(t *testing.T) {
	if got := UserAgent(); got != "TradeCraft/0.1.0-dev" {
		t.Errorf("UserAgent() = %q", got)
	}
	old := Version
	t.Cleanup(func() { Version = old })
	Version = "0.1.0"
	if got := UserAgent(); got != "TradeCraft/0.1.0" {
		t.Errorf("UserAgent() = %q", got)
	}
	Version = ""
	if got := UserAgent(); got != "TradeCraft/0.1.0-dev" {
		t.Errorf("with an empty Version, UserAgent() = %q", got)
	}
}

// The release build's -ldflags reach every binary's -version.
func TestLdflagsSetTheVersion(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two programs")
	}
	gobin := filepath.Join(os.Getenv("GOROOT"), "bin", "go")
	if _, err := os.Stat(gobin); err != nil {
		gobin = "go"
	}
	dir := t.TempDir()
	ldflags := "-X tradecraft/internal/version.Version=9.9.9 -X tradecraft/internal/version.Commit=abc"
	for _, tc := range []struct{ pkg, args, want string }{
		{"tradecraft/cmd/tradecraft", "-version", "tradecraft-server 9.9.9 (abc)"},
		{"tradecraft/cmd/tradecraft-cli", "-version", "tradecraft-cli 9.9.9 (abc)"},
		{"tradecraft/cmd/tradecraft-cli", "--version", "tradecraft-cli 9.9.9 (abc)"},
		{"tradecraft/cmd/tradecraft-cli", "version", "tradecraft-cli 9.9.9 (abc)"},
	} {
		exe := filepath.Join(dir, filepath.Base(tc.pkg))
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		if _, err := os.Stat(exe); err != nil {
			build := exec.Command(gobin, "build", "-ldflags", ldflags, "-o", exe, tc.pkg)
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("go build %s: %v\n%s", tc.pkg, err, out)
			}
		}
		cmd := exec.Command(exe, tc.args)
		cmd.Env = append(os.Environ(), "QT_DATA_DIR="+t.TempDir(), "TRADECRAFT_URL=")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s", tc.pkg, tc.args, err, out)
		}
		if got := strings.TrimSpace(string(out)); got != tc.want {
			t.Errorf("%s %s printed %q, want %q", tc.pkg, tc.args, got, tc.want)
		}
	}
}

// One version string: no Go file outside this package spells the version as a literal.
func TestNoOtherVersionLiteral(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	here, _ := filepath.Abs(".")
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".claude", "node_modules", "testdata", "quant-terminal", "examples":
				return filepath.SkipDir
			}
			if p == here {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(s, "0.1.0") {
					rel, _ := filepath.Rel(root, p)
					t.Errorf("%s spells %q: read tradecraft/internal/version instead", rel, s)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
