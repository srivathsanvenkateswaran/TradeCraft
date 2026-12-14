package autostart

import (
	"os"
	"path/filepath"
)

// launchAgentsDir is the folder of the user's LaunchAgents. Tests point it at a temp folder.
var launchAgentsDir = func() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents"), nil
}

// A bundled app may use SMAppService.mainApp instead (stage 5). Until then the entry is a LaunchAgent that
// the system reads at the next login. It isn't loaded now: that would start a second copy. On macOS 13 and
// later the system notifies once that a background item was added, the first time the file is written.

func agentPath() (string, error) {
	dir, err := launchAgentsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ID+".plist"), nil
}

func enabled(exe string) (bool, error) {
	path, err := agentPath()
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
	label, got, err := plistProgram(b)
	if err != nil {
		return false, nil // a file we can't read isn't ours
	}
	return label == ID && filepath.Clean(got) == exe, nil
}

func add(exe string) error {
	path, err := agentPath()
	if err != nil {
		return err
	}
	return writeFile(path, plist(exe))
}

func remove() error {
	path, err := agentPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
