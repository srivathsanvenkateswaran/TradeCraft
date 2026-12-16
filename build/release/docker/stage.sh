#!/usr/bin/env bash
# Lays out the Docker image's build context from the release's own Linux server archives:
#
#   stage.sh <context-dir> <archive>...
#
#   archive  tradecraft-server-<version>-linux-<arch>.tar.gz, for x86_64, aarch64 and armv7 (any of them)
#
# The context gets the Dockerfile, home/, each archive's tradecraft-server under dist/server/linux-<platform>
# (amd64, arm64, armv7: Buildx's TARGETARCH and TARGETVARIANT) and the licence files under dist/doc/. Every
# archive has to carry the same licence files. Run it from the repository's root. The release job stages the
# archives it built, and the publish job those of the published release, after checking them.
set -euo pipefail

if [ "$#" -lt 2 ]; then
  echo "usage: $0 <context-dir> <archive>..." >&2
  exit 2
fi
ctx=$1
shift
here=$(cd "$(dirname "$0")" && pwd)

mkdir -p "$ctx/dist/server" "$ctx/dist/doc"
cp "$here/Dockerfile" "$ctx/Dockerfile"
rm -rf "${ctx:?}/home"
cp -R "$here/home" "$ctx/home"

docs=(LICENSE-MIT LICENSE-APACHE NOTICE THIRD_PARTY_NOTICES.txt)
first=
for archive in "$@"; do
  base=$(basename "$archive")
  case $base in
    tradecraft-server-*-linux-x86_64.tar.gz) platform=linux-amd64 ;;
    tradecraft-server-*-linux-aarch64.tar.gz) platform=linux-arm64 ;;
    tradecraft-server-*-linux-armv7.tar.gz) platform=linux-armv7 ;;
    *) echo "stage.sh: $base isn't a Linux server archive of the image's platforms" >&2; exit 1 ;;
  esac
  top=${base%.tar.gz}
  unpacked=$(mktemp -d)
  tar -xzf "$archive" -C "$unpacked"
  if [ ! -f "$unpacked/$top/tradecraft-server" ]; then
    echo "stage.sh: $base has no $top/tradecraft-server" >&2
    exit 1
  fi
  mkdir -p "$ctx/dist/server/$platform"
  install -m 755 "$unpacked/$top/tradecraft-server" "$ctx/dist/server/$platform/tradecraft-server"
  for f in "${docs[@]}"; do
    if [ -z "$first" ]; then
      install -m 644 "$unpacked/$top/$f" "$ctx/dist/doc/$f"
    elif ! cmp -s "$unpacked/$top/$f" "$ctx/dist/doc/$f"; then
      echo "stage.sh: $f in $base differs from the one in $first" >&2
      exit 1
    fi
  done
  first=${first:-$base}
  rm -rf "$unpacked"
  echo "staged $base as $platform"
done
