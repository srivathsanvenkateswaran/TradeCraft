package paths

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(exe, cwd, cfg string, vars map[string]string) Env {
	return Env{
		Getenv:        func(k string) string { return vars[k] },
		Executable:    func() (string, error) { return exe, nil },
		Getwd:         func() (string, error) { return cwd, nil },
		UserConfigDir: func() (string, error) { return cfg, nil },
	}
}

func write(t *testing.T, text string, path ...string) {
	t.Helper()
	p := filepath.Join(path...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// checkout makes a folder that IsCheckout accepts, with web/ and bin/ in it.
func checkout(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, "module tradecraft\n\ngo 1.27\n", dir, "go.mod")
	write(t, "package web\n", dir, "web", "embed.go")
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestResolveOrder(t *testing.T) {
	co, plain, cfg, root := checkout(t), t.TempDir(), t.TempDir(), t.TempDir()
	portable := t.TempDir()
	write(t, "", portable, "portable.txt")
	withData := t.TempDir()
	if err := os.Mkdir(filepath.Join(withData, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	dataFile := t.TempDir()
	write(t, "", dataFile, "data")
	co2 := checkout(t)
	for _, c := range []struct {
		name, flag, exeDir, cwd string
		vars                    map[string]string
		kind                    Kind
		root                    string
	}{
		{"installed", "", plain, plain, nil, Installed, filepath.Join(cfg, "TradeCraft")},
		{"checkout holding the working directory", "", plain, filepath.Join(co, "web"), nil, Checkout, co},
		{"checkout holding the executable", "", filepath.Join(co, "bin"), plain, nil, Checkout, co},
		{"the executable's checkout beats the working directory's", "", filepath.Join(co, "bin"), co2, nil, Checkout, co},
		{"portable.txt beats a checkout", "", portable, co, nil, Portable, portable},
		{"a data folder next to the executable", "", withData, co, nil, Portable, withData},
		{"a file named data isn't a data folder", "", dataFile, co, nil, Checkout, co},
		{"TRADECRAFT_ROOT beats portable", "", portable, co, map[string]string{"TRADECRAFT_ROOT": root}, Root, root},
		{"the flag beats TRADECRAFT_ROOT", root, portable, co, map[string]string{"TRADECRAFT_ROOT": plain}, Root, root},
	} {
		h, err := Resolve(c.flag, env(filepath.Join(c.exeDir, "tradecraft"), c.cwd, cfg, c.vars))
		if err != nil || h.Kind != c.kind || h.Root != c.root ||
			h.DataDir != filepath.Join(c.root, "data") || h.CustomDir != filepath.Join(c.root, "custom") || h.DataDirFromEnv {
			t.Errorf("%s: %+v, %v", c.name, h, err)
		}
	}
}

// A link to the binary (say from /usr/local/bin) finds the home of the binary itself.
func TestResolveFollowsALinkToTheExecutable(t *testing.T) {
	co, err := filepath.EvalSymlinks(checkout(t))
	if err != nil {
		t.Fatal(err)
	}
	plain := t.TempDir()
	write(t, "", co, "bin", "tradecraft")
	link := filepath.Join(plain, "tradecraft")
	if err := os.Symlink(filepath.Join(co, "bin", "tradecraft"), link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	h, err := Resolve("", env(link, plain, t.TempDir(), nil))
	if err != nil || h.Kind != Checkout || h.Root != co {
		t.Fatalf("%+v, %v; want the checkout %s", h, err, co)
	}
}

func TestDataDirEnv(t *testing.T) {
	co := checkout(t)
	t.Chdir(co)
	// The CLI makes the folder absolute with filepath.Abs too. On Windows `\data` is on the
	// current drive and not below the working directory.
	for _, dir := range []string{filepath.Join("rel", "x"), `\data`, filepath.Join(co, "abs")} {
		want, err := filepath.Abs(dir)
		if err != nil {
			t.Fatal(err)
		}
		h, err := Resolve("", env(filepath.Join(t.TempDir(), "tradecraft"), co, t.TempDir(), map[string]string{"QT_DATA_DIR": dir}))
		if err != nil {
			t.Fatal(err)
		}
		if h.DataDir != want || !filepath.IsAbs(h.DataDir) || !h.DataDirFromEnv {
			t.Errorf("%s: %+v; want %s", dir, h, want)
		}
		if h.Kind != Checkout || h.Root != co || h.CustomDir != filepath.Join(co, "custom") {
			t.Errorf("QT_DATA_DIR changed more than the data folder: %+v", h)
		}
	}
}

func TestRelativeRoot(t *testing.T) {
	cwd := t.TempDir()
	if err := os.Mkdir(filepath.Join(cwd, "home"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)
	want, err := filepath.Abs("home")
	if err != nil {
		t.Fatal(err)
	}
	h, err := Resolve("home", env(filepath.Join(t.TempDir(), "tradecraft"), cwd, t.TempDir(), nil))
	if err != nil || h.Root != want {
		t.Fatalf("%+v, %v; want %s", h, err, want)
	}
}

func TestRootMustExist(t *testing.T) {
	plain := t.TempDir()
	missing := filepath.Join(plain, "no", "such", "folder")
	file := filepath.Join(plain, "file")
	write(t, "", file)
	for _, root := range []string{missing, file} {
		for _, e := range []struct {
			flag string
			vars map[string]string
		}{{root, nil}, {"", map[string]string{"TRADECRAFT_ROOT": root}}} {
			_, err := Resolve(e.flag, env(filepath.Join(plain, "tradecraft"), plain, plain, e.vars))
			if err == nil || !strings.Contains(err.Error(), root) {
				t.Errorf("root %s: the error is %v, which should name the folder", root, err)
			}
		}
	}
}

// The error about a missing folder names what gave it: the caller's flag, or TRADECRAFT_ROOT.
func TestRootErrorNamesTheFlag(t *testing.T) {
	plain := t.TempDir()
	missing := filepath.Join(plain, "missing")
	for _, c := range []struct {
		flag, root string
		vars       map[string]string
		want       string
	}{
		{"-home", missing, nil, "-home: "},
		{"", missing, nil, "--root: "},
		{"-home", "", map[string]string{"TRADECRAFT_ROOT": missing}, "TRADECRAFT_ROOT: "},
	} {
		e := env(filepath.Join(plain, "tradecraft"), plain, plain, c.vars)
		e.RootFlag = c.flag
		_, err := Resolve(c.root, e)
		if err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("flag %q, root %q: the error is %v, want it to start with %q", c.flag, c.root, err, c.want)
		}
	}
}

func TestNoConfigDir(t *testing.T) {
	plain := t.TempDir()
	e := env(filepath.Join(plain, "tradecraft"), plain, "", nil)
	e.UserConfigDir = func() (string, error) { return "", errors.New("neither $XDG_CONFIG_HOME nor $HOME are defined") }
	if h, err := Resolve("", e); err == nil {
		t.Fatalf("no error, but %+v", h)
	}
	// With QT_DATA_DIR the data folder is known all the same.
	data := t.TempDir()
	e.Getenv = func(k string) string { return map[string]string{"QT_DATA_DIR": data}[k] }
	h, err := Resolve("", e)
	if err != nil || h.DataDir != data || !h.DataDirFromEnv || h.Root != data || h.CustomDir != filepath.Join(data, "custom") {
		t.Fatalf("with QT_DATA_DIR: %+v, %v", h, err)
	}
}

func TestResolveCreatesNothing(t *testing.T) {
	plain, cfg := t.TempDir(), t.TempDir()
	h, err := Resolve("", env(filepath.Join(plain, "tradecraft"), plain, cfg, nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cfg, "TradeCraft")); !os.IsNotExist(err) {
		t.Fatalf("Resolve made the home: %v", err)
	}
	if err := h.Ensure(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(cfg, "TradeCraft", "data")); err != nil || !fi.IsDir() {
		t.Fatalf("no data folder after Ensure: %v", err)
	}
}

func TestIsCheckout(t *testing.T) {
	page := t.TempDir()
	write(t, "<html></html>", page, "web", "index.html")
	other := checkout(t)
	write(t, "module tradecraftx\n", other, "go.mod")
	for dir, want := range map[string]bool{page: false, other: false, checkout(t): true} {
		if got := IsCheckout(dir); got != want {
			t.Errorf("IsCheckout(%s) = %v", dir, got)
		}
	}
}

func TestCheckoutAbove(t *testing.T) {
	co := checkout(t)
	if got := CheckoutAbove(filepath.Join(co, "web")); got != co {
		t.Errorf("from web/: %q", got)
	}
	if got := CheckoutAbove(t.TempDir()); got != "" {
		t.Errorf("outside a checkout: %q", got)
	}
}

// withCache is env with a cache folder of its own.
func withCache(e Env, cache string) Env {
	e.UserCacheDir = func() (string, error) { return cache, nil }
	return e
}

func TestInstalledCacheIsTheOSCacheFolder(t *testing.T) {
	plain, cfg, cache := t.TempDir(), t.TempDir(), t.TempDir()
	h, err := Resolve("", withCache(env(filepath.Join(plain, "tradecraft"), plain, cfg, nil), cache))
	if err != nil {
		t.Fatal(err)
	}
	if h.Kind != Installed || h.CacheDir != filepath.Join(cache, "TradeCraft") {
		t.Errorf("installed: kind %v, cache %q, want %q", h.Kind, h.CacheDir, filepath.Join(cache, "TradeCraft"))
	}
	// Without a cache folder (a service without HOME) the cache stays in the data folder.
	e := env(filepath.Join(plain, "tradecraft"), plain, cfg, nil)
	e.UserCacheDir = func() (string, error) { return "", errors.New("no cache folder") }
	if h, _ := Resolve("", e); h.CacheDir != filepath.Join(h.DataDir, "cache") {
		t.Errorf("installed without a cache folder: %q", h.CacheDir)
	}
}

func TestOtherHomesKeepDataCache(t *testing.T) {
	co, plain, cfg, cache, root := checkout(t), t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	portable := t.TempDir()
	write(t, "", portable, "portable.txt")
	for _, c := range []struct {
		name, flag, exeDir, cwd string
		kind                    Kind
	}{
		{"root", root, plain, plain, Root},
		{"portable", "", portable, plain, Portable},
		{"checkout", "", filepath.Join(co, "bin"), plain, Checkout},
	} {
		h, err := Resolve(c.flag, withCache(env(filepath.Join(c.exeDir, "tradecraft"), c.cwd, cfg, nil), cache))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if h.Kind != c.kind || h.CacheDir != filepath.Join(h.DataDir, "cache") {
			t.Errorf("%s: kind %v, cache %q, want %q", c.name, h.Kind, h.CacheDir, filepath.Join(h.DataDir, "cache"))
		}
	}
}

func TestQTDataDirKeepsItsCache(t *testing.T) {
	plain, cfg, cache, data := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	h, err := Resolve("", withCache(env(filepath.Join(plain, "tradecraft"), plain, cfg, map[string]string{"QT_DATA_DIR": data}), cache))
	if err != nil {
		t.Fatal(err)
	}
	if !h.DataDirFromEnv || h.CacheDir != filepath.Join(data, "cache") {
		t.Errorf("QT_DATA_DIR: cache %q, want %q", h.CacheDir, filepath.Join(data, "cache"))
	}
}
