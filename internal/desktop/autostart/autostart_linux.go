package autostart

import (
	"os"
	"path/filepath"
	"strings"
)

// autostartDir is the folder the session reads at login: $XDG_CONFIG_HOME/autostart, or ~/.config/autostart
// when that isn't set to an absolute path, as the specification says. Tests point it at a temp folder.
var autostartDir = func() (string, error) {
	if x := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "autostart"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "autostart"), nil
}

func entryPath() (string, error) {
	dir, err := autostartDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, strings.ToLower(Name)+".desktop"), nil
}

func enabled(exe string) (bool, error) {
	path, err := entryPath()
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	got, ok := desktopExec(b)
	return ok && filepath.Clean(got) == exe, nil
}

func add(exe string) error {
	path, err := entryPath()
	if err != nil {
		return err
	}
	return writeFile(path, desktopEntry(exe))
}

func remove() error {
	path, err := entryPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
