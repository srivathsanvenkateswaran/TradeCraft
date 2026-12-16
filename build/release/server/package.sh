#!/usr/bin/env bash
# Makes one release archive of a server or command-line binary:
#
#   package.sh <app> <version> <os> <arch> <binary> <out-dir>
#
#   app      tradecraft-server or tradecraft-cli
#   os, arch the tokens of the file name: linux, macos or windows; x86_64, aarch64, armv7, arm64 or x64
#   binary   the built executable, whatever it is called
#
# The archive is named by `go run ./build/release name` (a .tar.gz for Linux, a .zip for macOS and Windows)
# and holds one folder named like the archive without its extension, with the executable, LICENSE-MIT,
# LICENSE-APACHE, NOTICE and THIRD_PARTY_NOTICES.txt. A server archive has README.txt as well, and on Linux
# the systemd unit tradecraft-server.service. Run it from the repository's root. The files get one
# time (SOURCE_DATE_EPOCH, else the commit's, in UTC) and one owner, so a second run gives the same bytes.
export TZ=UTC # touch -t reads the stamp as local time
export COPYFILE_DISABLE=1 # a Mac's tar would add ._ files for the extended attributes
set -euo pipefail

if [ "$#" -ne 6 ]; then
  echo "usage: $0 <app> <version> <os> <arch> <binary> <out-dir>" >&2
  exit 2
fi
app=$1 version=$2 os=$3 arch=$4 binary=$5 out=$6

name=$(go run ./build/release name -app "$app" -os "$os" -arch "$arch" -version "$version")
top=${name%.tar.gz}
top=${top%.zip}
exe=$app
if [ "$os" = windows ]; then exe=$app.exe; fi

epoch=${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct)}
if date -u -d "@$epoch" +%Y >/dev/null 2>&1; then
  stamp=$(date -u -d "@$epoch" +%Y%m%d%H%M.%S) # GNU date
else
  stamp=$(date -u -r "$epoch" +%Y%m%d%H%M.%S) # BSD date, on a Mac
fi

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/$top" "$out"
install -m 755 "$binary" "$stage/$top/$exe"
install -m 644 LICENSE-MIT LICENSE-APACHE NOTICE "$stage/$top/"
install -m 644 internal/notices/THIRD_PARTY_NOTICES.txt "$stage/$top/THIRD_PARTY_NOTICES.txt"
if [ "$app" = tradecraft-server ]; then
  install -m 644 build/release/server/README.txt "$stage/$top/README.txt"
  if [ "$os" = linux ]; then
    install -m 644 build/release/server/tradecraft-server.service "$stage/$top/tradecraft-server.service"
  fi
fi
find "$stage/$top" -exec touch -h -t "$stamp" {} +

out=$(cd "$out" && pwd)
rm -f "$out/$name"
case $name in
  *.tar.gz)
    if tar --version 2>/dev/null | grep -q 'GNU tar'; then
      tar -C "$stage" --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$epoch" -cf - "$top" | gzip -n -9 >"$out/$name"
    else
      tar -C "$stage" --uid 0 --gid 0 -cf - "$top" | gzip -n -9 >"$out/$name"
    fi
    ;;
  *.zip)
    (cd "$stage" && find "$top" | LC_ALL=C sort | zip -X -q "$out/$name" -@)
    ;;
  *)
    echo "package.sh: no archive form for $name" >&2
    exit 1
    ;;
esac
echo "$out/$name"
