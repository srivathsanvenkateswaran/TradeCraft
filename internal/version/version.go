// Package version is TradeCraft's one version and commit, which every binary prints with -version and
// sends as its User-Agent. The release build sets both:
//
//	go build -ldflags "-X tradecraft/internal/version.Version=0.1.0 -X tradecraft/internal/version.Commit=$(git rev-parse HEAD)"
//
// A build without -ldflags (go run, the start scripts) is a dev build: Version keeps its default and the
// commit comes from what go build stamped, when it stamped one.
package version

import (
	"runtime/debug"
	"strings"
)

// dev is the version of a build that -ldflags didn't stamp.
const dev = "0.1.0-dev"

// Version is TradeCraft's version, set by -ldflags "-X tradecraft/internal/version.Version=0.1.0".
var Version = dev

// Commit is the commit the binary was built from, set by -ldflags "-X tradecraft/internal/version.Commit=<sha>".
// When it is empty, Short reads vcs.revision from the build information instead.
var Commit = ""

// Short is the version and the commit's first 12 characters: "0.1.0 (a1b2c3d4e5f6)", or "0.1.0-dev" when
// no commit is known. A dev build from a checkout with uncommitted changes adds "+dirty" to its commit.
func Short() string { return short(Version, Commit, debug.ReadBuildInfo) }

// UserAgent is what TradeCraft calls itself to the data sources: "TradeCraft/0.1.0".
func UserAgent() string { return "TradeCraft/" + orDev(Version) }

// Line is what -version prints: the binary's release name and Short, as "tradecraft-server 0.1.0 (a1b2c3d4e5f6)".
func Line(binary string) string { return binary + " " + Short() }

func short(version, commit string, info func() (*debug.BuildInfo, bool)) string {
	version = orDev(version)
	dirty := ""
	if commit = strings.TrimSpace(commit); commit == "" {
		if bi, ok := info(); ok {
			for _, s := range bi.Settings {
				switch {
				case s.Key == "vcs.revision":
					commit = s.Value
				case s.Key == "vcs.modified" && s.Value == "true":
					dirty = "+dirty" // built from a checkout with changes the commit doesn't have
				}
			}
		}
	}
	if commit = strings.TrimSpace(commit); commit == "" {
		return version
	}
	return version + " (" + commit[:min(len(commit), 12)] + dirty + ")"
}

func orDev(version string) string {
	if version = strings.TrimSpace(version); version == "" {
		return dev
	}
	return version
}
