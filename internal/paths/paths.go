// Package paths says where TradeCraft keeps its files, for every binary: the home folder that holds
// data/ (layouts, watchlists, drawings, alerts) and custom/ (the user's indicators).
package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Kind is the rule that found the home.
type Kind uint8

const (
	Root      Kind = iota // the --root flag or TRADECRAFT_ROOT
	Portable              // portable.txt or a data folder next to the executable
	Checkout              // a source checkout holding the executable or the working directory
	Installed             // os.UserConfigDir()/TradeCraft
)

// Home is the folder that holds data/ and custom/.
type Home struct {
	Kind           Kind
	Root           string // absolute
	DataDir        string // absolute: QT_DATA_DIR when set, else Root/data
	CustomDir      string // Root/custom
	DataDirFromEnv bool
	// CacheDir holds what can be fetched again, the bar store among it: an installed copy's is the OS's
	// cache folder, os.UserCacheDir()/TradeCraft, which stays out of backups and of a roaming Windows
	// profile; every other home's, and one whose data folder QT_DATA_DIR names, is DataDir/cache.
	CacheDir string
}

// Env is what Resolve reads from the process. Tests fill it in.
type Env struct {
	Getenv        func(string) string
	Executable    func() (string, error)
	Getwd         func() (string, error)
	UserConfigDir func() (string, error)
	// UserCacheDir is the OS's cache folder, for an installed copy's cache. nil, or an error, keeps the cache
	// in the data folder.
	UserCacheDir func() (string, error)
	// RootFlag is the flag that gives Resolve its root, as an error about that folder names it: "-home" for
	// the desktop app. "--root" when empty.
	RootFlag string
}

// OS is the environment of this process.
func OS() Env {
	return Env{Getenv: os.Getenv, Executable: os.Executable, Getwd: os.Getwd, UserConfigDir: os.UserConfigDir, UserCacheDir: os.UserCacheDir}
}

// Resolve finds the home. root is the --root flag, "" when not given. The first of these that applies
// wins: root, TRADECRAFT_ROOT, a portable copy, the checkout that holds the executable, the checkout
// that holds the working directory, the user's config folder. The cache folder follows (Home.CacheDir).
// QT_DATA_DIR replaces only the data folder, and is also the home when there is no config folder (a service
// without HOME). Relative paths are relative to the process's working directory. A root given by the flag or
// TRADECRAFT_ROOT has to be a folder TradeCraft may take (adoptable). Resolve creates nothing.
func Resolve(root string, e Env) (Home, error) {
	data := e.Getenv("QT_DATA_DIR")
	if data != "" {
		abs, err := filepath.Abs(data)
		if err != nil {
			return Home{}, fmt.Errorf("QT_DATA_DIR: %w", err)
		}
		data = abs
	}
	h, err := findRoot(root, data, e)
	if err != nil {
		return Home{}, err
	}
	h.DataDir, h.DataDirFromEnv = data, data != ""
	if data == "" {
		h.DataDir = filepath.Join(h.Root, "data")
	}
	h.CustomDir = filepath.Join(h.Root, "custom")
	h.CacheDir = filepath.Join(h.DataDir, "cache")
	if h.Kind == Installed && !h.DataDirFromEnv && e.UserCacheDir != nil {
		if dir, err := e.UserCacheDir(); err == nil && dir != "" {
			h.CacheDir = filepath.Join(dir, "TradeCraft")
		}
	}
	return h, nil
}

// dataFiles is what only TradeCraft writes in a data folder (internal/instance's own files and its lock).
var dataFiles = []string{"state.json", "alerts.json", "alert-log.json", "desktop.json", "usage.json", "secrets.json",
	"pairing.json", "feeds.json", "tradecraft.lock", "tradecraft-app.json"}

// strayFiles is what a system leaves in any folder it shows, and what keeps an empty folder in an image or a
// repository (the Docker image's /tradecraft has .keep) or a file system's root (a volume's lost+found).
var strayFiles = []string{".DS_Store", "Thumbs.db", "desktop.ini", ".keep", ".gitkeep", "lost+found"}

