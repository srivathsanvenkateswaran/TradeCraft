package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tradecraft/internal/paths"
	"tradecraft/internal/store"
	"tradecraft/internal/version"
)

// fakeOS is the process's environment for FindPaths, with the executable in exeDir, the working directory
// cwd and the user's config and cache folders under base.
func fakeOS(t *testing.T, exeDir, cwd, base string) {
	t.Helper()
	was := pathsEnv
	t.Cleanup(func() { pathsEnv = was })
	pathsEnv = func() paths.Env {
		return paths.Env{
			Getenv:        os.Getenv,
			Executable:    func() (string, error) { return filepath.Join(exeDir, "tradecraft-cli"), nil },
			Getwd:         func() (string, error) { return cwd, nil },
			UserConfigDir: func() (string, error) { return filepath.Join(base, "config"), nil },
			UserCacheDir:  func() (string, error) { return filepath.Join(base, "cache"), nil },
		}
	}
}

func TestTheCLIFindsTheInstalledHome(t *testing.T) {
	t.Setenv("QT_DATA_DIR", "")
	t.Setenv("TRADECRAFT_ROOT", "")
	t.Cleanup(func() { store.DataDir = testData })
	foreign, base, bin := foreignProject(t), t.TempDir(), t.TempDir()
	fakeOS(t, bin, filepath.Join(foreign, "sub"), base)

	p := FindPaths("")
	home := filepath.Join(base, "config", "TradeCraft")
	if p.Root != home || p.DataDir != filepath.Join(home, "data") || p.Problem != "" {
		t.Fatalf("FindPaths = %+v; want the installed home %s", p, home)
	}
	if p.CacheDir != filepath.Join(base, "cache", "TradeCraft") {
		t.Errorf("the cache is %q, want the OS's cache folder", p.CacheDir)
	}

	// A headless write goes into it, under the lock, and nothing lands in the working directory's project.
	l := NewLocal(p, version.Short())
	l.FindApp = func(context.Context, string) string { return "" }
	if _, err := l.AddAlert(context.Background(), []byte(`{"symbol":"btc","conditions":[{"left":"close","op":">","right":1}]}`)); err != nil {
		t.Fatalf("AddAlert in the installed home: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "data", "alerts.json")); err != nil {
		t.Errorf("no alerts.json in the installed home: %v", err)
	}
	if _, err := os.Stat(filepath.Join(foreign, "data")); err == nil {
		t.Error("a data folder appeared in the foreign project")
	}
	// The foreign project's custom indicators aren't loaded: the home's custom/ is.
	if p.CustomDir() != filepath.Join(home, "custom") {
		t.Errorf("CustomDir = %q", p.CustomDir())
	}
}

func TestTheCLIFindsAPortableHome(t *testing.T) {
	t.Setenv("QT_DATA_DIR", "")
	t.Setenv("TRADECRAFT_ROOT", "")
	portable, base := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(portable, "portable.txt"), "")
	fakeOS(t, portable, foreignProject(t), base)
	p := FindPaths("")
	if p.Root != portable || p.DataDir != filepath.Join(portable, "data") || p.CacheDir != filepath.Join(portable, "data", "cache") {
		t.Fatalf("FindPaths = %+v; want the portable home %s with its cache in data/cache", p, portable)
	}
}

func TestTheCLIRootIsAnyFolder(t *testing.T) {
	// --root is the root flag of every binary: any folder that exists, as the desktop's -home.
	t.Setenv("QT_DATA_DIR", "")
	t.Setenv("TRADECRAFT_ROOT", "")
	dir, base := t.TempDir(), t.TempDir()
	fakeOS(t, t.TempDir(), t.TempDir(), base)
	if p := FindPaths(dir); p.Root != dir || p.DataDir != filepath.Join(dir, "data") {
		t.Errorf("--root %s: %+v", dir, p)
	}
	if p := FindPaths(filepath.Join(dir, "nope")); p.Root != "" || !strings.Contains(p.Problem, "there is no folder") {
		t.Errorf("--root to a missing folder: %+v", p)
	}
}
