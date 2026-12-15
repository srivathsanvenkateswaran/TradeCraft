package main

import "strings"

// ParseLikeLauncher is the ArtCraft launcher's parse_asset_name for one stem, as read on 2026-12-09 from
// storytold/craft-launcher (crates/core/src/platform.rs, catalog.rs and docs/install-sources.md). The
// launcher reads <stem>-<version>-<os>-<arch>[-portable].<ext>, with
//
//   - the stem matched without regard to case, and a version that starts with a digit, so that
//     tradecraft-server-... is not the app tradecraft;
//   - the extensions .msi, -portable.zip, .dmg, .AppImage, .deb, .rpm, .pkg.tar.zst, .flatpak and .tar.gz
//     (a plain .zip is not one of them, so server and CLI zips are never taken for the app);
//   - the arch tokens x64, x86_64, arm64, aarch64 and universal;
//   - names made of [A-Za-z0-9._+-] only.
//
// It returns the asset with its stem as the App, and false for a name the launcher would not take.
func ParseLikeLauncher(name, stem string) (Asset, bool) {
	if !validName(name) {
		return Asset{}, false
	}
	base, kind, ok := splitKind(name)
	if !ok {
		return Asset{}, false
	}
	if len(base) <= len(stem)+1 || !strings.EqualFold(base[:len(stem)], stem) || base[len(stem)] != '-' {
		return Asset{}, false
	}
	rest := base[len(stem)+1:] // <version>-<os>-<arch>
	archAt := strings.LastIndexByte(rest, '-')
	if archAt < 0 {
		return Asset{}, false
	}
	arch := rest[archAt+1:]
	if !launcherArch[arch] {
		return Asset{}, false
	}
	rest = rest[:archAt]
	osAt := strings.LastIndexByte(rest, '-')
	if osAt < 0 {
		return Asset{}, false
	}
	os, version := rest[osAt+1:], rest[:osAt]
	if !launcherOS[os] || version == "" || version[0] < '0' || version[0] > '9' {
		return Asset{}, false
	}
	return Asset{App: stem, Version: version, OS: os, Arch: arch, Kind: kind}, true
}

var (
	launcherArch = map[string]bool{"x64": true, "x86_64": true, "arm64": true, "aarch64": true, "universal": true}
	launcherOS   = map[string]bool{"macos": true, "windows": true, "linux": true}
	// Longest first: .pkg.tar.zst must not be read as a .zst of something else, nor -portable.zip as .zip.
	launcherKinds = []string{"-portable.zip", ".pkg.tar.zst", ".tar.gz", ".AppImage", ".flatpak", ".msi", ".dmg", ".deb", ".rpm"}
)

// splitKind cuts the extension the launcher knows off a name. A -portable.zip has the kind "portable.zip".
func splitKind(name string) (base, kind string, ok bool) {
	for _, ext := range launcherKinds {
		if strings.HasSuffix(name, ext) {
			return strings.TrimSuffix(name, ext), strings.TrimLeft(ext, "-."), true
		}
	}
	return "", "", false
}