// adoptable is whether --root or TRADECRAFT_ROOT may make dir the home: a checkout, a portable copy, a folder
// whose data/ TradeCraft wrote, or one that holds nothing but an empty data/ and an empty custom/ (a system's
// stray files aside). Any other folder (a project of the user's, the home folder) would get a data/ and have its
// custom/*.js loaded. TradeCraft itself writes nothing in custom/: a .js file there is somebody's indicator, and
// in a folder without TradeCraft's data it can't be told from another project's script, so it isn't adopted.
func adoptable(dir string) bool {
	if IsCheckout(dir) {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, "portable.txt")); err == nil {
		return true
	}
	data, err := os.ReadDir(filepath.Join(dir, "data"))
	others := 0 // in data/, besides a system's stray files
	for _, e := range data {
		switch {
		case slices.Contains(dataFiles, e.Name()):
			return true
		case !slices.Contains(strayFiles, e.Name()):
			others++
		}
	}
	entries, err2 := os.ReadDir(dir)
	if err2 != nil {
		return false
	}
	for _, e := range entries {
		switch n := e.Name(); {
		case n == "custom" && e.IsDir() && onlyStray(filepath.Join(dir, n)), slices.Contains(strayFiles, n):
		case n == "data" && e.IsDir() && err == nil && others == 0:
		default:
			return false
		}
	}
	return true
}

// onlyStray is whether dir holds nothing but a system's stray files.
func onlyStray(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !slices.Contains(strayFiles, e.Name()) {
			return false
		}
	}
	return true
}

func findRoot(root, data string, e Env) (Home, error) {
	from := e.RootFlag
	if from == "" {
		from = "--root"
	}
	if root == "" {
		root, from = e.Getenv("TRADECRAFT_ROOT"), "TRADECRAFT_ROOT"
	}
	if root != "" {
		dir, err := filepath.Abs(root)
		if err != nil {
			return Home{}, fmt.Errorf("%s: %w", from, err)
		}
		if !isDir(dir) {
			return Home{}, fmt.Errorf("%s: there is no folder %s", from, dir)
		}
		if !adoptable(dir) {
			return Home{}, fmt.Errorf("%s: %s isn't a TradeCraft folder: give an empty folder, a TradeCraft checkout or portable copy, or a folder whose data/ TradeCraft wrote", from, dir)
		}
		return Home{Kind: Root, Root: dir}, nil
	}
	if exe, err := e.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dir := filepath.Dir(exe)
		if _, err := os.Stat(filepath.Join(dir, "portable.txt")); err == nil || isDir(filepath.Join(dir, "data")) {
			return Home{Kind: Portable, Root: dir}, nil
		}
		if co := CheckoutAbove(dir); co != "" {
			return Home{Kind: Checkout, Root: co}, nil
		}
	}
	if cwd, err := e.Getwd(); err == nil {
		if co := CheckoutAbove(cwd); co != "" {
			return Home{Kind: Checkout, Root: co}, nil
		}
	}
	cfg, err := e.UserConfigDir()
	if err != nil && data != "" {
		return Home{Kind: Installed, Root: data}, nil
	}
	if err != nil {
		return Home{}, fmt.Errorf("no folder for TradeCraft's data: %w", err)
	}
	return Home{Kind: Installed, Root: filepath.Join(cfg, "TradeCraft")}, nil
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// Ensure creates the data folder, for its owner only.
func (h Home) Ensure() error { return os.MkdirAll(h.DataDir, 0o700) }

// IsCheckout reports whether dir is a TradeCraft checkout: a go.mod declaring `module tradecraft`
// and web/embed.go. (web/index.html alone matches any web project.)
func IsCheckout(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "web", "embed.go")); err != nil {
		return false
	}
	b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "module" && f[1] == "tradecraft" {
			return true
		}
	}
	return false
}

// CheckoutAbove is the first TradeCraft checkout from dir up, or "".
func CheckoutAbove(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if IsCheckout(d) {
			return d
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}
