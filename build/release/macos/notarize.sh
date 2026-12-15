#!/usr/bin/env bash
# Sends a file to Apple's notary service and waits for the answer:
#
#   APPLE_API_KEY_P8=<the key's text> APPLE_API_KEY_ID=<id> APPLE_API_ISSUER_ID=<uuid> notarize.sh <file>
#
# <file> is a .app (zipped with ditto first, then stapled), a .dmg (stapled) or a .zip of bare binaries,
# which cannot be stapled: Gatekeeper checks those online. Send all the bare programs in one zip: each
# submission can wait up to 30 minutes. When the service says anything but Accepted,
# the service's log is printed and the script fails. Like sign.sh, it runs only on a GitHub Actions runner,
# keeps the key in a 0600 file under $RUNNER_TEMP/tradecraft-sign (which `sign.sh cleanup` deletes), and
# prints no secret.
set -euo pipefail
set +x
umask 077

if [ "${GITHUB_ACTIONS:-}" != true ] || [ -z "${RUNNER_TEMP:-}" ]; then
  echo "notarize.sh: this runs only on a GitHub Actions runner; not here" >&2
  exit 2
fi
[ "$#" -eq 1 ] || { echo "usage: $0 <file>" >&2; exit 2; }
file=${1%/}
: "${APPLE_API_KEY_P8:?APPLE_API_KEY_P8 is not set}" "${APPLE_API_KEY_ID:?APPLE_API_KEY_ID is not set}" "${APPLE_API_ISSUER_ID:?APPLE_API_ISSUER_ID is not set}"
[ -e "$file" ] || { echo "notarize.sh: $file is not there" >&2; exit 1; }

state=$RUNNER_TEMP/tradecraft-sign
mkdir -p "$state"
chmod 700 "$state"
key=$state/AuthKey.p8
printf '%s\n' "$APPLE_API_KEY_P8" >"$key"
auth=(--key "$key" --key-id "$APPLE_API_KEY_ID" --issuer "$APPLE_API_ISSUER_ID")

upload=$file
staple=false
case $file in
  *.app)
    upload=$state/$(basename "$file").zip
    rm -f "$upload"
    ditto -c -k --keepParent "$file" "$upload"
    staple=true
    ;;
  *.dmg) staple=true ;;
  *.zip) ;;
  *) echo "notarize.sh: $file is not an app, a disk image or a zip" >&2; exit 2 ;;
esac

result=$state/notarytool.json
set +e
xcrun notarytool submit "$upload" "${auth[@]}" --wait --timeout 30m --output-format json >"$result"
submit=$?
set -e
field() { sed -n "s/.*\"$1\" *: *\"\\([^\"]*\\)\".*/\\1/p" "$result" | head -1; }
id=$(field id)
status=$(field status)
if [ "$status" != Accepted ]; then
  echo "notarize.sh: the notary service says '${status:-nothing}' for $file (notarytool exited $submit)" >&2
  if [ -n "$id" ]; then xcrun notarytool log "$id" "${auth[@]}" >&2 || true; fi
  exit 1
fi
echo "Notarised $(basename "$file"): $id"
if [ "$staple" = true ]; then
  # The ticket is written with the mode of the process, so stapling runs under the usual 022: under this
  # script's 077 the app would carry a ticket that other accounts on a Mac can't read. A staple can fail
  # when the ticket is not yet published, so it is tried again after a pause.
  stapled=false
  for attempt in 1 2 3 4; do
    if (umask 022; xcrun stapler staple "$file"); then stapled=true; break; fi
    echo "notarize.sh: stapling $file failed (try $attempt of 4)" >&2
    [ "$attempt" -lt 4 ] && sleep "${STAPLE_RETRY_DELAY:-20}"
  done
  if [ "$stapled" != true ]; then echo "notarize.sh: $file could not be stapled" >&2; exit 1; fi
fi
rm -f "$result" "$key"
if [ "$upload" != "$file" ]; then rm -f "$upload"; fi
