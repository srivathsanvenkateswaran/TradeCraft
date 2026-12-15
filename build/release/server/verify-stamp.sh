#!/usr/bin/env bash
# Fails unless every given binary says it was built from a clean checkout of one commit:
#
#   verify-stamp.sh <commit> <binary>...
#
# `go version -m` reads the build information that -buildvcs=true stamped. -version prints the commit from
# -ldflags and can't tell a build from a checkout with an extra file in it.
set -euo pipefail

if [ "$#" -lt 2 ]; then
  echo "usage: $0 <commit> <binary>..." >&2
  exit 2
fi
commit=$1
shift
status=0
for bin in "$@"; do
  info=$(go version -m "$bin")
  rev=$(echo "$info" | sed -n 's/^[[:space:]]*build[[:space:]]*vcs\.revision=//p')
  modified=$(echo "$info" | sed -n 's/^[[:space:]]*build[[:space:]]*vcs\.modified=//p')
  if [ "$rev" != "$commit" ] || [ "$modified" != false ]; then
    echo "$bin: vcs.revision=${rev:-missing} vcs.modified=${modified:-missing}, expected $commit and false" >&2
    status=1
  else
    echo "ok: $bin was built from $commit with no changes"
  fi
done
exit $status
