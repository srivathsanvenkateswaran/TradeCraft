package main

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The scripts of build/release/linux pack the desktop app on an Ubuntu runner. The tarball needs only bash,
// tar and gzip, so it is made here from a stub binary; the AppImage and the native packages need
// appimagetool and nFPM and are made and installed only in the workflow. check-deps.sh is run here with
// stand-ins for readelf, objdump, ldd and dpkg that answer as they do for the real binary on the runner (the list of the x86_64 and aarch64 builds, run 49608500341).

const bundleID = "io.github.srivathsanvenkateswaran.tradecraft"

func needTools(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
}

// linuxScript runs a script of build/release/linux from the repository's root.
func linuxScript(t *testing.T, env []string, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{filepath.Join("build", "release", "linux", name)}, args...)...)
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// desktopEntry is the [Desktop Entry] group of a .desktop file as key=value pairs.
func desktopEntry(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	kv := map[string]string{}
	group := ""
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			group = line
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && group == "[Desktop Entry]" {
			kv[k] = v
		}
	}
	return kv
}

// The desktop file's name, its icon and the window's WM class are the bundle id (Gio's app.ID), so that a
// desktop groups the running window under the installed entry and its icon.
func TestTheDesktopFileIds(t *testing.T) {
	src, err := os.ReadFile("../../internal/desktop/autostart/autostart.go")
	if err != nil {
		t.Fatal(err)
	}
	id := regexp.MustCompile(`const ID = "([^"]+)"`).FindSubmatch(src)
	if id == nil || string(id[1]) != bundleID {
		t.Fatalf("autostart.ID is not %s", bundleID)
	}
	kv := desktopEntry(t, filepath.Join("linux", bundleID+".desktop"))
	want := map[string]string{
		"Type": "Application", "Name": "TradeCraft", "Exec": "tradecraft", "Icon": bundleID,
		"Terminal": "false", "StartupWMClass": bundleID, "Categories": "Office;Finance;",
	}
	for k, v := range want {
		if kv[k] != v {
			t.Errorf("%s is %q, want %q", k, kv[k], v)
		}
	}
	raw, err := os.ReadFile(filepath.Join("linux", bundleID+".metainfo.xml.in"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		"<id>" + bundleID + "</id>",
		`<launchable type="desktop-id">` + bundleID + ".desktop</launchable>",
		"<project_license>MIT OR Apache-2.0</project_license>",
		"<metadata_license>CC0-1.0</metadata_license>",
		`<content_rating type="oars-1.1"`,
		`<release version="@VERSION@" date="@DATE@"`,
	} {
		if !strings.Contains(string(raw), s) {
			t.Errorf("the metainfo has no %s", s)
		}
	}
	if strings.Contains(strings.ToLower(string(raw)), "tradingview") {
		t.Error("the metainfo names TradingView")
	}
}

// tarball makes the tarball from a stub binary and returns its entries by name.
func tarball(t *testing.T, version, arch string) (map[string]*tar.Header, map[string]string, []byte) {
	t.Helper()
	needTools(t, "bash", "tar", "gzip", "go")
	dir := t.TempDir()
	bin := filepath.Join(dir, "tradecraft")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho stub\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	msg, err := linuxScript(t, []string{"BUNDLE_ID=" + bundleID, "SOURCE_DATE_EPOCH=1765700000"}, "package.sh", "tarball", version, arch, bin, out)
	if err != nil {
		t.Fatalf("%v\n%s", err, msg)
	}
	path := filepath.Join(out, "tradecraft-"+version+"-linux-"+arch+".tar.gz")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v\n%s", err, msg)
	}
	f, _ := os.Open(path)
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	r := tar.NewReader(z)
	hdrs := map[string]*tar.Header{}
	bodies := map[string]string{}
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimPrefix(h.Name, "./")
		hdrs[name] = h
		b, _ := io.ReadAll(r)
		bodies[name] = string(b)
	}
	return hdrs, bodies, raw
}

// The launcher unpacks the tarball and looks for bin/<app> and share/ at its root.
func TestTheTarballHasNoTopFolder(t *testing.T) {
	hdrs, _, _ := tarball(t, "0.0.0-pr.12", "x86_64") // a dry run's version
	for name := range hdrs {
		top := strings.SplitN(strings.TrimSuffix(name, "/"), "/", 2)[0]
		if top != "bin" && top != "share" {
			t.Errorf("%s is not under bin/ or share/", name)
		}
	}
}

