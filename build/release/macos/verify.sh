#!/usr/bin/env bash
# Checks the app and the disk image the release made, and fails at the first thing that is not so:
#
#   verify.sh <version> <app> <dmg> [--signed] [program...]
#
#   each program given (the server and the command line, one per architecture) has a whole signature, and
#   with --signed a Developer ID's with the hardened runtime;
#   everything in the app can be read by every account, the stapled ticket included;
#   both slices are there and each runs -version, the x86_64 one under Rosetta;
#   Info.plist names the version, the licences and notices are inside, and the signature is whole;
#   without --signed the signature is ad hoc; with it, a Developer ID's, hardened, notarised and stapled
#   (APPLE_TEAM_ID, when set, must be the team);
#   the image verifies, and mounted read-only in a scratch folder holds the same app and a link to
#   /Applications. The image is unmounted before the script ends, whatever happens.
#
# Needs a Mac. Mounts only inside a folder of its own, and never opens the app as a program with a window.
set -euo pipefail

signed=false
args=()
for a in "$@"; do
  if [ "$a" = --signed ]; then signed=true; else args+=("$a"); fi
done
if [ "${#args[@]}" -lt 3 ]; then
  echo "usage: $0 <version> <app> <dmg> [--signed] [program...]" >&2
  exit 2
fi
version=${args[0]} app=${args[1]} dmg=${args[2]}
programs=("${args[@]:3}")

fail() { echo "verify: $*" >&2; exit 1; }

[ -d "$app" ] || fail "$app is not there"
[ -f "$dmg" ] || fail "$dmg is not there"

exe=$app/Contents/MacOS/tradecraft
[ -x "$exe" ] || fail "$exe is not an executable"

# The plist and what is inside.
plist=$app/Contents/Info.plist
plutil -lint "$plist" >/dev/null || fail "Info.plist is not a valid property list"
want() { # key, value
  got=$(plutil -extract "$1" raw -o - "$plist") || fail "Info.plist has no $1"
  [ "$got" = "$2" ] || fail "Info.plist says $1 is '$got', expected '$2'"
}
want CFBundleExecutable tradecraft
want CFBundleVersion "${version%%-*}"
want TradeCraftVersion "$version"
want CFBundleShortVersionString "${version%%-*}"
want CFBundlePackageType APPL
want CFBundleIconFile TradeCraft
bundle_id=$(plutil -extract CFBundleIdentifier raw -o - "$plist")
for f in TradeCraft.icns LICENSE-MIT LICENSE-APACHE NOTICE THIRD_PARTY_NOTICES.txt; do
  [ -s "$app/Contents/Resources/$f" ] || fail "Contents/Resources/$f is missing or empty"
done

# Every account must be able to read the app, and open its folders.
unreadable=$(find "$app" -type f ! -perm -o=r -o -type d ! -perm -o=rx | head -5)
[ -z "$unreadable" ] || fail "other accounts can't read: $unreadable"

# Both slices, and a run of each.
archs=$(lipo -archs "$exe" | tr ' ' '\n' | sort | tr '\n' ' ')
[ "$archs" = "arm64 x86_64 " ] || fail "lipo says the architectures are '$archs', expected arm64 and x86_64"
check_run() { # label, command...
  label=$1
  shift
  out=$("$@" -version 2>&1) || fail "the $label slice failed to run -version: $out"
  case $out in
    "tradecraft $version"*) echo "ok: the $label slice says '$out'" ;;
    *) fail "the $label slice says '$out', expected it to start with 'tradecraft $version'" ;;
  esac
}
check_run arm64 arch -arm64 "$exe"
check_run x86_64 arch -x86_64 "$exe"

