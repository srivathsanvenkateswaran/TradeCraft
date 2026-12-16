#!/usr/bin/env bash
# Creates a Buildx builder for the image and makes it the current one:
#
#   builder.sh <name>
#
# It is a docker-container builder, which builds several platforms at once, on BuildKit pinned by the
# digest of its index of platforms (v0.35.2, which is also buildx-stable-1 on 2026-12-16). Unpinned, Buildx
# would pull moby/buildkit:buildx-stable-1, whatever that is that day, and it runs while the publish job
# holds the registry's login. To move it, take the new tag's index digest from
# `docker buildx imagetools inspect moby/buildkit:<tag>`.
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "usage: $0 <name>" >&2
  exit 2
fi
buildkit=moby/buildkit:v0.35.2@sha256:806a47f64ca083ba5729962932a9a5221cce2caf09948e20e671161835091f0c
docker buildx create --name "$1" --driver docker-container --driver-opt "image=$buildkit" --use >/dev/null
