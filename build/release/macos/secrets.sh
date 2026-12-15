#!/usr/bin/env bash
# Decides, from which of the six Apple secrets are set, whether this build is signed and notarised:
#
#   RELEASE=true|false HAVE_<NAME>=true|false (for each name below) GITHUB_OUTPUT=<file> secrets.sh
#
# Only a tag's release signs: with RELEASE not true the answer is signed=false whatever is set, so a pull
# request never signs, even if the six were saved as repository secrets. For a release it writes
# signed=true to $GITHUB_OUTPUT when all six are set and signed=false when none is. A half-set of them is
# an error that names what is missing: shipping something between an ad-hoc and a notarised app
# would hide a mistake in the release environment. It is given only whether each is set, never a value.
set -euo pipefail

if [ "${RELEASE:-}" != true ]; then
  echo "This is not a tag's release: nothing is signed, and the app is ad-hoc signed."
  echo "signed=false" >>"${GITHUB_OUTPUT:?GITHUB_OUTPUT is not set}"
  exit 0
fi

names=(MACOS_CERTIFICATE_P12 MACOS_CERTIFICATE_PASSWORD APPLE_TEAM_ID APPLE_API_KEY_P8 APPLE_API_KEY_ID APPLE_API_ISSUER_ID)
set_names=()
missing=()
for n in "${names[@]}"; do
  have=HAVE_$n
  case ${!have:-} in
    true) set_names+=("$n") ;;
    false) missing+=("$n") ;;
    *) echo "secrets.sh: $have is '${!have:-}', not true or false" >&2; exit 2 ;;
  esac
done

if [ "${#missing[@]}" -eq 0 ]; then
  signed=true
  echo "All six Apple secrets are set: the app and the archives are signed with the Developer ID and notarised."
elif [ "${#set_names[@]}" -eq 0 ]; then
  signed=false
  echo "No Apple secret is set: the app is ad-hoc signed and build-info.json will say MacSigned false."
else
  echo "::error::Only some of the Apple secrets are set. Set: ${set_names[*]}. Missing: ${missing[*]}. Set all six in the release environment, or remove them all for an ad-hoc build."
  exit 1
fi
echo "signed=$signed" >>"${GITHUB_OUTPUT:?GITHUB_OUTPUT is not set}"
