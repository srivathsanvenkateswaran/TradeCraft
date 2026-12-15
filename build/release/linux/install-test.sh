#!/usr/bin/env bash
# Installs, starts, upgrades and removes the Linux packages in containers of the distributions they are for:
#
#   install-test.sh <arch> <dir> <version>
#
#   arch     x86_64 or aarch64, the runner's own
#   dir      the release's Linux files of <version>, and in <dir>/test the .deb, .rpm and Arch package of
#            the same commit stamped 0.1.0-rc.1 and 0.1.0, for the upgrade
#
# Each container starts from a minimal image with only Xvfb, xauth and Mesa's drivers, as a desktop has
# them, and must get every other library from the package's own dependencies (recommended ones are left
# out). "A window start" is the app's whole window on the fixture under Xvfb, without the network, which
# must draw its first chart and print its idle line (about 30 seconds, as -idle waits 20 seconds after the
# first frame): -version alone would prove only the libraries the binary links, not GLES and EGL's
# drivers, which are opened with dlopen.
#
#   debian:12, ubuntu:24.04   the .deb: install, a window start, remove; then 0.1.0-rc.1, a file in the
#                             data folder, an upgrade to 0.1.0, removal, and the file is still there
#   fedora:44                 the same with the .rpm and dnf
#   archlinux                 the same with the Arch package and pacman (x86_64 only: Arch has no aarch64
#                             image)
#   ubuntu:22.04              with the .deb's dependencies only (the .deb installed, then removed): the
#                             AppImage with --appimage-extract-and-run, as without FUSE, and the tarball's
#                             bin/tradecraft, each with a window start
#   rockylinux:9              glibc 2.34: dnf must refuse the .rpm for its glibc >= 2.35
#
# Then, on the runner itself (Ubuntu 24.04, which has no libfuse2), the AppImage runs as a person would
# run it, which proves its runtime needs only FUSE 3. It runs only on GitHub Actions, as it changes the
# runner's packages.
#
# Inside a container the script runs itself as: install-test.sh --inside <case>.

# shellcheck disable=SC2153 # VERSION and ARCH come from docker run's -e, inside the container
set -euo pipefail

say() { echo "install-test.sh: $*"; }
fail() {
  echo "install-test.sh: $*" >&2
  exit 1
}

# ---------------------------------------------------------------------------------------------- inside

window() { # window <command> [args]: the app's window on the fixture under Xvfb
  local log
  log=$(mktemp)
  say "a window start: $*"
  if ! timeout 240 xvfb-run -a -s "-screen 0 1280x800x24" "$@" -shell -fixture /fixture.csv.gz -idle 1s >"$log" 2>&1; then
    cat "$log"
    fail "the window did not start and stop cleanly: $*"
  fi
  cat "$log"
  grep '^IDLE ' "$log" >/dev/null || fail "no idle line from $*"
}

says_version() { # says_version <version> <command> [args]
  local want=$1 out
  shift
  out=$("$@" -version 2>&1) || fail "$* -version failed: $out"
  echo "$out"
  case $out in *" $want ("*) ;; *) fail "$* -version does not say $want" ;; esac
}

marker=/root/.config/TradeCraft/data/marker.txt