func TestTheTarballLayout(t *testing.T) {
	hdrs, bodies, first := tarball(t, "0.1.0-rc.1", "aarch64")
	var files []string
	for name, h := range hdrs {
		if h.Typeflag == tar.TypeReg {
			files = append(files, name)
		}
	}
	slices.Sort(files)
	want := []string{
		"bin/tradecraft",
		"share/applications/" + bundleID + ".desktop",
		"share/doc/tradecraft/LICENSE-APACHE",
		"share/doc/tradecraft/LICENSE-MIT",
		"share/doc/tradecraft/NOTICE",
		"share/doc/tradecraft/THIRD_PARTY_NOTICES.txt",
	}
	for _, n := range []string{"128", "16", "24", "256", "32", "48", "512", "64"} {
		want = append(want, "share/icons/hicolor/"+n+"x"+n+"/apps/"+bundleID+".png")
	}
	want = append(want, "share/icons/hicolor/scalable/apps/"+bundleID+".svg", "share/metainfo/"+bundleID+".metainfo.xml")
	slices.Sort(want)
	if !slices.Equal(files, want) {
		t.Errorf("the tarball holds\n%s\nwant\n%s", strings.Join(files, "\n"), strings.Join(want, "\n"))
	}
	if h := hdrs["bin/tradecraft"]; h == nil || h.Mode&0o777 != 0o755 {
		t.Errorf("bin/tradecraft is not 0755")
	}
	for name, h := range hdrs {
		if h.Typeflag == tar.TypeReg && name != "bin/tradecraft" && h.Mode&0o777 != 0o644 {
			t.Errorf("%s is %o, want 644", name, h.Mode&0o777)
		}
		if h.Uid != 0 || h.Gid != 0 {
			t.Errorf("%s is owned by %d:%d", name, h.Uid, h.Gid)
		}
	}
	meta := bodies["share/metainfo/"+bundleID+".metainfo.xml"]
	if !strings.Contains(meta, `<release version="0.1.0-rc.1" date="2025-12-14"`) || strings.Contains(meta, "@") {
		t.Errorf("the metainfo's release is not filled in:\n%s", meta)
	}
	if bodies["share/icons/hicolor/256x256/apps/"+bundleID+".png"] == "" {
		t.Error("the 256 icon is empty")
	}
	// A second run gives the same bytes.
	_, _, second := tarball(t, "0.1.0-rc.1", "aarch64")
	if string(first) != string(second) {
		t.Error("a second run gives other bytes")
	}
}

func TestLinuxPackageRefusesWhatItCantName(t *testing.T) {
	needTools(t, "bash")
	bin := filepath.Join(t.TempDir(), "tradecraft")
	os.WriteFile(bin, []byte("x"), 0o755)
	out := t.TempDir()
	good := []string{"BUNDLE_ID=" + bundleID}
	for name, c := range map[string]struct {
		env  []string
		args []string
	}{
		"an unknown kind":      {good, []string{"zip", "0.1.0", "x86_64", bin, out}},
		"a bad version":        {good, []string{"tarball", "0.1.0|x", "x86_64", bin, out}},
		"a beta":               {good, []string{"tarball", "0.1.0-beta", "x86_64", bin, out}},
		"an rc without a dot":  {good, []string{"tarball", "0.1.0-rc1", "x86_64", bin, out}},
		"two pre-releases":     {good, []string{"tarball", "0.1.0-rc.1.2", "x86_64", bin, out}},
		"an unknown arch":      {good, []string{"tarball", "0.1.0", "armv7", bin, out}},
		"a missing binary":     {good, []string{"tarball", "0.1.0", "x86_64", bin + "x", out}},
		"no bundle id":         {[]string{"BUNDLE_ID="}, []string{"tarball", "0.1.0", "x86_64", bin, out}},
		"another bundle id":    {[]string{"BUNDLE_ID=io.example.other"}, []string{"tarball", "0.1.0", "x86_64", bin, out}},
		"an AppImage, no tool": {append([]string{"APPIMAGETOOL=", "APPIMAGE_RUNTIME="}, good...), []string{"appimage", "0.1.0", "x86_64", bin, out}},
		"native, no nfpm":      {append([]string{"NFPM=/nonexistent/nfpm"}, good...), []string{"native", "0.1.0", "x86_64", bin, out}},
	} {
		if msg, err := linuxScript(t, c.env, "package.sh", c.args...); err == nil || !regexp.MustCompile(`(?m)^package\.sh: `).MatchString(msg) {
			t.Errorf("%s was accepted: %v\n%s", name, err, msg)
		}
	}
}

