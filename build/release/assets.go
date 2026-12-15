package main

import (
	"strings"
)

// Asset is one file of a release. The desktop app is "tradecraft", the headless server "tradecraft-server"
// and the command line "tradecraft-cli".
type Asset struct{ App, Version, OS, Arch, Kind string }

// Name is the file name: <app>-<version>-<os>-<arch>[-portable].<ext>, such as
// tradecraft-0.1.0-windows-x64-portable.zip or tradecraft-server-0.1.0-linux-armv7.tar.gz.
func (a Asset) Name() string {
	base := a.App + "-" + a.Version + "-" + a.OS + "-" + a.Arch
	if a.Kind == "portable.zip" {
		return base + "-portable.zip"
	}
	return base + "." + a.Kind
}

// The files that describe a release and are listed beside its assets.
const (
	SumsFile = "SHA256SUMS.txt"
	InfoFile = "build-info.json"
)

// The families of a release. The desktop app is three of them, one per system.
const (
	FamilyMacOS   = "macos"
	FamilyWindows = "windows"
	FamilyLinux   = "linux"
	FamilyServer  = "server"
	FamilyCLI     = "cli"
)

// AllFamilies is every family, in the order a release lists them.
var AllFamilies = []string{FamilyMacOS, FamilyWindows, FamilyLinux, FamilyServer, FamilyCLI}

// platform is a system and architecture as its file name says them.
type platform struct{ os, arch string }

// The server and the command line are built for these seven platforms.
var binaryPlatforms = []platform{
	{"linux", "x86_64"}, {"linux", "aarch64"}, {"linux", "armv7"},
	{"macos", "arm64"}, {"macos", "x86_64"},
	{"windows", "x64"}, {"windows", "arm64"},
}

// DefaultKind is the archive a bare server or command-line binary comes in: a zip for macOS and Windows,
// a gzipped tar for Linux, where a tar keeps the executable bit as the system expects it.
func DefaultKind(os string) string {
	if os == "linux" {
		return "tar.gz"
	}
	return "zip"
}

// Expected is every asset a release of version holds for the families, in the order of AllFamilies. The
// total at the first release, all five families, is 29: one .dmg, four Windows files, ten Linux files and
// seven archives each of the server and the command line. SHA256SUMS.txt and build-info.json come beside
// them and are not listed here.
func Expected(version string, families []string) []Asset {
	var out []Asset
	for _, f := range AllFamilies {
		if !contains(families, f) {
			continue
		}
		app := func(os, arch, kind string) {
			out = append(out, Asset{App: "tradecraft", Version: version, OS: os, Arch: arch, Kind: kind})
		}
		switch f {
		case FamilyMacOS:
			app("macos", "universal", "dmg")
		case FamilyWindows:
			for _, arch := range []string{"x64", "arm64"} {
				app("windows", arch, "msi")
				app("windows", arch, "portable.zip")
			}
		case FamilyLinux:
			for _, arch := range []string{"x86_64", "aarch64"} {
				for _, kind := range []string{"AppImage", "deb", "rpm", "pkg.tar.zst", "tar.gz"} {
					app("linux", arch, kind)
				}
			}
		case FamilyServer, FamilyCLI:
			name := "tradecraft-server"
			if f == FamilyCLI {
				name = "tradecraft-cli"
			}
			for _, p := range binaryPlatforms {
				out = append(out, Asset{App: name, Version: version, OS: p.os, Arch: p.arch, Kind: DefaultKind(p.os)})
			}
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// validName reports whether a file name uses only the characters the launcher accepts: [A-Za-z0-9._+-].
func validName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune("._+-", r):
		default:
			return false
		}
	}
	return true
}
