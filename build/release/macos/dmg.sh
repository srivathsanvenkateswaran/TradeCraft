#!/usr/bin/env bash
# Puts TradeCraft.app in a disk image, with a link to /Applications beside it to drag it onto:
#
#   dmg.sh <app> <out.dmg>
#
# `hdiutil create -srcfolder` makes the image without mounting anything. Needs a Mac.
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "usage: $0 <app> <out.dmg>" >&2
  exit 2
fi
app=$1 dmg=$2
if [ ! -d "$app" ]; then echo "dmg.sh: $app is not a folder" >&2; exit 1; fi

stage=$(mktemp -d)
chmod 755 "$stage" # mktemp makes it 0700, and the image takes the mode of its root
trap 'rm -rf "$stage"' EXIT
ditto "$app" "$stage/TradeCraft.app"
ln -s /Applications "$stage/Applications"
rm -f "$dmg"
hdiutil create -quiet -volname TradeCraft -fs HFS+ -format UDZO -imagekey zlib-level=9 -srcfolder "$stage" "$dmg"
echo "$dmg"
