#!/usr/bin/env bash
# Builds TradeCraft.app from the two thin desktop binaries:
#
#   BUNDLE_ID=<id> MIN_MACOS=<n.n> bundle.sh <version> <arm64 binary> <x86_64 binary> <out-dir>
#
# The binary is the two joined with lipo; Info.plist comes from Info.plist.in; the icon is made by iconutil
# from build/release/icons/TradeCraft.iconset; Contents/Resources holds the licences and the third-party
# notices. The app is signed ad hoc here (a universal binary must be signed again after lipo, and Apple
# silicon refuses an unsigned one); sign.sh replaces that with a Developer ID when the secrets exist. Needs
# a Mac. Writes <out-dir>/TradeCraft.app, which must not exist yet.
set -euo pipefail

if [ "$#" -ne 4 ]; then
  echo "usage: BUNDLE_ID=<id> MIN_MACOS=<n.n> $0 <version> <arm64 binary> <x86_64 binary> <out-dir>" >&2
  exit 2
fi
version=$1 arm64=$2 x86_64=$3 out=$4
: "${BUNDLE_ID:?BUNDLE_ID is not set}" "${MIN_MACOS:?MIN_MACOS is not set}"

# These reach the plist through sed, so each must be plain.
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || { echo "bundle.sh: '$version' is not a version" >&2; exit 2; }
[[ $BUNDLE_ID =~ ^[A-Za-z0-9.-]+$ ]] || { echo "bundle.sh: '$BUNDLE_ID' is not a bundle id" >&2; exit 2; }
[[ $MIN_MACOS =~ ^[0-9]+(\.[0-9]+)*$ ]] || { echo "bundle.sh: '$MIN_MACOS' is not a macOS version" >&2; exit 2; }
short=${version%%-*}

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
app=$out/TradeCraft.app
if [ -e "$app" ]; then echo "bundle.sh: $app exists" >&2; exit 1; fi

mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create -output "$app/Contents/MacOS/tradecraft" "$arm64" "$x86_64"
chmod 755 "$app/Contents/MacOS/tradecraft"

sed -e "s|@BUNDLE_ID@|$BUNDLE_ID|" -e "s|@VERSION@|$version|" -e "s|@SHORT_VERSION@|$short|" \
  -e "s|@MIN_MACOS@|$MIN_MACOS|" "$here/Info.plist.in" >"$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist" >/dev/null
printf 'APPL????' >"$app/Contents/PkgInfo"

scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
cp -R "$root/build/release/icons/TradeCraft.iconset" "$scratch/TradeCraft.iconset"
iconutil -c icns -o "$app/Contents/Resources/TradeCraft.icns" "$scratch/TradeCraft.iconset"

install -m 644 "$root/LICENSE-MIT" "$root/LICENSE-APACHE" "$root/NOTICE" "$app/Contents/Resources/"
install -m 644 "$root/internal/notices/THIRD_PARTY_NOTICES.txt" "$app/Contents/Resources/THIRD_PARTY_NOTICES.txt"

codesign --force --sign - "$app"
echo "$app"