# The package manager of each case: install <file>, remove, version (of the installed package), and the
# recommended packages and whether each exists in the distribution.
pm_setup() {
  case $1 in
    deb)
      export DEBIAN_FRONTEND=noninteractive
      apt-get update -q
      apt-get install -y -q --no-install-recommends xvfb xauth libegl-mesa0 libgl1-mesa-dri
      ;;
    rpm)
      dnf install -y -q --setopt=install_weak_deps=False xorg-x11-server-Xvfb xorg-x11-xauth mesa-libEGL mesa-dri-drivers
      ;;
    arch)
      # pacman's download sandbox needs Landlock, which the container's seccomp profile may not allow.
      sed -i '/^\[options\]/a DisableSandbox' /etc/pacman.conf
      pacman -Syu --noconfirm --needed xorg-server-xvfb xorg-xauth mesa
      ;;
  esac
}
pm_install() {
  case $1 in
    deb) apt-get install -y -q --no-install-recommends "$2" ;;
    rpm) dnf install -y -q --setopt=install_weak_deps=False "$2" ;;
    arch) pacman -U --noconfirm "$2" ;;
  esac
}
pm_remove() {
  case $1 in
    deb) apt-get remove -y -q tradecraft ;;
    rpm) dnf remove -y -q tradecraft ;;
    arch) pacman -R --noconfirm tradecraft ;;
  esac
}
pm_version() {
  case $1 in
    deb) dpkg-query -W -f '${Version}' tradecraft ;;
    rpm) rpm -q --qf '%{VERSION}-%{RELEASE}' tradecraft ;;
    arch) pacman -Q tradecraft | cut -d' ' -f2 ;;
  esac
}
pm_recommends() { # each recommended package exists in the distribution
  local r
  case $1 in
    deb)
      r=$(dpkg-query -W -f '${Recommends}' tradecraft | tr ',' '\n' | sed 's/^ *//; s/ .*//')
      for p in $r; do apt-cache show "$p" >/dev/null || fail "the recommended $p is not in this distribution"; done
      ;;
    rpm)
      r=$(rpm -q --recommends tradecraft | sed 's/ .*//')
      for p in $r; do dnf info -q "$p" >/dev/null || fail "the recommended $p is not in this distribution"; done
      ;;
    arch)
      # "Optional Deps   : a" and then one indented line for each further package
      r=$(pacman -Qi tradecraft | awk '/^Optional Deps/ { f = 1; sub(/^[^:]*: */, ""); print; next } f && /^ / { sub(/^ */, ""); print; next } { f = 0 }' | sed 's/:.*//; s/ .*//')
      for p in $r; do [ "$p" = None ] || pacman -Si "$p" >/dev/null || fail "the recommended $p is not in this distribution"; done
      ;;
  esac
  [ -n "$r" ] || fail "the package recommends nothing"
  say "recommended, and in the distribution: $(echo "$r" | tr '\n' ' ')"
}

ext_of() {
  case $1 in deb) echo deb ;; rpm) echo rpm ;; arch) echo pkg.tar.zst ;; esac
}

native_case() { # the release's package, then the upgrade between the two test packages
  local pm=$1 ext
  ext=$(ext_of "$pm")
  pm_setup "$pm"
  pm_install "$pm" "/pkgs/tradecraft-$VERSION-linux-$ARCH.$ext"
  says_version "$VERSION" tradecraft
  pm_recommends "$pm"
  [ -f /usr/share/applications/io.github.srivathsanvenkateswaran.tradecraft.desktop ] || fail "the desktop file is not installed"
  window tradecraft
  pm_remove "$pm"
  if command -v tradecraft >/dev/null; then fail "tradecraft is still there after its removal"; fi

  pm_install "$pm" "/pkgs/test/tradecraft-0.1.0-rc.1-linux-$ARCH.$ext"
  says_version 0.1.0-rc.1 tradecraft
  local before after
  before=$(pm_version "$pm")
  mkdir -p "$(dirname "$marker")"
  echo kept >"$marker"
  # pacman installs an older version over a newer one with only a warning, so the upgrade's own words count.
  local log
  log=$(mktemp)
  pm_install "$pm" "/pkgs/test/tradecraft-0.1.0-linux-$ARCH.$ext" 2>&1 | tee "$log"
  if grep -i downgrad "$log" >/dev/null; then fail "$pm took 0.1.0 for older than 0.1.0-rc.1"; fi
  says_version 0.1.0 tradecraft
  after=$(pm_version "$pm")
  say "upgraded from $before to $after"
  [ "$before" != "$after" ] || fail "the package manager sees no new version"
  case $pm in
    deb) dpkg --compare-versions "$before" lt "$after" || fail "dpkg orders $after before $before" ;;
    rpm) [ "$(rpm --eval "%{lua: print(rpm.vercmp('$before', '$after'))}")" = -1 ] || fail "rpm orders $after before $before" ;;
    arch) [ "$(vercmp "$before" "$after")" = -1 ] || fail "pacman orders $after before $before" ;;
  esac
  [ "$(cat "$marker")" = kept ] || fail "the upgrade changed the data folder"
  pm_remove "$pm"
  if command -v tradecraft >/dev/null; then fail "tradecraft is still there after its removal"; fi
  [ "$(cat "$marker")" = kept ] || fail "the removal changed the data folder"
  say "$pm: installed, started, upgraded and removed; the data folder was left alone"
}

