package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// BuildInfo is build-info.json, attached to every release: what was built and from what. The landing page
// reads the signing state from it.
type BuildInfo struct {
	Version    string
	Commit     string
	Go         string
	PageSHA256 string // of dist/app.wasm.gz, from the page job's dist/build.json
	MacSigned  bool   // Developer ID and notarised; false for an ad-hoc signed app
	// WindowsSigning is "none", "signpath", "azure" or "certificate".
	WindowsSigning string
}

var signingStates = []string{"none", "signpath", "azure", "certificate"}

func (b BuildInfo) validate() error {
	switch {
	case b.Version == "":
		return errors.New("build info has no version")
	case b.Go == "":
		return errors.New("build info has no Go version")
	case !isHex(b.Commit, 40):
		return fmt.Errorf("commit %q is not 40 lower-case hex characters", b.Commit)
	case !isHex(b.PageSHA256, 64):
		return fmt.Errorf("page hash %q is not 64 lower-case hex characters", b.PageSHA256)
	case !contains(signingStates, b.WindowsSigning):
		return fmt.Errorf("windows signing %q is not one of %v", b.WindowsSigning, signingStates)
	}
	return nil
}

// WriteBuildInfo writes the file, indented, with a newline at the end.
func WriteBuildInfo(path string, b BuildInfo) error {
	if err := b.validate(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// ReadBuildInfo reads and validates the file.
func ReadBuildInfo(path string) (BuildInfo, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return BuildInfo{}, err
	}
	var b BuildInfo
	if err := json.Unmarshal(raw, &b); err != nil {
		return BuildInfo{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := b.validate(); err != nil {
		return BuildInfo{}, fmt.Errorf("%s: %w", path, err)
	}
	return b, nil
}

// PageHash reads the sha256 of the page's gzip from the dist/build.json that go generate ./internal/webapp
// wrote.
func PageHash(buildJSON string) (string, error) {
	raw, err := os.ReadFile(buildJSON)
	if err != nil {
		return "", err
	}
	var v struct {
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", fmt.Errorf("%s: %w", buildJSON, err)
	}
	if v.SHA256 == "" {
		return "", fmt.Errorf("%s has no sha256", buildJSON)
	}
	return v.SHA256, nil
}

func isHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