// fakeELF stands in for readelf, objdump, ldd and dpkg on a binary that links what FAKE_NEEDED lists. Each
// library is found at /lib/<triplet>/<name>, which dpkg doesn't know (Ubuntu installs into /usr/lib and
// /lib is a link to it), and at /usr/lib/<triplet>/<name>, which it does.
const fakeELF = `#!/usr/bin/env bash
set -euo pipefail
pkg() {
  case $1 in
  libEGL.so.1) echo libegl1 ;;
  libwayland-client.so.0) echo libwayland-client0 ;;
  libwayland-cursor.so.0) echo libwayland-cursor0 ;;
  libwayland-egl.so.1) echo libwayland-egl1 ;;
  libX11.so.6) echo libx11-6 ;;
  libX11-xcb.so.1) echo libx11-xcb1 ;;
  libxkbcommon.so.0) echo libxkbcommon0 ;;
  libxkbcommon-x11.so.0) echo libxkbcommon-x11-0 ;;
  libXcursor.so.1) echo libxcursor1 ;;
  libXfixes.so.3) echo libxfixes3 ;;
  libfoo.so.1) echo libfoo1 ;;
  libc.so.6|libm.so.6) echo libc6 ;;
  *) return 1 ;;
  esac
}
case $(basename "$0") in
readelf)
  for l in $FAKE_NEEDED; do echo " 0x0000000000000001 (NEEDED)             Shared library: [$l]"; done ;;
objdump)
  echo "0000000000000000      DF *UND*  0000000000000000 (GLIBC_2.34) __libc_start_main"
  echo "0000000000000000      DF *UND*  0000000000000000 (${FAKE_GLIBC:-GLIBC_2.32}) pthread_attr_getstacksize" ;;
ldd)
  for l in $FAKE_NEEDED; do
    if [ "$l" = "${FAKE_MISSING:-}" ]; then echo "	$l => not found"; else echo "	$l => /lib/x86_64-linux-gnu/$l (0x00007f0000000000)"; fi
  done
  echo "	libffi.so.8 => /lib/x86_64-linux-gnu/libffi.so.8 (0x00007f0000000000)"
  echo "	/lib64/ld-linux-x86-64.so.2 (0x00007f0000000000)" ;;
dpkg)
  [ "$1" = -S ] || exit 2
  case $2 in
  /usr/lib/x86_64-linux-gnu/*) p=$(pkg "$(basename "$2")") && echo "$p:amd64: $2" && exit 0 ;;
  esac
  echo "dpkg-query: no path found matching pattern $2" >&2
  exit 1 ;;
esac
`

const realNeeded = "libEGL.so.1 libwayland-client.so.0 libwayland-cursor.so.0 libwayland-egl.so.1 libX11.so.6 libxkbcommon.so.0 " +
	"libxkbcommon-x11.so.0 libX11-xcb.so.1 libXcursor.so.1 libXfixes.so.3 libc.so.6"

