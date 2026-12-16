#!/usr/bin/env bash
# Prints true when the image of <version> is to be tagged latest, and false otherwise:
#
#   latest.sh <version> <prerelease>
#
# latest is a stable version (no -rc, and the release not marked pre-release) that is the highest of the
# repository's published stable releases. Publishing an older release later, a patch of an old line, or a
# candidate without the pre-release mark, leaves latest where it is. It asks gh, which needs GH_TOKEN and
# GH_REPO.
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "usage: $0 <version> <prerelease>" >&2
  exit 2
fi
version=$1 prerelease=$2
if [ "$prerelease" = true ] || [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo false
  exit 0
fi
highest=$(gh release list --exclude-drafts --exclude-pre-releases --limit 1000 --json tagName -q '.[].tagName' |
  sed -n 's/^v\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)$/\1/p' | sort -V | tail -1)
if [ "$highest" = "$version" ]; then echo true; else echo false; fi
