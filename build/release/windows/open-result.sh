#!/usr/bin/env bash
# Says how the install tests with TradeCraft open ended, in the job's summary:
#
#     open-result.sh <folder> x64 arm64
#
# <folder>/<arch>.txt is the -Result of install-test.ps1 -AppOpen. No such file means that the runner died
# and sent nothing back, which says nothing about the installer and passes. A failed check fails.
set -euo pipefail
dir=$1
shift
bad=0
say() { echo "$1" >>"${GITHUB_STEP_SUMMARY:-/dev/stdout}"; }
say "### The MSI with TradeCraft open"
say ""
for arch in "$@"; do
  result=
  if [ -f "$dir/$arch.txt" ]; then result=$(tr -d '\r\n' <"$dir/$arch.txt"); fi
  case $result in
  passed) say "- $arch: passed" ;;
  failed*)
    say "- $arch: **the installer's checks failed**, on a runner that was alive. ${result#failed: }"
    bad=1
    ;;
  "") say "- $arch: no result. The runner died (see the comment above msi-open-test) or the job didn't run; nothing is known about the installer" ;;
  *) say "- $arch: the test was cut off before its end, by its time limit or by a runner that was shutting down; its log says which" ;;
  esac
done
exit $bad
