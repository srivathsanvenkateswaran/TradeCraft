package autostart

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// launchAgentsDir is the folder of the user's LaunchAgents. Tests point it at a temp folder.
var launchAgentsDir = func() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents"), nil
}

// The app from its .app on macOS 13 and later is a login item through SMAppService.mainApp, which System
// Settings › General › Login Items lists as TradeCraft (stage 5 overview, decision 16). Registering it removes
// stage 3's LaunchAgent, so that there are never both; a register that the system refuses, as it may for an
// ad-hoc signed build, falls back to the LaunchAgent. A login item that the user has to allow first (System
// Settings › General › Login Items) reads as off, with ErrNeedsApproval, until they do. Anything else (a dev build, a bare binary) has the
// LaunchAgent, which the system reads at the next login. It isn't loaded now: that would start a second copy.
//
// An app run from Downloads before it was moved runs from a random read-only copy (App Translocation), which is
// gone at the next login: Set refuses it with a sentence.

// errTranslocated is Set's refusal of an app that macOS runs from a translocated copy.
var errTranslocated = errors.New("Move TradeCraft to Applications first: it runs from a temporary copy that won't be there at the next login")

// translocated is whether exe is under macOS's App Translocation.
func translocated(exe string) bool { return strings.Contains(exe, "/AppTranslocation/") }

func agentPath() (string, error) {
	dir, err := launchAgentsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ID+".plist"), nil
}

func enabled(exe string) (bool, error) {
	if mainApp.usable() {
		switch mainApp.status() {
		case smEnabled:
			return true, nil
		case smRequiresApproval: // registered, but nothing launches until the user allows it
			return false, ErrNeedsApproval
		}
	}
	return agentEnabled(exe)
}

func openLoginItems() error {
	if !mainApp.usable() {
		return ErrUnsupported
	}
	return mainApp.openSettings()
}

func agentEnabled(exe string) (bool, error) {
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
	if translocated(exe) {
		return errTranslocated
	}
	if mainApp.usable() {
		if err := mainApp.register(); err == nil {
			if err := removeAgent(); err != nil {
				return err
			}
			if mainApp.status() == smRequiresApproval {
				return ErrNeedsApproval
			}
			return nil
		}
	}
	return addAgent(exe)
}

func addAgent(exe string) error {
	path, err := agentPath()
	if err != nil {
		return err
	}
	return writeFile(path, plist(exe))
}

func remove() error {
	if mainApp.usable() {
		if st := mainApp.status(); st == smEnabled || st == smRequiresApproval {
			if err := mainApp.unregister(); err != nil {
				return err
			}
		}
	}
	return removeAgent()
}

func removeAgent() error {
	path, err := agentPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
