#!/usr/bin/env bash
# Signs with a Developer ID, in a keychain of its own that lives and dies inside one workflow run:
#
#   sign.sh setup          MACOS_CERTIFICATE_P12 (base64 of the .p12), MACOS_CERTIFICATE_PASSWORD, APPLE_TEAM_ID
#   sign.sh app <app>      the inner binary first, then the bundle, with the hardened runtime and a timestamp
#   sign.sh binary <file>  a bare executable, the same way (the server and the command line)
#   sign.sh dmg <file>     a disk image: a signature and a timestamp, no runtime or entitlements, which are
#                          for code
#   sign.sh cleanup        deletes the keychain and every secret file
#
# It runs only on a GitHub Actions runner (GITHUB_ACTIONS=true and RUNNER_TEMP set) and refuses anywhere
# else, so that it is never run on a person's own Mac and never touches their login keychain. The keychain
# is $RUNNER_TEMP/tradecraft-sign/signing.keychain-db. codesign finds an identity only in a keychain on the
# user's search list (--keychain only narrows the search), so setup puts it first on that list, keeping the
# entries that were there, and cleanup puts the list back as it was, also when setup failed halfway. The
# files are written with mode 0600 in a 0700 folder. Nothing is traced, and no secret is printed.
set -euo pipefail
set +x
umask 077

if [ "${GITHUB_ACTIONS:-}" != true ] || [ -z "${RUNNER_TEMP:-}" ]; then
  echo "sign.sh: this runs only on a GitHub Actions runner, with its own keychain; not here" >&2
  exit 2
fi
state=$RUNNER_TEMP/tradecraft-sign
keychain=$state/signing.keychain-db
here=$(cd "$(dirname "$0")" && pwd)
entitlements=$here/entitlements.plist

cmd=${1:-}
[ "$#" -gt 0 ] && shift

identity() { cat "$state/identity"; }

# The user's keychain search list, one path per line.
current_list() { security list-keychains -d user | sed -n 's/^[[:space:]]*"\(.*\)"[[:space:]]*$/\1/p'; }

# Puts the list as it was before setup. Does nothing when setup never got as far as saving it.
restore_list() {
  [ -f "$state/search-list" ] || return 0
  local entries=() line
  while IFS= read -r line; do entries+=("$line"); done <"$state/search-list"
  security list-keychains -d user -s ${entries[@]+"${entries[@]}"}
  rm -f "$state/search-list"
}
sign() { # extra codesign options, then the path
  codesign --force --timestamp --keychain "$keychain" --sign "$(identity)" "$@"
}

case $cmd in
  setup)
    : "${MACOS_CERTIFICATE_P12:?MACOS_CERTIFICATE_P12 is not set}" "${MACOS_CERTIFICATE_PASSWORD:?MACOS_CERTIFICATE_PASSWORD is not set}" "${APPLE_TEAM_ID:?APPLE_TEAM_ID is not set}"
    [[ $APPLE_TEAM_ID =~ ^[A-Z0-9]{10}$ ]] || { echo "sign.sh: APPLE_TEAM_ID is not a ten-character team id" >&2; exit 2; }
    mkdir -p "$state"
    chmod 700 "$state"
    # Whatever fails below, the list goes back as it was and the secret files go.
    # shellcheck disable=SC2154 # rc is set inside the trap
    trap 'rc=$?; if [ "$rc" -ne 0 ]; then "$0" cleanup >/dev/null 2>&1 || true; fi' EXIT
    # A secret pasted with line breaks or spaces still decodes.
    printf '%s' "$MACOS_CERTIFICATE_P12" | tr -d ' \t\r\n' | openssl base64 -d -A >"$state/certificate.p12"
    [ -s "$state/certificate.p12" ] || { echo "sign.sh: MACOS_CERTIFICATE_P12 does not hold a base64 file" >&2; exit 1; }
    openssl rand -hex 24 >"$state/keychain-password"
    password=$(cat "$state/keychain-password")
    security create-keychain -p "$password" "$keychain"
    security set-keychain-settings -lut 21600 "$keychain"
    security unlock-keychain -p "$password" "$keychain"
    current_list >"$state/search-list"
    previous=()
    while IFS= read -r line; do previous+=("$line"); done <"$state/search-list"
    security list-keychains -d user -s "$keychain" ${previous[@]+"${previous[@]}"}
    security import "$state/certificate.p12" -k "$keychain" -P "$MACOS_CERTIFICATE_PASSWORD" -T /usr/bin/codesign -f pkcs12 >/dev/null
    security set-key-partition-list -S apple-tool:,apple: -s -k "$password" "$keychain" >/dev/null
    rm -f "$state/certificate.p12"
    found=$(security find-identity -v -p codesigning "$keychain" | grep "\"Developer ID Application: .* ($APPLE_TEAM_ID)\"" || true)
    if [ -z "$found" ] || [ "$(printf '%s\n' "$found" | wc -l | tr -d ' ')" -ne 1 ]; then
      echo "sign.sh: the keychain does not hold exactly one 'Developer ID Application' identity of team $APPLE_TEAM_ID" >&2
      exit 1
    fi
    printf '%s\n' "$found" | awk '{print $2}' >"$state/identity"
    echo "The Developer ID Application identity of team $APPLE_TEAM_ID is ready in a temporary keychain."
    ;;
  app)
    [ "$#" -eq 1 ] || { echo "usage: $0 app <app>" >&2; exit 2; }
    app=$1
    sign --options runtime --entitlements "$entitlements" "$app/Contents/MacOS/tradecraft"
    sign --options runtime --entitlements "$entitlements" "$app"
    ;;
  binary)
    [ "$#" -ge 1 ] || { echo "usage: $0 binary <file>..." >&2; exit 2; }
    for f in "$@"; do sign --options runtime --entitlements "$entitlements" "$f"; done
    ;;
  dmg)
    [ "$#" -eq 1 ] || { echo "usage: $0 dmg <file>" >&2; exit 2; }
    sign "$1"
    ;;
  cleanup)
    if [ -d "$state" ]; then
      restore_list || true
      security delete-keychain "$keychain" || true
    fi
    rm -rf "$state"
    ;;
  *)
    echo "usage: $0 setup | app <app> | binary <file>... | dmg <file> | cleanup" >&2
    exit 2
    ;;
esac
