#!/usr/bin/env bash
# Checks the dependencies nfpm.yaml declares against what the desktop binary needs:
#
#   check-deps.sh <binary> <nfpm.yaml>
#
# Run on the Ubuntu runner that built the binary. For every library the binary links directly (readelf's
# NEEDED entries; the libraries those pull in are their own packages' business), ldd says where it is and
# dpkg which package holds it, and the .deb must depend on that package. GLES is opened with dlopen, so
# no tool finds it: the .deb must depend on libgles2 anyway, and recommend the Vulkan loader (dlopen too)
# and the desktop portal. Every .deb entry must have its counterpart, by the table below, in the same list
# of the .rpm and the Arch package; install-test.sh proves the table by installing each package. Each
# format must declare glibc's floor, and no symbol of the binary may need a newer glibc than that.
#
# Prints what it found, then every problem, and fails if there is one.
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "usage: $0 <binary> <nfpm.yaml>" >&2
  exit 2
fi
binary=$1 config=$2
[ -f "$binary" ] || { echo "check-deps.sh: $binary is not there" >&2; exit 2; }
[ -f "$config" ] || { echo "check-deps.sh: $config is not there" >&2; exit 2; }

floor=2.35

# The Debian package's counterparts: the Fedora package, then the Arch package.
counterpart() {
  case $1 in
    libegl1) echo "libglvnd-egl libglvnd" ;;
    libgles2) echo "libglvnd-gles libglvnd" ;;
    libwayland-client0) echo "libwayland-client wayland" ;;
    libwayland-cursor0) echo "libwayland-cursor wayland" ;;
    libwayland-egl1) echo "libwayland-egl wayland" ;;
    libx11-6) echo "libX11 libx11" ;;
    libx11-xcb1) echo "libX11-xcb libx11" ;;
    libxkbcommon0) echo "libxkbcommon libxkbcommon" ;;
    libxkbcommon-x11-0) echo "libxkbcommon-x11 libxkbcommon-x11" ;;
    libxcursor1) echo "libXcursor libxcursor" ;;
    libxfixes3) echo "libXfixes libxfixes" ;;
    libvulkan1) echo "vulkan-loader vulkan-icd-loader" ;;
    xdg-desktop-portal) echo "xdg-desktop-portal xdg-desktop-portal" ;;
    *) return 1 ;;
  esac
}

# list <format> <field>: the entries of overrides.<format>.<field>, one per line. nfpm.yaml writes them as
# block lists ("- entry"), or [] for none. (grep below reads all its input, without -q: under pipefail an
# early exit would fail the pipe.)
list() {
  awk -v want_format="$1" -v want_field="$2" '
    /^[^ #]/ { in_overrides = ($0 ~ /^overrides:/); format = ""; field = ""; next }
    !in_overrides { next }
    /^  [A-Za-z]/ { line = $0; sub(/^ +/, "", line); sub(/:.*/, "", line); format = line; field = ""; next }
    /^    [A-Za-z]/ { line = $0; sub(/^ +/, "", line); sub(/:.*/, "", line); field = line; next }
    format == want_format && field == want_field && /^ *- / {
      line = $0; sub(/^ *- */, "", line); sub(/ +$/, "", line); gsub(/^"|"$/, "", line); print line
    }
  ' "$config"
}

# The name of an entry without its version: "libc6 (>= 2.35)", "glibc >= 2.35" and "glibc>=2.35" are libc6
# and glibc.
names() { sed 's/[ <>=(].*//'; }

has() { # has <format> <field> <name>
  list "$1" "$2" | names | grep -xF "$3" >/dev/null
}

problems=""
problem() { problems="$problems  $*"$'\n'; }

# What the binary links, and where ldd finds each.
needed=$(readelf -d "$binary" | sed -n 's/.*(NEEDED).*\[\(.*\)\].*/\1/p')
ldd_out=$(ldd "$binary")
want_depends=""
echo "The binary links:"
for lib in $needed; do
  case $lib in
    libc.so.* | libm.so.* | libpthread.so.* | libdl.so.* | librt.so.* | libresolv.so.* | libutil.so.* | ld-linux*)
      echo "  $lib (glibc)"
      continue
      ;;
  esac
  path=$(echo "$ldd_out" | awk -v l="$lib" '$1 == l && $2 == "=>" { print $3; exit }')
  if [ -z "$path" ] || [ "$path" = not ]; then
    problem "ldd can't find $lib on this runner"
    continue
  fi
  pkg=""
  # /lib is a link to /usr/lib on Ubuntu, and dpkg knows the files by the path they were installed at.
  for p in "$path" "/usr$path" "$(readlink -f "$path" 2>/dev/null || true)"; do
    [ -n "$p" ] || continue
    pkg=$(dpkg -S "$p" 2>/dev/null | head -1 | cut -d: -f1) || true
    [ -z "$pkg" ] || break
  done
  if [ -z "$pkg" ]; then
    problem "dpkg doesn't know which package holds $path ($lib)"
    continue
  fi
  echo "  $lib from $pkg"
  want_depends="$want_depends $pkg"
done
want_depends="$want_depends libgles2" # dlopen
want_recommends="libvulkan1 xdg-desktop-portal" # dlopen, and D-Bus

for field in depends recommends; do
  if [ "$field" = depends ]; then want=$want_depends; else want=$want_recommends; fi
  # What must be there, and whatever else the .deb declares, without glibc's line.
  # shellcheck disable=SC2086 # $want is a list of words
  all=$( (printf '%s\n' $want; list deb "$field" | names) | grep -v '^libc6$' | grep -v '^$' | LC_ALL=C sort -u)
  for w in $want; do
    has deb "$field" "$w" || problem "the deb's $field lacks $w"
  done
  for d in $all; do
    if ! pair=$(counterpart "$d"); then
      problem "no rpm and Arch counterpart is known for $d: add it to check-deps.sh's table"
      continue
    fi
    rpm=${pair% *} arch=${pair#* }
    has rpm "$field" "$rpm" || problem "the rpm's $field lacks $rpm (for $d)"
    has archlinux "$field" "$arch" || problem "the archlinux $field lacks $arch (for $d)"
  done
done

# glibc's floor, declared in each format's own way.
list deb depends | grep -xF "libc6 (>= $floor)" >/dev/null || problem "the deb's depends lacks libc6 (>= $floor)"
list rpm depends | grep -xF "glibc >= $floor" >/dev/null || problem "the rpm's depends lacks glibc >= $floor"
list archlinux depends | grep -xF "glibc>=$floor" >/dev/null || problem "the archlinux depends lacks glibc>=$floor"
newest=$(objdump -T "$binary" | grep -o 'GLIBC_[0-9][0-9.]*' | sed 's/GLIBC_//' | LC_ALL=C sort -t. -k1,1n -k2,2n -k3,3n | tail -1)
echo "The newest glibc symbol it needs: ${newest:-none}"
if [ -n "$newest" ] && ! awk -v a="$newest" -v b="$floor" 'BEGIN {
  split(a, x, "."); split(b, y, ".")
  for (i = 1; i <= 3; i++) { if (x[i] + 0 < y[i] + 0) exit 0; if (x[i] + 0 > y[i] + 0) exit 1 }
  exit 0 }'; then
  problem "the binary needs glibc $newest, newer than the declared floor $floor"
fi

if [ -n "$problems" ]; then
  echo "check-deps.sh: nfpm.yaml does not match the binary:" >&2
  printf '%s' "$problems" >&2
  exit 1
fi
echo "The declared dependencies match."
