#!/usr/bin/env bash
# Builds the image from a context that stage.sh laid out, for the three platforms, and loads the
# linux/amd64 one into Docker under <tag> for smoke.sh. It pushes nothing.
#
#   build.sh <context-dir> <version> <tag>
#
# Buildx's docker-container builder builds every platform: nothing runs in the Dockerfile, so no emulator
# is needed. Each platform's root file system is exported, and its tradecraft-server has to be a binary of
# that platform. A multi-platform image can't be loaded without the containerd image store, hence the
# second build of linux/amd64 alone. The loaded image has to say <version> to -version.
set -euo pipefail

if [ "$#" -ne 3 ]; then
  echo "usage: $0 <context-dir> <version> <tag>" >&2
  exit 2
fi
ctx=$1 version=$2 tag=$3

builder=tradecraft-$$
rootfs=$(mktemp -d)
trap 'docker buildx rm "$builder" >/dev/null 2>&1 || true; rm -rf "$rootfs"' EXIT
docker buildx create --name "$builder" --driver docker-container >/dev/null

docker buildx build --builder "$builder" --platform linux/amd64,linux/arm64,linux/arm/v7 \
  --build-arg VERSION="$version" --output "type=local,dest=$rootfs" "$ctx"
for pair in "linux_amd64:x86-64" "linux_arm64:ARM aarch64" "linux_arm_v7:ARM, EABI5"; do
  dir=${pair%%:*}
  want=${pair#*:}
  bin=$rootfs/$dir/usr/local/bin/tradecraft-server
  got=$(file -b "$bin")
  case $got in
    *"$want"*) echo "ok: $dir has a tradecraft-server for $want" ;;
    *) echo "build.sh: $dir's tradecraft-server is: $got" >&2; exit 1 ;;
  esac
  for f in LICENSE-MIT LICENSE-APACHE NOTICE THIRD_PARTY_NOTICES.txt; do
    test -s "$rootfs/$dir/usr/share/doc/tradecraft/$f" || { echo "build.sh: $dir has no $f" >&2; exit 1; }
  done
done

docker buildx build --builder "$builder" --platform linux/amd64 --build-arg VERSION="$version" --load -t "$tag" "$ctx"
got=$(docker run --rm "$tag" -version)
case $got in
  *" $version "* | *" $version") echo "ok: the image's -version says $got" ;;
  *) echo "build.sh: the image's -version says '$got', not $version" >&2; exit 1 ;;
esac
label=$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$tag")
[ "$label" = "$version" ] || { echo "build.sh: the image's version label is '$label'" >&2; exit 1; }