# The signature.
codesign --verify --strict --deep --verbose=2 "$app" || fail "codesign does not accept the app's signature"
details=$(codesign -dvv "$app" 2>&1)
if [ "$signed" = true ]; then
  case $details in *"flags=0x10000(runtime)"*) ;; *) fail "the app is not signed with the hardened runtime" ;; esac
  case $details in *"Authority=Developer ID Application"*) ;; *) fail "the app is not signed by a Developer ID Application certificate" ;; esac
  if [ -n "${APPLE_TEAM_ID:-}" ]; then
    case $details in *"TeamIdentifier=$APPLE_TEAM_ID"*) ;; *) fail "the app's team is not $APPLE_TEAM_ID" ;; esac
  fi
  spctl_out=$(spctl -a -t exec -vv "$app" 2>&1) || fail "Gatekeeper refuses the app: $spctl_out"
  case $spctl_out in *"Notarized Developer ID"*) ;; *) fail "Gatekeeper's source for the app is not Notarized Developer ID: $spctl_out" ;; esac
  xcrun stapler validate "$app" >/dev/null || fail "the app has no notarisation ticket stapled"
  codesign --verify --strict "$dmg" || fail "the disk image's signature is not accepted"
  xcrun stapler validate "$dmg" >/dev/null || fail "the disk image has no notarisation ticket stapled"
else
  case $details in *"Signature=adhoc"*) ;; *) fail "the app's signature is not ad hoc: $details" ;; esac
fi
for prog in ${programs[@]+"${programs[@]}"}; do
  codesign --verify --strict "$prog" || fail "$prog's signature is not accepted"
  if [ "$signed" = true ]; then
    pd=$(codesign -dvv "$prog" 2>&1)
    case $pd in *"flags=0x10000(runtime)"*) ;; *) fail "$prog is not signed with the hardened runtime" ;; esac
    case $pd in *"Authority=Developer ID Application"*) ;; *) fail "$prog is not signed by a Developer ID Application certificate" ;; esac
  fi
done
echo "ok: the signature is $([ "$signed" = true ] && echo "a notarised Developer ID's" || echo "ad hoc")"

# The image.
hdiutil verify -quiet "$dmg" || fail "hdiutil does not accept the disk image"
scratch=$(mktemp -d)
mnt=$scratch/mnt
mkdir "$mnt"
attached=false
cleanup() {
  if [ "$attached" = true ]; then
    hdiutil detach -quiet "$mnt" 2>/dev/null || hdiutil detach -quiet -force "$mnt" 2>/dev/null || true
  fi
  rm -rf "$scratch"
}
trap cleanup EXIT
hdiutil attach -quiet -readonly -nobrowse -noautoopen -noverify -mountpoint "$mnt" "$dmg" >/dev/null || fail "the disk image does not mount"
attached=true
inner=$mnt/TradeCraft.app
[ -d "$inner" ] || fail "the disk image holds no TradeCraft.app"
[ -z "$(find "$mnt" -maxdepth 0 ! -perm -o=rx)" ] || fail "the disk image's top folder can't be opened by other accounts"
[ "$(readlink "$mnt/Applications")" = /Applications ] || fail "the disk image's Applications is not a link to /Applications"
inner_plist=$inner/Contents/Info.plist
[ "$(plutil -extract TradeCraftVersion raw -o - "$inner_plist")" = "$version" ] || fail "the app in the image is not version $version"
[ "$(plutil -extract CFBundleIdentifier raw -o - "$inner_plist")" = "$bundle_id" ] || fail "the app in the image has another bundle id"
for f in LICENSE-MIT LICENSE-APACHE NOTICE THIRD_PARTY_NOTICES.txt; do
  cmp -s "$app/Contents/Resources/$f" "$inner/Contents/Resources/$f" || fail "the image's $f is not the app's"
done
grep -q . "$inner/Contents/Resources/THIRD_PARTY_NOTICES.txt" || fail "the notices in the image are empty"
codesign --verify --strict --deep "$inner" || fail "the app in the image does not verify"
check_run "image's arm64" arch -arm64 "$inner/Contents/MacOS/tradecraft"
echo "ok: the disk image holds TradeCraft.app $version, its notices and a link to /Applications"