func checkDeps(t *testing.T, config string, env ...string) (string, error) {
	t.Helper()
	needTools(t, "bash", "awk")
	dir := t.TempDir()
	for _, n := range []string{"readelf", "objdump", "ldd", "dpkg"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(fakeELF), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(dir, "tradecraft")
	os.WriteFile(bin, []byte("ELF"), 0o755)
	env = append([]string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"), "FAKE_NEEDED=" + realNeeded}, env...)
	return linuxScript(t, env, "check-deps.sh", bin, config)
}

// With nothing declared, every library is named: those the binary links, GLES, which Gio opens with dlopen,
// and glibc's floor.
func TestCheckDepsNamesEveryMissingLibrary(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "nfpm.yaml")
	os.WriteFile(empty, []byte("name: tradecraft\noverrides:\n  deb:\n    depends: []\n  rpm:\n    depends: []\n  archlinux:\n    depends: []\n"), 0o644)
	out, err := checkDeps(t, empty)
	if err == nil {
		t.Fatalf("empty lists passed:\n%s", out)
	}
	for _, s := range []string{"libegl1", "libwayland-client0", "libxkbcommon-x11-0", "libxfixes3", "libgles2", "libglvnd-gles", "libvulkan1", "vulkan-icd-loader", "xdg-desktop-portal", "libc6 (>= 2.35)", "glibc >= 2.35", "glibc>=2.35"} {
		if !strings.Contains(out, s) {
			t.Errorf("the output does not name %s:\n%s", s, out)
		}
	}
}

func TestCheckDepsPassesOnTheRealFile(t *testing.T) {
	out, err := checkDeps(t, "build/release/linux/nfpm.yaml")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestCheckDepsFailsOnWhatItCantPlace(t *testing.T) {
	for name, env := range map[string][]string{
		"a library ldd can't find":              {"FAKE_MISSING=libXfixes.so.3"},
		"a library with no other distributions": {"FAKE_NEEDED=" + realNeeded + " libfoo.so.1"},
		"a symbol newer than the floor":         {"FAKE_GLIBC=GLIBC_2.38"},
	} {
		out, err := checkDeps(t, "build/release/linux/nfpm.yaml", env...)
		if err == nil {
			t.Errorf("%s passed:\n%s", name, out)
		}
	}
}

func TestTheLinuxInstallTestRunsOnActionsOnlyAndWantsItsFiles(t *testing.T) {
	needTools(t, "bash")
	dir := t.TempDir()
	if out, err := linuxScript(t, []string{"GITHUB_ACTIONS=true"}, "install-test.sh", "x86_64", dir, "0.1.0"); err == nil || !strings.Contains(out, "is not there") {
		t.Errorf("an empty folder: %v\n%s", err, out)
	}
	if out, err := linuxScript(t, []string{"GITHUB_ACTIONS="}, "install-test.sh", "x86_64", dir, "0.1.0"); err == nil || !strings.Contains(out, "GitHub Actions only") {
		t.Errorf("outside Actions: %v\n%s", err, out)
	}
	// The part that installs packages runs only inside the test's own container.
	if out, err := linuxScript(t, []string{"GITHUB_ACTIONS=true", "TC_IN_CONTAINER="}, "install-test.sh", "--inside", "deb"); err == nil || !strings.Contains(out, "container") {
		t.Errorf("--inside outside a container: %v\n%s", err, out)
	}
}

// The Linux jobs read no secret and name no environment, download their tools only with a checksum, and a
// failed build or install test stops the release.
func TestWorkflowLinuxJobs(t *testing.T) {
	raw, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	wf := string(raw)
	bodies := map[string]string{}
	for _, job := range []string{"linux", "linux-test"} {
		_, body, ok := strings.Cut(wf, "\n  "+job+":\n")
		if !ok {
			t.Errorf("no job %s", job)
			continue
		}
		if end := regexp.MustCompile(`(?m)^  [a-z#]`).FindStringIndex(body); end != nil {
			body = body[:end[0]]
		}
		bodies[job] = body
		if strings.Contains(body, "secrets.") || strings.Contains(body, "environment:") {
			t.Errorf("job %s reads a secret or names an environment", job)
		}
		if !regexp.MustCompile(`collect:\n    needs: \[[^\]]*\b` + job + `\b`).MatchString(wf) {
			t.Errorf("collect does not need %s", job)
		}
	}
	if !regexp.MustCompile(`(?m)^  FAMILIES: [a-z,]*\blinux\b`).MatchString(wf) {
		t.Error("FAMILIES does not hold linux")
	}
	b := bodies["linux"]
	for _, s := range []string{"runner: ubuntu-22.04\n", "runner: ubuntu-22.04-arm\n", "name: assets-linux-${{ matrix.arch }}", "check-deps.sh", "desktop-file-validate", "appstreamcli validate"} {
		if !strings.Contains(b, s) {
			t.Errorf("the linux job has no %q", s)
		}
	}
	// Every download is checked against a SHA-256 written in the workflow.
	checks := regexp.MustCompile(`(?m)^ *echo "\$[A-Z0-9_]+_SHA256  [^"]+" \| sha256sum -c -$`).FindAllString(b, -1)
	if n, m := strings.Count(b, "curl "), len(checks); n == 0 || n != m {
		t.Errorf("the linux job downloads %d files and checks %d", n, m)
	}
	if !strings.Contains(bodies["linux-test"], "install-test.sh") {
		t.Error("linux-test does not run install-test.sh")
	}
}