portable_case() { # the AppImage and the tarball, with only the .deb's dependencies
  pm_setup deb
  pm_install deb "/pkgs/tradecraft-$VERSION-linux-$ARCH.deb"
  pm_remove deb
  if [ -e /dev/fuse ]; then say "this container has /dev/fuse"; fi
  cp "/pkgs/tradecraft-$VERSION-linux-$ARCH.AppImage" /tmp/tradecraft.AppImage
  chmod +x /tmp/tradecraft.AppImage
  # As without FUSE: the runtime unpacks the image into /tmp and runs it from there.
  says_version "$VERSION" /tmp/tradecraft.AppImage --appimage-extract-and-run
  window /tmp/tradecraft.AppImage --appimage-extract-and-run
  mkdir /opt/tc
  tar -xzf "/pkgs/tradecraft-$VERSION-linux-$ARCH.tar.gz" -C /opt/tc
  [ -x /opt/tc/bin/tradecraft ] || fail "the tarball has no bin/tradecraft"
  says_version "$VERSION" /opt/tc/bin/tradecraft
  window /opt/tc/bin/tradecraft
  say "the AppImage and the tarball started with the .deb's dependencies only"
}

old_glibc_case() {
  local out
  if out=$(dnf install -y "/pkgs/tradecraft-$VERSION-linux-$ARCH.rpm" 2>&1); then
    echo "$out"
    fail "dnf installed the .rpm on a system with glibc $(rpm -q --qf '%{VERSION}' glibc)"
  fi
  echo "$out"
  case $out in *"glibc >= 2.35"*) ;; *) fail "dnf refused the .rpm, but not for glibc >= 2.35" ;; esac
  say "dnf refused the .rpm for its glibc >= 2.35"
}

if [ "${1:-}" = --inside ]; then
  if [ "${TC_IN_CONTAINER:-}" != 1 ] || [ ! -f /.dockerenv ]; then
    fail "--inside runs only in the test's own container: it installs and removes system packages"
  fi
  : "${VERSION:?}" "${ARCH:?}" # set by run below
  case ${2:-} in
    deb | rpm | arch) native_case "$2" ;;
    portable) portable_case ;;
    old-glibc) old_glibc_case ;;
    *) fail "unknown case ${2:-}" ;;
  esac
  exit 0
fi

# ------------------------------------------------------------------------------------------------ host

if [ "$#" -ne 3 ]; then
  echo "usage: $0 <arch> <dir> <version>" >&2
  exit 2
fi
arch=$1 dir=$2 version=$3
[ "${GITHUB_ACTIONS:-}" = true ] || fail "this runs on GitHub Actions only: it changes the machine's packages"
case $arch in x86_64 | aarch64) ;; *) fail "'$arch' is not x86_64 or aarch64" ;; esac
dir=$(cd "$dir" && pwd)
need=""
for ext in deb rpm pkg.tar.zst AppImage tar.gz; do need="$need tradecraft-$version-linux-$arch.$ext"; done
for v in 0.1.0-rc.1 0.1.0; do
  for ext in deb rpm pkg.tar.zst; do need="$need test/tradecraft-$v-linux-$arch.$ext"; done
done
for f in $need; do
  [ -f "$dir/$f" ] || fail "$dir/$f is not there"
done

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
fixture=$root/internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz

run() { # run <image> <case>
  say "== $2 in $1"
  docker run --rm -e TC_IN_CONTAINER=1 -e VERSION="$version" -e ARCH="$arch" \
    -v "$dir:/pkgs:ro" -v "$here/install-test.sh:/install-test.sh:ro" -v "$fixture:/fixture.csv.gz:ro" \
    "$1" bash /install-test.sh --inside "$2"
}

run debian:12 deb
run ubuntu:24.04 deb
run fedora:44 rpm
if [ "$arch" = x86_64 ]; then
  run archlinux:latest arch
else
  say "== arch: skipped, as Arch Linux has no official aarch64 image"
fi
run ubuntu:22.04 portable
run rockylinux:9 old-glibc

say "== the AppImage on the runner, with FUSE"
if dpkg -s libfuse2t64 >/dev/null 2>&1 || dpkg -s libfuse2 >/dev/null 2>&1; then
  sudo apt-get remove -y -q libfuse2t64 libfuse2 || true
fi
command -v fusermount3 >/dev/null || sudo apt-get install -y -q fuse3
sudo apt-get install -y -q --no-install-recommends "$dir/tradecraft-$version-linux-$arch.deb"
sudo apt-get remove -y -q tradecraft
app=$(mktemp -d)/tradecraft.AppImage
cp "$dir/tradecraft-$version-linux-$arch.AppImage" "$app"
chmod +x "$app"
out=$("$app" -version 2>&1) || fail "the AppImage did not run on the runner: $out"
echo "$out"
case $out in *" $version ("*) ;; *) fail "the AppImage's -version does not say $version" ;; esac
say "every case passed"
